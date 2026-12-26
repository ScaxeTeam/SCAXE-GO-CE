package logger

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func installProxyBuffers(t *testing.T) (*bytes.Buffer, *bytes.Buffer) {
	t.Helper()

	StopProxyCapture()
	consoleBuffer := &bytes.Buffer{}
	fileBuffer := &bytes.Buffer{}
	mu.Lock()
	previousOutput := output
	previousFileOutput := fileOutput
	output = consoleBuffer
	fileOutput = fileBuffer
	mu.Unlock()

	t.Cleanup(func() {
		StopProxyCapture()
		mu.Lock()
		output = previousOutput
		fileOutput = previousFileOutput
		mu.Unlock()
	})
	return consoleBuffer, fileBuffer
}

func TestProxyDebugDisabledByDefault(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)

	ProxyDebug("disabled")

	if fileBuffer.Len() != 0 {
		t.Fatalf("ProxyDebug 默认关闭时写入了 %q", fileBuffer.String())
	}
}

func TestSetDebugDoesNotEnableProxyDebug(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)
	SetDebug(true)
	t.Cleanup(func() {
		SetDebug(false)
	})

	ProxyDebug("generic debug must not enable proxy capture")
	DebugPacket("generic debug packet must remain bounded")
	DebugRaknet("generic debug RakNet must remain bounded")

	if IsProxyDebugEnabled() {
		t.Fatal("SetDebug(true) 不应启用代理逐包追踪")
	}
	if fileBuffer.Len() != 0 {
		t.Fatalf("SetDebug(true) 后 ProxyDebug 写入了 %q", fileBuffer.String())
	}
}

func TestProxyDebugExplicitToggle(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)

	StartProxyCapture(time.Minute, 1<<20)
	ProxyDebug("capture enabled", "packet", 7)
	StopProxyCapture()
	ProxyDebug("capture disabled")

	got := fileBuffer.String()
	if !strings.Contains(got, "[PROXY] capture enabled packet=7") {
		t.Fatalf("显式启用后没有写入代理追踪：%q", got)
	}
	if strings.Contains(got, "capture disabled") {
		t.Fatalf("显式停用后仍写入代理追踪：%q", got)
	}
}

func TestPacketLoggingRequiresBoundedProxyCapture(t *testing.T) {
	consoleBuffer, fileBuffer := installProxyBuffers(t)
	SetPacketLogging(true)
	t.Cleanup(func() {
		SetPacketLogging(false)
	})

	PacketIn("MovePlayerPacket", "client")
	if strings.Contains(fileBuffer.String(), "<<< PACKET IN") {
		t.Fatalf("capture 关闭时逐包日志仍写入控制台：%q", consoleBuffer.String())
	}

	StartProxyCapture(time.Minute, 1<<20)
	PacketIn("MovePlayerPacket", "client")
	StopProxyCapture()
	PacketIn("MovePlayerPacket", "client")

	if count := strings.Count(fileBuffer.String(), "<<< PACKET IN"); count != 1 {
		t.Fatalf("有限 capture 窗口外写入了逐包日志，count=%d output=%q", count, fileBuffer.String())
	}
	if consoleBuffer.Len() != 0 {
		t.Fatalf("逐包 capture 不应写入控制台：%q", consoleBuffer.String())
	}
}

func TestProxyEventAlwaysWritesToFile(t *testing.T) {
	consoleBuffer, fileBuffer := installProxyBuffers(t)

	ProxyEvent("session transition", "state", "closed")

	got := fileBuffer.String()
	if !strings.Contains(got, "[PROXY] session transition state=closed") {
		t.Fatalf("常驻代理事件没有写入文件：%q", got)
	}
	if consoleBuffer.Len() != 0 {
		t.Fatalf("常驻代理事件不应写入控制台：%q", consoleBuffer.String())
	}
}

func TestInitResetsProxyDebug(t *testing.T) {
	_, _ = installProxyBuffers(t)
	previousWorkingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(previousWorkingDirectory)
	})

	if !StartProxyCapture(time.Minute, 1<<20) || !IsProxyDebugEnabled() {
		t.Fatal("测试前置 capture 未成功启用")
	}
	Init(io.Discard, true)
	t.Cleanup(Close)

	if IsProxyDebugEnabled() {
		t.Fatal("Init 必须把代理逐包追踪重置为关闭")
	}
}

func TestInitClosesOldFilesAndDoesNotReuseStaleSink(t *testing.T) {
	firstDirectory := t.TempDir()
	t.Chdir(firstDirectory)
	Init(io.Discard, false)
	t.Cleanup(Close)
	firstLogFile := serverLog.CurrentFile()
	if firstLogFile == nil || fileOutput == nil {
		t.Fatal("首次 Init 没有创建日志文件")
	}

	secondDirectory := t.TempDir()
	if err := os.WriteFile(filepath.Join(secondDirectory, "logs"), []byte("block directory creation"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(secondDirectory)
	Init(io.Discard, false)

	if serverLog != nil || fileOutput != nil {
		t.Fatal("重入 Init 失败后仍保留旧日志 sink")
	}
	if _, err := firstLogFile.WriteString("must fail"); err == nil {
		t.Fatal("重入 Init 没有关闭旧日志文件")
	}
	if StartProxyCapture(time.Minute, 1<<20) {
		t.Fatal("日志目录创建失败时 capture 错误复用了旧 sink")
	}
}

func TestProxyDebugConcurrentToggleAndWrite(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)

	var waitGroup sync.WaitGroup
	waitGroup.Add(5)
	go func() {
		defer waitGroup.Done()
		for i := 0; i < 200; i++ {
			StartProxyCapture(time.Minute, 1<<20)
			StopProxyCapture()
		}
	}()
	for worker := 0; worker < 4; worker++ {
		go func(worker int) {
			defer waitGroup.Done()
			for i := 0; i < 500; i++ {
				ProxyDebug("concurrent capture", "worker", worker, "iteration", i)
				ProxyEvent("concurrent event", "worker", worker, "iteration", i)
			}
		}(worker)
	}
	waitGroup.Wait()

	if !strings.Contains(fileBuffer.String(), "[PROXY] concurrent event") {
		t.Fatal("并发切换期间常驻代理事件没有写入")
	}
}

type countingStringer struct {
	calls atomic.Int32
}

func (s *countingStringer) String() string {
	s.calls.Add(1)
	return "formatted"
}

func TestProxyDebugDisabledDoesNotFormatArguments(t *testing.T) {
	_, _ = installProxyBuffers(t)
	value := &countingStringer{}

	ProxyDebug("disabled", "value", value)

	if calls := value.calls.Load(); calls != 0 {
		t.Fatalf("capture 关闭时仍格式化参数 %d 次", calls)
	}
}

func TestProxyCaptureStopsAtByteLimit(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)

	StartProxyCapture(time.Minute, 1)
	ProxyDebug("line larger than one byte")

	if IsProxyDebugEnabled() {
		t.Fatal("达到字节上限后 capture 仍处于启用状态")
	}
	got := fileBuffer.String()
	if !strings.Contains(got, "reason=byte-limit") {
		t.Fatalf("没有记录字节上限停止事件：%q", got)
	}
	if strings.Contains(got, "line larger than one byte") {
		t.Fatalf("超过硬上限的追踪行仍被写入：%q", got)
	}
}

func TestProxyCaptureStopsOnExactByteBoundary(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)
	const message = "exact capture boundary"
	limit := uint64(len(formatProxyLine(message)))

	if !StartProxyCapture(time.Minute, limit) {
		t.Fatal("capture 启动失败")
	}
	ProxyDebug(message)

	if IsProxyDebugEnabled() {
		t.Fatal("写满精确字节边界后 capture 仍处于启用状态")
	}
	got := fileBuffer.String()
	if !strings.Contains(got, "[PROXY] "+message) ||
		!strings.Contains(got, "reason=byte-limit lines=1 bytes="+strconv.FormatUint(limit, 10)) {
		t.Fatalf("精确边界停止统计不正确：%q", got)
	}
}

func TestProxyCaptureRejectsAccumulatedOverflow(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)
	const first = "first accumulated line"
	const second = "second accumulated line"
	firstBytes := uint64(len(formatProxyLine(first)))
	secondBytes := uint64(len(formatProxyLine(second)))
	limit := firstBytes + secondBytes - 1

	if !StartProxyCapture(time.Minute, limit) {
		t.Fatal("capture 启动失败")
	}
	ProxyDebug(first)
	if !IsProxyDebugEnabled() {
		t.Fatal("第一行未达到累计上限却提前停止")
	}
	ProxyDebug(second)

	if IsProxyDebugEnabled() {
		t.Fatal("累计第二行越界后 capture 仍处于启用状态")
	}
	got := fileBuffer.String()
	if !strings.Contains(got, "[PROXY] "+first) || strings.Contains(got, "[PROXY] "+second) {
		t.Fatalf("累计越界写入集合不正确：%q", got)
	}
	if !strings.Contains(got, "reason=byte-limit lines=1 bytes="+strconv.FormatUint(firstBytes, 10)) {
		t.Fatalf("累计越界停止统计不正确：%q", got)
	}
}

func TestProxyCaptureStopsAtDurationLimit(t *testing.T) {
	_, fileBuffer := installProxyBuffers(t)

	StartProxyCapture(20*time.Millisecond, 1<<20)
	deadline := time.Now().Add(time.Second)
	for IsProxyDebugEnabled() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	if IsProxyDebugEnabled() {
		t.Fatal("达到时长上限后 capture 仍处于启用状态")
	}
	if got := fileBuffer.String(); !strings.Contains(got, "reason=duration-limit") {
		t.Fatalf("没有记录时长上限停止事件：%q", got)
	}
}

func TestOldProxyCaptureTimerCannotStopReplacement(t *testing.T) {
	_, _ = installProxyBuffers(t)

	if !StartProxyCapture(20*time.Millisecond, 1<<20) {
		t.Fatal("首次 capture 启动失败")
	}
	oldGeneration := proxyCaptureGen.Load()
	if !StartProxyCapture(200*time.Millisecond, 1<<20) {
		t.Fatal("替换 capture 启动失败")
	}
	if stopProxyCapture(oldGeneration, "stale-generation") {
		t.Fatal("旧 generation 成功关闭了替换后的 capture")
	}

	if !IsProxyDebugEnabled() {
		t.Fatal("旧 capture 的 timer 关闭了替换后的新 generation")
	}
}

func TestProxyCaptureRequiresFileOutput(t *testing.T) {
	StopProxyCapture()
	mu.Lock()
	previousFileOutput := fileOutput
	fileOutput = nil
	mu.Unlock()
	t.Cleanup(func() {
		StopProxyCapture()
		mu.Lock()
		fileOutput = previousFileOutput
		mu.Unlock()
	})

	if StartProxyCapture(time.Minute, 1<<20) {
		t.Fatal("没有文件输出时不应启用 capture")
	}
	if IsProxyDebugEnabled() {
		t.Fatal("没有文件输出时 capture gate 仍为开启")
	}
}

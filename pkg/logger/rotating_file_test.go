package logger

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRotatingLogWriterRotatesBeforeWholeRecord(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)
	nowCalls := 0
	now := func() time.Time {
		value := base.Add(time.Duration(nowCalls) * time.Second)
		nowCalls++
		return value
	}

	writer, err := newRotatingLogWriter(dir, DefaultServerLogMaxBytes, now)
	if err != nil {
		t.Fatal(err)
	}
	first := "first-complete-record\n"
	second := "second-complete-record\n"
	writer.SetMaxBytes(writer.size + uint64(len(first)) + 1)
	if _, err := writer.Write([]byte(first)); err != nil {
		t.Fatal(err)
	}
	firstPath := writer.CurrentPath()
	if _, err := writer.Write([]byte(second)); err != nil {
		t.Fatal(err)
	}
	secondPath := writer.CurrentPath()
	if firstPath == secondPath {
		t.Fatal("超过单文件上限后没有轮转")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	firstText := readTestLog(t, firstPath)
	secondText := readTestLog(t, secondPath)
	if !strings.Contains(firstText, first) || strings.Contains(firstText, second) {
		t.Fatalf("首分片记录边界错误：%q", firstText)
	}
	if strings.Contains(secondText, first) || !strings.Contains(secondText, second) {
		t.Fatalf("次分片记录边界错误：%q", secondText)
	}
}

func TestRotatingLogWriterExactBoundaryRotatesOnNextRecord(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 7, 25, 12, 0, 30, 0, time.UTC)
	writer, err := newRotatingLogWriter(dir, DefaultServerLogMaxBytes, func() time.Time {
		return base
	})
	if err != nil {
		t.Fatal(err)
	}
	first := "exact-boundary\n"
	writer.SetMaxBytes(writer.size + uint64(len(first)))
	firstPath := writer.CurrentPath()
	if _, err := writer.Write([]byte(first)); err != nil {
		t.Fatal(err)
	}
	if writer.CurrentPath() != firstPath {
		t.Fatal("精确写满边界时提前轮转")
	}
	if _, err := writer.Write([]byte("next\n")); err != nil {
		t.Fatal(err)
	}
	if writer.CurrentPath() == firstPath {
		t.Fatal("精确边界后的下一条记录没有轮转")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRotatingLogWriterNeverOverwritesExistingLog(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 7, 25, 12, 1, 2, 345000000, time.UTC)
	existingPath := filepath.Join(dir, "server_2026-07-25_12-01-02.345_part0001.log")
	if err := os.WriteFile(existingPath, []byte("existing evidence\n"), 0644); err != nil {
		t.Fatal(err)
	}

	writer, err := newRotatingLogWriter(dir, DefaultServerLogMaxBytes, func() time.Time { return base })
	if err != nil {
		t.Fatal(err)
	}
	if writer.part != 2 {
		t.Fatalf("已有首分片时 part=%d，want 2", writer.part)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if got := readTestLog(t, existingPath); got != "existing evidence\n" {
		t.Fatalf("已有历史日志被覆盖：%q", got)
	}
}

func TestRotatingLogWriterKeepsOversizedRecordAtomic(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 7, 25, 12, 2, 0, 0, time.UTC)
	writer, err := newRotatingLogWriter(dir, 1, func() time.Time { return base })
	if err != nil {
		t.Fatal(err)
	}
	writer.SetMaxBytes(1)
	oversized := "one-record-larger-than-limit\n"
	if _, err := writer.Write([]byte(oversized)); err != nil {
		t.Fatal(err)
	}
	firstPath := writer.CurrentPath()
	if _, err := writer.Write([]byte("next\n")); err != nil {
		t.Fatal(err)
	}
	secondPath := writer.CurrentPath()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	if firstPath == secondPath {
		t.Fatal("超大单记录后的下一条日志没有轮转")
	}
	if count := strings.Count(readTestLog(t, firstPath), oversized); count != 1 {
		t.Fatalf("超大单记录被拆分或丢失，count=%d", count)
	}
	if strings.Contains(readTestLog(t, secondPath), oversized) {
		t.Fatal("超大单记录跨分片重复")
	}
}

func TestRotatingLogWriterFailureKeepsOldSinkAndRateLimitsRetry(t *testing.T) {
	dir := t.TempDir()
	current := time.Date(2026, 7, 25, 12, 3, 0, 0, time.UTC)
	writer, err := newRotatingLogWriter(dir, DefaultServerLogMaxBytes, func() time.Time {
		return current
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })

	first := "first\n"
	writer.SetMaxBytes(writer.size + uint64(len(first)) + 1)
	if _, err := writer.Write([]byte(first)); err != nil {
		t.Fatal(err)
	}
	originalPath := writer.CurrentPath()
	openAttempts := 0
	writer.openFile = func(string, int, os.FileMode) (*os.File, error) {
		openAttempts++
		return nil, errors.New("injected open failure")
	}

	if n, err := writer.Write([]byte("second\n")); n != len("second\n") || err == nil {
		t.Fatalf("首次轮转失败 n=%d err=%v", n, err)
	}
	if writer.CurrentPath() != originalPath {
		t.Fatal("轮转失败后替换了旧 sink")
	}
	if _, err := writer.Write([]byte("third\n")); err != nil {
		t.Fatalf("冷却期写旧 sink 失败：%v", err)
	}
	if openAttempts != 1 {
		t.Fatalf("冷却期重复尝试 OpenFile，attempts=%d", openAttempts)
	}

	current = current.Add(serverLogRotateRetry + time.Second)
	if _, err := writer.Write([]byte("fourth\n")); err == nil {
		t.Fatal("冷却到期后没有重新报告轮转失败")
	}
	if openAttempts != 2 {
		t.Fatalf("冷却到期后 attempts=%d，want 2", openAttempts)
	}
	got := readTestLog(t, originalPath)
	for _, record := range []string{first, "second\n", "third\n", "fourth\n"} {
		if !strings.Contains(got, record) {
			t.Fatalf("轮转失败时旧 sink 丢失 %q：%q", record, got)
		}
	}
}

func TestLoggerRotationCoversConcurrentRegularAndProxyEvents(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Cleanup(func() {
		Close()
		SetServerLogMaxBytes(DefaultServerLogMaxBytes)
	})
	Init(io.Discard, false)
	initialCrashFile := crashFile
	mu.Lock()
	serverLog.SetMaxBytes(512)
	mu.Unlock()

	const workers = 4
	const recordsPerWorker = 40
	var waitGroup sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		waitGroup.Add(1)
		go func(worker int) {
			defer waitGroup.Done()
			for record := 0; record < recordsPerWorker; record++ {
				if record%2 == 0 {
					Info("rotation regular", "token", fmt.Sprintf("%d-%d", worker, record))
				} else {
					ProxyEvent("rotation proxy", "token", fmt.Sprintf("%d-%d", worker, record))
				}
			}
		}(worker)
	}
	waitGroup.Wait()
	if crashFile != initialCrashFile {
		t.Fatal("普通 server 日志轮转替换了独立 crash sink")
	}
	Close()

	paths, err := filepath.Glob(filepath.Join("logs", "server_*.log"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	if len(paths) < 2 {
		t.Fatalf("并发日志没有触发轮转，files=%v", paths)
	}
	all := ""
	for _, path := range paths {
		all += readTestLog(t, path)
	}
	for worker := 0; worker < workers; worker++ {
		for record := 0; record < recordsPerWorker; record++ {
			token := fmt.Sprintf("token=%d-%d", worker, record)
			if count := strings.Count(all, token+"\n"); count != 1 {
				t.Fatalf("轮转后 token %q 出现 %d 次", token, count)
			}
		}
	}
}

func TestLoggerRotationCountsANSIStrippedFileBytes(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Cleanup(func() {
		Close()
		SetColor(true)
	})
	SetColor(true)
	Init(io.Discard, false)

	colored := colorize(colorRed, "colored-record") + "\n"
	fileRecord := stripANSI(colored)
	mu.Lock()
	firstPath := serverLog.CurrentPath()
	serverLog.SetMaxBytes(serverLog.size + uint64(len(fileRecord)))
	mu.Unlock()

	write(colored)
	mu.Lock()
	afterExactBoundary := serverLog.CurrentPath()
	mu.Unlock()
	if afterExactBoundary != firstPath {
		t.Fatal("按含 ANSI 的控制台字节而不是去色后的文件字节提前轮转")
	}

	write("next\n")
	mu.Lock()
	afterNextRecord := serverLog.CurrentPath()
	mu.Unlock()
	if afterNextRecord == firstPath {
		t.Fatal("去色后精确边界的下一条记录没有轮转")
	}
}

func TestProxyCaptureMarkersSurviveServerLogRotation(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Cleanup(func() {
		Close()
		SetServerLogMaxBytes(DefaultServerLogMaxBytes)
	})
	Init(io.Discard, false)
	mu.Lock()
	serverLog.SetMaxBytes(384)
	mu.Unlock()
	if !StartProxyCapture(time.Minute, 1<<20) {
		t.Fatal("capture 启动失败")
	}
	var expectedTraceBytes uint64
	for i := 0; i < 20; i++ {
		expectedTraceBytes += uint64(len(formatProxyLine("rotation trace", "index", i)))
		ProxyDebug("rotation trace", "index", i)
	}
	if !StopProxyCapture() {
		t.Fatal("capture 停止失败")
	}
	Close()

	paths, err := filepath.Glob(filepath.Join("logs", "server_*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 2 {
		t.Fatalf("capture 没有跨日志分片，files=%v", paths)
	}
	all := ""
	for _, path := range paths {
		all += readTestLog(t, path)
	}
	if count := strings.Count(all, "Proxy capture started"); count != 1 {
		t.Fatalf("capture start 标记出现 %d 次", count)
	}
	if count := strings.Count(all, "rotation trace index="); count != 20 {
		t.Fatalf("capture trace 出现 %d 次", count)
	}
	stopMarker := fmt.Sprintf(
		"Proxy capture stopped reason=manual lines=20 bytes=%d",
		expectedTraceBytes,
	)
	if count := strings.Count(all, stopMarker); count != 1 {
		t.Fatalf("capture stop 标记出现 %d 次", count)
	}
}

func TestProxyCaptureCountsFullRecordWhenRotationOpenFails(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Cleanup(func() {
		Close()
		SetServerLogMaxBytes(DefaultServerLogMaxBytes)
	})
	Init(io.Discard, false)
	if !StartProxyCapture(time.Minute, 1<<20) {
		t.Fatal("capture 启动失败")
	}

	mu.Lock()
	originalOpenFile := serverLog.openFile
	serverLog.SetMaxBytes(serverLog.size + 1)
	serverLog.openFile = func(string, int, os.FileMode) (*os.File, error) {
		return nil, errors.New("injected rotation failure")
	}
	mu.Unlock()

	line := formatProxyLine("rotation fallback trace", "index", 1)
	ProxyDebug("rotation fallback trace", "index", 1)

	mu.Lock()
	gotBytes := proxyCaptureBytes
	gotLines := proxyCaptureLines
	stillEnabled := proxyDebugEnabled.Load()
	serverLog.openFile = originalOpenFile
	serverLog.SetMaxBytes(DefaultServerLogMaxBytes)
	mu.Unlock()
	if gotBytes != uint64(len(line)) || gotLines != 1 {
		t.Fatalf("旧 sink 完整写入后的统计 bytes=%d lines=%d，want %d/1", gotBytes, gotLines, len(line))
	}
	if !stillEnabled {
		t.Fatal("轮转失败但旧 sink 完整写入后错误停止 capture")
	}
}

func TestProxyCaptureStopsAndCountsActualBytesAfterPartialWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Cleanup(func() {
		mu.Lock()
		if serverLog != nil {
			fileOutput = serverLog
		}
		mu.Unlock()
		Close()
	})
	Init(io.Discard, false)
	if !StartProxyCapture(time.Minute, 1<<20) {
		t.Fatal("capture 启动失败")
	}

	line := formatProxyLine("partial capture trace", "index", 1)
	mu.Lock()
	path := serverLog.CurrentPath()
	fault := &partialOnceWriter{
		target: serverLog,
		match:  "partial capture trace",
	}
	fileOutput = fault
	mu.Unlock()

	ProxyDebug("partial capture trace", "index", 1)

	mu.Lock()
	gotBytes := proxyCaptureBytes
	gotLines := proxyCaptureLines
	stillEnabled := proxyDebugEnabled.Load()
	fileOutput = serverLog
	mu.Unlock()
	if want := uint64(len(line) / 2); gotBytes != want {
		t.Fatalf("部分写入统计 bytes=%d，want %d", gotBytes, want)
	}
	if gotLines != 0 {
		t.Fatalf("不完整记录被计为完整行，lines=%d", gotLines)
	}
	if stillEnabled {
		t.Fatal("文件部分写入后 capture 仍处于启用状态")
	}
	if StopProxyCapture() {
		t.Fatal("write-failure 停止后仍可重复停止 capture")
	}

	text := readTestLog(t, path)
	wantMarker := fmt.Sprintf(
		"Proxy capture stopped reason=write-failure lines=0 bytes=%d",
		len(line)/2,
	)
	if !strings.Contains(text, wantMarker) {
		t.Fatalf("没有记录准确的 write-failure 停止标记：%q", text)
	}
}

func TestSetServerLogMaxBytesClampsPublicBoundary(t *testing.T) {
	mu.Lock()
	previous := logFileLimit
	mu.Unlock()
	t.Cleanup(func() { SetServerLogMaxBytes(previous) })

	SetServerLogMaxBytes(1)
	mu.Lock()
	gotMin := logFileLimit
	mu.Unlock()
	if gotMin != MinServerLogMaxBytes {
		t.Fatalf("public lower clamp=%d, want %d", gotMin, MinServerLogMaxBytes)
	}

	SetServerLogMaxBytes(MaxServerLogMaxBytes + 1)
	mu.Lock()
	gotMax := logFileLimit
	mu.Unlock()
	if gotMax != MaxServerLogMaxBytes {
		t.Fatalf("public upper clamp=%d, want %d", gotMax, MaxServerLogMaxBytes)
	}

	SetServerLogMaxBytes(0)
	mu.Lock()
	gotDefault := logFileLimit
	mu.Unlock()
	if gotDefault != DefaultServerLogMaxBytes {
		t.Fatalf("public zero default=%d, want %d", gotDefault, DefaultServerLogMaxBytes)
	}
}

func TestSetServerLogMaxBytesRecordsRuntimeChange(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Cleanup(func() {
		Close()
		SetServerLogMaxBytes(DefaultServerLogMaxBytes)
	})
	SetServerLogMaxBytes(DefaultServerLogMaxBytes)
	Init(io.Discard, false)

	mu.Lock()
	path := serverLog.CurrentPath()
	mu.Unlock()
	SetServerLogMaxBytes(MinServerLogMaxBytes)
	Close()

	text := readTestLog(t, path)
	if !strings.Contains(text, "OpenedMaxBytes: 67108864") {
		t.Fatalf("首分片没有记录打开时阈值：%q", text)
	}
	want := "previous=67108864 current=8388608"
	if count := strings.Count(text, want); count != 1 {
		t.Fatalf("运行时阈值变更记录出现 %d 次，want 1：%q", count, text)
	}
}

type partialOnceWriter struct {
	target io.Writer
	match  string
	failed bool
}

func (w *partialOnceWriter) Write(p []byte) (int, error) {
	if !w.failed && strings.Contains(string(p), w.match) {
		w.failed = true
		half := len(p) / 2
		n, writeErr := w.target.Write(p[:half])
		return n, errors.Join(errors.New("injected partial write"), writeErr)
	}
	return w.target.Write(p)
}

func readTestLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

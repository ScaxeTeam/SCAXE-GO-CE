package logger

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	rdebug "runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

const (
	CategoryServer = "SERVER"
	CategoryPlayer = "PLAYER"
	CategoryPacket = "PACKET"
	CategoryDebug  = "DEBUG"
	CategoryError  = "ERROR"
	CategoryWarn   = "WARN"
)

const (
	DefaultProxyCaptureDuration = 5 * time.Minute
	MaxProxyCaptureDuration     = 15 * time.Minute
	DefaultProxyCaptureMaxBytes = 64 << 20
	MaxProxyCaptureMaxBytes     = 256 << 20
)

const (
	colorReset   = "\033[0m"
	colorRed     = "\033[31m"
	colorGreen   = "\033[32m"
	colorYellow  = "\033[33m"
	colorBlue    = "\033[34m"
	colorMagenta = "\033[35m"
	colorCyan    = "\033[36m"
	colorWhite   = "\033[37m"
	colorGray    = "\033[90m"
	colorBold    = "\033[1m"
)

var (
	mu           sync.Mutex
	output       io.Writer = os.Stdout
	serverLog    *rotatingLogWriter
	crashFile    *os.File
	fileOutput   io.Writer
	logFileLimit uint64 = DefaultServerLogMaxBytes
	debugEnabled atomic.Bool
	colorEnabled atomic.Bool
	initialized  bool = false
	ansiRegex         = regexp.MustCompile(`\x1b\[[0-9;]*m`)

	// 高频代理追踪默认关闭，热路径只付出一次原子读取，不争用日志互斥锁。
	proxyDebugEnabled atomic.Bool
	packetEnabled     atomic.Bool
	debugRaknet       atomic.Bool
	debugPacket       atomic.Bool
	debugLevel        atomic.Bool
	debugEntity       atomic.Bool
	debugPlayer       atomic.Bool
	proxyCaptureGen   atomic.Uint64
	proxyCaptureTimer *time.Timer
	proxyCaptureBytes uint64
	proxyCaptureLines uint64
	proxyCaptureLimit uint64
)

func init() {
	colorEnabled.Store(true)
}

func Init(out io.Writer, debug bool) {
	mu.Lock()
	defer mu.Unlock()

	if proxyDebugEnabled.Load() && fileOutput != nil {
		writeFileLocked(formatProxyLine("--- Proxy capture stopped",
			"reason", "logger-reinit",
			"lines", proxyCaptureLines,
			"bytes", proxyCaptureBytes))
	}
	rdebug.SetCrashOutput(nil, rdebug.CrashOptions{})
	if serverLog != nil {
		if err := serverLog.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to close previous server log: %v\n", err)
		}
		serverLog = nil
	}
	fileOutput = nil
	if crashFile != nil {
		crashFile.Close()
		crashFile = nil
	}
	output = out
	debugEnabled.Store(debug)
	packetEnabled.Store(false)
	debugRaknet.Store(debug)
	debugPacket.Store(debug)
	debugLevel.Store(debug)
	debugEntity.Store(debug)
	debugPlayer.Store(debug)
	proxyDebugEnabled.Store(false)
	proxyCaptureGen.Add(1)
	if proxyCaptureTimer != nil {
		proxyCaptureTimer.Stop()
		proxyCaptureTimer = nil
	}
	proxyCaptureBytes = 0
	proxyCaptureLines = 0
	proxyCaptureLimit = 0

	if runtime.GOOS == "windows" {
		enableWindowsVT()
	}

	logsDir := "logs"
	if err := os.MkdirAll(logsDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create logs directory: %v\n", err)
	} else {

		timestamp := time.Now().Format("2006-01-02_15-04-05")
		var err error
		serverLog, err = newRotatingLogWriter(logsDir, logFileLimit, time.Now)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create log file: %v\n", err)
		} else {
			fileOutput = serverLog
		}

		crashPath := filepath.Join(logsDir, fmt.Sprintf("crash_%s.log", timestamp))
		crashFile, err = os.OpenFile(crashPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create crash log file: %v\n", err)
		} else {
			fmt.Fprintf(crashFile, "=== SCAXE-GO Crash Log ===\n")
			fmt.Fprintf(crashFile, "Started: %s\n", time.Now().Format(time.RFC3339))
			fmt.Fprintf(crashFile, "===========================\n\n")
			if err := rdebug.SetCrashOutput(crashFile, rdebug.CrashOptions{}); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to configure crash log file: %v\n", err)
			}
		}
	}

	initialized = true
}

func SetDebug(enabled bool) {
	debugEnabled.Store(enabled)
	debugRaknet.Store(enabled)
	debugPacket.Store(enabled)
	debugLevel.Store(enabled)
	debugEntity.Store(enabled)
	debugPlayer.Store(enabled)
}

func SetDebugRaknet(v bool) { debugRaknet.Store(v) }
func SetDebugPacket(v bool) { debugPacket.Store(v) }
func SetDebugLevel(v bool)  { debugLevel.Store(v) }
func SetDebugEntity(v bool) { debugEntity.Store(v) }
func SetDebugPlayer(v bool) { debugPlayer.Store(v) }

func IsProxyDebugEnabled() bool {
	return proxyDebugEnabled.Load()
}

func IsDebugPacketEnabled() bool {
	return debugPacket.Load() && proxyDebugEnabled.Load()
}

func IsDebugRaknetEnabled() bool {
	return debugRaknet.Load() && proxyDebugEnabled.Load()
}

func StartProxyCapture(duration time.Duration, maxBytes uint64) bool {
	if duration <= 0 {
		duration = DefaultProxyCaptureDuration
	}
	if duration > MaxProxyCaptureDuration {
		duration = MaxProxyCaptureDuration
	}
	if maxBytes == 0 {
		maxBytes = DefaultProxyCaptureMaxBytes
	}
	if maxBytes > MaxProxyCaptureMaxBytes {
		maxBytes = MaxProxyCaptureMaxBytes
	}

	mu.Lock()
	if proxyDebugEnabled.Load() && fileOutput != nil {
		writeFileLocked(formatProxyLine("--- Proxy capture stopped",
			"reason", "replaced",
			"lines", proxyCaptureLines,
			"bytes", proxyCaptureBytes))
	}
	proxyDebugEnabled.Store(false)
	generation := proxyCaptureGen.Add(1)
	if proxyCaptureTimer != nil {
		proxyCaptureTimer.Stop()
		proxyCaptureTimer = nil
	}
	if fileOutput == nil {
		proxyCaptureBytes = 0
		proxyCaptureLines = 0
		proxyCaptureLimit = 0
		mu.Unlock()
		return false
	}
	proxyCaptureBytes = 0
	proxyCaptureLines = 0
	proxyCaptureLimit = maxBytes
	writeFileLocked(formatProxyLine("+++ Proxy capture started",
		"durationSeconds", int64(duration/time.Second),
		"maxBytes", maxBytes))
	proxyDebugEnabled.Store(true)
	proxyCaptureTimer = time.AfterFunc(duration, func() {
		stopProxyCapture(generation, "duration-limit")
	})
	mu.Unlock()
	return true
}

func StopProxyCapture() bool {
	return stopProxyCapture(proxyCaptureGen.Load(), "manual")
}

func stopProxyCapture(generation uint64, reason string) bool {
	mu.Lock()
	if generation != proxyCaptureGen.Load() || !proxyDebugEnabled.Load() {
		mu.Unlock()
		return false
	}
	if proxyCaptureTimer != nil {
		proxyCaptureTimer.Stop()
		proxyCaptureTimer = nil
	}
	bytesWritten := proxyCaptureBytes
	linesWritten := proxyCaptureLines
	if fileOutput != nil {
		writeFileLocked(formatProxyLine("--- Proxy capture stopped",
			"reason", reason,
			"lines", linesWritten,
			"bytes", bytesWritten))
	}
	proxyCaptureGen.Add(1)
	proxyDebugEnabled.Store(false)
	mu.Unlock()
	return true
}

func SetPacketLogging(enabled bool) {
	packetEnabled.Store(enabled)
}

// SetServerLogMaxBytes 调整当前进程后续 server 日志分片的大小上限。
// 配置在 logger.Init 之后加载，因此该方法既保存下次 Init 的值，也立即应用到
// 已打开分片；若当前分片已经超过新上限，会在下一条完整日志记录前轮转。
func SetServerLogMaxBytes(maxBytes uint64) {
	if maxBytes == 0 {
		maxBytes = DefaultServerLogMaxBytes
	}
	if maxBytes < MinServerLogMaxBytes {
		maxBytes = MinServerLogMaxBytes
	}
	if maxBytes > MaxServerLogMaxBytes {
		maxBytes = MaxServerLogMaxBytes
	}
	mu.Lock()
	logFileLimit = maxBytes
	if serverLog != nil {
		previous := serverLog.maxBytes
		serverLog.SetMaxBytes(maxBytes)
		if previous != maxBytes {
			writeFileLocked(fmt.Sprintf(
				"=== Server log max bytes changed: %s previous=%d current=%d ===\n",
				time.Now().Format(time.RFC3339Nano),
				previous,
				maxBytes,
			))
		}
	}
	mu.Unlock()
}

func IsPacketLoggingEnabled() bool {
	return packetEnabled.Load() && proxyDebugEnabled.Load()
}

func SetColor(enabled bool) {
	colorEnabled.Store(enabled)
}

func Close() {
	mu.Lock()
	defer mu.Unlock()
	if proxyDebugEnabled.Load() && fileOutput != nil {
		writeFileLocked(formatProxyLine("--- Proxy capture stopped",
			"reason", "logger-close",
			"lines", proxyCaptureLines,
			"bytes", proxyCaptureBytes))
	}
	proxyDebugEnabled.Store(false)
	proxyCaptureGen.Add(1)
	if proxyCaptureTimer != nil {
		proxyCaptureTimer.Stop()
		proxyCaptureTimer = nil
	}
	rdebug.SetCrashOutput(nil, rdebug.CrashOptions{})
	if serverLog != nil {
		trailer := fmt.Sprintf(
			"\n===========================\nStopped: %s\n=== End of Log ===\n",
			time.Now().Format(time.RFC3339Nano),
		)
		if err := serverLog.CloseWithTrailer(trailer); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to close server log: %v\n", err)
		}
		serverLog = nil
		fileOutput = nil
	}
	if crashFile != nil {
		crashFile.Close()
		crashFile = nil
	}
}

func stripANSI(text string) string {
	return ansiRegex.ReplaceAllString(text, "")
}

func IsDebugEnabled() bool {
	return debugEnabled.Load()
}

func timestamp() string {
	return time.Now().Format("15:04:05")
}

func colorize(color, text string) string {
	if colorEnabled.Load() {
		return color + text + colorReset
	}
	return text
}

func formatLog(category, color, msg string, args ...any) string {
	ts := colorize(colorGray, timestamp())
	cat := colorize(color, fmt.Sprintf("[%s]", category))

	fullMsg := msg
	if len(args) > 0 {

		for i := 0; i+1 < len(args); i += 2 {
			key := fmt.Sprintf("%v", args[i])
			val := fmt.Sprintf("%v", args[i+1])
			fullMsg += fmt.Sprintf(" %s=%s", colorize(colorCyan, key), val)
		}

		if len(args)%2 == 1 {
			fullMsg += fmt.Sprintf(" %v", args[len(args)-1])
		}
	}

	return fmt.Sprintf("%s %s %s\n", ts, cat, fullMsg)
}

func write(text string) {
	mu.Lock()
	defer mu.Unlock()

	fmt.Fprint(output, text)

	if fileOutput != nil {
		writeFileLocked(stripANSI(text))
	}
}

// writeFileLocked 是 server 日志的唯一写入口。调用方必须持有 mu。
// 这样普通日志、ProxyEvent、capture 标记和 trace 共用同一轮转边界，不会有
// 某一类日志绕过分片限制。返回规范化后的实际写入字节数，让 capture 统计
// 只描述已经交给文件系统的内容；轮转失败时继续保留旧文件并把错误暴露到
// stderr。
func writeFileLocked(text string) (int, error) {
	if fileOutput == nil {
		return 0, nil
	}
	n, err := io.WriteString(fileOutput, text)
	if n < 0 || n > len(text) {
		invalidN := n
		// 违反 io.Writer 合约时无法知道真实落盘量，保守记为 0 并停止
		// capture，不能把不可信的超长返回值当成一条完整记录。
		n = 0
		err = fmt.Errorf(
			"invalid write count %d for %d bytes: %w",
			invalidN,
			len(text),
			io.ErrShortWrite,
		)
	} else if n != len(text) && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to write server log: %v\n", err)
	}
	return n, err
}

func Server(msg string, args ...any) {
	text := formatLog(CategoryServer, colorGreen+colorBold, msg, args...)
	write(text)
}

func Player(msg string, args ...any) {
	text := formatLog(CategoryPlayer, colorCyan+colorBold, msg, args...)
	write(text)
}

func PlayerJoin(username, address string, protocol int) {
	msg := fmt.Sprintf("%s joined", colorize(colorGreen+colorBold, username))
	text := formatLog(CategoryPlayer, colorCyan+colorBold, msg, "address", address, "protocol", protocol)
	write(text)
}

func PlayerLeave(username, reason string) {
	msg := fmt.Sprintf("%s left", colorize(colorYellow, username))
	text := formatLog(CategoryPlayer, colorCyan+colorBold, msg, "reason", reason)
	write(text)
}

func PacketIn(packetName string, from string, args ...any) {
	if !IsPacketLoggingEnabled() {
		return
	}
	fields := []any{"packet", packetName, "from", from}
	fields = append(fields, args...)
	ProxyDebug("<<< PACKET IN", fields...)
}

func PacketOut(packetName string, to string, args ...any) {
	if !IsPacketLoggingEnabled() {
		return
	}
	fields := []any{"packet", packetName, "to", to}
	fields = append(fields, args...)
	ProxyDebug(">>> PACKET OUT", fields...)
}

func Info(msg string, args ...any) {
	text := formatLog("INFO", colorWhite, msg, args...)
	write(text)
}

func Warn(msg string, args ...any) {
	text := formatLog(CategoryWarn, colorYellow, msg, args...)
	write(text)
}

func Error(msg string, args ...any) {
	text := formatLog(CategoryError, colorRed+colorBold, msg, args...)
	write(text)
}

func Debug(msg string, args ...any) {
	if !debugEnabled.Load() {
		return
	}
	text := formatLog(CategoryDebug, colorGray, msg, args...)
	write(text)
}

func DebugRaknet(msg string, args ...any) {
	if !IsDebugRaknetEnabled() {
		return
	}
	ProxyDebug("[RAKNET] "+msg, args...)
}

func DebugPacket(msg string, args ...any) {
	if !IsDebugPacketEnabled() {
		return
	}
	ProxyDebug("[PACKET] "+msg, args...)
}

func DebugLevel(msg string, args ...any) {
	if !debugLevel.Load() || !proxyDebugEnabled.Load() {
		return
	}
	ProxyDebug("[LEVEL] "+msg, args...)
}

func DebugEntity(msg string, args ...any) {
	if !debugEntity.Load() || !proxyDebugEnabled.Load() {
		return
	}
	ProxyDebug("[ENTITY] "+msg, args...)
}

func DebugPlayer(msg string, args ...any) {
	if !debugPlayer.Load() || !proxyDebugEnabled.Load() {
		return
	}
	ProxyDebug("[PLAYER] "+msg, args...)
}

func ProxyDebug(msg string, args ...any) {
	if !proxyDebugEnabled.Load() {
		return
	}
	generation := proxyCaptureGen.Load()

	mu.Lock()
	if generation != proxyCaptureGen.Load() || !proxyDebugEnabled.Load() || fileOutput == nil {
		mu.Unlock()
		return
	}
	line := formatProxyLine(msg, args...)
	lineBytes := uint64(len(line))
	if proxyCaptureBytes+lineBytes > proxyCaptureLimit {
		if proxyCaptureTimer != nil {
			proxyCaptureTimer.Stop()
			proxyCaptureTimer = nil
		}
		writeFileLocked(formatProxyLine("--- Proxy capture stopped",
			"reason", "byte-limit",
			"lines", proxyCaptureLines,
			"bytes", proxyCaptureBytes))
		proxyCaptureGen.Add(1)
		proxyDebugEnabled.Store(false)
	} else {
		written, _ := writeFileLocked(line)
		proxyCaptureBytes += uint64(written)
		if written == len(line) {
			proxyCaptureLines++
		}
		if written != len(line) {
			if proxyCaptureTimer != nil {
				proxyCaptureTimer.Stop()
				proxyCaptureTimer = nil
			}
			writeFileLocked(formatProxyLine("--- Proxy capture stopped",
				"reason", "write-failure",
				"lines", proxyCaptureLines,
				"bytes", proxyCaptureBytes))
			proxyCaptureGen.Add(1)
			proxyDebugEnabled.Store(false)
		} else if proxyCaptureBytes >= proxyCaptureLimit {
			if proxyCaptureTimer != nil {
				proxyCaptureTimer.Stop()
				proxyCaptureTimer = nil
			}
			writeFileLocked(formatProxyLine("--- Proxy capture stopped",
				"reason", "byte-limit",
				"lines", proxyCaptureLines,
				"bytes", proxyCaptureBytes))
			proxyCaptureGen.Add(1)
			proxyDebugEnabled.Store(false)
		}
	}
	mu.Unlock()
}

func ProxyEvent(msg string, args ...any) {
	writeProxyLine(msg, args...)
}

func writeProxyLine(msg string, args ...any) {
	mu.Lock()
	defer mu.Unlock()
	if fileOutput == nil {
		return
	}
	writeFileLocked(formatProxyLine(msg, args...))
}

func formatProxyLine(msg string, args ...any) string {
	ts := time.Now().Format("15:04:05.000")
	fullMsg := msg
	if len(args) > 0 {
		for i := 0; i+1 < len(args); i += 2 {
			key := fmt.Sprintf("%v", args[i])
			val := fmt.Sprintf("%v", args[i+1])
			fullMsg += fmt.Sprintf(" %s=%s", key, val)
		}
		if len(args)%2 == 1 {
			fullMsg += fmt.Sprintf(" %v", args[len(args)-1])
		}
	}
	return fmt.Sprintf("%s [PROXY] %s\n", ts, fullMsg)
}

func Banner(serverName, version, address string, maxPlayers int) {
	line := colorize(colorGreen+colorBold, "==============================================================================================")
	art := []struct {
		text  string
		color string
	}{
		{
			text:  `  ____    ____     _     __  __  _____`,
			color: colorGreen + colorBold,
		},
		{
			text:  ` / ___|  / ___|   / \    \ \/ / | ____|`,
			color: colorGreen + colorBold,
		},
		{
			text:  ` \___ \ | |      / _ \    \  /  |  _|`,
			color: colorGreen + colorBold,
		},
		{
			text:  `  ___) || |___  / ___ \   /  \  | |___`,
			color: colorGreen + colorBold,
		},
		{
			text:  ` |____/  \____|/_/   \_\ /_/\_\ |_____|`,
			color: colorGreen + colorBold,
		},
		{
			text:  `   ____    ___   _____  ____      _     _   _  ____  __  __`,
			color: colorYellow + colorBold,
		},
		{
			text:  `  / ___|  / _ \ |_   _||  _ \    / \   | \ | |/ ___| \ \/ /`,
			color: colorYellow + colorBold,
		},
		{
			text:  ` | |  _  | | | |  | |  | |_) |  / _ \  |  \| |\___ \  \  /`,
			color: colorYellow + colorBold,
		},
		{
			text:  ` | |_| | | |_| |  | |  |  _ <  / ___ \ | |\  | ___) | /  \`,
			color: colorYellow + colorBold,
		},
		{
			text:  `  \____|  \___/   |_|  |_| \_\/_/   \_\|_| \_||____/ /_/\_\`,
			color: colorYellow + colorBold,
		},
	}

	write(fmt.Sprintf("\n%s\n", line))
	for _, l := range art {
		write(fmt.Sprintf("%s\n", colorize(l.color, l.text)))
	}
	write(fmt.Sprintf("  %s\n", colorize(colorWhite, version)))
	write(fmt.Sprintf("  %s %s\n", colorize(colorGray, "By"), colorize(colorYellow, "SCAXETeam")))
	write(fmt.Sprintf("  %s\n", colorize(colorGray, "https://github.com/ScaxeTeam/SCAXE-GO")))
	write(fmt.Sprintf("%s\n", line))
	write(fmt.Sprintf("  Server:  %s\n", colorize(colorCyan, serverName)))
	write(fmt.Sprintf("  Address: %s\n", colorize(colorCyan, address)))
	write(fmt.Sprintf("  Max:     %s players\n", colorize(colorCyan, fmt.Sprintf("%d", maxPlayers))))
	write(fmt.Sprintf("%s\n\n", line))
}

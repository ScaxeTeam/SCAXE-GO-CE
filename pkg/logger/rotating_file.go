package logger

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	MinServerLogMaxBytes     = 8 << 20
	DefaultServerLogMaxBytes = 64 << 20
	MaxServerLogMaxBytes     = 256 << 20
	serverLogRotateRetry     = 30 * time.Second
)

// rotatingLogWriter 只限制单个 server 日志分片的大小，不删除任何历史文件。
//
// 轮转按一次 Write 的完整日志记录执行，避免把 UTF-8 文本或 key=value 行从中间
// 截断。单条记录若本身大于上限，会完整写入一个分片，因此文件最多可能超出上限
// 一条记录和很短的轮转标记；这比生成无法阅读、无法逐行统计的半条日志更安全。
//
// 本类型不自行加锁。logger 的全部生产写入都在 mu 下调用它，单元测试则串行调用。
type rotatingLogWriter struct {
	dir      string
	started  time.Time
	runStamp string
	maxBytes uint64
	part     int
	file     *os.File
	path     string
	size     uint64
	records  uint64
	now      func() time.Time
	openFile func(string, int, os.FileMode) (*os.File, error)

	rotateRetryAt time.Time
}

func newRotatingLogWriter(dir string, maxBytes uint64, now func() time.Time) (*rotatingLogWriter, error) {
	if now == nil {
		now = time.Now
	}
	if maxBytes == 0 {
		maxBytes = DefaultServerLogMaxBytes
	}
	if maxBytes < MinServerLogMaxBytes {
		maxBytes = MinServerLogMaxBytes
	}
	if maxBytes > MaxServerLogMaxBytes {
		maxBytes = MaxServerLogMaxBytes
	}

	started := now()
	writer := &rotatingLogWriter{
		dir:      dir,
		started:  started,
		runStamp: started.Format("2006-01-02_15-04-05.000"),
		maxBytes: maxBytes,
		now:      now,
		openFile: os.OpenFile,
	}
	file, path, part, size, err := writer.openPart(1, started)
	if err != nil {
		return nil, err
	}
	writer.file = file
	writer.path = path
	writer.part = part
	writer.size = size
	return writer, nil
}

func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if w == nil || w.file == nil {
		return 0, os.ErrClosed
	}

	var rotateErr error
	if w.records > 0 && w.maxBytes > 0 && w.size+uint64(len(p)) > w.maxBytes {
		opened := w.now()
		if w.rotateRetryAt.IsZero() || !opened.Before(w.rotateRetryAt) {
			oldPart := w.part
			rotateErr = w.rotate(opened)
			if rotateErr != nil && w.part == oldPart {
				// 创建下一分片失败时继续写旧文件，并把重试限制为每 30 秒
				// 一次，避免磁盘故障把每条日志退化成一次 OpenFile。
				w.rotateRetryAt = opened.Add(serverLogRotateRetry)
			} else {
				w.rotateRetryAt = time.Time{}
			}
		}
	}

	n, writeErr := w.file.Write(p)
	w.size += uint64(n)
	if n > 0 {
		w.records++
	}
	if writeErr != nil {
		if rotateErr != nil {
			return n, errors.Join(rotateErr, writeErr)
		}
		return n, writeErr
	}
	if rotateErr != nil {
		// 新分片创建失败时继续写旧文件，优先保住诊断证据，同时把轮转错误
		// 返回给 logger，由 logger 输出到 stderr。此时文件可能超过配置上限。
		return n, rotateErr
	}
	return n, nil
}

func (w *rotatingLogWriter) SetMaxBytes(maxBytes uint64) {
	if w == nil {
		return
	}
	if maxBytes == 0 {
		maxBytes = DefaultServerLogMaxBytes
	}
	if maxBytes > MaxServerLogMaxBytes {
		maxBytes = MaxServerLogMaxBytes
	}
	w.maxBytes = maxBytes
}

func (w *rotatingLogWriter) CurrentPath() string {
	if w == nil {
		return ""
	}
	return w.path
}

func (w *rotatingLogWriter) CurrentFile() *os.File {
	if w == nil {
		return nil
	}
	return w.file
}

func (w *rotatingLogWriter) CloseWithTrailer(trailer string) error {
	if w == nil || w.file == nil {
		return nil
	}
	var writeErr error
	if trailer != "" {
		n, err := w.file.WriteString(trailer)
		w.size += uint64(n)
		writeErr = err
	}
	closeErr := w.file.Close()
	w.file = nil
	return errors.Join(writeErr, closeErr)
}

func (w *rotatingLogWriter) Close() error {
	if w == nil || w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *rotatingLogWriter) rotate(opened time.Time) error {
	nextFile, nextPath, nextPart, nextSize, err := w.openPart(w.part+1, opened)
	if err != nil {
		return fmt.Errorf("open next server log part: %w", err)
	}

	trailer := fmt.Sprintf(
		"\n=== Log rotated: %s nextPart=%d ===\n",
		opened.Format(time.RFC3339Nano),
		nextPart,
	)
	_, trailerErr := w.file.WriteString(trailer)
	closeErr := w.file.Close()

	w.file = nextFile
	w.path = nextPath
	w.part = nextPart
	w.size = nextSize
	w.records = 0
	return errors.Join(trailerErr, closeErr)
}

func (w *rotatingLogWriter) openPart(firstPart int, opened time.Time) (*os.File, string, int, uint64, error) {
	for part := firstPart; part < firstPart+10000; part++ {
		path := w.partPath(part)
		file, err := w.openFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return nil, "", 0, 0, err
		}

		header := fmt.Sprintf(
			"=== SCAXE-GO Server Log ===\nStarted: %s\nOpened: %s\nPart: %d\nOpenedMaxBytes: %d\n===========================\n\n",
			w.started.Format(time.RFC3339Nano),
			opened.Format(time.RFC3339Nano),
			part,
			w.maxBytes,
		)
		n, writeErr := file.WriteString(header)
		if writeErr != nil {
			_ = file.Close()
			return nil, "", 0, uint64(n), writeErr
		}
		return file, path, part, uint64(n), nil
	}
	return nil, "", 0, 0, fmt.Errorf("no free server log part name for run %s", w.runStamp)
}

func (w *rotatingLogWriter) partPath(part int) string {
	name := fmt.Sprintf("server_%s_part%04d.log", w.runStamp, part)
	return filepath.Join(w.dir, name)
}

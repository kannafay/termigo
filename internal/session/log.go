package session

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kannafay/termigo/internal/storage"
)

// LogPicker asks the user to choose a destination path via a native save dialog.
type LogPicker func(defaultName string, english bool) (string, error)

const maxExportLogSize = 32 << 20

type sessionLogger struct {
	mu       sync.Mutex
	path     string
	file     *os.File
	buf      *bufio.Writer
	stripper ansiStripper
	closed   bool
}

func newSessionLogger(path string, now time.Time) (*sessionLogger, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return nil, err
	}
	buf := bufio.NewWriterSize(file, 16<<10)
	if _, err := fmt.Fprintf(buf, "--- Termigo session log started: %s ---\n", now.Format(time.RFC3339)); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := buf.Flush(); err != nil {
		_ = file.Close()
		return nil, err
	}
	return &sessionLogger{path: path, file: file, buf: buf}, nil
}

func (l *sessionLogger) write(data []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || len(data) == 0 {
		return nil
	}
	clean := l.stripper.Filter(data)
	if len(clean) == 0 {
		return nil
	}
	if _, err := l.buf.Write(clean); err != nil {
		_ = l.closeLocked(false)
		return err
	}
	if bytes.IndexByte(clean, '\n') >= 0 {
		if err := l.buf.Flush(); err != nil {
			_ = l.closeLocked(false)
			return err
		}
	}
	return nil
}

func (l *sessionLogger) close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closeLocked(true)
}

func (l *sessionLogger) closeLocked(footer bool) error {
	if l.closed {
		return nil
	}
	l.closed = true
	var firstErr error
	if footer {
		_, err := fmt.Fprintf(l.buf, "\n--- Termigo session log ended: %s ---\n", time.Now().Format(time.RFC3339))
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if err := l.buf.Flush(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := l.file.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

type ansiState uint8

const (
	ansiText ansiState = iota
	ansiEsc
	ansiCSI
	ansiOSC
	ansiOSCEsc
	ansiCharset
)

// ansiStripper removes VT/ANSI terminal escape sequences across arbitrary chunk
// boundaries while keeping UTF-8 text, tabs, and normalized newlines intact.
type ansiStripper struct {
	state ansiState
}

func (s *ansiStripper) Filter(input []byte) []byte {
	out := make([]byte, 0, len(input))
	for _, b := range input {
		switch s.state {
		case ansiText:
			switch {
			case b == 0x1b:
				s.state = ansiEsc
			case b == '\n' || b == '\t':
				out = append(out, b)
			case b >= 0x20 && b != 0x7f:
				out = append(out, b)
			}
		case ansiEsc:
			switch b {
			case '[':
				s.state = ansiCSI
			case ']':
				s.state = ansiOSC
			case '(', ')', '*', '+':
				s.state = ansiCharset
			default:
				s.state = ansiText
			}
		case ansiCSI:
			if b >= 0x40 && b <= 0x7e {
				s.state = ansiText
			}
		case ansiOSC:
			if b == 0x07 {
				s.state = ansiText
			} else if b == 0x1b {
				s.state = ansiOSCEsc
			}
		case ansiOSCEsc:
			if b == '\\' {
				s.state = ansiText
			} else {
				s.state = ansiOSC
			}
		case ansiCharset:
			s.state = ansiText
		}
	}
	return out
}

func defaultLogName(label string, now time.Time) string {
	var b strings.Builder
	count := 0
	for _, r := range strings.TrimSpace(label) {
		if count >= 48 {
			break
		}
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteByte('-')
		} else {
			b.WriteRune(r)
		}
		count++
	}
	name := strings.Trim(b.String(), ". -")
	if name == "" {
		name = "termigo"
	}
	return fmt.Sprintf("%s-%s.log", name, now.Format("20060102-150405"))
}

func validateLogPath(profileDir, path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if filepath.Ext(path) == "" {
		path += ".log"
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("目标文件已存在，请明确选择要替换的日志文件")
		}
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".log" && ext != ".txt" {
		return "", errors.New("请选择 .log 或 .txt 日志文件")
	}
	dir := filepath.Dir(path)
	target, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if profileDir != "" {
		if profile, err := os.Stat(profileDir); err == nil && os.SameFile(target, profile) {
			return "", errors.New("请将日志保存到应用数据目录之外")
		}
	}
	return path, nil
}

// StartLog asks the user for a destination path and begins streaming terminal output to it.
func (s *terminalService) StartLog(id, label string, english bool) (string, error) {
	t := s.sessions.terminal(id)
	if t == nil {
		return "", errors.New("会话已关闭")
	}
	if s.pickLog == nil {
		return "", errors.New("无法打开保存日志窗口")
	}
	if existing := t.logPath(); existing != "" {
		return existing, nil
	}
	picked, err := s.pickLog(defaultLogName(label, time.Now()), english)
	if err != nil || picked == "" {
		return "", err
	}
	path, err := validateLogPath(s.sessions.directory, picked)
	if err != nil || path == "" {
		return "", err
	}
	logger, err := newSessionLogger(path, time.Now())
	if err != nil {
		return "", fmt.Errorf("无法创建日志文件: %w", err)
	}
	if !t.attachLogger(logger) {
		_ = logger.close()
		if existing := t.logPath(); existing != "" {
			return existing, nil
		}
		return "", errors.New("会话已关闭")
	}
	return path, nil
}

// StopLog flushes and closes any active session log file.
func (s *terminalService) StopLog(id string) error {
	t := s.sessions.terminal(id)
	if t == nil {
		return nil
	}
	return t.closeLog()
}

// ExportLog writes the current terminal scrollback buffer to a user-selected file.
func (s *terminalService) ExportLog(label, content string, english bool) (string, error) {
	if len(content) > maxExportLogSize {
		return "", errors.New("导出内容超过 32 MiB 上限")
	}
	if s.pickLog == nil {
		return "", errors.New("无法打开保存日志窗口")
	}
	picked, err := s.pickLog(defaultLogName(label, time.Now()), english)
	if err != nil || picked == "" {
		return "", err
	}
	path, err := validateLogPath(s.sessions.directory, picked)
	if err != nil || path == "" {
		return "", err
	}
	err = storage.Replace(path, ".termigo-log-*.tmp", func(w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("无法写入日志文件: %w", err)
	}
	return path, nil
}

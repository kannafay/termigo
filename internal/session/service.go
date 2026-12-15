// Package session connects one desktop tab to one pseudo-terminal.
package session

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	pty "github.com/aymanbagabas/go-pty"
	"github.com/kannafay/termigo/internal/host"
)

type Service struct {
	mu        sync.Mutex
	trustMu   sync.Mutex
	book      *host.Service
	directory string
	tabs      map[string]*terminal
	stopped   bool
}

func New(book *host.Service, directory string) *Service {
	return &Service{book: book, directory: directory, tabs: make(map[string]*terminal)}
}

func (s *Service) command(target *host.Host) (string, []string, error) {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if !filepath.IsAbs(system) {
		return "", nil, errors.New("无法定位 Windows 系统目录")
	}
	if target == nil {
		return filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), []string{"-NoLogo", "-NoProfile"}, nil
	}
	h := *target
	if h.ID != "" {
		var err error
		h, err = s.book.Lookup(h.ID)
		if err != nil {
			return "", nil, err
		}
	}
	h, err := host.Normalize(h)
	if err != nil {
		return "", nil, err
	}
	if h.HasSecret {
		return "", nil, errors.New("主机已保存凭据，请从主机库重新打开")
	}
	ssh := filepath.Join(system, "OpenSSH", "ssh.exe")
	if _, err := os.Stat(ssh); err != nil {
		return "", nil, errors.New("未找到 Windows OpenSSH 客户端，请在系统可选功能中安装")
	}
	// Keep host-key decisions per profile, never evaluate an interpolated shell command.
	known := strings.ReplaceAll(filepath.ToSlash(filepath.Join(s.directory, "known_hosts")), "%", "%%")
	args := []string{
		"-F", "none", "-o", `UserKnownHostsFile="` + known + `"`,
		"-o", "StrictHostKeyChecking=ask",
	}
	switch h.Auth {
	case host.AuthPassword:
		args = append(args, "-o", "PreferredAuthentications=password,keyboard-interactive")
	case host.AuthKey:
		info, err := os.Stat(h.IdentityFile)
		if err != nil || !info.Mode().IsRegular() {
			return "", nil, errors.New("无法读取私钥文件，请在主机设置中重新选择")
		}
		args = append(args,
			"-o", "PreferredAuthentications=publickey",
			"-o", "IdentitiesOnly=yes", "-i", h.IdentityFile,
		)
	}
	args = append(args, "-p", strconv.Itoa(h.Port), "-l", h.User, "--", h.Address)
	return ssh, args, nil
}

// Open starts an explicit local shell for a nil target, or an SSH client.
func (s *Service) Open(target *host.Host, cols, rows int) (string, error) {
	program, args, err := s.command(target)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return "", errors.New("应用正在退出")
	}
	term, err := start(program, args, cols, rows)
	if err != nil {
		return "", fmt.Errorf("启动终端失败: %w", err)
	}
	id := rand.Text()
	s.tabs[id] = term
	return id, nil
}

func (s *Service) get(id string) *terminal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tabs[id]
}

// Read returns one chunk at a time. The renderer controls the rate and xterm
// decodes UTF-8 across chunk boundaries. An empty result means EOF.
func (s *Service) Read(ctx context.Context, id string) (string, error) {
	t := s.get(id)
	if t == nil {
		return "", nil
	}
	select {
	case data := <-t.out:
		return data, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (s *Service) Write(id, input string) error {
	t := s.get(id)
	if t == nil {
		return errors.New("会话已关闭")
	}
	_, err := t.console.Write([]byte(input))
	return err
}

func (s *Service) Resize(id string, cols, rows int) error {
	t := s.get(id)
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.exited {
		return nil
	}
	return t.console.Resize(clamp(cols), clamp(rows))
}

func (s *Service) Close(id string) {
	s.mu.Lock()
	t := s.tabs[id]
	delete(s.tabs, id)
	s.mu.Unlock()
	if t != nil {
		t.stop()
	}
}

//wails:ignore
func (s *Service) Shutdown() {
	s.mu.Lock()
	s.stopped = true
	tabs := s.tabs
	s.tabs = make(map[string]*terminal)
	s.mu.Unlock()
	for _, t := range tabs {
		t.stop()
	}
}

func clamp(n int) int { return max(2, min(n, 1000)) }

type console interface {
	io.Writer
	Resize(cols, rows int) error
}

type terminal struct {
	console console
	kill    func() error
	out     chan string
	cancel  chan struct{}
	done    chan struct{}
	mu      sync.Mutex
	exited  bool
}

func newTerminal(c console, kill func() error) *terminal {
	return &terminal{
		console: c, kill: kill, out: make(chan string, 16),
		cancel: make(chan struct{}), done: make(chan struct{}),
	}
}

func start(program string, args []string, cols, rows int) (*terminal, error) {
	console, err := pty.New()
	if err != nil {
		return nil, err
	}
	if err := console.Resize(clamp(cols), clamp(rows)); err != nil {
		console.Close()
		return nil, err
	}
	cmd := console.Command(program, args...)
	cmd.Dir, err = os.UserHomeDir()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		console.Close()
		return nil, err
	}
	t := newTerminal(console, cmd.Process.Kill)
	go t.pump(console)
	go func() {
		_ = cmd.Wait()
		t.mu.Lock()
		t.exited = true
		t.mu.Unlock()
		_ = console.Close()
		close(t.done)
	}()
	return t, nil
}

func (t *terminal) pump(r io.Reader) {
	defer close(t.out)
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			_, _ = t.Write(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// Write streams PTY output to the renderer, including concurrent SSH stderr.
func (t *terminal) Write(data []byte) (int, error) {
	select {
	case t.out <- base64.StdEncoding.EncodeToString(data):
	case <-t.cancel: // Drain outstanding output during shutdown.
	}
	return len(data), nil
}

func (t *terminal) stop() {
	close(t.cancel)
	_ = t.kill()
	<-t.done
}

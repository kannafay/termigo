// Package session manages terminal and SFTP connections.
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
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	pty "github.com/aymanbagabas/go-pty"
	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh/knownhosts"
)

type connection interface{ stop() }

type Service struct {
	mu        sync.Mutex
	trustMu   sync.Mutex
	book      *host.Service
	directory string
	tabs      map[string]connection
	pending   map[string]context.CancelFunc
	stopped   bool
}

func New(book *host.Service, directory string) *Service {
	return &Service{
		book: book, directory: directory,
		tabs: make(map[string]connection), pending: make(map[string]context.CancelFunc),
	}
}

// Never redirect a pending login (including a proxy password) after a host edit.
func (s *Service) resolve(target *host.Host) (*host.Host, error) {
	if target == nil {
		return nil, nil
	}
	h, err := host.Normalize(*target)
	if err != nil {
		return nil, err
	}
	if h.ID == "" {
		if h.HasSecret {
			return nil, host.ErrNotFound
		}
		return &h, nil
	}
	saved, err := s.book.Lookup(h.ID)
	if err != nil {
		return nil, err
	}
	if !sameConnection(saved, h) {
		return nil, errors.New("主机信息已更改，请从主机库重新打开")
	}
	return &saved, nil
}

// Ignore cosmetic edits, but never apply a changed route or forwarding rule
// to a pending login or a reconnect from an existing tab.
func sameConnection(a, b host.Host) bool {
	return a.ID == b.ID && a.Address == b.Address && a.Port == b.Port && a.User == b.User &&
		a.Auth == b.Auth && a.HasSecret == b.HasSecret && a.KeyFingerprint == b.KeyFingerprint &&
		a.IdentityFile == b.IdentityFile && a.Proxy == b.Proxy && a.JumpID == b.JumpID &&
		slices.Equal(a.Forwards, b.Forwards)
}

func (s *Service) command(target *host.Host, localPort int) (string, []string, error) {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if !filepath.IsAbs(system) {
		return "", nil, errors.New("无法定位 Windows 系统目录")
	}
	if target == nil {
		return filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), []string{"-NoLogo", "-NoProfile"}, nil
	}
	h := *target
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
		"-o", "ServerAliveInterval=" + strconv.Itoa(int(aliveInterval/time.Second)),
		"-o", "ServerAliveCountMax=" + strconv.Itoa(aliveLimit),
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
	if h.Proxy.Type != "" || h.JumpID != "" {
		if localPort == 0 {
			return "", nil, errors.New("代理通道尚未就绪")
		}
		// Trust the real SSH destination, never the ephemeral loopback listener.
		args = append(args, "-o", "HostKeyAlias="+knownhosts.Normalize(destination(h)), "-o", "CheckHostIP=no", "-o", "HostName=127.0.0.1")
		h.Port = localPort
	}
	args = appendForwards(args, h.Forwards)
	args = append(args, "-p", strconv.Itoa(h.Port), "-l", h.User, "--", h.Address)
	return ssh, args, nil
}

type Login struct {
	Attempt       string     `json:"attempt,omitempty"`
	Secret        string     `json:"secret,omitempty"`
	SkipForwards  bool       `json:"skipForwards,omitempty"`
	Confirmed     string     `json:"confirmed,omitempty"`
	ProxyPassword string     `json:"proxyPassword,omitempty"`
	Jump          *host.Host `json:"jump,omitempty"`
	JumpSecret    string     `json:"jumpSecret,omitempty"`
	JumpConfirmed string     `json:"jumpConfirmed,omitempty"`
}

type OpenResult struct {
	ID          string     `json:"id"`
	Step        string     `json:"step"`
	Offline     string     `json:"offline,omitempty"`
	Jump        *host.Host `json:"jump,omitempty"`
	Fingerprint string     `json:"fingerprint"`
}

// Open starts a local shell or SSH session. Pending prompts have no live socket.
func (s *Service) Open(ctx context.Context, target *host.Host, cols, rows int, login Login) (OpenResult, error) {
	return s.open(ctx, target, login, func(ctx context.Context, h, jump *host.Host, login Login) (connection, error) {
		return s.connect(ctx, h, jump, cols, rows, login)
	})
}

type connectFunc func(context.Context, *host.Host, *host.Host, Login) (connection, error)

// Both session types share route validation, login challenges and cancellation.
func (s *Service) open(ctx context.Context, target *host.Host, login Login, connect connectFunc) (OpenResult, error) {
	// The attempt belongs to this call only. It must not turn an initial
	// connection into a reply to a jump-host authentication challenge.
	attempt := login.Attempt
	login.Attempt = ""
	id := rand.Text()
	if attempt == "" {
		attempt = id
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return OpenResult{}, errors.New("应用正在退出")
	}
	if s.pending[attempt] != nil {
		s.mu.Unlock()
		return OpenResult{}, errors.New("连接请求重复")
	}
	s.pending[attempt] = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, attempt)
		s.mu.Unlock()
	}()

	h, err := s.resolve(target)
	if err != nil {
		return OpenResult{}, err
	}
	// Only the original pane owns the listeners. Validate the full saved route
	// first and keep this option out of the jump host's login challenge.
	if login.SkipForwards {
		if h != nil {
			h.Forwards = nil
		}
		login.SkipForwards = false
	}
	jump, err := s.resolveJump(h, login)
	if err != nil {
		return OpenResult{}, err
	}
	if h != nil && (h.HasSecret || jump != nil && jump.HasSecret) {
		state, err := s.book.VaultState()
		if err != nil {
			return OpenResult{}, err
		}
		if state != "open" {
			return OpenResult{Step: "unlock", Jump: jump}, nil
		}
	}
	first := h
	if jump != nil {
		first = jump
	}
	if first != nil && first.Proxy.User != "" && login.ProxyPassword == "" {
		return OpenResult{Step: "proxy", Jump: jump}, nil
	}
	if err := ctx.Err(); err != nil {
		return OpenResult{}, err
	}
	t, err := connect(ctx, h, jump, login)
	if err != nil {
		var challenge *unknownHost
		var offline *dialFailure
		switch {
		case errors.As(err, &offline) && !errors.Is(ctx.Err(), context.Canceled):
			return OpenResult{Offline: err.Error()}, nil
		case errors.As(err, &challenge):
			step := "trust"
			if challenge.jump {
				step = "trustJump"
			}
			return OpenResult{Step: step, Jump: jump, Fingerprint: challenge.fingerprint}, nil
		case errors.Is(err, errFileLogin):
			return OpenResult{Step: "sftp", Jump: jump}, nil
		case errors.Is(err, errPasswordRequired), errors.Is(err, host.ErrPassphrase):
			return OpenResult{Step: "jump", Jump: jump}, nil
		case errors.Is(err, host.ErrLocked):
			return OpenResult{Step: "unlock", Jump: jump}, nil
		default:
			return OpenResult{}, err
		}
	}
	s.mu.Lock()
	if s.stopped || ctx.Err() != nil {
		s.mu.Unlock()
		t.stop()
		return OpenResult{}, errors.New("连接已取消")
	}
	s.tabs[id] = t
	s.mu.Unlock()
	return OpenResult{ID: id, Jump: jump}, nil
}

func (s *Service) connect(ctx context.Context, h, jump *host.Host, cols, rows int, login Login) (*terminal, error) {
	if h == nil || (!h.HasSecret && h.Proxy.Type == "" && jump == nil) {
		return s.openNative(h, cols, rows, 0)
	}
	conn, err := s.dialRoute(ctx, *h, jump, login)
	if err != nil {
		return nil, err
	}
	if h.HasSecret {
		return s.openSecure(ctx, conn, *h, cols, rows, login.Confirmed)
	}
	return s.openRelay(conn, h, cols, rows)
}

func (s *Service) openNative(h *host.Host, cols, rows, localPort int) (*terminal, error) {
	program, args, err := s.command(h, localPort)
	if err != nil {
		return nil, err
	}
	term, err := start(program, args, cols, rows)
	if err != nil {
		return nil, fmt.Errorf("启动终端失败: %w", err)
	}
	return term, nil
}

func (s *Service) get(id string) connection {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tabs[id]
}

type ReadResult struct {
	Data         string `json:"data"`
	Disconnected bool   `json:"disconnected,omitempty"`
}

// An empty chunk is EOF. Only a lost, authenticated SSH transport permits retry.
func (s *Service) Read(ctx context.Context, id string) (ReadResult, error) {
	t, _ := s.get(id).(*terminal)
	if t == nil {
		return ReadResult{}, nil
	}
	select {
	case data, ok := <-t.out:
		// Closing out publishes the exit reason after all buffered output.
		return ReadResult{Data: data, Disconnected: !ok && t.disconnected}, nil
	case <-ctx.Done():
		return ReadResult{}, ctx.Err()
	}
}

func (s *Service) Write(id, input string) error {
	t, _ := s.get(id).(*terminal)
	if t == nil {
		return errors.New("会话已关闭")
	}
	_, err := t.console.Write([]byte(input))
	return err
}

func (s *Service) Resize(id string, cols, rows int) error {
	t, _ := s.get(id).(*terminal)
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

// CancelOpen interrupts a pending dial without discarding the Open response.
// If the connection was already published, the caller closes the returned ID.
func (s *Service) CancelOpen(attempt string) {
	s.mu.Lock()
	cancel := s.pending[attempt]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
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
	for _, cancel := range s.pending {
		cancel()
	}
	tabs := s.tabs
	s.tabs = make(map[string]connection)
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
	console      console
	kill         func() error
	out          chan string
	cancel       chan struct{}
	done         chan struct{}
	mu           sync.Mutex
	exited       bool
	disconnected bool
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
	process, err := startConsoleProcess(console.Fd(), program, args)
	if err != nil {
		console.Close()
		return nil, err
	}
	t := newTerminal(console, process.Kill)
	go t.pump(console)
	go func() {
		if _, err := process.Wait(); err != nil {
			_ = process.Release()
		}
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

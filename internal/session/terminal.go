package session

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	pty "github.com/aymanbagabas/go-pty"
	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type terminalService struct {
	sessions  *connections
	pickLog   LogPicker
	dialAgent agentDialer
}

// Open starts a local shell or SSH session. Pending prompts have no live socket.
func (s *terminalService) Open(ctx context.Context, target *host.Host, cols, rows int, login Login) (OpenResult, error) {
	return s.sessions.open(ctx, target, login, func(ctx context.Context, h *host.Host, jumps []host.Host, login Login) (connection, error) {
		return s.connect(ctx, h, jumps, cols, rows, login)
	})
}

func (s *terminalService) connect(ctx context.Context, h *host.Host, jumps []host.Host, cols, rows int, login Login) (*terminal, error) {
	if h == nil {
		return s.openLocal(login.Shell, cols, rows)
	}
	if !h.UsesStoredCredential() && len(jumps) == 0 {
		p, _, err := s.sessions.effectiveProxy(*h, login.ProxyPassword)
		if err != nil {
			return nil, err
		}
		if p == (host.Proxy{}) {
			return s.openNative(h, cols, rows, 0)
		}
	}
	conn, err := s.sessions.dialRoute(ctx, *h, jumps, login)
	if err != nil {
		return nil, err
	}
	if h.UsesStoredCredential() {
		return s.openSecure(ctx, conn, *h, cols, rows, login.Confirmed)
	}
	return s.openRelay(conn, h, cols, rows)
}

func (s *terminalService) openLocal(shell string, cols, rows int) (*terminal, error) {
	program, args, err := resolveLocalShell(defaultShellEnv(), shell)
	if err != nil {
		return nil, err
	}
	term, err := start(program, args, cols, rows)
	if err != nil {
		return nil, fmt.Errorf("启动终端失败: %w", err)
	}
	term.local = true
	if distro := wslDistroFromSpec(program, args); distro != "" {
		term.wslPath = program
		term.wslDistro = distro
	}
	return term, nil
}

func wslDistroFromSpec(program string, args []string) string {
	if !strings.EqualFold(filepath.Base(program), "wsl.exe") {
		return ""
	}
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-d" && strings.TrimSpace(args[i+1]) != "" {
			return args[i+1]
		}
	}
	return ""
}

func (s *terminalService) openNative(h *host.Host, cols, rows, localPort int) (*terminal, error) {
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

func (s *terminalService) command(target *host.Host, localPort int) (string, []string, error) {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if !filepath.IsAbs(system) {
		return "", nil, errors.New("无法定位 Windows 系统目录")
	}
	if target == nil {
		return filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), []string{"-NoLogo", "-NoProfile"}, nil
	}
	h := *target
	if h.UsesStoredCredential() {
		return "", nil, errors.New("主机已保存凭据，请从主机库重新打开")
	}
	ssh := filepath.Join(system, "OpenSSH", "ssh.exe")
	if _, err := os.Stat(ssh); err != nil {
		return "", nil, errors.New("未找到 Windows OpenSSH 客户端，请在系统可选功能中安装")
	}
	// Keep host-key decisions per profile, never evaluate an interpolated shell command.
	known := strings.ReplaceAll(filepath.ToSlash(filepath.Join(s.sessions.directory, "known_hosts")), "%", "%%")
	args := []string{
		"-F", "none", "-o", `UserKnownHostsFile="` + known + `"`,
		"-o", "StrictHostKeyChecking=ask",
		"-o", "ConnectTimeout=15",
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
	if (h.Proxy.HasCustom() || len(h.JumpChain()) > 0) && localPort == 0 {
		return "", nil, errors.New("代理通道尚未就绪")
	}
	if localPort != 0 {
		// Trust the real SSH destination, never the ephemeral loopback listener.
		args = append(args, "-o", "HostKeyAlias="+knownhosts.Normalize(destination(h)), "-o", "CheckHostIP=no", "-o", "HostName=127.0.0.1")
		h.Port = localPort
	}
	if h.AgentForward {
		args = append(args, "-o", "ForwardAgent=yes")
	}
	args = appendForwards(args, h.Forwards)
	args = append(args, "-p", strconv.Itoa(h.Port), "-l", h.User, "--", h.Address)
	return ssh, args, nil
}

type ReadResult struct {
	Data         string `json:"data"`
	Disconnected bool   `json:"disconnected,omitempty"`
	Handoff      bool   `json:"handoff,omitempty"`
}

// An empty chunk is EOF. Only a lost, authenticated SSH transport permits retry.
func (s *terminalService) Read(ctx context.Context, id string) (ReadResult, error) {
	t := s.sessions.terminal(id)
	if t == nil {
		return ReadResult{}, nil
	}
	sig, stashed, hasStashed := t.prepareRead()
	if hasStashed {
		return ReadResult{Data: stashed}, nil
	}
	select {
	case <-sig:
		return ReadResult{Handoff: true}, nil
	default:
	}
	select {
	case <-sig:
		return ReadResult{Handoff: true}, nil
	case data, ok := <-t.out:
		// If handoff raced with buffered output, preserve the chunk for the target window.
		select {
		case <-sig:
			if ok && data != "" {
				t.stashUnread(data)
			}
			return ReadResult{Handoff: true}, nil
		default:
		}
		// Closing out publishes the exit reason after all buffered output.
		return ReadResult{Data: data, Disconnected: !ok && t.disconnected}, nil
	case <-ctx.Done():
		return ReadResult{}, ctx.Err()
	}
}

func (s *terminalService) Write(id, input string) error {
	t := s.sessions.terminal(id)
	if t == nil {
		return errors.New("会话已关闭")
	}
	// The SSH channel has one writer. Keep stop independent of a blocked send.
	t.inputMu.Lock()
	defer t.inputMu.Unlock()
	select {
	case <-t.cancel:
		return errors.New("会话已关闭")
	default:
	}
	_, err := t.console.Write([]byte(input))
	return err
}

func (s *terminalService) Resize(id string, cols, rows int) error {
	t := s.sessions.terminal(id)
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

func (s *terminalService) ListForwards(id string) ([]LiveForward, error) {
	t := s.sessions.terminal(id)
	if t == nil {
		return nil, errors.New("会话已关闭")
	}
	if t.forwards == nil {
		return nil, errors.New("当前会话不支持运行时端口转发管理")
	}
	return t.forwards.list(), nil
}

func (s *terminalService) AddForward(id string, rule host.Forward) (LiveForward, error) {
	t := s.sessions.terminal(id)
	if t == nil {
		return LiveForward{}, errors.New("会话已关闭")
	}
	if t.forwards == nil {
		return LiveForward{}, errors.New("当前会话不支持运行时端口转发管理")
	}
	return t.forwards.add(rule)
}

func (s *terminalService) ToggleForward(id, ruleID string, active bool) (LiveForward, error) {
	t := s.sessions.terminal(id)
	if t == nil {
		return LiveForward{}, errors.New("会话已关闭")
	}
	if t.forwards == nil {
		return LiveForward{}, errors.New("当前会话不支持运行时端口转发管理")
	}
	return t.forwards.toggle(ruleID, active)
}

func (s *terminalService) RemoveForward(id, ruleID string) error {
	t := s.sessions.terminal(id)
	if t == nil {
		return errors.New("会话已关闭")
	}
	if t.forwards == nil {
		return errors.New("当前会话不支持运行时端口转发管理")
	}
	return t.forwards.remove(ruleID)
}

func clamp(n int) int { return max(2, min(n, 1000)) }

type console interface {
	io.Writer
	Resize(cols, rows int) error
}

type terminal struct {
	console      console
	sshClient    *ssh.Client
	forwards     *forwardManager
	local        bool
	wslPath      string
	wslDistro    string
	kill         func() error
	out          chan string
	cancel       chan struct{}
	done         chan struct{}
	readMu       sync.Mutex
	readCancel   chan struct{}
	unread       []string
	inputMu      sync.Mutex
	monitorMu    sync.Mutex
	monitorState monitorState
	mu           sync.Mutex
	logMu        sync.Mutex
	logger       *sessionLogger
	exited       bool
	disconnected bool
}

func newTerminal(c console, kill func() error) *terminal {
	return &terminal{
		console:    c,
		kill:       kill,
		out:        make(chan string, 64),
		cancel:     make(chan struct{}),
		done:       make(chan struct{}),
		readCancel: make(chan struct{}),
	}
}

func (t *terminal) prepareRead() (<-chan struct{}, string, bool) {
	t.readMu.Lock()
	defer t.readMu.Unlock()
	if len(t.unread) > 0 {
		data := t.unread[0]
		t.unread = t.unread[1:]
		return t.readCancel, data, true
	}
	return t.readCancel, "", false
}

func (t *terminal) stashUnread(data string) {
	t.readMu.Lock()
	t.unread = append(t.unread, data)
	t.readMu.Unlock()
}

func (t *terminal) handoffRead() {
	t.readMu.Lock()
	old := t.readCancel
	t.readCancel = make(chan struct{})
	t.readMu.Unlock()
	if old != nil {
		close(old)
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

const outputChunk = 32 << 10

func (t *terminal) pump(r io.Reader) {
	defer func() {
		_ = t.closeLog()
		close(t.out)
	}()
	buf := make([]byte, outputChunk)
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

// Only reuse the encoding scratch space. Queued strings must stay independent
// when stdout and stderr write concurrently or another tab reuses the buffer.
type encodedChunk [(outputChunk + 2) / 3 * 4]byte

var outputBuffers = sync.Pool{New: func() any { return new(encodedChunk) }}

func encodeOutput(data []byte) string {
	if len(data) > outputChunk {
		return base64.StdEncoding.EncodeToString(data)
	}
	buf := outputBuffers.Get().(*encodedChunk)
	encoded := base64.StdEncoding.AppendEncode(buf[:0], data)
	result := string(encoded)
	clear(encoded)
	outputBuffers.Put(buf)
	return result
}

func (t *terminal) attachLogger(logger *sessionLogger) bool {
	t.mu.Lock()
	exited := t.exited
	t.mu.Unlock()
	if exited {
		return false
	}
	t.logMu.Lock()
	defer t.logMu.Unlock()
	select {
	case <-t.cancel:
		return false
	case <-t.done:
		return false
	default:
	}
	if t.logger != nil {
		return false
	}
	t.logger = logger
	return true
}

func (t *terminal) logPath() string {
	t.logMu.Lock()
	defer t.logMu.Unlock()
	if t.logger == nil {
		return ""
	}
	return t.logger.path
}

func (t *terminal) writeLog(data []byte) {
	t.logMu.Lock()
	logger := t.logger
	t.logMu.Unlock()
	if logger == nil {
		return
	}
	if err := logger.write(data); err != nil {
		t.logMu.Lock()
		if t.logger == logger {
			t.logger = nil
		}
		t.logMu.Unlock()
	}
}

func (t *terminal) closeLog() error {
	t.logMu.Lock()
	logger := t.logger
	t.logger = nil
	t.logMu.Unlock()
	if logger == nil {
		return nil
	}
	return logger.close()
}

// Write streams PTY output to the renderer, including concurrent SSH stderr.
func (t *terminal) Write(data []byte) (int, error) {
	select {
	case <-t.cancel:
		return len(data), nil
	default:
	}
	t.writeLog(data)
	select {
	case t.out <- encodeOutput(data):
	case <-t.cancel: // Drain outstanding output during shutdown.
	}
	return len(data), nil
}

func (t *terminal) stop() {
	close(t.cancel)
	_ = t.kill()
	<-t.done
	_ = t.closeLog()
}

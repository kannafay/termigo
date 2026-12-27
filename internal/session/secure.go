package session

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

const (
	aliveInterval = 30 * time.Second
	aliveLimit    = 3
)

// An SSH channel may close without exit-status while the transport is still
// healthy. Only a failed transport read qualifies as a lost connection.
type monitoredConn struct {
	net.Conn
	lost atomic.Bool
}

func (c *monitoredConn) Read(data []byte) (int, error) {
	n, err := c.Conn.Read(data)
	if err != nil {
		c.lost.Store(true)
	}
	return n, err
}

// A negative reply is still proof of life. Keep at most one request in
// flight and bound it by closing the connection if replies stop arriving.
func keepAlive(client *ssh.Client, done <-chan struct{}, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			expiry := time.AfterFunc(interval*aliveLimit, func() { _ = client.Close() })
			_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
			if !expiry.Stop() {
				return
			}
			if err != nil {
				_ = client.Close()
				return
			}
		}
	}
}

func (s *terminalService) openSecure(ctx context.Context, conn net.Conn, h host.Host, cols, rows int, confirmed string) (*terminal, error) {
	transport := &monitoredConn{Conn: conn}
	client, err := s.sessions.sshClient(ctx, transport, h, confirmed, host.AuthMethods(s.sessions.book, h)...)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	var stopAgent func()
	if h.AgentForward {
		dial := s.dialAgent
		if dial == nil {
			dial = dialLocalAgent
		}
		stopAgent, err = enableAgentForwarding(client, dial)
		if err != nil {
			stop()
			_ = client.Close()
			return nil, err
		}
	}
	closeForwards, err := startForwards(client, h.Forwards)
	if err != nil {
		stop()
		if stopAgent != nil {
			stopAgent()
		}
		return nil, err
	}
	closeSession := func() {
		closeForwards()
		if stopAgent != nil {
			stopAgent()
		}
	}
	t, err := openShell(client, transport, cols, rows, h.AgentForward, closeSession)
	ready := stop()
	if err != nil {
		closeSession()
		return nil, err
	}
	if !ready || ctx.Err() != nil {
		t.stop()
		return nil, errors.New("连接超时或已取消")
	}
	go keepAlive(client, t.done, aliveInterval)
	return t, nil
}

func (s *sshConnector) sshClient(ctx context.Context, conn net.Conn, h host.Host, confirmed string, auth ...ssh.AuthMethod) (*ssh.Client, error) {
	// Prefer the same common host key as Windows OpenSSH.
	config := &ssh.ClientConfig{
		User: h.User, Auth: auth,
		HostKeyCallback: s.verifyHost(confirmed),
		HostKeyAlgorithms: []string{
			ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384,
			ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256,
		},
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	link, channels, requests, err := ssh.NewClientConn(conn, destination(h), config)
	ready := stop()
	if err != nil {
		var challenge *unknownHost
		switch {
		case errors.As(err, &challenge):
			return nil, challenge
		case errors.Is(err, errHostKey):
			return nil, errHostKey
		case errors.Is(err, errTrustFile):
			return nil, errTrustFile
		case errors.Is(err, host.ErrLocked):
			return nil, host.ErrLocked
		case errors.Is(err, host.ErrInvalidCredential):
			return nil, host.ErrInvalidCredential
		case errors.Is(err, errPasswordRequired):
			return nil, errPasswordRequired
		case errors.Is(err, host.ErrPassphrase):
			return nil, host.ErrPassphrase
		}
		return nil, errors.New("SSH 握手或认证失败，请检查凭据及服务器认证方式")
	}
	if !ready || ctx.Err() != nil {
		_ = link.Close()
		return nil, errors.New("连接超时或已取消")
	}
	return ssh.NewClient(link, channels, requests), nil
}

type remoteConsole struct {
	io.Writer
	session *ssh.Session
}

func (c remoteConsole) Resize(cols, rows int) error {
	return c.session.WindowChange(rows, cols)
}

func openShell(client *ssh.Client, transport *monitoredConn, cols, rows int, agentForward bool, closeSession func()) (*terminal, error) {
	shell, err := client.NewSession()
	if err != nil {
		return nil, errors.New("服务器无法启动交互终端")
	}
	in, err := shell.StdinPipe()
	if err != nil {
		return nil, errors.New("服务器无法启动交互终端")
	}
	t := newTerminal(remoteConsole{in, shell}, client.Close)
	t.sshClient = client
	shell.Stdout, shell.Stderr = t, t
	if err := shell.RequestPty("xterm-256color", clamp(rows), clamp(cols), ssh.TerminalModes{}); err != nil {
		return nil, errors.New("服务器无法启动交互终端")
	}
	if agentForward {
		if err := agent.RequestAgentForwarding(shell); err != nil {
			return nil, errors.New("服务器拒绝开启 SSH Agent 转发")
		}
	}
	if err := shell.Shell(); err != nil {
		return nil, errors.New("服务器无法启动交互终端")
	}
	go func() {
		err := shell.Wait()
		var missing *ssh.ExitMissingError
		t.disconnected = errors.As(err, &missing) && transport.lost.Load()
		t.mu.Lock()
		t.exited = true
		t.mu.Unlock()
		closeSession()
		_ = t.closeLog()
		close(t.out)
		close(t.done)
	}()
	return t, nil
}

// openSharedShell starts a shell channel on a workspace's SSH transport.
// Stopping it closes only this SSH channel, leaving the workspace SFTP session open.
func openSharedShell(ctx context.Context, client *ssh.Client, cols, rows int) (*terminal, error) {
	shell, err := client.NewSession()
	if err != nil {
		return nil, errors.New("服务器无法启动交互终端")
	}
	stop := context.AfterFunc(ctx, func() { _ = shell.Close() })
	in, err := shell.StdinPipe()
	if err != nil {
		stop()
		_ = shell.Close()
		return nil, errors.New("服务器无法启动交互终端")
	}
	t := newTerminal(remoteConsole{in, shell}, shell.Close)
	t.sshClient = client
	t.shared = true
	shell.Stdout, shell.Stderr = t, t
	if err := shell.RequestPty("xterm-256color", clamp(rows), clamp(cols), ssh.TerminalModes{}); err != nil {
		stop()
		_ = shell.Close()
		return nil, errors.New("服务器无法启动交互终端")
	}
	if err := shell.Shell(); err != nil {
		stop()
		_ = shell.Close()
		return nil, errors.New("服务器无法启动交互终端")
	}
	ready := stop()
	if !ready || ctx.Err() != nil {
		close(t.cancel)
		_ = shell.Close()
		go func() {
			_ = shell.Wait()
			_ = t.closeLog()
			close(t.out)
			close(t.done)
		}()
		return nil, errors.New("连接超时或已取消")
	}
	go func() {
		_ = shell.Wait()
		t.mu.Lock()
		t.exited = true
		t.mu.Unlock()
		_ = t.closeLog()
		close(t.out)
		close(t.done)
	}()
	return t, nil
}

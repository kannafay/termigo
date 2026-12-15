package session

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

func (s *Service) openSecure(ctx context.Context, conn net.Conn, h host.Host, cols, rows int, confirmed string) (*terminal, error) {
	client, err := s.sshClient(ctx, conn, h, confirmed, host.Authentication(s.book, h))
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	t, err := openShell(client, cols, rows)
	ready := stop()
	if err != nil {
		_ = client.Close()
		return nil, errors.New("服务器无法启动交互终端")
	}
	if !ready || ctx.Err() != nil {
		t.stop()
		return nil, errors.New("连接超时或已取消")
	}
	return t, nil
}

func (s *Service) sshClient(ctx context.Context, conn net.Conn, h host.Host, confirmed string, auth ssh.AuthMethod) (*ssh.Client, error) {
	// Prefer the same common host key as Windows OpenSSH.
	config := &ssh.ClientConfig{
		User: h.User, Auth: []ssh.AuthMethod{auth},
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
		case errors.Is(err, errJumpLogin):
			return nil, errJumpLogin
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

func openShell(client *ssh.Client, cols, rows int) (*terminal, error) {
	shell, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	in, err := shell.StdinPipe()
	if err != nil {
		return nil, err
	}
	t := newTerminal(remoteConsole{in, shell}, client.Close)
	shell.Stdout, shell.Stderr = t, t
	if err := shell.RequestPty("xterm-256color", clamp(rows), clamp(cols), ssh.TerminalModes{}); err != nil {
		return nil, err
	}
	if err := shell.Shell(); err != nil {
		return nil, err
	}
	go func() {
		_ = shell.Wait()
		t.mu.Lock()
		t.exited = true
		t.mu.Unlock()
		_ = client.Close()
		close(t.out)
		close(t.done)
	}()
	return t, nil
}

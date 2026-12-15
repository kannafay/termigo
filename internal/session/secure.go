package session

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

type SecureResult struct {
	ID          string `json:"id"`
	Locked      bool   `json:"locked"`
	Fingerprint string `json:"fingerprint"`
}

// OpenSecure uses only credentials from the saved record. The UI can request
// a connection, but cannot redirect an existing credential to a different host.
func (s *Service) OpenSecure(ctx context.Context, target host.Host, cols, rows int, confirmed string) (SecureResult, error) {
	h, err := s.book.Lookup(target.ID)
	if err != nil {
		return SecureResult{}, err
	}
	if !h.HasSecret || h.Address != target.Address || h.Port != target.Port || h.User != target.User ||
		h.Auth != target.Auth || h.KeyFingerprint != target.KeyFingerprint {
		return SecureResult{}, errors.New("主机信息已更改，请从主机库重新打开")
	}
	state, err := s.book.VaultState()
	if err != nil {
		return SecureResult{}, err
	}
	if state != "open" {
		return SecureResult{Locked: true}, nil
	}
	addr := net.JoinHostPort(strings.ToLower(h.Address), strconv.Itoa(h.Port))
	// Prefer the same common host key as Windows OpenSSH.
	config := &ssh.ClientConfig{
		User: h.User, Auth: []ssh.AuthMethod{host.Authentication(s.book, h)},
		HostKeyCallback: s.verifyHost(confirmed),
		HostKeyAlgorithms: []string{
			ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384,
			ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256,
		},
	}
	t, err := dialSSH(ctx, addr, config, cols, rows)
	if errors.Is(err, host.ErrLocked) {
		return SecureResult{Locked: true}, nil
	}
	if err != nil {
		var challenge *unknownHost
		if errors.As(err, &challenge) {
			return SecureResult{Fingerprint: challenge.fingerprint}, nil
		}
		return SecureResult{}, err
	}
	s.mu.Lock()
	if s.stopped || ctx.Err() != nil {
		s.mu.Unlock()
		t.stop()
		return SecureResult{}, errors.New("连接已取消")
	}
	id := rand.Text()
	s.tabs[id] = t
	s.mu.Unlock()
	return SecureResult{ID: id}, nil
}

type remoteConsole struct {
	io.Writer
	session *ssh.Session
}

func (c remoteConsole) Resize(cols, rows int) error {
	return c.session.WindowChange(rows, cols)
}

func dialSSH(ctx context.Context, addr string, config *ssh.ClientConfig, cols, rows int) (*terminal, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, errors.New("无法连接到 SSH 服务器，请检查地址、端口和网络")
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	link, channels, requests, err := ssh.NewClientConn(conn, addr, config)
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
		}
		return nil, errors.New("SSH 握手或认证失败，请检查凭据及服务器认证方式")
	}
	client := ssh.NewClient(link, channels, requests)
	t, err := openShell(client, cols, rows)
	if err != nil {
		_ = client.Close()
		return nil, errors.New("服务器无法启动交互终端")
	}
	if !stop() || ctx.Err() != nil {
		t.stop()
		return nil, errors.New("连接超时或已取消")
	}
	return t, nil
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

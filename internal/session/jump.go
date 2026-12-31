package session

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

var errPasswordRequired = errors.New("请输入 SSH 密码")

type jumpAuthError struct {
	index int
	err   error
}

func (e *jumpAuthError) Error() string { return e.err.Error() }
func (e *jumpAuthError) Unwrap() error { return e.err }

// A response to a prompt is valid only for the exact same saved jump chain.
func (s *sshConnector) resolveJumps(target *host.Host, login Login) ([]host.Host, error) {
	if target == nil || len(target.JumpChain()) == 0 {
		return nil, nil
	}
	jumps, err := s.book.ResolveJumpChain(*target)
	if err != nil {
		return nil, fmt.Errorf("无法读取跳板机：%w", err)
	}
	if !login.hasRouteState() {
		return jumps, nil
	}
	if !sameJumpSnapshot(jumps, login) {
		return nil, errors.New("跳板机信息已更改，请重新连接")
	}
	return jumps, nil
}

func sameJumpSnapshot(jumps []host.Host, login Login) bool {
	if len(login.Jumps) > 0 {
		if len(login.Jumps) != len(jumps) {
			return false
		}
		for i := range jumps {
			if !sameConnection(login.Jumps[i], jumps[i]) {
				return false
			}
		}
		return true
	}
	return login.Jump != nil && len(jumps) == 1 && sameConnection(*login.Jump, jumps[0])
}

func (s *sshConnector) authMethods(h host.Host, password string) []ssh.AuthMethod {
	switch {
	case h.UsesStoredCredential():
		return host.AuthMethods(s.book, h)
	case h.Auth == host.AuthKey:
		return []ssh.AuthMethod{host.FileAuthentication(h, password)}
	default:
		secret := func() (string, error) {
			if password == "" {
				return "", errPasswordRequired
			}
			return password, nil
		}
		return []ssh.AuthMethod{
			ssh.PasswordCallback(secret),
			ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				if len(questions) == 0 {
					return nil, nil
				}
				if len(questions) != 1 || echos[0] {
					return nil, errors.New("服务器要求交互式多步验证")
				}
				pw, err := secret()
				if err != nil {
					return nil, err
				}
				return []string{pw}, nil
			}),
		}
	}
}

// The jump chain belongs exclusively to this tab. Closing its transports in
// reverse order releases the target channel and interrupts any pending reads.
type jumpConn struct {
	net.Conn
	close func() error
}

func (c *jumpConn) Close() error { return c.close() }

func (s *sshConnector) dialRoute(ctx context.Context, target host.Host, jumps []host.Host, login Login) (net.Conn, error) {
	if len(jumps) == 0 {
		return s.dialHost(ctx, target, login.ProxyPassword)
	}
	clients := make([]*ssh.Client, 0, len(jumps))
	closeClients := func() error {
		var firstErr error
		for i := len(clients) - 1; i >= 0; i-- {
			if err := clients[i].Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		return firstErr
	}
	conn, err := s.dialHost(ctx, jumps[0], login.ProxyPassword)
	if err != nil {
		return nil, fmt.Errorf("跳板机连接失败：%w", err)
	}
	for i, hop := range jumps {
		if i > 0 {
			next, err := clients[i-1].DialContext(ctx, "tcp", destination(hop))
			if err != nil {
				_ = closeClients()
				return nil, fmt.Errorf("跳板机连接失败：%w", errors.New("无法连接下一级跳板机，请检查地址、端口和转发权限"))
			}
			conn = next
		}
		client, err := s.sshClient(ctx, conn, hop, login.jumpConfirmedFor(hop, i), s.authMethods(hop, login.jumpSecretFor(hop, i))...)
		if err != nil {
			_ = conn.Close()
			_ = closeClients()
			var challenge *unknownHost
			if errors.As(err, &challenge) {
				challenge.jump = true
				challenge.jumpIndex = i
			}
			if errors.Is(err, errPasswordRequired) || errors.Is(err, host.ErrPassphrase) {
				return nil, &jumpAuthError{index: i, err: err}
			}
			return nil, fmt.Errorf("跳板机连接失败：%w", err)
		}
		clients = append(clients, client)
	}
	channel, err := clients[len(clients)-1].DialContext(ctx, "tcp", destination(target))
	if err != nil {
		_ = closeClients()
		return nil, errors.New("跳板机无法连接目标主机，请检查目标地址、端口和转发权限")
	}
	return &jumpConn{
		Conn: channel,
		close: sync.OnceValue(func() error {
			err := channel.Close()
			if cerr := closeClients(); err == nil {
				err = cerr
			}
			return err
		}),
	}, nil
}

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

// A response to a prompt is valid only for the same saved jump host.
func (s *sshConnector) resolveJump(target *host.Host, login Login) (*host.Host, error) {
	if target == nil || target.JumpID == "" {
		return nil, nil
	}
	jump, err := s.book.Lookup(target.JumpID)
	if err != nil {
		return nil, fmt.Errorf("无法读取跳板机：%w", err)
	}
	if jump.JumpID != "" || jump.ID == target.ID {
		return nil, errors.New("跳板机配置无效，请选择直接连接或使用代理的主机")
	}
	if login != (Login{}) && (login.Jump == nil || !sameConnection(*login.Jump, jump)) {
		return nil, errors.New("跳板机信息已更改，请重新连接")
	}
	return &jump, nil
}

func (s *sshConnector) authentication(h host.Host, password string) ssh.AuthMethod {
	switch {
	case h.HasSecret:
		return host.Authentication(s.book, h)
	case h.Auth == host.AuthKey:
		return host.FileAuthentication(h, password)
	default:
		return ssh.PasswordCallback(func() (string, error) {
			if password == "" {
				return "", errPasswordRequired
			}
			return password, nil
		})
	}
}

// The jump connection belongs exclusively to this tab. Closing its transport
// also releases the target channel and interrupts any pending reads.
type jumpConn struct {
	net.Conn
	close func() error
}

func (c *jumpConn) Close() error { return c.close() }

func (s *sshConnector) dialRoute(ctx context.Context, target host.Host, jump *host.Host, login Login) (net.Conn, error) {
	if jump == nil {
		return dialTarget(ctx, target, login.ProxyPassword)
	}
	c, err := dialTarget(ctx, *jump, login.ProxyPassword)
	if err != nil {
		return nil, fmt.Errorf("跳板机连接失败：%w", err)
	}
	client, err := s.sshClient(ctx, c, *jump, login.JumpConfirmed, s.authentication(*jump, login.JumpSecret))
	if err != nil {
		var challenge *unknownHost
		if errors.As(err, &challenge) {
			challenge.jump = true
		}
		return nil, fmt.Errorf("跳板机连接失败：%w", err)
	}
	channel, err := client.DialContext(ctx, "tcp", destination(target))
	if err != nil {
		_ = client.Close()
		return nil, errors.New("跳板机无法连接目标主机，请检查目标地址、端口和转发权限")
	}
	return &jumpConn{channel, sync.OnceValue(client.Close)}, nil
}

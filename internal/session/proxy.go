package session

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/net/proxy"
)

func destination(h host.Host) string {
	return net.JoinHostPort(strings.ToLower(h.Address), strconv.Itoa(h.Port))
}

// Only transport setup failures are retryable. Never retry rejected credentials.
type dialFailure struct{ error }

// Route both SSH implementations through the same dialer. With a proxy, only
// its address is resolved locally. Failed tunnels never fall back to direct TCP.
func dialTarget(ctx context.Context, h host.Host, password string) (net.Conn, error) {
	return dialWithProxy(ctx, h, h.Proxy, password, nil)
}

func (s *sshConnector) effectiveProxy(h host.Host, loginPassword string) (host.Proxy, string, error) {
	if h.Proxy.Type == host.ProxyDirect {
		return host.Proxy{}, "", nil
	}
	if h.Proxy.HasCustom() {
		return h.Proxy, loginPassword, nil
	}
	if s.proxyResolver != nil {
		resolved, ok, err := s.proxyResolver(h.Address)
		if err != nil {
			return host.Proxy{}, "", err
		}
		if ok {
			return host.Proxy{
				Type:    resolved.Type,
				Address: resolved.Address,
				Port:    resolved.Port,
				User:    resolved.User,
				NodeID:  resolved.NodeID,
			}, resolved.Password, nil
		}
	}
	return host.Proxy{}, "", nil
}

func (s *sshConnector) dialHost(ctx context.Context, h host.Host, loginPassword string) (net.Conn, error) {
	p, password, err := s.effectiveProxy(h, loginPassword)
	if err != nil {
		return nil, err
	}
	return dialWithProxy(ctx, h, p, password, s.nodeDialer)
}

func dialWithProxy(
	ctx context.Context,
	h host.Host,
	p host.Proxy,
	password string,
	nodeDialer func(ctx context.Context, nodeID, network, addr string) (net.Conn, error),
) (net.Conn, error) {
	target := destination(h)
	if p == (host.Proxy{}) || p.Type == host.ProxyDirect {
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp", target)
		if err != nil {
			return nil, &dialFailure{errors.New("无法连接到 SSH 服务器，请检查地址、端口和网络")}
		}
		return c, nil
	}
	switch p.Type {
	case host.ProxyNode:
		if nodeDialer == nil {
			return nil, errors.New("内置代理引擎未初始化")
		}
		if p.NodeID == "" {
			return nil, errors.New("未选择代理节点")
		}
		c, err := nodeDialer(ctx, p.NodeID, "tcp", target)
		if err != nil {
			if errors.Is(err, config.ErrProxyNodeNotFound) {
				return nil, err
			}
			return nil, &dialFailure{errors.New("无法通过代理节点连接目标主机，请检查节点状态和网络")}
		}
		return c, nil
	case host.ProxyHTTP:
		addr := net.JoinHostPort(p.Address, strconv.Itoa(p.Port))
		return connectHTTP(ctx, addr, target, p.User, password)
	case host.ProxySOCKS5:
		addr := net.JoinHostPort(p.Address, strconv.Itoa(p.Port))
		var login *proxy.Auth
		if p.User != "" {
			if len(password) > 255 {
				return nil, errors.New("SOCKS5 代理密码最多 255 字节")
			}
			login = &proxy.Auth{User: p.User, Password: password}
		}
		d, err := proxy.SOCKS5("tcp", addr, login, proxy.Direct)
		if err != nil {
			return nil, errors.New("SOCKS5 代理配置无效")
		}
		c, err := d.(proxy.ContextDialer).DialContext(ctx, "tcp", target)
		if err != nil {
			var op *net.OpError
			// SOCKS wraps the initial TCP dial as well as subsequent negotiation.
			if errors.As(errors.Unwrap(err), &op) && op.Op == "dial" {
				return nil, &dialFailure{errors.New("无法连接 SOCKS5 代理，请检查代理地址和端口")}
			}
			return nil, errors.New("SOCKS5 代理连接失败，请检查代理地址、认证信息和目标主机")
		}
		return c, nil
	default:
		return nil, errors.New("不支持的代理类型")
	}
}

// CONNECT and the SSH server banner can arrive in the same TCP packet.
type bufferedConn struct {
	net.Conn
	reader io.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }

func connectHTTP(ctx context.Context, addr, target, user, password string) (net.Conn, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, &dialFailure{errors.New("无法连接 HTTP 代理，请检查代理地址和端口")}
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	ready := false
	defer func() {
		if !ready {
			stop()
			_ = c.Close()
		}
	}()
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: target}, Host: target, Header: make(http.Header)}
	if user != "" {
		req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+password)))
	}
	if err = req.Write(c); err != nil {
		return nil, errors.New("无法发送 HTTP 代理请求")
	}
	// Limit untrusted headers without truncating subsequent SSH traffic.
	r := bufio.NewReader(io.LimitReader(c, 64<<10))
	res, err := http.ReadResponse(r, req)
	if err != nil {
		return nil, errors.New("HTTP 代理响应无效或超时")
	}
	if res.StatusCode == http.StatusProxyAuthRequired {
		return nil, errors.New("HTTP 代理认证失败，请检查代理用户名和密码")
	}
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("HTTP 代理拒绝连接 (%d)", res.StatusCode)
	}
	if !stop() || ctx.Err() != nil {
		return nil, errors.New("代理连接超时或已取消")
	}
	ready = true
	if r.Buffered() == 0 {
		return c, nil
	}
	return &bufferedConn{c, io.MultiReader(io.LimitReader(r, int64(r.Buffered())), c)}, nil
}

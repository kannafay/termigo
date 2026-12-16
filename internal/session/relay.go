package session

import (
	"errors"
	"io"
	"net"
	"time"

	"github.com/kannafay/termigo/internal/host"
)

// OpenSSH on Windows expects a TCP endpoint. Give this process one loopback
// connection to the already established stream, without a shell ProxyCommand.
func (s *terminalService) openRelay(upstream net.Conn, h *host.Host, cols, rows int) (*terminal, error) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		_ = upstream.Close()
		return nil, errors.New("无法为系统 SSH 客户端创建本地通道")
	}
	t, err := s.openNative(h, cols, rows, listener.Addr().(*net.TCPAddr).Port)
	if err != nil {
		_ = listener.Close()
		_ = upstream.Close()
		return nil, err
	}
	go relay(listener, upstream, t.done)
	return t, nil
}

func relay(listener *net.TCPListener, upstream net.Conn, done <-chan struct{}) {
	defer upstream.Close()
	_ = listener.SetDeadline(time.Now().Add(10 * time.Second))
	// Closing the window must also interrupt Accept if ssh.exe fails at startup.
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		select {
		case <-done:
			_ = listener.Close()
			_ = upstream.Close()
		case <-finished:
		}
	}()
	local, err := listener.AcceptTCP()
	_ = listener.Close()
	if err != nil {
		return
	}
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		_, _ = io.Copy(upstream, local)
		_ = upstream.Close()
	}()
	_, _ = io.Copy(local, upstream)
	_ = local.Close()
	_ = upstream.Close()
	<-copied
}

package session

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

func forwardEndpoints(rule host.Forward) (listen, target string) {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)),
		net.JoinHostPort(rule.Address, strconv.Itoa(rule.Port))
}

// ssh.exe owns the listeners and their lifetime for interactive logins.
func appendForwards(args []string, rules []host.Forward) []string {
	start := len(args)
	for _, rule := range rules {
		if rule.Disabled {
			continue
		}
		if rule.Direction == host.ForwardDynamic {
			listen := net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort))
			args = append(args, "-D", listen)
			continue
		}
		flag := "-L"
		if rule.Direction == host.ForwardRemote {
			flag = "-R"
		}
		listen, target := forwardEndpoints(rule)
		args = append(args, flag, listen+":"+target)
	}
	if len(args) > start {
		args = append(args, "-o", "ExitOnForwardFailure=yes")
	}
	return args
}

type forwardDial func(context.Context, string, string) (net.Conn, error)

// startForwards takes ownership of the authenticated connection. The returned
// cleanup runs before publishing EOF, so a reconnect can reuse the same ports.
func startForwards(client *ssh.Client, rules []host.Forward) (func(), error) {
	// The Wails Open context ends when the tab receives its session ID.
	ctx, cancel := context.WithCancel(context.Background())
	var listeners []net.Listener
	var workers sync.WaitGroup
	closeSession := func() {
		cancel()
		// Drop the transport before closing remote listeners. Their cancellation
		// requests would otherwise wait for a reply from a disconnected peer.
		_ = client.Close()
		for _, l := range listeners {
			_ = l.Close()
		}
		workers.Wait()
	}
	// Keep accepting remote channels even under load. A blocked SSH listener
	// can stall unrelated traffic on the shared transport.
	slots := make(chan struct{}, 128)
	for _, rule := range rules {
		if rule.Disabled {
			continue
		}
		listen, target := forwardEndpoints(rule)
		listenTCP, dial, side := net.Listen, client.DialContext, "本地"
		if rule.Direction == host.ForwardRemote {
			listenTCP, dial, side = client.Listen, (&net.Dialer{}).DialContext, "远程"
		}
		l, err := listenTCP("tcp4", listen)
		if err != nil {
			closeSession()
			return nil, fmt.Errorf("无法监听%s端口 %d，请检查端口占用和转发权限", side, rule.ListenPort)
		}
		listeners = append(listeners, l)
		dynamic := rule.Direction == host.ForwardDynamic
		workers.Go(func() {
			for {
				conn, err := l.Accept()
				if err != nil {
					if ctx.Err() == nil {
						_ = client.Close()
					}
					return
				}
				select {
				case slots <- struct{}{}:
					workers.Go(func() {
						defer func() { <-slots }()
						if dynamic {
							serveSOCKS5(ctx, conn, dial)
						} else {
							forwardStream(ctx, conn, target, dial)
						}
					})
				default:
					_ = conn.Close()
				}
			}
		})
	}
	return closeSession, nil
}

func forwardStream(ctx context.Context, incoming net.Conn, target string, dial forwardDial) {
	defer incoming.Close()
	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	outgoing, err := dial(timeout, "tcp", target)
	cancel()
	if err != nil {
		return
	}
	defer outgoing.Close()
	pipeStreams(ctx, incoming, outgoing)
}

func pipeStreams(ctx context.Context, incoming, outgoing net.Conn) {
	closeBoth := func() {
		_ = incoming.Close()
		_ = outgoing.Close()
	}
	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()
	// A client may finish writing a request before reading its response.
	copyHalf := func(dst, src net.Conn) {
		if _, err := io.Copy(dst, src); err == nil {
			if w, ok := dst.(interface{ CloseWrite() error }); ok && w.CloseWrite() == nil {
				return
			}
		}
		closeBoth()
	}
	var reply sync.WaitGroup
	reply.Go(func() { copyHalf(incoming, outgoing) })
	copyHalf(outgoing, incoming)
	reply.Wait()
}

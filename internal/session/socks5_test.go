package session

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"

	"golang.org/x/net/proxy"
)

func TestServeSOCKS5Connect(t *testing.T) {
	t.Parallel()
	echoListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoListener.Close()
	go func() {
		for {
			c, err := echoListener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	var mu sync.Mutex
	var dialedTargets []string
	socksListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socksListener.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		for {
			conn, err := socksListener.Accept()
			if err != nil {
				return
			}
			go serveSOCKS5(ctx, conn, func(ctx context.Context, network, addr string) (net.Conn, error) {
				mu.Lock()
				dialedTargets = append(dialedTargets, addr)
				mu.Unlock()
				return (&net.Dialer{}).DialContext(ctx, network, echoListener.Addr().String())
			})
		}
	}()

	dialer, err := proxy.SOCKS5("tcp", socksListener.Addr().String(), nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"127.0.0.1:8080", "internal.example.test:443"} {
		conn, err := dialer.Dial("tcp", target)
		if err != nil {
			t.Fatalf("dial %s: %v", target, err)
		}
		if _, err := io.WriteString(conn, "ping:"+target); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, len("ping:"+target))
		if _, err := io.ReadFull(conn, buf); err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
		if string(buf) != "ping:"+target {
			t.Fatalf("echo = %q, want %q", string(buf), "ping:"+target)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(dialedTargets) != 2 || dialedTargets[0] != "127.0.0.1:8080" || dialedTargets[1] != "internal.example.test:443" {
		t.Fatalf("dialedTargets = %v", dialedTargets)
	}
}

func TestServeSOCKS5RejectsUnsupportedCommand(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		server, err := ln.Accept()
		if err != nil {
			return
		}
		serveSOCKS5(t.Context(), server, func(context.Context, string, string) (net.Conn, error) {
			t.Error("dial should not be called for BIND")
			return nil, io.EOF
		})
	}()

	client, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if _, err := client.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		t.Fatal(err)
	}
	var greet [2]byte
	if _, err := io.ReadFull(client, greet[:]); err != nil || greet != [2]byte{0x05, 0x00} {
		t.Fatalf("greet = %v, err=%v", greet, err)
	}
	// CMD=0x02 (BIND) is rejected with REP=0x07.
	if _, err := client.Write([]byte{0x05, 0x02, 0x00, 0x01, 127, 0, 0, 1, 0, 80}); err != nil {
		t.Fatal(err)
	}
	var reply [10]byte
	if _, err := io.ReadFull(client, reply[:]); err != nil {
		t.Fatal(err)
	}
	if reply[1] != socksRepCmdUnsupp {
		t.Fatalf("reply code = %#x, want %#x", reply[1], socksRepCmdUnsupp)
	}
	<-done
}

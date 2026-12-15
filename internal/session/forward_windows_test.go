//go:build integration

package session

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func loopback(t *testing.T) *net.TCPListener {
	t.Helper()
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	_ = l.SetDeadline(time.Now().Add(10 * time.Second))
	return l
}

func TestForwardRollback(t *testing.T) {
	for _, mode := range []string{"occupied", "denied"} {
		t.Run(mode, func(t *testing.T) {
			client, _, _, requests := livePair(t)
			free, busy := loopback(t), loopback(t)
			first := host.Forward{Direction: host.ForwardLocal, ListenPort: free.Addr().(*net.TCPAddr).Port, Address: "localhost", Port: 80}
			second := first
			second.ListenPort = busy.Addr().(*net.TCPAddr).Port
			if mode == "denied" {
				second.Direction = host.ForwardRemote
				go ssh.DiscardRequests(requests)
			}
			_ = free.Close()
			stop, err := startForwards(client, []host.Forward{first, second})
			if err == nil {
				stop()
				t.Fatal("accepted partial setup")
			}
			if !strings.Contains(err.Error(), fmt.Sprint(second.ListenPort)) {
				t.Fatalf("missing failed port: %v", err)
			}
			checkReleased(t, free.Addr().String())
		})
	}
}

func checkReleased(t *testing.T, addr string) {
	t.Helper()
	next, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("listener not released: %v", err)
	}
	_ = next.Close()
}

// This peer never resolves or dials the requested destination. It replies to a
// fixed marker only after EOF, and synthesizes one reverse channel.
type forwardingPeer struct {
	conn     *ssh.ServerConn
	channels <-chan ssh.NewChannel
}

func serveForwardPeer(l net.Listener, config *ssh.ServerConfig, port int, ready chan<- forwardingPeer) {
	defer close(ready)
	raw, err := l.Accept()
	if err != nil {
		return
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(12 * time.Second))
	conn, channels, requests, err := ssh.NewServerConn(raw, config)
	if err != nil {
		return
	}
	defer conn.Close()
	go func() {
		for req := range requests {
			var bind struct {
				Address string
				Port    uint32
			}
			ok := req.Type == "tcpip-forward" && ssh.Unmarshal(req.Payload, &bind) == nil && bind.Address == "127.0.0.1" && bind.Port == uint32(port)
			_ = req.Reply(ok, nil)
		}
	}()
	ch, ok := <-channels
	if !ok || ch.ChannelType() != "session" {
		return
	}
	shell, reqs, err := ch.Accept()
	if err != nil {
		return
	}
	defer shell.Close()
	for req := range reqs {
		_ = req.Reply(req.Type == "pty-req" || req.Type == "shell", nil)
		if req.Type == "shell" {
			_, _ = io.WriteString(shell, "FORWARD-READY\r\n")
			ready <- forwardingPeer{conn, channels}
			break
		}
	}
	_ = conn.Wait()
}

type forwardPayload struct {
	Address    string
	Port       uint32
	Origin     string
	OriginPort uint32
}

func TestSSHForwards(t *testing.T) {
	for _, mode := range []string{"builtin", "native"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "native" {
				if _, err := os.Stat(filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")); err != nil {
					t.Skip("system OpenSSH missing")
				}
			}
			server, local, app := loopback(t), loopback(t), loopback(t)
			port := local.Addr().(*net.TCPAddr).Port
			h := host.Host{User: "dev", Address: "127.0.0.1", Port: server.Addr().(*net.TCPAddr).Port, Forwards: []host.Forward{
				{Direction: host.ForwardLocal, ListenPort: port, Address: "fixture.invalid", Port: 3000},
				{Direction: host.ForwardRemote, ListenPort: port, Address: "127.0.0.1", Port: app.Addr().(*net.TCPAddr).Port},
			}}
			dir := t.TempDir()
			book := host.New(dir)
			s := New(book, dir)
			defer s.Shutdown()
			_, key := testKey(t)
			config := &ssh.ServerConfig{NoClientAuth: true}
			config.AddHostKey(key)
			line := knownhosts.Line([]string{server.Addr().String()}, key.PublicKey()) + "\n"
			if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(line), 0600); err != nil {
				t.Fatal(err)
			}
			edit := host.CredentialEdit{}
			if mode == "builtin" {
				if err := book.UnlockVault("test-master-only", true); err != nil {
					t.Fatal(err)
				}
				h.Auth = host.AuthPassword
				edit = host.CredentialEdit{Action: "store", Secret: "fixture-only"}
			}
			list, err := book.SaveCredential(h, edit)
			if err != nil {
				t.Fatal(err)
			}
			ready := make(chan forwardingPeer, 1)
			go serveForwardPeer(server, config, port, ready)
			_ = local.Close()
			r, err := s.Open(t.Context(), &list[0], 80, 24, Login{})
			if err != nil || r.ID == "" {
				t.Fatalf("open: %+v %v", r, err)
			}
			readUntil(t, s, r.ID, "FORWARD-READY")
			peer := <-ready
			if peer.conn == nil {
				t.Fatal("failed to start peer")
			}
			// A second pane must open independently while both ports are in use.
			second := make(chan forwardingPeer, 1)
			go serveForwardPeer(server, config, 0, second)
			pane, err := s.Open(t.Context(), &list[0], 80, 24, Login{SkipForwards: true})
			if err != nil || pane.ID == "" || pane.ID == r.ID {
				t.Fatalf("open split pane: %+v %v", pane, err)
			}
			readUntil(t, s, pane.ID, "FORWARD-READY")
			s.Close(pane.ID)
			testLocalChannel(t, local.Addr().String(), peer.channels)
			testRemoteChannel(t, peer.conn, port, app)
			// Leave one channel open to check that tab close interrupts active I/O.
			pending, err := net.DialTimeout("tcp4", local.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer pending.Close()
			ch, ok := <-peer.channels
			if !ok {
				t.Fatal("session ended early")
			}
			stream, reqs, err := ch.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			go ssh.DiscardRequests(reqs)
			s.Close(r.ID)
			_ = pending.SetReadDeadline(time.Now().Add(2 * time.Second))
			if _, err := pending.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
				t.Fatalf("port still connected: %v", err)
			}
			checkReleased(t, local.Addr().String())
		})
	}
}

func testLocalChannel(t *testing.T, addr string, channels <-chan ssh.NewChannel) {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	ch, ok := <-channels
	var dst forwardPayload
	if !ok || ch.ChannelType() != "direct-tcpip" || ssh.Unmarshal(ch.ExtraData(), &dst) != nil || dst.Address != "fixture.invalid" || dst.Port != 3000 {
		t.Fatal("wrong local forward")
	}
	stream, reqs, err := ch.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	go ssh.DiscardRequests(reqs)
	checkRoundTrip(t, conn.(*net.TCPConn), stream)
}

func testRemoteChannel(t *testing.T, peer *ssh.ServerConn, port int, app *net.TCPListener) {
	t.Helper()
	data := ssh.Marshal(forwardPayload{"127.0.0.1", uint32(port), "127.0.0.1", 10001})
	stream, reqs, err := peer.OpenChannel("forwarded-tcpip", data)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	go ssh.DiscardRequests(reqs)
	conn, err := app.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	checkRoundTrip(t, stream, conn)
}

type halfStream interface {
	io.ReadWriter
	CloseWrite() error
}

func checkRoundTrip(t *testing.T, from, to halfStream) {
	t.Helper()
	for i := 0; i < 2; i++ {
		if _, err := io.WriteString(from, "marker"); err != nil {
			t.Fatal(err)
		}
		if err := from.CloseWrite(); err != nil {
			t.Fatal(err)
		}
		if data, err := io.ReadAll(to); err != nil || string(data) != "marker" {
			t.Fatalf("forward %d: %q %v", i, data, err)
		}
		from, to = to, from
	}
}

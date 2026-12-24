package session

import (
	"context"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

type keepAlivePeer struct {
	ssh.Conn
	probes int
	closed chan struct{}
}

func (p *keepAlivePeer) SendRequest(string, bool, []byte) (bool, []byte, error) {
	p.probes++
	return false, nil, nil
}

func (p *keepAlivePeer) Close() error {
	close(p.closed)
	return nil
}

func TestKeepAliveOverDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		peer := &keepAlivePeer{closed: make(chan struct{})}
		done := make(chan struct{})
		exited := make(chan struct{})
		go func() {
			defer close(exited)
			keepAlive(&ssh.Client{Conn: peer}, done, aliveInterval)
		}()
		synctest.Wait()
		const day = 24 * time.Hour
		time.Sleep(day + aliveInterval/2)
		synctest.Wait()
		close(done)
		<-exited
		// A watchdog still armed at exit would close a healthy connection.
		time.Sleep(aliveInterval * (aliveLimit + 1))
		if peer.probes != int(day/aliveInterval) {
			t.Fatalf("unexpected keepalive count: %d", peer.probes)
		}
		select {
		case <-peer.closed:
			t.Fatal("stale keepalive watchdog fired")
		default:
		}
	})
}

func TestSSHDisconnect(t *testing.T) {
	for _, mode := range []string{"exit", "channel-only", "network", "silent"} {
		t.Run(mode, func(t *testing.T) {
			client, transport, server, requests := livePair(t)
			term, err := openShell(client, transport, 80, 24, false, func() { _ = client.Close() })
			if err != nil {
				t.Fatal(err)
			}
			s := New(nil, "")
			s.tabs["test"] = term
			defer s.Shutdown()
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			go keepAlive(client, term.done, 100*time.Millisecond)
			// Some servers reject unknown extensions. A rejection still proves liveness.
			for i := 0; i < 2; i++ {
				select {
				case r := <-requests:
					if r == nil || r.Type != "keepalive@openssh.com" || !r.WantReply {
						t.Fatalf("unexpected probe: %v", r)
					}
					if mode != "silent" || i == 0 {
						if err := r.Reply(false, nil); err != nil {
							t.Fatal(err)
						}
					}
				case <-ctx.Done():
					t.Fatal("missing keepalive")
				}
			}
			switch mode {
			case "exit":
				if _, err := (<-server.shell).SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{7})); err != nil {
					t.Fatal(err)
				}
				_ = server.conn.Close()
			case "channel-only":
				_ = (<-server.shell).Close()
			case "network":
				_ = server.conn.Close()
			case "silent":
				// Leave the last probe unanswered. The watchdog must end the read.
			}
			end, err := s.Read(ctx, "test")
			want := mode == "network" || mode == "silent"
			if err != nil || end.Data != "" || end.Disconnected != want {
				t.Fatalf("EOF: %+v %v, want disconnected=%t", end, err, want)
			}
		})
	}
}

type testPeer struct {
	conn  net.Conn
	shell chan ssh.Channel
}

func livePair(t *testing.T) (*ssh.Client, *monitoredConn, *testPeer, <-chan *ssh.Request) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	peer, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	_ = peer.SetDeadline(time.Now().Add(6 * time.Second))
	_, key := testKey(t)
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(key)
	state := &testPeer{conn: peer, shell: make(chan ssh.Channel, 1)}
	ready := make(chan (<-chan *ssh.Request), 1)
	go func() {
		_, channels, requests, err := ssh.NewServerConn(peer, config)
		if err != nil {
			_ = peer.Close()
			return
		}
		ready <- requests
		ch, ok := <-channels
		if !ok {
			return
		}
		shell, reqs, err := ch.Accept()
		if err != nil {
			return
		}
		for req := range reqs {
			if req.Type == "shell" {
				state.shell <- shell
			}
			_ = req.Reply(req.Type == "shell" || req.Type == "pty-req", nil)
		}
	}()
	transport := &monitoredConn{Conn: c}
	link, chans, reqs, err := ssh.NewClientConn(transport, l.Addr().String(), &ssh.ClientConfig{User: "test", HostKeyCallback: ssh.FixedHostKey(key.PublicKey())})
	if err != nil {
		t.Fatal(err)
	}
	return ssh.NewClient(link, chans, reqs), transport, state, <-ready
}

func TestUnreachableBeforeAuthentication(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	dir := t.TempDir()
	book := host.New(dir)
	if err := book.UnlockVault("test-master-only", true); err != nil {
		t.Fatal(err)
	}
	s := New(book, dir)
	defer s.Shutdown()
	for _, p := range []string{"", host.ProxyHTTP, host.ProxySOCKS5} {
		h := host.Host{Address: "127.0.0.1", User: "dev", Port: port, Auth: host.AuthPassword}
		if p != "" {
			h.Proxy = host.Proxy{Type: p, Address: h.Address, Port: port}
		}
		items, err := book.SaveCredential(h, host.CredentialEdit{Action: "store", Secret: "test-only"})
		if err != nil {
			t.Fatal(err)
		}
		saved := items[len(items)-1]
		if saved.Proxy.Type != p {
			t.Fatal("wrong route")
		}
		r, err := s.Open(t.Context(), &saved, 80, 24, Login{})
		if err != nil || r.ID != "" || r.Offline == "" || r.Step != "" {
			t.Fatalf("%q expected retryable failure, got %+v %v", p, r, err)
		}
	}
}

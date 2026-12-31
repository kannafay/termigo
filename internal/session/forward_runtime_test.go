package session

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

func startTestSSHForwardServer(t *testing.T) (*ssh.Client, func()) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	serverCfg := &ssh.ServerConfig{NoClientAuth: true}
	serverCfg.AddHostKey(signer)

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_, chans, reqs, err := ssh.NewServerConn(conn, serverCfg)
		if err != nil {
			_ = conn.Close()
			return
		}
		go ssh.DiscardRequests(reqs)
		for ch := range chans {
			if ch.ChannelType() != "direct-tcpip" {
				_ = ch.Reject(ssh.UnknownChannelType, "unsupported")
				continue
			}
			var payload struct {
				DestAddr   string
				DestPort   uint32
				OriginAddr string
				OriginPort uint32
			}
			if err := ssh.Unmarshal(ch.ExtraData(), &payload); err != nil {
				_ = ch.Reject(ssh.Prohibited, "bad payload")
				continue
			}
			target, err := net.Dial("tcp", net.JoinHostPort(payload.DestAddr, fmt.Sprintf("%d", payload.DestPort)))
			if err != nil {
				_ = ch.Reject(ssh.ConnectionFailed, err.Error())
				continue
			}
			sshCh, chReqs, err := ch.Accept()
			if err != nil {
				_ = target.Close()
				continue
			}
			go ssh.DiscardRequests(chReqs)
			go func() {
				defer sshCh.Close()
				defer target.Close()
				go func() {
					_, _ = io.Copy(target, sshCh)
					if cw, ok := target.(interface{ CloseWrite() error }); ok {
						_ = cw.CloseWrite()
					}
				}()
				_, _ = io.Copy(sshCh, target)
			}()
		}
	}()

	rawConn, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		_ = ln.Close()
		t.Fatal(err)
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, ln.Addr().String(), &ssh.ClientConfig{
		User:            "test",
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		_ = rawConn.Close()
		_ = ln.Close()
		t.Fatal(err)
	}
	client := ssh.NewClient(c, chans, reqs)
	return client, func() {
		_ = client.Close()
		_ = ln.Close()
	}
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestForwardManagerLiveLifecycle(t *testing.T) {
	// Echo TCP target.
	echoLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoLn.Close()
	go func() {
		for {
			c, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()
	echoPort := echoLn.Addr().(*net.TCPAddr).Port

	client, cleanup := startTestSSHForwardServer(t)
	defer cleanup()

	fm, err := newForwardManager(client, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.closeAll()

	listenPort := freeLocalPort(t)
	added, err := fm.add(host.Forward{
		Direction:  host.ForwardLocal,
		ListenPort: listenPort,
		Address:    "127.0.0.1",
		Port:       echoPort,
	})
	if err != nil {
		t.Fatalf("add forward failed: %v", err)
	}
	if added.Status != ForwardStatusActive {
		t.Fatalf("expected active status, got %q", added.Status)
	}

	// Duplicate active port must fail without tearing down client.
	if _, err := fm.add(host.Forward{
		Direction:  host.ForwardLocal,
		ListenPort: listenPort,
		Address:    "127.0.0.1",
		Port:       echoPort,
	}); err == nil {
		t.Fatal("expected duplicate active port error")
	}

	// Push real traffic through the live forward and verify counters.
	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", listenPort), 3*time.Second)
	if err != nil {
		t.Fatalf("dial forwarded port failed: %v", err)
	}
	payload := []byte("hello-live-forward")
	if _, err := conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	if string(reply) != string(payload) {
		t.Fatalf("got %q, want %q", reply, payload)
	}
	_ = conn.Close()

	// Wait briefly for copy goroutine to record counters.
	deadline := time.Now().Add(2 * time.Second)
	var snap LiveForward
	for time.Now().Before(deadline) {
		list := fm.list()
		if len(list) == 1 && list[0].TotalConns >= 1 && list[0].BytesOut >= int64(len(payload)) && list[0].BytesIn >= int64(len(payload)) && list[0].ActiveConns == 0 {
			snap = list[0]
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if snap.TotalConns < 1 || snap.BytesOut < int64(len(payload)) || snap.BytesIn < int64(len(payload)) {
		t.Fatalf("unexpected forward counters: %+v", snap)
	}

	// Stop the rule individually; SSH client must stay alive and rule can be re-enabled.
	stopped, err := fm.toggle(added.ID, false)
	if err != nil || stopped.Status != ForwardStatusStopped {
		t.Fatalf("toggle off failed: %+v, err=%v", stopped, err)
	}
	if c, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", listenPort), 200*time.Millisecond); err == nil {
		_ = c.Close()
		t.Fatal("stopped forward still accepting connections")
	}

	restarted, err := fm.toggle(added.ID, true)
	if err != nil || restarted.Status != ForwardStatusActive {
		t.Fatalf("toggle on failed: %+v, err=%v", restarted, err)
	}
	conn2, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", listenPort), 3*time.Second)
	if err != nil {
		t.Fatalf("redial after restart failed: %v", err)
	}
	_ = conn2.Close()

	if err := fm.remove(added.ID); err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if len(fm.list()) != 0 {
		t.Fatalf("expected empty list after remove, got %d", len(fm.list()))
	}
}

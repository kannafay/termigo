package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// The test peer speaks the proxy protocol and then SSH on the same connection.
// It never resolves the fixture hostname or forwards traffic.
func TestProxyLogin(t *testing.T) {
	for _, protocol := range []string{host.ProxyHTTP, host.ProxySOCKS5} {
		for _, stored := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stored=%t", protocol, stored), func(t *testing.T) {
				testProxyLogin(t, protocol, stored)
			})
		}
	}
}

func testProxyLogin(t *testing.T, protocol string, stored bool) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()
	h := host.Host{Address: "only-at-proxy.invalid", User: "dev", Port: 2222, Proxy: host.Proxy{
		Type: protocol, Address: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "proxyuser",
	}}
	if protocol == host.ProxySOCKS5 {
		h.Port = 22
	}
	_, key := testKey(t)
	server := &ssh.ServerConfig{NoClientAuth: !stored}
	server.AddHostKey(key)
	if stored {
		h.Auth = host.AuthPassword
		if err := book.UnlockVault("test-master-password", true); err != nil {
			t.Fatal(err)
		}
		server.PasswordCallback = func(meta ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if meta.User() != "dev" || string(p) != "test-ssh-password" {
				return nil, errors.New("incorrect SSH login")
			}
			return nil, nil
		}
	}
	edit := host.CredentialEdit{}
	if stored {
		edit = host.CredentialEdit{Action: "store", Secret: "test-ssh-password"}
	}
	items, err := book.SaveCredential(h, edit)
	if err != nil {
		t.Fatal(err)
	}
	h = items[0]
	line := knownhosts.Line([]string{destination(h)}, key.PublicKey()) + "\n"
	path := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(path, []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	if pending, err := s.Open(t.Context(), &h, 80, 24, Login{}); err != nil || pending.Step != "proxy" || pending.ID != "" {
		t.Fatalf("proxy prompt: %+v %v", pending, err)
	}
	login := Login{ProxyPassword: "test-proxy-password"}
	stale := h
	stale.Proxy = host.Proxy{}
	if _, err := s.Open(t.Context(), &stale, 80, 24, login); err == nil {
		t.Fatal("accepted stale route")
	}
	done := make(chan error, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		if protocol == host.ProxyHTTP {
			err = expectConnect(conn, destination(h), "proxyuser:"+login.ProxyPassword)
			if err == nil {
				_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
			}
		} else {
			err = expectSOCKS(conn, h, login.ProxyPassword)
		}
		if err == nil {
			err = replyMarker(conn, server)
		}
		done <- err
	}()
	result, err := s.Open(t.Context(), &h, 80, 24, login)
	if err != nil || result.ID == "" {
		t.Fatalf("open: %+v %v", result, err)
	}
	readUntil(t, s, result.ID, "TERMIGO-PEER-OK")
	if err := s.Write(result.ID, "received\r"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	s.Close(result.ID)
	if contents, err := os.ReadFile(path); err != nil || string(contents) != line {
		t.Fatal("unexpected host key for relay or proxy")
	}
}

func expectConnect(conn net.Conn, target, credential string) error {
	r, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return err
	}
	want := ""
	if credential != "" {
		want = "Basic " + base64.StdEncoding.EncodeToString([]byte(credential))
	}
	if r.Method != "CONNECT" || r.Host != target || r.RequestURI != target || r.Header.Get("Proxy-Authorization") != want || r.Header.Get("Authorization") != "" {
		return errors.New("incorrect CONNECT request")
	}
	return nil
}

func expectSOCKS(conn net.Conn, h host.Host, password string) error {
	exchange := func(want, reply []byte) error {
		got := make([]byte, len(want))
		if _, err := io.ReadFull(conn, got); err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			return errors.New("incorrect SOCKS5 negotiation")
		}
		_, err := conn.Write(reply)
		return err
	}
	if err := exchange([]byte{5, 2, 0, 2}, []byte{5, 2}); err != nil {
		return err
	}
	auth := append([]byte{1, byte(len(h.Proxy.User))}, h.Proxy.User...)
	auth = append(append(auth, byte(len(password))), password...)
	if err := exchange(auth, []byte{1, 0}); err != nil {
		return err
	}
	dst := append([]byte{5, 1, 0, 3, byte(len(h.Address))}, h.Address...)
	dst = binary.BigEndian.AppendUint16(dst, uint16(h.Port))
	return exchange(dst, []byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 22})
}

func TestCancelPendingProxy(t *testing.T) {
	for _, tc := range []struct{ protocol, via string }{
		{host.ProxyHTTP, "context"},
		{host.ProxySOCKS5, "shutdown"},
		{host.ProxySOCKS5, "tab"},
	} {
		t.Run(tc.protocol+"/"+tc.via, func(t *testing.T) {
			l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			_ = l.SetDeadline(time.Now().Add(3 * time.Second))
			dir := t.TempDir()
			s := New(host.New(dir), dir)
			defer s.Shutdown()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			h := host.Host{Address: "test.invalid", User: "dev", Port: 22, Proxy: host.Proxy{Type: tc.protocol, Address: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port}}
			done := make(chan error, 1)
			go func() {
				_, err := s.Open(ctx, &h, 80, 24, Login{Attempt: "pending"})
				done <- err
			}()
			c, err := l.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
				t.Fatal(err)
			}
			switch tc.via {
			case "context":
				cancel()
			case "shutdown":
				s.Shutdown()
			case "tab":
				s.CancelOpen("pending")
			}
			if _, err := io.Copy(io.Discard, c); errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatal("proxy connection left open")
			}
			select {
			case err := <-done:
				if err == nil || len(s.tabs) != 0 || len(s.pending) != 0 {
					t.Fatal("cancelled session survived")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("Open did not stop")
			}
		})
	}
}

func TestProxyResponse(t *testing.T) {
	for _, status := range []int{200, 403, 407} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			l, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			peer := make(chan error, 1)
			go func() {
				conn, err := l.Accept()
				if err != nil {
					peer <- err
					return
				}
				defer conn.Close()
				if err = expectConnect(conn, "[2001:db8::1]:22", ""); err == nil {
					_, err = fmt.Fprintf(conn, "HTTP/1.1 %d private-detail\r\n\r\nSSH-2.0-fixture\r\n", status)
				}
				peer <- err
			}()
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			c, err := connectHTTP(ctx, l.Addr().String(), "[2001:db8::1]:22", "", "")
			if peerErr := <-peer; peerErr != nil {
				t.Fatal(peerErr)
			}
			if status != 200 {
				if err == nil || c != nil || strings.Contains(err.Error(), "private-detail") {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			buf, err := io.ReadAll(c)
			if err != nil || string(buf) != "SSH-2.0-fixture\r\n" {
				t.Fatalf("lost banner: %q %v", buf, err)
			}
		})
	}
}

func TestGlobalProxyAndDirectOverride(t *testing.T) {
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	proxyPort := l.Addr().(*net.TCPAddr).Port

	s.SetProxyResolver(func(targetHost string) (config.ResolvedProxy, bool, error) {
		return config.ResolvedProxy{
			Type:     host.ProxyHTTP,
			Address:  "127.0.0.1",
			Port:     proxyPort,
			User:     "globaluser",
			Password: "global-secret",
		}, true, nil
	})

	// 1) effectiveProxy precedence: default (empty/direct) connects directly; explicit ProxyGlobal follows global; custom overrides.
	hDefault := host.Host{Address: "remote.invalid", User: "dev", Port: 22}
	if p, pw, err := s.connections.effectiveProxy(hDefault, ""); err != nil || p != (host.Proxy{}) || pw != "" {
		t.Fatalf("expected default host to connect directly: %+v %q %v", p, pw, err)
	}
	hDirect := host.Host{Address: "remote.invalid", User: "dev", Port: 22, Proxy: host.Proxy{Type: host.ProxyDirect}}
	if p, pw, err := s.connections.effectiveProxy(hDirect, ""); err != nil || p != (host.Proxy{}) || pw != "" {
		t.Fatalf("expected direct host to bypass global proxy: %+v %q %v", p, pw, err)
	}
	hGlobal := host.Host{Address: "remote.invalid", User: "dev", Port: 22, Proxy: host.Proxy{Type: host.ProxyGlobal}}
	if p, pw, err := s.connections.effectiveProxy(hGlobal, ""); err != nil || p.Type != host.ProxyHTTP || p.Port != proxyPort || p.User != "globaluser" || pw != "global-secret" {
		t.Fatalf("expected ProxyGlobal to follow global proxy: %+v %q %v", p, pw, err)
	}
	hCustom := host.Host{Address: "remote.invalid", User: "dev", Port: 22, Proxy: host.Proxy{Type: host.ProxySOCKS5, Address: "127.0.0.1", Port: 1080, User: "custom"}}
	if p, pw, err := s.connections.effectiveProxy(hCustom, "custom-pw"); err != nil || p.Type != host.ProxySOCKS5 || p.Port != 1080 || pw != "custom-pw" {
		t.Fatalf("expected custom proxy to override global proxy: %+v %q %v", p, pw, err)
	}

	// 2) command() allows default direct host with localPort=0 and configures HostKeyAlias for global relay localPort>0.
	if _, args, err := s.terminalService.command(&hDefault, 0); err != nil {
		t.Fatalf("default direct command failed: %v", err)
	} else if strings.Contains(strings.Join(args, " "), "HostKeyAlias=") {
		t.Fatalf("default direct should not rewrite HostKeyAlias: %v", args)
	}
	if _, args, err := s.terminalService.command(&hGlobal, 45678); err != nil {
		t.Fatalf("global relay command failed: %v", err)
	} else {
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "HostKeyAlias=remote.invalid") || !strings.Contains(joined, "HostName=127.0.0.1") {
			t.Fatalf("global relay missing HostKeyAlias/HostName: %v", args)
		}
	}

	// 3) End-to-end Open with ProxyGlobal routes through global proxy with stored password without prompting.
	_, key := testKey(t)
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.AddHostKey(key)
	h := host.Host{Address: "global-routed.invalid", User: "dev", Port: 2222, Proxy: host.Proxy{Type: host.ProxyGlobal}}
	items, err := book.Save(h)
	if err != nil {
		t.Fatal(err)
	}
	h = items[0]
	line := knownhosts.Line([]string{destination(h)}, key.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		err = expectConnect(conn, destination(h), "globaluser:global-secret")
		if err == nil {
			_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
		}
		if err == nil {
			err = replyMarker(conn, server)
		}
		done <- err
	}()

	result, err := s.Open(t.Context(), &h, 80, 24, Login{})
	if err != nil || result.ID == "" || result.Step != "" {
		t.Fatalf("open via global proxy: %+v %v", result, err)
	}
	readUntil(t, s, result.ID, "TERMIGO-PEER-OK")
	if err := s.Write(result.ID, "received\r"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	s.Close(result.ID)
}

func TestProxyNodePerHostAndGlobalDialing(t *testing.T) {
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()

	_, key := testKey(t)
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.AddHostKey(key)

	var seenNodeID, seenTarget string
	s.SetProxyResolver(func(targetHost string) (config.ResolvedProxy, bool, error) {
		return config.ResolvedProxy{Type: config.ProxyTypeNode, NodeID: "pn_global"}, true, nil
	})
	s.SetProxyNodeDialer(func(ctx context.Context, nodeID, network, addr string) (net.Conn, error) {
		seenNodeID = nodeID
		seenTarget = addr
		clientConn, serverConn := net.Pipe()
		go func() {
			defer serverConn.Close()
			_ = replyMarker(serverConn, server)
		}()
		return clientConn, nil
	})

	// 1) Default host connects directly; host explicitly set to ProxyGlobal inherits ProxyNode + global NodeID.
	hDefault := host.Host{Address: "global-node.invalid", User: "dev", Port: 22}
	if p, pw, err := s.connections.effectiveProxy(hDefault, ""); err != nil || p != (host.Proxy{}) || pw != "" {
		t.Fatalf("expected default host to stay direct: %+v %q %v", p, pw, err)
	}
	hGlobal := host.Host{Address: "global-node.invalid", User: "dev", Port: 22, Proxy: host.Proxy{Type: host.ProxyGlobal}}
	if p, pw, err := s.connections.effectiveProxy(hGlobal, ""); err != nil || p.Type != host.ProxyNode || p.NodeID != "pn_global" || pw != "" {
		t.Fatalf("expected global proxy node: %+v %q %v", p, pw, err)
	}

	// 2) Host overriding with a specific node uses its own NodeID without prompting for proxy password.
	hCustomNode := host.Host{
		Address: "custom-node.invalid",
		User:    "dev",
		Port:    2222,
		Proxy:   host.Proxy{Type: host.ProxyNode, NodeID: "pn_custom"},
	}
	items, err := book.Save(hCustomNode)
	if err != nil {
		t.Fatal(err)
	}
	hCustomNode = items[0]
	line := knownhosts.Line([]string{destination(hCustomNode)}, key.PublicKey()) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}

	result, err := s.Open(t.Context(), &hCustomNode, 80, 24, Login{})
	if err != nil || result.ID == "" || result.Step != "" {
		t.Fatalf("open via custom proxy node: %+v %v", result, err)
	}
	if seenNodeID != "pn_custom" || seenTarget != "custom-node.invalid:2222" {
		t.Fatalf("unexpected node dial args: nodeID=%q target=%q", seenNodeID, seenTarget)
	}
	readUntil(t, s, result.ID, "TERMIGO-PEER-OK")
	if err := s.Write(result.ID, "received\r"); err != nil {
		t.Fatal(err)
	}
	s.Close(result.ID)
}

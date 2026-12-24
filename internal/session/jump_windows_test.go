package session

import (
	"bytes"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Only run the in-memory SSH marker on an expected channel. The fixture
// doesn't resolve or connect to any host requested by a client.
type fixtureChannel struct {
	net.Conn
	stream ssh.Channel
}

func (c fixtureChannel) Read(p []byte) (int, error)  { return c.stream.Read(p) }
func (c fixtureChannel) Write(p []byte) (int, error) { return c.stream.Write(p) }
func (c fixtureChannel) Close() error                { return c.stream.Close() }

func serveJump(l net.Listener, jump, target *ssh.ServerConfig, viaProxy bool) error {
	c, err := l.Accept()
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(8 * time.Second))
	if viaProxy {
		if err := expectConnect(c, "gateway.invalid:22", "proxyuser:only-for-proxy"); err != nil {
			return err
		}
		if _, err := io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
			return err
		}
	}
	conn, channels, requests, err := ssh.NewServerConn(c, jump)
	if err != nil {
		return err
	}
	defer conn.Close()
	go ssh.DiscardRequests(requests)
	ch, ok := <-channels
	if !ok || ch.ChannelType() != "direct-tcpip" {
		return errors.New("expected target channel")
	}
	var req struct {
		Host       string
		Port       uint32
		Origin     string
		OriginPort uint32
	}
	if ssh.Unmarshal(ch.ExtraData(), &req) != nil || req.Host != "target.invalid" || req.Port != 2202 {
		return errors.New("incorrect destination")
	}
	stream, requests, err := ch.Accept()
	if err != nil {
		return err
	}
	defer stream.Close()
	go ssh.DiscardRequests(requests)
	return replyMarker(fixtureChannel{c, stream}, target)
}

func TestJumpLogin(t *testing.T) {
	for _, mode := range []string{"prompt", "file", "stored"} {
		t.Run(mode, func(t *testing.T) { testJumpLogin(t, mode) })
	}
}

func testJumpLogin(t *testing.T, mode string) {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()
	if err := book.UnlockVault("test-only-master", true); err != nil {
		t.Fatal(err)
	}
	jumpHost := host.Host{Address: "127.0.0.1", User: "gateway", Port: l.Addr().(*net.TCPAddr).Port}
	_, jumpKey := testKey(t)
	_, targetKey := testKey(t)
	jump := &ssh.ServerConfig{}
	jump.AddHostKey(jumpKey)
	var sent atomic.Int32
	const jumpSecret = "fixture-gateway"
	edit := host.CredentialEdit{}
	if mode == "file" {
		jumpHost.Proxy = host.Proxy{Type: host.ProxyHTTP, Address: jumpHost.Address, Port: jumpHost.Port, User: "proxyuser"}
		jumpHost.Address, jumpHost.Port = "gateway.invalid", 22
		priv, signer := testKey(t)
		block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(jumpSecret))
		if err != nil {
			t.Fatal(err)
		}
		jumpHost.Auth = host.AuthKey
		jumpHost.IdentityFile = filepath.Join(dir, "id_test")
		if err := os.WriteFile(jumpHost.IdentityFile, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
		jump.PublicKeyCallback = func(m ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if m.User() != "gateway" || !bytes.Equal(k.Marshal(), signer.PublicKey().Marshal()) {
				return nil, errors.New("unexpected key")
			}
			return nil, nil
		}
	} else {
		jump.PasswordCallback = func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if m.User() != "gateway" || string(p) != jumpSecret {
				return nil, errors.New("invalid gateway login")
			}
			return nil, nil
		}
		if mode == "stored" {
			jumpHost.Auth = host.AuthPassword
			edit = host.CredentialEdit{Action: "store", Secret: jumpSecret}
		}
	}
	items, err := book.SaveCredential(jumpHost, edit)
	if err != nil {
		t.Fatal(err)
	}
	jumpHost = items[0]
	h := host.Host{User: "dev", Address: "target.invalid", Port: 2202, JumpID: jumpHost.ID}
	target := &ssh.ServerConfig{NoClientAuth: mode == "stored"}
	target.AddHostKey(targetKey)
	edit = host.CredentialEdit{}
	if mode == "stored" {
		// The native OpenSSH target uses the same profile's real target name.
		entry := knownhosts.Line([]string{destination(h)}, targetKey.PublicKey()) + "\n"
		if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(entry), 0600); err != nil {
			t.Fatal(err)
		}
	} else {
		h.Auth = host.AuthPassword
		edit = host.CredentialEdit{Action: "store", Secret: "fixture-target"}
		target.PasswordCallback = func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			sent.Add(1)
			if m.User() != "dev" || string(p) != "fixture-target" {
				return nil, errors.New("invalid target login")
			}
			return nil, nil
		}
	}
	items, err = book.SaveCredential(h, edit)
	if err != nil {
		t.Fatal(err)
	}
	h = items[1]
	login := Login{}
	connect := func(want string) OpenResult {
		t.Helper()
		_ = l.SetDeadline(time.Now().Add(5 * time.Second))
		done := make(chan error, 1)
		go func() { done <- serveJump(l, jump, target, mode == "file") }()
		r, err := s.Open(t.Context(), &h, 100, 30, login)
		if err != nil || r.Step != want {
			t.Fatalf("want %q, got %+v %v", want, r, err)
		}
		if want != "" {
			if r.ID != "" || r.Jump == nil || !reflect.DeepEqual(*r.Jump, jumpHost) || <-done == nil {
				t.Fatal("invalid login challenge")
			}
			login.Jump = r.Jump
			return r
		}
		readUntil(t, s, r.ID, "TERMIGO-PEER-OK")
		if err := s.Write(r.ID, "received\r"); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil && !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		s.Close(r.ID)
		return r
	}
	if mode == "file" {
		result, err := s.Open(t.Context(), &h, 100, 30, login)
		if err != nil || result.Step != "proxy" || result.Jump == nil {
			t.Fatalf("missing proxy challenge: %+v %v", result, err)
		}
		login.Jump, login.ProxyPassword = result.Jump, "only-for-proxy"
	}
	login.JumpConfirmed = connect("trustJump").Fingerprint
	if login.JumpConfirmed != ssh.FingerprintSHA256(jumpKey.PublicKey()) {
		t.Fatal("wrong gateway key")
	}
	if mode != "stored" {
		connect("jump")
		login.JumpSecret = jumpSecret
		login.Confirmed = connect("trust").Fingerprint
		if login.Confirmed != ssh.FingerprintSHA256(targetKey.PublicKey()) || sent.Load() != 0 {
			t.Fatal("target not verified independently")
		}
	}
	connect("")
	if mode != "stored" && sent.Load() != 1 {
		t.Fatal("missing target login")
	}
	jumpHost.User = "other"
	if _, err := book.SaveCredential(jumpHost, host.CredentialEdit{Action: "forget"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(t.Context(), &h, 100, 30, login); err == nil {
		t.Fatal("accepted a stale gateway prompt")
	}
}

func serveMultiJump(l net.Listener, hop1, hop2, target *ssh.ServerConfig) error {
	c, err := l.Accept()
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(8 * time.Second))
	conn1, channels1, requests1, err := ssh.NewServerConn(c, hop1)
	if err != nil {
		return err
	}
	defer conn1.Close()
	go ssh.DiscardRequests(requests1)
	ch1, ok := <-channels1
	if !ok || ch1.ChannelType() != "direct-tcpip" {
		return errors.New("expected hop2 channel")
	}
	var req1 struct {
		Host       string
		Port       uint32
		Origin     string
		OriginPort uint32
	}
	if ssh.Unmarshal(ch1.ExtraData(), &req1) != nil || req1.Host != "hop2.invalid" || req1.Port != 2222 {
		return errors.New("incorrect hop2 destination")
	}
	stream1, reqs1, err := ch1.Accept()
	if err != nil {
		return err
	}
	defer stream1.Close()
	go ssh.DiscardRequests(reqs1)

	conn2, channels2, requests2, err := ssh.NewServerConn(fixtureChannel{c, stream1}, hop2)
	if err != nil {
		return err
	}
	defer conn2.Close()
	go ssh.DiscardRequests(requests2)
	ch2, ok := <-channels2
	if !ok || ch2.ChannelType() != "direct-tcpip" {
		return errors.New("expected target channel")
	}
	var req2 struct {
		Host       string
		Port       uint32
		Origin     string
		OriginPort uint32
	}
	if ssh.Unmarshal(ch2.ExtraData(), &req2) != nil || req2.Host != "target.invalid" || req2.Port != 2202 {
		return errors.New("incorrect target destination")
	}
	stream2, reqs2, err := ch2.Accept()
	if err != nil {
		return err
	}
	defer stream2.Close()
	go ssh.DiscardRequests(reqs2)
	return replyMarker(fixtureChannel{c, stream2}, target)
}

func TestMultiHopJumpLogin(t *testing.T) {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()
	if err := book.UnlockVault("test-only-master", true); err != nil {
		t.Fatal(err)
	}

	_, key1 := testKey(t)
	_, key2 := testKey(t)
	_, targetKey := testKey(t)

	hop1Cfg := &ssh.ServerConfig{
		PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if m.User() != "gw1" || string(p) != "secret-1" {
				return nil, errors.New("invalid hop1 login")
			}
			return nil, nil
		},
	}
	hop1Cfg.AddHostKey(key1)

	hop2Cfg := &ssh.ServerConfig{
		PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if m.User() != "gw2" || string(p) != "secret-2" {
				return nil, errors.New("invalid hop2 login")
			}
			return nil, nil
		},
	}
	hop2Cfg.AddHostKey(key2)

	var targetLogins atomic.Int32
	targetCfg := &ssh.ServerConfig{
		PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			targetLogins.Add(1)
			if m.User() != "dev" || string(p) != "secret-target" {
				return nil, errors.New("invalid target login")
			}
			return nil, nil
		},
	}
	targetCfg.AddHostKey(targetKey)

	items, err := book.Save(host.Host{Address: "127.0.0.1", User: "gw1", Port: l.Addr().(*net.TCPAddr).Port})
	if err != nil {
		t.Fatal(err)
	}
	hop1Host := items[0]
	items, err = book.Save(host.Host{Address: "hop2.invalid", User: "gw2", Port: 2222})
	if err != nil {
		t.Fatal(err)
	}
	hop2Host := items[1]
	items, err = book.SaveCredential(
		host.Host{Address: "target.invalid", User: "dev", Port: 2202, Auth: host.AuthPassword, JumpIDs: []string{hop1Host.ID, hop2Host.ID}},
		host.CredentialEdit{Action: "store", Secret: "secret-target"},
	)
	if err != nil {
		t.Fatal(err)
	}
	targetHost := items[2]

	login := Login{JumpSecrets: map[string]string{}, JumpConfirms: map[string]string{}}
	step := func(want string, wantIdx int) OpenResult {
		t.Helper()
		_ = l.SetDeadline(time.Now().Add(5 * time.Second))
		done := make(chan error, 1)
		go func() { done <- serveMultiJump(l, hop1Cfg, hop2Cfg, targetCfg) }()
		r, err := s.Open(t.Context(), &targetHost, 100, 30, login)
		if err != nil || r.Step != want || r.JumpIndex != wantIdx {
			t.Fatalf("want step=%q idx=%d, got %+v err=%v", want, wantIdx, r, err)
		}
		if len(r.Jumps) != 2 || r.Jumps[0].ID != hop1Host.ID || r.Jumps[1].ID != hop2Host.ID {
			t.Fatalf("unexpected jumps slice: %+v", r.Jumps)
		}
		if want != "" {
			if r.ID != "" || r.Jump == nil || <-done == nil {
				t.Fatalf("invalid challenge: %+v", r)
			}
			login.Jumps = r.Jumps
			login.Jump = r.Jump
			return r
		}
		readUntil(t, s, r.ID, "TERMIGO-PEER-OK")
		if err := s.Write(r.ID, "received\r"); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil && !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		s.Close(r.ID)
		return r
	}

	// Hop 1: fingerprint then password.
	r := step("trustJump", 0)
	if r.Fingerprint != ssh.FingerprintSHA256(key1.PublicKey()) || r.Jump.ID != hop1Host.ID {
		t.Fatalf("wrong hop1 fingerprint challenge: %+v", r)
	}
	login.JumpConfirms[hop1Host.ID] = r.Fingerprint

	r = step("jump", 0)
	if r.Jump.ID != hop1Host.ID {
		t.Fatalf("wrong hop1 auth challenge: %+v", r)
	}
	login.JumpSecrets[hop1Host.ID] = "secret-1"

	// Hop 2: fingerprint then password.
	r = step("trustJump", 1)
	if r.Fingerprint != ssh.FingerprintSHA256(key2.PublicKey()) || r.Jump.ID != hop2Host.ID {
		t.Fatalf("wrong hop2 fingerprint challenge: %+v", r)
	}
	login.JumpConfirms[hop2Host.ID] = r.Fingerprint

	r = step("jump", 1)
	if r.Jump.ID != hop2Host.ID {
		t.Fatalf("wrong hop2 auth challenge: %+v", r)
	}
	login.JumpSecrets[hop2Host.ID] = "secret-2"

	// Target: fingerprint then full connection.
	r = step("trust", 0)
	if r.Fingerprint != ssh.FingerprintSHA256(targetKey.PublicKey()) || targetLogins.Load() != 0 {
		t.Fatalf("wrong target trust challenge: %+v", r)
	}
	login.Confirmed = r.Fingerprint

	step("", 0)
	if targetLogins.Load() != 1 {
		t.Fatalf("expected 1 target login, got %d", targetLogins.Load())
	}

	// Modifying hop2 must invalidate stale login snapshot.
	hop2Host.User = "changed"
	if _, err := book.Save(hop2Host); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(t.Context(), &targetHost, 100, 30, login); err == nil {
		t.Fatal("accepted stale second-hop snapshot")
	}
}

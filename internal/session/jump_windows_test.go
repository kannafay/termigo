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

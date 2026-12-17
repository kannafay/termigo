package session

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestRefuseRevokedAndInvalidTrustRecords(t *testing.T) {
	_, signer := testKey(t)
	key := signer.PublicKey()
	addr := "example.test:22"
	s := New(nil, t.TempDir())
	name := filepath.Join(s.directory, "known_hosts")
	for _, input := range []string{"@revoked " + knownhosts.Line([]string{addr}, key) + "\n", "invalid record\n"} {
		if err := os.WriteFile(name, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		check := s.verifyHost(ssh.FingerprintSHA256(key))
		if err := check(addr, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 22}, key); !errors.Is(err, errHostKey) && !errors.Is(err, errTrustFile) {
			t.Fatalf("confirmation overrode trust policy: %v", err)
		}
		if current, err := os.ReadFile(name); err != nil || string(current) != input {
			t.Fatal("rewrote trust file")
		}
	}
}

func testKey(t *testing.T) (ed25519.PrivateKey, ssh.Signer) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return priv, signer
}

func TestSecureLogin(t *testing.T) {
	t.Run("password", func(t *testing.T) { testLogin(t, host.AuthPassword, false) })
	t.Run("key", func(t *testing.T) { testLogin(t, host.AuthKey, false) })
	t.Run("pasted key", func(t *testing.T) { testLogin(t, host.AuthKey, true) })
}

func testLogin(t *testing.T, mode string, pasted bool) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()
	const master = "temporary-test-only"
	if err := book.UnlockVault(master, true); err != nil {
		t.Fatal(err)
	}
	server := &ssh.ServerConfig{}
	_, serverKey := testKey(t)
	server.AddHostKey(serverKey)
	var attempts atomic.Int32
	h := host.Host{Address: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "tester", Auth: mode}
	edit := host.CredentialEdit{Action: "store", Secret: "only-for-fixture"}
	if mode == host.AuthKey {
		priv, signer := testKey(t)
		block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(edit.Secret))
		if err != nil {
			t.Fatal(err)
		}
		if pasted {
			edit.PrivateKey = string(pem.EncodeToMemory(block))
		} else {
			h.IdentityFile = filepath.Join(dir, "testkey")
			if err := os.WriteFile(h.IdentityFile, pem.EncodeToMemory(block), 0600); err != nil {
				t.Fatal(err)
			}
		}
		wrong := edit
		wrong.Secret = "wrong"
		if _, err := book.SaveCredential(h, wrong); err == nil {
			t.Fatal("wrong passphrase accepted")
		}
		server.PublicKeyCallback = func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			attempts.Add(1)
			if c.User() != h.User || !bytes.Equal(k.Marshal(), signer.PublicKey().Marshal()) {
				return nil, errors.New("wrong identity")
			}
			return nil, nil
		}
	} else {
		server.PasswordCallback = func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			attempts.Add(1)
			if c.User() != h.User || string(p) != edit.Secret {
				return nil, errors.New("wrong password")
			}
			return nil, nil
		}
	}
	saved, err := book.SaveCredential(h, edit)
	if err != nil {
		t.Fatal(err)
	}
	if mode == host.AuthKey {
		if saved[0].KeyFingerprint == "" || saved[0].IdentityFile != "" {
			t.Fatal("key not imported")
		}
		if !pasted {
			if err := os.Remove(h.IdentityFile); err != nil {
				t.Fatal(err)
			}
		}
	}
	h = saved[0]
	if _, _, err := s.command(&h, 0); err == nil {
		t.Fatal("allowed fallback to ssh.exe")
	}
	book.LockVault()
	if result, err := s.Open(t.Context(), &h, 90, 24, Login{}); err != nil || result.Step != "unlock" {
		t.Fatal("did not request unlock")
	}
	if err := book.UnlockVault(master, false); err != nil {
		t.Fatal(err)
	}
	fake := h
	fake.User = "different"
	if _, err := s.Open(t.Context(), &fake, 90, 24, Login{}); err == nil {
		t.Fatal("accepted a stale tab")
	}
	connect := func(confirmed string, wantSession bool) (OpenResult, error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- serveMarker(l, server) }()
		r, err := s.Open(t.Context(), &h, 90, 24, Login{Confirmed: confirmed})
		if wantSession {
			if err != nil || r.ID == "" {
				t.Fatalf("open: %v %+v", err, r)
			}
			readUntil(t, s, r.ID, "TERMIGO-PEER-OK")
			if err := s.Resize(r.ID, 120, 32); err != nil {
				t.Fatal(err)
			}
			if err := s.Write(r.ID, "received\r"); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			s.Close(r.ID)
		} else if r.ID != "" || <-done == nil {
			t.Fatal("unexpected session")
		}
		return r, err
	}
	first, err := connect("", false)
	if err != nil || first.Fingerprint != ssh.FingerprintSHA256(serverKey.PublicKey()) {
		t.Fatalf("challenge: %+v %v", first, err)
	}
	if _, err := connect("SHA256:incorrect", false); !errors.Is(err, errHostKey) {
		t.Fatalf("wrong confirmation: %v", err)
	}
	if attempts.Load() != 0 {
		t.Fatal("credential sent before host verification")
	}
	connect(first.Fingerprint, true)
	connect("", true)
	count := attempts.Load()
	if count < 2 {
		t.Fatal("missing authentication attempts")
	}
	server.PreAuthConnCallback = func(ssh.ServerPreAuthConn) { book.LockVault() }
	if result, err := connect("", false); err != nil || result.Step != "unlock" || attempts.Load() != count {
		t.Fatalf("lock during handshake: %+v %v", result, err)
	}
	server.PreAuthConnCallback = nil
	if err := book.UnlockVault(master, false); err != nil {
		t.Fatal(err)
	}
	_, changed := testKey(t)
	server.AddHostKey(changed)
	if _, err := connect(ssh.FingerprintSHA256(changed.PublicKey()), false); !errors.Is(err, errHostKey) || attempts.Load() != count {
		t.Fatalf("changed server key: %v", err)
	}
}

func TestCancelSSHHandshake(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	dir := t.TempDir()
	service := New(host.New(dir), dir)
	defer service.Shutdown()
	go func() {
		h := host.Host{Address: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "tester"}
		conn, err := dialTarget(ctx, h, "")
		if err == nil {
			_, err = service.openSecure(ctx, conn, h, 80, 24, "")
		}
		done <- err
	}()
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	cancel()
	if _, err := io.Copy(io.Discard, conn); err != nil && errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("connection not closed on tab cancellation")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled session was established")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handshake continued after tab was closed")
	}
}

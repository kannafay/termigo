package session

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

func readUntil(t *testing.T, svc *Service, id string, needle string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var output strings.Builder
	for !strings.Contains(output.String(), needle) {
		chunk, err := svc.Read(ctx, id)
		if err != nil || chunk.Data == "" {
			t.Fatalf("did not see %q: %v, got %q", needle, err, output.String())
		}
		decoded, err := base64.StdEncoding.DecodeString(chunk.Data)
		if err != nil {
			t.Fatal(err)
		}
		output.Write(decoded)
	}
}

func TestLocalTerminal(t *testing.T) {
	dir := t.TempDir()
	svc := New(host.New(dir), dir)
	t.Cleanup(svc.Shutdown)
	opened, err := svc.Open(t.Context(), nil, 90, 24, Login{})
	id := opened.ID
	if err != nil {
		t.Fatal(err)
	}
	readUntil(t, svc, id, "PS ")
	if err := svc.Resize(id, 110, 36); err != nil {
		t.Fatal(err)
	}
	if err := svc.Write(id, "Write-Output (72 * 99)\r"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, svc, id, "7128")
	svc.Close(id)
	if err := svc.Write(id, "x"); err == nil {
		t.Fatal("wrote to closed tab")
	}
}

func TestSessionAuthentication(t *testing.T) {
	dir := t.TempDir()
	svc := New(host.New(dir), dir)
	t.Cleanup(svc.Shutdown)
	h := host.Host{Address: "db.example.test", User: "dev", Port: 22}
	_, args, err := svc.command(&h, 0)
	if err != nil || strings.Contains(strings.Join(args, " "), "PreferredAuthentications") {
		t.Fatalf("legacy OpenSSH defaults: %v %v", args, err)
	}
	if !slices.Contains(args, "ConnectTimeout=15") ||
		!slices.Contains(args, "ServerAliveInterval=30") || !slices.Contains(args, "ServerAliveCountMax=3") {
		t.Fatalf("missing SSH timeout or keepalives: %v", args)
	}
	h.Auth = host.AuthPassword
	_, args, err = svc.command(&h, 0)
	if err != nil || !slices.Contains(args, "PreferredAuthentications=password,keyboard-interactive") {
		t.Fatalf("password mode: %v %v", args, err)
	}
	h.Auth = host.AuthKey
	h.IdentityFile = filepath.Join(dir, "my key")
	if _, _, err = svc.command(&h, 0); err == nil {
		t.Fatal("missing identity silently ignored")
	}
	if err := os.WriteFile(h.IdentityFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	_, args, err = svc.command(&h, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"IdentitiesOnly=yes", "PreferredAuthentications=publickey", "-i", h.IdentityFile} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %q in %v", want, args)
		}
	}
}

// The peer is local, ephemeral and can only reply with a fixed test marker.
// It cannot execute commands and never reads real credentials.
func TestLoopbackSSH(t *testing.T) {
	if _, err := os.Stat(filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")); err != nil {
		t.Skip("system OpenSSH client missing")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	settings := &ssh.ServerConfig{NoClientAuth: true}
	settings.AddHostKey(signer)
	done := make(chan error, 1)
	go func() { done <- serveMarker(listener, settings) }()

	dir := filepath.Join(t.TempDir(), "Termigo QA")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	line := fmt.Sprintf("[127.0.0.1]:%d %s", port, ssh.MarshalAuthorizedKey(signer.PublicKey()))
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	book := host.New(dir)
	selected, err := book.Save(host.Host{Address: "127.0.0.1", User: "termigo", Port: port})
	if err != nil {
		t.Fatal(err)
	}
	svc := New(book, dir)
	defer svc.Shutdown()
	opened, err := svc.Open(t.Context(), &selected[0], 100, 30, Login{})
	id := opened.ID
	if err != nil {
		t.Fatal(err)
	}
	readUntil(t, svc, id, "TERMIGO-PEER-OK")
	if err := svc.Write(id, "received\r"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func serveMarker(l net.Listener, config *ssh.ServerConfig) error {
	conn, err := l.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()
	return replyMarker(conn, config)
}

func replyMarker(conn net.Conn, config *ssh.ServerConfig) error {
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	server, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return err
	}
	defer server.Close()
	go ssh.DiscardRequests(requests)
	channel, ok := <-channels
	if !ok || channel.ChannelType() != "session" {
		return fmt.Errorf("no session request")
	}
	shell, reqs, err := channel.Accept()
	if err != nil {
		return err
	}
	defer shell.Close()
	for req := range reqs {
		if req.Type == "shell" {
			if err := req.Reply(true, nil); err != nil {
				return err
			}
			if _, err := shell.Write([]byte("TERMIGO-PEER-OK\r\n")); err != nil {
				return err
			}
			// Keep this channel alive until the terminal confirms the round trip.
			in := make([]byte, 256)
			n := 0
			for !strings.Contains(string(in[:n]), "received") {
				if n == len(in) {
					return fmt.Errorf("unexpected terminal reply")
				}
				got, err := shell.Read(in[n:])
				if err != nil {
					return err
				}
				n += got
			}
			_, err = shell.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
			return err
		}
		_ = req.Reply(req.Type == "pty-req", nil)
	}
	return fmt.Errorf("no shell request")
}

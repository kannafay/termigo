//go:build integration

package session

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/files"
	"github.com/kannafay/termigo/internal/host"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// The fixture only accepts the SFTP subsystem. Its files live in memory.
func serveFiles(l net.Listener, config *ssh.ServerConfig, handlers sftp.Handlers, ready chan<- net.Conn) {
	c, err := l.Accept()
	if err != nil {
		return
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(8 * time.Second))
	conn, channels, requests, err := ssh.NewServerConn(c, config)
	if err != nil {
		return
	}
	defer conn.Close()
	go ssh.DiscardRequests(requests)
	ch, ok := <-channels
	if !ok || ch.ChannelType() != "session" {
		return
	}
	stream, requests, err := ch.Accept()
	if err != nil {
		return
	}
	defer stream.Close()
	req, ok := <-requests
	var sub struct{ Name string }
	if !ok || req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &sub) != nil || sub.Name != "sftp" {
		return
	}
	if ready == nil {
		_ = req.Reply(false, nil)
		return
	}
	_ = req.Reply(true, nil)
	go ssh.DiscardRequests(requests)
	server := sftp.NewRequestServer(stream, handlers, sftp.WithStartDirectory("/用户"))
	defer server.Close()
	ready <- c
	_ = server.Serve()
}

func TestTransferTaskIsolation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := New(nil, t.TempDir())
	f := &fileSession{cancel: cancel, task: "B", meter: &files.Meter{}}
	s.tabs["browser"] = f
	if s.TransferProgress("browser", "B") == nil || s.TransferProgress("browser", "A") != nil || s.TransferProgress("unknown", "B") != nil {
		t.Fatal("wrong transfer progress")
	}
	s.CancelTransfer("browser", "A")
	if ctx.Err() != nil {
		t.Fatal("late cancellation affected the next task")
	}
	s.CancelTransfer("browser", "B")
	if ctx.Err() == nil {
		t.Fatal("active task not cancelled")
	}
}

func TestSFTP(t *testing.T) {
	t.Parallel()
	l := loopback(t)
	dir := t.TempDir()
	book := host.New(dir)
	s := New(book, dir)
	defer s.Shutdown()
	var attempts atomic.Int32
	const secret = "fixture-only"
	config := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		attempts.Add(1)
		if string(password) != secret {
			return nil, errors.New("denied")
		}
		return nil, nil
	}}
	_, key := testKey(t)
	config.AddHostKey(key)
	port := l.Addr().(*net.TCPAddr).Port
	h := host.Host{Address: "127.0.0.1", User: "tester", Port: port}
	// Binding this occupied port would fail if the browser started forwards.
	h.Forwards = []host.Forward{{Direction: host.ForwardLocal, ListenPort: port, Address: h.Address, Port: 80}}
	handlers := sftp.InMemHandler()
	for _, path := range []string{"/用户", "/用户/空 目录"} {
		if err := handlers.FileCmd.Filecmd(sftp.NewRequest("Mkdir", path)); err != nil {
			t.Fatal(err)
		}
	}
	write := sftp.NewRequest("Put", "/用户/.示例")
	write.Flags = 2 | 8 // SSH_FXF_WRITE | SSH_FXF_CREAT
	file, err := handlers.FilePut.Filewrite(write)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteAt([]byte("test"), 0); err != nil {
		t.Fatal(err)
	}
	ready := make(chan net.Conn, 1)
	open := func(login Login) (OpenResult, error) {
		go serveFiles(l, config, handlers, ready)
		return s.OpenSFTP(t.Context(), h, login)
	}
	trust, err := open(Login{})
	if err != nil || trust.Step != "trust" || trust.Fingerprint != ssh.FingerprintSHA256(key.PublicKey()) {
		t.Fatalf("trust: %+v %v", trust, err)
	}
	prompt, err := open(Login{Confirmed: trust.Fingerprint})
	if err != nil || prompt.Step != "sftp" || attempts.Load() != 0 {
		t.Fatalf("prompt: %+v %v, attempts %d", prompt, err, attempts.Load())
	}
	if result, err := open(Login{Secret: "incorrect"}); err == nil || result.ID != "" {
		t.Fatal("accepted an invalid password")
	}
	result, err := open(Login{Secret: secret})
	if err != nil || result.ID == "" {
		t.Fatalf("open: %+v %v", result, err)
	}
	peer := <-ready
	read := func(path string) (string, string, int) {
		t.Helper()
		d, err := s.RemoteDirectory(t.Context(), result.ID, path)
		if err != nil {
			t.Fatal(err)
		}
		return d.Path, d.Parent, len(d.Entries)
	}
	home, err := s.RemoteDirectory(t.Context(), result.ID, "")
	if err != nil || home.Path != "/用户" || home.Parent != "/" || len(home.Entries) != 2 {
		t.Fatalf("home: %+v %v", home, err)
	}
	if home.Entries[0].Name != ".示例" || home.Entries[0].Kind != "file" || home.Entries[0].Size != 4 ||
		home.Entries[1].Kind != "directory" {
		t.Fatalf("entries: %+v", home.Entries)
	}
	doc, err := s.ReadRemoteText(t.Context(), result.ID, home.Path, ".示例")
	if err != nil || doc.Text != "test" || doc.Revision == "" {
		t.Fatalf("open remote file: %+v %v", doc, err)
	}
	if _, err := s.RemoteDirectory(t.Context(), result.ID, "/missing"); err == nil {
		t.Fatal("read a missing directory")
	}
	if path, parent, count := read("/用户/空 目录"); path != "/用户/空 目录" || parent != home.Path || count != 0 {
		t.Fatal("empty directory navigation")
	}
	if path, parent, _ := read("/"); path != "/" || parent != "" {
		t.Fatal("root navigation")
	}
	req := files.TransferRequest{Remote: home.Path, Local: t.TempDir(), Name: ".示例"}
	if _, err := s.Transfer(t.Context(), result.ID, req); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(req.Local, req.Name)); err != nil || string(data) != "test" {
		t.Fatalf("download: %q %v", data, err)
	}
	req.Remote, req.Upload = "/用户/空 目录", true
	if _, err := s.Transfer(t.Context(), result.ID, req); err != nil {
		t.Fatal(err)
	}
	if _, _, count := read(req.Remote); count != 1 {
		t.Fatal("upload missing")
	}
	change := files.Change{Path: req.Remote, Action: "file", Name: "新建.txt"}
	if err := s.ChangeRemote(t.Context(), result.ID, change); err != nil {
		t.Fatal(err)
	}
	if _, _, count := read(req.Remote); count != 2 {
		t.Fatal("new file missing from the active session")
	}
	var readers sync.WaitGroup
	start := make(chan struct{})
	for i := range 12 {
		readers.Go(func() {
			<-start
			path, name, want := home.Path, ".示例", "test"
			if i%2 != 0 {
				path, name, want = change.Path, change.Name, ""
			}
			next, err := s.ReadRemoteText(t.Context(), result.ID, path, name)
			if err != nil || next.Text != want || next.Revision == "" {
				t.Errorf("concurrent read of %s: %+v %v", name, next, err)
			}
		})
	}
	close(start)
	readers.Wait()
	_ = peer.Close()
	if err := s.WaitSFTP(t.Context(), result.ID); err != nil {
		t.Fatal(err)
	}
	s.Close(result.ID)
	edit := files.TextEdit{Path: home.Path, Name: ".示例", Revision: doc.Revision, Text: "draft"}
	if _, err := s.SaveRemoteText(t.Context(), result.ID, edit); err == nil {
		t.Fatal("saved on a closed session")
	}
	if _, err := s.Transfer(t.Context(), result.ID, req); err == nil {
		t.Fatal("transferred on a closed session")
	}
	change.Name = "closed.txt"
	if err := s.ChangeRemote(t.Context(), result.ID, change); err == nil {
		t.Fatal("changed a directory on a closed session")
	}
	if _, err := s.RemoteDirectory(t.Context(), result.ID, ""); err == nil {
		t.Fatal("accepted a closed session")
	}

	if err := book.UnlockVault("temporary-master", true); err != nil {
		t.Fatal(err)
	}
	h.Auth = host.AuthPassword
	saved, err := book.SaveCredential(h, host.CredentialEdit{Action: "store", Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	h = saved[0]
	book.LockVault()
	if r, err := s.OpenSFTP(t.Context(), h, Login{}); err != nil || r.Step != "unlock" {
		t.Fatalf("locked vault: %+v %v", r, err)
	}
	if err := book.UnlockVault("temporary-master", false); err != nil {
		t.Fatal(err)
	}
	result, err = open(Login{})
	if err != nil || result.ID == "" {
		t.Fatalf("saved login: %+v %v", result, err)
	}
	<-ready
	s.Close(result.ID)
	ready = nil
	if r, err := open(Login{}); err == nil || r.ID != "" {
		t.Fatal("server refused subsystem, session should fail")
	}
}

func TestSFTPReferencedKey(t *testing.T) {
	t.Parallel()
	l := loopback(t)
	dir := t.TempDir()
	s := New(host.New(dir), dir)
	defer s.Shutdown()
	priv, identity := testKey(t)
	const passphrase = "temporary-passphrase"
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(passphrase))
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	h := host.Host{Address: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "tester", Auth: host.AuthKey, IdentityFile: keyFile}
	config := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if !bytes.Equal(key.Marshal(), identity.PublicKey().Marshal()) {
			return nil, errors.New("unknown key")
		}
		return nil, nil
	}}
	_, serverKey := testKey(t)
	config.AddHostKey(serverKey)
	ready := make(chan net.Conn, 1)
	go serveFiles(l, config, sftp.InMemHandler(), ready)
	prompt, err := s.OpenSFTP(t.Context(), h, Login{Confirmed: ssh.FingerprintSHA256(serverKey.PublicKey())})
	if err != nil || prompt.Step != "sftp" {
		t.Fatalf("expected key passphrase prompt: %+v %v", prompt, err)
	}
	go serveFiles(l, config, sftp.InMemHandler(), ready)
	result, err := s.OpenSFTP(t.Context(), h, Login{Secret: passphrase})
	if err != nil || result.ID == "" {
		t.Fatalf("key login: %+v %v", result, err)
	}
	if _, err := s.RemoteDirectory(t.Context(), result.ID, "/"); err != nil {
		t.Fatal(err)
	}
}

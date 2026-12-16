//go:build integration

package session

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

const testLanguageRoot = "/用户/项目 ' $(echo test)"

// This peer echoes framed messages and never executes the requested command.
func serveLanguage(ch ssh.NewChannel) {
	stream, requests, err := ch.Accept()
	if err != nil {
		return
	}
	defer stream.Close()
	request, ok := <-requests
	var cmd struct{ Command string }
	if !ok || request.Type != "exec" || ssh.Unmarshal(request.Payload, &cmd) != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	_ = request.Reply(true, nil)
	reader := bufio.NewReader(stream)
	root, err := reader.ReadString('\n')
	if err != nil || root != testLanguageRoot+"\n" {
		return
	}
	expected, _ := languageCommand("gopls")
	missing, _ := languageCommand("pyright-langserver")
	switch cmd.Command {
	case missing:
		_, _ = fmt.Fprintln(stream, "missing")
	case expected:
		_, _ = fmt.Fprintln(stream, "ready")
		_, _ = io.Copy(stream, reader)
	}
}

func TestLanguageChannel(t *testing.T) {
	t.Parallel()
	listener := loopback(t)
	_, key := testKey(t)
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(key)
	go func() {
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(10 * time.Second))
		conn, channels, requests, err := ssh.NewServerConn(raw, config)
		if err != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(requests)
		for ch := range channels {
			go serveLanguage(ch)
		}
	}()
	transport, err := ssh.Dial("tcp", listener.Addr().String(), &ssh.ClientConfig{
		User: "fixture", HostKeyCallback: ssh.FixedHostKey(key.PublicKey()), Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()
	f := &fileSession{transport: transport}
	s.tabs["project"] = f
	start := func(root, name string) (string, error) {
		return s.StartLanguage(
			ctx,
			"project",
			root,
			name,
		)
	}
	if _, err := start("/a\nb", "gopls"); err == nil {
		t.Fatal("accepted multiline path")
	}
	if _, err := start(testLanguageRoot, "pyright-langserver"); err == nil || err.Error() != "远程主机未安装 pyright-langserver 或它不在 PATH 中" {
		t.Fatal("missing server", err)
	}
	open := func() string {
		t.Helper()
		id, err := start(testLanguageRoot, "gopls")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := open(), open()
	if first == second {
		t.Fatal("shared process token")
	}
	s.CloseLanguage("project", first)
	if data, err := s.ReadLanguage(ctx, "project", first); data != "" || err != nil {
		t.Fatal("closed channel", data, err)
	}
	if err := s.WriteLanguage(
		ctx,
		"other",
		second,
		"{}",
	); !errors.Is(err, errLanguageClosed) {
		t.Fatal("cross-session write", err)
	}
	messages := []string{`{"id":1,"result":"中文"}`, `{"id":2,"result":"😀"}`}
	for _, msg := range messages {
		if err := s.WriteLanguage(
			ctx,
			"project",
			second,
			msg,
		); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range messages {
		if got, err := s.ReadLanguage(ctx, "project", second); got != want || err != nil {
			t.Fatal("out of order", got, err)
		}
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := s.ReadLanguage(cancelled, "project", second); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	done := s.language("project", second).done
	s.Close("project")
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("project left the language server running")
	}
}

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

const testToolRoot = "/用户/项目 ' $(echo test)"

// This peer echoes framed messages and never executes the requested command.
func serveTool(ch ssh.NewChannel) {
	if ch.ChannelType() == "direct-tcpip" {
		var target struct {
			Host   string
			Port   uint32
			Origin string
			Source uint32
		}
		if ssh.Unmarshal(ch.ExtraData(), &target) != nil || target.Host != "127.0.0.1" || target.Port != 53211 {
			_ = ch.Reject(ssh.Prohibited, "unexpected destination")
			return
		}
		stream, requests, err := ch.Accept()
		if err != nil {
			return
		}
		defer stream.Close()
		go ssh.DiscardRequests(requests)
		_, _ = io.Copy(stream, stream)
		return
	}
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
	if err != nil || root != testToolRoot+"\n" {
		return
	}
	expected, _ := toolCommand("gopls")
	python, _ := toolCommand("debugpy")
	delve, _ := toolCommand("dlv")
	missing, _ := toolCommand("pyright-langserver")
	switch cmd.Command {
	case missing:
		_, _ = fmt.Fprintln(stream, "missing")
	case delve:
		_, _ = fmt.Fprintln(stream, "ready\nDAP server listening at: 127.0.0.1:53211")
		_, _ = io.Copy(io.Discard, reader)
	case expected, python:
		_, _ = fmt.Fprintln(stream, "ready")
		_, _ = io.Copy(stream, reader)
	}
}

func TestToolChannel(t *testing.T) {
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
			go serveTool(ch)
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
		return s.StartTool(
			ctx,
			"project",
			root,
			name,
		)
	}
	if _, err := start("/a\nb", "gopls"); err == nil {
		t.Fatal("accepted multiline path")
	}
	if _, err := start(testToolRoot, "pyright-langserver"); err == nil || err.Error() != "远程主机未安装 pyright-langserver 或它不在 PATH 中" {
		t.Fatal("missing server", err)
	}
	open := func(name string) string {
		t.Helper()
		id, err := start(testToolRoot, name)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := open("gopls"), open("gopls")
	if first == second {
		t.Fatal("shared process token")
	}
	s.CloseTool("project", first)
	if data, err := s.ReadTool(ctx, "project", first); data != "" || err != nil {
		t.Fatal("closed channel", data, err)
	}
	if err := s.WriteTool(
		ctx,
		"other",
		second,
		"{}",
	); !errors.Is(err, errToolClosed) {
		t.Fatal("cross-session write", err)
	}
	messages := []string{`{"id":1,"result":"中文"}`, `{"id":2,"result":"😀"}`}
	for _, msg := range messages {
		if err := s.WriteTool(
			ctx,
			"project",
			second,
			msg,
		); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range messages {
		if got, err := s.ReadTool(ctx, "project", second); got != want || err != nil {
			t.Fatal("out of order", got, err)
		}
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := s.ReadTool(cancelled, "project", second); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	const request = `{"type":"request","command":"threads","seq":3}`
	for _, name := range []string{"debugpy", "dlv"} {
		id := open(name)
		if err := s.WriteTool(ctx, "project", id, request); err != nil {
			t.Fatal(name, err)
		}
		if got, err := s.ReadTool(ctx, "project", id); err != nil || got != request {
			t.Fatal(name, got, err)
		}
		s.CloseTool("project", id)
	}
	done := s.tool("project", second).done
	s.Close("project")
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("project left the language server running")
	}
}

package session

import (
	"context"
	"errors"
	"testing"

	"github.com/kannafay/termigo/internal/files"
)

type blockedConsole struct {
	input  chan string
	resume chan struct{}
}

func (c blockedConsole) Resize(int, int) error { return nil }
func (c blockedConsole) Write(p []byte) (int, error) {
	c.input <- string(p)
	<-c.resume
	return len(p), nil
}

func TestInputIsolation(t *testing.T) {
	s := New(nil, "")
	defer s.Shutdown()
	open := func(id string) blockedConsole {
		c := blockedConsole{make(chan string, 2), make(chan struct{})}
		term := newTerminal(c, func() error { close(c.resume); return nil })
		close(term.done)
		s.tabs[id] = term
		return c
	}
	a, b := open("a"), open("b")
	send := func(id, text string) <-chan error {
		done := make(chan error, 1)
		go func() { done <- s.Write(id, text) }()
		return done
	}
	first := send("a", "one")
	<-a.input
	second := send("a", "two")
	other := send("b", "three")
	if <-b.input != "three" {
		t.Fatal("input sent to another terminal")
	}
	s.Close("a")
	if <-first != nil || <-second == nil || len(a.input) != 0 || len(other) != 0 {
		t.Fatal("queued input reached a closed console or disrupted another pane")
	}
	s.Close("b")
	if err := <-other; err != nil {
		t.Fatal(err)
	}
}

func TestSessionOperationBoundaries(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	stops := 0
	term := newTerminal(nil, func() error {
		stops++
		return nil
	})
	close(term.done)
	s.tabs["shell"] = term
	workspace := newFileSession(nil, nil)
	transfer, cancel := context.WithCancel(t.Context())
	defer cancel()
	workspace.cancel = cancel
	tool, stopTool := context.WithCancel(t.Context())
	defer stopTool()
	workspace.tools = map[string]*toolPipe{"server": {cancel: stopTool}}
	s.tabs["project"] = workspace

	if err := s.Write("project", "hello"); err == nil {
		t.Fatal("sent terminal input to a workspace")
	}
	if _, err := s.RemoteDirectory(t.Context(), "shell", "/"); !errors.Is(err, errFileClosed) {
		t.Fatalf("read directory on a terminal: %v", err)
	}
	if _, err := s.SaveRemoteText(t.Context(), "shell", files.TextEdit{}); !errors.Is(err, errFileClosed) {
		t.Fatalf("saved a file on a terminal: %v", err)
	}
	if _, err := s.GitStatus(t.Context(), "shell", "/project"); !errors.Is(err, errFileClosed) {
		t.Fatalf("queried Git on a terminal: %v", err)
	}
	if _, err := s.StartTool(t.Context(), "shell", "/project", "gopls"); !errors.Is(err, errFileClosed) {
		t.Fatalf("started a tool on a terminal: %v", err)
	}
	s.CloseTool("shell", "server")
	s.Close("shell")
	if stops != 1 || transfer.Err() != nil || tool.Err() != nil {
		t.Fatal("closing the terminal affected the workspace")
	}
	s.Shutdown()
	if stops != 1 || transfer.Err() == nil || tool.Err() == nil || s.tool("project", "server") != nil {
		t.Fatal("shutdown did not release the remaining workspace exactly once")
	}
}

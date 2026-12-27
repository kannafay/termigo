package session

import (
	"context"
	"testing"

	"github.com/kannafay/termigo/internal/host"
)

func TestRetainSFTPRefcount(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	workspace := newFileSession(nil, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	workspace.cancel = cancel
	s.tabs["sftp-1"] = workspace
	s.refs["sftp-1"] = 1

	if !s.RetainSFTP("sftp-1") {
		t.Fatal("expected RetainSFTP to succeed on live file session")
	}
	if s.RetainSFTP("missing") {
		t.Fatal("expected RetainSFTP to fail on unknown id")
	}

	// Closing the original tab decrements refcount without stopping the session.
	s.Close("sftp-1")
	if ctx.Err() != nil {
		t.Fatal("first Close stopped retained SFTP session prematurely")
	}
	if s.file("sftp-1") == nil {
		t.Fatal("retained SFTP session disappeared after first Close")
	}

	// Second Close drops refcount to zero and stops the session.
	s.Close("sftp-1")
	if ctx.Err() == nil {
		t.Fatal("final Close did not stop SFTP session")
	}
	if s.file("sftp-1") != nil {
		t.Fatal("SFTP session remained registered after final Close")
	}
}

func TestEditorWindowsDedupLeaseAndCloseProtection(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	workspace := newFileSession(nil, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	workspace.cancel = cancel
	s.tabs["sftp-lease"] = workspace
	s.refs["sftp-lease"] = 1

	var opened []string
	var focused []string
	var titles []string
	var closed []string
	var docked []OpenEditorRequest
	var lastSummary EditorWindowSummary

	ew := NewEditorWindows(s, EditorWindowHooks{
		OpenWindow: func(id, title string, _ bool) error {
			opened = append(opened, id)
			titles = append(titles, title)
			return nil
		},
		FocusWindow: func(id string) {
			focused = append(focused, id)
		},
		SetTitle: func(_ string, title string) {
			titles = append(titles, title)
		},
		CloseWindow: func(id string) {
			closed = append(closed, id)
		},
		NotifySummary: func(summary EditorWindowSummary) {
			lastSummary = summary
		},
		DockToMain: func(req OpenEditorRequest) {
			docked = append(docked, req)
		},
	})

	h := &host.Host{ID: "h1", Name: "prod", Address: "10.0.0.1", Port: 22, User: "root"}
	id, err := ew.Open(OpenEditorRequest{
		Host:      h,
		Path:      "/etc/nginx",
		Name:      "nginx.conf",
		SessionID: "sftp-lease",
	})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if len(opened) != 1 || titles[0] != "nginx.conf - Termigo" {
		t.Fatalf("unexpected open state: opened=%v titles=%v", opened, titles)
	}
	if lastSummary != (EditorWindowSummary{Open: 1, Dirty: 0, Saving: 0}) {
		t.Fatalf("unexpected summary: %+v", lastSummary)
	}

	// Opening the same file focuses the existing window without duplicating.
	id2, err := ew.Open(OpenEditorRequest{
		Host: h,
		Path: "/etc/nginx",
		Name: "nginx.conf",
	})
	if err != nil || id2 != id || len(opened) != 1 || len(focused) != 1 {
		t.Fatalf("dedup failed: id2=%q opened=%v focused=%v err=%v", id2, opened, focused, err)
	}

	// Closing the main-window SFTP tab keeps the leased session alive for the editor window.
	s.Close("sftp-lease")
	if ctx.Err() != nil {
		t.Fatal("closing main SFTP tab killed editor window lease")
	}

	// Clean window does not intercept close; dirty window does.
	if ew.ShouldInterceptClose(id) {
		t.Fatal("clean editor window should not intercept close")
	}
	ew.SetStatus(id, true, false)
	if !ew.ShouldInterceptClose(id) {
		t.Fatal("dirty editor window must intercept close")
	}
	if titles[len(titles)-1] != "• nginx.conf - Termigo" {
		t.Fatalf("expected dirty title, got %q", titles[len(titles)-1])
	}
	if lastSummary != (EditorWindowSummary{Open: 1, Dirty: 1, Saving: 0}) {
		t.Fatalf("unexpected dirty summary: %+v", lastSummary)
	}

	// Docking back transfers the leased session without closing it.
	if err := ew.DockToMain(id, "sftp-lease", &EditorDraft{Text: "edited", Revision: "rev1"}); err != nil {
		t.Fatalf("DockToMain failed: %v", err)
	}
	if len(docked) != 1 || docked[0].SessionID != "sftp-lease" || docked[0].Draft == nil || docked[0].Draft.Text != "edited" {
		t.Fatalf("unexpected dock payload: %+v", docked)
	}
	if ew.ShouldInterceptClose(id) {
		t.Fatal("docked window should be force-closable")
	}
	ew.OnWindowClosed(id)
	if ctx.Err() != nil {
		t.Fatal("OnWindowClosed closed transferred SFTP lease")
	}
	if lastSummary != (EditorWindowSummary{}) {
		t.Fatalf("expected empty summary after close, got %+v", lastSummary)
	}

	// Main tab closing the handed-off session finally releases it.
	s.Close("sftp-lease")
	if ctx.Err() == nil {
		t.Fatal("handed-off SFTP session was not released after final close")
	}
}

func TestEditorWindowsLocalCaseInsensitiveDedupAndCloseAll(t *testing.T) {
	t.Parallel()
	var focused []string
	var closed []string
	ew := NewEditorWindows(nil, EditorWindowHooks{
		OpenWindow:  func(string, string, bool) error { return nil },
		FocusWindow: func(id string) { focused = append(focused, id) },
		CloseWindow: func(id string) { closed = append(closed, id) },
	})

	id, err := ew.Open(OpenEditorRequest{Path: `D:\WWW`, Name: "wp-cron.php"})
	if err != nil {
		t.Fatalf("Open local failed: %v", err)
	}
	id2, err := ew.Open(OpenEditorRequest{Path: `d:\www`, Name: "WP-CRON.PHP"})
	if err != nil || id2 != id || len(focused) != 1 {
		t.Fatalf("expected Windows case-insensitive dedup, got id2=%q focused=%v err=%v", id2, focused, err)
	}

	ew.SetStatus(id, true, false)
	ew.CloseAll()
	if ew.ShouldInterceptClose(id) {
		t.Fatal("CloseAll should bypass dirty close interception")
	}
	if len(closed) != 1 || closed[0] != id {
		t.Fatalf("CloseAll did not close window: %v", closed)
	}
}

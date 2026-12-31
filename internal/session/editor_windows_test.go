package session

import (
	"context"
	"testing"
	"time"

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

func TestRetainTerminalHandoffPreservesBufferedOutput(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	killed := make(chan struct{})
	term := newTerminal(nil, func() error {
		close(killed)
		close(termDonePlaceholder) // replaced below
		return nil
	})
	// Wire a real kill that closes term.done once.
	term = newTerminal(nil, nil)
	term.kill = func() error {
		select {
		case <-killed:
		default:
			close(killed)
			close(term.done)
		}
		return nil
	}
	s.tabs["term-1"] = term
	s.refs["term-1"] = 1

	// Start an in-flight Read from the source window.
	readResCh := make(chan ReadResult, 1)
	go func() {
		res, _ := s.Read(t.Context(), "term-1")
		readResCh <- res
	}()
	time.Sleep(15 * time.Millisecond)

	// RetainTerminal increments refcount and interrupts the source window's Read.
	if !s.RetainTerminal("term-1") {
		t.Fatal("expected RetainTerminal to succeed")
	}
	select {
	case res := <-readResCh:
		if !res.Handoff || res.Data != "" || res.Disconnected {
			t.Fatalf("expected clean handoff ReadResult, got %+v", res)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for source Read handoff")
	}

	// Output arriving during window handoff stays queued intact for the target window.
	_, _ = term.Write([]byte("live-output"))

	// Source window unmounts and calls Close; refcount drops 2 -> 1 without killing terminal.
	s.Close("term-1")
	select {
	case <-killed:
		t.Fatal("source Close killed retained terminal")
	default:
	}

	// Target window reads the queued output seamlessly.
	nextRes, err := s.Read(t.Context(), "term-1")
	if err != nil || nextRes.Handoff || nextRes.Data == "" {
		t.Fatalf("expected queued output on target window, got res=%+v err=%v", nextRes, err)
	}

	// Target window closes finally stopping the terminal.
	s.Close("term-1")
	select {
	case <-killed:
	case <-time.After(time.Second):
		t.Fatal("final Close did not stop terminal")
	}
}

var termDonePlaceholder = make(chan struct{})

func TestEditorWindowsMultiTabMergeMRUAndCloseProtection(t *testing.T) {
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
	var sentEvents []struct {
		win   string
		event string
		data  any
	}
	var lastSummary EditorWindowSummary

	ew := NewEditorWindows(s, EditorWindowHooks{
		OpenWindow: func(id, title string, _ bool, _ *WindowDropPoint) error {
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
		SendToWindow: func(win, event string, data any) {
			sentEvents = append(sentEvents, struct {
				win   string
				event string
				data  any
			}{win, event, data})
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
	if lastSummary != (EditorWindowSummary{Open: 1, Tabs: 1, Dirty: 0, Saving: 0, Transfers: 0}) {
		t.Fatalf("unexpected summary: %+v", lastSummary)
	}

	// Opening a second file BEFORE InitWindow queues it into the existing detached
	// editor window instead of opening a second window or dropping the event.
	idSecond, err := ew.Open(OpenEditorRequest{
		Host: h,
		Path: "/etc/nginx",
		Name: "mime.types",
	})
	if err != nil || idSecond != id || len(opened) != 1 {
		t.Fatalf("expected second file to merge into active editor window: id2=%q opened=%v err=%v", idSecond, opened, err)
	}

	init, err := ew.InitWindow(id)
	if err != nil || len(init.Tabs) != 2 || init.Tabs[0].Name != "nginx.conf" || init.Tabs[1].Name != "mime.types" {
		t.Fatalf("InitWindow should return both queued tabs: %+v err=%v", init, err)
	}

	// Opening a third file AFTER InitWindow sends window:receive-tab live.
	idThird, err := ew.Open(OpenEditorRequest{
		Host: h,
		Path: "/etc/nginx",
		Name: "fastcgi.conf",
	})
	if err != nil || idThird != id || len(opened) != 1 {
		t.Fatalf("expected third file to reuse ready editor window: id3=%q opened=%v err=%v", idThird, opened, err)
	}
	if len(sentEvents) == 0 || sentEvents[len(sentEvents)-1].event != "window:receive-tab" {
		t.Fatalf("expected window:receive-tab event, got %+v", sentEvents)
	}

	// Opening an already-open file focuses the existing window and emits window:focus-editor.
	idDup, err := ew.Open(OpenEditorRequest{
		Host: h,
		Path: "/etc/nginx",
		Name: "nginx.conf",
	})
	if err != nil || idDup != id || sentEvents[len(sentEvents)-1].event != "window:focus-editor" {
		t.Fatalf("dedup failed: idDup=%q events=%+v err=%v", idDup, sentEvents, err)
	}

	// Closing the main-window SFTP tab keeps the leased session alive for the detached window.
	s.Close("sftp-lease")
	if ctx.Err() != nil {
		t.Fatal("closing main SFTP tab killed detached window lease")
	}

	// Dirty/saving/transfer status triggers close interception and updates native title.
	if ew.ShouldInterceptClose(id) {
		t.Fatal("clean window should not intercept close")
	}
	ew.UpdateWindowStatus(id, WindowTabStatus{
		TabCount:       3,
		Dirty:          1,
		Saving:         0,
		Transfers:      1,
		ActiveTitle:    "nginx.conf",
		HasDirtyActive: true,
		Editors: []EditorFileRef{
			{Host: h, Path: "/etc/nginx", Name: "nginx.conf"},
		},
	})
	if !ew.ShouldInterceptClose(id) {
		t.Fatal("dirty/transferring window must intercept close")
	}
	if titles[len(titles)-1] != "• nginx.conf - Termigo" {
		t.Fatalf("expected dirty title, got %q", titles[len(titles)-1])
	}
	if lastSummary != (EditorWindowSummary{Open: 1, Tabs: 3, Dirty: 1, Saving: 0, Transfers: 1}) {
		t.Fatalf("unexpected dirty summary: %+v", lastSummary)
	}

	// Transferring the file back to main retains the session cleanly; closing the
	// detached window drops only the detached window's own lease without killing main's lease.
	err = ew.TransferTab(TransferTabRequest{
		SourceWindowID: id,
		TargetWindowID: "main",
		LocalX:         120,
		CloseSource:    true,
		Tab: TabTransfer{
			Kind:      "editor",
			Host:      h,
			Path:      "/etc/nginx",
			Name:      "nginx.conf",
			SessionID: "sftp-lease",
			Draft:     &EditorDraft{Text: "edited", Revision: "rev1"},
		},
	})
	if err != nil {
		t.Fatalf("TransferTab failed: %v", err)
	}
	if ew.ShouldInterceptClose(id) {
		t.Fatal("source window marked closeSource should bypass close confirmation")
	}
	ew.OnWindowClosed(id)
	if ctx.Err() != nil {
		t.Fatal("OnWindowClosed killed session transferred to main window")
	}
	if lastSummary != (EditorWindowSummary{}) {
		t.Fatalf("expected empty summary after close, got %+v", lastSummary)
	}

	// Main window finally closing its handed-off session stops the SFTP channel.
	s.Close("sftp-lease")
	if ctx.Err() == nil {
		t.Fatal("handed-off SFTP session was not released after final close")
	}
}

func TestEditorWindowsDedupMainAndDetachAnyTabAndSessionRelease(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	workspace := newFileSession(nil, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	workspace.cancel = cancel
	s.tabs["sftp-shared"] = workspace
	s.refs["sftp-shared"] = 1

	var focused []string
	var closed []string
	var dropPoints []*WindowDropPoint
	ew := NewEditorWindows(s, EditorWindowHooks{
		OpenWindow: func(_ string, _ string, _ bool, drop *WindowDropPoint) error {
			dropPoints = append(dropPoints, drop)
			return nil
		},
		FocusWindow: func(id string) { focused = append(focused, id) },
		CloseWindow: func(id string) { closed = append(closed, id) },
	})

	// Dedup against editor open in main window (case-insensitive for local files).
	ew.SyncMainEditors([]EditorFileRef{{Path: `D:\WWW`, Name: "wp-cron.php"}})
	gotID, err := ew.Open(OpenEditorRequest{Path: `d:\www`, Name: "WP-CRON.PHP"})
	if err != nil || gotID != "main" || len(focused) != 1 || focused[0] != "main" {
		t.Fatalf("expected main dedup focus, got id=%q focused=%v err=%v", gotID, focused, err)
	}

	// Detach an SFTP tab at explicit drop coordinates.
	winID, err := ew.DetachTab(DetachTabRequest{
		SourceWindowID: "main",
		HasPoint:       true,
		ScreenX:        500,
		ScreenY:        300,
		Tab: TabTransfer{
			Kind:       "sftp",
			Host:       &host.Host{ID: "h2", Name: "db", Address: "10.0.0.2", Port: 22, User: "root"},
			LocalPath:  `C:\Temp`,
			RemotePath: "/var/backups",
			SessionID:  "sftp-shared",
		},
	})
	if err != nil || winID == "" {
		t.Fatalf("DetachTab sftp failed: id=%q err=%v", winID, err)
	}
	if len(dropPoints) != 1 || dropPoints[0] == nil || dropPoints[0].X != 500 || dropPoints[0].Y != 300 {
		t.Fatalf("expected drop point (500,300), got %+v", dropPoints)
	}

	// ReleaseWindowSession + OnWindowClosed must never double-close a shared session.
	ew.ReleaseWindowSession(winID, "sftp-shared")
	ew.ReleaseWindowSession(winID, "sftp-shared") // extra release is a no-op!
	if ctx.Err() != nil {
		t.Fatal("extra ReleaseWindowSession prematurely closed main window's shared lease")
	}
	ew.OnWindowClosed(winID)
	if ctx.Err() != nil {
		t.Fatal("OnWindowClosed double-closed already-released session")
	}
	// Main's own Close finally ends it.
	s.Close("sftp-shared")
	if ctx.Err() == nil {
		t.Fatal("expected final Close to stop shared session")
	}

	// CloseAll bypasses close protection.
	id2, err := ew.DetachTab(DetachTabRequest{
		Tab: TabTransfer{Kind: "terminal", Title: "PowerShell", Shell: "powershell"},
	})
	if err != nil {
		t.Fatalf("DetachTab terminal failed: %v", err)
	}
	ew.UpdateWindowStatus(id2, WindowTabStatus{TabCount: 1, NeedsConfirm: true, ActiveTitle: "PowerShell"})
	if !ew.ShouldInterceptClose(id2) {
		t.Fatal("expected terminal window with confirm enabled to intercept close")
	}
	ew.CloseAll()
	if ew.ShouldInterceptClose(id2) {
		t.Fatal("CloseAll should bypass close interception")
	}
	if len(closed) != 1 || closed[0] != id2 {
		t.Fatalf("CloseAll did not close window: %v", closed)
	}
}

func TestEditorWindowsLiveDragStandbyAndDockedHandoff(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	var gotDrop *WindowDropPoint
	var dockedWin string
	var dockedGrabX, dockedGrabY float64
	var receiveEvents []ReceiveTabEvent
	var closeAllHookCalled bool

	var ew *EditorWindows
	ew = NewEditorWindows(s, EditorWindowHooks{
		OpenWindow: func(id, _ string, _ bool, drop *WindowDropPoint) error {
			gotDrop = drop
			tabs := ew.TakeInitialTabsForStandby(id)
			if len(tabs) != 1 || tabs[0].Title != "PowerShell" {
				t.Fatalf("expected standby initial tab, got %+v", tabs)
			}
			return nil
		},
		SendToWindow: func(_, event string, data any) {
			if event == "window:receive-tab" {
				if ev, ok := data.(ReceiveTabEvent); ok {
					receiveEvents = append(receiveEvents, ev)
				}
			}
		},
		EnterDockedDrag: func(windowID string, grabX, grabY float64) {
			dockedWin = windowID
			dockedGrabX = grabX
			dockedGrabY = grabY
		},
		OnCloseAll: func() {
			closeAllHookCalled = true
		},
	})

	// Live detach triggers OpenWindow with LiveDrag & grab anchor and promotes standby.
	id, err := ew.DetachTab(DetachTabRequest{
		SourceWindowID: "main",
		LiveDrag:       true,
		TabGrabX:       64,
		TabGrabY:       20,
		Tab:            TabTransfer{Kind: "terminal", Title: "PowerShell", Shell: "powershell"},
	})
	if err != nil || id == "" {
		t.Fatalf("live DetachTab failed: id=%q err=%v", id, err)
	}
	if gotDrop == nil || !gotDrop.LiveDrag || gotDrop.TabGrabX != 64 || gotDrop.TabGrabY != 20 {
		t.Fatalf("expected live drag drop metadata, got %+v", gotDrop)
	}

	// Live merge into main sends LiveDrag ReceiveTabEvent and enters docked drag.
	err = ew.TransferTab(TransferTabRequest{
		SourceWindowID: id,
		TargetWindowID: "main",
		LocalX:         240,
		CloseSource:    true,
		LiveDrag:       true,
		TabGrabX:       64,
		TabGrabY:       20,
		Tab:            TabTransfer{Kind: "terminal", Title: "PowerShell", Shell: "powershell"},
	})
	if err != nil {
		t.Fatalf("live TransferTab failed: %v", err)
	}
	if len(receiveEvents) != 1 || !receiveEvents[0].LiveDrag || receiveEvents[0].LocalX != 240 || receiveEvents[0].TabGrabX != 64 {
		t.Fatalf("unexpected receive event: %+v", receiveEvents)
	}
	if dockedWin != "main" || dockedGrabX != 64 || dockedGrabY != 20 {
		t.Fatalf("expected EnterDockedDrag(main, 64, 20), got (%q, %v, %v)", dockedWin, dockedGrabX, dockedGrabY)
	}

	ew.CloseAll()
	if !closeAllHookCalled {
		t.Fatal("expected CloseAll to trigger OnCloseAll standby cleanup hook")
	}
}

func TestEditorWindowsDirectMergeUnmountedColdWindow(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	killed := make(chan struct{})
	term := newTerminal(nil, nil)
	term.kill = func() error {
		select {
		case <-killed:
		default:
			close(killed)
			close(term.done)
		}
		return nil
	}
	s.tabs["term-live"] = term
	s.refs["term-live"] = 1

	var receiveEvents []ReceiveTabEvent
	var closed []string
	var dockedWin string
	ew := NewEditorWindows(s, EditorWindowHooks{
		OpenWindow: func(_, _ string, _ bool, _ *WindowDropPoint) error {
			// Cold window has not called InitWindow yet.
			return nil
		},
		SendToWindow: func(_, event string, data any) {
			if event == "window:receive-tab" {
				if ev, ok := data.(ReceiveTabEvent); ok {
					receiveEvents = append(receiveEvents, ev)
				}
			}
		},
		EnterDockedDrag: func(windowID string, _, _ float64) {
			dockedWin = windowID
		},
		CloseWindow: func(id string) {
			closed = append(closed, id)
		},
	})

	secondaryHost := &host.Host{ID: "h2", Name: "db", Address: "10.0.0.2", Port: 22, User: "root"}
	id, err := ew.DetachTab(DetachTabRequest{
		SourceWindowID: "main",
		LiveDrag:       true,
		Tab: TabTransfer{
			Kind:  "terminal",
			Title: "web",
			Host:  &host.Host{ID: "h1", Name: "web", Address: "10.0.0.1", Port: 22, User: "root"},
			Panes: []TerminalPaneTransfer{
				{PaneKey: 0, SessionID: "term-live"},
				{PaneKey: 1, Host: secondaryHost},
			},
		},
	})
	if err != nil || id == "" {
		t.Fatalf("cold DetachTab failed: id=%q err=%v", id, err)
	}
	// Main releases its original pane lease once DetachTab succeeded.
	s.Close("term-live")
	select {
	case <-killed:
		t.Fatal("session should remain alive while owned by cold detached window")
	default:
	}

	// Failed direct merge into a nonexistent window leaves the detached tab intact.
	if merged, err := ew.MergePendingSingleTab(id, "missing-win", 180, 60, 20); merged || err == nil {
		t.Fatalf("expected failed merge into missing window, got merged=%v err=%v", merged, err)
	}
	if !ew.CanMergePendingSingleTab(id) {
		t.Fatal("detached window should remain mergeable after failed transfer")
	}

	// Cursor immediately re-enters main tab bar before cold WebView finishes mounting.
	merged, err := ew.MergePendingSingleTab(id, "main", 180, 60, 20)
	if err != nil || !merged {
		t.Fatalf("direct MergePendingSingleTab back to main failed: merged=%v err=%v", merged, err)
	}
	// Second merge returns false so it can never merge twice.
	if again, err := ew.MergePendingSingleTab(id, "main", 180, 60, 20); again || err != nil {
		t.Fatalf("expected second MergePendingSingleTab to be no-op, got again=%v err=%v", again, err)
	}
	ew.OnWindowClosed(id)

	if len(receiveEvents) != 1 || len(receiveEvents[0].Tab.Panes) != 2 || receiveEvents[0].Tab.Panes[0].SessionID != "term-live" {
		t.Fatalf("expected main to receive merged tab with live session, got %+v", receiveEvents)
	}
	if receiveEvents[0].Tab.Panes[1].Host == nil || receiveEvents[0].Tab.Panes[1].Host.ID != "h2" {
		t.Fatalf("expected cloned secondary pane host to survive merge, got %+v", receiveEvents[0].Tab.Panes)
	}
	if dockedWin != "main" {
		t.Fatalf("expected docked drag in main, got %q", dockedWin)
	}
	if len(closed) != 1 || closed[0] != id {
		t.Fatalf("expected cold window %q to close cleanly, got %v", id, closed)
	}
	select {
	case <-killed:
		t.Fatal("live terminal session was closed during direct merge")
	default:
	}
}

func TestFailedDetachPreservesLiveReaderAndClosedWindowRegisterCleansUp(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	defer s.Shutdown()

	killed := make(chan struct{})
	term := newTerminal(nil, nil)
	term.kill = func() error {
		select {
		case <-killed:
		default:
			close(killed)
			close(term.done)
		}
		return nil
	}
	s.tabs["term-live"] = term
	s.refs["term-live"] = 1

	readCh := make(chan ReadResult, 1)
	go func() {
		res, _ := s.Read(t.Context(), "term-live")
		readCh <- res
	}()
	time.Sleep(15 * time.Millisecond)

	ew := NewEditorWindows(s, EditorWindowHooks{
		OpenWindow: func(_, _ string, _ bool, _ *WindowDropPoint) error {
			return context.DeadlineExceeded
		},
	})
	if _, err := ew.DetachTab(DetachTabRequest{
		Tab: TabTransfer{
			Kind:  "terminal",
			Title: "web",
			Panes: []TerminalPaneTransfer{{PaneKey: 0, SessionID: "term-live"}},
		},
	}); err == nil {
		t.Fatal("expected DetachTab to fail when OpenWindow hook errors")
	}

	// Failed detach must NOT have interrupted the source window's Read loop.
	select {
	case res := <-readCh:
		t.Fatalf("failed DetachTab interrupted live source reader: %+v", res)
	case <-time.After(30 * time.Millisecond):
	}
	_, _ = term.Write([]byte("still-alive"))
	select {
	case res := <-readCh:
		if res.Handoff || res.Data == "" {
			t.Fatalf("expected live output on source reader, got %+v", res)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for live output after failed detach")
	}

	// RegisterWindowSession against a closed/unknown window must close the leaked session immediately.
	s.Close("term-live")
	leakedKilled := make(chan struct{})
	leaked := newTerminal(nil, nil)
	leaked.kill = func() error {
		select {
		case <-leakedKilled:
		default:
			close(leakedKilled)
			close(leaked.done)
		}
		return nil
	}
	s.tabs["term-leak"] = leaked
	s.refs["term-leak"] = 1

	ew.RegisterWindowSession("already-closed-win", "term-leak")
	select {
	case <-leakedKilled:
	case <-time.After(time.Second):
		t.Fatal("RegisterWindowSession on closed window leaked session instead of closing it")
	}
}

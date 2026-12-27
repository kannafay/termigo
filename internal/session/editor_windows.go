package session

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/kannafay/termigo/internal/host"
)

const maxEditorWindows = 32

// EditorDraft transfers an unsaved in-memory buffer when moving an editor
// between a main-window tab and a standalone editor window.
type EditorDraft struct {
	Text     string `json:"text"`
	Revision string `json:"revision"`
}

// OpenEditorRequest describes a local or remote file to open in an editor window.
type OpenEditorRequest struct {
	Host      *host.Host   `json:"host,omitempty"`
	Path      string       `json:"path"`
	Name      string       `json:"name"`
	SessionID string       `json:"sessionId,omitempty"`
	Draft     *EditorDraft `json:"draft,omitempty"`
	Light     bool         `json:"light,omitempty"`
}

// EditorWindowInit is retrieved by the newly opened editor window on startup.
type EditorWindowInit struct {
	ID        string       `json:"id"`
	Host      *host.Host   `json:"host,omitempty"`
	Path      string       `json:"path"`
	Name      string       `json:"name"`
	SessionID string       `json:"sessionId,omitempty"`
	Draft     *EditorDraft `json:"draft,omitempty"`
}

// EditorWindowSummary reports aggregate open/dirty/saving counts to the main
// window so app quit/restart/update protection covers standalone editor windows.
type EditorWindowSummary struct {
	Open   int `json:"open"`
	Dirty  int `json:"dirty"`
	Saving int `json:"saving"`
}

// EditorWindowHooks bridges platform window creation and main-window events
// from cmd/termigo without coupling internal/session to Wails.
type EditorWindowHooks struct {
	OpenWindow     func(id, title string, light bool) error
	FocusWindow    func(id string)
	SetTitle       func(id, title string)
	CloseWindow    func(id string)
	NotifySummary  func(summary EditorWindowSummary)
	DockToMain     func(req OpenEditorRequest)
	OpenSftpInMain func(target host.Host, dir string)
}

type editorWindowEntry struct {
	id            string
	key           string
	host          *host.Host
	path          string
	name          string
	leasedSession string
	draft         *EditorDraft
	dirty         bool
	saving        bool
	forceClose    bool
}

// EditorWindows coordinates standalone Monaco editor windows, deduplicates by
// target file, and leases shared SFTP sessions safely across window lifetimes.
type EditorWindows struct {
	sessions *Service
	hooks    EditorWindowHooks

	mu         sync.Mutex
	windows    map[string]*editorWindowEntry
	byKey      map[string]string
	closingAll bool
}

// NewEditorWindows creates a standalone editor window coordinator.
//
//wails:ignore
func NewEditorWindows(sessions *Service, hooks EditorWindowHooks) *EditorWindows {
	return &EditorWindows{
		sessions: sessions,
		hooks:    hooks,
		windows:  make(map[string]*editorWindowEntry),
		byKey:    make(map[string]string),
	}
}

func cloneHost(h *host.Host) *host.Host {
	if h == nil {
		return nil
	}
	cp := *h
	if h.JumpIDs != nil {
		cp.JumpIDs = append([]string(nil), h.JumpIDs...)
	}
	if h.Forwards != nil {
		cp.Forwards = append([]host.Forward(nil), h.Forwards...)
	}
	return &cp
}

func cloneDraft(d *EditorDraft) *EditorDraft {
	if d == nil {
		return nil
	}
	cp := *d
	return &cp
}

func editorHostKey(h *host.Host) string {
	if h == nil {
		return "local"
	}
	if h.ID != "" {
		return "id:" + h.ID
	}
	sig, _ := json.Marshal(struct {
		Address string   `json:"a"`
		Port    int      `json:"p"`
		User    string   `json:"u"`
		Jump    []string `json:"j,omitempty"`
		Proxy   any      `json:"x,omitempty"`
	}{
		Address: h.Address,
		Port:    h.Port,
		User:    h.User,
		Jump:    h.JumpChain(),
		Proxy:   h.Proxy,
	})
	return "adhoc:" + string(sig)
}

func canonicalEditorKey(h *host.Host, dir, name string) string {
	if h == nil {
		return "local\x00" + strings.ToLower(dir) + "\x00" + strings.ToLower(name)
	}
	return "remote\x00" + editorHostKey(h) + "\x00" + dir + "\x00" + name
}

func formatEditorWindowTitle(name string, dirty bool) string {
	if dirty {
		return fmt.Sprintf("• %s - Termigo", name)
	}
	return fmt.Sprintf("%s - Termigo", name)
}

func (e *EditorWindows) summaryLocked() EditorWindowSummary {
	var s EditorWindowSummary
	s.Open = len(e.windows)
	for _, entry := range e.windows {
		if entry.dirty {
			s.Dirty++
		}
		if entry.saving {
			s.Saving++
		}
	}
	return s
}

func (e *EditorWindows) notifySummary(summary EditorWindowSummary) {
	if e.hooks.NotifySummary != nil {
		e.hooks.NotifySummary(summary)
	}
}

// Open opens a file in a dedicated editor window, or focuses the existing
// window if the same file is already open.
func (e *EditorWindows) Open(req OpenEditorRequest) (string, error) {
	if req.Path == "" || req.Name == "" || strings.ContainsAny(req.Path+req.Name, "\x00\r\n") {
		return "", errors.New("无效的文件路径或文件名")
	}
	key := canonicalEditorKey(req.Host, req.Path, req.Name)

	e.mu.Lock()
	if e.closingAll {
		e.mu.Unlock()
		return "", errors.New("应用正在退出")
	}
	if existingID, ok := e.byKey[key]; ok {
		e.mu.Unlock()
		if e.hooks.FocusWindow != nil {
			e.hooks.FocusWindow(existingID)
		}
		return existingID, nil
	}
	if len(e.windows) >= maxEditorWindows {
		e.mu.Unlock()
		return "", errors.New("已打开的编辑窗口过多，请先关闭部分窗口")
	}

	var leased string
	if req.Host != nil && req.SessionID != "" && e.sessions != nil && e.sessions.RetainSFTP(req.SessionID) {
		leased = req.SessionID
	}

	id := rand.Text()
	entry := &editorWindowEntry{
		id:            id,
		key:           key,
		host:          cloneHost(req.Host),
		path:          req.Path,
		name:          req.Name,
		leasedSession: leased,
		draft:         cloneDraft(req.Draft),
		dirty:         req.Draft != nil,
	}
	e.windows[id] = entry
	e.byKey[key] = id
	summary := e.summaryLocked()
	e.mu.Unlock()

	if e.hooks.OpenWindow != nil {
		if err := e.hooks.OpenWindow(id, formatEditorWindowTitle(entry.name, entry.dirty), req.Light); err != nil {
			e.mu.Lock()
			delete(e.windows, id)
			if e.byKey[key] == id {
				delete(e.byKey, key)
			}
			sid := entry.leasedSession
			entry.leasedSession = ""
			summary = e.summaryLocked()
			e.mu.Unlock()
			if sid != "" && e.sessions != nil {
				e.sessions.Close(sid)
			}
			e.notifySummary(summary)
			return "", err
		}
	}
	e.notifySummary(summary)
	return id, nil
}

// Init returns the target file metadata and optional leased session for an
// editor window during startup.
func (e *EditorWindows) Init(id string) (EditorWindowInit, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	entry := e.windows[id]
	if entry == nil {
		return EditorWindowInit{}, errors.New("编辑窗口已关闭")
	}
	return EditorWindowInit{
		ID:        entry.id,
		Host:      cloneHost(entry.host),
		Path:      entry.path,
		Name:      entry.name,
		SessionID: entry.leasedSession,
		Draft:     cloneDraft(entry.draft),
	}, nil
}

// SetStatus updates dirty/saving state for close protection and native title.
func (e *EditorWindows) SetStatus(id string, dirty, saving bool) {
	e.mu.Lock()
	entry := e.windows[id]
	if entry == nil {
		e.mu.Unlock()
		return
	}
	dirtyChanged := entry.dirty != dirty
	changed := dirtyChanged || entry.saving != saving
	entry.dirty = dirty
	entry.saving = saving
	title := formatEditorWindowTitle(entry.name, dirty)
	summary := e.summaryLocked()
	e.mu.Unlock()

	if dirtyChanged && e.hooks.SetTitle != nil {
		e.hooks.SetTitle(id, title)
	}
	if changed {
		e.notifySummary(summary)
	}
}

// ReleaseSession releases an editor window's leased SFTP session immediately
// when the channel drops or is replaced by a fresh connection.
func (e *EditorWindows) ReleaseSession(id string) {
	e.mu.Lock()
	entry := e.windows[id]
	if entry == nil || entry.leasedSession == "" {
		e.mu.Unlock()
		return
	}
	sid := entry.leasedSession
	entry.leasedSession = ""
	e.mu.Unlock()

	if e.sessions != nil {
		e.sessions.Close(sid)
	}
}

// ForceClose bypasses dirty close confirmation and closes the editor window.
func (e *EditorWindows) ForceClose(id string) {
	e.mu.Lock()
	entry := e.windows[id]
	if entry == nil {
		e.mu.Unlock()
		return
	}
	entry.forceClose = true
	e.mu.Unlock()

	if e.hooks.CloseWindow != nil {
		e.hooks.CloseWindow(id)
	}
}

// DockToMain moves the editor's file (and optional unsaved draft + active SFTP
// session) back into a main-window tab, then closes the standalone window.
func (e *EditorWindows) DockToMain(id, activeSessionID string, draft *EditorDraft) error {
	e.mu.Lock()
	entry := e.windows[id]
	if entry == nil {
		e.mu.Unlock()
		return errors.New("编辑窗口已关闭")
	}
	if entry.saving {
		e.mu.Unlock()
		return errors.New("正在保存文件，请等待当前操作完成")
	}

	var handoffSession string
	if entry.host != nil && e.hooks.DockToMain != nil {
		if activeSessionID != "" && activeSessionID == entry.leasedSession {
			// Transfer our existing SFTP lease directly to the main-window tab.
			handoffSession = entry.leasedSession
			entry.leasedSession = ""
		} else if activeSessionID != "" && e.sessions != nil && e.sessions.RetainSFTP(activeSessionID) {
			// Retain the editor window's reconnected session before unmount closes it.
			handoffSession = activeSessionID
		}
	}

	req := OpenEditorRequest{
		Host:      cloneHost(entry.host),
		Path:      entry.path,
		Name:      entry.name,
		SessionID: handoffSession,
		Draft:     cloneDraft(draft),
	}
	entry.forceClose = true
	e.mu.Unlock()

	if e.hooks.DockToMain != nil {
		e.hooks.DockToMain(req)
	}
	if e.hooks.CloseWindow != nil {
		e.hooks.CloseWindow(id)
	}
	return nil
}

// OpenSftpInMain brings the main window forward and opens SFTP at dir.
func (e *EditorWindows) OpenSftpInMain(target host.Host, dir string) {
	if e.hooks.OpenSftpInMain != nil {
		e.hooks.OpenSftpInMain(target, dir)
	}
}

// Summary returns current open/dirty/saving window counts.
func (e *EditorWindows) Summary() EditorWindowSummary {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.summaryLocked()
}

// CloseAll marks all editor windows as force-closing and closes them for app exit.
func (e *EditorWindows) CloseAll() {
	e.mu.Lock()
	e.closingAll = true
	ids := make([]string, 0, len(e.windows))
	for id, entry := range e.windows {
		entry.forceClose = true
		ids = append(ids, id)
	}
	e.mu.Unlock()

	if e.hooks.CloseWindow != nil {
		for _, id := range ids {
			e.hooks.CloseWindow(id)
		}
	}
}

// ShouldInterceptClose reports whether WindowClosing should cancel and ask the
// editor window UI to confirm discarding unsaved changes.
//
//wails:ignore
func (e *EditorWindows) ShouldInterceptClose(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closingAll {
		return false
	}
	entry := e.windows[id]
	if entry == nil || entry.forceClose {
		return false
	}
	return entry.dirty || entry.saving
}

// OnWindowClosed cleans up state and releases any remaining SFTP session lease.
//
//wails:ignore
func (e *EditorWindows) OnWindowClosed(id string) {
	e.mu.Lock()
	entry := e.windows[id]
	if entry == nil {
		e.mu.Unlock()
		return
	}
	delete(e.windows, id)
	if e.byKey[entry.key] == id {
		delete(e.byKey, entry.key)
	}
	sid := entry.leasedSession
	entry.leasedSession = ""
	summary := e.summaryLocked()
	e.mu.Unlock()

	if sid != "" && e.sessions != nil {
		e.sessions.Close(sid)
	}
	e.notifySummary(summary)
}

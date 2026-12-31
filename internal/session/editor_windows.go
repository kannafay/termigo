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

const maxDetachedWindows = 32

// EditorDraft transfers an unsaved in-memory buffer when moving an editor
// across windows.
type EditorDraft struct {
	Text     string `json:"text"`
	Revision string `json:"revision"`
}

// EditorFileRef identifies an open local or remote editor file for cross-window
// deduplication and tab activation.
type EditorFileRef struct {
	Host *host.Host `json:"host,omitempty"`
	Path string     `json:"path"`
	Name string     `json:"name"`
}

// TerminalPaneTransfer preserves a live terminal pane's backend session ID,
// serialized screen buffer, and metadata when moving across windows.
type TerminalPaneTransfer struct {
	PaneKey      int        `json:"paneKey"`
	Host         *host.Host `json:"host,omitempty"`
	Shell        string     `json:"shell,omitempty"`
	SessionID    string     `json:"sessionId,omitempty"`
	Snapshot     string     `json:"snapshot,omitempty"`
	AltScreen    bool       `json:"altScreen,omitempty"`
	CursorX      int        `json:"cursorX,omitempty"`
	CursorY      int        `json:"cursorY,omitempty"`
	Cwd          string     `json:"cwd,omitempty"`
	CanMonitor   bool       `json:"canMonitor,omitempty"`
	CanForward   bool       `json:"canForward,omitempty"`
	WSLDistro    string     `json:"wslDistro,omitempty"`
	LogPath      string     `json:"logPath,omitempty"`
	ConPTY       bool       `json:"conpty,omitempty"`
	SkipForwards bool       `json:"skipForwards,omitempty"`
}

// TerminalDrawerTransfer preserves the embedded SFTP/local file drawer state of
// a terminal tab across window transfers.
type TerminalDrawerTransfer struct {
	Open      bool       `json:"open"`
	Dock      string     `json:"dock,omitempty"`
	Follow    bool       `json:"follow"`
	Host      *host.Host `json:"host,omitempty"`
	Path      string     `json:"path,omitempty"`
	SessionID string     `json:"sessionId,omitempty"`
}

// TabTransfer is the lossless payload transferred when detaching or merging any
// tab (editor, terminal, or sftp) between windows.
type TabTransfer struct {
	Kind             string                  `json:"kind"` // "editor" | "terminal" | "sftp"
	Host             *host.Host              `json:"host,omitempty"`
	Title            string                  `json:"title,omitempty"`
	Path             string                  `json:"path,omitempty"`
	Name             string                  `json:"name,omitempty"`
	SessionID        string                  `json:"sessionId,omitempty"`
	Draft            *EditorDraft            `json:"draft,omitempty"`
	LanguageOverride string                  `json:"languageOverride,omitempty"`
	LocalPath        string                  `json:"localPath,omitempty"`
	RemotePath       string                  `json:"remotePath,omitempty"`
	Shell            string                  `json:"shell,omitempty"`
	CustomTitle      bool                    `json:"customTitle,omitempty"`
	InitialPath      string                  `json:"initialPath,omitempty"`
	SkipForwards     bool                    `json:"skipForwards,omitempty"`
	Layout           any                     `json:"layout,omitempty"`
	FocusedPaneKey   int                     `json:"focusedPaneKey,omitempty"`
	Panes            []TerminalPaneTransfer  `json:"panes,omitempty"`
	Drawer           *TerminalDrawerTransfer `json:"drawer,omitempty"`
}

// OpenEditorRequest describes a local or remote file to open in a detached
// editor window (reusing the most recently active detached editor window unless
// ForceNewWindow is true).
type OpenEditorRequest struct {
	Host             *host.Host   `json:"host,omitempty"`
	Path             string       `json:"path"`
	Name             string       `json:"name"`
	SessionID        string       `json:"sessionId,omitempty"`
	Draft            *EditorDraft `json:"draft,omitempty"`
	LanguageOverride string       `json:"languageOverride,omitempty"`
	Light            bool         `json:"light,omitempty"`
	ForceNewWindow   bool         `json:"forceNewWindow,omitempty"`
}

// DetachTabRequest detaches a tab into a new standalone workspace window,
// optionally positioned at a physical screen drop point or entering live drag.
type DetachTabRequest struct {
	SourceWindowID string      `json:"sourceWindowId,omitempty"`
	Tab            TabTransfer `json:"tab"`
	HasPoint       bool        `json:"hasPoint,omitempty"`
	ScreenX        int         `json:"screenX,omitempty"`
	ScreenY        int         `json:"screenY,omitempty"`
	Light          bool        `json:"light,omitempty"`
	CloseSource    bool        `json:"closeSource,omitempty"`
	LiveDrag       bool        `json:"liveDrag,omitempty"`
	TabGrabX       float64     `json:"tabGrabX,omitempty"`
	TabGrabY       float64     `json:"tabGrabY,omitempty"`
}

// TransferTabRequest moves a tab into an existing target window ("main" or a
// detached window ID) at an optional CSS X position in the target tab bar.
type TransferTabRequest struct {
	SourceWindowID string      `json:"sourceWindowId,omitempty"`
	TargetWindowID string      `json:"targetWindowId"`
	LocalX         float64     `json:"localX"`
	Tab            TabTransfer `json:"tab"`
	CloseSource    bool        `json:"closeSource,omitempty"`
	LiveDrag       bool        `json:"liveDrag,omitempty"`
	TabGrabX       float64     `json:"tabGrabX,omitempty"`
	TabGrabY       float64     `json:"tabGrabY,omitempty"`
}

// WorkspaceWindowInit is retrieved by a newly opened detached window on startup.
type WorkspaceWindowInit struct {
	ID   string        `json:"id"`
	Tabs []TabTransfer `json:"tabs"`
}

// ReceiveTabEvent is emitted to a target window when another window transfers
// or opens a tab inside it.
type ReceiveTabEvent struct {
	WindowID string      `json:"windowId"`
	Tab      TabTransfer `json:"tab"`
	LocalX   float64     `json:"localX"`
	Activate bool        `json:"activate"`
	LiveDrag bool        `json:"liveDrag,omitempty"`
	TabGrabX float64     `json:"tabGrabX,omitempty"`
	TabGrabY float64     `json:"tabGrabY,omitempty"`
}

// FocusEditorEvent is emitted to a window to activate an already-open editor tab.
type FocusEditorEvent struct {
	WindowID string     `json:"windowId"`
	Host     *host.Host `json:"host,omitempty"`
	Path     string     `json:"path"`
	Name     string     `json:"name"`
}

// WindowTabStatus syncs a detached window's live tab state for close protection,
// native titlebar caption, app-exit impact, and editor deduplication.
type WindowTabStatus struct {
	TabCount       int             `json:"tabCount"`
	Dirty          int             `json:"dirty"`
	Saving         int             `json:"saving"`
	Transfers      int             `json:"transfers"`
	NeedsConfirm   bool            `json:"needsConfirm"`
	ActiveTitle    string          `json:"activeTitle"`
	HasDirtyActive bool            `json:"hasDirtyActive"`
	Editors        []EditorFileRef `json:"editors,omitempty"`
}

// EditorWindowSummary reports aggregate open/dirty/saving/transfer counts across
// all detached workspace windows so quit/restart/update protection covers them.
type EditorWindowSummary struct {
	Open      int `json:"open"`
	Tabs      int `json:"tabs"`
	Dirty     int `json:"dirty"`
	Saving    int `json:"saving"`
	Transfers int `json:"transfers"`
}

// WindowDropPoint is a physical screen coordinate (or live-drag anchor) where a
// detached window should be placed.
type WindowDropPoint struct {
	X              int
	Y              int
	LiveDrag       bool
	TabGrabX       float64
	TabGrabY       float64
	SourceWindowID string
}

// BeginWindowDragRequest starts a native 120Hz Win32 live drag on a single-tab
// detached window so it tracks the cursor 1:1 and merges live into any target
// Termigo tab bar before mouse release.
type BeginWindowDragRequest struct {
	WindowID    string  `json:"windowId"`
	TabGrabX    float64 `json:"tabGrabX,omitempty"`
	TabGrabY    float64 `json:"tabGrabY,omitempty"`
	ClientWidth float64 `json:"clientWidth,omitempty"`
	CanMerge    bool    `json:"canMerge,omitempty"`
}

// EditorWindowHooks bridges platform window creation, standby pre-warming,
// native 120Hz live drag tracking, and window-targeted events from cmd/termigo
// without coupling internal/session to Wails.
type EditorWindowHooks struct {
	OpenWindow            func(id, title string, light bool, drop *WindowDropPoint) error
	FocusWindow           func(id string)
	SetTitle              func(id, title string)
	CloseWindow           func(id string)
	NotifySummary         func(summary EditorWindowSummary)
	SendToWindow          func(windowID, event string, data any)
	OpenSftpInMain        func(target host.Host, dir string)
	BeginWindowDrag       func(req BeginWindowDragRequest) error
	EnterDockedDrag       func(windowID string, tabGrabX, tabGrabY float64)
	CancelDrag            func(windowID string)
	StandbyReady          func(token string)
	ConfirmStandbyMounted func(windowID string)
	OnCloseAll            func()
}

type workspaceWindowEntry struct {
	id             string
	ready          bool
	initialTabs    []TabTransfer
	tabCount       int
	dirty          int
	saving         int
	transfers      int
	needsConfirm   bool
	activeTitle    string
	hasDirtyActive bool
	editorKeys     map[string]struct{}
	sessions       map[string]int
	lastFocused    uint64
	forceClose     bool
	merging        bool
}

// EditorWindows coordinates detached multi-tab workspace windows (supporting
// editor, terminal, and SFTP tabs), cross-window drag-and-merge, file
// deduplication, and safe session refcount leasing across window lifetimes.
type EditorWindows struct {
	sessions *Service
	hooks    EditorWindowHooks

	mu          sync.Mutex
	windows     map[string]*workspaceWindowEntry
	mainEditors map[string]struct{}
	focusSeq    uint64
	closingAll  bool
}

// NewEditorWindows creates a multi-tab workspace window coordinator.
//
//wails:ignore
func NewEditorWindows(sessions *Service, hooks EditorWindowHooks) *EditorWindows {
	return &EditorWindows{
		sessions:    sessions,
		hooks:       hooks,
		windows:     make(map[string]*workspaceWindowEntry),
		mainEditors: make(map[string]struct{}),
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

func cloneDrawer(d *TerminalDrawerTransfer) *TerminalDrawerTransfer {
	if d == nil {
		return nil
	}
	cp := *d
	cp.Host = cloneHost(d.Host)
	return &cp
}

func cloneTabTransfer(t TabTransfer) TabTransfer {
	cp := t
	cp.Host = cloneHost(t.Host)
	cp.Draft = cloneDraft(t.Draft)
	if len(t.Panes) > 0 {
		cp.Panes = make([]TerminalPaneTransfer, len(t.Panes))
		for i, pane := range t.Panes {
			pane.Host = cloneHost(pane.Host)
			cp.Panes[i] = pane
		}
	}
	cp.Drawer = cloneDrawer(t.Drawer)
	return cp
}

func cloneTabs(tabs []TabTransfer) []TabTransfer {
	if len(tabs) == 0 {
		return nil
	}
	out := make([]TabTransfer, len(tabs))
	for i, item := range tabs {
		out[i] = cloneTabTransfer(item)
	}
	return out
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

func formatWorkspaceWindowTitle(title string, dirty bool) string {
	clean := strings.TrimSpace(title)
	if clean == "" {
		return "Termigo"
	}
	if dirty {
		return fmt.Sprintf("• %s - Termigo", clean)
	}
	return fmt.Sprintf("%s - Termigo", clean)
}

func tabDisplayTitle(tab TabTransfer) string {
	if tab.Kind == "editor" && tab.Name != "" {
		return tab.Name
	}
	if tab.Title != "" {
		return tab.Title
	}
	if tab.Host != nil && tab.Host.Name != "" {
		if tab.Kind == "sftp" {
			return "SFTP · " + tab.Host.Name
		}
		return tab.Host.Name
	}
	if tab.Kind == "sftp" {
		return "SFTP"
	}
	return "Termigo"
}

func validateTabTransfer(tab TabTransfer) error {
	switch tab.Kind {
	case "editor":
		if tab.Path == "" || tab.Name == "" || strings.ContainsAny(tab.Path+tab.Name, "\x00\r\n") {
			return errors.New("无效的文件路径或文件名")
		}
		return nil
	case "terminal", "sftp":
		return nil
	default:
		return errors.New("不支持的标签页类型")
	}
}

func (e *EditorWindows) retainTabSessions(tab *TabTransfer) []string {
	if e.sessions == nil {
		return nil
	}
	var retained []string
	switch tab.Kind {
	case "editor", "sftp":
		if tab.Host != nil && tab.SessionID != "" {
			if e.sessions.RetainSFTP(tab.SessionID) {
				retained = append(retained, tab.SessionID)
			} else {
				tab.SessionID = ""
			}
		} else {
			tab.SessionID = ""
		}
	case "terminal":
		for i := range tab.Panes {
			sid := tab.Panes[i].SessionID
			if sid == "" {
				continue
			}
			if e.sessions.RetainTerminalOnly(sid) {
				retained = append(retained, sid)
			} else {
				tab.Panes[i].SessionID = ""
			}
		}
		if tab.Drawer != nil && tab.Drawer.SessionID != "" {
			if (tab.Drawer.Host != nil || tab.Host != nil) && e.sessions.RetainSFTP(tab.Drawer.SessionID) {
				retained = append(retained, tab.Drawer.SessionID)
			} else {
				tab.Drawer.SessionID = ""
			}
		}
	}
	return retained
}

func (e *EditorWindows) handoffTabTerminals(tab TabTransfer) {
	if e.sessions == nil || tab.Kind != "terminal" {
		return
	}
	for _, p := range tab.Panes {
		if p.SessionID != "" {
			e.sessions.HandoffTerminalRead(p.SessionID)
		}
	}
}

func (e *EditorWindows) releaseSessionIDs(ids []string) {
	if e.sessions == nil {
		return
	}
	for _, sid := range ids {
		if sid != "" {
			e.sessions.Close(sid)
		}
	}
}

func addSessionsLocked(entry *workspaceWindowEntry, ids []string) {
	if entry.sessions == nil {
		entry.sessions = make(map[string]int)
	}
	for _, sid := range ids {
		if sid != "" {
			entry.sessions[sid]++
		}
	}
}

func (e *EditorWindows) nextFocusSeqLocked() uint64 {
	e.focusSeq++
	return e.focusSeq
}

func (e *EditorWindows) summaryLocked() EditorWindowSummary {
	var s EditorWindowSummary
	s.Open = len(e.windows)
	for _, entry := range e.windows {
		s.Tabs += entry.tabCount
		s.Dirty += entry.dirty
		s.Saving += entry.saving
		s.Transfers += entry.transfers
	}
	return s
}

func (e *EditorWindows) notifySummary(summary EditorWindowSummary) {
	if e.hooks.NotifySummary != nil {
		e.hooks.NotifySummary(summary)
	}
}

func (e *EditorWindows) findWindowWithEditorLocked(key string) *workspaceWindowEntry {
	var best *workspaceWindowEntry
	for _, entry := range e.windows {
		if entry.forceClose {
			continue
		}
		if _, ok := entry.editorKeys[key]; ok {
			if best == nil || entry.lastFocused > best.lastFocused {
				best = entry
			}
		}
	}
	return best
}

func (e *EditorWindows) findLastActiveEditorWindowLocked() *workspaceWindowEntry {
	var best *workspaceWindowEntry
	for _, entry := range e.windows {
		if entry.forceClose || len(entry.editorKeys) == 0 {
			continue
		}
		if best == nil || entry.lastFocused > best.lastFocused {
			best = entry
		}
	}
	return best
}

func (e *EditorWindows) openDetachedWindow(tab TabTransfer, light bool, drop *WindowDropPoint, closeSourceID string) (string, error) {
	cp := cloneTabTransfer(tab)
	retained := e.retainTabSessions(&cp)

	e.mu.Lock()
	if e.closingAll {
		e.mu.Unlock()
		e.releaseSessionIDs(retained)
		return "", errors.New("应用正在退出")
	}
	if len(e.windows) >= maxDetachedWindows {
		e.mu.Unlock()
		e.releaseSessionIDs(retained)
		return "", errors.New("已打开的独立窗口过多，请先关闭部分窗口")
	}

	id := rand.Text()
	dirty := 0
	hasDirtyActive := false
	editorKeys := make(map[string]struct{})
	if cp.Kind == "editor" {
		editorKeys[canonicalEditorKey(cp.Host, cp.Path, cp.Name)] = struct{}{}
		if cp.Draft != nil {
			dirty = 1
			hasDirtyActive = true
		}
	}
	title := tabDisplayTitle(cp)
	entry := &workspaceWindowEntry{
		id:             id,
		initialTabs:    []TabTransfer{cp},
		tabCount:       1,
		dirty:          dirty,
		activeTitle:    title,
		hasDirtyActive: hasDirtyActive,
		editorKeys:     editorKeys,
		sessions:       make(map[string]int),
		lastFocused:    e.nextFocusSeqLocked(),
	}
	addSessionsLocked(entry, retained)
	e.windows[id] = entry
	summary := e.summaryLocked()
	e.mu.Unlock()

	if e.hooks.OpenWindow != nil {
		if err := e.hooks.OpenWindow(id, formatWorkspaceWindowTitle(title, hasDirtyActive), light, drop); err != nil {
			e.mu.Lock()
			delete(e.windows, id)
			summary = e.summaryLocked()
			e.mu.Unlock()
			e.releaseSessionIDs(retained)
			e.notifySummary(summary)
			return "", err
		}
	}

	e.handoffTabTerminals(cp)
	if closeSourceID != "" && closeSourceID != "main" {
		e.ForceClose(closeSourceID)
	}
	e.notifySummary(summary)
	return id, nil
}

// Open opens a file in a detached editor window. If the file is already open in
// any window (detached or main), that window and tab are focused. Otherwise,
// unless ForceNewWindow is set, it appends the file as a new tab in the most
// recently active detached editor window if one exists.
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
	if existing := e.findWindowWithEditorLocked(key); existing != nil {
		targetID := existing.id
		existing.lastFocused = e.nextFocusSeqLocked()
		e.mu.Unlock()
		if e.hooks.SendToWindow != nil {
			e.hooks.SendToWindow(targetID, "window:focus-editor", FocusEditorEvent{
				WindowID: targetID,
				Host:     cloneHost(req.Host),
				Path:     req.Path,
				Name:     req.Name,
			})
		}
		if e.hooks.FocusWindow != nil {
			e.hooks.FocusWindow(targetID)
		}
		return targetID, nil
	}
	if _, inMain := e.mainEditors[key]; inMain {
		e.mu.Unlock()
		if e.hooks.SendToWindow != nil {
			e.hooks.SendToWindow("main", "window:focus-editor", FocusEditorEvent{
				WindowID: "main",
				Host:     cloneHost(req.Host),
				Path:     req.Path,
				Name:     req.Name,
			})
		}
		if e.hooks.FocusWindow != nil {
			e.hooks.FocusWindow("main")
		}
		return "main", nil
	}

	var reuseID string
	if !req.ForceNewWindow {
		if target := e.findLastActiveEditorWindowLocked(); target != nil {
			reuseID = target.id
		}
	}
	e.mu.Unlock()

	tab := TabTransfer{
		Kind:             "editor",
		Host:             cloneHost(req.Host),
		Title:            req.Name,
		Path:             req.Path,
		Name:             req.Name,
		SessionID:        req.SessionID,
		Draft:            cloneDraft(req.Draft),
		LanguageOverride: req.LanguageOverride,
	}

	if reuseID != "" {
		err := e.TransferTab(TransferTabRequest{
			TargetWindowID: reuseID,
			LocalX:         -1,
			Tab:            tab,
		})
		if err == nil {
			return reuseID, nil
		}
	}
	return e.openDetachedWindow(tab, req.Light, nil, "")
}

// DetachTab detaches any tab (editor, terminal, or SFTP) into a new standalone
// workspace window, optionally positioned at drop coordinates or entering live drag.
func (e *EditorWindows) DetachTab(req DetachTabRequest) (string, error) {
	if err := validateTabTransfer(req.Tab); err != nil {
		return "", err
	}
	var drop *WindowDropPoint
	if req.HasPoint || req.LiveDrag {
		drop = &WindowDropPoint{
			X:              req.ScreenX,
			Y:              req.ScreenY,
			LiveDrag:       req.LiveDrag,
			TabGrabX:       req.TabGrabX,
			TabGrabY:       req.TabGrabY,
			SourceWindowID: req.SourceWindowID,
		}
	}
	closeSource := ""
	if req.CloseSource {
		closeSource = req.SourceWindowID
	}
	return e.openDetachedWindow(req.Tab, req.Light, drop, closeSource)
}

// TransferTab moves a tab into an existing target window ("main" or a detached
// window ID), preserving all live backend sessions and unsaved drafts.
func (e *EditorWindows) TransferTab(req TransferTabRequest) error {
	if err := validateTabTransfer(req.Tab); err != nil {
		return err
	}
	if req.TargetWindowID == "" {
		return errors.New("目标窗口无效")
	}
	if req.TargetWindowID == req.SourceWindowID {
		return nil
	}

	cp := cloneTabTransfer(req.Tab)
	retained := e.retainTabSessions(&cp)

	e.mu.Lock()
	if e.closingAll {
		e.mu.Unlock()
		e.releaseSessionIDs(retained)
		return errors.New("应用正在退出")
	}

	sendEvent := true
	if req.TargetWindowID == "main" {
		if cp.Kind == "editor" {
			e.mainEditors[canonicalEditorKey(cp.Host, cp.Path, cp.Name)] = struct{}{}
		}
	} else {
		target := e.windows[req.TargetWindowID]
		if target == nil || target.forceClose {
			e.mu.Unlock()
			e.releaseSessionIDs(retained)
			return errors.New("目标窗口已关闭")
		}
		addSessionsLocked(target, retained)
		target.tabCount++
		if cp.Kind == "editor" {
			target.editorKeys[canonicalEditorKey(cp.Host, cp.Path, cp.Name)] = struct{}{}
			if cp.Draft != nil {
				target.dirty++
			}
		}
		target.lastFocused = e.nextFocusSeqLocked()
		if !target.ready {
			target.initialTabs = append(target.initialTabs, cp)
			sendEvent = false
		}
	}
	summary := e.summaryLocked()
	e.mu.Unlock()

	e.handoffTabTerminals(cp)
	if sendEvent && e.hooks.SendToWindow != nil {
		e.hooks.SendToWindow(req.TargetWindowID, "window:receive-tab", ReceiveTabEvent{
			WindowID: req.TargetWindowID,
			Tab:      cp,
			LocalX:   req.LocalX,
			Activate: true,
			LiveDrag: req.LiveDrag,
			TabGrabX: req.TabGrabX,
			TabGrabY: req.TabGrabY,
		})
	}
	if e.hooks.FocusWindow != nil {
		e.hooks.FocusWindow(req.TargetWindowID)
	}
	if req.LiveDrag && e.hooks.EnterDockedDrag != nil {
		e.hooks.EnterDockedDrag(req.TargetWindowID, req.TabGrabX, req.TabGrabY)
	}
	if req.CloseSource && req.SourceWindowID != "" && req.SourceWindowID != "main" {
		e.ForceClose(req.SourceWindowID)
	}
	e.notifySummary(summary)
	return nil
}

// DockAllToMain transfers every tab from a detached window back to the main
// window and closes the detached window.
func (e *EditorWindows) DockAllToMain(windowID string, tabs []TabTransfer) error {
	if windowID == "" || windowID == "main" {
		return nil
	}
	if len(tabs) == 0 {
		e.ForceClose(windowID)
		return nil
	}
	cloned := make([]TabTransfer, len(tabs))
	for i, tab := range tabs {
		if err := validateTabTransfer(tab); err != nil {
			return err
		}
		cloned[i] = cloneTabTransfer(tab)
	}
	var allRetained []string
	for i := range cloned {
		allRetained = append(allRetained, e.retainTabSessions(&cloned[i])...)
	}
	e.mu.Lock()
	if e.closingAll {
		e.mu.Unlock()
		e.releaseSessionIDs(allRetained)
		return errors.New("应用正在退出")
	}
	for _, cp := range cloned {
		if cp.Kind == "editor" {
			e.mainEditors[canonicalEditorKey(cp.Host, cp.Path, cp.Name)] = struct{}{}
		}
	}
	e.mu.Unlock()

	for i, cp := range cloned {
		e.handoffTabTerminals(cp)
		if e.hooks.SendToWindow != nil {
			e.hooks.SendToWindow("main", "window:receive-tab", ReceiveTabEvent{
				WindowID: "main",
				Tab:      cp,
				LocalX:   -1,
				Activate: i == len(cloned)-1,
			})
		}
	}
	if e.hooks.FocusWindow != nil {
		e.hooks.FocusWindow("main")
	}
	e.ForceClose(windowID)
	return nil
}

// CanMergePendingSingleTab reports whether a detached window still holds its
// single initial tab and can be merged directly in Go without waiting for its
// WebView listeners to finish mounting.
//
//wails:ignore
func (e *EditorWindows) CanMergePendingSingleTab(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	entry := e.windows[id]
	return entry != nil && !entry.forceClose && !entry.merging && entry.tabCount == 1 && len(entry.initialTabs) == 1
}

// MergePendingSingleTab atomically merges the single initial tab of a detached
// window that has not confirmed frontend mount yet into targetID. If transfer
// fails, the source window entry remains intact so no tab is lost.
//
//wails:ignore
func (e *EditorWindows) MergePendingSingleTab(sourceID, targetID string, localX, grabX, grabY float64) (bool, error) {
	if sourceID == "" || targetID == "" || sourceID == targetID {
		return false, nil
	}
	e.mu.Lock()
	entry := e.windows[sourceID]
	if entry == nil || entry.forceClose || entry.merging || entry.tabCount != 1 || len(entry.initialTabs) != 1 {
		e.mu.Unlock()
		return false, nil
	}
	entry.merging = true
	tab := cloneTabTransfer(entry.initialTabs[0])
	e.mu.Unlock()

	err := e.TransferTab(TransferTabRequest{
		SourceWindowID: sourceID,
		TargetWindowID: targetID,
		LocalX:         localX,
		Tab:            tab,
		CloseSource:    true,
		LiveDrag:       true,
		TabGrabX:       grabX,
		TabGrabY:       grabY,
	})
	if err != nil {
		e.mu.Lock()
		if cur := e.windows[sourceID]; cur != nil {
			cur.merging = false
		}
		e.mu.Unlock()
		return false, err
	}
	return true, nil
}

// InitWindow returns all initial tabs queued for a newly opened detached window
// and marks the window ready to receive live tab-transfer events.
func (e *EditorWindows) InitWindow(id string) (WorkspaceWindowInit, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	entry := e.windows[id]
	if entry == nil || entry.forceClose || entry.merging {
		return WorkspaceWindowInit{}, errors.New("独立窗口已关闭")
	}
	entry.ready = true
	return WorkspaceWindowInit{
		ID:   entry.id,
		Tabs: cloneTabs(entry.initialTabs),
	}, nil
}

// UpdateWindowStatus syncs a detached window's live tab summary, close-confirm
// requirement, open editor files, and native window title.
func (e *EditorWindows) UpdateWindowStatus(id string, status WindowTabStatus) {
	e.mu.Lock()
	entry := e.windows[id]
	if entry == nil {
		e.mu.Unlock()
		return
	}
	titleChanged := entry.activeTitle != status.ActiveTitle || entry.hasDirtyActive != status.HasDirtyActive
	summaryChanged := entry.tabCount != status.TabCount ||
		entry.dirty != status.Dirty ||
		entry.saving != status.Saving ||
		entry.transfers != status.Transfers

	entry.tabCount = status.TabCount
	entry.dirty = status.Dirty
	entry.saving = status.Saving
	entry.transfers = status.Transfers
	entry.needsConfirm = status.NeedsConfirm
	entry.activeTitle = status.ActiveTitle
	entry.hasDirtyActive = status.HasDirtyActive

	nextEditors := make(map[string]struct{}, len(status.Editors))
	for _, ref := range status.Editors {
		if ref.Path != "" && ref.Name != "" {
			nextEditors[canonicalEditorKey(ref.Host, ref.Path, ref.Name)] = struct{}{}
		}
	}
	entry.editorKeys = nextEditors
	title := formatWorkspaceWindowTitle(entry.activeTitle, entry.hasDirtyActive)
	summary := e.summaryLocked()
	e.mu.Unlock()

	if titleChanged && e.hooks.SetTitle != nil {
		e.hooks.SetTitle(id, title)
	}
	if summaryChanged {
		e.notifySummary(summary)
	}
}

// SyncMainEditors updates the set of editor files currently open in the main
// window so cross-window deduplication can focus them reliably.
func (e *EditorWindows) SyncMainEditors(editors []EditorFileRef) {
	e.mu.Lock()
	next := make(map[string]struct{}, len(editors))
	for _, ref := range editors {
		if ref.Path != "" && ref.Name != "" {
			next[canonicalEditorKey(ref.Host, ref.Path, ref.Name)] = struct{}{}
		}
	}
	e.mainEditors = next
	e.mu.Unlock()
}

// RegisterWindowSession records a live session opened inside a detached window
// so OnWindowClosed can always clean it up if the native window closes abruptly.
func (e *EditorWindows) RegisterWindowSession(windowID, sessionID string) {
	if windowID == "" || windowID == "main" || sessionID == "" {
		return
	}
	e.mu.Lock()
	entry := e.windows[windowID]
	if e.closingAll || entry == nil || entry.forceClose {
		e.mu.Unlock()
		if e.sessions != nil {
			e.sessions.Close(sessionID)
		}
		return
	}
	if entry.sessions == nil {
		entry.sessions = make(map[string]int)
	}
	entry.sessions[sessionID]++
	e.mu.Unlock()
}

// ReleaseWindowSession releases exactly one session lease owned by a detached
// window, preventing both leaks and double-closes on shared SFTP channels.
func (e *EditorWindows) ReleaseWindowSession(windowID, sessionID string) {
	if sessionID == "" {
		return
	}
	if windowID == "" || windowID == "main" {
		if e.sessions != nil {
			e.sessions.Close(sessionID)
		}
		return
	}
	e.mu.Lock()
	entry := e.windows[windowID]
	if entry == nil || entry.sessions[sessionID] <= 0 {
		e.mu.Unlock()
		return
	}
	entry.sessions[sessionID]--
	if entry.sessions[sessionID] == 0 {
		delete(entry.sessions, sessionID)
	}
	e.mu.Unlock()

	if e.sessions != nil {
		e.sessions.Close(sessionID)
	}
}

// ForceClose bypasses close confirmation and closes the detached window.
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

// OpenSftpInMain brings the main window forward and opens SFTP at dir.
func (e *EditorWindows) OpenSftpInMain(target host.Host, dir string) {
	if e.hooks.OpenSftpInMain != nil {
		e.hooks.OpenSftpInMain(target, dir)
	}
}

// OpenMainSettings brings the main window forward and opens its settings dialog
// directly at the requested section and highlighted row.
func (e *EditorWindows) OpenMainSettings(page, focus string) {
	if e.hooks.SendToWindow != nil {
		e.hooks.SendToWindow("main", "window:open-settings", map[string]string{
			"page":  page,
			"focus": focus,
		})
	}
	if e.hooks.FocusWindow != nil {
		e.hooks.FocusWindow("main")
	}
}

// TakeInitialTabsForStandby returns queued initial tabs for a pre-warmed
// standby window being promoted to id, marking it ready immediately so no
// live tab-transfer events are dropped.
//
//wails:ignore
func (e *EditorWindows) TakeInitialTabsForStandby(id string) []TabTransfer {
	e.mu.Lock()
	defer e.mu.Unlock()
	entry := e.windows[id]
	if entry == nil {
		return nil
	}
	entry.ready = true
	return cloneTabs(entry.initialTabs)
}

// BeginWindowDrag starts native 120Hz Win32 live window dragging for a
// single-tab detached window.
func (e *EditorWindows) BeginWindowDrag(req BeginWindowDragRequest) error {
	if e.hooks.BeginWindowDrag == nil {
		return nil
	}
	return e.hooks.BeginWindowDrag(req)
}

// CancelDrag stops any active native live drag associated with windowID.
func (e *EditorWindows) CancelDrag(windowID string) {
	if e.hooks.CancelDrag != nil {
		e.hooks.CancelDrag(windowID)
	}
}

// StandbyReady marks a hidden pre-warmed workspace window ready for instant
// promotion on tab tear-out or new-window open.
func (e *EditorWindows) StandbyReady(token string) {
	if e.hooks.StandbyReady != nil {
		e.hooks.StandbyReady(token)
	}
}

// ConfirmStandbyMounted notifies the window manager that a promoted standby
// window has rendered its initial tab into the DOM and is ready to be shown.
func (e *EditorWindows) ConfirmStandbyMounted(windowID string) {
	if e.hooks.ConfirmStandbyMounted != nil {
		e.hooks.ConfirmStandbyMounted(windowID)
	}
}

// Summary returns aggregate open/tab/dirty/saving/transfer counts across all
// detached workspace windows.
func (e *EditorWindows) Summary() EditorWindowSummary {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.summaryLocked()
}

// CloseAll marks all detached windows as force-closing and closes them for exit.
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
	if e.hooks.OnCloseAll != nil {
		e.hooks.OnCloseAll()
	}
}

// ShouldInterceptClose reports whether WindowClosing should cancel and ask the
// detached window UI to confirm closing unsaved edits, active transfers, or live
// sessions.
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
	return entry.dirty > 0 || entry.saving > 0 || entry.transfers > 0 || entry.needsConfirm
}

// OnWindowFocused updates the window's MRU timestamp so newly opened files in
// "new window" mode automatically merge into the most recently used editor window.
//
//wails:ignore
func (e *EditorWindows) OnWindowFocused(id string) {
	e.mu.Lock()
	if entry := e.windows[id]; entry != nil {
		entry.lastFocused = e.nextFocusSeqLocked()
	}
	e.mu.Unlock()
}

// OnWindowClosed cleans up state and releases every remaining session lease
// owned by the closed detached window.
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
	var toRelease []string
	for sid, count := range entry.sessions {
		for range count {
			toRelease = append(toRelease, sid)
		}
	}
	entry.sessions = nil
	summary := e.summaryLocked()
	e.mu.Unlock()

	e.releaseSessionIDs(toRelease)
	e.notifySummary(summary)
}

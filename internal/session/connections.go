package session

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"github.com/kannafay/termigo/internal/host"
)

type connection interface{ stop() }

// A pending request and the resulting session share one shutdown boundary.
// Never dial or wait for a connection to stop under mu.
type connections struct {
	sshConnector

	mu      sync.Mutex
	tabs    map[string]connection
	refs    map[string]int
	pending map[string]context.CancelFunc
	stopped bool
	// Register work under mu before a connection can disappear from tabs.
	// Shutdown seals both entry points before waiting outside the lock.
	draining sync.WaitGroup
}

type connectFunc func(context.Context, *host.Host, []host.Host, Login) (connection, error)

// Both session types share route validation, login challenges and cancellation.
func (s *connections) open(ctx context.Context, target *host.Host, login Login, connect connectFunc) (OpenResult, error) {
	// The attempt belongs to this call only. It must not turn an initial
	// connection into a reply to a jump-host authentication challenge.
	attempt := login.Attempt
	login.Attempt = ""
	id := rand.Text()
	if attempt == "" {
		attempt = id
	}
	timeout := 15 * time.Second
	if target != nil && len(target.JumpChain()) > 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return OpenResult{}, errors.New("应用正在退出")
	}
	if s.pending[attempt] != nil {
		s.mu.Unlock()
		return OpenResult{}, errors.New("连接请求重复")
	}
	s.pending[attempt] = cancel
	s.draining.Add(1)
	s.mu.Unlock()
	defer s.draining.Done()
	defer func() {
		s.mu.Lock()
		delete(s.pending, attempt)
		s.mu.Unlock()
	}()

	t, result, err := s.login(ctx, target, login, connect)
	if err != nil || t == nil {
		return result, err
	}
	s.mu.Lock()
	if s.stopped || ctx.Err() != nil {
		s.mu.Unlock()
		t.stop()
		return OpenResult{}, errors.New("连接已取消")
	}
	s.tabs[id] = t
	if s.refs == nil {
		s.refs = make(map[string]int)
	}
	s.refs[id] = 1
	s.mu.Unlock()
	result.ID = id
	return result, nil
}

func (s *connections) terminal(id string) *terminal {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, _ := s.tabs[id].(*terminal)
	return t
}

func (s *connections) file(id string) *fileSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, _ := s.tabs[id].(*fileSession)
	return f
}

// RetainSFTP increments the reference count for an active SFTP session so
// detached windows can share or adopt the authenticated channel safely.
//
//wails:ignore
func (s *connections) RetainSFTP(id string) bool {
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return false
	}
	f, ok := s.tabs[id].(*fileSession)
	if !ok || f == nil {
		return false
	}
	select {
	case <-f.done:
		return false
	default:
	}
	if s.refs == nil {
		s.refs = make(map[string]int)
	}
	if s.refs[id] <= 0 {
		s.refs[id] = 1
	}
	s.refs[id]++
	return true
}

// RetainTerminalOnly increments the reference count for a live terminal session
// without interrupting the active reader until the transfer is committed.
//
//wails:ignore
func (s *connections) RetainTerminalOnly(id string) bool {
	if id == "" {
		return false
	}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return false
	}
	t, ok := s.tabs[id].(*terminal)
	if !ok || t == nil {
		s.mu.Unlock()
		return false
	}
	select {
	case <-t.done:
		s.mu.Unlock()
		return false
	case <-t.cancel:
		s.mu.Unlock()
		return false
	default:
	}
	if s.refs == nil {
		s.refs = make(map[string]int)
	}
	if s.refs[id] <= 0 {
		s.refs[id] = 1
	}
	s.refs[id]++
	s.mu.Unlock()
	return true
}

// HandoffTerminalRead interrupts any in-flight Read call on the source window so
// PTY output is delivered cleanly to the target window.
//
//wails:ignore
func (s *connections) HandoffTerminalRead(id string) {
	if t := s.terminal(id); t != nil {
		t.handoffRead()
	}
}

// RetainTerminal increments the reference count for a live terminal session and
// interrupts any in-flight Read call on the source window so PTY output is
// preserved intact during cross-window handoff.
//
//wails:ignore
func (s *connections) RetainTerminal(id string) bool {
	if !s.RetainTerminalOnly(id) {
		return false
	}
	s.HandoffTerminalRead(id)
	return true
}

// CancelOpen interrupts a pending dial without discarding the Open response.
// If the connection was already published, the caller closes the returned ID.
func (s *connections) CancelOpen(attempt string) {
	s.mu.Lock()
	cancel := s.pending[attempt]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *connections) Close(id string) {
	s.mu.Lock()
	t := s.tabs[id]
	if t == nil {
		s.mu.Unlock()
		return
	}
	if s.refs[id] > 1 {
		s.refs[id]--
		s.mu.Unlock()
		return
	}
	delete(s.tabs, id)
	delete(s.refs, id)
	s.draining.Add(1)
	s.mu.Unlock()
	defer s.draining.Done()
	t.stop()
}

//wails:ignore
func (s *connections) Shutdown() {
	s.mu.Lock()
	s.stopped = true
	for _, cancel := range s.pending {
		cancel()
	}
	for _, t := range s.tabs {
		s.draining.Go(t.stop)
	}
	clear(s.tabs)
	clear(s.refs)
	s.mu.Unlock()
	s.draining.Wait()
}

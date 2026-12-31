package session

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

const (
	ForwardStatusActive  = "active"
	ForwardStatusStopped = "stopped"
	ForwardStatusError   = "error"
)

type LiveForward struct {
	ID          string `json:"id"`
	Direction   string `json:"direction"`
	ListenPort  int    `json:"listenPort"`
	Address     string `json:"address"`
	Port        int    `json:"port"`
	Status      string `json:"status"`
	Error       string `json:"error,omitempty"`
	ActiveConns int64  `json:"activeConns"`
	TotalConns  int64  `json:"totalConns"`
	BytesIn     int64  `json:"bytesIn"`
	BytesOut    int64  `json:"bytesOut"`
	FromHost    bool   `json:"fromHost,omitempty"`
}

func forwardEndpoints(rule host.Forward) (listen, target string) {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort)),
		net.JoinHostPort(rule.Address, strconv.Itoa(rule.Port))
}

func forwardSide(direction string) string {
	if direction == host.ForwardRemote {
		return host.ForwardRemote
	}
	return host.ForwardLocal
}

// ssh.exe owns the listeners and their lifetime for interactive logins.
func appendForwards(args []string, rules []host.Forward) []string {
	start := len(args)
	for _, rule := range rules {
		if rule.Disabled {
			continue
		}
		if rule.Direction == host.ForwardDynamic {
			listen := net.JoinHostPort("127.0.0.1", strconv.Itoa(rule.ListenPort))
			args = append(args, "-D", listen)
			continue
		}
		flag := "-L"
		if rule.Direction == host.ForwardRemote {
			flag = "-R"
		}
		listen, target := forwardEndpoints(rule)
		args = append(args, flag, listen+":"+target)
	}
	if len(args) > start {
		args = append(args, "-o", "ExitOnForwardFailure=yes")
	}
	return args
}

type forwardDial func(context.Context, string, string) (net.Conn, error)

type forwardCounters struct {
	activeConns atomic.Int64
	totalConns  atomic.Int64
	bytesIn     atomic.Int64
	bytesOut    atomic.Int64
}

type countingWriter struct {
	w       io.Writer
	counter *atomic.Int64
}

func (c countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if n > 0 && c.counter != nil {
		c.counter.Add(int64(n))
	}
	return n, err
}

type forwardEntry struct {
	id       string
	rule     host.Forward
	fromHost bool
	counters forwardCounters

	mu       sync.Mutex
	status   string
	errMsg   string
	listener net.Listener
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func (e *forwardEntry) snapshot() LiveForward {
	e.mu.Lock()
	status := e.status
	errMsg := e.errMsg
	e.mu.Unlock()
	return LiveForward{
		ID:          e.id,
		Direction:   e.rule.Direction,
		ListenPort:  e.rule.ListenPort,
		Address:     e.rule.Address,
		Port:        e.rule.Port,
		Status:      status,
		Error:       errMsg,
		ActiveConns: e.counters.activeConns.Load(),
		TotalConns:  e.counters.totalConns.Load(),
		BytesIn:     e.counters.bytesIn.Load(),
		BytesOut:    e.counters.bytesOut.Load(),
		FromHost:    e.fromHost,
	}
}

func (e *forwardEntry) stop(wait bool) {
	e.mu.Lock()
	cancel := e.cancel
	l := e.listener
	e.cancel = nil
	e.listener = nil
	e.status = ForwardStatusStopped
	e.errMsg = ""
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if l != nil {
		_ = l.Close()
	}
	if wait {
		e.wg.Wait()
	}
}

type forwardManager struct {
	client *ssh.Client
	ctx    context.Context
	cancel context.CancelFunc
	slots  chan struct{}

	mu      sync.Mutex
	closed  bool
	entries []*forwardEntry
}

func startForwards(client *ssh.Client, rules []host.Forward) (func(), error) {
	fm, err := newForwardManager(client, rules)
	if err != nil {
		return nil, err
	}
	return fm.closeAll, nil
}

func newForwardManager(client *ssh.Client, rules []host.Forward) (*forwardManager, error) {
	ctx, cancel := context.WithCancel(context.Background())
	fm := &forwardManager{
		client: client,
		ctx:    ctx,
		cancel: cancel,
		// Keep accepting remote channels even under load. A blocked SSH listener
		// can stall unrelated traffic on the shared transport.
		slots: make(chan struct{}, 128),
	}
	for _, rule := range rules {
		entry := &forwardEntry{
			id:       rand.Text(),
			rule:     rule,
			fromHost: true,
			status:   ForwardStatusStopped,
		}
		fm.entries = append(fm.entries, entry)
		if rule.Disabled {
			continue
		}
		if err := fm.startEntry(entry); err != nil {
			fm.closeAll()
			return nil, err
		}
	}
	return fm, nil
}

func (fm *forwardManager) startEntry(entry *forwardEntry) error {
	listen, target := forwardEndpoints(entry.rule)
	listenTCP, dial, side := net.Listen, fm.client.DialContext, "本地"
	if entry.rule.Direction == host.ForwardRemote {
		listenTCP, dial, side = fm.client.Listen, (&net.Dialer{}).DialContext, "远程"
	}
	l, err := listenTCP("tcp4", listen)
	if err != nil {
		return fmt.Errorf("无法监听%s端口 %d，请检查端口占用和转发权限", side, entry.rule.ListenPort)
	}
	entryCtx, entryCancel := context.WithCancel(fm.ctx)
	entry.mu.Lock()
	entry.listener = l
	entry.cancel = entryCancel
	entry.status = ForwardStatusActive
	entry.errMsg = ""
	entry.mu.Unlock()

	dynamic := entry.rule.Direction == host.ForwardDynamic
	entry.wg.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				if entryCtx.Err() == nil && fm.ctx.Err() == nil {
					entry.mu.Lock()
					if entry.listener == l {
						entry.listener = nil
						entry.cancel = nil
						entry.status = ForwardStatusError
						entry.errMsg = fmt.Sprintf("监听%s端口 %d 已中断", side, entry.rule.ListenPort)
					}
					entry.mu.Unlock()
					entryCancel()
				}
				return
			}
			select {
			case fm.slots <- struct{}{}:
				entry.counters.totalConns.Add(1)
				entry.counters.activeConns.Add(1)
				entry.wg.Go(func() {
					defer func() {
						entry.counters.activeConns.Add(-1)
						<-fm.slots
					}()
					if dynamic {
						serveSOCKS5WithCounters(entryCtx, conn, dial, &entry.counters)
					} else {
						forwardStream(entryCtx, conn, target, dial, &entry.counters)
					}
				})
			default:
				_ = conn.Close()
			}
		}
	})
	return nil
}

func (fm *forwardManager) hasActivePortLocked(direction string, port int, excludeID string) bool {
	side := forwardSide(direction)
	for _, entry := range fm.entries {
		if entry.id == excludeID {
			continue
		}
		entry.mu.Lock()
		active := entry.status == ForwardStatusActive
		entry.mu.Unlock()
		if active && forwardSide(entry.rule.Direction) == side && entry.rule.ListenPort == port {
			return true
		}
	}
	return false
}

func (fm *forwardManager) list() []LiveForward {
	fm.mu.Lock()
	entries := slices.Clone(fm.entries)
	fm.mu.Unlock()
	out := make([]LiveForward, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.snapshot())
	}
	return out
}

func (fm *forwardManager) add(input host.Forward) (LiveForward, error) {
	rule, err := host.ValidateForward(input)
	if err != nil {
		return LiveForward{}, err
	}
	fm.mu.Lock()
	if fm.closed {
		fm.mu.Unlock()
		return LiveForward{}, errors.New("会话已关闭")
	}
	if !rule.Disabled && fm.hasActivePortLocked(rule.Direction, rule.ListenPort, "") {
		fm.mu.Unlock()
		return LiveForward{}, fmt.Errorf("监听端口 %d 已被当前会话使用", rule.ListenPort)
	}
	entry := &forwardEntry{
		id:     rand.Text(),
		rule:   rule,
		status: ForwardStatusStopped,
	}
	if !rule.Disabled {
		if err := fm.startEntry(entry); err != nil {
			fm.mu.Unlock()
			return LiveForward{}, err
		}
	}
	fm.entries = append(fm.entries, entry)
	fm.mu.Unlock()
	return entry.snapshot(), nil
}

func (fm *forwardManager) toggle(id string, active bool) (LiveForward, error) {
	fm.mu.Lock()
	if fm.closed {
		fm.mu.Unlock()
		return LiveForward{}, errors.New("会话已关闭")
	}
	var target *forwardEntry
	for _, entry := range fm.entries {
		if entry.id == id {
			target = entry
			break
		}
	}
	if target == nil {
		fm.mu.Unlock()
		return LiveForward{}, errors.New("未找到该转发规则")
	}
	if !active {
		fm.mu.Unlock()
		target.stop(true)
		return target.snapshot(), nil
	}
	target.mu.Lock()
	alreadyActive := target.status == ForwardStatusActive
	target.mu.Unlock()
	if alreadyActive {
		fm.mu.Unlock()
		return target.snapshot(), nil
	}
	if fm.hasActivePortLocked(target.rule.Direction, target.rule.ListenPort, target.id) {
		fm.mu.Unlock()
		return LiveForward{}, fmt.Errorf("监听端口 %d 已被当前会话使用", target.rule.ListenPort)
	}
	if err := fm.startEntry(target); err != nil {
		target.mu.Lock()
		target.status = ForwardStatusError
		target.errMsg = err.Error()
		target.mu.Unlock()
		fm.mu.Unlock()
		return LiveForward{}, err
	}
	fm.mu.Unlock()
	return target.snapshot(), nil
}

func (fm *forwardManager) remove(id string) error {
	fm.mu.Lock()
	idx := -1
	for i, entry := range fm.entries {
		if entry.id == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		fm.mu.Unlock()
		return errors.New("未找到该转发规则")
	}
	target := fm.entries[idx]
	fm.entries = append(fm.entries[:idx], fm.entries[idx+1:]...)
	fm.mu.Unlock()
	target.stop(true)
	return nil
}

// closeAll takes ownership of tearing down the authenticated connection and
// every forward listener before publishing EOF, so reconnects reuse ports.
func (fm *forwardManager) closeAll() {
	fm.mu.Lock()
	if fm.closed {
		fm.mu.Unlock()
		return
	}
	fm.closed = true
	entries := slices.Clone(fm.entries)
	fm.mu.Unlock()

	fm.cancel()
	// Drop the transport before closing remote listeners. Their cancellation
	// requests would otherwise wait for a reply from a disconnected peer.
	_ = fm.client.Close()
	for _, entry := range entries {
		entry.stop(false)
	}
	for _, entry := range entries {
		entry.wg.Wait()
	}
}

func forwardStream(ctx context.Context, incoming net.Conn, target string, dial forwardDial, counters *forwardCounters) {
	defer incoming.Close()
	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	outgoing, err := dial(timeout, "tcp", target)
	cancel()
	if err != nil {
		return
	}
	defer outgoing.Close()
	pipeStreams(ctx, incoming, outgoing, counters)
}

func pipeStreams(ctx context.Context, incoming, outgoing net.Conn, counters *forwardCounters) {
	closeBoth := func() {
		_ = incoming.Close()
		_ = outgoing.Close()
	}
	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()
	// A client may finish writing a request before reading its response.
	copyHalf := func(dst, src net.Conn, counter *atomic.Int64) {
		var w io.Writer = dst
		if counter != nil {
			w = countingWriter{w: dst, counter: counter}
		}
		if _, err := io.Copy(w, src); err == nil {
			if cw, ok := dst.(interface{ CloseWrite() error }); ok && cw.CloseWrite() == nil {
				return
			}
		}
		closeBoth()
	}
	var inCounter, outCounter *atomic.Int64
	if counters != nil {
		inCounter = &counters.bytesIn
		outCounter = &counters.bytesOut
	}
	var reply sync.WaitGroup
	reply.Go(func() { copyHalf(incoming, outgoing, inCounter) })
	copyHalf(outgoing, incoming, outCounter)
	reply.Wait()
}

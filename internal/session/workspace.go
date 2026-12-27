package session

import (
	"context"
	"errors"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/kannafay/termigo/internal/files"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func validRemoteDir(dir string) bool {
	return path.IsAbs(dir) && path.Clean(dir) == dir && !strings.ContainsAny(dir, "\x00\r\n")
}

type boundedOutput struct {
	strings.Builder
	limit    int
	overflow bool
}

func (w *boundedOutput) Write(data []byte) (int, error) {
	n := len(data)
	if remaining := w.limit - w.Len(); n > remaining {
		data = data[:remaining]
		w.overflow = true
	}
	_, _ = w.Builder.Write(data)
	return n, nil
}

const maxConcurrentReads = 4

// A browser owns its SSH transport. It requires neither a shell nor a PTY
// and must never bind the port forwards configured for a terminal.
type fileSession struct {
	transport *ssh.Client
	client    *sftp.Client
	done      chan struct{}
	reads     chan struct{}

	mu       sync.Mutex
	stopOnce sync.Once
	active   sync.WaitGroup
	cancel   context.CancelFunc
	closing  bool
	task     string
	meter    *files.Meter
}

func newFileSession(transport *ssh.Client, client *sftp.Client) *fileSession {
	return &fileSession{
		transport: transport,
		client:    client,
		done:      make(chan struct{}),
		reads:     make(chan struct{}, maxConcurrentReads),
	}
}

// Let a cancelled transfer discard its staging files before closing SSH.
func (f *fileSession) stop() {
	// The SFTP channel and the last workspace tab can close concurrently.
	f.stopOnce.Do(f.shutdown)
}

func (f *fileSession) shutdown() {
	f.mu.Lock()
	f.closing = true
	close(f.done)
	cancel := f.cancel
	f.mu.Unlock()
	if cancel == nil {
		f.disconnect()
		return
	}
	cancel()
	// Unblock a stalled SSH request if cooperative cancellation cannot finish.
	force := time.AfterFunc(2*time.Second, f.disconnect)
	defer force.Stop()
	f.active.Wait()
}

func (f *fileSession) disconnect() { _ = f.transport.Close() }

// Git, changes and transfers all use the same exclusive slot on this session.
func (f *fileSession) withOperation(ctx context.Context, task string, meter *files.Meter, run func(context.Context, func()) error) error {
	if f == nil {
		return errFileClosed
	}
	f.mu.Lock()
	if f.closing || f.cancel != nil {
		f.mu.Unlock()
		return errors.New("SFTP 会话正忙或已关闭")
	}
	ctx, cancel := context.WithCancel(ctx)
	f.active.Add(1)
	f.cancel = cancel
	f.task, f.meter = task, meter
	f.mu.Unlock()
	defer f.active.Done()
	defer func() {
		cancel()
		f.mu.Lock()
		f.cancel = nil
		f.task, f.meter = "", nil
		closing := f.closing
		f.mu.Unlock()
		if closing {
			f.disconnect()
		}
	}()

	// Limit stalled requests without imposing a deadline on large files.
	const idle = 60 * time.Second
	expiry := time.AfterFunc(idle, f.disconnect)
	defer expiry.Stop()
	return run(ctx, func() { expiry.Reset(idle) })
}

// keepActivityAlive periodically refreshes the session idle watchdog while a
// bounded remote exec command (e.g. 120s archive or 60s git network op) runs
// under its own context timeout, so a slow command never tears down the shared
// SSH transport and workspace terminals.
func keepActivityAlive(ctx context.Context, activity func()) func() {
	stopCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				activity()
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stopCh)
			<-done
		})
	}
}

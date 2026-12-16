package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/kannafay/termigo/internal/files"
	"github.com/kannafay/termigo/internal/host"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var (
	errFileLogin   = errors.New("请输入 SFTP 登录凭据")
	errFileClosed  = errors.New("SFTP 会话已关闭")
	errReadTimeout = errors.New("SFTP 读取超时，请重试")
)

const maxConcurrentReads = 4

// A browser owns its SSH transport. It requires neither a shell nor a PTY
// and must never bind the port forwards configured for a terminal.
type fileSession struct {
	transport *ssh.Client
	client    *sftp.Client
	done      chan struct{}
	reads     chan struct{}

	mu      sync.Mutex
	cancel  context.CancelFunc
	closing bool
	task    string
	meter   *files.Meter
	tools   map[string]*toolPipe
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
	f.mu.Lock()
	if f.closing {
		f.mu.Unlock()
		return
	}
	f.closing = true
	close(f.done)
	for _, pipe := range f.tools {
		pipe.cancel()
	}
	f.tools = nil
	cancel := f.cancel
	f.mu.Unlock()
	if cancel != nil {
		cancel()
	} else {
		f.disconnect()
	}
}

func (f *fileSession) disconnect() { _ = f.transport.Close() }

func (s *Service) OpenSFTP(ctx context.Context, target host.Host, login Login) (OpenResult, error) {
	return s.open(ctx, &target, login, s.connectSFTP)
}

func (s *Service) connectSFTP(ctx context.Context, h, jump *host.Host, login Login) (connection, error) {
	conn, err := s.dialRoute(ctx, *h, jump, login)
	if err != nil {
		return nil, err
	}
	client, err := s.sshClient(ctx, conn, *h, login.Confirmed, s.authentication(*h, login.Secret))
	if errors.Is(err, errPasswordRequired) || errors.Is(err, host.ErrPassphrase) {
		return nil, errFileLogin
	}
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	browser, err := sftp.NewClient(client)
	if !stop() || ctx.Err() != nil {
		_ = client.Close()
		return nil, errors.New("连接超时或已取消")
	}
	if err != nil {
		_ = client.Close()
		return nil, errors.New("无法启动 SFTP，请确认服务器已启用 SFTP 子系统")
	}
	f := newFileSession(client, browser)
	go keepAlive(client, f.done, aliveInterval)
	go func() {
		_ = browser.Wait()
		f.stop()
	}()
	return f, nil
}

// WaitSFTP notifies an idle browser when its server closes the channel.
func (s *Service) WaitSFTP(ctx context.Context, id string) error {
	f, ok := s.get(id).(*fileSession)
	if !ok {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.done:
		return nil
	}
}

func (s *Service) LocalDirectory(ctx context.Context, name string) (files.Directory, error) {
	return files.Local(ctx, name)
}

func (s *Service) RemoteDirectory(ctx context.Context, id, name string) (files.Directory, error) {
	return readRemote(ctx, s, id, 30*time.Second, func(ctx context.Context, client *sftp.Client) (files.Directory, error) {
		return files.Remote(ctx, client, name)
	})
}

func (s *Service) Transfer(ctx context.Context, id string, req files.TransferRequest) (files.TransferResult, error) {
	var result files.TransferResult
	meter := &files.Meter{}
	err := s.withFileOperation(ctx, id, req.Task, meter, func(ctx context.Context, client *sftp.Client, activity func()) error {
		var err error
		result, err = files.Transfer(ctx, client, req, meter, activity)
		return err
	})
	return result, err
}

func (s *Service) ChangeLocal(ctx context.Context, change files.Change) error {
	return files.ChangeLocal(ctx, change)
}

func (s *Service) ChangeRemote(ctx context.Context, id string, change files.Change) error {
	return s.withFileOperation(ctx, id, "", nil, func(ctx context.Context, client *sftp.Client, activity func()) error {
		return files.ChangeRemote(ctx, client, change, activity)
	})
}

func (s *Service) ReadRemoteText(ctx context.Context, id, dir, name string) (files.TextDocument, error) {
	return readRemote(ctx, s, id, 60*time.Second, func(ctx context.Context, client *sftp.Client) (files.TextDocument, error) {
		return files.ReadText(ctx, client, dir, name, func() {})
	})
}

func (s *Service) SaveRemoteText(ctx context.Context, id string, edit files.TextEdit) (string, error) {
	var revision string
	err := s.withFileOperation(ctx, id, "", nil, func(ctx context.Context, client *sftp.Client, activity func()) error {
		var err error
		revision, err = files.SaveText(ctx, client, edit, activity)
		return err
	})
	return revision, err
}

// Changes and transfers cannot mutate the same workspace concurrently.
func (s *Service) withFileOperation(ctx context.Context, id, task string, meter *files.Meter, run func(context.Context, *sftp.Client, func()) error) error {
	f, ok := s.get(id).(*fileSession)
	if !ok {
		return errFileClosed
	}
	f.mu.Lock()
	if f.closing || f.cancel != nil {
		f.mu.Unlock()
		return errors.New("SFTP 会话正忙或已关闭")
	}
	ctx, cancel := context.WithCancel(ctx)
	f.cancel = cancel
	f.task, f.meter = task, meter
	f.mu.Unlock()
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
	return run(ctx, f.client, func() { expiry.Reset(idle) })
}

func (s *Service) TransferProgress(id, task string) *files.Progress {
	f, ok := s.get(id).(*fileSession)
	if !ok {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.meter == nil || task != f.task {
		return nil
	}
	progress := f.meter.Snapshot()
	return &progress
}

func (s *Service) CancelTransfer(id, task string) {
	if f, ok := s.get(id).(*fileSession); ok {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.cancel != nil && f.meter != nil && f.task == task {
			f.cancel()
		}
	}
}

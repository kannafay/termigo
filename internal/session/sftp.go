package session

import (
	"context"
	"errors"
	"time"

	"github.com/kannafay/termigo/internal/files"
	"github.com/kannafay/termigo/internal/host"
	"github.com/pkg/sftp"
)

var (
	errFileLogin   = errors.New("请输入 SFTP 登录凭据")
	errFileClosed  = errors.New("SFTP 会话已关闭")
	errReadTimeout = errors.New("SFTP 读取超时，请重试")
)

type fileService struct {
	sessions           *connections
	localWatcher       *files.LocalFileWatcher
	onLocalFileChanged func(watchID, dir, name string)
}

func (s *fileService) closeWatcher() {
	if s.localWatcher != nil {
		s.localWatcher.Close()
	}
}

func (s *fileService) OpenSFTP(ctx context.Context, target host.Host, login Login) (OpenResult, error) {
	return s.sessions.open(ctx, &target, login, s.connectSFTP)
}

func (s *fileService) connectSFTP(ctx context.Context, h *host.Host, jumps []host.Host, login Login) (connection, error) {
	conn, err := s.sessions.dialRoute(ctx, *h, jumps, login)
	if err != nil {
		return nil, err
	}
	client, err := s.sessions.sshClient(ctx, conn, *h, login.Confirmed, s.sessions.authMethods(*h, login.Secret)...)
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
func (s *fileService) WaitSFTP(ctx context.Context, id string) error {
	f := s.sessions.file(id)
	if f == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.done:
		return nil
	}
}

func (s *fileService) LocalDirectory(ctx context.Context, name string) (files.Directory, error) {
	return files.Local(ctx, name)
}

func (s *fileService) RemoteDirectory(ctx context.Context, id, name string) (files.Directory, error) {
	return readRemote(ctx, s.sessions.file(id), 30*time.Second, func(ctx context.Context, client *sftp.Client) (files.Directory, error) {
		return files.Remote(ctx, client, name)
	})
}

func (s *fileService) Transfer(ctx context.Context, id string, req files.TransferRequest) (files.TransferResult, error) {
	var result files.TransferResult
	meter := &files.Meter{}
	f := s.sessions.file(id)
	err := f.withOperation(ctx, req.Task, meter, func(ctx context.Context, activity func()) error {
		var err error
		result, err = files.Transfer(ctx, f.client, req, meter, activity)
		return err
	})
	return result, err
}

func (s *fileService) ChangeLocal(ctx context.Context, change files.Change) error {
	return files.ChangeLocal(ctx, change)
}

func (s *fileService) ChangeRemote(ctx context.Context, id string, change files.Change) error {
	f := s.sessions.file(id)
	return f.withOperation(ctx, "", nil, func(ctx context.Context, activity func()) error {
		return files.ChangeRemote(ctx, f.client, change, activity)
	})
}

func (s *fileService) ReadLocalText(ctx context.Context, dir, name string) (files.TextDocument, error) {
	return files.ReadLocalText(ctx, dir, name)
}

func (s *fileService) ReadLocalPreview(ctx context.Context, dir, name string) (files.PreviewDocument, error) {
	return files.ReadLocalPreview(ctx, dir, name)
}

func (s *fileService) SaveLocalText(ctx context.Context, edit files.TextEdit) (string, error) {
	return files.SaveLocalText(ctx, edit)
}

func (s *fileService) WatchLocalFile(dir, name string) (string, error) {
	if s.localWatcher == nil {
		return "", nil
	}
	return s.localWatcher.Watch(dir, name, func(id string) {
		if fn := s.onLocalFileChanged; fn != nil {
			fn(id, dir, name)
		}
	})
}

func (s *fileService) UnwatchLocalFile(id string) {
	if s.localWatcher != nil {
		s.localWatcher.Unwatch(id)
	}
}

func (s *fileService) ReadRemoteText(ctx context.Context, id, dir, name string) (files.TextDocument, error) {
	return readRemote(ctx, s.sessions.file(id), 60*time.Second, func(ctx context.Context, client *sftp.Client) (files.TextDocument, error) {
		return files.ReadText(ctx, client, dir, name, func() {})
	})
}

func (s *fileService) ReadRemotePreview(ctx context.Context, id, dir, name string) (files.PreviewDocument, error) {
	return readRemote(ctx, s.sessions.file(id), 60*time.Second, func(ctx context.Context, client *sftp.Client) (files.PreviewDocument, error) {
		return files.ReadPreview(ctx, client, dir, name, func() {})
	})
}

func (s *fileService) SaveRemoteText(ctx context.Context, id string, edit files.TextEdit) (string, error) {
	var revision string
	f := s.sessions.file(id)
	err := f.withOperation(ctx, "", nil, func(ctx context.Context, activity func()) error {
		var err error
		revision, err = files.SaveText(ctx, f.client, edit, activity)
		return err
	})
	return revision, err
}

func (s *fileService) TransferProgress(id, task string) *files.Progress {
	f := s.sessions.file(id)
	if f == nil {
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

func (s *fileService) CancelTransfer(id, task string) {
	if f := s.sessions.file(id); f != nil {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.cancel != nil && f.meter != nil && f.task == task {
			f.cancel()
		}
	}
}

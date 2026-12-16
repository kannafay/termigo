package session

import (
	"context"
	"errors"
	"time"

	"github.com/kannafay/termigo/internal/files"
	"github.com/kannafay/termigo/internal/host"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var errFileLogin = errors.New("请输入 SFTP 登录凭据")

// A browser owns its SSH transport. It requires neither a shell nor a PTY
// and must never bind the port forwards configured for a terminal.
type fileSession struct {
	transport *ssh.Client
	client    *sftp.Client
	done      chan struct{}
}

func (f *fileSession) stop() { _ = f.transport.Close() }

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
	f := &fileSession{transport: client, client: browser, done: make(chan struct{})}
	go keepAlive(client, f.done, aliveInterval)
	go func() {
		_ = browser.Wait()
		close(f.done)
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
	f, ok := s.get(id).(*fileSession)
	if !ok {
		return files.Directory{}, errors.New("SFTP 会话已关闭")
	}
	// REALPATH and closing a directory handle can block beyond ReadDirContext.
	// Bound those calls too, without affecting other tabs or the SSH terminal.
	expiry := time.AfterFunc(30*time.Second, f.stop)
	defer expiry.Stop()
	return files.Remote(ctx, f.client, name)
}

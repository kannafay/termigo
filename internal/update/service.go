package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

const portableEnv = "TERMIGO_UPDATE_PORTABLE"

// The Wails swap helper relaunches without command-line flags. Propagate the
// active profile for this launch only, including an explicit --portable=false.
func TakePortable(fallback bool) bool {
	value := os.Getenv(portableEnv)
	os.Unsetenv(portableEnv)
	switch value {
	case "1":
		return true
	case "0":
		return false
	default:
		return fallback
	}
}

type Service struct {
	mu                      sync.Mutex
	engine                  *updater.Updater
	restarting              *atomic.Bool
	portable                bool
	pending                 *updater.Release
	ready, applying, closed bool
	ctx                     context.Context
	cancel                  context.CancelFunc
}

func New(engine *updater.Updater, current string, portable bool, restarting *atomic.Bool, transport ...http.RoundTripper) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{restarting: restarting, portable: portable, ctx: ctx, cancel: cancel}
	var rt http.RoundTripper
	if len(transport) > 0 {
		rt = transport[0]
	}
	if _, ok := version(current); ok {
		err := engine.Init(updater.Config{CurrentVersion: current, Providers: []updater.Provider{newProvider(rt)}})
		if err == nil {
			s.engine = engine
		}
	}
	return s
}

var errBusy = errors.New("更新操作不可用，请稍后再试")

// Serialize checks, downloads and handoff. The frontend never supplies a URL,
// a filesystem path or a digest. A failed check invalidates the previous offer.
func (s *Service) lock() bool {
	if !s.mu.TryLock() {
		return false
	}
	if s.engine == nil || s.closed || s.restarting.Load() {
		s.mu.Unlock()
		return false
	}
	return true
}

func (s *Service) Check(ctx context.Context) (string, error) {
	if !s.lock() {
		return "", errBusy
	}
	defer s.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	s.pending, s.ready = nil, false
	rel, err := s.engine.Check(ctx)
	if err != nil {
		return "", errors.New("无法检查更新，请检查网络或版本发布状态")
	}
	if rel == nil {
		return "", nil
	}
	s.pending = rel
	return rel.Version, nil
}

func (s *Service) Download(ctx context.Context, expected string) error {
	if !s.lock() {
		return errBusy
	}
	defer s.mu.Unlock()
	if s.pending == nil || s.pending.Version != expected {
		return errBusy
	}
	// A lost RPC response must not make a retry of the same release fail.
	if s.ready {
		if validBinary(s.engine.DownloadedPath(), s.pending) {
			return nil
		}
		s.discard()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	if err := s.engine.DownloadAndInstall(ctx); err != nil {
		return errors.New("下载或校验失败，请检查网络与程序目录写入权限")
	}
	if !validBinary(s.engine.DownloadedPath(), s.pending) {
		s.discard()
		return errors.New("更新包校验失败，已保留当前版本")
	}
	// Wails can finish staging after its last context-aware network read.
	if err := ctx.Err(); err != nil {
		s.discard()
		return err
	}
	s.ready = true
	return nil
}

// DownloadReady waits for the in-flight download to publish its result or
// finish cleanup. Cancelling a binding can hide a successful return from Vue.
func (s *Service) DownloadReady(expected string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && !s.applying && s.ready && s.pending.Version == expected
}

func binaryDigest(src io.Reader) []byte {
	sum := sha256.New()
	if n, err := io.Copy(sum, io.LimitReader(src, maxBinary+1)); err != nil || n > maxBinary {
		return nil
	}
	return sum.Sum(nil)
}

// Recheck the file on disk after a potentially long wait for confirmation.
func validBinary(path string, release *updater.Release) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != release.Artifact.Size {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	if sum := binaryDigest(file); sum == nil || !bytes.Equal(sum, release.Verification.Digest) {
		return false
	}
	build, err := buildinfo.Read(file)
	if err != nil || build.Path != "github.com/kannafay/termigo/cmd/termigo" {
		return false
	}
	var platform, arch string
	for _, setting := range build.Settings {
		switch setting.Key {
		case "GOOS":
			platform = setting.Value
		case "GOARCH":
			arch = setting.Value
		}
	}
	return platform == "windows" && arch == "amd64"
}

func (s *Service) Install(ctx context.Context, expected string) error {
	if !s.lock() {
		return errBusy
	}
	if !s.ready || s.pending.Version != expected || !s.restarting.CompareAndSwap(false, true) {
		s.mu.Unlock()
		return errBusy
	}
	if !validBinary(s.engine.DownloadedPath(), s.pending) {
		s.discard()
		s.restarting.Store(false)
		s.mu.Unlock()
		return errors.New("更新包校验失败，已保留当前版本")
	}
	staged, release := s.engine.DownloadedPath(), s.pending
	s.applying = true
	s.mu.Unlock()
	mode := "0"
	if s.portable {
		mode = "1"
	}
	if err := os.Setenv(portableEnv, mode); err != nil {
		return s.restartFailed()
	}
	defer os.Unsetenv(portableEnv)
	// Restart asks Wails to quit only after its replacement helper is ready.
	recordSwap(staged, release)
	defer os.Unsetenv(swapEnv)
	if err := s.engine.Restart(ctx); err != nil {
		return s.restartFailed()
	}
	return nil
}

func (s *Service) restartFailed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applying = false
	s.discard()
	s.restarting.Store(false)
	return errors.New("无法启动更新程序，请重试")
}

func (s *Service) discard() {
	s.ready = false
	file := s.engine.DownloadedPath()
	if file != "" && strings.HasPrefix(filepath.Base(filepath.Dir(file)), "wails-update-") {
		// Remove just our verified file and the now-empty staging directory.
		_ = os.Remove(file)
		_ = os.Remove(filepath.Dir(file))
	}
}

func (s *Service) ServiceShutdown() error {
	s.cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.engine != nil && !s.applying {
		s.discard()
	}
	return nil
}

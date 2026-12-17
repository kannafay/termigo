//go:build integration

package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the real Wails staging and Termigo binary checks with no network
// access, helper process or changes to the running application.
func updateFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range map[string]string{
		"go.mod":  "module github.com/kannafay/termigo/cmd/termigo\n\ngo 1.26\n",
		"main.go": "package main\nfunc main() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", "-o", "fixture.exe", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOARCH=amd64", "CGO_ENABLED=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v: %s", err, output)
	}
	data, err := os.ReadFile(filepath.Join(dir, "fixture.exe"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCancelAtStagingAndRetry(t *testing.T) {
	binary := updateFixture(t)
	info := fmt.Sprintf(release, sha256.Sum256([]byte(binary)))
	info = strings.ReplaceAll(info, `"size":3`, fmt.Sprintf(`"size":%d`, len(binary)))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	downloads := 0
	s := testService(t, testHost{onStaged: cancel}, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == latestURL {
			return response(info), nil
		}
		downloads++
		return response(binary), nil
	})
	version, err := s.Check(t.Context())
	if err != nil || version == "" {
		t.Fatal(version, err)
	}
	// Wails staged the bytes, but Termigo has not yet published readiness.
	if err := s.Download(ctx, version); !errors.Is(err, context.Canceled) || s.DownloadReady(version) {
		t.Fatalf("cancelled download became installable: %v", err)
	}
	if _, err := os.Stat(s.engine.DownloadedPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled payload was not removed: %v", err)
	}
	if err := s.Download(t.Context(), version); err != nil || !s.DownloadReady(version) {
		t.Fatalf("retry did not stage the release: %v", err)
	}
	// A cancellation after publication can lose the successful RPC response.
	if s.DownloadReady("9.9.9") || s.Download(t.Context(), "9.9.9") == nil {
		t.Fatal("another version reused the staged update")
	}
	if err := s.Download(t.Context(), version); err != nil || downloads != 2 {
		t.Fatalf("duplicate request: downloads=%d err=%v", downloads, err)
	}
	if err := os.WriteFile(s.engine.DownloadedPath(), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Download(t.Context(), version); err != nil || downloads != 3 || !s.DownloadReady(version) {
		t.Fatalf("invalid staging was reused: downloads=%d err=%v", downloads, err)
	}
	// A file can change again while the user is reviewing the restart prompt.
	if err := os.WriteFile(s.engine.DownloadedPath(), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Install(t.Context(), version); err == nil || s.restarting.Load() || s.DownloadReady(version) {
		t.Fatal("failed installation did not restore a retryable state")
	}
	if err := s.Download(t.Context(), version); err != nil || downloads != 4 || !s.DownloadReady(version) {
		t.Fatalf("retry after install validation failed: downloads=%d err=%v", downloads, err)
	}
}

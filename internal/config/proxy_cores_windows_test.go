package config

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCoreVersionComparisonAndAssetMatching(t *testing.T) {
	if compareCoreVersions("v26.4.0", "v26.3.27") <= 0 {
		t.Fatal("expected v26.4.0 > v26.3.27")
	}
	if compareCoreVersions("v26.3.27", "26.3.27") != 0 {
		t.Fatal("expected v26.3.27 == 26.3.27")
	}
	if compareCoreVersions("v26.4.0", "v26.4.0-rc1") <= 0 {
		t.Fatal("expected stable > prerelease")
	}
	if compareCoreVersions("v1.19.37", "v1.19.36") <= 0 {
		t.Fatal("expected v1.19.37 > v1.19.36")
	}
	for _, bad := range []string{"", "..", "../evil", `a\b`, "a/b", "v1 2"} {
		if validCoreVersion(bad) {
			t.Errorf("accepted invalid core version %q", bad)
		}
	}

	xrayAsset, xrayDgst := pickWindowsCoreAsset(ProxyCoreXray, "amd64", []githubAssetDTO{
		{Name: "Xray-linux-64.zip", BrowserDownloadURL: "https://github.com/a"},
		{Name: "Xray-windows-64.zip", BrowserDownloadURL: "https://github.com/b"},
		{Name: "Xray-windows-64.zip.dgst", BrowserDownloadURL: "https://github.com/c"},
	})
	if xrayAsset == nil || xrayAsset.Name != "Xray-windows-64.zip" || xrayDgst == nil || xrayDgst.Name != "Xray-windows-64.zip.dgst" {
		t.Fatalf("unexpected xray asset selection: %+v %+v", xrayAsset, xrayDgst)
	}

	mihomoAsset, _ := pickWindowsCoreAsset(ProxyCoreMihomo, "amd64", []githubAssetDTO{
		{Name: "mihomo-windows-amd64-v1.19.37.zip"},
		{Name: "mihomo-windows-amd64-compatible-v1.19.37.zip"},
		{Name: "mihomo-windows-amd64-v3-v1.19.37.zip"},
	})
	if mihomoAsset == nil || mihomoAsset.Name != "mihomo-windows-amd64-compatible-v1.19.37.zip" {
		t.Fatalf("expected compatible amd64 mihomo build, got %+v", mihomoAsset)
	}
}

func makeTestZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCoreCheckInstallSelectRollbackAndSecurity(t *testing.T) {
	goodZip := makeTestZip(t, map[string][]byte{
		"xray.exe": []byte("MZ-stub-xray-binary"),
	})
	goodSum := sha256.Sum256(goodZip)
	goodHex := hex.EncodeToString(goodSum[:])

	badZip := makeTestZip(t, map[string][]byte{
		"../../xray.exe": []byte("MZ-zip-slip"),
	})
	badSum := sha256.Sum256(badZip)
	badHex := hex.EncodeToString(badSum[:])

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/XTLS/Xray-core/releases":
			_ = json.NewEncoder(w).Encode([]githubReleaseDTO{
				{
					TagName:     "v99.2.0-rc1",
					Prerelease:  true,
					PublishedAt: "2026-12-27T00:00:00Z",
					Assets: []githubAssetDTO{
						{Name: "Xray-windows-64.zip", Size: int64(len(goodZip)), Digest: "sha256:" + goodHex, BrowserDownloadURL: srvURL + "/dl/good.zip"},
					},
				},
				{
					TagName:     "v99.1.0",
					Prerelease:  false,
					PublishedAt: "2026-12-26T00:00:00Z",
					Assets: []githubAssetDTO{
						{Name: "Xray-windows-64.zip", Size: int64(len(goodZip)), Digest: "sha256:" + goodHex, BrowserDownloadURL: srvURL + "/dl/good.zip"},
					},
				},
				{
					TagName:     "v99.0.1",
					Prerelease:  false,
					PublishedAt: "2026-12-25T00:00:00Z",
					Assets: []githubAssetDTO{
						{Name: "Xray-windows-64.zip", Size: int64(len(goodZip)), Digest: "sha256:" + hex.EncodeToString(bytes.Repeat([]byte{0x00}, 32)), BrowserDownloadURL: srvURL + "/dl/good.zip"},
					},
				},
				{
					TagName:     "v99.0.2",
					Prerelease:  false,
					PublishedAt: "2026-12-24T00:00:00Z",
					Assets: []githubAssetDTO{
						{Name: "Xray-windows-64.zip", Size: int64(len(badZip)), Digest: "sha256:" + badHex, BrowserDownloadURL: srvURL + "/dl/bad.zip"},
					},
				},
			})
		case "/dl/good.zip":
			_, _ = w.Write(goodZip)
		case "/dl/bad.zip":
			_, _ = w.Write(badZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	origVerify := verifyCoreBinary
	verifyCoreBinary = func(ctx context.Context, coreName, exePath string) error {
		info, err := os.Stat(exePath)
		if err != nil || info.Size() == 0 {
			return os.ErrNotExist
		}
		return nil
	}
	defer func() { verifyCoreBinary = origVerify }()

	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	svc.coreAPIBaseOverride = srv.URL
	defer svc.ShutdownProxyNodes()

	// 1) Initial built-in state.
	initial, err := svc.GetProxyCores()
	if err != nil || !initial.Xray.UsingBuiltin || initial.Xray.BuiltinVersion == "" || !initial.Mihomo.UsingBuiltin || initial.Mihomo.BuiltinVersion == "" {
		t.Fatalf("unexpected initial core state: %+v %v", initial, err)
	}

	// 2) Check stable updates (skips prerelease v99.2.0-rc1).
	checked, err := svc.CheckProxyCoreUpdates(context.Background(), ProxyCoreXray, false)
	if err != nil {
		t.Fatalf("CheckProxyCoreUpdates: %v", err)
	}
	if !checked.Xray.HasUpdate || checked.Xray.LatestVersion != "v99.1.0" || len(checked.Xray.Releases) != 3 {
		t.Fatalf("unexpected check state: %+v", checked.Xray)
	}

	// 3) SHA-256 mismatch is rejected.
	if _, err := svc.InstallProxyCoreVersion(context.Background(), ProxyCoreXray, "v99.0.1", true); err == nil {
		t.Fatal("expected SHA-256 mismatch to fail installation")
	}

	// 4) Zip-slip entry is rejected.
	if _, err := svc.InstallProxyCoreVersion(context.Background(), ProxyCoreXray, "v99.0.2", true); err == nil {
		t.Fatal("expected zip-slip archive to fail installation")
	}

	// 5) Valid install extracts binary and activates v99.1.0.
	installed, err := svc.InstallProxyCoreVersion(context.Background(), ProxyCoreXray, "v99.1.0", true)
	if err != nil {
		t.Fatalf("InstallProxyCoreVersion: %v", err)
	}
	if installed.Xray.UsingBuiltin || installed.Xray.ActiveVersion != "v99.1.0" || len(installed.Xray.InstalledVersions) != 1 {
		t.Fatalf("unexpected post-install state: %+v", installed.Xray)
	}
	exePath := filepath.Join(dir, "cores", "xray", "v99.1.0", "xray.exe")
	if _, err := os.Stat(exePath); err != nil {
		t.Fatalf("expected installed binary at %s: %v", exePath, err)
	}

	// 6) Rollback to built-in preserves installed version on disk.
	rolledBack, err := svc.SelectProxyCoreVersion(ProxyCoreXray, "")
	if err != nil || !rolledBack.Xray.UsingBuiltin || len(rolledBack.Xray.InstalledVersions) != 1 {
		t.Fatalf("unexpected rollback state: %+v %v", rolledBack.Xray, err)
	}

	// 7) Deleting installed version removes files cleanly.
	deleted, err := svc.DeleteProxyCoreVersion(ProxyCoreXray, "v99.1.0")
	if err != nil || len(deleted.Xray.InstalledVersions) != 0 {
		t.Fatalf("unexpected post-delete state: %+v %v", deleted.Xray, err)
	}
	if _, err := os.Stat(exePath); !os.IsNotExist(err) {
		t.Fatalf("expected binary deleted, got %v", err)
	}
}

func TestPickWindowsCoreAssetAndSemverLatest(t *testing.T) {
	assets := []githubAssetDTO{
		{Name: "mihomo-windows-amd64-v1-go120-v1.19.0.zip", BrowserDownloadURL: "https://github.com/MetaCubeX/mihomo/releases/download/v1.19.0/legacy.zip"},
		{Name: "mihomo-windows-amd64-v1-v1.19.0.zip", BrowserDownloadURL: "https://github.com/MetaCubeX/mihomo/releases/download/v1.19.0/v1.zip"},
	}
	picked, _ := pickWindowsCoreAsset(ProxyCoreMihomo, "amd64", assets)
	if picked == nil || picked.Name != "mihomo-windows-amd64-v1-v1.19.0.zip" {
		t.Fatalf("expected non-legacy amd64-v1 asset, got %+v", picked)
	}

	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	svc.proxyCoresMu.Lock()
	svc.proxyCoreReleases = map[string][]cachedCoreRelease{
		ProxyCoreXray: {
			{ProxyCoreRelease: ProxyCoreRelease{Version: "v1.8.0"}},
			{ProxyCoreRelease: ProxyCoreRelease{Version: "v99.5.0"}},
			{ProxyCoreRelease: ProxyCoreRelease{Version: "v99.2.0"}},
		},
	}
	svc.proxyCoresMu.Unlock()

	state := svc.buildCoreState(ProxyCoreXray)
	if state.LatestVersion != "v99.5.0" || !state.HasUpdate {
		t.Fatalf("expected highest semver latest v99.5.0, got %+v", state)
	}
}

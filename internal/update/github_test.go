package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func response(text string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(text)), ContentLength: -1}
}

const release = `{"tag_name":"v0.10.0","assets":[
  {"name":"Termigo-0.10.0-windows-amd64-setup.exe","size":3,"state":"uploaded"},
  {"name":"Termigo-0.10.0-windows-amd64-update.exe","state":"uploaded","size":3,"digest":"sha256:%x","browser_download_url":"http://example.invalid"}
]}`

func TestCheck(t *testing.T) {
	info := fmt.Sprintf(release, sha256.Sum256([]byte("abc")))
	for _, tc := range []struct {
		name, current, body string
		available, fail     bool
	}{
		{"numeric", "0.9.9", info, true, false},
		{"equal", "0.10.0", info, false, false},
		{"older", "1.0.0", info, false, false},
		{"preview", "0.1.0", `{"prerelease":true}`, false, false},
		{"draft", "0.1.0", `{"draft":true}`, false, false},
		{"bad tag", "0.1.0", `{"tag_name":"v2.0.0/../main"}`, false, true},
		{"bad version", "0.1.0", `{"tag_name":"70000.1.9"}`, false, true},
		{"wrong package", "0.1.0", strings.Replace(info, "-update", "-portable", 1), false, true},
		{"wrong hash", "0.1.0", strings.Replace(info, "sha256:", "", 1), false, true},
		{"oversized", "0.1.0", strings.ReplaceAll(info, `"size":3`, `"size":999999999`), false, true},
		{"bad json", "0.1.0", "{", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newProvider()
			g.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != latestURL {
					t.Fatal(r.URL)
				}
				return response(tc.body), nil
			})
			r, err := g.Check(t.Context(), updater.CheckRequest{CurrentVersion: tc.current, Platform: "windows", Arch: "amd64"})
			if (err != nil) != tc.fail || (r != nil) != tc.available {
				t.Fatalf("release=%v err=%v", r, err)
			}
			if r != nil && (r.Version != "0.10.0" || r.Verification == nil || len(r.Verification.Digest) != sha256.Size) {
				t.Fatal(r)
			}
		})
	}
}

func TestLatestNotFound(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		list   string
		fail   bool
	}{
		{"before first release", 200, "[]", false},
		{"preview only", 200, `[{"prerelease":true}]`, false},
		{"inaccessible repository", 404, "[]", true},
		{"rate limit", 403, "[]", true},
		{"invalid response", 200, "null", true},
		{"inconsistent stable release", 200, `[{"tag_name":"v1.0.0"}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testService(t, testHost{}, func(r *http.Request) (*http.Response, error) {
				switch r.URL.String() {
				case latestURL:
					resp := response("not found")
					resp.StatusCode = http.StatusNotFound
					return resp, nil
				case "https://api.github.com/repos/kannafay/termigo/releases?per_page=1":
					resp := response(tc.list)
					resp.StatusCode = tc.status
					return resp, nil
				default:
					t.Fatal(r.URL)
					return nil, nil
				}
			})
			if v, err := s.Check(t.Context()); (err != nil) != tc.fail || v != "" {
				t.Fatalf("version=%q err=%v", v, err)
			}
		})
	}
}

func TestDownload(t *testing.T) {
	g := newProvider()
	var payload string
	g.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == latestURL {
			return response(fmt.Sprintf(release, sha256.Sum256([]byte("abc")))), nil
		}
		if r.URL.String() != "https://github.com/kannafay/termigo/releases/download/v0.10.0/Termigo-0.10.0-windows-amd64-update.exe" {
			t.Fatal(r.URL)
		}
		return response(payload), nil
	})
	r, err := g.Check(t.Context(), updater.CheckRequest{CurrentVersion: "0.1.0", Platform: "windows", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	for _, payload = range []string{"abc", "ab", "abcd"} {
		var dst bytes.Buffer
		var got int64
		err := g.Download(t.Context(), r, &dst, func(n, total int64) { got = n })
		if (err == nil) != (payload == "abc") || (err == nil && (dst.String() != payload || got != 3)) {
			t.Fatal(payload, err)
		}
	}
	for _, u := range []string{"http://github.com", "https://github.com.example.invalid", "https://foo@github.com", "https://github.com:8443"} {
		target, _ := url.Parse(u)
		if allowRedirect(&http.Request{URL: target}, nil) == nil {
			t.Fatal(u)
		}
	}
}

type testHost struct {
	updater.Host
	onStaged func()
}

func (h testHost) Emit(event string, _ ...any) bool {
	if event == updater.EventUpdateReady && h.onStaged != nil {
		h.onStaged()
	}
	return true
}

func (testHost) Quit() { panic("unexpected quit") }

func testService(t *testing.T, h testHost, request transport) *Service {
	t.Helper()
	engine := updater.New(h)
	p := newProvider()
	p.client.Transport = request
	if err := engine.Init(updater.Config{CurrentVersion: "0.1.0", Providers: []updater.Provider{p}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	s := &Service{engine: engine, restarting: &atomic.Bool{}, ctx: ctx, cancel: cancel}
	t.Cleanup(func() { _ = s.ServiceShutdown() })
	return s
}

func TestRefuseUnverifiedOrUnrequestedInstall(t *testing.T) {
	fail := false
	s := testService(t, testHost{}, func(req *http.Request) (*http.Response, error) {
		if fail {
			return nil, errors.New("offline")
		}
		if req.URL.String() == latestURL {
			return response(fmt.Sprintf(release, sha256.Sum256([]byte("abc")))), nil
		}
		return response("xyz"), nil
	})
	ctx := t.Context()
	if err := s.Install(ctx, "0.10.0"); err == nil {
		t.Fatal("installed without download")
	}
	if _, err := s.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Download(ctx, "0.11.0"); err == nil {
		t.Fatal("accepted unexpected offer")
	}
	if err := s.Download(ctx, "0.10.0"); err == nil || s.engine.DownloadedPath() != "" {
		t.Fatal("staged corrupt artifact")
	}
	if err := s.Install(ctx, "0.10.0"); err == nil {
		t.Fatal("installed failed download")
	}
	fail = true
	if _, err := s.Check(ctx); err == nil || s.pending != nil {
		t.Fatal("stale offer")
	}
	dev := New(nil, "dev", false, &atomic.Bool{})
	defer dev.ServiceShutdown()
	if _, err := dev.Check(ctx); err == nil {
		t.Fatal("dev build reached updater")
	}
}

func TestPortableIsOneShot(t *testing.T) {
	t.Setenv(portableEnv, "1")
	if !TakePortable(false) || TakePortable(false) {
		t.Fatal("portable handoff should be consumed once")
	}
	t.Setenv(portableEnv, "0")
	if TakePortable(true) || !TakePortable(true) {
		t.Fatal("standard handoff should be consumed once")
	}
}

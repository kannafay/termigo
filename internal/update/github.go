// Package update delivers the same desktop binary to installed and portable copies.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

const (
	repository  = "kannafay/termigo"
	releasesURL = "https://api.github.com/repos/" + repository + "/releases"
	latestURL   = releasesURL + "/latest"
	maxBinary   = 128 << 20
)

var stable = regexp.MustCompile("^(0|[1-9][0-9]{0,4})[.](0|[1-9][0-9]{0,4})[.](0|[1-9][0-9]{0,4})$")
var errNotFound = errors.New("GitHub release not found")

// ProductVersion consists of three 16-bit Windows version components.
func version(s string) ([]uint16, bool) {
	parts := stable.FindStringSubmatch(s)
	if parts == nil {
		return nil, false
	}
	var result []uint16
	for _, part := range parts[1:] {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return nil, false
		}
		result = append(result, uint16(n))
	}
	return result, true
}

type github struct{ client *http.Client }

func updateFilename(version string) string {
	return "Termigo-" + version + "-windows-amd64-update.exe"
}

func newProvider(transport ...http.RoundTripper) *github {
	var rt http.RoundTripper
	if len(transport) > 0 {
		rt = transport[0]
	}
	return &github{client: &http.Client{Timeout: 5 * time.Minute, Transport: rt, CheckRedirect: allowRedirect}}
}

func allowRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme == "https" && req.URL.User == nil && len(via) < 5 {
		switch req.URL.Host {
		case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
	}
	return errors.New("unexpected release redirect")
}

func (*github) Name() string { return "github" }

func (g *github) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Termigo-Updater")
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, errNotFound
		}
		return nil, fmt.Errorf("GitHub status %d", resp.StatusCode)
	}
	return resp, nil
}

func (g *github) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	current, ok := version(req.CurrentVersion)
	if !ok || req.Platform != "windows" || req.Arch != "amd64" {
		return nil, errors.New("unsupported build")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	body, err := g.metadata(ctx, latestURL)
	if errors.Is(err, errNotFound) {
		// GitHub returns 404 both before the first stable release and when
		// the repository is inaccessible. Confirm the public list first.
		list, listErr := g.metadata(ctx, releasesURL+"?per_page=1")
		var items []struct{ Prerelease bool }
		if listErr == nil && json.Unmarshal(list, &items) == nil && items != nil &&
			(len(items) == 0 || items[0].Prerelease) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}
	var data struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct {
			Name, State, Digest string
			Size                int64
		}
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}
	if data.Draft || data.Prerelease {
		return nil, nil
	}
	next := strings.TrimPrefix(data.Tag, "v")
	parts, ok := version(next)
	if !ok {
		return nil, errors.New("invalid release version")
	}
	if slices.Compare(parts, current) <= 0 {
		return nil, nil
	}
	name := updateFilename(next)
	for _, a := range data.Assets {
		if a.Name != name || a.State != "uploaded" {
			continue
		}
		raw, found := strings.CutPrefix(a.Digest, "sha256:")
		sum, err := hex.DecodeString(raw)
		if !found || err != nil || len(sum) != sha256.Size || a.Size <= 0 || a.Size > maxBinary {
			return nil, errors.New("invalid update digest or size")
		}
		// Never take a download URL, installer path or launch flags from the WebView.
		return &updater.Release{
			Version: next, Channel: "stable",
			Artifact:     updater.Artifact{Filename: name, Size: a.Size, Platform: req.Platform, Arch: req.Arch},
			Verification: &updater.Verification{DigestAlgo: "sha256", Digest: sum},
			Metadata:     map[string]any{"tag": data.Tag},
		}, nil
	}
	return nil, errors.New("missing Windows update asset")
}

func (g *github) metadata(ctx context.Context, url string) ([]byte, error) {
	resp, err := g.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const limit = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, errors.New("invalid release response")
	}
	return body, nil
}

func (g *github) Download(ctx context.Context, release *updater.Release, dst io.Writer, progress func(int64, int64)) error {
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repository, release.Metadata["tag"], release.Artifact.Filename)
	resp, err := g.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	size := release.Artifact.Size
	if resp.ContentLength >= 0 && resp.ContentLength != size {
		return errors.New("unexpected update size")
	}
	// Wails hashes the stream before staging. Bound chunked responses too.
	src := io.LimitReader(resp.Body, size+1)
	var written int64
	for {
		n, err := io.CopyN(dst, src, 128<<10)
		written += n
		progress(written, size)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	if written != size {
		return errors.New("incomplete or oversized update")
	}
	return nil
}

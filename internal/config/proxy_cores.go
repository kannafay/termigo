package config

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kannafay/termigo/internal/storage"
	xraycore "github.com/xtls/xray-core/core"
	"golang.org/x/sys/windows"
)

const (
	xrayGitHubRepo       = "XTLS/Xray-core"
	mihomoGitHubRepo     = "MetaCubeX/mihomo"
	maxCoreArchiveBytes  = 150 << 20 // 150 MiB
	maxCoreBinaryBytes   = 150 << 20 // 150 MiB
	coreReleasesPerPage  = 15
	coreDownloadTimeout  = 120 * time.Second
	coreCheckHTTPTimeout = 20 * time.Second
)

// ProxyCoreRelease describes one downloadable GitHub release for Xray-core or mihomo.
type ProxyCoreRelease struct {
	Version     string `json:"version"`
	Prerelease  bool   `json:"prerelease,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	AssetName   string `json:"assetName,omitempty"`
	AssetSize   int64  `json:"assetSize,omitempty"`
	Installed   bool   `json:"installed,omitempty"`
}

// ProxyCoreState reports the active, built-in, installed, and available versions of one proxy core.
type ProxyCoreState struct {
	Core              string             `json:"core"`
	DisplayName       string             `json:"displayName"`
	Repo              string             `json:"repo"`
	BuiltinVersion    string             `json:"builtinVersion"`
	SelectedVersion   string             `json:"selectedVersion"` // "" = builtin
	ActiveVersion     string             `json:"activeVersion"`
	UsingBuiltin      bool               `json:"usingBuiltin"`
	InstalledVersions []string           `json:"installedVersions"`
	Releases          []ProxyCoreRelease `json:"releases,omitempty"`
	LatestVersion     string             `json:"latestVersion,omitempty"`
	HasUpdate         bool               `json:"hasUpdate,omitempty"`
}

// ProxyCoresSnapshot bundles state for both embedded/managed proxy cores.
type ProxyCoresSnapshot struct {
	Xray   ProxyCoreState `json:"xray"`
	Mihomo ProxyCoreState `json:"mihomo"`
}

type cachedCoreRelease struct {
	ProxyCoreRelease
	DownloadURL string
	DigestURL   string
	SHA256      string
}

type githubReleaseDTO struct {
	TagName     string           `json:"tag_name"`
	Prerelease  bool             `json:"prerelease"`
	Draft       bool             `json:"draft"`
	PublishedAt string           `json:"published_at"`
	Assets      []githubAssetDTO `json:"assets"`
}

type githubAssetDTO struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

var (
	coreVersionPattern = regexp.MustCompile(`^[vV]?[0-9A-Za-z][0-9A-Za-z._-]{0,63}$`)
	sha256HexPattern   = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b`)
)

func validCoreVersion(version string) bool {
	v := strings.TrimSpace(version)
	if v == "" || strings.Contains(v, "..") || strings.ContainsAny(v, `/\`) {
		return false
	}
	return coreVersionPattern.MatchString(v)
}

func normalizeVersionTag(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		return "v" + v
	}
	return "v" + v[1:]
}

func builtinCoreVersion(coreName string) string {
	switch coreName {
	case ProxyCoreXray:
		if v := strings.TrimSpace(xraycore.Version()); v != "" {
			return normalizeVersionTag(v)
		}
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, dep := range info.Deps {
				if dep.Path == "github.com/xtls/xray-core" && dep.Version != "" {
					return normalizeVersionTag(strings.TrimPrefix(dep.Version, "v1."))
				}
			}
		}
		return "v26.12.22"
	case ProxyCoreMihomo:
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, dep := range info.Deps {
				if dep.Path == "github.com/metacubex/mihomo" && dep.Version != "" {
					return normalizeVersionTag(dep.Version)
				}
			}
		}
		return "v1.19.36"
	default:
		return ""
	}
}

func coreRepo(coreName string) (displayName, repo, exeName string, ok bool) {
	switch coreName {
	case ProxyCoreXray:
		return "Xray-core", xrayGitHubRepo, "xray.exe", true
	case ProxyCoreMihomo:
		return "mihomo", mihomoGitHubRepo, "mihomo.exe", true
	default:
		return "", "", "", false
	}
}

func (s *Service) coresDir(coreName string) string {
	return filepath.Join(s.profile.Directory, "cores", coreName)
}

func (s *Service) coreBinaryPath(coreName, version string) (string, bool) {
	_, _, exeName, ok := coreRepo(coreName)
	if !ok || !validCoreVersion(version) {
		return "", false
	}
	base := s.coresDir(coreName)
	full := filepath.Join(base, version, exeName)
	rel, err := filepath.Rel(base, full)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", false
	}
	return full, true
}

func (s *Service) listInstalledCoreVersions(coreName string) []string {
	entries, err := os.ReadDir(s.coresDir(coreName))
	if err != nil {
		return []string{}
	}
	versions := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		ver := entry.Name()
		if !validCoreVersion(ver) {
			continue
		}
		exePath, ok := s.coreBinaryPath(coreName, ver)
		if !ok {
			continue
		}
		if info, statErr := os.Stat(exePath); statErr == nil && !info.IsDir() && info.Size() > 0 {
			versions = append(versions, ver)
		}
	}
	slices.SortFunc(versions, func(a, b string) int {
		return compareCoreVersions(b, a) // descending (newest first)
	})
	return versions
}

func (s *Service) selectedCoreVersion(coreName string) (version, exePath string) {
	s.proxyMu.Lock()
	item, err := s.loadProxyLocked()
	s.proxyMu.Unlock()
	if err != nil {
		return "", ""
	}
	var selected string
	switch coreName {
	case ProxyCoreXray:
		selected = item.XrayVersion
	case ProxyCoreMihomo:
		selected = item.MihomoVersion
	default:
		return "", ""
	}
	if selected == "" {
		return "", ""
	}
	path, ok := s.coreBinaryPath(coreName, selected)
	if !ok {
		return "", ""
	}
	if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() && info.Size() > 0 {
		return selected, path
	}
	return "", ""
}

func (s *Service) buildCoreState(coreName string) ProxyCoreState {
	displayName, repo, _, _ := coreRepo(coreName)
	builtin := builtinCoreVersion(coreName)
	installed := s.listInstalledCoreVersions(coreName)
	installedSet := make(map[string]struct{}, len(installed))
	for _, v := range installed {
		installedSet[v] = struct{}{}
	}

	selected, _ := s.selectedCoreVersion(coreName)
	active := builtin
	usingBuiltin := true
	if selected != "" {
		active = selected
		usingBuiltin = false
	}

	s.proxyCoresMu.Lock()
	cached := append([]cachedCoreRelease(nil), s.proxyCoreReleases[coreName]...)
	s.proxyCoresMu.Unlock()

	releases := make([]ProxyCoreRelease, 0, len(cached))
	var latest string
	for _, rel := range cached {
		item := rel.ProxyCoreRelease
		_, item.Installed = installedSet[item.Version]
		releases = append(releases, item)
		if latest == "" || compareCoreVersions(item.Version, latest) > 0 {
			latest = item.Version
		}
	}
	hasUpdate := latest != "" && compareCoreVersions(latest, active) > 0

	return ProxyCoreState{
		Core:              coreName,
		DisplayName:       displayName,
		Repo:              repo,
		BuiltinVersion:    builtin,
		SelectedVersion:   selected,
		ActiveVersion:     active,
		UsingBuiltin:      usingBuiltin,
		InstalledVersions: installed,
		Releases:          releases,
		LatestVersion:     latest,
		HasUpdate:         hasUpdate,
	}
}

// GetProxyCores returns built-in, selected, installed, and cached remote release metadata for Xray and mihomo.
func (s *Service) GetProxyCores() (ProxyCoresSnapshot, error) {
	return ProxyCoresSnapshot{
		Xray:   s.buildCoreState(ProxyCoreXray),
		Mihomo: s.buildCoreState(ProxyCoreMihomo),
	}, nil
}

// CheckProxyCoreUpdates fetches recent releases from GitHub for one or both proxy cores.
func (s *Service) CheckProxyCoreUpdates(ctx context.Context, coreName string, includePrerelease bool) (ProxyCoresSnapshot, error) {
	coreName = strings.ToLower(strings.TrimSpace(coreName))
	var targets []string
	switch coreName {
	case "", "all":
		targets = []string{ProxyCoreXray, ProxyCoreMihomo}
	case ProxyCoreXray, ProxyCoreMihomo:
		targets = []string{coreName}
	default:
		return ProxyCoresSnapshot{}, errors.New("不支持的代理内核")
	}

	var wg sync.WaitGroup
	errs := make([]error, len(targets))
	for i, target := range targets {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			releases, err := s.fetchCoreReleases(ctx, name, includePrerelease)
			if err != nil {
				errs[idx] = err
				return
			}
			s.proxyCoresMu.Lock()
			if s.proxyCoreReleases == nil {
				s.proxyCoreReleases = make(map[string][]cachedCoreRelease)
			}
			s.proxyCoreReleases[name] = releases
			s.proxyCoresMu.Unlock()
		}(i, target)
	}
	wg.Wait()

	snap, _ := s.GetProxyCores()
	if err := firstError(errs...); err != nil {
		return snap, err
	}
	return snap, nil
}

// InstallProxyCoreVersion downloads, verifies, extracts, and installs a GitHub release of Xray or mihomo.
func (s *Service) InstallProxyCoreVersion(ctx context.Context, coreName, version string, activate bool) (ProxyCoresSnapshot, error) {
	coreName = strings.ToLower(strings.TrimSpace(coreName))
	version = strings.TrimSpace(version)
	_, _, _, ok := coreRepo(coreName)
	if !ok {
		return ProxyCoresSnapshot{}, errors.New("不支持的代理内核")
	}
	if !validCoreVersion(version) {
		return ProxyCoresSnapshot{}, errors.New("无效的内核版本号")
	}

	exeDest, ok := s.coreBinaryPath(coreName, version)
	if !ok {
		return ProxyCoresSnapshot{}, errors.New("无效的内核版本号")
	}

	// Serialize core installations so concurrent UI actions cannot race on staging files.
	s.proxyCoreInstallMu.Lock()
	// If already installed on disk, skip download and activate if requested.
	if info, err := os.Stat(exeDest); err != nil || info.IsDir() || info.Size() == 0 {
		rel, found := s.lookupCachedRelease(coreName, version)
		if !found {
			fetched, fetchErr := s.fetchCoreReleaseByTag(ctx, coreName, version)
			if fetchErr != nil {
				s.proxyCoreInstallMu.Unlock()
				snap, _ := s.GetProxyCores()
				return snap, fetchErr
			}
			rel = fetched
		}
		if err := s.downloadAndInstallCore(ctx, coreName, rel, exeDest); err != nil {
			s.proxyCoreInstallMu.Unlock()
			snap, _ := s.GetProxyCores()
			return snap, err
		}
	}
	s.proxyCoreInstallMu.Unlock()

	if activate {
		return s.SelectProxyCoreVersion(coreName, version)
	}
	return s.GetProxyCores()
}

// SelectProxyCoreVersion switches a core to "builtin" (or "") or an installed external version.
func (s *Service) SelectProxyCoreVersion(coreName, version string) (ProxyCoresSnapshot, error) {
	coreName = strings.ToLower(strings.TrimSpace(coreName))
	version = strings.TrimSpace(version)
	if coreName != ProxyCoreXray && coreName != ProxyCoreMihomo {
		return ProxyCoresSnapshot{}, errors.New("不支持的代理内核")
	}
	if strings.EqualFold(version, "builtin") {
		version = ""
	}
	if version != "" {
		exePath, ok := s.coreBinaryPath(coreName, version)
		if !ok {
			return ProxyCoresSnapshot{}, errors.New("无效的内核版本号")
		}
		if info, err := os.Stat(exePath); err != nil || info.IsDir() || info.Size() == 0 {
			return ProxyCoresSnapshot{}, errors.New("该版本内核尚未安装，请先下载")
		}
	}

	s.proxyMu.Lock()
	existing, err := s.loadProxyLocked()
	if err != nil {
		s.proxyMu.Unlock()
		return ProxyCoresSnapshot{}, err
	}
	switch coreName {
	case ProxyCoreXray:
		existing.XrayVersion = version
	case ProxyCoreMihomo:
		existing.MihomoVersion = version
	}
	data, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		s.proxyMu.Unlock()
		return ProxyCoresSnapshot{}, errors.New("保存内核选择失败")
	}
	data = append(data, '\n')
	if err := storage.Replace(s.proxyPath(), "proxy-*.tmp", func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		s.proxyMu.Unlock()
		return ProxyCoresSnapshot{}, errors.New("保存内核选择失败")
	}
	s.proxy = existing
	s.proxyLoaded = true
	s.proxyGen++
	s.proxyMu.Unlock()

	s.runtime().evictCore(coreName)
	return s.GetProxyCores()
}

// DeleteProxyCoreVersion removes an installed external core binary (built-in cannot be deleted).
func (s *Service) DeleteProxyCoreVersion(coreName, version string) (ProxyCoresSnapshot, error) {
	coreName = strings.ToLower(strings.TrimSpace(coreName))
	version = strings.TrimSpace(version)
	if coreName != ProxyCoreXray && coreName != ProxyCoreMihomo {
		return ProxyCoresSnapshot{}, errors.New("不支持的代理内核")
	}
	if version == "" || strings.EqualFold(version, "builtin") || !validCoreVersion(version) {
		return ProxyCoresSnapshot{}, errors.New("内置内核不可删除")
	}
	exePath, ok := s.coreBinaryPath(coreName, version)
	if !ok {
		return ProxyCoresSnapshot{}, errors.New("无效的内核版本号")
	}

	s.proxyCoreInstallMu.Lock()
	defer s.proxyCoreInstallMu.Unlock()

	if activeVer, _ := s.selectedCoreVersion(coreName); activeVer == version {
		if _, err := s.SelectProxyCoreVersion(coreName, ""); err != nil {
			return ProxyCoresSnapshot{}, err
		}
	}
	s.runtime().evictCore(coreName)

	verDir := filepath.Dir(exePath)
	if err := os.RemoveAll(verDir); err != nil && !errors.Is(err, os.ErrNotExist) {
		snap, _ := s.GetProxyCores()
		return snap, errors.New("删除内核文件失败，请确认无连接正在占用后重试")
	}
	return s.GetProxyCores()
}

func (s *Service) lookupCachedRelease(coreName, version string) (cachedCoreRelease, bool) {
	s.proxyCoresMu.Lock()
	defer s.proxyCoresMu.Unlock()
	for _, rel := range s.proxyCoreReleases[coreName] {
		if rel.Version == version {
			return rel, true
		}
	}
	return cachedCoreRelease{}, false
}

func (s *Service) coreAPIBase() string {
	if s.coreAPIBaseOverride != "" {
		return strings.TrimRight(s.coreAPIBaseOverride, "/")
	}
	return "https://api.github.com"
}

func (s *Service) coreHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Transport: s.AppTransport(),
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 6 {
				return errors.New("内核下载重定向次数过多")
			}
			if !s.allowedCoreURL(req.URL) {
				return errors.New("内核下载重定向地址不受信任")
			}
			return nil
		},
	}
}

func (s *Service) allowedCoreURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	if s.coreAPIBaseOverride != "" {
		if base, err := url.Parse(s.coreAPIBaseOverride); err == nil && strings.EqualFold(u.Host, base.Host) {
			return u.Scheme == "http" || u.Scheme == "https"
		}
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "api.github.com" ||
		host == "github.com" ||
		host == "objects.githubusercontent.com" ||
		host == "release-assets.githubusercontent.com" ||
		strings.HasSuffix(host, ".githubusercontent.com")
}

func (s *Service) fetchCoreReleases(ctx context.Context, coreName string, includePrerelease bool) ([]cachedCoreRelease, error) {
	_, repo, _, ok := coreRepo(coreName)
	if !ok {
		return nil, errors.New("不支持的代理内核")
	}
	reqCtx, cancel := context.WithTimeout(ctx, coreCheckHTTPTimeout)
	defer cancel()
	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=%d", s.coreAPIBase(), repo, coreReleasesPerPage)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("无法创建内核检查请求")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Termigo")

	resp, err := s.coreHTTPClient(coreCheckHTTPTimeout).Do(req)
	if err != nil {
		return nil, errors.New("检查内核更新失败，请检查网络连接或全局代理设置")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("GitHub API 请求受限，请稍后重试或切换代理节点")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("检查内核更新失败 (HTTP %d)", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, errors.New("读取内核版本信息失败")
	}
	var dtos []githubReleaseDTO
	if err := json.Unmarshal(body, &dtos); err != nil {
		return nil, errors.New("内核版本数据格式无效")
	}

	out := make([]cachedCoreRelease, 0, len(dtos))
	for _, dto := range dtos {
		if dto.Draft || (dto.Prerelease && !includePrerelease) {
			continue
		}
		if rel, matched := s.matchReleaseAsset(coreName, dto); matched {
			out = append(out, rel)
		}
	}
	return out, nil
}

func (s *Service) fetchCoreReleaseByTag(ctx context.Context, coreName, version string) (cachedCoreRelease, error) {
	_, repo, _, ok := coreRepo(coreName)
	if !ok {
		return cachedCoreRelease{}, errors.New("不支持的代理内核")
	}
	reqCtx, cancel := context.WithTimeout(ctx, coreCheckHTTPTimeout)
	defer cancel()
	endpoint := fmt.Sprintf("%s/repos/%s/releases/tags/%s", s.coreAPIBase(), repo, url.PathEscape(version))
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return cachedCoreRelease{}, errors.New("无法创建内核查询请求")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Termigo")

	resp, err := s.coreHTTPClient(coreCheckHTTPTimeout).Do(req)
	if err != nil {
		return cachedCoreRelease{}, errors.New("查询内核版本失败，请检查网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return cachedCoreRelease{}, fmt.Errorf("未找到内核版本 %s (HTTP %d)", version, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return cachedCoreRelease{}, errors.New("读取内核版本信息失败")
	}
	var dto githubReleaseDTO
	if err := json.Unmarshal(body, &dto); err != nil {
		return cachedCoreRelease{}, errors.New("内核版本数据格式无效")
	}
	rel, matched := s.matchReleaseAsset(coreName, dto)
	if !matched {
		return cachedCoreRelease{}, errors.New("该版本未提供适配当前 Windows 架构的安装包")
	}
	return rel, nil
}

func (s *Service) matchReleaseAsset(coreName string, dto githubReleaseDTO) (cachedCoreRelease, bool) {
	tag := strings.TrimSpace(dto.TagName)
	if !validCoreVersion(tag) {
		return cachedCoreRelease{}, false
	}
	asset, dgst := pickWindowsCoreAsset(coreName, runtime.GOARCH, dto.Assets)
	if asset == nil {
		return cachedCoreRelease{}, false
	}
	dlURL, err := url.Parse(asset.BrowserDownloadURL)
	if err != nil || !s.allowedCoreURL(dlURL) {
		return cachedCoreRelease{}, false
	}
	sha := parseDigestField(asset.Digest)
	var dgstURL string
	if dgst != nil {
		if parsed, uErr := url.Parse(dgst.BrowserDownloadURL); uErr == nil && s.allowedCoreURL(parsed) {
			dgstURL = dgst.BrowserDownloadURL
		}
	}
	return cachedCoreRelease{
		ProxyCoreRelease: ProxyCoreRelease{
			Version:     tag,
			Prerelease:  dto.Prerelease,
			PublishedAt: dto.PublishedAt,
			AssetName:   asset.Name,
			AssetSize:   asset.Size,
		},
		DownloadURL: asset.BrowserDownloadURL,
		DigestURL:   dgstURL,
		SHA256:      sha,
	}, true
}

func pickWindowsCoreAsset(coreName, arch string, assets []githubAssetDTO) (best *githubAssetDTO, dgst *githubAssetDTO) {
	switch coreName {
	case ProxyCoreXray:
		want := "Xray-windows-64.zip"
		if arch == "arm64" {
			want = "Xray-windows-arm64-v8a.zip"
		}
		for i := range assets {
			if strings.EqualFold(assets[i].Name, want) {
				best = &assets[i]
			} else if strings.EqualFold(assets[i].Name, want+".dgst") {
				dgst = &assets[i]
			}
		}
		return best, dgst
	case ProxyCoreMihomo:
		var compatV1, fallback, legacy *githubAssetDTO
		for i := range assets {
			lower := strings.ToLower(assets[i].Name)
			if !strings.HasSuffix(lower, ".zip") || !strings.HasPrefix(lower, "mihomo-windows-") {
				continue
			}
			isLegacyGo := strings.Contains(lower, "-go1")
			if arch == "arm64" {
				if strings.HasPrefix(lower, "mihomo-windows-arm64-") {
					if !isLegacyGo {
						best = &assets[i]
						break
					}
					if legacy == nil {
						legacy = &assets[i]
					}
				}
				continue
			}
			// Prefer universal amd64-compatible / amd64-v1 builds (without legacy -go1xx-) so older/virtualized x64 CPUs work reliably.
			if strings.HasPrefix(lower, "mihomo-windows-amd64-compatible-") {
				if !isLegacyGo {
					best = &assets[i]
					break
				}
				if legacy == nil {
					legacy = &assets[i]
				}
				continue
			}
			if strings.HasPrefix(lower, "mihomo-windows-amd64-v1-") {
				if !isLegacyGo && compatV1 == nil {
					compatV1 = &assets[i]
				} else if isLegacyGo && legacy == nil {
					legacy = &assets[i]
				}
				continue
			}
			if !isLegacyGo &&
				strings.HasPrefix(lower, "mihomo-windows-amd64-v") &&
				!strings.HasPrefix(lower, "mihomo-windows-amd64-v2-") &&
				!strings.HasPrefix(lower, "mihomo-windows-amd64-v3-") &&
				fallback == nil {
				fallback = &assets[i]
			}
		}
		if best == nil {
			best = compatV1
		}
		if best == nil {
			best = fallback
		}
		if best == nil {
			best = legacy
		}
		return best, nil
	default:
		return nil, nil
	}
}

func parseDigestField(digest string) string {
	d := strings.TrimSpace(digest)
	if strings.HasPrefix(strings.ToLower(d), "sha256:") {
		cand := strings.TrimSpace(d[7:])
		if len(cand) == 64 && sha256HexPattern.MatchString(cand) {
			return strings.ToLower(cand)
		}
	}
	return ""
}

func (s *Service) downloadAndInstallCore(ctx context.Context, coreName string, rel cachedCoreRelease, exeDest string) error {
	dlCtx, cancel := context.WithTimeout(ctx, coreDownloadTimeout)
	defer cancel()

	expectedSHA := rel.SHA256
	if expectedSHA == "" && rel.DigestURL != "" {
		fetched, err := s.fetchDigestSHA256(dlCtx, rel.DigestURL)
		if err != nil {
			return errors.New("无法获取内核校验摘要，已中止安装")
		}
		expectedSHA = fetched
	}

	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, rel.DownloadURL, nil)
	if err != nil {
		return errors.New("无法创建内核下载请求")
	}
	req.Header.Set("User-Agent", "Termigo")

	resp, err := s.coreHTTPClient(coreDownloadTimeout).Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return errors.New("已取消内核下载")
		}
		return errors.New("下载内核安装包失败，请检查网络连接或全局代理")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("下载内核安装包失败 (HTTP %d)", resp.StatusCode)
	}

	tmpZip, err := os.CreateTemp("", "termigo-core-*.zip")
	if err != nil {
		return errors.New("无法创建临时下载文件")
	}
	tmpZipPath := tmpZip.Name()
	defer os.Remove(tmpZipPath)

	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmpZip, hasher), io.LimitReader(resp.Body, maxCoreArchiveBytes+1))
	closeErr := tmpZip.Close()
	if copyErr != nil || closeErr != nil {
		return errors.New("下载内核安装包中断")
	}
	if written > maxCoreArchiveBytes {
		return errors.New("内核安装包体积超出安全限制")
	}

	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if expectedSHA != "" && !strings.EqualFold(actualSHA, expectedSHA) {
		return errors.New("内核安装包 SHA-256 校验失败，已中止安装")
	}

	if err := os.MkdirAll(filepath.Dir(exeDest), 0700); err != nil {
		return errors.New("无法创建内核安装目录")
	}
	stageFile, err := os.CreateTemp(filepath.Dir(exeDest), ".core-*.tmp")
	if err != nil {
		return errors.New("无法创建内核临时文件")
	}
	stagePath := stageFile.Name()
	_ = stageFile.Close()
	if err := extractCoreExecutable(tmpZipPath, coreName, stagePath); err != nil {
		_ = os.Remove(stagePath)
		return err
	}

	if err := verifyCoreBinary(dlCtx, coreName, stagePath); err != nil {
		_ = os.Remove(stagePath)
		return err
	}

	_ = os.Remove(exeDest)
	if err := os.Rename(stagePath, exeDest); err != nil {
		_ = os.Remove(stagePath)
		return errors.New("保存内核程序失败")
	}
	return nil
}

func (s *Service) fetchDigestSHA256(ctx context.Context, dgstURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dgstURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Termigo")
	resp, err := s.coreHTTPClient(coreCheckHTTPTimeout).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		upper := strings.ToUpper(line)
		if strings.Contains(upper, "SHA2-256") || strings.Contains(upper, "SHA256") {
			if m := sha256HexPattern.FindString(line); m != "" {
				return strings.ToLower(m), nil
			}
		}
	}
	return "", errors.New("sha256 not found")
}

func extractCoreExecutable(zipPath, coreName, destPath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("内核压缩包损坏或格式无效")
	}
	defer zr.Close()

	var match *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.Contains(f.Name, "..") {
			continue
		}
		base := strings.ToLower(filepath.Base(f.Name))
		switch coreName {
		case ProxyCoreXray:
			if base == "xray.exe" {
				match = f
			}
		case ProxyCoreMihomo:
			if strings.HasPrefix(base, "mihomo") && strings.HasSuffix(base, ".exe") {
				match = f
			}
		}
		if match != nil {
			break
		}
	}
	if match == nil {
		return errors.New("压缩包中未找到可执行的内核程序")
	}

	rc, err := match.Open()
	if err != nil {
		return errors.New("解压内核程序失败")
	}
	defer rc.Close()

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0700)
	if err != nil {
		return errors.New("无法写入内核程序")
	}
	n, copyErr := io.Copy(out, io.LimitReader(rc, maxCoreBinaryBytes+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil || n == 0 || n > maxCoreBinaryBytes {
		return errors.New("解压内核程序失败")
	}
	return nil
}

var verifyCoreBinary = verifyCoreBinaryExecutable

func verifyCoreBinaryExecutable(ctx context.Context, coreName, exePath string) error {
	checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	arg := "version"
	if coreName == ProxyCoreMihomo {
		arg = "-v"
	}
	cmd := exec.CommandContext(checkCtx, exePath, arg)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return errors.New("下载的内核程序无法在当前系统正常运行，已中止切换")
	}
	return nil
}

// compareCoreVersions compares version strings like "v26.3.27" vs "v26.2.6" or "v1.19.36".
// Returns >0 if a > b, <0 if a < b, 0 if equal.
func compareCoreVersions(a, b string) int {
	pa, preA := splitCoreVersion(a)
	pb, preB := splitCoreVersion(b)
	n := max(len(pa), len(pb))
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	// Stable release > prerelease of same numeric version.
	if preA == "" && preB != "" {
		return 1
	}
	if preA != "" && preB == "" {
		return -1
	}
	return strings.Compare(preA, preB)
}

func splitCoreVersion(v string) ([]int, string) {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	mainPart, pre, _ := strings.Cut(s, "-")
	fields := strings.Split(mainPart, ".")
	nums := make([]int, 0, len(fields))
	for _, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil {
			break
		}
		nums = append(nums, n)
	}
	return nums, pre
}

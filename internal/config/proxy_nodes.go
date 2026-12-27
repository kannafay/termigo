package config

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/kannafay/termigo/internal/storage"
	"golang.org/x/net/proxy"
)

// ErrProxyNodeNotFound reports that a referenced proxy node does not exist.
var ErrProxyNodeNotFound = errors.New("所选代理节点不存在或已被删除")

const (
	ProxySubKindURL  = "url"
	ProxySubKindFile = "file"
)

// ProxySubscription describes a remote Clash/v2rayN subscription URL or an imported local config file.
type ProxySubscription struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind,omitempty"` // "", "url", "file"
	URL       string `json:"url,omitempty"`
	FileName  string `json:"fileName,omitempty"`
	UseProxy  bool   `json:"useProxy,omitempty"`
	NodeCount int    `json:"nodeCount"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

// ProxyNode is the public metadata of an imported or subscribed proxy node.
// Sensitive credentials (passwords, UUIDs, Reality keys, etc.) never cross the Wails RPC boundary.
type ProxyNode struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Protocol       string   `json:"protocol"`
	Server         string   `json:"server"`
	Port           int      `json:"port"`
	SubscriptionID string   `json:"subscriptionId,omitempty"`
	Cores          []string `json:"cores,omitempty"`
	ActiveCore     string   `json:"activeCore,omitempty"`
	LatencyMs      int      `json:"latencyMs,omitempty"` // 0 = untested, -1 = failed/timeout, >0 = ms
	LastError      string   `json:"lastError,omitempty"`
	TestedAt       string   `json:"testedAt,omitempty"`
}

// ProxyNodeSnapshot is the full public list of subscriptions and nodes.
type ProxyNodeSnapshot struct {
	Subscriptions []ProxySubscription `json:"subscriptions"`
	Nodes         []ProxyNode         `json:"nodes"`
}

// ProxyNodeImportResult reports how many nodes were imported from pasted text.
type ProxyNodeImportResult struct {
	Added    int               `json:"added"`
	Skipped  int               `json:"skipped"`
	Snapshot ProxyNodeSnapshot `json:"snapshot"`
}

// ProxySubscriptionResult reports the result of adding or refreshing a subscription.
type ProxySubscriptionResult struct {
	Subscription ProxySubscription `json:"subscription"`
	Added        int               `json:"added"`
	Skipped      int               `json:"skipped"`
	Snapshot     ProxyNodeSnapshot `json:"snapshot"`
}

// ProxyNodeTestResult carries the measured latency or failure message for one node.
type ProxyNodeTestResult struct {
	ID        string `json:"id"`
	LatencyMs int    `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
	TestedAt  string `json:"testedAt,omitempty"`
}

type storedProxyNode struct {
	ProxyNode
	ConfigJSON     json.RawMessage `json:"config,omitempty"`
	XrayConfigJSON json.RawMessage `json:"xrayConfig,omitempty"`
}

func (n storedProxyNode) availableCores() []string {
	cores := make([]string, 0, 2)
	if len(n.XrayConfigJSON) > 0 {
		cores = append(cores, ProxyCoreXray)
	}
	if len(n.ConfigJSON) > 0 {
		cores = append(cores, ProxyCoreMihomo)
	}
	return cores
}

func resolveNodeCore(preferredCore string, n storedProxyNode) string {
	hasXray := len(n.XrayConfigJSON) > 0
	hasMihomo := len(n.ConfigJSON) > 0
	switch preferredCore {
	case ProxyCoreXray:
		if hasXray {
			return ProxyCoreXray
		}
		if hasMihomo {
			return ProxyCoreMihomo
		}
	case ProxyCoreMihomo:
		if hasMihomo {
			return ProxyCoreMihomo
		}
		if hasXray {
			return ProxyCoreXray
		}
	default:
		switch strings.ToLower(n.Protocol) {
		case "vless", "vmess", "trojan":
			if hasXray {
				return ProxyCoreXray
			}
			if hasMihomo {
				return ProxyCoreMihomo
			}
		default:
			if hasMihomo {
				return ProxyCoreMihomo
			}
			if hasXray {
				return ProxyCoreXray
			}
		}
	}
	return ""
}

func (s *Service) preferredProxyCore() string {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	item, err := s.loadProxyLocked()
	if err != nil {
		return ProxyCoreAuto
	}
	return item.Core
}

type storedProxyNodes struct {
	Subscriptions []ProxySubscription `json:"subscriptions"`
	Nodes         []storedProxyNode   `json:"nodes"`
}

type sealedProxyNodesFile struct {
	Version int    `json:"version"`
	Sealed  []byte `json:"sealed"`
}

func defaultStoredProxyNodes() storedProxyNodes {
	return storedProxyNodes{
		Subscriptions: []ProxySubscription{},
		Nodes:         []storedProxyNode{},
	}
}

func (st storedProxyNodes) snapshot(preferredCore string) ProxyNodeSnapshot {
	subs := make([]ProxySubscription, len(st.Subscriptions))
	copy(subs, st.Subscriptions)
	nodes := make([]ProxyNode, len(st.Nodes))
	for i, n := range st.Nodes {
		pub := n.ProxyNode
		pub.Cores = n.availableCores()
		pub.ActiveCore = resolveNodeCore(preferredCore, n)
		nodes[i] = pub
	}
	return ProxyNodeSnapshot{
		Subscriptions: subs,
		Nodes:         nodes,
	}
}

func newProxyID(prefix string) string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	return prefix + hex.EncodeToString(raw[:])
}

func (s *Service) proxyNodesPath() string {
	return filepath.Join(s.profile.Directory, "proxy_nodes.json")
}

func (s *Service) runtime() *proxyNodeRuntime {
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	if s.proxyRuntime == nil {
		s.proxyRuntime = newProxyNodeRuntime()
	}
	return s.proxyRuntime
}

func (s *Service) proxyTestURL() string {
	if s.testURLOverride != "" {
		return s.testURLOverride
	}
	return defaultProxyTestURL
}

func (s *Service) loadProxyNodesLocked() (storedProxyNodes, error) {
	if s.proxyNodesLoad {
		return s.proxyNodes, nil
	}
	data, err := os.ReadFile(s.proxyNodesPath())
	if errors.Is(err, os.ErrNotExist) {
		s.proxyNodes = defaultStoredProxyNodes()
		s.proxyNodesLoad = true
		return s.proxyNodes, nil
	}
	if err != nil {
		return defaultStoredProxyNodes(), errors.New("无法读取代理节点数据")
	}
	var envelope sealedProxyNodesFile
	if json.Unmarshal(data, &envelope) != nil || len(envelope.Sealed) == 0 {
		return defaultStoredProxyNodes(), errors.New("代理节点数据格式无效")
	}
	plain, err := unprotectProxySecret(envelope.Sealed)
	if err != nil {
		return defaultStoredProxyNodes(), errors.New("无法解密已保存的代理节点数据")
	}
	defer clear(plain)
	var state storedProxyNodes
	if json.Unmarshal(plain, &state) != nil {
		return defaultStoredProxyNodes(), errors.New("代理节点数据格式无效")
	}
	if state.Subscriptions == nil {
		state.Subscriptions = []ProxySubscription{}
	}
	if state.Nodes == nil {
		state.Nodes = []storedProxyNode{}
	}
	// Backfill Xray outbound config for legacy mihomo-only stored nodes when supported.
	for i := range state.Nodes {
		if len(state.Nodes[i].XrayConfigJSON) == 0 && len(state.Nodes[i].ConfigJSON) > 0 {
			var m map[string]any
			if json.Unmarshal(state.Nodes[i].ConfigJSON, &m) == nil {
				if xrayJSON, ok := clashMapToXrayOutbound(m); ok {
					state.Nodes[i].XrayConfigJSON = xrayJSON
				}
			}
		}
	}
	s.proxyNodes = state
	s.proxyNodesLoad = true
	return s.proxyNodes, nil
}

func (s *Service) saveProxyNodesLocked(next storedProxyNodes) error {
	plain, err := json.Marshal(next)
	if err != nil {
		return errors.New("序列化代理节点数据失败")
	}
	defer clear(plain)
	sealed, err := protectProxySecret(plain)
	if err != nil {
		return err
	}
	envelope := sealedProxyNodesFile{
		Version: 1,
		Sealed:  sealed,
	}
	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return errors.New("保存代理节点数据失败")
	}
	data = append(data, '\n')
	if err := storage.Replace(s.proxyNodesPath(), "proxy-nodes-*.tmp", func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return errors.New("保存代理节点数据失败")
	}
	s.proxyNodes = next
	s.proxyNodesLoad = true
	return nil
}

func (s *Service) hasProxyNode(nodeID string) bool {
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		return false
	}
	for _, n := range state.Nodes {
		if n.ID == nodeID {
			return true
		}
	}
	return false
}

func (s *Service) lookupProxyNode(nodeID string) (storedProxyNode, error) {
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		return storedProxyNode{}, err
	}
	for _, n := range state.Nodes {
		if n.ID == nodeID {
			cp := n
			cp.ConfigJSON = append(json.RawMessage(nil), n.ConfigJSON...)
			cp.XrayConfigJSON = append(json.RawMessage(nil), n.XrayConfigJSON...)
			return cp, nil
		}
	}
	return storedProxyNode{}, ErrProxyNodeNotFound
}

// ListProxyNodes returns all saved proxy subscriptions and nodes (metadata only).
func (s *Service) ListProxyNodes() (ProxyNodeSnapshot, error) {
	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		return defaultStoredProxyNodes().snapshot(preferredCore), err
	}
	return state.snapshot(preferredCore), nil
}

// ImportProxyNodes parses pasted share links (vless/vmess/trojan/ss/hy2/tuic/socks5/http),
// Base64 batches, or Clash YAML and appends them as manual nodes.
func (s *Service) ImportProxyNodes(raw string) (ProxyNodeImportResult, error) {
	parsed, skipped, err := parseProxyContent([]byte(raw))
	if err != nil {
		return ProxyNodeImportResult{}, err
	}
	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		return ProxyNodeImportResult{}, err
	}
	if len(state.Nodes)+len(parsed) > maxTotalProxyNodes {
		return ProxyNodeImportResult{}, fmt.Errorf("代理节点总数不能超过 %d 个", maxTotalProxyNodes)
	}
	for _, item := range parsed {
		state.Nodes = append(state.Nodes, storedProxyNode{
			ProxyNode: ProxyNode{
				ID:       newProxyID("pn_"),
				Name:     item.Name,
				Protocol: item.Protocol,
				Server:   item.Server,
				Port:     item.Port,
			},
			ConfigJSON:     append(json.RawMessage(nil), item.ConfigJSON...),
			XrayConfigJSON: append(json.RawMessage(nil), item.XrayConfigJSON...),
		})
	}
	if err := s.saveProxyNodesLocked(state); err != nil {
		return ProxyNodeImportResult{}, err
	}
	return ProxyNodeImportResult{
		Added:    len(parsed),
		Skipped:  skipped,
		Snapshot: state.snapshot(preferredCore),
	}, nil
}

func validateSubscriptionURL(raw string) (string, *url.URL, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" || len(cleaned) > 4096 || strings.IndexFunc(cleaned, unicode.IsControl) >= 0 {
		return "", nil, errors.New("请输入有效的订阅链接")
	}
	parsed, err := url.Parse(cleaned)
	if err != nil {
		return "", nil, errors.New("请输入有效的订阅链接")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Hostname() == "" {
		return "", nil, errors.New("订阅链接仅支持 http:// 或 https://")
	}
	return cleaned, parsed, nil
}

func sanitizeSubscriptionName(name string, parsedURL *url.URL, disposition string) string {
	clean := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if clean == "" && disposition != "" {
		if _, params, err := mime.ParseMediaType(disposition); err == nil {
			if fn := strings.TrimSpace(params["filename"]); fn != "" {
				fn = strings.TrimSuffix(fn, filepath.Ext(fn))
				clean = strings.TrimSpace(fn)
			}
		}
	}
	if clean == "" && parsedURL != nil {
		clean = parsedURL.Hostname()
	}
	if clean == "" {
		clean = "未命名订阅"
	}
	runes := []rune(clean)
	if len(runes) > 80 {
		clean = string(runes[:80])
	}
	return clean
}

func (s *Service) subscriptionHTTPClient(useProxy bool, scheme string) (*http.Client, error) {
	baseDialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DisableKeepAlives:     true,
		DialContext:           baseDialer.DialContext,
	}
	if useProxy {
		s.proxyMu.Lock()
		item, err := s.loadProxyLocked()
		var password string
		var decErr error
		if err == nil && item.Type != ProxyOff && item.Type != ProxySystem && item.Type != ProxyTypeNode && item.User != "" && len(item.SealedPassword) > 0 {
			var plain []byte
			plain, decErr = unprotectProxySecret(item.SealedPassword)
			if decErr == nil {
				password = string(plain)
				clear(plain)
			}
		}
		s.proxyMu.Unlock()
		if err != nil {
			return nil, err
		}
		if decErr != nil {
			return nil, decErr
		}

		if item.Type != ProxyOff {
			switch item.Type {
			case ProxySystem:
				sysRaw := s.readSystemProxy()
				if ep, ok := sysRaw.pickForScheme(scheme); ok {
					endpoint := net.JoinHostPort(ep.Address, strconv.Itoa(ep.Port))
					shouldBypass := func(hostName string) bool {
						return (item.BypassLocal && IsLocalAddress(hostName)) || sysRaw.shouldBypass(hostName)
					}
					switch ep.Type {
					case ProxyHTTP:
						proxyURL := &url.URL{Scheme: "http", Host: endpoint}
						if ep.User != "" {
							proxyURL.User = url.UserPassword(ep.User, ep.Password)
						}
						tr.Proxy = func(r *http.Request) (*url.URL, error) {
							if shouldBypass(r.URL.Hostname()) {
								return nil, nil
							}
							return proxyURL, nil
						}
					case ProxySOCKS5:
						var auth *proxy.Auth
						if ep.User != "" {
							auth = &proxy.Auth{User: ep.User, Password: ep.Password}
						}
						tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
							hostName, _, splitErr := net.SplitHostPort(addr)
							if splitErr == nil && shouldBypass(hostName) {
								return baseDialer.DialContext(ctx, network, addr)
							}
							d, dialErr := proxy.SOCKS5("tcp", endpoint, auth, proxy.Direct)
							if dialErr != nil {
								return nil, dialErr
							}
							return d.(proxy.ContextDialer).DialContext(ctx, network, addr)
						}
					}
				}
			case ProxyHTTP:
				endpoint := net.JoinHostPort(item.Address, strconv.Itoa(item.Port))
				proxyURL := &url.URL{Scheme: "http", Host: endpoint}
				if item.User != "" {
					proxyURL.User = url.UserPassword(item.User, password)
				}
				tr.Proxy = func(r *http.Request) (*url.URL, error) {
					if item.BypassLocal && IsLocalAddress(r.URL.Hostname()) {
						return nil, nil
					}
					return proxyURL, nil
				}
			case ProxySOCKS5:
				endpoint := net.JoinHostPort(item.Address, strconv.Itoa(item.Port))
				var auth *proxy.Auth
				if item.User != "" {
					auth = &proxy.Auth{User: item.User, Password: password}
				}
				tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					hostName, _, splitErr := net.SplitHostPort(addr)
					if splitErr == nil && item.BypassLocal && IsLocalAddress(hostName) {
						return baseDialer.DialContext(ctx, network, addr)
					}
					d, dialErr := proxy.SOCKS5("tcp", endpoint, auth, proxy.Direct)
					if dialErr != nil {
						return nil, dialErr
					}
					return d.(proxy.ContextDialer).DialContext(ctx, network, addr)
				}
			case ProxyTypeNode:
				nodeID := item.NodeID
				if nodeID != "" {
					tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
						hostName, _, splitErr := net.SplitHostPort(addr)
						if splitErr == nil && item.BypassLocal && IsLocalAddress(hostName) {
							return baseDialer.DialContext(ctx, network, addr)
						}
						return s.DialProxyNode(ctx, nodeID, network, addr)
					}
				}
			}
		}
	}
	return &http.Client{
		Transport: tr,
		Timeout:   20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("订阅重定向次数过多")
			}
			scheme := strings.ToLower(req.URL.Scheme)
			if scheme != "http" && scheme != "https" {
				return errors.New("订阅重定向协议不受支持")
			}
			return nil
		},
	}, nil
}

func (s *Service) fetchSubscription(ctx context.Context, rawURL string, useProxy bool) ([]byte, string, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", errors.New("无法创建订阅请求")
	}
	req.Header.Set("User-Agent", "clash-verge/v2.0.3")
	req.Header.Set("Accept", "*/*")

	client, err := s.subscriptionHTTPClient(useProxy, req.URL.Scheme)
	if err != nil {
		return nil, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(fetchCtx.Err(), context.DeadlineExceeded) {
			return nil, "", errors.New("拉取订阅超时，请检查网络或尝试通过当前代理拉取")
		}
		return nil, "", errors.New("拉取订阅失败，请检查订阅地址和网络连接")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("订阅拉取失败 (HTTP %d)", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProxyPayloadBytes+1))
	if err != nil {
		return nil, "", errors.New("读取订阅内容失败")
	}
	if len(body) > maxProxyPayloadBytes {
		return nil, "", errors.New("订阅内容过大 (上限 10 MiB)")
	}
	return body, resp.Header.Get("Content-Disposition"), nil
}

// AddProxySubscription validates, fetches, parses, and persists a new proxy subscription.
func (s *Service) AddProxySubscription(ctx context.Context, name, rawURL string, useProxy bool) (ProxySubscriptionResult, error) {
	cleanURL, parsedURL, err := validateSubscriptionURL(rawURL)
	if err != nil {
		return ProxySubscriptionResult{}, err
	}
	body, disposition, err := s.fetchSubscription(ctx, cleanURL, useProxy)
	if err != nil {
		return ProxySubscriptionResult{}, err
	}
	parsed, skipped, err := parseProxyContent(body)
	if err != nil {
		return ProxySubscriptionResult{}, err
	}

	sub := ProxySubscription{
		ID:        newProxyID("ps_"),
		Name:      sanitizeSubscriptionName(name, parsedURL, disposition),
		Kind:      ProxySubKindURL,
		URL:       cleanURL,
		UseProxy:  useProxy,
		NodeCount: len(parsed),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		return ProxySubscriptionResult{}, err
	}
	if len(state.Nodes)+len(parsed) > maxTotalProxyNodes {
		return ProxySubscriptionResult{}, fmt.Errorf("代理节点总数不能超过 %d 个", maxTotalProxyNodes)
	}
	state.Subscriptions = append(state.Subscriptions, sub)
	for _, item := range parsed {
		state.Nodes = append(state.Nodes, storedProxyNode{
			ProxyNode: ProxyNode{
				ID:             newProxyID("pn_"),
				Name:           item.Name,
				Protocol:       item.Protocol,
				Server:         item.Server,
				Port:           item.Port,
				SubscriptionID: sub.ID,
			},
			ConfigJSON:     append(json.RawMessage(nil), item.ConfigJSON...),
			XrayConfigJSON: append(json.RawMessage(nil), item.XrayConfigJSON...),
		})
	}
	if err := s.saveProxyNodesLocked(state); err != nil {
		return ProxySubscriptionResult{}, err
	}
	return ProxySubscriptionResult{
		Subscription: sub,
		Added:        len(parsed),
		Skipped:      skipped,
		Snapshot:     state.snapshot(preferredCore),
	}, nil
}

func sanitizeConfigFileName(fileName string) string {
	base := filepath.Base(strings.TrimSpace(fileName))
	clean := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, base))
	if clean == "." || clean == ".." || clean == string(filepath.Separator) {
		return ""
	}
	runes := []rune(clean)
	if len(runes) > 120 {
		clean = string(runes[:120])
	}
	return clean
}

// ImportProxySubscriptionFile imports a local Clash YAML, Xray JSON, or v2rayN link/Base64 file
// as a named subscription group.
func (s *Service) ImportProxySubscriptionFile(name, fileName, raw string) (ProxySubscriptionResult, error) {
	parsed, skipped, err := parseProxyContent([]byte(raw))
	if err != nil {
		return ProxySubscriptionResult{}, err
	}
	cleanFile := sanitizeConfigFileName(fileName)
	subName := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if subName == "" && cleanFile != "" {
		subName = strings.TrimSpace(strings.TrimSuffix(cleanFile, filepath.Ext(cleanFile)))
	}
	if subName == "" {
		subName = "本地配置"
	}
	if runes := []rune(subName); len(runes) > 80 {
		subName = string(runes[:80])
	}

	sub := ProxySubscription{
		ID:        newProxyID("ps_"),
		Name:      subName,
		Kind:      ProxySubKindFile,
		FileName:  cleanFile,
		NodeCount: len(parsed),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		return ProxySubscriptionResult{}, err
	}
	if len(state.Nodes)+len(parsed) > maxTotalProxyNodes {
		return ProxySubscriptionResult{}, fmt.Errorf("代理节点总数不能超过 %d 个", maxTotalProxyNodes)
	}
	state.Subscriptions = append(state.Subscriptions, sub)
	for _, item := range parsed {
		state.Nodes = append(state.Nodes, storedProxyNode{
			ProxyNode: ProxyNode{
				ID:             newProxyID("pn_"),
				Name:           item.Name,
				Protocol:       item.Protocol,
				Server:         item.Server,
				Port:           item.Port,
				SubscriptionID: sub.ID,
			},
			ConfigJSON:     append(json.RawMessage(nil), item.ConfigJSON...),
			XrayConfigJSON: append(json.RawMessage(nil), item.XrayConfigJSON...),
		})
	}
	if err := s.saveProxyNodesLocked(state); err != nil {
		return ProxySubscriptionResult{}, err
	}
	return ProxySubscriptionResult{
		Subscription: sub,
		Added:        len(parsed),
		Skipped:      skipped,
		Snapshot:     state.snapshot(preferredCore),
	}, nil
}

// ReplaceProxySubscriptionFile updates an existing local-file subscription from newly selected file contents,
// preserving stable node IDs for unchanged nodes.
func (s *Service) ReplaceProxySubscriptionFile(id, fileName, raw string) (ProxySubscriptionResult, error) {
	parsed, skipped, err := parseProxyContent([]byte(raw))
	if err != nil {
		return ProxySubscriptionResult{}, err
	}
	cleanFile := sanitizeConfigFileName(fileName)
	return s.replaceSubscriptionNodes(id, parsed, skipped, cleanFile)
}

// RefreshProxySubscription re-fetches a saved subscription, replacing its nodes
// while preserving stable node IDs for unchanged nodes so global/host selections stay valid.
func (s *Service) RefreshProxySubscription(ctx context.Context, id string) (ProxySubscriptionResult, error) {
	s.proxyNodesMu.Lock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		s.proxyNodesMu.Unlock()
		return ProxySubscriptionResult{}, err
	}
	var target *ProxySubscription
	for i := range state.Subscriptions {
		if state.Subscriptions[i].ID == id {
			sub := state.Subscriptions[i]
			target = &sub
			break
		}
	}
	s.proxyNodesMu.Unlock()
	if target == nil {
		return ProxySubscriptionResult{}, errors.New("订阅不存在")
	}
	if target.Kind == ProxySubKindFile {
		return ProxySubscriptionResult{}, errors.New("本地配置文件请重新选择文件更新")
	}

	body, _, fetchErr := s.fetchSubscription(ctx, target.URL, target.UseProxy)
	var parsed []parsedProxyNode
	var skipped int
	var parseErr error
	if fetchErr == nil {
		parsed, skipped, parseErr = parseProxyContent(body)
	}
	if opErr := firstError(fetchErr, parseErr); opErr != nil {
		s.proxyNodesMu.Lock()
		state, loadErr := s.loadProxyNodesLocked()
		if loadErr == nil {
			for i := range state.Subscriptions {
				if state.Subscriptions[i].ID == id {
					state.Subscriptions[i].LastError = opErr.Error()
					break
				}
			}
			_ = s.saveProxyNodesLocked(state)
		}
		s.proxyNodesMu.Unlock()
		return ProxySubscriptionResult{}, opErr
	}
	return s.replaceSubscriptionNodes(id, parsed, skipped, "")
}

func (s *Service) replaceSubscriptionNodes(id string, parsed []parsedProxyNode, skipped int, newFileName string) (ProxySubscriptionResult, error) {
	var evictedIDs []string
	var removedIDs map[string]struct{}

	s.proxyNodesMu.Lock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		s.proxyNodesMu.Unlock()
		return ProxySubscriptionResult{}, err
	}
	subIndex := -1
	for i := range state.Subscriptions {
		if state.Subscriptions[i].ID == id {
			subIndex = i
			break
		}
	}
	if subIndex < 0 {
		s.proxyNodesMu.Unlock()
		return ProxySubscriptionResult{}, errors.New("订阅不存在")
	}

	// Build reusable ID queues for stable node references across refreshes.
	exactQueues := make(map[string][]storedProxyNode)
	nameQueues := make(map[string][]storedProxyNode)
	keptNodes := make([]storedProxyNode, 0, len(state.Nodes))
	oldSubIDs := make(map[string]struct{})
	for _, n := range state.Nodes {
		if n.SubscriptionID != id {
			keptNodes = append(keptNodes, n)
			continue
		}
		oldSubIDs[n.ID] = struct{}{}
		exactKey := nodeMatchKey(n.Name, n.Protocol, n.Server, n.Port)
		exactQueues[exactKey] = append(exactQueues[exactKey], n)
		nameQueues[n.Name] = append(nameQueues[n.Name], n)
	}

	if len(keptNodes)+len(parsed) > maxTotalProxyNodes {
		s.proxyNodesMu.Unlock()
		return ProxySubscriptionResult{}, fmt.Errorf("代理节点总数不能超过 %d 个", maxTotalProxyNodes)
	}

	usedOldIDs := make(map[string]struct{}, len(parsed))
	rebuilt := make([]storedProxyNode, 0, len(parsed))
	for _, item := range parsed {
		var matched *storedProxyNode
		exactKey := nodeMatchKey(item.Name, item.Protocol, item.Server, item.Port)
		for len(exactQueues[exactKey]) > 0 {
			cand := exactQueues[exactKey][0]
			exactQueues[exactKey] = exactQueues[exactKey][1:]
			if _, taken := usedOldIDs[cand.ID]; !taken {
				matched = &cand
				break
			}
		}
		if matched == nil {
			for len(nameQueues[item.Name]) > 0 {
				cand := nameQueues[item.Name][0]
				nameQueues[item.Name] = nameQueues[item.Name][1:]
				if _, taken := usedOldIDs[cand.ID]; !taken {
					matched = &cand
					break
				}
			}
		}

		nodeID := newProxyID("pn_")
		var latency int
		var lastErr, testedAt string
		if matched != nil {
			nodeID = matched.ID
			usedOldIDs[nodeID] = struct{}{}
			if string(matched.ConfigJSON) == string(item.ConfigJSON) &&
				string(matched.XrayConfigJSON) == string(item.XrayConfigJSON) {
				latency = matched.LatencyMs
				lastErr = matched.LastError
				testedAt = matched.TestedAt
			} else {
				// Only evict live runtimes when the node's effective proxy config actually changed.
				evictedIDs = append(evictedIDs, nodeID)
			}
		}
		rebuilt = append(rebuilt, storedProxyNode{
			ProxyNode: ProxyNode{
				ID:             nodeID,
				Name:           item.Name,
				Protocol:       item.Protocol,
				Server:         item.Server,
				Port:           item.Port,
				SubscriptionID: id,
				LatencyMs:      latency,
				LastError:      lastErr,
				TestedAt:       testedAt,
			},
			ConfigJSON:     append(json.RawMessage(nil), item.ConfigJSON...),
			XrayConfigJSON: append(json.RawMessage(nil), item.XrayConfigJSON...),
		})
	}

	removedIDs = make(map[string]struct{})
	for oldID := range oldSubIDs {
		if _, kept := usedOldIDs[oldID]; !kept {
			removedIDs[oldID] = struct{}{}
			evictedIDs = append(evictedIDs, oldID)
		}
	}

	state.Nodes = append(keptNodes, rebuilt...)
	if newFileName != "" {
		state.Subscriptions[subIndex].FileName = newFileName
	}
	state.Subscriptions[subIndex].NodeCount = len(rebuilt)
	state.Subscriptions[subIndex].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	state.Subscriptions[subIndex].LastError = ""
	updatedSub := state.Subscriptions[subIndex]

	if err := s.saveProxyNodesLocked(state); err != nil {
		s.proxyNodesMu.Unlock()
		return ProxySubscriptionResult{}, err
	}
	s.proxyNodesMu.Unlock()

	s.runtime().evict(evictedIDs...)
	s.bumpProxyGenAndDeactivateDeleted(removedIDs)
	snapshot, _ := s.ListProxyNodes()

	return ProxySubscriptionResult{
		Subscription: updatedSub,
		Added:        len(rebuilt),
		Skipped:      skipped,
		Snapshot:     snapshot,
	}, nil
}

// DeleteProxySubscription removes a subscription and all nodes belonging to it.
func (s *Service) DeleteProxySubscription(id string) (ProxyNodeSnapshot, error) {
	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		s.proxyNodesMu.Unlock()
		return defaultStoredProxyNodes().snapshot(preferredCore), err
	}
	subs := make([]ProxySubscription, 0, len(state.Subscriptions))
	for _, sub := range state.Subscriptions {
		if sub.ID != id {
			subs = append(subs, sub)
		}
	}
	nodes := make([]storedProxyNode, 0, len(state.Nodes))
	removed := make(map[string]struct{})
	var evicted []string
	for _, n := range state.Nodes {
		if n.SubscriptionID == id {
			removed[n.ID] = struct{}{}
			evicted = append(evicted, n.ID)
			continue
		}
		nodes = append(nodes, n)
	}
	state.Subscriptions = subs
	state.Nodes = nodes
	if err := s.saveProxyNodesLocked(state); err != nil {
		s.proxyNodesMu.Unlock()
		return defaultStoredProxyNodes().snapshot(preferredCore), err
	}
	snapshot := state.snapshot(preferredCore)
	s.proxyNodesMu.Unlock()

	s.runtime().evict(evicted...)
	s.bumpProxyGenAndDeactivateDeleted(removed)
	return snapshot, nil
}

// DeleteProxyNode removes a single proxy node by ID.
func (s *Service) DeleteProxyNode(id string) (ProxyNodeSnapshot, error) {
	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		s.proxyNodesMu.Unlock()
		return defaultStoredProxyNodes().snapshot(preferredCore), err
	}
	nodes := make([]storedProxyNode, 0, len(state.Nodes))
	var subID string
	found := false
	for _, n := range state.Nodes {
		if n.ID == id {
			found = true
			subID = n.SubscriptionID
			continue
		}
		nodes = append(nodes, n)
	}
	if !found {
		snapshot := state.snapshot(preferredCore)
		s.proxyNodesMu.Unlock()
		return snapshot, nil
	}
	state.Nodes = nodes
	if subID != "" {
		count := 0
		for _, n := range state.Nodes {
			if n.SubscriptionID == subID {
				count++
			}
		}
		for i := range state.Subscriptions {
			if state.Subscriptions[i].ID == subID {
				state.Subscriptions[i].NodeCount = count
				break
			}
		}
	}
	if err := s.saveProxyNodesLocked(state); err != nil {
		s.proxyNodesMu.Unlock()
		return defaultStoredProxyNodes().snapshot(preferredCore), err
	}
	snapshot := state.snapshot(preferredCore)
	s.proxyNodesMu.Unlock()

	s.runtime().evict(id)
	s.bumpProxyGenAndDeactivateDeleted(map[string]struct{}{id: {}})
	return snapshot, nil
}

// ClearManualProxyNodes deletes all manually imported (non-subscription) nodes.
func (s *Service) ClearManualProxyNodes() (ProxyNodeSnapshot, error) {
	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		s.proxyNodesMu.Unlock()
		return defaultStoredProxyNodes().snapshot(preferredCore), err
	}
	nodes := make([]storedProxyNode, 0, len(state.Nodes))
	removed := make(map[string]struct{})
	var evicted []string
	for _, n := range state.Nodes {
		if n.SubscriptionID == "" {
			removed[n.ID] = struct{}{}
			evicted = append(evicted, n.ID)
			continue
		}
		nodes = append(nodes, n)
	}
	state.Nodes = nodes
	if err := s.saveProxyNodesLocked(state); err != nil {
		s.proxyNodesMu.Unlock()
		return defaultStoredProxyNodes().snapshot(preferredCore), err
	}
	snapshot := state.snapshot(preferredCore)
	s.proxyNodesMu.Unlock()

	s.runtime().evict(evicted...)
	s.bumpProxyGenAndDeactivateDeleted(removed)
	return snapshot, nil
}

// TestProxyNode runs a live end-to-end URL latency test through one proxy node.
func (s *Service) TestProxyNode(ctx context.Context, id string) (ProxyNodeTestResult, error) {
	node, err := s.lookupProxyNode(id)
	if err != nil {
		return ProxyNodeTestResult{}, err
	}
	coreName := resolveNodeCore(s.preferredProxyCore(), node)
	res := s.runSingleNodeTest(ctx, coreName, node)
	s.applyNodeTestResults([]ProxyNodeTestResult{res})
	return res, nil
}

// TestProxyNodes tests the given node IDs (or all nodes when ids is empty) concurrently.
func (s *Service) TestProxyNodes(ctx context.Context, ids []string) ([]ProxyNodeTestResult, error) {
	preferredCore := s.preferredProxyCore()
	s.proxyNodesMu.Lock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		s.proxyNodesMu.Unlock()
		return nil, err
	}
	var targets []storedProxyNode
	if len(ids) == 0 {
		targets = make([]storedProxyNode, 0, len(state.Nodes))
		for _, n := range state.Nodes {
			cp := n
			cp.ConfigJSON = append(json.RawMessage(nil), n.ConfigJSON...)
			cp.XrayConfigJSON = append(json.RawMessage(nil), n.XrayConfigJSON...)
			targets = append(targets, cp)
		}
	} else {
		byID := make(map[string]storedProxyNode, len(state.Nodes))
		for _, n := range state.Nodes {
			byID[n.ID] = n
		}
		seen := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			if n, ok := byID[id]; ok {
				cp := n
				cp.ConfigJSON = append(json.RawMessage(nil), n.ConfigJSON...)
				cp.XrayConfigJSON = append(json.RawMessage(nil), n.XrayConfigJSON...)
				targets = append(targets, cp)
			}
		}
	}
	s.proxyNodesMu.Unlock()

	results := make([]ProxyNodeTestResult, len(targets))
	if len(targets) == 0 {
		return results, nil
	}

	const maxWorkers = 6
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	for i, item := range targets {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			results[i] = ProxyNodeTestResult{
				ID:        item.ID,
				LatencyMs: -1,
				Error:     "测速已取消",
				TestedAt:  time.Now().UTC().Format(time.RFC3339),
			}
			continue
		}
		wg.Add(1)
		go func(idx int, node storedProxyNode) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = s.runSingleNodeTest(ctx, resolveNodeCore(preferredCore, node), node)
		}(i, item)
	}
	wg.Wait()

	s.applyNodeTestResults(results)
	return results, nil
}

func (s *Service) runSingleNodeTest(ctx context.Context, coreName string, node storedProxyNode) ProxyNodeTestResult {
	testCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	testedAt := time.Now().UTC().Format(time.RFC3339)
	_, externalExe := s.selectedCoreVersion(coreName)
	ms, err := s.runtime().urlTest(testCtx, coreName, externalExe, node.ID, node.ConfigJSON, node.XrayConfigJSON, s.proxyTestURL())
	if err != nil {
		msg := "连接失败或超时"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(testCtx.Err(), context.DeadlineExceeded) {
			msg = "测速超时"
		} else if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			msg = "测速已取消"
		}
		return ProxyNodeTestResult{
			ID:        node.ID,
			LatencyMs: -1,
			Error:     msg,
			TestedAt:  testedAt,
		}
	}
	return ProxyNodeTestResult{
		ID:        node.ID,
		LatencyMs: ms,
		TestedAt:  testedAt,
	}
}

func (s *Service) applyNodeTestResults(results []ProxyNodeTestResult) {
	if len(results) == 0 {
		return
	}
	byID := make(map[string]ProxyNodeTestResult, len(results))
	for _, r := range results {
		byID[r.ID] = r
	}
	s.proxyNodesMu.Lock()
	defer s.proxyNodesMu.Unlock()
	state, err := s.loadProxyNodesLocked()
	if err != nil {
		return
	}
	changed := false
	for i := range state.Nodes {
		if r, ok := byID[state.Nodes[i].ID]; ok {
			state.Nodes[i].LatencyMs = r.LatencyMs
			state.Nodes[i].LastError = r.Error
			state.Nodes[i].TestedAt = r.TestedAt
			changed = true
		}
	}
	if changed {
		_ = s.saveProxyNodesLocked(state)
	}
}

// DialProxyNode dials a TCP target directly through the specified embedded proxy node.
//
//wails:ignore
func (s *Service) DialProxyNode(ctx context.Context, nodeID, network, addr string) (net.Conn, error) {
	switch network {
	case "", "tcp", "tcp4", "tcp6":
	default:
		return nil, errors.New("代理节点仅支持 TCP 连接")
	}
	node, err := s.lookupProxyNode(strings.TrimSpace(nodeID))
	if err != nil {
		return nil, err
	}
	coreName := resolveNodeCore(s.preferredProxyCore(), node)
	_, externalExe := s.selectedCoreVersion(coreName)
	return s.runtime().dial(ctx, coreName, externalExe, node.ID, node.ConfigJSON, node.XrayConfigJSON, addr)
}

// ShutdownProxyNodes closes all active embedded proxy node transports.
//
//wails:ignore
func (s *Service) ShutdownProxyNodes() {
	s.proxyNodesMu.Lock()
	rt := s.proxyRuntime
	s.proxyNodesMu.Unlock()
	if rt != nil {
		rt.closeAll()
	}
}

func (s *Service) resetProxyNodes() error {
	s.proxyNodesMu.Lock()
	rt := s.proxyRuntime
	if err := os.Remove(s.proxyNodesPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.proxyNodesMu.Unlock()
		return errors.New("重置代理节点失败")
	}
	s.proxyNodes = defaultStoredProxyNodes()
	s.proxyNodesLoad = true
	s.proxyNodesMu.Unlock()
	if rt != nil {
		rt.closeAll()
	}
	return nil
}

func (s *Service) bumpProxyGenAndDeactivateDeleted(removed map[string]struct{}) {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	item, err := s.loadProxyLocked()
	if err != nil {
		s.proxyGen++
		return
	}
	if item.Type == ProxyTypeNode && item.NodeID != "" {
		if _, gone := removed[item.NodeID]; gone {
			item.Type = ProxyOff
			item.NodeID = ""
			if data, err := json.MarshalIndent(item, "", "  "); err == nil {
				data = append(data, '\n')
				_ = storage.Replace(s.proxyPath(), "proxy-*.tmp", func(w io.Writer) error {
					_, err := w.Write(data)
					return err
				})
			}
			s.proxy = item
			s.proxyLoaded = true
		}
	}
	s.proxyGen++
}

func nodeMatchKey(name, protocol, server string, port int) string {
	return name + "\x00" + protocol + "\x00" + server + "\x00" + strconv.Itoa(port)
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

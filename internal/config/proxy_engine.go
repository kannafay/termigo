package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/common/convert"
	"github.com/metacubex/mihomo/constant"
	_ "github.com/metacubex/mihomo/dns" // Initializes resolver.SystemResolver for domain-based proxy servers.
	mlog "github.com/metacubex/mihomo/log"
	"gopkg.in/yaml.v3"
)

func init() {
	mlog.SetLevel(mlog.SILENT)
}

const (
	defaultProxyTestURL  = "http://www.gstatic.com/generate_204"
	maxProxyPayloadBytes = 10 << 20 // 10 MiB
	maxNodesPerSource    = 2000
	maxTotalProxyNodes   = 5000
)

type parsedProxyNode struct {
	Name           string
	Protocol       string
	Server         string
	Port           int
	ConfigJSON     []byte // mihomo config map (optional if Xray-only)
	XrayConfigJSON []byte // xray-core outbound JSON (optional if mihomo-only)
}

var blockedProxyConfigKeys = map[string]struct{}{
	"ca":             {},
	"certificate":    {},
	"private-key":    {},
	"dialer-proxy":   {},
	"interface-name": {},
	"routing-mark":   {},
	"state-dir":      {},
	"planet":         {},
}

var ignoredProxyTypes = map[string]struct{}{
	"":            {},
	"direct":      {},
	"reject":      {},
	"reject-drop": {},
	"pass":        {},
	"compatible":  {},
	"dns":         {},
	"zerotier":    {},
	"easytier":    {},
	"tailscale":   {},
	"openvpn":     {},
}

func parseProxyContent(raw []byte) ([]parsedProxyNode, int, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, 0, errors.New("请输入分享链接或 Clash 配置内容")
	}
	if len(trimmed) > maxProxyPayloadBytes {
		return nil, 0, errors.New("订阅或节点内容过大 (上限 10 MiB)")
	}

	if yamlCandidates := extractYAMLProxies(trimmed); len(yamlCandidates) > 0 {
		return parseYAMLProxyCandidates(yamlCandidates)
	}
	if xrayNodes, skipped, found := extractXrayJSONOutbounds(trimmed); found {
		if len(xrayNodes) == 0 {
			return nil, skipped, errors.New("未解析到可用的代理节点，请检查节点协议和参数格式")
		}
		return xrayNodes, skipped, nil
	}
	if decoded, ok := tryDecodeSubscriptionBase64(trimmed); ok {
		if yamlCandidates := extractYAMLProxies(decoded); len(yamlCandidates) > 0 {
			return parseYAMLProxyCandidates(yamlCandidates)
		}
		if xrayNodes, skipped, found := extractXrayJSONOutbounds(decoded); found {
			if len(xrayNodes) == 0 {
				return nil, skipped, errors.New("未解析到可用的代理节点，请检查节点协议和参数格式")
			}
			return xrayNodes, skipped, nil
		}
		if nodes, skipped, found := parseShareLinkLines(decoded); found {
			if len(nodes) == 0 {
				return nil, skipped, errors.New("未解析到可用的代理节点，请检查节点协议和参数格式")
			}
			return nodes, skipped, nil
		}
	}
	if nodes, skipped, found := parseShareLinkLines(trimmed); found {
		if len(nodes) == 0 {
			return nil, skipped, errors.New("未解析到可用的代理节点，请检查节点协议和参数格式")
		}
		return nodes, skipped, nil
	}
	return nil, 0, errors.New("未识别到可用的代理节点，请检查分享链接或 Clash 配置格式")
}

func parseYAMLProxyCandidates(candidates []map[string]any) ([]parsedProxyNode, int, error) {
	nodes := make([]parsedProxyNode, 0, min(len(candidates), maxNodesPerSource))
	skipped := 0
	for _, rawItem := range candidates {
		if len(nodes) >= maxNodesPerSource {
			skipped++
			continue
		}
		node, ok := validateCandidateProxy(rawItem)
		if !ok {
			skipped++
			continue
		}
		nodes = append(nodes, node)
	}
	if len(nodes) == 0 {
		return nil, skipped, errors.New("未解析到可用的代理节点，请检查节点协议和参数格式")
	}
	return nodes, skipped, nil
}

func parseShareLinkLines(data []byte) ([]parsedProxyNode, int, bool) {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	rawLinks := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.Contains(line, "://") {
			rawLinks = append(rawLinks, line)
		}
	}
	if len(rawLinks) == 0 {
		return nil, 0, false
	}

	nodes := make([]parsedProxyNode, 0, min(len(rawLinks), maxNodesPerSource))
	skipped := 0
	for _, line := range rawLinks {
		if len(nodes) >= maxNodesPerSource {
			skipped++
			continue
		}
		xrayNode, hasXray := parseXrayShareLink(line)

		var mihomoNode parsedProxyNode
		hasMihomo := false
		if converted, err := convert.ConvertsV2Ray([]byte(line)); err == nil && len(converted) > 0 {
			if cand, ok := validateMihomoCandidate(converted[0]); ok {
				mihomoNode = cand
				hasMihomo = true
			}
		}

		switch {
		case hasXray && hasMihomo:
			mihomoNode.XrayConfigJSON = xrayNode.XrayConfigJSON
			if mihomoNode.Name == "" {
				mihomoNode.Name = xrayNode.Name
			}
			nodes = append(nodes, mihomoNode)
		case hasXray:
			nodes = append(nodes, parsedProxyNode{
				Name:           xrayNode.Name,
				Protocol:       xrayNode.Protocol,
				Server:         xrayNode.Server,
				Port:           xrayNode.Port,
				XrayConfigJSON: xrayNode.XrayConfigJSON,
			})
		case hasMihomo:
			nodes = append(nodes, mihomoNode)
		default:
			skipped++
		}
	}
	return nodes, skipped, true
}

func extractYAMLProxies(data []byte) []map[string]any {
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(data, &doc); err == nil && len(doc.Proxies) > 0 {
		return doc.Proxies
	}
	var list []map[string]any
	if err := yaml.Unmarshal(data, &list); err == nil && len(list) > 0 {
		for _, item := range list {
			if looksLikeProxyMap(item) {
				return list
			}
		}
	}
	var single map[string]any
	if err := yaml.Unmarshal(data, &single); err == nil && looksLikeProxyMap(single) {
		return []map[string]any{single}
	}
	return nil
}

func looksLikeProxyMap(m map[string]any) bool {
	if len(m) == 0 {
		return false
	}
	kind := strings.ToLower(strings.TrimSpace(extractString(m["type"])))
	server := strings.TrimSpace(extractString(m["server"]))
	return kind != "" && server != ""
}

func tryDecodeSubscriptionBase64(data []byte) ([]byte, bool) {
	if bytes.Contains(data, []byte("://")) {
		return nil, false
	}
	compact := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, string(data))
	if len(compact) < 8 {
		return nil, false
	}
	decoded, err := convert.TryDecodeBase64(compact)
	if err != nil || len(decoded) == 0 || !utf8.Valid(decoded) {
		return nil, false
	}
	decoded = bytes.TrimSpace(bytes.TrimPrefix(decoded, []byte{0xEF, 0xBB, 0xBF}))
	if bytes.Contains(decoded, []byte("://")) ||
		bytes.Contains(decoded, []byte("proxies:")) ||
		((bytes.HasPrefix(decoded, []byte("{")) || bytes.HasPrefix(decoded, []byte("["))) &&
			(bytes.Contains(decoded, []byte(`"outbounds"`)) || bytes.Contains(decoded, []byte(`"protocol"`)))) {
		return decoded, true
	}
	return nil, false
}

func validateMihomoCandidate(raw map[string]any) (parsedProxyNode, bool) {
	if len(raw) == 0 {
		return parsedProxyNode{}, false
	}
	cfg := sanitizeProxyMap(raw)
	if len(cfg) == 0 {
		return parsedProxyNode{}, false
	}
	rawType := strings.ToLower(strings.TrimSpace(extractString(cfg["type"])))
	if _, ignored := ignoredProxyTypes[rawType]; ignored {
		return parsedProxyNode{}, false
	}
	server := cleanProxyAddress(extractString(cfg["server"]))
	if server == "" {
		return parsedProxyNode{}, false
	}
	port := extractPort(cfg["port"])
	name := sanitizeNodeName(extractString(cfg["name"]), server, port)
	cfg["name"] = name

	p, err := safeParseProxy(cloneMap(cfg))
	if err != nil || p == nil {
		return parsedProxyNode{}, false
	}
	protocol := normalizeProtocol(rawType, p.Type().String())
	_ = p.Close()

	encoded, err := json.Marshal(cfg)
	if err != nil {
		return parsedProxyNode{}, false
	}
	return parsedProxyNode{
		Name:       name,
		Protocol:   protocol,
		Server:     server,
		Port:       port,
		ConfigJSON: encoded,
	}, true
}

func validateCandidateProxy(raw map[string]any) (parsedProxyNode, bool) {
	if len(raw) == 0 {
		return parsedProxyNode{}, false
	}
	cfg := sanitizeProxyMap(raw)
	if len(cfg) == 0 {
		return parsedProxyNode{}, false
	}
	node, ok := validateMihomoCandidate(raw)
	if ok {
		if xrayJSON, xrayOK := clashMapToXrayOutbound(cfg); xrayOK {
			node.XrayConfigJSON = xrayJSON
		}
		return node, true
	}
	rawType := strings.ToLower(strings.TrimSpace(extractString(cfg["type"])))
	if _, ignored := ignoredProxyTypes[rawType]; ignored {
		return parsedProxyNode{}, false
	}
	server := cleanProxyAddress(extractString(cfg["server"]))
	if server == "" {
		return parsedProxyNode{}, false
	}
	port := extractPort(cfg["port"])
	xrayJSON, xrayOK := clashMapToXrayOutbound(cfg)
	if !xrayOK {
		return parsedProxyNode{}, false
	}
	return parsedProxyNode{
		Name:           sanitizeNodeName(extractString(cfg["name"]), server, port),
		Protocol:       normalizeProtocol(rawType, rawType),
		Server:         server,
		Port:           port,
		XrayConfigJSON: xrayJSON,
	}, true
}

func safeParseProxy(cfg map[string]any) (p constant.Proxy, err error) {
	defer func() {
		if r := recover(); r != nil {
			p = nil
			err = fmt.Errorf("代理节点配置无效: %v", r)
		}
	}()
	return adapter.ParseProxy(cfg)
}

func normalizeProxyConfigKey(k string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(k)), "_", "-")
}

func sanitizeProxyMap(in map[string]any) map[string]any {
	allowWireGuardKey := strings.EqualFold(strings.TrimSpace(extractString(in["type"])), "wireguard")
	return sanitizeProxyMapInner(in, allowWireGuardKey)
}

func sanitizeProxyMapInner(in map[string]any, allowWireGuardKey bool) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		norm := normalizeProxyConfigKey(k)
		if _, blocked := blockedProxyConfigKeys[norm]; blocked {
			if !(allowWireGuardKey && norm == "private-key") {
				continue
			}
		}
		out[k] = sanitizeProxyValue(v)
	}
	return out
}

func sanitizeProxyValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return sanitizeProxyMapInner(val, false)
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			ks := fmt.Sprint(k)
			if _, blocked := blockedProxyConfigKeys[normalizeProxyConfigKey(ks)]; blocked {
				continue
			}
			out[ks] = sanitizeProxyValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = sanitizeProxyValue(item)
		}
		return out
	default:
		return v
	}
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	maps.Copy(out, in)
	for k, v := range out {
		switch val := v.(type) {
		case map[string]any:
			out[k] = cloneMap(val)
		case []any:
			cp := make([]any, len(val))
			for i, item := range val {
				if sub, ok := item.(map[string]any); ok {
					cp[i] = cloneMap(sub)
				} else {
					cp[i] = item
				}
			}
			out[k] = cp
		}
	}
	return out
}

func extractString(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case uint64:
		return strconv.FormatUint(val, 10)
	case float64:
		return strconv.FormatInt(int64(val), 10)
	default:
		return ""
	}
}

func extractPort(v any) int {
	switch val := v.(type) {
	case int:
		if val > 0 && val <= 65535 {
			return val
		}
	case int64:
		if val > 0 && val <= 65535 {
			return int(val)
		}
	case uint64:
		if val > 0 && val <= 65535 {
			return int(val)
		}
	case float64:
		n := int(val)
		if n > 0 && n <= 65535 {
			return n
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && n > 0 && n <= 65535 {
			return n
		}
	}
	return 0
}

func sanitizeNodeName(name, server string, port int) string {
	cleaned := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if cleaned == "" {
		if port > 0 {
			cleaned = net.JoinHostPort(server, strconv.Itoa(port))
		} else {
			cleaned = server
		}
	}
	runes := []rune(cleaned)
	if len(runes) > 120 {
		cleaned = string(runes[:120])
	}
	return cleaned
}

func normalizeProtocol(rawType, adapterType string) string {
	switch strings.ToLower(strings.TrimSpace(rawType)) {
	case "vless":
		return "vless"
	case "vmess":
		return "vmess"
	case "trojan":
		return "trojan"
	case "ss", "shadowsocks":
		return "ss"
	case "ssr", "shadowsocksr":
		return "ssr"
	case "hysteria":
		return "hysteria"
	case "hysteria2", "hy2":
		return "hysteria2"
	case "tuic":
		return "tuic"
	case "socks", "socks5", "socks5h":
		return "socks5"
	case "http", "https":
		return "http"
	case "anytls":
		return "anytls"
	case "mieru", "mierus":
		return "mieru"
	case "wireguard":
		return "wireguard"
	case "ssh":
		return "ssh"
	}
	lower := strings.ToLower(strings.TrimSpace(adapterType))
	switch lower {
	case "shadowsocks":
		return "ss"
	case "shadowsocksr":
		return "ssr"
	default:
		if lower != "" {
			return lower
		}
		return rawType
	}
}

type cachedProxyEntry struct {
	hash  [32]byte
	proxy constant.Proxy
}

type proxyNodeRuntime struct {
	mu       sync.Mutex
	gen      uint64
	entries  map[string]cachedProxyEntry
	xray     *xrayNodeRuntime
	external *externalCoreManager
}

func newProxyNodeRuntime() *proxyNodeRuntime {
	return &proxyNodeRuntime{
		entries:  make(map[string]cachedProxyEntry),
		xray:     newXrayNodeRuntime(),
		external: newExternalCoreManager(),
	}
}

func buildMihomoProxy(configJSON []byte) (constant.Proxy, error) {
	var cfg map[string]any
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return nil, errors.New("代理节点配置损坏")
	}
	cfg = sanitizeProxyMap(cfg)
	proxy, err := safeParseProxy(cfg)
	if err != nil {
		return nil, errors.New("无法初始化代理节点")
	}
	return proxy, nil
}

func (r *proxyNodeRuntime) getCachedMihomo(nodeID string, sum [32]byte) constant.Proxy {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.entries[nodeID]; ok && existing.hash == sum {
		return existing.proxy
	}
	return nil
}

func (r *proxyNodeRuntime) getOrCreateMihomo(nodeID string, configJSON []byte) (constant.Proxy, error) {
	sum := sha256.Sum256(configJSON)

	r.mu.Lock()
	gen := r.gen
	if existing, ok := r.entries[nodeID]; ok && existing.hash == sum {
		r.mu.Unlock()
		return existing.proxy, nil
	}
	r.mu.Unlock()

	proxy, err := buildMihomoProxy(configJSON)
	if err != nil {
		return nil, err
	}

	var replaced constant.Proxy
	r.mu.Lock()
	if r.gen != gen {
		r.mu.Unlock()
		_ = proxy.Close()
		return nil, errors.New("代理运行环境已重置")
	}
	if existing, ok := r.entries[nodeID]; ok {
		if existing.hash == sum {
			r.mu.Unlock()
			_ = proxy.Close()
			return existing.proxy, nil
		}
		replaced = existing.proxy
	}
	r.entries[nodeID] = cachedProxyEntry{hash: sum, proxy: proxy}
	r.mu.Unlock()

	if replaced != nil {
		_ = replaced.Close()
	}
	return proxy, nil
}

func (r *proxyNodeRuntime) dial(ctx context.Context, coreName, externalExe, nodeID string, mihomoJSON, xrayJSON []byte, addr string) (net.Conn, error) {
	useXray := (coreName == ProxyCoreXray && len(xrayJSON) > 0) || (len(mihomoJSON) == 0 && len(xrayJSON) > 0)
	if useXray {
		if externalExe != "" {
			return r.external.dial(ctx, ProxyCoreXray, externalExe, nodeID, xrayJSON, addr)
		}
		return r.xray.dial(ctx, nodeID, xrayJSON, addr)
	}
	if len(mihomoJSON) == 0 {
		return nil, errors.New("代理节点配置损坏")
	}
	if externalExe != "" {
		return r.external.dial(ctx, ProxyCoreMihomo, externalExe, nodeID, mihomoJSON, addr)
	}
	p, err := r.getOrCreateMihomo(nodeID, mihomoJSON)
	if err != nil {
		return nil, err
	}
	meta := constant.Metadata{NetWork: constant.TCP}
	if err := meta.SetRemoteAddress(addr); err != nil {
		return nil, errors.New("目标地址格式无效")
	}
	return p.DialContext(ctx, &meta)
}

func (r *proxyNodeRuntime) urlTest(ctx context.Context, coreName, externalExe, nodeID string, mihomoJSON, xrayJSON []byte, testURL string) (int, error) {
	useXray := (coreName == ProxyCoreXray && len(xrayJSON) > 0) || (len(mihomoJSON) == 0 && len(xrayJSON) > 0)
	if useXray {
		if externalExe != "" {
			return r.external.urlTest(ctx, ProxyCoreXray, externalExe, nodeID, xrayJSON, testURL)
		}
		return r.xray.urlTest(ctx, nodeID, xrayJSON, testURL)
	}
	if len(mihomoJSON) == 0 {
		return 0, errors.New("代理节点配置损坏")
	}
	if externalExe != "" {
		return r.external.urlTest(ctx, ProxyCoreMihomo, externalExe, nodeID, mihomoJSON, testURL)
	}
	// Reuse an already-cached active proxy, otherwise use a temporary instance
	// so batch speed tests never retain thousands of live proxy runtimes.
	sum := sha256.Sum256(mihomoJSON)
	p := r.getCachedMihomo(nodeID, sum)
	if p == nil {
		created, err := buildMihomoProxy(mihomoJSON)
		if err != nil {
			return 0, err
		}
		defer created.Close()
		p = created
	}
	delay, err := p.URLTest(ctx, testURL, nil)
	if err != nil {
		return 0, err
	}
	ms := int(delay)
	if ms < 1 {
		ms = 1
	}
	return ms, nil
}

func (r *proxyNodeRuntime) evict(ids ...string) {
	if len(ids) == 0 {
		return
	}
	var toClose []constant.Proxy
	r.mu.Lock()
	r.gen++
	for _, id := range ids {
		if entry, ok := r.entries[id]; ok {
			toClose = append(toClose, entry.proxy)
			delete(r.entries, id)
		}
	}
	r.mu.Unlock()
	for _, p := range toClose {
		_ = p.Close()
	}
	r.xray.evict(ids...)
	r.external.evictNodes(ids...)
}

func (r *proxyNodeRuntime) evictCore(coreName string) {
	if coreName == ProxyCoreMihomo {
		r.mu.Lock()
		r.gen++
		toClose := make([]constant.Proxy, 0, len(r.entries))
		for _, entry := range r.entries {
			toClose = append(toClose, entry.proxy)
		}
		clear(r.entries)
		r.mu.Unlock()
		for _, p := range toClose {
			_ = p.Close()
		}
	} else if coreName == ProxyCoreXray {
		r.xray.closeAll()
	}
	r.external.evictCore(coreName)
}

func (r *proxyNodeRuntime) closeAll() {
	r.mu.Lock()
	r.gen++
	toClose := make([]constant.Proxy, 0, len(r.entries))
	for _, entry := range r.entries {
		toClose = append(toClose, entry.proxy)
	}
	clear(r.entries)
	r.mu.Unlock()
	for _, p := range toClose {
		_ = p.Close()
	}
	r.xray.closeAll()
	r.external.closeAll()
}

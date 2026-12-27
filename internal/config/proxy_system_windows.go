//go:build windows

package config

import (
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// SystemProxyInfo describes the currently detected OS or environment proxy.
// Credentials (if any exist in environment variables) never cross the Wails RPC boundary.
type SystemProxyInfo struct {
	Enabled  bool   `json:"enabled"`
	Type     string `json:"type,omitempty"` // "http" | "socks5"
	Address  string `json:"address,omitempty"`
	Port     int    `json:"port,omitempty"`
	Source   string `json:"source,omitempty"` // "windows" | "env"
	Override string `json:"override,omitempty"`
}

type systemProxyEndpoint struct {
	Type     string // ProxyHTTP | ProxySOCKS5
	Address  string
	Port     int
	User     string
	Password string
}

type rawSystemProxy struct {
	Enabled    bool
	Source     string // "windows" | "env"
	Default    *systemProxyEndpoint
	HTTP       *systemProxyEndpoint
	HTTPS      *systemProxyEndpoint
	SOCKS      *systemProxyEndpoint
	Override   string
	EnvNoProxy string
}

func (r rawSystemProxy) pick(forSSH bool) (systemProxyEndpoint, bool) {
	if forSSH {
		return r.pickOrder(r.SOCKS, r.HTTPS, r.HTTP, r.Default)
	}
	return r.pickOrder(r.HTTPS, r.HTTP, r.Default, r.SOCKS)
}

func (r rawSystemProxy) pickForScheme(scheme string) (systemProxyEndpoint, bool) {
	if strings.EqualFold(scheme, "http") {
		return r.pickOrder(r.HTTP, r.Default, r.HTTPS, r.SOCKS)
	}
	return r.pickOrder(r.HTTPS, r.HTTP, r.Default, r.SOCKS)
}

func (r rawSystemProxy) pickOrder(order ...*systemProxyEndpoint) (systemProxyEndpoint, bool) {
	if !r.Enabled {
		return systemProxyEndpoint{}, false
	}
	for _, ep := range order {
		if ep != nil && ep.Address != "" && ep.Port > 0 {
			return *ep, true
		}
	}
	return systemProxyEndpoint{}, false
}

func (r rawSystemProxy) shouldBypass(targetHost string) bool {
	if targetHost == "" {
		return false
	}
	if r.Source == "env" {
		return matchEnvNoProxy(targetHost, r.EnvNoProxy)
	}
	return matchWindowsProxyOverride(targetHost, r.Override)
}

func (r rawSystemProxy) info() SystemProxyInfo {
	ep, ok := r.pick(false)
	if !ok {
		return SystemProxyInfo{}
	}
	override := r.Override
	if r.Source == "env" {
		override = r.EnvNoProxy
	}
	return SystemProxyInfo{
		Enabled:  true,
		Type:     ep.Type,
		Address:  ep.Address,
		Port:     ep.Port,
		Source:   r.Source,
		Override: strings.TrimSpace(override),
	}
}

func (s *Service) readSystemProxy() rawSystemProxy {
	if s.systemProxyReader != nil {
		return s.systemProxyReader()
	}
	return readWindowsSystemProxy()
}

// GetSystemProxy inspects Windows Internet Settings (with env fallback) and returns
// the currently active system proxy endpoint without exposing any credentials.
func (s *Service) GetSystemProxy() (SystemProxyInfo, error) {
	return s.readSystemProxy().info(), nil
}

func (s *Service) resolveSystemProxyForTarget(forSSH bool, targetHost string, bypassLocal bool) (ResolvedProxy, bool) {
	if bypassLocal && IsLocalAddress(targetHost) {
		return ResolvedProxy{}, false
	}
	raw := s.readSystemProxy()
	if !raw.Enabled || raw.shouldBypass(targetHost) {
		return ResolvedProxy{}, false
	}
	ep, ok := raw.pick(forSSH)
	if !ok {
		return ResolvedProxy{}, false
	}
	return ResolvedProxy{
		Type:     ep.Type,
		Address:  ep.Address,
		Port:     ep.Port,
		User:     ep.User,
		Password: ep.Password,
	}, true
}

func readWindowsSystemProxy() rawSystemProxy {
	if raw, ok := readWindowsRegistryProxy(); ok {
		return raw
	}
	if raw, ok := readEnvSystemProxy(); ok {
		return raw
	}
	return rawSystemProxy{}
}

func readWindowsRegistryProxy() (rawSystemProxy, bool) {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return rawSystemProxy{}, false
	}
	defer key.Close()

	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return rawSystemProxy{}, false
	}
	server, _, err := key.GetStringValue("ProxyServer")
	if err != nil || strings.TrimSpace(server) == "" {
		return rawSystemProxy{}, false
	}
	override, _, _ := key.GetStringValue("ProxyOverride")
	return parseWindowsProxyServer(server, override)
}

func parseWindowsProxyServer(server, override string) (rawSystemProxy, bool) {
	server = strings.TrimSpace(server)
	if server == "" {
		return rawSystemProxy{}, false
	}
	out := rawSystemProxy{
		Source:   "windows",
		Override: strings.TrimSpace(override),
	}

	if !strings.Contains(server, "=") {
		if ep, ok := parseProxyEndpointSpec(server, ProxyHTTP); ok {
			out.Enabled = true
			out.Default = &ep
			return out, true
		}
		return rawSystemProxy{}, false
	}

	for _, part := range strings.Split(server, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		proto, rawTarget, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		proto = strings.ToLower(strings.TrimSpace(proto))
		rawTarget = strings.TrimSpace(rawTarget)
		switch proto {
		case "http":
			if ep, parsed := parseProxyEndpointSpec(rawTarget, ProxyHTTP); parsed {
				out.HTTP = &ep
				out.Enabled = true
			}
		case "https":
			if ep, parsed := parseProxyEndpointSpec(rawTarget, ProxyHTTP); parsed {
				out.HTTPS = &ep
				out.Enabled = true
			}
		case "socks", "socks5":
			if ep, parsed := parseProxyEndpointSpec(rawTarget, ProxySOCKS5); parsed {
				out.SOCKS = &ep
				out.Enabled = true
			}
		}
	}
	return out, out.Enabled
}

func readEnvSystemProxy() (rawSystemProxy, bool) {
	getEnv := func(names ...string) string {
		for _, name := range names {
			if v := strings.TrimSpace(os.Getenv(name)); v != "" {
				return v
			}
		}
		return ""
	}
	out := rawSystemProxy{
		Source:     "env",
		EnvNoProxy: getEnv("NO_PROXY", "no_proxy"),
	}
	if v := getEnv("HTTPS_PROXY", "https_proxy"); v != "" {
		if ep, ok := parseProxyEndpointSpec(v, ProxyHTTP); ok {
			out.HTTPS = &ep
			out.Enabled = true
		}
	}
	if v := getEnv("HTTP_PROXY", "http_proxy"); v != "" {
		if ep, ok := parseProxyEndpointSpec(v, ProxyHTTP); ok {
			out.HTTP = &ep
			out.Enabled = true
		}
	}
	if v := getEnv("ALL_PROXY", "all_proxy"); v != "" {
		if ep, ok := parseProxyEndpointSpec(v, ProxySOCKS5); ok {
			if ep.Type == ProxySOCKS5 {
				out.SOCKS = &ep
			} else {
				out.Default = &ep
			}
			out.Enabled = true
		}
	}
	return out, out.Enabled
}

func parseProxyEndpointSpec(raw, defaultType string) (systemProxyEndpoint, bool) {
	spec := strings.TrimSpace(raw)
	if spec == "" {
		return systemProxyEndpoint{}, false
	}

	kind := defaultType
	if !strings.Contains(spec, "://") {
		prefix := "http://"
		if defaultType == ProxySOCKS5 {
			prefix = "socks5://"
		}
		spec = prefix + spec
	}
	u, err := url.Parse(spec)
	if err != nil || u.Host == "" {
		return systemProxyEndpoint{}, false
	}

	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		kind = ProxyHTTP
	case "socks", "socks5", "socks5h":
		kind = ProxySOCKS5
	default:
		return systemProxyEndpoint{}, false
	}

	host := cleanProxyAddress(u.Hostname())
	if !validProxyAddress(host) {
		return systemProxyEndpoint{}, false
	}
	portStr := u.Port()
	var port int
	if portStr == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = 443
		case "socks", "socks5", "socks5h":
			port = 1080
		default:
			port = 80
		}
	} else {
		p, convErr := strconv.Atoi(portStr)
		if convErr != nil || p < 1 || p > 65535 {
			return systemProxyEndpoint{}, false
		}
		port = p
	}

	var user, pass string
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}

	return systemProxyEndpoint{
		Type:     kind,
		Address:  host,
		Port:     port,
		User:     user,
		Password: pass,
	}, true
}

func stripRuleHostPort(rule string) string {
	if strings.HasPrefix(rule, "[") {
		if h, _, err := net.SplitHostPort(rule); err == nil {
			return h
		}
		return strings.TrimSuffix(strings.TrimPrefix(rule, "["), "]")
	}
	if strings.Count(rule, ":") == 1 {
		if h, _, err := net.SplitHostPort(rule); err == nil {
			return h
		}
	}
	return rule
}

func matchWindowsProxyOverride(targetHost, override string) bool {
	if strings.TrimSpace(override) == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(cleanProxyAddress(targetHost), "."))
	if host == "" {
		return false
	}
	_, isIP := parseUnmappedIP(host)
	for _, entry := range strings.Split(override, ";") {
		rule := strings.ToLower(strings.TrimSpace(entry))
		if rule == "" {
			continue
		}
		if rule == "<local>" {
			// <local> matches dotless hostnames (not public IPv6 literals) and local addresses.
			if (!isIP && !strings.Contains(host, ".")) || IsLocalAddress(host) {
				return true
			}
			continue
		}
		// Strip optional scheme or port from Windows override entries like "http://127.*" or "[::1]:8080".
		if idx := strings.Index(rule, "://"); idx >= 0 {
			rule = rule[idx+3:]
		}
		rule = stripRuleHostPort(rule)
		if globMatch(rule, host) {
			return true
		}
	}
	return false
}

func matchEnvNoProxy(targetHost, noProxy string) bool {
	if strings.TrimSpace(noProxy) == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(cleanProxyAddress(targetHost), "."))
	if host == "" {
		return false
	}
	targetIP, hasIP := parseUnmappedIP(host)
	for _, entry := range strings.Split(noProxy, ",") {
		rule := strings.ToLower(strings.TrimSpace(entry))
		if rule == "" {
			continue
		}
		if rule == "*" {
			return true
		}
		if hasIP {
			if prefix, err := netip.ParsePrefix(rule); err == nil && prefix.Contains(targetIP) {
				return true
			}
		}
		rule = stripRuleHostPort(rule)
		rule = strings.TrimSuffix(rule, ".")
		if strings.HasPrefix(rule, ".") {
			bare := rule[1:]
			if host == bare || strings.HasSuffix(host, rule) {
				return true
			}
			continue
		}
		if host == rule || strings.HasSuffix(host, "."+rule) {
			return true
		}
	}
	return false
}

func parseUnmappedIP(host string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.Unmap(), true
}

func globMatch(pattern, s string) bool {
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		if pi < len(pattern) && (pattern[pi] == '?' || pattern[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

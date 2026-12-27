//go:build windows

package config

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestParseWindowsProxyServerAndOverrides(t *testing.T) {
	// Plain mixed-port format written by Clash / v2rayN / Windows Settings.
	raw, ok := parseWindowsProxyServer("127.0.0.1:7897", "localhost;127.*;192.168.*;*.corp.internal;<local>")
	if !ok || !raw.Enabled {
		t.Fatalf("expected enabled proxy, got %+v", raw)
	}
	epHTTP, ok := raw.pick(false)
	if !ok || epHTTP.Type != ProxyHTTP || epHTTP.Address != "127.0.0.1" || epHTTP.Port != 7897 {
		t.Fatalf("unexpected HTTP endpoint: %+v %v", epHTTP, ok)
	}
	epSSH, ok := raw.pick(true)
	if !ok || epSSH.Type != ProxyHTTP || epSSH.Address != "127.0.0.1" || epSSH.Port != 7897 {
		t.Fatalf("unexpected SSH endpoint: %+v %v", epSSH, ok)
	}
	for _, bypassed := range []string{"localhost", "127.0.0.1", "192.168.10.2", "api.corp.internal", "intranet"} {
		if !raw.shouldBypass(bypassed) {
			t.Errorf("expected %q bypassed by Windows ProxyOverride", bypassed)
		}
	}
	for _, proxied := range []string{"github.com", "104.233.234.81", "mycorp.internal.com"} {
		if raw.shouldBypass(proxied) {
			t.Errorf("expected %q NOT bypassed by Windows ProxyOverride", proxied)
		}
	}

	// Per-protocol map prefers HTTPS/HTTP for web and SOCKS5 for SSH.
	multi, ok := parseWindowsProxyServer("http=127.0.0.1:8080;https=127.0.0.1:8443;socks=[::1]:10808", "")
	if !ok {
		t.Fatal("expected multi-protocol proxy parsed")
	}
	if ep, ok := multi.pick(false); !ok || ep.Type != ProxyHTTP || ep.Port != 8443 {
		t.Fatalf("expected https entry for web, got %+v %v", ep, ok)
	}
	if ep, ok := multi.pick(true); !ok || ep.Type != ProxySOCKS5 || ep.Address != "::1" || ep.Port != 10808 {
		t.Fatalf("expected socks entry for SSH, got %+v %v", ep, ok)
	}

	// Env NO_PROXY CIDR and suffix matching.
	if !matchEnvNoProxy("10.20.30.40", "10.0.0.0/8,.internal.dev") {
		t.Fatal("expected CIDR match in NO_PROXY")
	}
	if !matchEnvNoProxy("api.internal.dev", "10.0.0.0/8,.internal.dev") {
		t.Fatal("expected subdomain match in NO_PROXY")
	}
	if matchEnvNoProxy("example.com", "10.0.0.0/8,.internal.dev") {
		t.Fatal("unexpected NO_PROXY match for example.com")
	}
}

func TestSystemProxyResolveAppTransportAndTestProxy(t *testing.T) {
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer proxySrv.Close()
	pu, _ := url.Parse(proxySrv.URL)
	pPort, _ := strconv.Atoi(pu.Port())

	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)

	var current rawSystemProxy
	svc.systemProxyReader = func() rawSystemProxy { return current }

	// Save global proxy as System Proxy.
	saved, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxySystem,
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: false,
		},
	})
	if err != nil || saved.Type != ProxySystem {
		t.Fatalf("SaveProxy(system): %+v %v", saved, err)
	}

	// 1) When system proxy is off: GetSystemProxy reports disabled, ResolveSSHProxy returns false, TestProxy errors clearly.
	info, err := svc.GetSystemProxy()
	if err != nil || info.Enabled {
		t.Fatalf("expected disabled system proxy info, got %+v %v", info, err)
	}
	if _, ok, err := svc.ResolveSSHProxy("104.233.234.81"); err != nil || ok {
		t.Fatalf("expected direct SSH when system proxy disabled, got ok=%v err=%v", ok, err)
	}
	if _, err := svc.TestProxy(context.Background(), ProxyUpdate{ProxyConfig: ProxyConfig{Type: ProxySystem}}); err == nil {
		t.Fatal("expected TestProxy(system) error when system proxy disabled")
	}

	// 2) Turn system proxy on dynamically without re-saving Termigo config.
	current, _ = parseWindowsProxyServer("127.0.0.1:"+strconv.Itoa(pPort), "*.bypass.test")
	info, err = svc.GetSystemProxy()
	if err != nil || !info.Enabled || info.Type != ProxyHTTP || info.Port != pPort || info.Source != "windows" {
		t.Fatalf("unexpected enabled system proxy info: %+v %v", info, err)
	}
	resolved, ok, err := svc.ResolveSSHProxy("104.233.234.81")
	if err != nil || !ok || resolved.Type != ProxyHTTP || resolved.Port != pPort {
		t.Fatalf("ResolveSSHProxy(remote) failed: %+v ok=%v err=%v", resolved, ok, err)
	}
	if _, ok, err := svc.ResolveSSHProxy("api.bypass.test"); err != nil || ok {
		t.Fatalf("expected ProxyOverride host bypassed, got ok=%v err=%v", ok, err)
	}

	// TestProxy succeeds against live system proxy endpoint.
	ms, err := svc.TestProxy(context.Background(), ProxyUpdate{ProxyConfig: ProxyConfig{Type: ProxySystem}})
	if err != nil || ms < 1 {
		t.Fatalf("TestProxy(system) failed: ms=%d err=%v", ms, err)
	}

	// AppTransport routes through the live system proxy dynamically.
	resp, err := (&http.Client{Transport: svc.AppTransport()}).Get("http://example.invalid/check")
	if err != nil {
		t.Fatalf("AppTransport via system proxy failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || proxyHits.Load() < 1 {
		t.Fatalf("expected request routed via system proxy: status=%d hits=%d", resp.StatusCode, proxyHits.Load())
	}
}

func TestSystemProxyIPv6OverrideAndSchemePicking(t *testing.T) {
	// <local> must bypass unqualified hostnames and local IPs, never public IPv6 literals.
	if matchWindowsProxyOverride("2606:4700:4700::1111", "<local>") {
		t.Fatal("<local> must not bypass public IPv6 literal")
	}
	if matchWindowsProxyOverride("[2001:4860:4860::8888]", "<local>") {
		t.Fatal("<local> must not bypass bracketed public IPv6 literal")
	}
	if !matchWindowsProxyOverride("intranet", "<local>") {
		t.Fatal("<local> should bypass unqualified hostname")
	}
	if !matchWindowsProxyOverride("::1", "<local>") {
		t.Fatal("<local> should bypass IPv6 loopback")
	}

	// Bracketed IPv6-with-port rules must match in both Windows ProxyOverride and NO_PROXY.
	if !matchWindowsProxyOverride("2001:db8::1", "[2001:db8::1]:22") {
		t.Fatal("expected bracketed IPv6:port match in Windows ProxyOverride")
	}
	if !matchEnvNoProxy("2001:db8::1", "[2001:db8::1]:22") {
		t.Fatal("expected bracketed IPv6:port match in NO_PROXY")
	}

	// Per-scheme system proxy selection should use http= for http:// and https= for https://.
	raw, ok := parseWindowsProxyServer("http=127.0.0.1:8080;https=127.0.0.1:8443", "")
	if !ok {
		t.Fatal("failed to parse per-scheme system proxy")
	}
	if ep, ok := raw.pickForScheme("http"); !ok || ep.Port != 8080 {
		t.Fatalf("expected port 8080 for http scheme, got %+v ok=%v", ep, ok)
	}
	if ep, ok := raw.pickForScheme("https"); !ok || ep.Port != 8443 {
		t.Fatalf("expected port 8443 for https scheme, got %+v ok=%v", ep, ok)
	}
}

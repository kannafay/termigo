package config

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsLocalAddress(t *testing.T) {
	local := []string{
		"localhost",
		"LOCALHOST.",
		"api.localhost",
		"nas.local",
		"127.0.0.1",
		"127.1.2.3",
		"10.0.0.1",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.1.10",
		"169.254.1.2",
		"0.0.0.0",
		"::1",
		"[::1]",
		"fe80::1",
		"fd12:3456::1",
	}
	for _, host := range local {
		if !IsLocalAddress(host) {
			t.Errorf("expected local address: %q", host)
		}
	}
	remote := []string{
		"",
		"example.com",
		"github.com",
		"1.1.1.1",
		"8.8.8.8",
		"172.15.255.254",
		"172.32.0.1",
		"104.233.234.81",
		"2001:4860:4860::8888",
	}
	for _, host := range remote {
		if IsLocalAddress(host) {
			t.Errorf("expected non-local address: %q", host)
		}
	}
}

func TestGlobalProxyPersistenceAndDPAPI(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)

	initial, err := svc.GetProxy()
	if err != nil {
		t.Fatal(err)
	}
	if initial.Type != ProxyOff || !initial.ApplyApp || !initial.ApplySSH || !initial.BypassLocal || initial.HasPassword {
		t.Fatalf("unexpected defaults: %+v", initial)
	}

	saved, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxySOCKS5,
			Address:     " [::1] ",
			Port:        10808,
			User:        " proxy-user ",
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: true,
		},
		PasswordAction: "store",
		Password:       "super-secret-proxy-pass",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Type != ProxySOCKS5 || saved.Address != "::1" || saved.Port != 10808 || saved.User != "proxy-user" || !saved.HasPassword {
		t.Fatalf("unexpected saved config: %+v", saved)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "proxy.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("super-secret-proxy-pass")) {
		t.Fatal("plaintext proxy password leaked into proxy.json")
	}

	// Reload from disk in a fresh Service instance.
	reloaded := New(Profile{Directory: dir}, nil)
	resolved, ok, err := reloaded.ResolveSSHProxy("104.233.234.81")
	if err != nil || !ok {
		t.Fatalf("ResolveSSHProxy remote: ok=%v err=%v", ok, err)
	}
	if resolved.Type != ProxySOCKS5 || resolved.Address != "::1" || resolved.Port != 10808 || resolved.User != "proxy-user" || resolved.Password != "super-secret-proxy-pass" {
		t.Fatalf("unexpected resolved proxy: %+v", resolved)
	}

	// Local address is bypassed when BypassLocal is enabled.
	if _, ok, err := reloaded.ResolveSSHProxy("192.168.1.10"); err != nil || ok {
		t.Fatalf("expected LAN address to bypass global proxy: ok=%v err=%v", ok, err)
	}

	// Disabling ApplySSH stops resolving SSH proxies without erasing the saved endpoint.
	_, err = reloaded.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxySOCKS5,
			Address:     "::1",
			Port:        10808,
			User:        "proxy-user",
			ApplyApp:    true,
			ApplySSH:    false,
			BypassLocal: false,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := reloaded.ResolveSSHProxy("104.233.234.81"); err != nil || ok {
		t.Fatalf("expected SSH proxy disabled when ApplySSH=false: ok=%v err=%v", ok, err)
	}

	// Clearing password removes HasPassword.
	cleared, err := reloaded.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxySOCKS5,
			Address:     "::1",
			Port:        10808,
			User:        "proxy-user",
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: false,
		},
		PasswordAction: "clear",
	})
	if err != nil || cleared.HasPassword {
		t.Fatalf("expected password cleared: %+v %v", cleared, err)
	}
	resolved, ok, err = reloaded.ResolveSSHProxy("192.168.1.10")
	if err != nil || !ok || resolved.Password != "" {
		t.Fatalf("expected proxy active for LAN when BypassLocal=false: %+v ok=%v err=%v", resolved, ok, err)
	}
}

func TestTestProxySOCKS5Auth(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				head := make([]byte, 2)
				if _, err := io.ReadFull(c, head); err != nil {
					return
				}
				methods := make([]byte, head[1])
				if _, err := io.ReadFull(c, methods); err != nil {
					return
				}
				if !bytes.Contains(methods, []byte{0x02}) {
					_, _ = c.Write([]byte{0x05, 0xFF})
					return
				}
				_, _ = c.Write([]byte{0x05, 0x02})
				ver := make([]byte, 2)
				if _, err := io.ReadFull(c, ver); err != nil {
					return
				}
				user := make([]byte, ver[1])
				if _, err := io.ReadFull(c, user); err != nil {
					return
				}
				plen := make([]byte, 1)
				if _, err := io.ReadFull(c, plen); err != nil {
					return
				}
				pass := make([]byte, plen[0])
				if _, err := io.ReadFull(c, pass); err != nil {
					return
				}
				if string(user) == "alice" && string(pass) == "secret" {
					_, _ = c.Write([]byte{0x01, 0x00})
				} else {
					_, _ = c.Write([]byte{0x01, 0x01})
				}
			}(conn)
		}
	}()

	svc := New(Profile{Directory: t.TempDir()}, nil)
	port := l.Addr().(*net.TCPAddr).Port

	ms, err := svc.TestProxy(context.Background(), ProxyUpdate{
		ProxyConfig:    ProxyConfig{Type: ProxySOCKS5, Address: "127.0.0.1", Port: port, User: "alice"},
		PasswordAction: "store",
		Password:       "secret",
	})
	if err != nil || ms < 1 {
		t.Fatalf("expected SOCKS5 auth test to succeed: ms=%d err=%v", ms, err)
	}

	if _, err := svc.TestProxy(context.Background(), ProxyUpdate{
		ProxyConfig:    ProxyConfig{Type: ProxySOCKS5, Address: "127.0.0.1", Port: port, User: "alice"},
		PasswordAction: "store",
		Password:       "wrong",
	}); err == nil {
		t.Fatal("expected SOCKS5 auth test to reject wrong password")
	}
}

func TestAppTransportRoutesAndBypassLocalDynamically(t *testing.T) {
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		w.Header().Set("X-Via", "proxy")
		_, _ = io.WriteString(w, "proxied:"+r.URL.Host)
	}))
	defer proxySrv.Close()

	var directHits atomic.Int32
	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directHits.Add(1)
		w.Header().Set("X-Via", "direct")
		_, _ = io.WriteString(w, "direct")
	}))
	defer directSrv.Close()

	proxyHost, proxyPortStr, err := net.SplitHostPort(strings.TrimPrefix(proxySrv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	var proxyPort int
	for _, ch := range proxyPortStr {
		proxyPort = proxyPort*10 + int(ch-'0')
	}

	svc := New(Profile{Directory: t.TempDir()}, nil)
	client := &http.Client{Transport: svc.AppTransport()}

	// Enable HTTP proxy with BypassLocal=true.
	if _, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxyHTTP,
			Address:     proxyHost,
			Port:        proxyPort,
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: true,
		},
	}); err != nil {
		t.Fatal(err)
	}

	// 1) Local request first (must bypass proxy AND must NOT poison cached transport for remote requests!).
	resp, err := client.Get(directSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "direct" || directHits.Load() != 1 || proxyHits.Load() != 0 {
		t.Fatalf("local request should bypass proxy: body=%q direct=%d proxy=%d", body, directHits.Load(), proxyHits.Load())
	}

	// 2) Remote request next must hit the HTTP proxy using the same cached transport.
	resp, err = client.Get("http://releases.example.invalid/latest")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "proxied:releases.example.invalid" || proxyHits.Load() != 1 {
		t.Fatalf("remote request should route through HTTP proxy: body=%q proxy=%d", body, proxyHits.Load())
	}

	// 3) Turning BypassLocal=false routes even 127.0.0.1 through the proxy immediately.
	if _, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxyHTTP,
			Address:     proxyHost,
			Port:        proxyPort,
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: false,
		},
	}); err != nil {
		t.Fatal(err)
	}
	resp, err = client.Get(directSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Header.Get("X-Via") != "proxy" || proxyHits.Load() != 2 {
		t.Fatalf("expected localhost routed via proxy when BypassLocal=false: via=%q proxy=%d", resp.Header.Get("X-Via"), proxyHits.Load())
	}

	// 4) ResetProxy deletes proxy.json, restores defaults, and stops routing via proxy immediately.
	resetCfg, err := svc.ResetProxy()
	if err != nil {
		t.Fatal(err)
	}
	if resetCfg.Type != ProxyOff || !resetCfg.ApplyApp || !resetCfg.ApplySSH || !resetCfg.BypassLocal || resetCfg.HasPassword {
		t.Fatalf("unexpected reset proxy config: %+v", resetCfg)
	}
	if _, err := os.Stat(svc.proxyPath()); !os.IsNotExist(err) {
		t.Fatalf("expected proxy.json removed, got err=%v", err)
	}
	if _, ok, err := svc.ResolveSSHProxy("104.233.234.81"); err != nil || ok {
		t.Fatalf("expected SSH proxy inactive after ResetProxy: ok=%v err=%v", ok, err)
	}
	resp, err = client.Get(directSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Header.Get("X-Via") != "direct" || proxyHits.Load() != 2 {
		t.Fatalf("expected direct routing after ResetProxy: via=%q proxy=%d", resp.Header.Get("X-Via"), proxyHits.Load())
	}
}

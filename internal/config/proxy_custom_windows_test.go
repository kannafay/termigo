//go:build windows

package config

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestCustomProxyProfilesCRUDSelectAndDPAPI(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)

	// 1) Create first custom SOCKS5 proxy and activate it.
	cfg1, err := svc.SaveCustomProxy(CustomProxyUpdate{
		Name:           "Office SOCKS5",
		Type:           ProxySOCKS5,
		Address:        "127.0.0.1",
		Port:           10808,
		User:           "alice",
		PasswordAction: "store",
		Password:       "office-secret",
		Activate:       true,
	})
	if err != nil {
		t.Fatalf("SaveCustomProxy(1): %v", err)
	}
	if len(cfg1.CustomProxies) != 1 || cfg1.Type != ProxySOCKS5 || cfg1.CustomID != cfg1.CustomProxies[0].ID {
		t.Fatalf("unexpected cfg1: %+v", cfg1)
	}
	id1 := cfg1.CustomProxies[0].ID
	if !cfg1.CustomProxies[0].HasPassword || cfg1.CustomProxies[0].Name != "Office SOCKS5" {
		t.Fatalf("unexpected profile 1 metadata: %+v", cfg1.CustomProxies[0])
	}

	// 2) Create second custom HTTP proxy without activating it.
	cfg2, err := svc.SaveCustomProxy(CustomProxyUpdate{
		Name:    "Local Clash",
		Type:    ProxyHTTP,
		Address: "127.0.0.1",
		Port:    7897,
	})
	if err != nil {
		t.Fatalf("SaveCustomProxy(2): %v", err)
	}
	if len(cfg2.CustomProxies) != 2 || cfg2.CustomID != id1 || cfg2.Type != ProxySOCKS5 {
		t.Fatalf("unexpected cfg2 (should keep id1 active): %+v", cfg2)
	}
	id2 := cfg2.CustomProxies[1].ID

	// 3) Switch active custom proxy to id2, then back to id1 and verify DPAPI password intact after reload.
	cfgSwitched, err := svc.SelectCustomProxy(id2)
	if err != nil || cfgSwitched.Type != ProxyHTTP || cfgSwitched.Port != 7897 || cfgSwitched.CustomID != id2 {
		t.Fatalf("SelectCustomProxy(id2): %+v %v", cfgSwitched, err)
	}
	if _, err := svc.SelectCustomProxy(id1); err != nil {
		t.Fatalf("SelectCustomProxy(id1): %v", err)
	}

	reloaded := New(Profile{Directory: dir}, nil)
	resolved, ok, err := reloaded.ResolveSSHProxy("104.233.234.81")
	if err != nil || !ok || resolved.Type != ProxySOCKS5 || resolved.Port != 10808 || resolved.User != "alice" || resolved.Password != "office-secret" {
		t.Fatalf("ResolveSSHProxy after reload: %+v ok=%v err=%v", resolved, ok, err)
	}

	// 4) Edit active profile (keep password untouched), verify active proxy updates immediately.
	cfgEdited, err := reloaded.SaveCustomProxy(CustomProxyUpdate{
		ID:      id1,
		Name:    "Office SOCKS5 Updated",
		Type:    ProxySOCKS5,
		Address: "127.0.0.1",
		Port:    10809,
		User:    "alice",
	})
	if err != nil || cfgEdited.Port != 10809 || !cfgEdited.HasPassword || cfgEdited.CustomProxies[0].Name != "Office SOCKS5 Updated" {
		t.Fatalf("SaveCustomProxy(edit): %+v %v", cfgEdited, err)
	}
	resolved, ok, err = reloaded.ResolveSSHProxy("104.233.234.81")
	if err != nil || !ok || resolved.Port != 10809 || resolved.Password != "office-secret" {
		t.Fatalf("ResolveSSHProxy after edit: %+v ok=%v err=%v", resolved, ok, err)
	}

	// 5) TestCustomProxy against live TCP listener by saved ID.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	tcpPort := ln.Addr().(*net.TCPAddr).Port
	cfgTestTarget, err := reloaded.SaveCustomProxy(CustomProxyUpdate{
		ID:      id2,
		Name:    "Live HTTP",
		Type:    ProxyHTTP,
		Address: "127.0.0.1",
		Port:    tcpPort,
	})
	if err != nil || len(cfgTestTarget.CustomProxies) != 2 {
		t.Fatalf("SaveCustomProxy(live): %+v %v", cfgTestTarget, err)
	}
	if ms, err := reloaded.TestCustomProxy(context.Background(), CustomProxyUpdate{ID: id2}); err != nil || ms < 1 {
		t.Fatalf("TestCustomProxy(by id): ms=%d err=%v", ms, err)
	}

	// 6) Deleting active profile turns off active proxy without deleting remaining profile.
	cfgDeleted, err := reloaded.DeleteCustomProxy(id1)
	if err != nil || len(cfgDeleted.CustomProxies) != 1 || cfgDeleted.Type != ProxyOff || cfgDeleted.CustomID != "" {
		t.Fatalf("DeleteCustomProxy(active): %+v %v", cfgDeleted, err)
	}
}

func TestCustomProxyPlaintextDefaultRevealAndConversion(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	svc.SetProxyPasswordEncryption(false)

	cfg, err := svc.SaveCustomProxy(CustomProxyUpdate{
		Name:           "Plain Proxy",
		Type:           ProxySOCKS5,
		Address:        "127.0.0.1",
		Port:           10808,
		User:           "bob",
		PasswordAction: "store",
		Password:       "plain-proxy-pass",
		Activate:       true,
	})
	if err != nil || len(cfg.CustomProxies) != 1 || !cfg.CustomProxies[0].HasPassword {
		t.Fatalf("SaveCustomProxy(plain): %+v %v", cfg, err)
	}
	id := cfg.CustomProxies[0].ID

	raw, err := os.ReadFile(filepath.Join(dir, "proxy.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("plain-proxy-pass")) || bytes.Contains(raw, []byte("sealedPassword")) {
		t.Fatalf("expected plaintext proxy.json: %s", raw)
	}
	if got, err := svc.RevealCustomProxyPassword(id); err != nil || got != "plain-proxy-pass" {
		t.Fatalf("RevealCustomProxyPassword(plain): %q %v", got, err)
	}
	if resolved, ok, err := svc.ResolveSSHProxy("104.233.234.81"); err != nil || !ok || resolved.Password != "plain-proxy-pass" {
		t.Fatalf("ResolveSSHProxy(plain): %+v ok=%v err=%v", resolved, ok, err)
	}

	// Convert to DPAPI encryption.
	if err := svc.ConvertProxyPasswordEncryption(true); err != nil {
		t.Fatalf("ConvertProxyPasswordEncryption(true): %v", err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "proxy.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("plain-proxy-pass")) || !bytes.Contains(raw, []byte("sealedPassword")) {
		t.Fatalf("expected encrypted proxy.json: %s", raw)
	}
	if got, err := svc.RevealCustomProxyPassword(id); err != nil || got != "plain-proxy-pass" {
		t.Fatalf("RevealCustomProxyPassword(encrypted): %q %v", got, err)
	}
	if resolved, ok, err := svc.ResolveSSHProxy("104.233.234.81"); err != nil || !ok || resolved.Password != "plain-proxy-pass" {
		t.Fatalf("ResolveSSHProxy(encrypted): %+v ok=%v err=%v", resolved, ok, err)
	}

	// Convert back to plaintext.
	if err := svc.ConvertProxyPasswordEncryption(false); err != nil {
		t.Fatalf("ConvertProxyPasswordEncryption(false): %v", err)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "proxy.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("plain-proxy-pass")) || bytes.Contains(raw, []byte("sealedPassword")) {
		t.Fatalf("expected decrypted plaintext proxy.json: %s", raw)
	}
	if got, err := svc.RevealCustomProxyPassword(id); err != nil || got != "plain-proxy-pass" {
		t.Fatalf("RevealCustomProxyPassword(decrypted): %q %v", got, err)
	}
}

package config

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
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

func TestParseProxyContentFormats(t *testing.T) {
	vmessJSON := `{"v":"2","ps":"VMess Tokyo","add":"tokyo.example.com","port":"443","id":"11111111-2222-3333-4444-555555555555","aid":"0","net":"ws","type":"none","host":"tokyo.example.com","path":"/ws","tls":"tls"}`
	vmessLink := "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmessJSON))
	ssCred := base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:super-ss-secret"))
	links := strings.Join([]string{
		"  # comment line should be ignored",
		"vless://11111111-2222-3333-4444-555555555555@hk.example.com:443?encryption=none&security=tls&sni=hk.example.com&type=tcp#HK%20VLESS",
		vmessLink,
		"trojan://trojan-pass-123@sg.example.com:443?sni=sg.example.com#SG%20Trojan",
		"ss://" + ssCred + "@jp.example.com:8388#JP%20SS",
		"hy2://hy2-secret@us.example.com:443?sni=us.example.com#US%20HY2",
		"socks5://alice:bob@127.0.0.1:1080#Local%20SOCKS5",
		"http://user:pass@127.0.0.1:8080#Local%20HTTP",
	}, "\r\n")

	parsed, skipped, err := parseProxyContent([]byte(links))
	if err != nil {
		t.Fatalf("parse links: %v", err)
	}
	if skipped != 0 || len(parsed) != 7 {
		t.Fatalf("expected 7 parsed nodes and 0 skipped, got len=%d skipped=%d", len(parsed), skipped)
	}
	wantProtos := []string{"vless", "vmess", "trojan", "ss", "hysteria2", "socks5", "http"}
	for i, want := range wantProtos {
		if parsed[i].Protocol != want {
			t.Errorf("node %d protocol = %q, want %q (name=%q)", i, parsed[i].Protocol, want, parsed[i].Name)
		}
	}
	if parsed[0].Name != "HK VLESS" || parsed[0].Server != "hk.example.com" || parsed[0].Port != 443 {
		t.Fatalf("unexpected vless node metadata: %+v", parsed[0])
	}

	// Base64 subscription with line breaks.
	b64 := base64.StdEncoding.EncodeToString([]byte(links))
	wrappedB64 := b64[:32] + "\r\n" + b64[32:] + "\n"
	parsedB64, _, err := parseProxyContent([]byte(wrappedB64))
	if err != nil || len(parsedB64) != 7 {
		t.Fatalf("parse wrapped base64: len=%d err=%v", len(parsedB64), err)
	}

	// Clash YAML with dangerous local-file keys and pseudo-proxies.
	clashYAML := `
proxies:
  - name: "Safe Trojan"
    type: trojan
    server: edge.example.com
    port: 443
    password: secret-yaml-password
    sni: edge.example.com
    ca: "C:\\Windows\\System32\\drivers\\etc\\hosts"
    certificate: "C:\\secret.pem"
    private-key: "C:\\secret.key"
    dialer-proxy: "OtherGroup"
    interface-name: "eth0"
  - name: "Direct Pseudo"
    type: direct
    server: 127.0.0.1
    port: 80
  - name: "Broken Node"
    type: vless
    server: ""
    port: 443
`
	parsedYAML, skippedYAML, err := parseProxyContent([]byte(clashYAML))
	if err != nil {
		t.Fatalf("parse clash yaml: %v", err)
	}
	if len(parsedYAML) != 1 || skippedYAML != 2 {
		t.Fatalf("expected 1 valid and 2 skipped, got len=%d skipped=%d", len(parsedYAML), skippedYAML)
	}
	cfgText := string(parsedYAML[0].ConfigJSON)
	for _, forbidden := range []string{`"ca"`, `"certificate"`, `"private-key"`, `"dialer-proxy"`, `"interface-name"`} {
		if strings.Contains(cfgText, forbidden) {
			t.Fatalf("forbidden key %s survived sanitization: %s", forbidden, cfgText)
		}
	}
}

func TestProxyNodesStorageDPAPIAndSubscriptions(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	defer svc.ShutdownProxyNodes()

	// Manual import stores sealed DPAPI blob without leaking secrets on disk.
	res, err := svc.ImportProxyNodes("trojan://ultra-secret-pass@sg.example.com:443?sni=sg.example.com#SG%2001")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 1 || len(res.Snapshot.Nodes) != 1 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	rawFile, err := os.ReadFile(filepath.Join(dir, "proxy_nodes.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawFile, []byte("ultra-secret-pass")) || bytes.Contains(rawFile, []byte("sg.example.com")) {
		t.Fatal("plaintext node secrets leaked into proxy_nodes.json")
	}

	// Reload from disk in a fresh Service.
	reloaded := New(Profile{Directory: dir}, nil)
	defer reloaded.ShutdownProxyNodes()
	snap, err := reloaded.ListProxyNodes()
	if err != nil || len(snap.Nodes) != 1 || snap.Nodes[0].Name != "SG 01" {
		t.Fatalf("reload failed: %+v %v", snap, err)
	}

	// Subscription server serving Clash YAML (version 1 then version 2).
	var subBody atomic.Value
	var lastUA atomic.Value
	subBody.Store(`
proxies:
  - name: "HK 01"
    type: trojan
    server: hk1.example.com
    port: 443
    password: sub-secret-token-1
  - name: "JP 01"
    type: trojan
    server: jp1.example.com
    port: 443
    password: sub-secret-token-2
`)
	subSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastUA.Store(r.Header.Get("User-Agent"))
		_, _ = io.WriteString(w, subBody.Load().(string))
	}))
	defer subSrv.Close()

	addRes, err := reloaded.AddProxySubscription(context.Background(), "机场订阅", subSrv.URL+"?token=top-secret-sub-token", false)
	if err != nil {
		t.Fatal(err)
	}
	if addRes.Added != 2 || addRes.Subscription.NodeCount != 2 || addRes.Subscription.Name != "机场订阅" {
		t.Fatalf("unexpected add subscription result: %+v", addRes)
	}
	if ua, _ := lastUA.Load().(string); !strings.Contains(strings.ToLower(ua), "clash") {
		t.Fatalf("expected Clash-compatible User-Agent, got %q", ua)
	}
	rawFile, _ = os.ReadFile(filepath.Join(dir, "proxy_nodes.json"))
	if bytes.Contains(rawFile, []byte("top-secret-sub-token")) || bytes.Contains(rawFile, []byte("sub-secret-token-1")) {
		t.Fatal("subscription token or node password leaked in plaintext")
	}

	var hkID, jpID string
	for _, n := range addRes.Snapshot.Nodes {
		switch n.Name {
		case "HK 01":
			hkID = n.ID
		case "JP 01":
			jpID = n.ID
		}
	}
	if hkID == "" || jpID == "" {
		t.Fatalf("missing expected subscription nodes: %+v", addRes.Snapshot.Nodes)
	}

	// Activate JP 01 as global proxy, then refresh subscription removing JP 01 while keeping HK 01.
	if _, err := reloaded.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxyTypeNode,
			NodeID:      jpID,
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: true,
		},
	}); err != nil {
		t.Fatal(err)
	}

	subBody.Store(`
proxies:
  - name: "HK 01"
    type: trojan
    server: hk1-new.example.com
    port: 8443
    password: sub-secret-token-1b
  - name: "US 01"
    type: trojan
    server: us1.example.com
    port: 443
    password: sub-secret-token-3
`)
	refRes, err := reloaded.RefreshProxySubscription(context.Background(), addRes.Subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refRes.Added != 2 {
		t.Fatalf("expected 2 nodes after refresh, got %+v", refRes)
	}
	var refreshedHKID string
	for _, n := range refRes.Snapshot.Nodes {
		if n.Name == "HK 01" {
			refreshedHKID = n.ID
		}
	}
	if refreshedHKID != hkID {
		t.Fatalf("expected stable node ID for HK 01 across refresh: got %q want %q", refreshedHKID, hkID)
	}

	// Because JP 01 was removed by refresh, global proxy should auto-deactivate cleanly.
	cfgAfter, err := reloaded.GetProxy()
	if err != nil {
		t.Fatal(err)
	}
	if cfgAfter.Type != ProxyOff || cfgAfter.NodeID != "" {
		t.Fatalf("expected global proxy deactivated when active node removed, got %+v", cfgAfter)
	}

	// ClearManualProxyNodes removes only manual nodes, keeping subscription nodes.
	snapAfterClear, err := reloaded.ClearManualProxyNodes()
	if err != nil || len(snapAfterClear.Nodes) != 2 {
		t.Fatalf("expected 2 subscription nodes left after ClearManualProxyNodes: %+v %v", snapAfterClear, err)
	}

	// DeleteProxySubscription removes subscription and its nodes.
	snapAfterDel, err := reloaded.DeleteProxySubscription(addRes.Subscription.ID)
	if err != nil || len(snapAfterDel.Subscriptions) != 0 || len(snapAfterDel.Nodes) != 0 {
		t.Fatalf("expected empty snapshot after DeleteProxySubscription: %+v %v", snapAfterDel, err)
	}
}

func TestProxyNodeDialingAppTransportAndLatency(t *testing.T) {
	// Target HTTP server reachable through our local SOCKS5 proxy server.
	var targetHits atomic.Int32
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer targetSrv.Close()

	// Minimal authenticating SOCKS5 server forwarding TCP to the requested host:port.
	socksListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socksListener.Close()
	var socksForwards atomic.Int32
	go serveTestSOCKS5(t, socksListener, "nodeuser", "nodepass", &socksForwards)

	socksPort := socksListener.Addr().(*net.TCPAddr).Port
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	svc.testURLOverride = targetSrv.URL
	defer svc.ShutdownProxyNodes()

	// Import one working node + one unreachable node.
	links := fmt.Sprintf(
		"socks5://nodeuser:nodepass@127.0.0.1:%d#WorkingNode\nsocks5://127.0.0.1:1#DeadNode",
		socksPort,
	)
	imp, err := svc.ImportProxyNodes(links)
	if err != nil || imp.Added != 2 {
		t.Fatalf("import nodes: %+v %v", imp, err)
	}
	workingID := imp.Snapshot.Nodes[0].ID
	deadID := imp.Snapshot.Nodes[1].ID

	// 1) Direct DialProxyNode reaches target TCP endpoint through embedded mihomo core.
	targetAddr := strings.TrimPrefix(targetSrv.URL, "http://")
	conn, err := svc.DialProxyNode(context.Background(), workingID, "tcp", targetAddr)
	if err != nil {
		t.Fatalf("DialProxyNode failed: %v", err)
	}
	_ = conn.Close()
	if socksForwards.Load() < 1 {
		t.Fatalf("expected traffic via SOCKS5 node, forwards=%d", socksForwards.Load())
	}

	// 2) Single-node latency test succeeds via URLTest.
	testRes, err := svc.TestProxyNode(context.Background(), workingID)
	if err != nil || testRes.LatencyMs < 1 || testRes.Error != "" {
		t.Fatalf("TestProxyNode failed: %+v %v", testRes, err)
	}

	// 3) Batch latency test returns positive ms for working node and -1 for dead node.
	batch, err := svc.TestProxyNodes(context.Background(), []string{workingID, deadID})
	if err != nil || len(batch) != 2 {
		t.Fatalf("TestProxyNodes failed: %+v %v", batch, err)
	}
	if batch[0].LatencyMs < 1 || batch[1].LatencyMs != -1 || batch[1].Error == "" {
		t.Fatalf("unexpected batch results: %+v", batch)
	}

	// 4) Global ProxyNode mode routes AppTransport through the node (when BypassLocal=false) and TestProxy delegates cleanly.
	if _, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxyTypeNode,
			NodeID:      workingID,
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: false,
		},
	}); err != nil {
		t.Fatal(err)
	}

	ms, err := svc.TestProxy(context.Background(), ProxyUpdate{
		ProxyConfig: ProxyConfig{Type: ProxyTypeNode, NodeID: workingID},
	})
	if err != nil || ms < 1 {
		t.Fatalf("TestProxy(ProxyNode) failed: ms=%d err=%v", ms, err)
	}

	beforeForwards := socksForwards.Load()
	client := &http.Client{Transport: svc.AppTransport()}
	resp, err := client.Get(targetSrv.URL)
	if err != nil {
		t.Fatalf("AppTransport via ProxyNode failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || socksForwards.Load() <= beforeForwards {
		t.Fatalf("expected AppTransport request routed via ProxyNode: status=%d forwards=%d->%d", resp.StatusCode, beforeForwards, socksForwards.Load())
	}

	// 5) ResetProxy removes proxy_nodes.json as well as proxy.json.
	if _, err := svc.ResetProxy(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "proxy_nodes.json")); !os.IsNotExist(err) {
		t.Fatalf("expected proxy_nodes.json removed on ResetProxy, got %v", err)
	}
}

func TestDualCoreParsingPreferenceAndXrayDialing(t *testing.T) {
	// Valid 32-byte raw-URL base64 Reality public key fixture.
	realityPub := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
	links := strings.Join([]string{
		fmt.Sprintf(
			"vless://11111111-2222-3333-4444-555555555555@edge.example.com:21617?encryption=none&flow=xtls-rprx-vision&security=reality&sni=www.microsoft.com&fp=chrome&pbk=%s&sid=a1b2c3d4&type=raw#VLESS%%20Raw%%20Reality",
			realityPub,
		),
		"vless://11111111-2222-3333-4444-555555555555@xhttp.example.com:443?encryption=none&security=tls&sni=xhttp.example.com&type=xhttp&path=/xh&mode=auto&extra=%7B%22noGRPCHeader%22%3Atrue%7D#VLESS%20XHTTP",
		"hy2://hy2-secret@us.example.com:443?sni=us.example.com#US%20HY2",
	}, "\n")

	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	defer svc.ShutdownProxyNodes()

	imp, err := svc.ImportProxyNodes(links)
	if err != nil || imp.Added != 3 {
		t.Fatalf("import dual-core links: %+v %v", imp, err)
	}
	byName := map[string]ProxyNode{}
	for _, n := range imp.Snapshot.Nodes {
		byName[n.Name] = n
	}

	// Auto mode: VLESS defaults to Xray, HY2 defaults to mihomo.
	if got := byName["VLESS Raw Reality"]; got.ActiveCore != ProxyCoreXray || len(got.Cores) != 2 {
		t.Fatalf("expected VLESS Raw Reality dual-core with active=xray, got %+v", got)
	}
	if got := byName["VLESS XHTTP"]; got.ActiveCore != ProxyCoreXray {
		t.Fatalf("expected VLESS XHTTP active=xray, got %+v", got)
	}
	if got := byName["US HY2"]; got.ActiveCore != ProxyCoreMihomo || len(got.Cores) != 1 {
		t.Fatalf("expected HY2 mihomo-only, got %+v", got)
	}

	// Switching preference to mihomo flips VLESS to mihomo while keeping HY2 on mihomo.
	if _, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{Core: ProxyCoreMihomo, ApplyApp: true, ApplySSH: true, BypassLocal: true},
	}); err != nil {
		t.Fatal(err)
	}
	snap, err := svc.ListProxyNodes()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range snap.Nodes {
		if n.Name == "VLESS Raw Reality" && n.ActiveCore != ProxyCoreMihomo {
			t.Fatalf("expected mihomo preference to select mihomo, got %+v", n)
		}
	}

	// Switching preference to xray still safely falls back to mihomo for HY2.
	if _, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{Core: ProxyCoreXray, ApplyApp: true, ApplySSH: true, BypassLocal: true},
	}); err != nil {
		t.Fatal(err)
	}
	snap, err = svc.ListProxyNodes()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range snap.Nodes {
		if n.Name == "US HY2" && n.ActiveCore != ProxyCoreMihomo {
			t.Fatalf("expected HY2 fallback to mihomo under xray preference, got %+v", n)
		}
	}

	// Clash YAML Trojan node translates to both Xray and mihomo.
	clashYAML := `
proxies:
  - name: "Clash Trojan"
    type: trojan
    server: tr.example.com
    port: 443
    password: secret
    sni: tr.example.com
`
	impYAML, err := svc.ImportProxyNodes(clashYAML)
	if err != nil || impYAML.Added != 1 {
		t.Fatalf("import clash trojan: %+v %v", impYAML, err)
	}
	var clashTrojan ProxyNode
	for _, n := range impYAML.Snapshot.Nodes {
		if n.Name == "Clash Trojan" {
			clashTrojan = n
		}
	}
	if clashTrojan.ActiveCore != ProxyCoreXray || len(clashTrojan.Cores) != 2 {
		t.Fatalf("expected Clash Trojan dual-core with active=xray, got %+v", clashTrojan)
	}

	// End-to-end TCP dialing & HTTP URLTest through embedded Xray-core.
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer targetSrv.Close()
	svc.testURLOverride = targetSrv.URL

	socksListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socksListener.Close()
	var socksForwards atomic.Int32
	go serveTestSOCKS5(t, socksListener, "xuser", "xpass", &socksForwards)
	socksPort := socksListener.Addr().(*net.TCPAddr).Port

	impSocks, err := svc.ImportProxyNodes(fmt.Sprintf("socks5://xuser:xpass@127.0.0.1:%d#XraySOCKS", socksPort))
	if err != nil || impSocks.Added != 1 {
		t.Fatalf("import socks for xray: %+v %v", impSocks, err)
	}
	var xraySocks ProxyNode
	for _, n := range impSocks.Snapshot.Nodes {
		if n.Name == "XraySOCKS" {
			xraySocks = n
		}
	}
	if xraySocks.ActiveCore != ProxyCoreXray {
		t.Fatalf("expected XraySOCKS active=xray under xray preference, got %+v", xraySocks)
	}

	testRes, err := svc.TestProxyNode(context.Background(), xraySocks.ID)
	if err != nil || testRes.LatencyMs < 1 || testRes.Error != "" {
		t.Fatalf("Xray TestProxyNode failed: %+v %v", testRes, err)
	}
	if socksForwards.Load() < 1 {
		t.Fatalf("expected traffic forwarded via Xray-core -> SOCKS5, forwards=%d", socksForwards.Load())
	}

	// Route AppTransport through Xray-core node directly.
	if _, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxyTypeNode,
			NodeID:      xraySocks.ID,
			Core:        ProxyCoreXray,
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: false,
		},
	}); err != nil {
		t.Fatal(err)
	}
	before := socksForwards.Load()
	resp, err := (&http.Client{Transport: svc.AppTransport()}).Get(targetSrv.URL)
	if err != nil {
		t.Fatalf("AppTransport via Xray node failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent || socksForwards.Load() <= before {
		t.Fatalf("expected AppTransport routed via Xray-core: status=%d forwards=%d->%d", resp.StatusCode, before, socksForwards.Load())
	}

	// Regression: canceling the caller's dial context after DialProxyNode returns
	// (just like connections.open()'s defer cancel() after SSH login) must NOT
	// tear down the live Xray tunnel.
	echoLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoLn.Close()
	go func() {
		c, err := echoLn.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = io.Copy(c, c)
	}()

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	conn, err := svc.DialProxyNode(dialCtx, xraySocks.ID, "tcp", echoLn.Addr().String())
	if err != nil {
		dialCancel()
		t.Fatalf("DialProxyNode(echo): %v", err)
	}
	defer conn.Close()
	// Simulate connections.open() returning and cancelling its handshake context.
	dialCancel()
	time.Sleep(30 * time.Millisecond)

	for _, payload := range []string{"first-after-cancel", "second-after-cancel"} {
		if _, err := conn.Write([]byte(payload)); err != nil {
			t.Fatalf("write %q after dialCancel failed: %v", payload, err)
		}
		buf := make([]byte, len(payload))
		if _, err := io.ReadFull(conn, buf); err != nil {
			t.Fatalf("read %q after dialCancel failed: %v", payload, err)
		}
		if string(buf) != payload {
			t.Fatalf("echo mismatch: got %q want %q", string(buf), payload)
		}
	}
}

func TestLocalFileSubscriptionAndXrayJSONImport(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	defer svc.ShutdownProxyNodes()

	xrayJSON := `{
		"log": {"loglevel": "warning"},
		"outbounds": [
			{
				"tag": "US Xray JSON",
				"protocol": "vless",
				"settings": {
					"vnext": [{
						"address": "us-json.example.com",
						"port": 443,
						"users": [{"id": "11111111-2222-3333-4444-555555555555", "encryption": "none"}]
					}]
				},
				"streamSettings": {
					"network": "raw",
					"security": "tls",
					"tlsSettings": {"serverName": "us-json.example.com"}
				}
			},
			{"tag": "direct", "protocol": "freedom"},
			{"tag": "block", "protocol": "blackhole"}
		]
	}`

	res, err := svc.ImportProxySubscriptionFile("", "my-xray-config.json", xrayJSON)
	if err != nil {
		t.Fatalf("ImportProxySubscriptionFile(xray json): %v", err)
	}
	if res.Added != 1 || res.Subscription.Kind != ProxySubKindFile || res.Subscription.Name != "my-xray-config" || res.Subscription.FileName != "my-xray-config.json" {
		t.Fatalf("unexpected file subscription result: %+v", res)
	}
	if len(res.Snapshot.Nodes) != 1 || res.Snapshot.Nodes[0].ActiveCore != ProxyCoreXray || res.Snapshot.Nodes[0].Name != "US Xray JSON" {
		t.Fatalf("unexpected imported Xray JSON node: %+v", res.Snapshot.Nodes)
	}
	origNodeID := res.Snapshot.Nodes[0].ID

	// RefreshProxySubscription rejects file-based subscriptions cleanly.
	if _, err := svc.RefreshProxySubscription(context.Background(), res.Subscription.ID); err == nil {
		t.Fatal("expected RefreshProxySubscription to reject file subscription")
	}

	// ReplaceProxySubscriptionFile updates nodes while preserving stable node IDs.
	replacedYAML := `
proxies:
  - name: "US Xray JSON"
    type: trojan
    server: us-updated.example.com
    port: 8443
    password: updated-secret
  - name: "JP Extra"
    type: trojan
    server: jp-extra.example.com
    port: 443
    password: extra-secret
`
	rep, err := svc.ReplaceProxySubscriptionFile(res.Subscription.ID, "updated.yaml", replacedYAML)
	if err != nil || rep.Added != 2 || rep.Subscription.FileName != "updated.yaml" {
		t.Fatalf("ReplaceProxySubscriptionFile failed: %+v %v", rep, err)
	}
	foundStable := false
	for _, n := range rep.Snapshot.Nodes {
		if n.Name == "US Xray JSON" && n.ID == origNodeID {
			foundStable = true
		}
	}
	if !foundStable {
		t.Fatalf("expected stable node ID %q preserved across file replace: %+v", origNodeID, rep.Snapshot.Nodes)
	}
}

func TestXrayAllowInsecureNormalizationAndBase64JSON(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	defer svc.ShutdownProxyNodes()

	// 1) Clash YAML with skip-cert-verify: true must still build valid Xray outbound under Xray v26.12.
	clashYAML := `
proxies:
  - name: "SkipVerify Trojan"
    type: trojan
    server: tr-insecure.example.com
    port: 443
    password: secret
    sni: tr-insecure.example.com
    skip-cert-verify: true
`
	impYAML, err := svc.ImportProxyNodes(clashYAML)
	if err != nil || impYAML.Added != 1 {
		t.Fatalf("import clash skip-cert-verify trojan: %+v %v", impYAML, err)
	}
	if got := impYAML.Snapshot.Nodes[0]; got.ActiveCore != ProxyCoreXray || len(got.Cores) != 2 {
		t.Fatalf("expected dual-core xray+mihomo for skip-cert-verify trojan, got %+v", got)
	}

	// 2) Share link with allowInsecure=1 and XHTTP transport (Xray-only) must succeed.
	link := "vless://11111111-2222-3333-4444-555555555555@xh.example.com:443?encryption=none&security=tls&sni=xh.example.com&allowInsecure=1&type=xhttp&path=/xh#Insecure%20XHTTP"
	impLink, err := svc.ImportProxyNodes(link)
	if err != nil || impLink.Added != 1 {
		t.Fatalf("import vless xhttp allowInsecure=1: %+v %v", impLink, err)
	}

	// 3) Base64-encoded Xray JSON with legacy allowInsecure: true must decode and import cleanly.
	rawJSON := `{"outbounds":[{"tag":"B64 Xray","protocol":"vless","settings":{"address":"b64.example.com","port":443,"id":"11111111-2222-3333-4444-555555555555","encryption":"none"},"streamSettings":{"network":"raw","security":"tls","tlsSettings":{"serverName":"b64.example.com","allowInsecure":true}}}]}`
	b64JSON := base64.StdEncoding.EncodeToString([]byte(rawJSON))
	impB64, err := svc.ImportProxyNodes(b64JSON)
	if err != nil || impB64.Added != 1 {
		t.Fatalf("import base64 xray json: %+v %v", impB64, err)
	}
	var foundB64 bool
	for _, n := range impB64.Snapshot.Nodes {
		if n.Name == "B64 Xray" && n.ActiveCore == ProxyCoreXray {
			foundB64 = true
		}
	}
	if !foundB64 {
		t.Fatalf("expected B64 Xray node imported with xray core: %+v", impB64.Snapshot.Nodes)
	}
}

func serveTestSOCKS5(t *testing.T, l net.Listener, wantUser, wantPass string, forwards *atomic.Int32) {
	t.Helper()
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			head := make([]byte, 2)
			if _, err := io.ReadFull(c, head); err != nil || head[0] != 5 {
				return
			}
			methods := make([]byte, head[1])
			if _, err := io.ReadFull(c, methods); err != nil {
				return
			}
			if !bytes.Contains(methods, []byte{2}) {
				_, _ = c.Write([]byte{5, 0xff})
				return
			}
			_, _ = c.Write([]byte{5, 2})
			authHead := make([]byte, 2)
			if _, err := io.ReadFull(c, authHead); err != nil {
				return
			}
			user := make([]byte, authHead[1])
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
			if string(user) != wantUser || string(pass) != wantPass {
				_, _ = c.Write([]byte{1, 1})
				return
			}
			_, _ = c.Write([]byte{1, 0})

			req := make([]byte, 4)
			if _, err := io.ReadFull(c, req); err != nil || req[0] != 5 || req[1] != 1 {
				return
			}
			var host string
			switch req[3] {
			case 1:
				ip := make([]byte, 4)
				if _, err := io.ReadFull(c, ip); err != nil {
					return
				}
				host = net.IP(ip).String()
			case 3:
				dlen := make([]byte, 1)
				if _, err := io.ReadFull(c, dlen); err != nil {
					return
				}
				dom := make([]byte, dlen[0])
				if _, err := io.ReadFull(c, dom); err != nil {
					return
				}
				host = string(dom)
			case 4:
				ip := make([]byte, 16)
				if _, err := io.ReadFull(c, ip); err != nil {
					return
				}
				host = net.IP(ip).String()
			default:
				return
			}
			portBuf := make([]byte, 2)
			if _, err := io.ReadFull(c, portBuf); err != nil {
				return
			}
			port := binary.BigEndian.Uint16(portBuf)
			up, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), 3*time.Second)
			if err != nil {
				_, _ = c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
				return
			}
			defer up.Close()
			forwards.Add(1)
			_, _ = c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
			_ = c.SetDeadline(time.Time{})
			done := make(chan struct{}, 2)
			go func() {
				_, _ = io.Copy(up, c)
				done <- struct{}{}
			}()
			go func() {
				_, _ = io.Copy(c, up)
				done <- struct{}{}
			}()
			<-done
		}(conn)
	}
}

func TestProxySanitizerAndVMessSecurity(t *testing.T) {
	sanitized := sanitizeProxyMap(map[string]any{
		"name":           "wg-node",
		"type":           "wireguard",
		"server":         "1.2.3.4",
		"port":           51820,
		"private-key":    "wg-priv-key",
		"interface_name": "eth0",
		"routing_mark":   100,
		"state_dir":      "/tmp/state",
		"planet":         "/etc/planet",
	})
	if sanitized["private-key"] != "wg-priv-key" {
		t.Fatalf("expected wireguard top-level private-key preserved, got %+v", sanitized)
	}
	for _, blocked := range []string{"interface_name", "routing_mark", "state_dir", "planet"} {
		if _, exists := sanitized[blocked]; exists {
			t.Fatalf("expected blocked underscore key %q stripped, got %+v", blocked, sanitized)
		}
	}

	nonWG := sanitizeProxyMap(map[string]any{
		"type":        "trojan",
		"server":      "tr.example.com",
		"port":        443,
		"private-key": "/etc/secret.key",
	})
	if _, exists := nonWG["private-key"]; exists {
		t.Fatalf("expected non-wireguard private-key stripped, got %+v", nonWG)
	}

	for _, kind := range []string{"zerotier", "easytier", "tailscale", "openvpn"} {
		if _, ok := validateMihomoCandidate(map[string]any{
			"name":   "bad",
			"type":   kind,
			"server": "example.com",
			"port":   443,
		}); ok {
			t.Fatalf("expected blocked proxy type %q to be rejected", kind)
		}
	}

	legacyVMessJSON := `{"v":"2","ps":"Legacy","add":"vmess.example.com","port":"443","id":"11111111-2222-3333-4444-555555555555","aid":"64","net":"tcp","tls":"tls"}`
	legacyBody := base64.StdEncoding.EncodeToString([]byte(legacyVMessJSON))
	if _, ok := parseXrayVMess("vmess://"+legacyBody, legacyBody); ok {
		t.Fatal("expected legacy VMess aid > 0 to be rejected")
	}
}

func TestSubscriptionHTTPClientPlaintextGlobalProxyAuth(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)
	svc.SetProxyPasswordEncryption(false)

	var seenAuth atomic.Value
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth.Store(r.Header.Get("Proxy-Authorization"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer proxySrv.Close()
	addr := proxySrv.Listener.Addr().(*net.TCPAddr)

	if _, err := svc.SaveProxy(ProxyUpdate{
		ProxyConfig: ProxyConfig{
			Type:        ProxyHTTP,
			Address:     addr.IP.String(),
			Port:        addr.Port,
			User:        "alice",
			ApplyApp:    true,
			ApplySSH:    true,
			BypassLocal: false,
		},
		PasswordAction: "store",
		Password:       "plain-pass",
	}); err != nil {
		t.Fatal(err)
	}

	client, err := svc.subscriptionHTTPClient(true, "http")
	if err != nil {
		t.Fatalf("subscriptionHTTPClient: %v", err)
	}
	resp, err := client.Get("http://sub.example.invalid/nodes")
	if err != nil {
		t.Fatalf("subscription client GET via plaintext global proxy: %v", err)
	}
	resp.Body.Close()

	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:plain-pass"))
	if got, _ := seenAuth.Load().(string); got != want {
		t.Fatalf("expected Proxy-Authorization %q, got %q", want, got)
	}
}

package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/convert"
	xraylog "github.com/xtls/xray-core/common/log"
	xnet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf/serial"
)

type nopXrayLogHandler struct{}

func (nopXrayLogHandler) Handle(xraylog.Message) {}

func init() {
	xraylog.RegisterHandler(nopXrayLogHandler{})
}

var blockedXrayConfigKeys = map[string]struct{}{
	"masterkeylog":    {},
	"certificates":    {},
	"certificatefile": {},
	"keyfile":         {},
	"interface":       {},
	"mark":            {},
	"tproxy":          {},
	"proxysettings":   {},
}

func sanitizeXrayValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			if _, blocked := blockedXrayConfigKeys[strings.ToLower(strings.TrimSpace(k))]; blocked {
				continue
			}
			out[k] = sanitizeXrayValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = sanitizeXrayValue(item)
		}
		return out
	default:
		return v
	}
}

// normalizeXrayOutboundMap upgrades legacy nested Xray/V2Ray outbound settings
// ("vnext" / "servers") into the flat "settings" schema required by Xray v26.12+
// and strips removed "allowInsecure" flags rejected by Xray v26.12+.
func normalizeXrayOutboundMap(outbound map[string]any) {
	if stream, ok := outbound["streamSettings"].(map[string]any); ok {
		if tlsCfg, ok := stream["tlsSettings"].(map[string]any); ok {
			delete(tlsCfg, "allowInsecure")
		}
	}
	settings, ok := outbound["settings"].(map[string]any)
	if !ok || len(settings) == 0 {
		return
	}
	for _, listKey := range []string{"vnext", "servers"} {
		rawList, exists := settings[listKey]
		if !exists {
			continue
		}
		if list, ok := rawList.([]any); ok && len(list) > 0 {
			if first, ok := list[0].(map[string]any); ok {
				for k, v := range first {
					if k == "users" {
						continue
					}
					if _, set := settings[k]; !set {
						settings[k] = v
					}
				}
				if users, ok := first["users"].([]any); ok && len(users) > 0 {
					if u0, ok := users[0].(map[string]any); ok {
						for k, v := range u0 {
							if _, set := settings[k]; !set {
								settings[k] = v
							}
						}
					}
				}
			}
		}
		delete(settings, listKey)
	}
}

func normalizeXrayOutboundJSON(outboundJSON []byte) []byte {
	if !bytes.Contains(outboundJSON, []byte(`"vnext"`)) &&
		!bytes.Contains(outboundJSON, []byte(`"servers"`)) &&
		!bytes.Contains(outboundJSON, []byte(`"allowInsecure"`)) {
		return outboundJSON
	}
	var m map[string]any
	if json.Unmarshal(outboundJSON, &m) != nil {
		return outboundJSON
	}
	normalizeXrayOutboundMap(m)
	encoded, err := json.Marshal(m)
	if err != nil {
		return outboundJSON
	}
	return encoded
}

func buildXrayInstance(outboundJSON []byte) (inst *core.Instance, err error) {
	defer func() {
		if r := recover(); r != nil {
			inst = nil
			err = fmt.Errorf("Xray 节点配置无效: %v", r)
		}
	}()
	outboundJSON = normalizeXrayOutboundJSON(outboundJSON)
	envelope := struct {
		Log struct {
			LogLevel string `json:"loglevel"`
			Access   string `json:"access"`
			Error    string `json:"error"`
		} `json:"log"`
		Outbounds []json.RawMessage `json:"outbounds"`
	}{
		Outbounds: []json.RawMessage{outboundJSON},
	}
	envelope.Log.LogLevel = "none"
	envelope.Log.Access = "none"
	envelope.Log.Error = "none"

	fullJSON, err := json.Marshal(envelope)
	if err != nil {
		return nil, err
	}
	cfg, err := serial.LoadJSONConfig(bytes.NewReader(fullJSON))
	if err != nil {
		return nil, err
	}
	inst, err = core.New(cfg)
	if err != nil {
		return nil, err
	}
	return inst, nil
}

func validateXrayOutbound(outbound map[string]any) ([]byte, bool) {
	if len(outbound) == 0 {
		return nil, false
	}
	cleaned, ok := sanitizeXrayValue(outbound).(map[string]any)
	if !ok || len(cleaned) == 0 {
		return nil, false
	}
	normalizeXrayOutboundMap(cleaned)
	cleaned["tag"] = "proxy"
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return nil, false
	}
	inst, err := buildXrayInstance(encoded)
	if err != nil || inst == nil {
		return nil, false
	}
	_ = inst.Close()
	return encoded, true
}

type parsedXrayShare struct {
	Name           string
	Protocol       string
	Server         string
	Port           int
	XrayConfigJSON []byte
}

func parseXrayShareLink(line string) (parsedXrayShare, bool) {
	scheme, body, ok := strings.Cut(strings.TrimSpace(line), "://")
	if !ok || body == "" {
		return parsedXrayShare{}, false
	}
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	switch scheme {
	case "vless":
		return parseXrayVLESS(line)
	case "vmess":
		return parseXrayVMess(line, body)
	case "trojan":
		return parseXrayTrojan(line)
	case "ss":
		return parseXrayShadowsocks(line, body)
	case "socks", "socks5", "socks5h":
		return parseXraySOCKS(line)
	case "http", "https":
		return parseXrayHTTP(line, scheme == "https")
	default:
		return parsedXrayShare{}, false
	}
}

func parseXrayVLESS(line string) (parsedXrayShare, bool) {
	u, err := url.Parse(line)
	if err != nil {
		return parsedXrayShare{}, false
	}
	server := cleanProxyAddress(u.Hostname())
	port := extractPort(u.Port())
	uid := ""
	if u.User != nil {
		uid = strings.TrimSpace(u.User.Username())
	}
	if server == "" || port == 0 || uid == "" {
		return parsedXrayShare{}, false
	}
	q := u.Query()
	encryption := strings.TrimSpace(q.Get("encryption"))
	if encryption == "" {
		encryption = "none"
	}
	settings := map[string]any{
		"address":    server,
		"port":       port,
		"id":         uid,
		"encryption": encryption,
	}
	if flow := strings.TrimSpace(q.Get("flow")); flow != "" {
		settings["flow"] = flow
	}
	outbound := map[string]any{
		"protocol":       "vless",
		"settings":       settings,
		"streamSettings": buildXrayStreamFromQuery(q, "none"),
	}
	encoded, ok := validateXrayOutbound(outbound)
	if !ok {
		return parsedXrayShare{}, false
	}
	return parsedXrayShare{
		Name:           sanitizeNodeName(u.Fragment, server, port),
		Protocol:       "vless",
		Server:         server,
		Port:           port,
		XrayConfigJSON: encoded,
	}, true
}

func parseXrayVMess(line, body string) (parsedXrayShare, bool) {
	if decoded, err := convert.TryDecodeBase64(strings.TrimSpace(body)); err == nil {
		var v map[string]any
		if json.Unmarshal(decoded, &v) == nil && len(v) > 0 {
			if extractPort(v["aid"]) > 0 {
				return parsedXrayShare{}, false
			}
			server := cleanProxyAddress(extractString(v["add"]))
			port := extractPort(v["port"])
			uid := strings.TrimSpace(extractString(v["id"]))
			if server == "" || port == 0 || uid == "" {
				return parsedXrayShare{}, false
			}
			scy := strings.TrimSpace(extractString(v["scy"]))
			if scy == "" {
				scy = "auto"
			}
			q := url.Values{}
			if netType := strings.TrimSpace(extractString(v["net"])); netType != "" {
				q.Set("type", netType)
			}
			if headerType := strings.TrimSpace(extractString(v["type"])); headerType != "" {
				q.Set("headerType", headerType)
			}
			if host := strings.TrimSpace(extractString(v["host"])); host != "" {
				q.Set("host", host)
			}
			if path := strings.TrimSpace(extractString(v["path"])); path != "" {
				q.Set("path", path)
				q.Set("serviceName", path)
			}
			if strings.EqualFold(strings.TrimSpace(extractString(v["tls"])), "tls") {
				q.Set("security", "tls")
			}
			if sni := strings.TrimSpace(extractString(v["sni"])); sni != "" {
				q.Set("sni", sni)
			}
			if fp := strings.TrimSpace(extractString(v["fp"])); fp != "" {
				q.Set("fp", fp)
			}
			if alpn := strings.TrimSpace(extractString(v["alpn"])); alpn != "" {
				q.Set("alpn", alpn)
			}
			outbound := map[string]any{
				"protocol": "vmess",
				"settings": map[string]any{
					"address":  server,
					"port":     port,
					"id":       uid,
					"security": scy,
				},
				"streamSettings": buildXrayStreamFromQuery(q, "none"),
			}
			encoded, ok := validateXrayOutbound(outbound)
			if !ok {
				return parsedXrayShare{}, false
			}
			return parsedXrayShare{
				Name:           sanitizeNodeName(extractString(v["ps"]), server, port),
				Protocol:       "vmess",
				Server:         server,
				Port:           port,
				XrayConfigJSON: encoded,
			}, true
		}
	}

	// Xray VMessAEAD share link URI fallback.
	u, err := url.Parse(line)
	if err != nil {
		return parsedXrayShare{}, false
	}
	server := cleanProxyAddress(u.Hostname())
	port := extractPort(u.Port())
	uid := ""
	if u.User != nil {
		uid = strings.TrimSpace(u.User.Username())
	}
	if server == "" || port == 0 || uid == "" {
		return parsedXrayShare{}, false
	}
	q := u.Query()
	scy := strings.TrimSpace(q.Get("encryption"))
	if scy == "" {
		scy = "auto"
	}
	outbound := map[string]any{
		"protocol": "vmess",
		"settings": map[string]any{
			"address":  server,
			"port":     port,
			"id":       uid,
			"security": scy,
		},
		"streamSettings": buildXrayStreamFromQuery(q, "none"),
	}
	encoded, ok := validateXrayOutbound(outbound)
	if !ok {
		return parsedXrayShare{}, false
	}
	return parsedXrayShare{
		Name:           sanitizeNodeName(u.Fragment, server, port),
		Protocol:       "vmess",
		Server:         server,
		Port:           port,
		XrayConfigJSON: encoded,
	}, true
}

func parseXrayTrojan(line string) (parsedXrayShare, bool) {
	u, err := url.Parse(line)
	if err != nil {
		return parsedXrayShare{}, false
	}
	server := cleanProxyAddress(u.Hostname())
	port := extractPort(u.Port())
	password := ""
	if u.User != nil {
		password = u.User.Username()
		if p, has := u.User.Password(); has {
			password = password + ":" + p
		}
	}
	if server == "" || port == 0 || password == "" {
		return parsedXrayShare{}, false
	}
	q := u.Query()
	settings := map[string]any{
		"address":  server,
		"port":     port,
		"password": password,
	}
	outbound := map[string]any{
		"protocol":       "trojan",
		"settings":       settings,
		"streamSettings": buildXrayStreamFromQuery(q, "tls"),
	}
	encoded, ok := validateXrayOutbound(outbound)
	if !ok {
		return parsedXrayShare{}, false
	}
	return parsedXrayShare{
		Name:           sanitizeNodeName(u.Fragment, server, port),
		Protocol:       "trojan",
		Server:         server,
		Port:           port,
		XrayConfigJSON: encoded,
	}, true
}

func parseXrayShadowsocks(line, body string) (parsedXrayShare, bool) {
	u, err := url.Parse(line)
	if err != nil {
		return parsedXrayShare{}, false
	}
	// Delegate plugin-based SS links to mihomo.
	if u.Query().Get("plugin") != "" {
		return parsedXrayShare{}, false
	}
	var method, password, server string
	var port int
	name := u.Fragment

	if u.User != nil && u.Hostname() != "" && u.Port() != "" {
		server = cleanProxyAddress(u.Hostname())
		port = extractPort(u.Port())
		if p, has := u.User.Password(); has {
			method = u.User.Username()
			password = p
		} else if decoded, decErr := convert.TryDecodeBase64(u.User.Username()); decErr == nil {
			method, password, _ = strings.Cut(string(decoded), ":")
		}
	} else {
		rawMain, frag, _ := strings.Cut(body, "#")
		if frag != "" {
			if unesc, ue := url.QueryUnescape(frag); ue == nil {
				name = unesc
			} else {
				name = frag
			}
		}
		rawMain, _, _ = strings.Cut(rawMain, "?")
		decoded, decErr := convert.TryDecodeBase64(strings.TrimSpace(rawMain))
		if decErr != nil {
			return parsedXrayShare{}, false
		}
		at := strings.LastIndexByte(string(decoded), '@')
		if at <= 0 {
			return parsedXrayShare{}, false
		}
		creds := string(decoded[:at])
		hostPort := string(decoded[at+1:])
		var okCut bool
		method, password, okCut = strings.Cut(creds, ":")
		if !okCut {
			return parsedXrayShare{}, false
		}
		h, pStr, splitErr := net.SplitHostPort(hostPort)
		if splitErr != nil {
			return parsedXrayShare{}, false
		}
		server = cleanProxyAddress(h)
		port = extractPort(pStr)
	}

	if server == "" || port == 0 || method == "" {
		return parsedXrayShare{}, false
	}
	outbound := map[string]any{
		"protocol": "shadowsocks",
		"settings": map[string]any{
			"address":  server,
			"port":     port,
			"method":   method,
			"password": password,
		},
	}
	encoded, ok := validateXrayOutbound(outbound)
	if !ok {
		return parsedXrayShare{}, false
	}
	return parsedXrayShare{
		Name:           sanitizeNodeName(name, server, port),
		Protocol:       "ss",
		Server:         server,
		Port:           port,
		XrayConfigJSON: encoded,
	}, true
}

func parseXraySOCKS(line string) (parsedXrayShare, bool) {
	u, err := url.Parse(line)
	if err != nil {
		return parsedXrayShare{}, false
	}
	server := cleanProxyAddress(u.Hostname())
	port := extractPort(u.Port())
	if server == "" || port == 0 {
		return parsedXrayShare{}, false
	}
	settings := map[string]any{
		"address": server,
		"port":    port,
	}
	if u.User != nil {
		user := u.User.Username()
		pass, hasPass := u.User.Password()
		if !hasPass && user != "" {
			if decoded, decErr := convert.TryDecodeBase64(user); decErr == nil {
				if du, dp, ok := strings.Cut(string(decoded), ":"); ok {
					user, pass = du, dp
				}
			}
		}
		if user != "" {
			settings["user"] = user
			settings["pass"] = pass
		}
	}
	outbound := map[string]any{
		"protocol": "socks",
		"settings": settings,
	}
	encoded, ok := validateXrayOutbound(outbound)
	if !ok {
		return parsedXrayShare{}, false
	}
	return parsedXrayShare{
		Name:           sanitizeNodeName(u.Fragment, server, port),
		Protocol:       "socks5",
		Server:         server,
		Port:           port,
		XrayConfigJSON: encoded,
	}, true
}

func parseXrayHTTP(line string, useTLS bool) (parsedXrayShare, bool) {
	u, err := url.Parse(line)
	if err != nil {
		return parsedXrayShare{}, false
	}
	server := cleanProxyAddress(u.Hostname())
	port := extractPort(u.Port())
	if port == 0 {
		if useTLS {
			port = 443
		} else {
			port = 80
		}
	}
	if server == "" {
		return parsedXrayShare{}, false
	}
	settings := map[string]any{
		"address": server,
		"port":    port,
	}
	if u.User != nil && u.User.Username() != "" {
		pass, _ := u.User.Password()
		settings["user"] = u.User.Username()
		settings["pass"] = pass
	}
	outbound := map[string]any{
		"protocol": "http",
		"settings": settings,
	}
	if useTLS {
		outbound["streamSettings"] = map[string]any{
			"network":  "raw",
			"security": "tls",
			"tlsSettings": map[string]any{
				"serverName": server,
			},
		}
	}
	encoded, ok := validateXrayOutbound(outbound)
	if !ok {
		return parsedXrayShare{}, false
	}
	return parsedXrayShare{
		Name:           sanitizeNodeName(u.Fragment, server, port),
		Protocol:       "http",
		Server:         server,
		Port:           port,
		XrayConfigJSON: encoded,
	}, true
}

func buildXrayStreamFromQuery(q url.Values, defaultSecurity string) map[string]any {
	network := strings.ToLower(strings.TrimSpace(q.Get("type")))
	switch network {
	case "", "tcp", "raw":
		network = "raw"
	case "splithttp":
		network = "xhttp"
	}
	security := strings.ToLower(strings.TrimSpace(q.Get("security")))
	if security == "" {
		if q.Get("pbk") != "" {
			security = "reality"
		} else {
			security = defaultSecurity
		}
	}
	if security == "" {
		security = "none"
	}

	stream := map[string]any{
		"network":  network,
		"security": security,
	}

	switch security {
	case "tls":
		tlsCfg := map[string]any{}
		if sni := strings.TrimSpace(q.Get("sni")); sni != "" {
			tlsCfg["serverName"] = sni
		} else if host := strings.TrimSpace(q.Get("host")); host != "" {
			tlsCfg["serverName"] = host
		}
		if fp := strings.TrimSpace(q.Get("fp")); fp != "" {
			tlsCfg["fingerprint"] = fp
		}
		if alpn := splitCSV(q.Get("alpn")); len(alpn) > 0 {
			tlsCfg["alpn"] = alpn
		}
		if pcs := strings.TrimSpace(q.Get("pcs")); pcs != "" {
			tlsCfg["pinnedPeerCertSha256"] = pcs
		}
		if ech := strings.TrimSpace(q.Get("ech")); ech != "" {
			tlsCfg["echConfigList"] = ech
		}
		stream["tlsSettings"] = tlsCfg
	case "reality":
		fp := strings.TrimSpace(q.Get("fp"))
		if fp == "" {
			fp = "chrome"
		}
		realityCfg := map[string]any{
			"fingerprint": fp,
			"publicKey":   strings.TrimSpace(q.Get("pbk")),
		}
		if sni := strings.TrimSpace(q.Get("sni")); sni != "" {
			realityCfg["serverName"] = sni
		}
		if sid := strings.TrimSpace(q.Get("sid")); sid != "" {
			realityCfg["shortId"] = sid
		}
		if spx := strings.TrimSpace(q.Get("spx")); spx != "" {
			realityCfg["spiderX"] = spx
		}
		if pqv := strings.TrimSpace(q.Get("pqv")); pqv != "" {
			realityCfg["mldsa65Verify"] = pqv
		}
		stream["realitySettings"] = realityCfg
	}

	switch network {
	case "raw":
		if strings.EqualFold(strings.TrimSpace(q.Get("headerType")), "http") {
			req := map[string]any{}
			if path := splitCSV(q.Get("path")); len(path) > 0 {
				req["path"] = path
			}
			if hosts := splitCSV(q.Get("host")); len(hosts) > 0 {
				req["headers"] = map[string]any{"Host": hosts}
			}
			stream["rawSettings"] = map[string]any{
				"header": map[string]any{
					"type":    "http",
					"request": req,
				},
			}
		}
	case "ws":
		ws := map[string]any{}
		path := q.Get("path")
		if ed := strings.TrimSpace(q.Get("ed")); ed != "" && !strings.Contains(path, "ed=") {
			if strings.Contains(path, "?") {
				path += "&ed=" + ed
			} else if path != "" {
				path += "?ed=" + ed
			} else {
				path = "/?ed=" + ed
			}
		}
		if path != "" {
			ws["path"] = path
		}
		if host := strings.TrimSpace(q.Get("host")); host != "" {
			ws["host"] = host
		}
		stream["wsSettings"] = ws
	case "httpupgrade":
		hu := map[string]any{}
		if path := q.Get("path"); path != "" {
			hu["path"] = path
		}
		if host := strings.TrimSpace(q.Get("host")); host != "" {
			hu["host"] = host
		}
		stream["httpupgradeSettings"] = hu
	case "grpc":
		grpcCfg := map[string]any{}
		if sn := strings.TrimSpace(q.Get("serviceName")); sn != "" {
			grpcCfg["serviceName"] = sn
		}
		if auth := strings.TrimSpace(q.Get("authority")); auth != "" {
			grpcCfg["authority"] = auth
		}
		if strings.EqualFold(strings.TrimSpace(q.Get("mode")), "multi") {
			grpcCfg["multiMode"] = true
		}
		stream["grpcSettings"] = grpcCfg
	case "xhttp":
		xhttpCfg := map[string]any{}
		if host := strings.TrimSpace(q.Get("host")); host != "" {
			xhttpCfg["host"] = host
		}
		if path := q.Get("path"); path != "" {
			xhttpCfg["path"] = path
		}
		if mode := strings.TrimSpace(q.Get("mode")); mode != "" {
			xhttpCfg["mode"] = mode
		}
		if extra := strings.TrimSpace(q.Get("extra")); extra != "" {
			var extraObj any
			if json.Unmarshal([]byte(extra), &extraObj) == nil {
				xhttpCfg["extra"] = sanitizeXrayValue(extraObj)
			}
		}
		stream["xhttpSettings"] = xhttpCfg
	case "kcp":
		kcpCfg := map[string]any{}
		if seed := q.Get("seed"); seed != "" {
			kcpCfg["seed"] = seed
		}
		if ht := strings.TrimSpace(q.Get("headerType")); ht != "" {
			kcpCfg["header"] = map[string]any{"type": ht}
		}
		stream["kcpSettings"] = kcpCfg
	}

	return stream
}

// clashMapToXrayOutbound translates a Clash/Mihomo proxy config map into a validated
// Xray-core outbound JSON for protocols supported by Xray.
func clashMapToXrayOutbound(cfg map[string]any) ([]byte, bool) {
	if len(cfg) == 0 {
		return nil, false
	}
	kind := normalizeProtocol(extractString(cfg["type"]), "")
	server := cleanProxyAddress(extractString(cfg["server"]))
	port := extractPort(cfg["port"])
	if server == "" || port == 0 {
		return nil, false
	}

	var outbound map[string]any
	switch kind {
	case "vless":
		uid := strings.TrimSpace(extractString(cfg["uuid"]))
		if uid == "" {
			return nil, false
		}
		enc := strings.TrimSpace(extractString(cfg["encryption"]))
		if enc == "" {
			enc = "none"
		}
		settings := map[string]any{
			"address":    server,
			"port":       port,
			"id":         uid,
			"encryption": enc,
		}
		if flow := strings.TrimSpace(extractString(cfg["flow"])); flow != "" {
			settings["flow"] = flow
		}
		stream, ok := buildXrayStreamFromClash(cfg, false)
		if !ok {
			return nil, false
		}
		outbound = map[string]any{
			"protocol":       "vless",
			"settings":       settings,
			"streamSettings": stream,
		}
	case "vmess":
		uid := strings.TrimSpace(extractString(cfg["uuid"]))
		if uid == "" {
			return nil, false
		}
		// Legacy VMess with alterId > 0 is deprecated in modern Xray AEAD.
		if extractPort(cfg["alterId"]) > 0 {
			return nil, false
		}
		scy := strings.TrimSpace(extractString(cfg["cipher"]))
		if scy == "" {
			scy = "auto"
		}
		stream, ok := buildXrayStreamFromClash(cfg, false)
		if !ok {
			return nil, false
		}
		outbound = map[string]any{
			"protocol": "vmess",
			"settings": map[string]any{
				"address":  server,
				"port":     port,
				"id":       uid,
				"security": scy,
			},
			"streamSettings": stream,
		}
	case "trojan":
		pass := extractString(cfg["password"])
		if pass == "" {
			return nil, false
		}
		stream, ok := buildXrayStreamFromClash(cfg, true)
		if !ok {
			return nil, false
		}
		outbound = map[string]any{
			"protocol": "trojan",
			"settings": map[string]any{
				"address":  server,
				"port":     port,
				"password": pass,
			},
			"streamSettings": stream,
		}
	case "ss":
		if strings.TrimSpace(extractString(cfg["plugin"])) != "" {
			return nil, false
		}
		cipher := strings.TrimSpace(extractString(cfg["cipher"]))
		pass := extractString(cfg["password"])
		if cipher == "" {
			return nil, false
		}
		outbound = map[string]any{
			"protocol": "shadowsocks",
			"settings": map[string]any{
				"address":  server,
				"port":     port,
				"method":   cipher,
				"password": pass,
			},
		}
	case "socks5":
		settings := map[string]any{"address": server, "port": port}
		if u := strings.TrimSpace(extractString(cfg["username"])); u != "" {
			settings["user"] = u
			settings["pass"] = extractString(cfg["password"])
		}
		outbound = map[string]any{
			"protocol": "socks",
			"settings": settings,
		}
	case "http":
		settings := map[string]any{"address": server, "port": port}
		if u := strings.TrimSpace(extractString(cfg["username"])); u != "" {
			settings["user"] = u
			settings["pass"] = extractString(cfg["password"])
		}
		outbound = map[string]any{
			"protocol": "http",
			"settings": settings,
		}
		if extractBool(cfg["tls"]) {
			stream, ok := buildXrayStreamFromClash(cfg, true)
			if !ok {
				return nil, false
			}
			outbound["streamSettings"] = stream
		}
	default:
		return nil, false
	}
	return validateXrayOutbound(outbound)
}

func buildXrayStreamFromClash(cfg map[string]any, defaultTLS bool) (map[string]any, bool) {
	network := strings.ToLower(strings.TrimSpace(extractString(cfg["network"])))
	switch network {
	case "", "tcp", "raw":
		network = "raw"
	case "ws":
		if wsOpts, ok := cfg["ws-opts"].(map[string]any); ok && extractBool(wsOpts["v2ray-http-upgrade"]) {
			network = "httpupgrade"
		}
	case "grpc", "xhttp", "httpupgrade", "kcp":
	case "h2", "http":
		// Delegate legacy HTTP/2 & HTTP-header Clash transports to mihomo.
		return nil, false
	default:
		return nil, false
	}

	security := "none"
	if _, hasReality := cfg["reality-opts"].(map[string]any); hasReality {
		security = "reality"
	} else if extractBool(cfg["tls"]) || defaultTLS {
		security = "tls"
	}

	stream := map[string]any{
		"network":  network,
		"security": security,
	}

	sni := strings.TrimSpace(extractString(cfg["servername"]))
	if sni == "" {
		sni = strings.TrimSpace(extractString(cfg["sni"]))
	}
	fp := strings.TrimSpace(extractString(cfg["client-fingerprint"]))

	switch security {
	case "tls":
		tlsCfg := map[string]any{}
		if sni != "" {
			tlsCfg["serverName"] = sni
		}
		if fp != "" {
			tlsCfg["fingerprint"] = fp
		}
		if alpn := extractStringSlice(cfg["alpn"]); len(alpn) > 0 {
			tlsCfg["alpn"] = alpn
		}
		if pin := strings.TrimSpace(extractString(cfg["fingerprint"])); pin != "" {
			tlsCfg["pinnedPeerCertSha256"] = pin
		}
		stream["tlsSettings"] = tlsCfg
	case "reality":
		realityOpts, _ := cfg["reality-opts"].(map[string]any)
		pubKey := strings.TrimSpace(extractString(realityOpts["public-key"]))
		if pubKey == "" {
			return nil, false
		}
		if fp == "" {
			fp = "chrome"
		}
		realityCfg := map[string]any{
			"fingerprint": fp,
			"publicKey":   pubKey,
		}
		if sni != "" {
			realityCfg["serverName"] = sni
		}
		if sid := strings.TrimSpace(extractString(realityOpts["short-id"])); sid != "" {
			realityCfg["shortId"] = sid
		}
		stream["realitySettings"] = realityCfg
	}

	switch network {
	case "ws":
		if wsOpts, ok := cfg["ws-opts"].(map[string]any); ok {
			ws := map[string]any{}
			if path := extractString(wsOpts["path"]); path != "" {
				ws["path"] = path
			}
			if hdrs, ok := wsOpts["headers"].(map[string]any); ok {
				headers := map[string]string{}
				for k, v := range hdrs {
					vs := strings.TrimSpace(extractString(v))
					if vs == "" {
						continue
					}
					if strings.EqualFold(k, "host") {
						ws["host"] = vs
					} else {
						headers[k] = vs
					}
				}
				if len(headers) > 0 {
					ws["headers"] = headers
				}
			}
			stream["wsSettings"] = ws
		}
	case "httpupgrade":
		if wsOpts, ok := cfg["ws-opts"].(map[string]any); ok {
			hu := map[string]any{}
			if path := extractString(wsOpts["path"]); path != "" {
				hu["path"] = path
			}
			if hdrs, ok := wsOpts["headers"].(map[string]any); ok {
				for k, v := range hdrs {
					if strings.EqualFold(k, "host") {
						if vs := strings.TrimSpace(extractString(v)); vs != "" {
							hu["host"] = vs
						}
					}
				}
			}
			stream["httpupgradeSettings"] = hu
		}
	case "grpc":
		if grpcOpts, ok := cfg["grpc-opts"].(map[string]any); ok {
			g := map[string]any{}
			if sn := strings.TrimSpace(extractString(grpcOpts["grpc-service-name"])); sn != "" {
				g["serviceName"] = sn
			}
			stream["grpcSettings"] = g
		}
	case "xhttp":
		if xOpts, ok := cfg["xhttp-opts"].(map[string]any); ok {
			x := map[string]any{}
			if host := strings.TrimSpace(extractString(xOpts["host"])); host != "" {
				x["host"] = host
			}
			if path := extractString(xOpts["path"]); path != "" {
				x["path"] = path
			}
			if mode := strings.TrimSpace(extractString(xOpts["mode"])); mode != "" {
				x["mode"] = mode
			}
			stream["xhttpSettings"] = x
		}
	}

	return stream, true
}

// extractXrayJSONOutbounds parses Xray/V2Ray config.json files ({"outbounds": [...]}),
// arrays of outbounds, or a single outbound JSON object into validated Xray nodes.
func extractXrayJSONOutbounds(data []byte) ([]parsedProxyNode, int, bool) {
	if len(data) == 0 || (data[0] != '{' && data[0] != '[') {
		return nil, 0, false
	}

	var rawOutbounds []map[string]any
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if json.Unmarshal(data, &doc) == nil && len(doc.Outbounds) > 0 {
		rawOutbounds = doc.Outbounds
	} else {
		var list []map[string]any
		if json.Unmarshal(data, &list) == nil && len(list) > 0 {
			for _, item := range list {
				if strings.TrimSpace(extractString(item["protocol"])) != "" {
					rawOutbounds = list
					break
				}
			}
		} else {
			var single map[string]any
			if json.Unmarshal(data, &single) == nil && strings.TrimSpace(extractString(single["protocol"])) != "" {
				rawOutbounds = []map[string]any{single}
			}
		}
	}
	if len(rawOutbounds) == 0 {
		return nil, 0, false
	}

	nodes := make([]parsedProxyNode, 0, min(len(rawOutbounds), maxNodesPerSource))
	skipped := 0
	for _, raw := range rawOutbounds {
		if len(nodes) >= maxNodesPerSource {
			skipped++
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(extractString(raw["protocol"])))
		switch proto {
		case "", "freedom", "blackhole", "dns", "loopback", "direct", "reject":
			continue
		}
		server, port := extractXrayOutboundEndpoint(proto, raw["settings"])
		if server == "" || port == 0 {
			skipped++
			continue
		}
		tag := strings.TrimSpace(extractString(raw["tag"]))
		if strings.EqualFold(tag, "proxy") || strings.EqualFold(tag, "direct") {
			tag = ""
		}
		encoded, ok := validateXrayOutbound(raw)
		if !ok {
			skipped++
			continue
		}
		nodes = append(nodes, parsedProxyNode{
			Name:           sanitizeNodeName(tag, server, port),
			Protocol:       normalizeProtocol(proto, proto),
			Server:         server,
			Port:           port,
			XrayConfigJSON: encoded,
		})
	}
	return nodes, skipped, true
}

func extractXrayOutboundEndpoint(proto string, rawSettings any) (string, int) {
	settings, ok := rawSettings.(map[string]any)
	if !ok {
		return "", 0
	}
	if addr := cleanProxyAddress(extractString(settings["address"])); addr != "" {
		if port := extractPort(settings["port"]); port > 0 {
			return addr, port
		}
	}
	for _, key := range []string{"vnext", "servers"} {
		list, ok := settings[key].([]any)
		if !ok || len(list) == 0 {
			continue
		}
		first, ok := list[0].(map[string]any)
		if !ok {
			continue
		}
		addr := cleanProxyAddress(extractString(first["address"]))
		port := extractPort(first["port"])
		if addr != "" && port > 0 {
			return addr, port
		}
	}
	return "", 0
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseBoolParam(raw string) bool {
	v := strings.ToLower(strings.TrimSpace(raw))
	return v == "1" || v == "true" || v == "yes"
}

func extractBool(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return parseBoolParam(val)
	case int:
		return val != 0
	case float64:
		return val != 0
	default:
		return false
	}
}

func extractStringSlice(v any) []string {
	switch val := v.(type) {
	case []string:
		return val
	case []any:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s := strings.TrimSpace(extractString(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		return splitCSV(val)
	default:
		return nil
	}
}

type cachedXrayEntry struct {
	hash     [32]byte
	instance *core.Instance
}

type xrayNodeRuntime struct {
	mu      sync.Mutex
	gen     uint64
	entries map[string]cachedXrayEntry
}

func newXrayNodeRuntime() *xrayNodeRuntime {
	return &xrayNodeRuntime{entries: make(map[string]cachedXrayEntry)}
}

func (r *xrayNodeRuntime) getCached(nodeID string, sum [32]byte) *core.Instance {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.entries[nodeID]; ok && existing.hash == sum {
		return existing.instance
	}
	return nil
}

func (r *xrayNodeRuntime) getOrCreate(nodeID string, configJSON []byte) (*core.Instance, error) {
	sum := sha256.Sum256(configJSON)

	r.mu.Lock()
	gen := r.gen
	if existing, ok := r.entries[nodeID]; ok && existing.hash == sum {
		r.mu.Unlock()
		return existing.instance, nil
	}
	r.mu.Unlock()

	inst, err := buildXrayInstance(configJSON)
	if err != nil {
		return nil, errors.New("无法初始化 Xray 代理节点")
	}
	if err := inst.Start(); err != nil {
		_ = inst.Close()
		return nil, errors.New("无法启动 Xray 代理节点")
	}

	var replaced *core.Instance
	r.mu.Lock()
	if r.gen != gen {
		r.mu.Unlock()
		_ = inst.Close()
		return nil, errors.New("代理运行环境已重置")
	}
	if existing, ok := r.entries[nodeID]; ok {
		if existing.hash == sum {
			r.mu.Unlock()
			_ = inst.Close()
			return existing.instance, nil
		}
		replaced = existing.instance
	}
	r.entries[nodeID] = cachedXrayEntry{hash: sum, instance: inst}
	r.mu.Unlock()

	if replaced != nil {
		_ = replaced.Close()
	}
	return inst, nil
}

type xrayLifetimeConn struct {
	net.Conn
	cancel context.CancelFunc
}

func (c *xrayLifetimeConn) Close() error {
	c.cancel()
	return c.Conn.Close()
}

func dialXrayInstance(ctx context.Context, inst *core.Instance, addr string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, errors.New("目标地址格式无效")
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum < 1 || portNum > 65535 {
		return nil, errors.New("目标地址格式无效")
	}
	// Xray's core.Dial binds the entire tunnel lifetime (routedDispatch) to the
	// passed context rather than just the dial phase. Detach from the caller's
	// dial context so canceling it after handshake never kills a live SSH/SFTP
	// session, and tie the Xray session context strictly to conn.Close().
	connCtx, connCancel := context.WithCancel(context.WithoutCancel(ctx))
	dest := xnet.TCPDestination(xnet.ParseAddress(host), xnet.Port(portNum))
	conn, err := core.Dial(connCtx, inst, dest)
	if err != nil {
		connCancel()
		return nil, err
	}
	return &xrayLifetimeConn{Conn: conn, cancel: connCancel}, nil
}

func (r *xrayNodeRuntime) dial(ctx context.Context, nodeID string, configJSON []byte, addr string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inst, err := r.getOrCreate(nodeID, configJSON)
	if err != nil {
		return nil, err
	}
	return dialXrayInstance(ctx, inst, addr)
}

func (r *xrayNodeRuntime) urlTest(ctx context.Context, nodeID string, configJSON []byte, testURL string) (int, error) {
	// Reuse an already-cached active instance if present, otherwise spin up a
	// short-lived instance so batch speed tests never leak thousands of runtimes.
	sum := sha256.Sum256(configJSON)
	inst := r.getCached(nodeID, sum)
	if inst == nil {
		created, err := buildXrayInstance(configJSON)
		if err != nil {
			return 0, errors.New("无法初始化 Xray 代理节点")
		}
		if err := created.Start(); err != nil {
			_ = created.Close()
			return 0, errors.New("无法启动 Xray 代理节点")
		}
		defer created.Close()
		inst = created
	}

	tr := &http.Transport{
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 6 * time.Second,
		DialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dialXrayInstance(dialCtx, inst, addr)
			if err != nil {
				return nil, err
			}
			// Ensure Xray cnc.Connection aborts promptly on test timeout or cancellation.
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			return &cancelGuardConn{Conn: conn, stop: stop}, nil
		},
	}
	defer tr.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, testURL, nil)
	if err != nil {
		return 0, err
	}
	started := time.Now()
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	ms := int(time.Since(started).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ms, nil
}

type cancelGuardConn struct {
	net.Conn
	stop func() bool
}

func (c *cancelGuardConn) Close() error {
	c.stop()
	return c.Conn.Close()
}

func (r *xrayNodeRuntime) evict(ids ...string) {
	if len(ids) == 0 {
		return
	}
	var toClose []*core.Instance
	r.mu.Lock()
	r.gen++
	for _, id := range ids {
		if entry, ok := r.entries[id]; ok {
			toClose = append(toClose, entry.instance)
			delete(r.entries, id)
		}
	}
	r.mu.Unlock()
	for _, inst := range toClose {
		_ = inst.Close()
	}
}

func (r *xrayNodeRuntime) closeAll() {
	r.mu.Lock()
	r.gen++
	toClose := make([]*core.Instance, 0, len(r.entries))
	for _, entry := range r.entries {
		toClose = append(toClose, entry.instance)
	}
	clear(r.entries)
	r.mu.Unlock()
	for _, inst := range toClose {
		_ = inst.Close()
	}
}

package config

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/kannafay/termigo/internal/storage"
	"golang.org/x/net/proxy"
)

const (
	ProxyOff        = ""
	ProxySystem     = "system"
	ProxyHTTP       = "http"
	ProxySOCKS5     = "socks5"
	ProxyTypeNode   = "node"
	ProxyCoreAuto   = ""
	ProxyCoreXray   = "xray"
	ProxyCoreMihomo = "mihomo"
)

// CustomProxy is the public view of one saved custom HTTP/SOCKS5 proxy profile.
// Plaintext proxy passwords never cross the Wails RPC boundary.
type CustomProxy struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"` // "http" | "socks5"
	Address     string `json:"address"`
	Port        int    `json:"port"`
	User        string `json:"user,omitempty"`
	HasPassword bool   `json:"hasPassword,omitempty"`
}

// CustomProxyUpdate carries create/edit/test fields for one custom HTTP/SOCKS5 proxy profile.
type CustomProxyUpdate struct {
	ID             string `json:"id,omitempty"` // "" = create new
	Name           string `json:"name,omitempty"`
	Type           string `json:"type"` // "http" | "socks5"
	Address        string `json:"address"`
	Port           int    `json:"port"`
	User           string `json:"user,omitempty"`
	PasswordAction string `json:"passwordAction,omitempty"` // "", "store", "clear"
	Password       string `json:"password,omitempty"`
	Activate       bool   `json:"activate,omitempty"`
}

// ProxyConfig is the public view of Termigo's global proxy settings.
// Plaintext proxy passwords never cross the Wails RPC boundary.
type ProxyConfig struct {
	Type          string        `json:"type"`
	Address       string        `json:"address,omitempty"`
	Port          int           `json:"port,omitempty"`
	User          string        `json:"user,omitempty"`
	HasPassword   bool          `json:"hasPassword,omitempty"`
	CustomID      string        `json:"customId,omitempty"`
	CustomProxies []CustomProxy `json:"customProxies,omitempty"`
	NodeID        string        `json:"nodeId,omitempty"`
	Core          string        `json:"core,omitempty"`          // "", "xray", "mihomo"
	XrayVersion   string        `json:"xrayVersion,omitempty"`   // "" = builtin, or installed tag
	MihomoVersion string        `json:"mihomoVersion,omitempty"` // "" = builtin, or installed tag
	ApplyApp      bool          `json:"applyApp"`
	ApplySSH      bool          `json:"applySsh"`
	BypassLocal   bool          `json:"bypassLocal"`
}

// ProxyUpdate carries user changes from Settings -> Proxy.
type ProxyUpdate struct {
	ProxyConfig
	PasswordAction string `json:"passwordAction,omitempty"` // "", "store", "clear"
	Password       string `json:"password,omitempty"`
}

// ResolvedProxy is the active runtime proxy endpoint (including decrypted password if set).
type ResolvedProxy struct {
	Type     string
	Address  string
	Port     int
	User     string
	Password string
	NodeID   string
}

type storedCustomProxy struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Address        string `json:"address"`
	Port           int    `json:"port"`
	User           string `json:"user,omitempty"`
	Password       string `json:"password,omitempty"`
	SealedPassword []byte `json:"sealedPassword,omitempty"`
}

func (c storedCustomProxy) public() CustomProxy {
	return CustomProxy{
		ID:          c.ID,
		Name:        c.Name,
		Type:        c.Type,
		Address:     c.Address,
		Port:        c.Port,
		User:        c.User,
		HasPassword: c.Password != "" || len(c.SealedPassword) > 0,
	}
}

type storedProxy struct {
	Version        int                 `json:"version"`
	Type           string              `json:"type"`
	Address        string              `json:"address,omitempty"`
	Port           int                 `json:"port,omitempty"`
	User           string              `json:"user,omitempty"`
	Password       string              `json:"password,omitempty"`
	SealedPassword []byte              `json:"sealedPassword,omitempty"`
	CustomID       string              `json:"customId,omitempty"`
	CustomProxies  []storedCustomProxy `json:"customProxies,omitempty"`
	NodeID         string              `json:"nodeId,omitempty"`
	Core           string              `json:"core,omitempty"`
	XrayVersion    string              `json:"xrayVersion,omitempty"`
	MihomoVersion  string              `json:"mihomoVersion,omitempty"`
	ApplyApp       bool                `json:"applyApp"`
	ApplySSH       bool                `json:"applySsh"`
	BypassLocal    bool                `json:"bypassLocal"`
}

func defaultStoredProxy() storedProxy {
	return storedProxy{
		Version:     1,
		ApplyApp:    true,
		ApplySSH:    true,
		BypassLocal: true,
	}
}

func (p storedProxy) public() ProxyConfig {
	customs := make([]CustomProxy, 0, len(p.CustomProxies))
	for _, cp := range p.CustomProxies {
		customs = append(customs, cp.public())
	}
	return ProxyConfig{
		Type:          p.Type,
		Address:       p.Address,
		Port:          p.Port,
		User:          p.User,
		HasPassword:   p.Password != "" || len(p.SealedPassword) > 0,
		CustomID:      p.CustomID,
		CustomProxies: customs,
		NodeID:        p.NodeID,
		Core:          p.Core,
		XrayVersion:   p.XrayVersion,
		MihomoVersion: p.MihomoVersion,
		ApplyApp:      p.ApplyApp,
		ApplySSH:      p.ApplySSH,
		BypassLocal:   p.BypassLocal,
	}
}

func storeProxySecret(plain string, encrypt bool) (string, []byte, error) {
	if plain == "" {
		return "", nil, nil
	}
	if !encrypt {
		return plain, nil, nil
	}
	buf := []byte(plain)
	defer clear(buf)
	sealed, err := protectProxySecret(buf)
	if err != nil {
		return "", nil, err
	}
	return "", sealed, nil
}

func readProxySecret(plain string, sealed []byte) (string, error) {
	if plain != "" {
		return plain, nil
	}
	if len(sealed) == 0 {
		return "", nil
	}
	raw, err := unprotectProxySecret(sealed)
	if err != nil {
		return "", err
	}
	defer clear(raw)
	return string(raw), nil
}

// SetProxyPasswordEncryption configures whether newly saved proxy passwords
// are encrypted with Windows DPAPI (true) or stored in plaintext (false).
//
//wails:ignore
func (s *Service) SetProxyPasswordEncryption(encrypted bool) {
	s.proxyMu.Lock()
	s.proxyEncrypt = encrypted
	s.proxyMu.Unlock()
}

// ConvertProxyPasswordEncryption updates the proxy password storage mode and
// immediately converts any existing passwords in proxy.json.
//
//wails:ignore
func (s *Service) ConvertProxyPasswordEncryption(encrypted bool) error {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if _, err := os.Stat(s.proxyPath()); errors.Is(err, os.ErrNotExist) {
		s.proxyEncrypt = encrypted
		return nil
	}
	existing, err := s.loadProxyLocked()
	if err != nil {
		return err
	}
	next := existing
	next.CustomProxies = cloneStoredCustomProxies(existing.CustomProxies)
	changed := false

	convertField := func(plain string, sealed []byte) (string, []byte, bool, error) {
		if plain == "" && len(sealed) == 0 {
			return "", nil, false, nil
		}
		if encrypted && len(sealed) > 0 && plain == "" {
			return "", sealed, false, nil
		}
		if !encrypted && plain != "" && len(sealed) == 0 {
			return plain, nil, false, nil
		}
		raw, err := readProxySecret(plain, sealed)
		if err != nil {
			return "", nil, false, err
		}
		newPlain, newSealed, err := storeProxySecret(raw, encrypted)
		if err != nil {
			return "", nil, false, err
		}
		return newPlain, newSealed, true, nil
	}

	var didChange bool
	next.Password, next.SealedPassword, didChange, err = convertField(next.Password, next.SealedPassword)
	if err != nil {
		return err
	}
	if didChange {
		changed = true
	}
	for i := range next.CustomProxies {
		cp := &next.CustomProxies[i]
		cp.Password, cp.SealedPassword, didChange, err = convertField(cp.Password, cp.SealedPassword)
		if err != nil {
			return err
		}
		if didChange {
			changed = true
		}
	}
	if changed {
		if err := s.persistProxyLocked(next); err != nil {
			return err
		}
	}
	s.proxyEncrypt = encrypted
	return nil
}

var proxyHostLabel = regexp.MustCompile(`^[a-zA-Z0-9_](?:[a-zA-Z0-9_-]{0,61}[a-zA-Z0-9_])?$`)

func cleanProxyAddress(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	return s
}

func validProxyAddress(address string) bool {
	if address == "" || len(address) > 253 {
		return false
	}
	if ip, err := netip.ParseAddr(address); err == nil {
		return ip.Zone() == ""
	}
	for _, part := range strings.Split(strings.TrimSuffix(address, "."), ".") {
		if !proxyHostLabel.MatchString(part) {
			return false
		}
	}
	return true
}

// IsLocalAddress reports whether host refers to localhost or a private/link-local LAN address.
func IsLocalAddress(host string) bool {
	cleaned := strings.ToLower(strings.TrimSuffix(cleanProxyAddress(host), "."))
	if cleaned == "" {
		return false
	}
	if cleaned == "localhost" || strings.HasSuffix(cleaned, ".localhost") || strings.HasSuffix(cleaned, ".local") {
		return true
	}
	ip, err := netip.ParseAddr(cleaned)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func (s *Service) proxyPath() string {
	return filepath.Join(s.profile.Directory, "proxy.json")
}

func (s *Service) loadProxyLocked() (storedProxy, error) {
	if s.proxyLoaded {
		return s.proxy, nil
	}
	data, err := os.ReadFile(s.proxyPath())
	if errors.Is(err, os.ErrNotExist) {
		s.proxy = defaultStoredProxy()
		s.proxyLoaded = true
		return s.proxy, nil
	}
	if err != nil {
		return defaultStoredProxy(), errors.New("无法读取代理配置")
	}
	var item storedProxy
	if json.Unmarshal(data, &item) != nil {
		return defaultStoredProxy(), errors.New("代理配置格式无效")
	}
	if item.Version == 0 {
		item.Version = 1
	}
	if item.Type != ProxyOff && item.Type != ProxySystem && item.Type != ProxyHTTP && item.Type != ProxySOCKS5 && item.Type != ProxyTypeNode {
		item.Type = ProxyOff
	}
	if item.Core != ProxyCoreAuto && item.Core != ProxyCoreXray && item.Core != ProxyCoreMihomo {
		item.Core = ProxyCoreAuto
	}
	if item.XrayVersion != "" && !validCoreVersion(item.XrayVersion) {
		item.XrayVersion = ""
	}
	if item.MihomoVersion != "" && !validCoreVersion(item.MihomoVersion) {
		item.MihomoVersion = ""
	}
	item = normalizeStoredCustomProxies(item)
	s.proxy = item
	s.proxyLoaded = true
	return s.proxy, nil
}

func (s *Service) persistProxyLocked(next storedProxy) error {
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return errors.New("保存代理配置失败")
	}
	data = append(data, '\n')
	if err := storage.Replace(s.proxyPath(), "proxy-*.tmp", func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return errors.New("保存代理配置失败")
	}
	s.proxy = next
	s.proxyLoaded = true
	s.proxyGen++
	return nil
}

// GetProxy returns the current public global proxy settings.
func (s *Service) GetProxy() (ProxyConfig, error) {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	item, err := s.loadProxyLocked()
	if err != nil {
		return defaultStoredProxy().public(), err
	}
	return item.public(), nil
}

func validateProxyUpdate(update ProxyUpdate, existing storedProxy, encrypt bool) (storedProxy, error) {
	kind := strings.ToLower(strings.TrimSpace(update.Type))
	if kind != ProxyOff && kind != ProxySystem && kind != ProxyHTTP && kind != ProxySOCKS5 && kind != ProxyTypeNode {
		return storedProxy{}, errors.New("不支持的代理类型")
	}
	addr := cleanProxyAddress(update.Address)
	user := strings.TrimSpace(update.User)
	port := update.Port
	nodeID := strings.TrimSpace(update.NodeID)
	if len(nodeID) > 128 || strings.IndexFunc(nodeID, unicode.IsControl) >= 0 {
		return storedProxy{}, errors.New("代理节点标识无效")
	}

	switch kind {
	case ProxyHTTP, ProxySOCKS5:
		if !validProxyAddress(addr) {
			return storedProxy{}, errors.New("请输入有效的代理地址")
		}
		if port < 1 || port > 65535 {
			return storedProxy{}, errors.New("代理端口须在 1 到 65535 之间")
		}
		if len(user) > 255 || strings.IndexFunc(user, unicode.IsControl) >= 0 || (kind == ProxyHTTP && strings.Contains(user, ":")) {
			return storedProxy{}, errors.New("代理用户名无效")
		}
		if nodeID == "" {
			nodeID = existing.NodeID
		}
	case ProxySystem:
		if !validProxyAddress(addr) {
			addr = existing.Address
		}
		if port < 1 || port > 65535 {
			port = existing.Port
		}
		if len(user) > 255 || strings.IndexFunc(user, unicode.IsControl) >= 0 {
			user = existing.User
		}
		if nodeID == "" {
			nodeID = existing.NodeID
		}
	case ProxyTypeNode:
		if nodeID == "" {
			return storedProxy{}, errors.New("请选择一个代理节点")
		}
		if !validProxyAddress(addr) {
			addr = existing.Address
		}
		if port < 1 || port > 65535 {
			port = existing.Port
		}
		if len(user) > 255 || strings.IndexFunc(user, unicode.IsControl) >= 0 {
			user = existing.User
		}
	default:
		if !validProxyAddress(addr) {
			addr = ""
		}
		if port < 1 || port > 65535 {
			port = 0
		}
		if len(user) > 255 || strings.IndexFunc(user, unicode.IsControl) >= 0 {
			user = ""
		}
		if nodeID == "" {
			nodeID = existing.NodeID
		}
	}

	var plainPass string
	var sealed []byte
	switch update.PasswordAction {
	case "":
		plainPass = existing.Password
		sealed = append([]byte(nil), existing.SealedPassword...)
		if kind == ProxySOCKS5 && user != "" && existing.Type != ProxySOCKS5 && (plainPass != "" || len(sealed) > 0) {
			if raw, err := readProxySecret(plainPass, sealed); err == nil && len(raw) > 255 {
				return storedProxy{}, errors.New("SOCKS5 代理密码最多 255 字节")
			}
		}
	case "clear":
		plainPass = ""
		sealed = nil
	case "store":
		if len(update.Password) > 4096 {
			return storedProxy{}, errors.New("代理密码过长")
		}
		if kind == ProxySOCKS5 && len(update.Password) > 255 {
			return storedProxy{}, errors.New("SOCKS5 代理密码最多 255 字节")
		}
		if update.Password != "" {
			var err error
			plainPass, sealed, err = storeProxySecret(update.Password, encrypt)
			if err != nil {
				return storedProxy{}, err
			}
		}
	default:
		return storedProxy{}, errors.New("无效的代理密码操作")
	}

	if user == "" {
		plainPass = ""
		sealed = nil
	}

	corePref := strings.ToLower(strings.TrimSpace(update.Core))
	if corePref == "auto" {
		corePref = ProxyCoreAuto
	}
	if corePref != ProxyCoreAuto && corePref != ProxyCoreXray && corePref != ProxyCoreMihomo {
		return storedProxy{}, errors.New("不支持的代理内核")
	}

	xrayVer := existing.XrayVersion
	if v := strings.TrimSpace(update.XrayVersion); v != "" {
		if strings.EqualFold(v, "builtin") {
			xrayVer = ""
		} else if validCoreVersion(v) {
			xrayVer = v
		}
	}
	mihomoVer := existing.MihomoVersion
	if v := strings.TrimSpace(update.MihomoVersion); v != "" {
		if strings.EqualFold(v, "builtin") {
			mihomoVer = ""
		} else if validCoreVersion(v) {
			mihomoVer = v
		}
	}

	customs := cloneStoredCustomProxies(existing.CustomProxies)
	customID := existing.CustomID
	if requested := strings.TrimSpace(update.CustomID); requested != "" {
		if idx := findStoredCustomProxyIndex(customs, requested); idx >= 0 {
			customID = requested
		}
	}

	next := storedProxy{
		Version:        1,
		Type:           kind,
		Address:        addr,
		Port:           port,
		User:           user,
		Password:       plainPass,
		SealedPassword: sealed,
		CustomID:       customID,
		CustomProxies:  customs,
		NodeID:         nodeID,
		Core:           corePref,
		XrayVersion:    xrayVer,
		MihomoVersion:  mihomoVer,
		ApplyApp:       update.ApplyApp,
		ApplySSH:       update.ApplySSH,
		BypassLocal:    update.BypassLocal,
	}
	if kind == ProxyHTTP || kind == ProxySOCKS5 {
		next = syncCustomProxyFromActive(next)
	}
	return next, nil
}

// SaveProxy validates, persists, and immediately activates global proxy settings.
func (s *Service) SaveProxy(update ProxyUpdate) (ProxyConfig, error) {
	if strings.ToLower(strings.TrimSpace(update.Type)) == ProxyTypeNode {
		nodeID := strings.TrimSpace(update.NodeID)
		if nodeID == "" {
			cfg, _ := s.GetProxy()
			return cfg, errors.New("请选择一个代理节点")
		}
		if !s.hasProxyNode(nodeID) {
			cfg, _ := s.GetProxy()
			return cfg, ErrProxyNodeNotFound
		}
	}
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	existing, err := s.loadProxyLocked()
	if err != nil {
		return existing.public(), err
	}
	next, err := validateProxyUpdate(update, existing, s.proxyEncrypt)
	if err != nil {
		return existing.public(), err
	}
	if err := s.persistProxyLocked(next); err != nil {
		return existing.public(), err
	}
	return next.public(), nil
}

// ResetProxy removes proxy.json and proxy_nodes.json, restoring default global proxy settings immediately.
func (s *Service) ResetProxy() (ProxyConfig, error) {
	if err := s.resetProxyNodes(); err != nil {
		cfg, _ := s.GetProxy()
		return cfg, err
	}
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if err := os.Remove(s.proxyPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return s.proxy.public(), errors.New("重置代理配置失败")
	}
	s.proxy = defaultStoredProxy()
	s.proxyLoaded = true
	s.proxyGen++
	return s.proxy.public(), nil
}

// TestProxy checks connectivity against the given proxy settings,
// returning elapsed latency in milliseconds.
func (s *Service) TestProxy(ctx context.Context, update ProxyUpdate) (int, error) {
	kind := strings.ToLower(strings.TrimSpace(update.Type))
	if kind == ProxyTypeNode {
		nodeID := strings.TrimSpace(update.NodeID)
		if nodeID == "" {
			return 0, errors.New("请先选择一个代理节点")
		}
		res, err := s.TestProxyNode(ctx, nodeID)
		if err != nil {
			return 0, err
		}
		if res.LatencyMs <= 0 {
			if res.Error != "" {
				return 0, errors.New(res.Error)
			}
			return 0, errors.New("代理节点测速失败")
		}
		return res.LatencyMs, nil
	}

	if kind == ProxySystem {
		raw := s.readSystemProxy()
		ep, ok := raw.pick(false)
		if !ok {
			return 0, errors.New("当前未检测到已启用的系统代理")
		}
		return dialAndTestProxyEndpoint(ctx, ep.Type, ep.Address, ep.Port, ep.User, ep.Password)
	}

	s.proxyMu.Lock()
	existing, _ := s.loadProxyLocked()
	s.proxyMu.Unlock()

	if kind != ProxyHTTP && kind != ProxySOCKS5 {
		return 0, errors.New("请先选择代理类型")
	}
	addr := cleanProxyAddress(update.Address)
	user := strings.TrimSpace(update.User)
	if !validProxyAddress(addr) {
		return 0, errors.New("请输入有效的代理地址")
	}
	if update.Port < 1 || update.Port > 65535 {
		return 0, errors.New("代理端口须在 1 到 65535 之间")
	}
	if len(user) > 255 || strings.IndexFunc(user, unicode.IsControl) >= 0 || (kind == ProxyHTTP && strings.Contains(user, ":")) {
		return 0, errors.New("代理用户名无效")
	}

	var password string
	if user != "" {
		switch update.PasswordAction {
		case "store":
			password = update.Password
		case "clear":
			password = ""
		default:
			var err error
			password, err = readProxySecret(existing.Password, existing.SealedPassword)
			if err != nil {
				return 0, err
			}
		}
		if kind == ProxySOCKS5 && len(password) > 255 {
			return 0, errors.New("SOCKS5 代理密码最多 255 字节")
		}
	}

	return dialAndTestProxyEndpoint(ctx, kind, addr, update.Port, user, password)
}

func dialAndTestProxyEndpoint(ctx context.Context, kind, addr string, port int, user, password string) (int, error) {
	testCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	endpoint := net.JoinHostPort(addr, strconv.Itoa(port))
	started := time.Now()
	conn, err := (&net.Dialer{}).DialContext(testCtx, "tcp", endpoint)
	if err != nil {
		return 0, errors.New("无法连接到代理服务器，请检查地址和端口")
	}
	defer conn.Close()
	if deadline, ok := testCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if kind == ProxySOCKS5 {
		if err := verifySOCKS5Greeting(conn, user, password); err != nil {
			return 0, err
		}
	}
	ms := int(time.Since(started).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ms, nil
}

func verifySOCKS5Greeting(conn net.Conn, user, password string) error {
	methods := []byte{0x00}
	if user != "" {
		methods = []byte{0x02, 0x00}
	}
	greeting := append([]byte{0x05, byte(len(methods))}, methods...)
	if _, err := conn.Write(greeting); err != nil {
		return errors.New("SOCKS5 代理握手失败")
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return errors.New("SOCKS5 代理响应无效")
	}
	if reply[0] != 0x05 {
		return errors.New("目标端口不是有效的 SOCKS5 代理")
	}
	switch reply[1] {
	case 0x00:
		return nil
	case 0x02:
		if user == "" {
			return errors.New("SOCKS5 代理需要用户名和密码认证")
		}
		if len(user) > 255 {
			return errors.New("代理用户名无效")
		}
		if len(password) > 255 {
			return errors.New("SOCKS5 代理密码最多 255 字节")
		}
		req := make([]byte, 0, 3+len(user)+len(password))
		req = append(req, 0x01, byte(len(user)))
		req = append(req, user...)
		req = append(req, byte(len(password)))
		req = append(req, password...)
		if _, err := conn.Write(req); err != nil {
			return errors.New("SOCKS5 认证请求发送失败")
		}
		authReply := make([]byte, 2)
		if _, err := io.ReadFull(conn, authReply); err != nil || authReply[1] != 0x00 {
			return errors.New("SOCKS5 代理认证失败，请检查用户名和密码")
		}
		return nil
	default:
		return errors.New("SOCKS5 代理不支持当前认证方式")
	}
}

func (s *Service) resolveLocked(scopeApp bool, targetHost string) (ResolvedProxy, uint64, bool, error) {
	item, err := s.loadProxyLocked()
	if err != nil {
		return ResolvedProxy{}, s.proxyGen, false, nil
	}
	if item.Type == ProxyOff || (item.Type == ProxyTypeNode && item.NodeID == "") {
		return ResolvedProxy{}, s.proxyGen, false, nil
	}
	if scopeApp && !item.ApplyApp {
		return ResolvedProxy{}, s.proxyGen, false, nil
	}
	if !scopeApp && !item.ApplySSH {
		return ResolvedProxy{}, s.proxyGen, false, nil
	}
	if item.BypassLocal && IsLocalAddress(targetHost) {
		return ResolvedProxy{}, s.proxyGen, false, nil
	}
	if item.Type == ProxySystem {
		return ResolvedProxy{Type: ProxySystem}, s.proxyGen, true, nil
	}
	var password string
	if item.Type != ProxyTypeNode && item.User != "" {
		var err error
		password, err = readProxySecret(item.Password, item.SealedPassword)
		if err != nil {
			return ResolvedProxy{}, s.proxyGen, false, err
		}
	}
	return ResolvedProxy{
		Type:     item.Type,
		Address:  item.Address,
		Port:     item.Port,
		User:     item.User,
		Password: password,
		NodeID:   item.NodeID,
	}, s.proxyGen, true, nil
}

func (s *Service) resolveAppConfigLocked() (ResolvedProxy, uint64, bool, bool, error) {
	item, err := s.loadProxyLocked()
	if err != nil {
		return ResolvedProxy{}, s.proxyGen, false, false, nil
	}
	if item.Type == ProxyOff || !item.ApplyApp || (item.Type == ProxyTypeNode && item.NodeID == "") {
		return ResolvedProxy{}, s.proxyGen, false, item.BypassLocal, nil
	}
	if item.Type == ProxySystem {
		return ResolvedProxy{Type: ProxySystem}, s.proxyGen, true, item.BypassLocal, nil
	}
	var password string
	if item.Type != ProxyTypeNode && item.User != "" {
		var err error
		password, err = readProxySecret(item.Password, item.SealedPassword)
		if err != nil {
			return ResolvedProxy{}, s.proxyGen, false, item.BypassLocal, err
		}
	}
	return ResolvedProxy{
		Type:     item.Type,
		Address:  item.Address,
		Port:     item.Port,
		User:     item.User,
		Password: password,
		NodeID:   item.NodeID,
	}, s.proxyGen, true, item.BypassLocal, nil
}

// ResolveSSHProxy returns the active global proxy for an SSH/SFTP target host,
// or (zero, false, nil) when global SSH proxy is disabled or bypassed.
//
//wails:ignore
func (s *Service) ResolveSSHProxy(targetHost string) (ResolvedProxy, bool, error) {
	s.proxyMu.Lock()
	resolved, _, ok, err := s.resolveLocked(false, targetHost)
	bypassLocal := s.proxy.BypassLocal
	s.proxyMu.Unlock()
	if err != nil || !ok {
		return ResolvedProxy{}, false, err
	}
	if resolved.Type == ProxySystem {
		sysResolved, sysOK := s.resolveSystemProxyForTarget(true, targetHost, bypassLocal)
		return sysResolved, sysOK, nil
	}
	return resolved, true, nil
}

// AppTransport returns an http.RoundTripper that dynamically routes app HTTP
// requests (such as update checks and downloads) through the current global proxy.
//
//wails:ignore
func (s *Service) AppTransport() http.RoundTripper {
	return &appProxyTransport{service: s}
}

type appProxyTransport struct {
	service  *Service
	mu       sync.Mutex
	ready    bool
	cacheKey string
	tr       *http.Transport
}

func (a *appProxyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	a.service.proxyMu.Lock()
	resolved, gen, active, bypassLocal, err := a.service.resolveAppConfigLocked()
	a.service.proxyMu.Unlock()
	if err != nil {
		return nil, err
	}
	var sysRaw rawSystemProxy
	if active && resolved.Type == ProxySystem {
		sysRaw = a.service.readSystemProxy()
		scheme := ""
		if req != nil && req.URL != nil {
			scheme = req.URL.Scheme
		}
		if ep, ok := sysRaw.pickForScheme(scheme); ok {
			resolved = ResolvedProxy{
				Type:     ep.Type,
				Address:  ep.Address,
				Port:     ep.Port,
				User:     ep.User,
				Password: ep.Password,
			}
		} else {
			active = false
		}
	}
	tr := a.transportFor(gen, active, resolved, bypassLocal, sysRaw)
	return tr.RoundTrip(req)
}

func (a *appProxyTransport) transportFor(
	gen uint64,
	active bool,
	cfg ResolvedProxy,
	bypassLocal bool,
	sysRaw rawSystemProxy,
) *http.Transport {
	passSum := sha256.Sum256([]byte(cfg.Password))
	key := strconv.FormatUint(gen, 10) + "|" + strconv.FormatBool(active) + "|" + strconv.FormatBool(bypassLocal) + "|" +
		cfg.Type + "|" + cfg.Address + "|" + strconv.Itoa(cfg.Port) + "|" + cfg.User + "|" + hex.EncodeToString(passSum[:8]) + "|" + cfg.NodeID + "|" +
		sysRaw.Source + "|" + sysRaw.Override + "|" + sysRaw.EnvNoProxy

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ready && a.tr != nil && a.cacheKey == key {
		return a.tr
	}
	if a.tr != nil {
		a.tr.CloseIdleConnections()
	}
	baseDialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext:           baseDialer.DialContext,
	}
	shouldBypass := func(host string) bool {
		if bypassLocal && IsLocalAddress(host) {
			return true
		}
		if sysRaw.Enabled && sysRaw.shouldBypass(host) {
			return true
		}
		return false
	}
	if active {
		switch cfg.Type {
		case ProxyHTTP:
			endpoint := net.JoinHostPort(cfg.Address, strconv.Itoa(cfg.Port))
			proxyURL := &url.URL{Scheme: "http", Host: endpoint}
			if cfg.User != "" {
				proxyURL.User = url.UserPassword(cfg.User, cfg.Password)
			}
			tr.Proxy = func(r *http.Request) (*url.URL, error) {
				if shouldBypass(r.URL.Hostname()) {
					return nil, nil
				}
				return proxyURL, nil
			}
		case ProxySOCKS5:
			endpoint := net.JoinHostPort(cfg.Address, strconv.Itoa(cfg.Port))
			var auth *proxy.Auth
			if cfg.User != "" {
				auth = &proxy.Auth{User: cfg.User, Password: cfg.Password}
			}
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				targetHost, _, splitErr := net.SplitHostPort(addr)
				if splitErr == nil && shouldBypass(targetHost) {
					return baseDialer.DialContext(ctx, network, addr)
				}
				d, err := proxy.SOCKS5("tcp", endpoint, auth, proxy.Direct)
				if err != nil {
					return nil, err
				}
				return d.(proxy.ContextDialer).DialContext(ctx, network, addr)
			}
		case ProxyTypeNode:
			nodeID := cfg.NodeID
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				targetHost, _, splitErr := net.SplitHostPort(addr)
				if splitErr == nil && shouldBypass(targetHost) {
					return baseDialer.DialContext(ctx, network, addr)
				}
				return a.service.DialProxyNode(ctx, nodeID, network, addr)
			}
		}
	}
	a.tr = tr
	a.cacheKey = key
	a.ready = true
	return tr
}

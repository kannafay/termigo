// Package host manages SSH bookmarks. Only public metadata crosses the list API.
package host

import (
	"errors"
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

type Host struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Address        string    `json:"address"`
	Port           int       `json:"port"`
	User           string    `json:"user"`
	Group          string    `json:"group"`
	Favorite       bool      `json:"favorite"`
	Icon           string    `json:"icon,omitempty"`
	Color          string    `json:"color,omitempty"`
	Auth           string    `json:"auth,omitempty"`
	IdentityFile   string    `json:"identityFile,omitempty"`
	KeyID          string    `json:"keyId,omitempty"`
	HasSecret      bool      `json:"hasSecret,omitempty"`
	KeyFingerprint string    `json:"keyFingerprint,omitempty"`
	AgentForward   bool      `json:"agentForward,omitempty"`
	Proxy          Proxy     `json:"proxy,omitzero"`
	JumpID         string    `json:"jumpId,omitempty"`
	JumpIDs        []string  `json:"jumpIds,omitempty"`
	StartupCommand string    `json:"startupCommand,omitempty"`
	Forwards       []Forward `json:"forwards,omitempty"`
}

const (
	MaxJumpHops            = 8
	MaxStartupCommandBytes = 4096
)

// UsesStoredCredential reports whether this host authenticates using either an
// inline stored credential or a managed key in the SSH key vault.
func (h Host) UsesStoredCredential() bool {
	return h.HasSecret || h.KeyID != ""
}

// JumpChain returns the host's configured jump IDs in dial order.
func (h Host) JumpChain() []string {
	if len(h.JumpIDs) > 0 {
		return h.JumpIDs
	}
	if h.JumpID != "" {
		return []string{h.JumpID}
	}
	return nil
}

// Proxy contains only public connection settings. A proxy password is used
// for a single connection and is never part of the host record.
type Proxy struct {
	Type    string `json:"type"`
	Address string `json:"address,omitempty"`
	Port    int    `json:"port,omitempty"`
	User    string `json:"user,omitempty"`
	NodeID  string `json:"nodeId,omitempty"`
}

const (
	AuthPassword = "password"
	AuthKey      = "key"
	ProxyDirect  = "direct"
	ProxyGlobal  = "global"
	ProxyHTTP    = "http"
	ProxySOCKS5  = "socks5"
	ProxyNode    = "node"
)

// HasCustom reports whether the host explicitly configures its own proxy or proxy node.
func (p Proxy) HasCustom() bool {
	return p.Type == ProxyHTTP || p.Type == ProxySOCKS5 || p.Type == ProxyNode
}

var (
	label = regexp.MustCompile(`^[a-zA-Z0-9_](?:[a-zA-Z0-9_-]{0,61}[a-zA-Z0-9_])?$`)
	login = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,63}$`)
)

func validAddress(address string) bool {
	if address == "" || len(address) > 253 {
		return false
	}
	if ip, err := netip.ParseAddr(address); err == nil {
		return ip.Zone() == ""
	}
	for _, part := range strings.Split(strings.TrimSuffix(address, "."), ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

func cleanAddress(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	return s
}

func (p *Proxy) normalize() error {
	if *p == (Proxy{}) {
		return nil
	}
	if p.Type == ProxyDirect {
		*p = Proxy{}
		return nil
	}
	if p.Type == ProxyGlobal {
		*p = Proxy{Type: ProxyGlobal}
		return nil
	}
	if p.Type == ProxyNode {
		nodeID := strings.TrimSpace(p.NodeID)
		if nodeID == "" || len(nodeID) > 128 || strings.IndexFunc(nodeID, unicode.IsControl) >= 0 {
			return errors.New("请选择有效的代理节点")
		}
		*p = Proxy{Type: ProxyNode, NodeID: nodeID}
		return nil
	}
	if p.Type != ProxyHTTP && p.Type != ProxySOCKS5 {
		return errors.New("不支持的代理类型")
	}
	p.NodeID = ""
	p.Address = cleanAddress(p.Address)
	p.User = strings.TrimSpace(p.User)
	if !validAddress(p.Address) {
		return errors.New("请输入有效的代理地址")
	}
	if p.Port < 1 || p.Port > 65535 {
		return errors.New("代理端口须在 1 到 65535 之间")
	}
	if len(p.User) > 255 || strings.IndexFunc(p.User, unicode.IsControl) >= 0 || (p.Type == ProxyHTTP && strings.Contains(p.User, ":")) {
		return errors.New("代理用户名无效")
	}
	return nil
}

// Normalize also validates records loaded from removable storage before use.
func Normalize(h Host) (Host, error) {
	h.Name = strings.TrimSpace(h.Name)
	h.Address = cleanAddress(h.Address)
	h.User = strings.TrimSpace(h.User)
	h.Group = strings.TrimSpace(h.Group)
	var err error
	h.Icon, err = normalizeIcon(h.Icon)
	if err != nil {
		return Host{}, err
	}
	h.Color, err = normalizeColor(h.Color)
	if err != nil {
		return Host{}, err
	}
	if err := h.Proxy.normalize(); err != nil {
		return Host{}, err
	}
	h.Forwards, err = normalizeForwards(h.Forwards)
	if err != nil {
		return Host{}, err
	}
	h.StartupCommand, err = normalizeStartupCommand(h.StartupCommand)
	if err != nil {
		return Host{}, err
	}
	h.JumpID, h.JumpIDs, err = normalizeJumpChain(h.ID, h.JumpID, h.JumpIDs)
	if err != nil {
		return Host{}, err
	}
	if h.JumpID != "" {
		if h.Proxy.HasCustom() {
			return Host{}, errors.New("使用跳板机时，请在跳板机上配置代理")
		}
		h.Proxy = Proxy{}
	}
	if !validAddress(h.Address) {
		return Host{}, errors.New("请输入有效的 IP 地址或主机名")
	}
	if !login.MatchString(h.User) {
		return Host{}, errors.New("请输入有效用户名，可使用字母、数字、下划线、点和连字符")
	}
	if h.Port < 1 || h.Port > 65535 {
		return Host{}, errors.New("端口须在 1 到 65535 之间")
	}
	if (h.Name != h.Address && len([]rune(h.Name)) > 80) || len([]rune(h.Group)) > 40 || strings.IndexFunc(h.Name+h.Group, unicode.IsControl) >= 0 {
		return Host{}, errors.New("请检查名称和分组长度及特殊字符")
	}
	if h.Name == "" {
		h.Name = h.Address
	}
	switch h.Auth {
	case "", AuthPassword:
		h.IdentityFile = ""
		h.KeyID = ""
	case AuthKey:
		h.KeyID = strings.TrimSpace(h.KeyID)
		if h.KeyID != "" {
			if len(h.KeyID) > 64 || strings.IndexFunc(h.KeyID, unicode.IsControl) >= 0 {
				return Host{}, errors.New("所选 SSH 密钥无效")
			}
			if h.IdentityFile != "" || h.HasSecret {
				return Host{}, errors.New("使用密钥库私钥时不能同时指定其他私钥来源")
			}
			break
		}
		if h.HasSecret && h.IdentityFile == "" {
			break
		}
		h.IdentityFile = strings.TrimSpace(h.IdentityFile)
		if !validIdentityPath(h.IdentityFile) {
			return Host{}, errors.New("请选择本机上的 SSH 私钥文件")
		}
		h.IdentityFile = filepath.Clean(h.IdentityFile)
	default:
		return Host{}, errors.New("不支持的 SSH 认证方式")
	}
	return h, nil
}

func normalizeIcon(icon string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(icon)) {
	case "", "server":
		return "", nil
	case "terminal", "database", "cloud", "boxes", "router", "shield", "hard-drive", "cpu", "flask", "globe", "home",
		"linux", "ubuntu", "debian", "centos", "rockylinux", "almalinux", "redhat", "fedora", "archlinux", "opensuse",
		"nixos", "freebsd", "windows", "macos", "kali", "raspberrypi", "docker", "kubernetes":
		return strings.ToLower(strings.TrimSpace(icon)), nil
	default:
		return "", errors.New("不支持的主机图标")
	}
}

func normalizeColor(color string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(color)) {
	case "", "default", "purple":
		return "", nil
	case "red", "orange", "green", "cyan", "blue", "pink", "gray":
		return strings.ToLower(strings.TrimSpace(color)), nil
	default:
		return "", errors.New("不支持的主机颜色")
	}
}

func normalizeStartupCommand(command string) (string, error) {
	if command == "" {
		return "", nil
	}
	command = strings.ReplaceAll(command, "\r\n", "\n")
	command = strings.ReplaceAll(command, "\r", "\n")
	if strings.TrimSpace(command) == "" {
		return "", nil
	}
	if len(command) > MaxStartupCommandBytes {
		return "", errors.New("登录后自动执行命令不能超过 4096 字节")
	}
	for _, r := range command {
		if r == '\n' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", errors.New("登录后自动执行命令包含无效控制字符")
		}
	}
	return command, nil
}

// A portable profile must not cause OpenSSH to open UNC paths or expand
// environment variables and tokens on a different computer.
func validIdentityPath(path string) bool {
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 {
		return false
	}
	if strings.ContainsAny(path[2:], `:"%*?<>|`) || strings.Contains(path, "${") {
		return false
	}
	return strings.IndexFunc(path, unicode.IsControl) < 0 && filepath.IsLocal(path[3:])
}

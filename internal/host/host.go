// Package host manages SSH bookmarks. Credentials are never part of a bookmark.
package host

import (
	"errors"
	"net/netip"
	"regexp"
	"strings"
	"unicode"
)

type Host struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Group    string `json:"group"`
	Favorite bool   `json:"favorite"`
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

// Normalize also validates records loaded from removable storage before use.
func Normalize(h Host) (Host, error) {
	h.Name = strings.TrimSpace(h.Name)
	h.Address = strings.TrimSpace(h.Address)
	h.User = strings.TrimSpace(h.User)
	h.Group = strings.TrimSpace(h.Group)
	if strings.HasPrefix(h.Address, "[") && strings.HasSuffix(h.Address, "]") {
		h.Address = h.Address[1 : len(h.Address)-1]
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
	return h, nil
}

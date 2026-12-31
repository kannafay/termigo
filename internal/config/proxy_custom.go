package config

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"strconv"
	"strings"
	"unicode"
)

const maxCustomProxies = 64

func newCustomProxyID() string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	return "cp_" + hex.EncodeToString(raw[:])
}

func formatCustomProxyDefaultName(address string, port int) string {
	if strings.Contains(address, ":") && !strings.HasPrefix(address, "[") {
		return net.JoinHostPort(address, strconv.Itoa(port))
	}
	return address + ":" + strconv.Itoa(port)
}

func cleanCustomProxyName(name, address string, port int) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return formatCustomProxyDefaultName(address, port), nil
	}
	if strings.IndexFunc(trimmed, unicode.IsControl) >= 0 || len([]rune(trimmed)) > 80 {
		return "", errors.New("代理名称最多 80 个字符且不能包含控制字符")
	}
	return trimmed, nil
}

func cloneStoredCustomProxies(src []storedCustomProxy) []storedCustomProxy {
	if len(src) == 0 {
		return nil
	}
	out := make([]storedCustomProxy, len(src))
	for i, item := range src {
		item.SealedPassword = append([]byte(nil), item.SealedPassword...)
		out[i] = item
	}
	return out
}

func findStoredCustomProxyIndex(list []storedCustomProxy, id string) int {
	for i := range list {
		if list[i].ID == id {
			return i
		}
	}
	return -1
}

// normalizeStoredCustomProxies cleans loaded entries and auto-migrates a legacy
// single HTTP/SOCKS5 proxy entry into the saved CustomProxies list.
func normalizeStoredCustomProxies(item storedProxy) storedProxy {
	cleaned := make([]storedCustomProxy, 0, len(item.CustomProxies))
	seen := make(map[string]struct{}, len(item.CustomProxies))
	for _, cp := range item.CustomProxies {
		kind := strings.ToLower(strings.TrimSpace(cp.Type))
		if kind != ProxyHTTP && kind != ProxySOCKS5 {
			continue
		}
		addr := cleanProxyAddress(cp.Address)
		if !validProxyAddress(addr) || cp.Port < 1 || cp.Port > 65535 {
			continue
		}
		id := strings.TrimSpace(cp.ID)
		if id == "" || len(id) > 64 || strings.IndexFunc(id, unicode.IsControl) >= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		name, err := cleanCustomProxyName(cp.Name, addr, cp.Port)
		if err != nil {
			name = formatCustomProxyDefaultName(addr, cp.Port)
		}
		user := strings.TrimSpace(cp.User)
		if len(user) > 255 || strings.IndexFunc(user, unicode.IsControl) >= 0 || (kind == ProxyHTTP && strings.Contains(user, ":")) {
			user = ""
		}
		var plainPass string
		var sealed []byte
		if user != "" {
			if len(cp.SealedPassword) > 0 {
				sealed = append([]byte(nil), cp.SealedPassword...)
			} else if cp.Password != "" {
				plainPass = cp.Password
			}
		}
		cleaned = append(cleaned, storedCustomProxy{
			ID:             id,
			Name:           name,
			Type:           kind,
			Address:        addr,
			Port:           cp.Port,
			User:           user,
			Password:       plainPass,
			SealedPassword: sealed,
		})
	}
	item.CustomProxies = cleaned

	// Auto-migrate legacy single custom proxy into saved list.
	if len(item.CustomProxies) == 0 && validProxyAddress(cleanProxyAddress(item.Address)) && item.Port >= 1 && item.Port <= 65535 {
		legacyKind := item.Type
		if legacyKind != ProxyHTTP && legacyKind != ProxySOCKS5 {
			legacyKind = ProxyHTTP
		}
		addr := cleanProxyAddress(item.Address)
		item.CustomProxies = []storedCustomProxy{
			{
				ID:             "cp_legacy",
				Name:           formatCustomProxyDefaultName(addr, item.Port),
				Type:           legacyKind,
				Address:        addr,
				Port:           item.Port,
				User:           item.User,
				Password:       item.Password,
				SealedPassword: append([]byte(nil), item.SealedPassword...),
			},
		}
		item.CustomID = "cp_legacy"
	}

	if item.CustomID != "" && findStoredCustomProxyIndex(item.CustomProxies, item.CustomID) < 0 {
		item.CustomID = ""
	}
	return item
}

func syncCustomProxyFromActive(item storedProxy) storedProxy {
	if item.Type != ProxyHTTP && item.Type != ProxySOCKS5 {
		return item
	}
	if !validProxyAddress(item.Address) || item.Port < 1 || item.Port > 65535 {
		return item
	}
	if idx := findStoredCustomProxyIndex(item.CustomProxies, item.CustomID); idx >= 0 {
		cp := item.CustomProxies[idx]
		if cp.Type == item.Type && cp.Address == item.Address && cp.Port == item.Port && cp.User == item.User {
			item.CustomProxies[idx].Password = item.Password
			item.CustomProxies[idx].SealedPassword = append([]byte(nil), item.SealedPassword...)
			return item
		}
	}
	for i := range item.CustomProxies {
		cp := item.CustomProxies[i]
		if cp.Type == item.Type && cp.Address == item.Address && cp.Port == item.Port && cp.User == item.User {
			item.CustomProxies[i].Password = item.Password
			item.CustomProxies[i].SealedPassword = append([]byte(nil), item.SealedPassword...)
			item.CustomID = cp.ID
			return item
		}
	}
	if len(item.CustomProxies) < maxCustomProxies {
		id := newCustomProxyID()
		item.CustomProxies = append(item.CustomProxies, storedCustomProxy{
			ID:             id,
			Name:           formatCustomProxyDefaultName(item.Address, item.Port),
			Type:           item.Type,
			Address:        item.Address,
			Port:           item.Port,
			User:           item.User,
			Password:       item.Password,
			SealedPassword: append([]byte(nil), item.SealedPassword...),
		})
		item.CustomID = id
	}
	return item
}

func validateCustomProxyUpdate(update CustomProxyUpdate, existing *storedCustomProxy, encrypt bool) (storedCustomProxy, error) {
	kind := strings.ToLower(strings.TrimSpace(update.Type))
	if kind != ProxyHTTP && kind != ProxySOCKS5 {
		return storedCustomProxy{}, errors.New("仅支持 HTTP 或 SOCKS5 协议")
	}
	addr := cleanProxyAddress(update.Address)
	if !validProxyAddress(addr) {
		return storedCustomProxy{}, errors.New("请输入有效的代理地址")
	}
	if update.Port < 1 || update.Port > 65535 {
		return storedCustomProxy{}, errors.New("代理端口须在 1 到 65535 之间")
	}
	name, err := cleanCustomProxyName(update.Name, addr, update.Port)
	if err != nil {
		return storedCustomProxy{}, err
	}
	user := strings.TrimSpace(update.User)
	if len(user) > 255 || strings.IndexFunc(user, unicode.IsControl) >= 0 || (kind == ProxyHTTP && strings.Contains(user, ":")) {
		return storedCustomProxy{}, errors.New("代理用户名无效")
	}

	var plainPass string
	var sealed []byte
	switch update.PasswordAction {
	case "":
		if existing != nil {
			plainPass = existing.Password
			sealed = append([]byte(nil), existing.SealedPassword...)
			if kind == ProxySOCKS5 && user != "" && existing.Type != ProxySOCKS5 && (plainPass != "" || len(sealed) > 0) {
				if raw, err := readProxySecret(plainPass, sealed); err == nil && len(raw) > 255 {
					return storedCustomProxy{}, errors.New("SOCKS5 代理密码最多 255 字节")
				}
			}
		}
	case "clear":
		plainPass = ""
		sealed = nil
	case "store":
		if len(update.Password) > 4096 {
			return storedCustomProxy{}, errors.New("代理密码过长")
		}
		if kind == ProxySOCKS5 && len(update.Password) > 255 {
			return storedCustomProxy{}, errors.New("SOCKS5 代理密码最多 255 字节")
		}
		if update.Password != "" {
			plainPass, sealed, err = storeProxySecret(update.Password, encrypt)
			if err != nil {
				return storedCustomProxy{}, err
			}
		}
	default:
		return storedCustomProxy{}, errors.New("无效的代理密码操作")
	}
	if user == "" {
		plainPass = ""
		sealed = nil
	}

	id := ""
	if existing != nil {
		id = existing.ID
	} else {
		id = newCustomProxyID()
	}

	return storedCustomProxy{
		ID:             id,
		Name:           name,
		Type:           kind,
		Address:        addr,
		Port:           update.Port,
		User:           user,
		Password:       plainPass,
		SealedPassword: sealed,
	}, nil
}

// SaveCustomProxy creates or updates a saved custom HTTP/SOCKS5 proxy profile.
// If update.Activate is true or the edited profile is currently active, it activates immediately.
func (s *Service) SaveCustomProxy(update CustomProxyUpdate) (ProxyConfig, error) {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()

	existing, err := s.loadProxyLocked()
	if err != nil {
		return existing.public(), err
	}
	customs := cloneStoredCustomProxies(existing.CustomProxies)

	id := strings.TrimSpace(update.ID)
	idx := -1
	var existingProfile *storedCustomProxy
	if id != "" {
		idx = findStoredCustomProxyIndex(customs, id)
		if idx < 0 {
			return existing.public(), errors.New("所选自定义代理不存在或已被删除")
		}
		existingProfile = &customs[idx]
	} else if len(customs) >= maxCustomProxies {
		return existing.public(), errors.New("最多可保存 64 个自定义代理")
	}

	entry, err := validateCustomProxyUpdate(update, existingProfile, s.proxyEncrypt)
	if err != nil {
		return existing.public(), err
	}

	if idx >= 0 {
		customs[idx] = entry
	} else {
		customs = append(customs, entry)
	}

	next := existing
	next.CustomProxies = customs

	isCurrentlyActive := (existing.Type == ProxyHTTP || existing.Type == ProxySOCKS5) && existing.CustomID == entry.ID
	if update.Activate || isCurrentlyActive {
		next.Type = entry.Type
		next.Address = entry.Address
		next.Port = entry.Port
		next.User = entry.User
		next.Password = entry.Password
		next.SealedPassword = append([]byte(nil), entry.SealedPassword...)
		next.CustomID = entry.ID
	}

	if err := s.persistProxyLocked(next); err != nil {
		return existing.public(), err
	}
	return next.public(), nil
}

// SelectCustomProxy activates a saved custom HTTP/SOCKS5 proxy profile by ID.
func (s *Service) SelectCustomProxy(id string) (ProxyConfig, error) {
	id = strings.TrimSpace(id)
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()

	existing, err := s.loadProxyLocked()
	if err != nil {
		return existing.public(), err
	}
	idx := findStoredCustomProxyIndex(existing.CustomProxies, id)
	if idx < 0 {
		return existing.public(), errors.New("所选自定义代理不存在或已被删除")
	}
	chosen := existing.CustomProxies[idx]

	next := existing
	next.Type = chosen.Type
	next.Address = chosen.Address
	next.Port = chosen.Port
	next.User = chosen.User
	next.Password = chosen.Password
	next.SealedPassword = append([]byte(nil), chosen.SealedPassword...)
	next.CustomID = chosen.ID

	if err := s.persistProxyLocked(next); err != nil {
		return existing.public(), err
	}
	return next.public(), nil
}

// DeleteCustomProxy deletes a saved custom HTTP/SOCKS5 proxy profile by ID.
func (s *Service) DeleteCustomProxy(id string) (ProxyConfig, error) {
	id = strings.TrimSpace(id)
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()

	existing, err := s.loadProxyLocked()
	if err != nil {
		return existing.public(), err
	}
	customs := cloneStoredCustomProxies(existing.CustomProxies)
	idx := findStoredCustomProxyIndex(customs, id)
	if idx < 0 {
		return existing.public(), errors.New("所选自定义代理不存在或已被删除")
	}
	customs = append(customs[:idx], customs[idx+1:]...)

	next := existing
	next.CustomProxies = customs
	if existing.CustomID == id {
		next.CustomID = ""
		next.Address = ""
		next.Port = 0
		next.User = ""
		next.Password = ""
		next.SealedPassword = nil
		if existing.Type == ProxyHTTP || existing.Type == ProxySOCKS5 {
			next.Type = ProxyOff
		}
	}

	if err := s.persistProxyLocked(next); err != nil {
		return existing.public(), err
	}
	return next.public(), nil
}

// RevealCustomProxyPassword returns the saved password of a custom HTTP/SOCKS5 proxy on explicit user request.
func (s *Service) RevealCustomProxyPassword(id string) (string, error) {
	id = strings.TrimSpace(id)
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	existing, err := s.loadProxyLocked()
	if err != nil {
		return "", err
	}
	idx := findStoredCustomProxyIndex(existing.CustomProxies, id)
	if idx < 0 {
		return "", errors.New("所选自定义代理不存在或已被删除")
	}
	cp := existing.CustomProxies[idx]
	return readProxySecret(cp.Password, cp.SealedPassword)
}

// TestCustomProxy checks live connectivity against either a saved custom proxy (by ID)
// or an unsaved draft from the Add/Edit custom proxy dialog.
func (s *Service) TestCustomProxy(ctx context.Context, update CustomProxyUpdate) (int, error) {
	kind := strings.ToLower(strings.TrimSpace(update.Type))
	addr := cleanProxyAddress(update.Address)
	port := update.Port
	user := strings.TrimSpace(update.User)
	var savedPlain string
	var sealed []byte

	if id := strings.TrimSpace(update.ID); id != "" {
		s.proxyMu.Lock()
		existing, _ := s.loadProxyLocked()
		idx := findStoredCustomProxyIndex(existing.CustomProxies, id)
		if idx >= 0 {
			saved := existing.CustomProxies[idx]
			if kind == "" {
				kind = saved.Type
			}
			if addr == "" {
				addr = saved.Address
			}
			if port == 0 {
				port = saved.Port
			}
			if user == "" && update.Address == "" && update.Port == 0 {
				user = saved.User
			}
			savedPlain = saved.Password
			sealed = append([]byte(nil), saved.SealedPassword...)
		}
		s.proxyMu.Unlock()
	}

	if kind != ProxyHTTP && kind != ProxySOCKS5 {
		return 0, errors.New("仅支持 HTTP 或 SOCKS5 协议")
	}
	if !validProxyAddress(addr) {
		return 0, errors.New("请输入有效的代理地址")
	}
	if port < 1 || port > 65535 {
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
			password, err = readProxySecret(savedPlain, sealed)
			if err != nil {
				return 0, err
			}
		}
		if kind == ProxySOCKS5 && len(password) > 255 {
			return 0, errors.New("SOCKS5 代理密码最多 255 字节")
		}
	}

	return dialAndTestProxyEndpoint(ctx, kind, addr, port, user, password)
}

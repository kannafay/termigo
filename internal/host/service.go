package host

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/kannafay/termigo/internal/storage"
)

var ErrNotFound = errors.New("主机已不存在，请刷新列表")

// Stored credentials stay private to the storage layer. Wails list APIs only receive Host.
type record struct {
	Host
	Box        []byte `json:"sealed,omitempty"`
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
}

func (r record) isEncryptedSecret() bool {
	return len(r.Box) != 0
}

func (r record) isPlainSecret() bool {
	return r.Password != "" || r.PrivateKey != ""
}

func (r record) hasStoredSecret() bool {
	return r.isEncryptedSecret() || r.isPlainSecret()
}

func (r record) plainSecretBytes() []byte {
	if r.Auth == AuthPassword {
		return []byte(r.Password)
	}
	return []byte(r.PrivateKey)
}

func public(items []record) []Host {
	list := make([]Host, len(items))
	for i := range items {
		list[i] = items[i].Host
	}
	return list
}

type Service struct {
	mu                 sync.Mutex
	path               string
	keysPath           string
	vaultPath          string
	securityPath       string
	autoVault          bool
	plaintextDefault   bool
	onEncryptionChange func(bool) error
	key                []byte
	vaultDigest        [sha256.Size]byte
	pickSSHConfig      func(english bool) (string, error)
	sshPreviewToken    string
	sshPreview         []SSHConfigEntry
}

func New(dir string) *Service {
	return &Service{
		path:         filepath.Join(dir, "hosts.json"),
		keysPath:     filepath.Join(dir, "keys.json"),
		vaultPath:    filepath.Join(dir, "vault.json"),
		securityPath: filepath.Join(dir, "security.json"),
	}
}

// EnableAutoVault switches credential storage to automatic Windows DPAPI
// protection so restarting the desktop app requires no master password prompt.
// Existing password-protected vaults migrate seamlessly upon one final unlock.
//
//wails:ignore
func (s *Service) EnableAutoVault() {
	s.mu.Lock()
	s.autoVault = true
	s.mu.Unlock()
}

// SetSSHConfigPicker registers the native file dialog for picking an SSH config file.
//
//wails:ignore
func (s *Service) SetSSHConfigPicker(pick func(english bool) (string, error)) {
	s.mu.Lock()
	s.pickSSHConfig = pick
	s.mu.Unlock()
}

func (s *Service) load() ([]record, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []record{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []record
	if json.Unmarshal(data, &items) != nil || items == nil {
		return nil, errors.New("无法读取 hosts.json，原文件已保留，请检查文件格式")
	}
	seen := map[string]bool{}
	for i, h := range items {
		normalized, err := Normalize(h.Host)
		invalid := h.ID == "" || seen[h.ID] || h.HasSecret != h.hasStoredSecret()
		if err != nil || invalid || !h.validSecret() {
			return nil, fmt.Errorf("hosts.json 中第 %d 条主机无效，原文件已保留", i+1)
		}
		seen[h.ID] = true
		items[i].Host = normalized
	}
	return items, nil
}

func (s *Service) List() ([]Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	return public(items), err
}

func index(items []record, id string) int {
	return slices.IndexFunc(items, func(h record) bool { return h.ID == id })
}

// Lookup is used by the terminal service only.
//
//wails:ignore
func (s *Service) Lookup(id string) (Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return Host{}, err
	}
	if i := index(items, id); i >= 0 {
		return items[i].Host, nil
	}
	return Host{}, ErrNotFound
}

func (s *Service) Save(item Host) ([]Host, error) {
	return s.SaveCredential(item, CredentialEdit{})
}

// SaveCredential applies both changes in the same atomic file replacement.
func (s *Service) SaveCredential(item Host, edit CredentialEdit) ([]Host, error) {
	if edit.PrivateKey != "" {
		if edit.Action != "store" || item.Auth != AuthKey || item.IdentityFile != "" {
			return nil, errors.New("粘贴私钥时不能同时指定文件或其他认证方式")
		}
		// Normalize allows a key without a local path only for vault identities.
		// updateCredential derives the final flag from a successful import.
		item.HasSecret = true
	}
	item, err := Normalize(item)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return nil, err
	}
	i := index(items, item.ID)
	if item.ID == "" {
		item.ID = rand.Text()
		i = len(items)
		items = append(items, record{})
	} else if i < 0 {
		return nil, ErrNotFound
	}
	saved := items[i]
	items[i].Host = item
	if err := validateJumpGraph(items); err != nil {
		return nil, err
	}
	items[i] = saved
	next, err := s.updateCredential(items[i], item, edit)
	if err != nil {
		return nil, err
	}
	items[i] = next
	return public(items), s.persist(items)
}

func checkJumpUsage(items []record, id string) error {
	for _, item := range items {
		if hostUsesJump(item.Host, id) {
			return fmt.Errorf("「%s」正在使用这台跳板机，请先更改它的连接设置", item.Name)
		}
	}
	return nil
}

type HostOrder struct {
	ID    string `json:"id"`
	Group string `json:"group"`
}

func (s *Service) Reorder(order []HostOrder) ([]Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return nil, err
	}
	if len(order) == 0 {
		return public(items), nil
	}
	byID := make(map[string]record, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	seen := make(map[string]bool, len(order))
	reordered := make([]record, 0, len(items))
	for _, entry := range order {
		if entry.ID == "" || seen[entry.ID] {
			return nil, errors.New("主机排序参数无效")
		}
		rec, ok := byID[entry.ID]
		if !ok {
			return nil, ErrNotFound
		}
		group := strings.TrimSpace(entry.Group)
		if len([]rune(group)) > 40 || strings.IndexFunc(group, unicode.IsControl) >= 0 {
			return nil, errors.New("请检查名称和分组长度及特殊字符")
		}
		rec.Group = group
		seen[entry.ID] = true
		reordered = append(reordered, rec)
	}
	for _, item := range items {
		if !seen[item.ID] {
			reordered = append(reordered, item)
		}
	}
	changed := false
	for i := range items {
		if items[i].ID != reordered[i].ID || items[i].Group != reordered[i].Group {
			changed = true
			break
		}
	}
	if !changed {
		return public(items), nil
	}
	return public(reordered), s.persist(reordered)
}

func (s *Service) Delete(id string) ([]Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return nil, err
	}
	i := index(items, id)
	if i < 0 {
		return nil, ErrNotFound
	}
	if err := checkJumpUsage(items, id); err != nil {
		return nil, err
	}
	items = slices.Delete(items, i, i+1)
	return public(items), s.persist(items)
}

func (s *Service) persist(items []record) error {
	return storage.Replace(s.path, ".hosts-*.tmp", func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(items)
	})
}

// ResetAll removes all saved hosts, credentials, and credential storage settings.
func (s *Service) ResetAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sshPreview = nil
	s.sshPreviewToken = ""
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("重置主机与凭据库失败")
	}
	if err := os.Remove(s.keysPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("重置主机与凭据库失败")
	}
	s.lockVault()
	if err := os.Remove(s.vaultPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("重置主机与凭据库失败")
	}
	if err := os.Remove(s.securityPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("重置主机与凭据库失败")
	}
	if s.onEncryptionChange != nil {
		_ = s.onEncryptionChange(!s.plaintextDefault)
	}
	return nil
}

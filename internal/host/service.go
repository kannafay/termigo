package host

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

var ErrNotFound = errors.New("主机已不存在，请刷新列表")

// The encrypted record is private to the storage layer. Wails only receives Host.
type record struct {
	Host
	Box []byte `json:"sealed,omitempty"`
}

func public(items []record) []Host {
	list := make([]Host, len(items))
	for i := range items {
		list[i] = items[i].Host
	}
	return list
}

type Service struct {
	mu        sync.Mutex
	path      string
	vaultPath string
	key       []byte
}

func New(dir string) *Service {
	return &Service{
		path:      filepath.Join(dir, "hosts.json"),
		vaultPath: filepath.Join(dir, "vault.json"),
	}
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
		invalid := h.ID == "" || seen[h.ID] || h.HasSecret != (len(h.Box) != 0)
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
	if item.JumpID != "" {
		j := index(items, item.JumpID)
		if j < 0 {
			return nil, errors.New("跳板机已不存在，请重新选择")
		}
		if items[j].JumpID != "" {
			return nil, errors.New("暂不支持多级跳板机")
		}
		if err := checkJumpUsage(items, item.ID); err != nil {
			return nil, err
		}
	}
	next, err := s.updateCredential(items[i], item, edit)
	if err != nil {
		return nil, err
	}
	items[i] = next
	return public(items), s.persist(items)
}

func checkJumpUsage(items []record, id string) error {
	for _, item := range items {
		if item.JumpID == id {
			return fmt.Errorf("「%s」正在使用这台跳板机，请先更改它的连接设置", item.Name)
		}
	}
	return nil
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

// Replace only after the complete new file is on disk, including on a USB drive.
func (s *Service) persist(items []record) error {
	f, err := os.CreateTemp(filepath.Dir(s.path), ".hosts-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(items)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}

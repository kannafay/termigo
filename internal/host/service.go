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

type Service struct {
	mu   sync.Mutex
	path string
}

func New(dir string) *Service {
	return &Service{path: filepath.Join(dir, "hosts.json")}
}

func (s *Service) load() ([]Host, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []Host{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []Host
	if json.Unmarshal(data, &items) != nil || items == nil {
		return nil, errors.New("无法读取 hosts.json，原文件已保留，请检查文件格式")
	}
	seen := map[string]bool{}
	for i, h := range items {
		normalized, err := Normalize(h)
		if err != nil || h.ID == "" || seen[h.ID] {
			return nil, fmt.Errorf("hosts.json 中第 %d 条主机无效，原文件已保留", i+1)
		}
		seen[h.ID] = true
		items[i] = normalized
	}
	return items, nil
}

func (s *Service) List() ([]Host, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func index(items []Host, id string) int {
	return slices.IndexFunc(items, func(h Host) bool { return h.ID == id })
}

// Lookup is used by the terminal service only.
//
//wails:ignore
func (s *Service) Lookup(id string) (Host, error) {
	items, err := s.List()
	if err != nil {
		return Host{}, err
	}
	if i := index(items, id); i >= 0 {
		return items[i], nil
	}
	return Host{}, ErrNotFound
}

func (s *Service) Save(item Host) ([]Host, error) {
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
	if item.ID == "" {
		item.ID = rand.Text()
		items = append(items, item)
	} else if i := index(items, item.ID); i >= 0 {
		items[i] = item
	} else {
		return nil, ErrNotFound
	}
	return items, s.persist(items)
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
	items = slices.Delete(items, i, i+1)
	return items, s.persist(items)
}

// Replace only after the complete new file is on disk, including on a USB drive.
func (s *Service) persist(items []Host) error {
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

package host

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

type ImportResult struct {
	Hosts   []Host `json:"hosts"`
	Added   int    `json:"added"`
	Skipped int    `json:"skipped"`
	Keys    int    `json:"keys"`
}

// IDs in a backup are only references within that file. Never attach an
// imported record to a credential or jump host by matching a local ID.
type bookmark struct {
	name, address, user string
	port                int
}

func bookmarkOf(h Host) bookmark {
	return bookmark{h.Name, strings.ToLower(h.Address), h.User, h.Port}
}

// ImportHosts validates the entire batch before one atomic replacement.
// A preview uses the same merge without touching the profile on disk.
func (s *Service) ImportHosts(data string, apply bool) (ImportResult, error) {
	var incoming []Host
	dec := json.NewDecoder(strings.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > 8<<20 || dec.Decode(&incoming) != nil || incoming == nil || dec.Decode(new(any)) != io.EOF {
		return ImportResult{}, errors.New("配置中的主机列表无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return ImportResult{}, err
	}
	existing := make(map[bookmark]string, len(items))
	for _, r := range items {
		existing[bookmarkOf(r.Host)] = r.ID
	}
	mapped := make(map[string]string, len(incoming))
	start := len(items)
	var result ImportResult
	for i, h := range incoming {
		if h.ID == "" || mapped[h.ID] != "" || h.IdentityFile != "" || h.KeyID != "" || h.HasSecret || h.KeyFingerprint != "" {
			return ImportResult{}, fmt.Errorf("配置中的第 %d 台主机无效", i+1)
		}
		// Key material and machine-specific key paths never travel in a backup.
		requiresKey := h.Auth == AuthKey
		if requiresKey {
			h.Auth = AuthPassword
		}
		h, err = Normalize(h)
		if err != nil {
			return ImportResult{}, err
		}
		key := bookmarkOf(h)
		if id := existing[key]; id != "" {
			mapped[h.ID] = id
			result.Skipped++
			continue
		}
		id := rand.Text()
		mapped[h.ID] = id
		existing[key] = id
		h.ID = id
		if requiresKey {
			result.Keys++
		}
		items = append(items, record{Host: h})
	}
	for i := start; i < len(items); i++ {
		h := &items[i].Host
		chain := h.JumpChain()
		if len(chain) == 0 {
			continue
		}
		remapped := make([]string, len(chain))
		for j, ref := range chain {
			id := mapped[ref]
			if id == "" || id == h.ID {
				return ImportResult{}, errors.New("配置中的跳板机引用无效")
			}
			remapped[j] = id
		}
		h.JumpID, h.JumpIDs, err = normalizeJumpChain(h.ID, "", remapped)
		if err != nil {
			return ImportResult{}, errors.New("配置中的跳板机引用无效")
		}
	}
	if err := validateJumpGraph(items); err != nil {
		return ImportResult{}, errors.New("配置中的跳板机引用无效")
	}
	result.Added = len(items) - start
	if apply && result.Added > 0 {
		if err := s.persist(items); err != nil {
			return ImportResult{}, err
		}
	}
	result.Hosts = public(items)
	return result, nil
}

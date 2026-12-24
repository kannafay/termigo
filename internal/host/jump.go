package host

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

func normalizeJumpChain(selfID, jumpID string, jumpIDs []string) (string, []string, error) {
	if jumpID != "" && len(jumpIDs) > 0 && jumpID != jumpIDs[0] {
		return "", nil, errors.New("跳板机引用无效")
	}
	raw := jumpIDs
	if len(raw) == 0 && jumpID != "" {
		raw = []string{jumpID}
	}
	if len(raw) == 0 {
		return "", nil, nil
	}
	if len(raw) > MaxJumpHops {
		return "", nil, errors.New("跳板链最多支持 8 级")
	}
	seen := make(map[string]bool, len(raw))
	chain := make([]string, 0, len(raw))
	for _, id := range raw {
		if id == "" || strings.TrimSpace(id) != id || strings.IndexFunc(id, unicode.IsControl) >= 0 {
			return "", nil, errors.New("跳板机引用无效")
		}
		if selfID != "" && id == selfID {
			return "", nil, errors.New("不能将主机自身设为跳板机")
		}
		if seen[id] {
			return "", nil, errors.New("跳板链中不能包含重复的跳板机")
		}
		seen[id] = true
		chain = append(chain, id)
	}
	if len(chain) == 1 {
		return chain[0], nil, nil
	}
	return chain[0], chain, nil
}

// validateJumpGraph ensures all jump references exist, form no cycle,
// and expand to duplicate-free routes within MaxJumpHops.
func validateJumpGraph(items []record) error {
	byID := make(map[string]Host, len(items))
	for _, r := range items {
		byID[r.ID] = r.Host
	}
	state := make(map[string]uint8, len(items))
	var visit func(id string) error
	visit = func(id string) error {
		state[id] = 1
		for _, dep := range byID[id].JumpChain() {
			if _, ok := byID[dep]; !ok {
				return errors.New("跳板机已不存在，请重新选择")
			}
			switch state[dep] {
			case 1:
				return errors.New("跳板机配置存在循环引用")
			case 0:
				if err := visit(dep); err != nil {
					return err
				}
			}
		}
		state[id] = 2
		return nil
	}
	for _, r := range items {
		if state[r.ID] == 0 {
			if err := visit(r.ID); err != nil {
				return err
			}
		}
	}
	lookup := func(id string) (Host, error) {
		h, ok := byID[id]
		if !ok {
			return Host{}, ErrNotFound
		}
		return h, nil
	}
	for _, r := range items {
		if _, err := expandJumpChain(r.Host, lookup); err != nil {
			return err
		}
	}
	return nil
}

// expandJumpChain returns the ordered jump hosts dialed before target.
// Nested jump hosts on the first hop are expanded recursively; subsequent hops
// in an explicit chain are dialed directly from their preceding hop.
func expandJumpChain(target Host, lookup func(string) (Host, error)) ([]Host, error) {
	chain := target.JumpChain()
	if len(chain) == 0 {
		return nil, nil
	}
	visiting := map[string]bool{}
	if target.ID != "" {
		visiting[target.ID] = true
	}
	var collect func(ids []string) ([]Host, error)
	collect = func(ids []string) ([]Host, error) {
		first, err := lookup(ids[0])
		if err != nil {
			return nil, err
		}
		if visiting[first.ID] {
			return nil, errors.New("跳板机配置存在循环引用")
		}
		var hops []Host
		if sub := first.JumpChain(); len(sub) > 0 {
			visiting[first.ID] = true
			prefix, err := collect(sub)
			delete(visiting, first.ID)
			if err != nil {
				return nil, err
			}
			hops = append(hops, prefix...)
		}
		hops = append(hops, first)
		if len(hops) > MaxJumpHops {
			return nil, errors.New("跳板链最多支持 8 级")
		}
		for _, id := range ids[1:] {
			hop, err := lookup(id)
			if err != nil {
				return nil, err
			}
			hops = append(hops, hop)
			if len(hops) > MaxJumpHops {
				return nil, errors.New("跳板链最多支持 8 级")
			}
		}
		return hops, nil
	}
	hops, err := collect(chain)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(hops)+1)
	if target.ID != "" {
		seen[target.ID] = true
	}
	for _, hop := range hops {
		if target.ID != "" && hop.ID == target.ID {
			return nil, errors.New("跳板机配置存在循环引用")
		}
		if seen[hop.ID] {
			return nil, errors.New("跳板链中不能包含重复的跳板机")
		}
		seen[hop.ID] = true
	}
	return hops, nil
}

// ResolveJumpChain expands target's full jump chain from one consistent snapshot.
//
//wails:ignore
func (s *Service) ResolveJumpChain(target Host) ([]Host, error) {
	if len(target.JumpChain()) == 0 {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Host, len(items))
	for _, r := range items {
		byID[r.ID] = r.Host
	}
	return expandJumpChain(target, func(id string) (Host, error) {
		h, ok := byID[id]
		if !ok {
			return Host{}, ErrNotFound
		}
		return h, nil
	})
}

func hostUsesJump(h Host, id string) bool {
	return slices.Contains(h.JumpChain(), id)
}

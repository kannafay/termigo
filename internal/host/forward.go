package host

import (
	"fmt"
	"slices"
)

const (
	ForwardLocal   = "local"
	ForwardRemote  = "remote"
	ForwardDynamic = "dynamic"
)

// Forward listens on the loopback interface at one end of the SSH session.
// For local and remote rules, Address and Port are resolved at the other end.
// For dynamic rules, a local SOCKS5 listener resolves each connection's target.
type Forward struct {
	Direction  string `json:"direction"`
	ListenPort int    `json:"listenPort"`
	Address    string `json:"address"`
	Port       int    `json:"port"`
	Disabled   bool   `json:"disabled,omitempty"`
}

// ValidateForward normalizes and checks a single forwarding rule.
func ValidateForward(input Forward) (Forward, error) {
	r := input
	switch r.Direction {
	case ForwardLocal, ForwardRemote:
		r.Address = cleanAddress(r.Address)
		switch {
		case r.ListenPort < 1 || r.ListenPort > 65535 || r.Port < 1 || r.Port > 65535:
			return Forward{}, fmt.Errorf("转发规则的端口须在 1 到 65535 之间")
		case !validAddress(r.Address):
			return Forward{}, fmt.Errorf("转发规则的目标地址无效")
		}
	case ForwardDynamic:
		if r.ListenPort < 1 || r.ListenPort > 65535 {
			return Forward{}, fmt.Errorf("转发规则的端口须在 1 到 65535 之间")
		}
		r.Address = ""
		r.Port = 0
	default:
		return Forward{}, fmt.Errorf("转发规则的方向无效")
	}
	return r, nil
}

func normalizeForwards(input []Forward) ([]Forward, error) {
	rules := slices.Clone(input)
	type listener struct {
		side string
		port int
	}
	used := make(map[listener]bool)
	for i := range rules {
		r := &rules[i]
		switch r.Direction {
		case ForwardLocal, ForwardRemote:
			r.Address = cleanAddress(r.Address)
			switch {
			case r.ListenPort < 1 || r.ListenPort > 65535 || r.Port < 1 || r.Port > 65535:
				return nil, fmt.Errorf("第 %d 条转发规则的端口须在 1 到 65535 之间", i+1)
			case !validAddress(r.Address):
				return nil, fmt.Errorf("第 %d 条转发规则的目标地址无效", i+1)
			}
		case ForwardDynamic:
			if r.ListenPort < 1 || r.ListenPort > 65535 {
				return nil, fmt.Errorf("第 %d 条转发规则的端口须在 1 到 65535 之间", i+1)
			}
			r.Address = ""
			r.Port = 0
		default:
			return nil, fmt.Errorf("第 %d 条转发规则的方向无效", i+1)
		}
		if r.Disabled {
			continue
		}
		side := ForwardLocal
		if r.Direction == ForwardRemote {
			side = ForwardRemote
		}
		key := listener{side, r.ListenPort}
		if used[key] {
			return nil, fmt.Errorf("第 %d 条转发规则的监听端口 %d 已被使用", i+1, r.ListenPort)
		}
		used[key] = true
	}
	return rules, nil
}

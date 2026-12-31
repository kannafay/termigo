package session

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"

	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/host"
)

type sshConnector struct {
	book          *host.Service
	directory     string
	proxyResolver func(targetHost string) (config.ResolvedProxy, bool, error)
	nodeDialer    func(ctx context.Context, nodeID, network, addr string) (net.Conn, error)
	trustMu       sync.Mutex
}

type Login struct {
	Attempt       string            `json:"attempt,omitempty"`
	Shell         string            `json:"shell,omitempty"`
	Secret        string            `json:"secret,omitempty"`
	SkipForwards  bool              `json:"skipForwards,omitempty"`
	Confirmed     string            `json:"confirmed,omitempty"`
	ProxyPassword string            `json:"proxyPassword,omitempty"`
	Jump          *host.Host        `json:"jump,omitempty"`
	JumpSecret    string            `json:"jumpSecret,omitempty"`
	JumpConfirmed string            `json:"jumpConfirmed,omitempty"`
	Jumps         []host.Host       `json:"jumps,omitempty"`
	JumpSecrets   map[string]string `json:"jumpSecrets,omitempty"`
	JumpConfirms  map[string]string `json:"jumpConfirms,omitempty"`
}

func (l Login) hasRouteState() bool {
	return l.Secret != "" || l.Confirmed != "" || l.ProxyPassword != "" ||
		l.Jump != nil || l.JumpSecret != "" || l.JumpConfirmed != "" ||
		len(l.Jumps) > 0 || len(l.JumpSecrets) > 0 || len(l.JumpConfirms) > 0
}

func (l Login) jumpSecretFor(hop host.Host, index int) string {
	if v := l.JumpSecrets[hop.ID]; v != "" {
		return v
	}
	if index == 0 {
		return l.JumpSecret
	}
	return ""
}

func (l Login) jumpConfirmedFor(hop host.Host, index int) string {
	if v := l.JumpConfirms[hop.ID]; v != "" {
		return v
	}
	if index == 0 {
		return l.JumpConfirmed
	}
	return ""
}

type OpenResult struct {
	ID          string      `json:"id"`
	Step        string      `json:"step"`
	Offline     string      `json:"offline,omitempty"`
	Jump        *host.Host  `json:"jump,omitempty"`
	Jumps       []host.Host `json:"jumps,omitempty"`
	JumpIndex   int         `json:"jumpIndex,omitempty"`
	Fingerprint string      `json:"fingerprint"`
	CanMonitor  bool        `json:"canMonitor,omitempty"`
	CanForward  bool        `json:"canForward,omitempty"`
	WslDistro   string      `json:"wslDistro,omitempty"`
}

func jumpAt(jumps []host.Host, index int) *host.Host {
	if index < 0 || index >= len(jumps) {
		return nil
	}
	hop := jumps[index]
	return &hop
}

// Never redirect a pending login (including a proxy password) after a host edit.
func (s *sshConnector) resolve(target *host.Host) (*host.Host, error) {
	if target == nil {
		return nil, nil
	}
	h, err := host.Normalize(*target)
	if err != nil {
		return nil, err
	}
	if h.ID == "" {
		if h.UsesStoredCredential() {
			return nil, host.ErrNotFound
		}
		return &h, nil
	}
	saved, err := s.book.Lookup(h.ID)
	if err != nil {
		return nil, err
	}
	if !sameConnection(saved, h) {
		return nil, errors.New("主机信息已更改，请从主机库重新打开")
	}
	return &saved, nil
}

// Ignore cosmetic edits, but never apply a changed route or forwarding rule
// to a pending login or a reconnect from an existing tab.
func sameConnection(a, b host.Host) bool {
	return a.ID == b.ID && a.Address == b.Address && a.Port == b.Port && a.User == b.User &&
		a.Auth == b.Auth && a.HasSecret == b.HasSecret && a.KeyID == b.KeyID && a.KeyFingerprint == b.KeyFingerprint &&
		a.IdentityFile == b.IdentityFile && a.AgentForward == b.AgentForward && a.Proxy == b.Proxy &&
		a.StartupCommand == b.StartupCommand &&
		slices.Equal(a.JumpChain(), b.JumpChain()) && slices.Equal(a.Forwards, b.Forwards)
}

func secretHostIDs(target *host.Host, jumps []host.Host) []string {
	var ids []string
	if target != nil && target.UsesStoredCredential() && target.ID != "" {
		ids = append(ids, target.ID)
	}
	for _, hop := range jumps {
		if hop.UsesStoredCredential() && hop.ID != "" {
			ids = append(ids, hop.ID)
		}
	}
	return ids
}

// A login challenge or an offline result has no live connection to publish.
func (s *sshConnector) login(ctx context.Context, target *host.Host, login Login, connect connectFunc) (connection, OpenResult, error) {
	h, err := s.resolve(target)
	if err != nil {
		return nil, OpenResult{}, err
	}
	// Only the original pane owns the listeners. Validate the full saved route
	// first and keep this option out of the jump host's login challenge.
	if login.SkipForwards {
		if h != nil {
			h.Forwards = nil
		}
		login.SkipForwards = false
	}
	jumps, err := s.resolveJumps(h, login)
	if err != nil {
		return nil, OpenResult{}, err
	}
	if ids := secretHostIDs(h, jumps); len(ids) > 0 {
		needs, err := s.book.NeedsVault(ids...)
		if err != nil {
			return nil, OpenResult{}, err
		}
		if needs {
			state, err := s.book.VaultState()
			if err != nil {
				return nil, OpenResult{}, err
			}
			if state != "open" {
				return nil, OpenResult{Step: "unlock", Jump: jumpAt(jumps, 0), Jumps: jumps}, nil
			}
		}
	}
	first := h
	if len(jumps) > 0 {
		first = &jumps[0]
	}
	if first != nil && first.Proxy.HasCustom() && first.Proxy.User != "" && login.ProxyPassword == "" {
		return nil, OpenResult{Step: "proxy", Jump: jumpAt(jumps, 0), Jumps: jumps}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, OpenResult{}, err
	}
	t, err := connect(ctx, h, jumps, login)
	if err != nil {
		result, err := loginFailure(ctx, jumps, err)
		return nil, result, err
	}
	canMonitor := false
	canForward := false
	wslDistro := ""
	if term, ok := t.(*terminal); ok {
		if term.sshClient != nil || term.local {
			canMonitor = true
		}
		canForward = term.forwards != nil
		wslDistro = term.wslDistro
	}
	return t, OpenResult{Jump: jumpAt(jumps, 0), Jumps: jumps, CanMonitor: canMonitor, CanForward: canForward, WslDistro: wslDistro}, nil
}

func loginFailure(ctx context.Context, jumps []host.Host, err error) (OpenResult, error) {
	var challenge *unknownHost
	var jumpAuth *jumpAuthError
	var offline *dialFailure
	switch {
	case errors.As(err, &offline) && !errors.Is(ctx.Err(), context.Canceled):
		return OpenResult{Offline: err.Error()}, nil
	case errors.As(err, &challenge):
		if challenge.jump {
			return OpenResult{
				Step:        "trustJump",
				Jump:        jumpAt(jumps, challenge.jumpIndex),
				Jumps:       jumps,
				JumpIndex:   challenge.jumpIndex,
				Fingerprint: challenge.fingerprint,
			}, nil
		}
		return OpenResult{Step: "trust", Jump: jumpAt(jumps, 0), Jumps: jumps, Fingerprint: challenge.fingerprint}, nil
	case errors.As(err, &jumpAuth):
		return OpenResult{Step: "jump", Jump: jumpAt(jumps, jumpAuth.index), Jumps: jumps, JumpIndex: jumpAuth.index}, nil
	case errors.Is(err, errFileLogin):
		return OpenResult{Step: "sftp", Jump: jumpAt(jumps, 0), Jumps: jumps}, nil
	case errors.Is(err, errPasswordRequired), errors.Is(err, host.ErrPassphrase):
		return OpenResult{Step: "jump", Jump: jumpAt(jumps, 0), Jumps: jumps}, nil
	case errors.Is(err, host.ErrLocked):
		return OpenResult{Step: "unlock", Jump: jumpAt(jumps, 0), Jumps: jumps}, nil
	default:
		return OpenResult{}, err
	}
}

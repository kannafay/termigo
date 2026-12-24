package session

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/kannafay/termigo/internal/host"
)

type sshConnector struct {
	book      *host.Service
	directory string
	trustMu   sync.Mutex
}

type Login struct {
	Attempt       string     `json:"attempt,omitempty"`
	Shell         string     `json:"shell,omitempty"`
	Secret        string     `json:"secret,omitempty"`
	SkipForwards  bool       `json:"skipForwards,omitempty"`
	Confirmed     string     `json:"confirmed,omitempty"`
	ProxyPassword string     `json:"proxyPassword,omitempty"`
	Jump          *host.Host `json:"jump,omitempty"`
	JumpSecret    string     `json:"jumpSecret,omitempty"`
	JumpConfirmed string     `json:"jumpConfirmed,omitempty"`
}

type OpenResult struct {
	ID          string     `json:"id"`
	Step        string     `json:"step"`
	Offline     string     `json:"offline,omitempty"`
	Jump        *host.Host `json:"jump,omitempty"`
	Fingerprint string     `json:"fingerprint"`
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
		if h.HasSecret {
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
		a.Auth == b.Auth && a.HasSecret == b.HasSecret && a.KeyFingerprint == b.KeyFingerprint &&
		a.IdentityFile == b.IdentityFile && a.AgentForward == b.AgentForward && a.Proxy == b.Proxy &&
		a.JumpID == b.JumpID && slices.Equal(a.Forwards, b.Forwards)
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
	jump, err := s.resolveJump(h, login)
	if err != nil {
		return nil, OpenResult{}, err
	}
	if h != nil && (h.HasSecret || jump != nil && jump.HasSecret) {
		state, err := s.book.VaultState()
		if err != nil {
			return nil, OpenResult{}, err
		}
		if state != "open" {
			return nil, OpenResult{Step: "unlock", Jump: jump}, nil
		}
	}
	first := h
	if jump != nil {
		first = jump
	}
	if first != nil && first.Proxy.User != "" && login.ProxyPassword == "" {
		return nil, OpenResult{Step: "proxy", Jump: jump}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, OpenResult{}, err
	}
	t, err := connect(ctx, h, jump, login)
	if err != nil {
		result, err := loginFailure(ctx, jump, err)
		return nil, result, err
	}
	return t, OpenResult{Jump: jump}, nil
}

func loginFailure(ctx context.Context, jump *host.Host, err error) (OpenResult, error) {
	var challenge *unknownHost
	var offline *dialFailure
	switch {
	case errors.As(err, &offline) && !errors.Is(ctx.Err(), context.Canceled):
		return OpenResult{Offline: err.Error()}, nil
	case errors.As(err, &challenge):
		step := "trust"
		if challenge.jump {
			step = "trustJump"
		}
		return OpenResult{Step: step, Jump: jump, Fingerprint: challenge.fingerprint}, nil
	case errors.Is(err, errFileLogin):
		return OpenResult{Step: "sftp", Jump: jump}, nil
	case errors.Is(err, errPasswordRequired), errors.Is(err, host.ErrPassphrase):
		return OpenResult{Step: "jump", Jump: jump}, nil
	case errors.Is(err, host.ErrLocked):
		return OpenResult{Step: "unlock", Jump: jump}, nil
	default:
		return OpenResult{}, err
	}
}

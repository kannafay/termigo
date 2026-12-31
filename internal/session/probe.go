package session

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/kannafay/termigo/internal/host"
)

type HostLatencyResult struct {
	HostID    string `json:"hostId"`
	LatencyMs int64  `json:"latencyMs"`
	Banner    string `json:"banner,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (s *terminalService) probeSingle(ctx context.Context, target host.Host) HostLatencyResult {
	res := HostLatencyResult{HostID: target.ID, LatencyMs: -1}
	h := target
	if h.ID != "" {
		if saved, err := s.sessions.book.Lookup(h.ID); err == nil {
			h = saved
		}
	}
	normalized, err := host.Normalize(h)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	h = normalized

	// For jump-chained hosts, measure reachability to the entry jump hop.
	if chain := h.JumpChain(); len(chain) > 0 {
		if entry, err := s.sessions.book.Lookup(chain[0]); err == nil {
			h = entry
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	start := time.Now()
	var conn net.Conn
	p, _, proxyErr := s.sessions.effectiveProxy(h, "")
	if proxyErr == nil && (p == (host.Proxy{}) || p.User == "") {
		conn, err = s.sessions.dialHost(probeCtx, h, "")
	} else {
		var d net.Dialer
		conn, err = d.DialContext(probeCtx, "tcp", destination(h))
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || probeCtx.Err() != nil {
			res.Error = "连接超时"
		} else {
			res.Error = "无法连接到目标端口"
		}
		return res
	}
	defer conn.Close()

	elapsed := time.Since(start).Milliseconds()
	if elapsed < 1 {
		elapsed = 1
	}
	res.LatencyMs = elapsed

	// Opportunistically read the SSH protocol banner (non-fatal if slow).
	_ = conn.SetReadDeadline(time.Now().Add(800 * time.Millisecond))
	reader := bufio.NewReaderSize(conn, 256)
	line, err := reader.ReadString('\n')
	if err == nil {
		banner := strings.TrimSpace(line)
		if strings.HasPrefix(banner, "SSH-") && len(banner) <= 128 {
			res.Banner = banner
		}
	}
	return res
}

// ProbeHost measures TCP reachability and SSH banner latency for a single host.
func (s *terminalService) ProbeHost(ctx context.Context, target host.Host) HostLatencyResult {
	return s.probeSingle(ctx, target)
}

// ProbeHosts measures reachability and latency for a batch of hosts concurrently.
func (s *terminalService) ProbeHosts(ctx context.Context, targets []host.Host) []HostLatencyResult {
	results := make([]HostLatencyResult, len(targets))
	if len(targets) == 0 {
		return results
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, target := range targets {
		wg.Add(1)
		go func(idx int, h host.Host) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[idx] = HostLatencyResult{HostID: h.ID, LatencyMs: -1, Error: "已取消"}
				return
			}
			results[idx] = s.probeSingle(ctx, h)
		}(i, target)
	}
	wg.Wait()
	return results
}

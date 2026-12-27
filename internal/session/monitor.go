package session

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type ServerMetrics struct {
	CPUPercent    float64 `json:"cpuPercent"`
	MemUsed       uint64  `json:"memUsed"`
	MemTotal      uint64  `json:"memTotal"`
	MemPercent    float64 `json:"memPercent"`
	DiskUsed      uint64  `json:"diskUsed"`
	DiskTotal     uint64  `json:"diskTotal"`
	DiskPercent   float64 `json:"diskPercent"`
	DiskLabel     string  `json:"diskLabel,omitempty"`
	NetRxPerSec   float64 `json:"netRxPerSec"`
	NetTxPerSec   float64 `json:"netTxPerSec"`
	Load1         float64 `json:"load1"`
	Load5         float64 `json:"load5"`
	Load15        float64 `json:"load15"`
	UptimeSeconds uint64  `json:"uptimeSeconds"`
}

type monitorState struct {
	hasCPU   bool
	cpuTotal uint64
	cpuIdle  uint64
	hasNet   bool
	netRx    uint64
	netTx    uint64
	at       time.Time
}

const monitorScriptBody = `
LC_ALL=C
printf "===CPU===\n"
head -n 1 /proc/stat 2>/dev/null || true
printf "===MEM===\n"
grep -E "^(MemTotal|MemAvailable|MemFree|Buffers|Cached):" /proc/meminfo 2>/dev/null || true
printf "===LOAD===\n"
cat /proc/loadavg 2>/dev/null || uptime 2>/dev/null || true
printf "===DISK===\n"
df -Pk / 2>/dev/null | tail -n 1 || true
printf "===NET===\n"
cat /proc/net/dev 2>/dev/null || true
printf "===UPTIME===\n"
cat /proc/uptime 2>/dev/null || true
`

const monitorScript = "sh -c '" + monitorScriptBody + "'"

// Metrics samples CPU, memory, root/system disk, network throughput and load
// average on demand for built-in SSH, WSL, and local Windows terminals.
func (s *terminalService) Metrics(ctx context.Context, id string) (ServerMetrics, error) {
	t := s.sessions.terminal(id)
	if t == nil {
		return ServerMetrics{}, errors.New("会话已关闭")
	}
	if t.sshClient == nil && !t.local {
		return ServerMetrics{}, errors.New("仅已保存凭据的内置 SSH 会话支持资源监控")
	}
	if !t.monitorMu.TryLock() {
		return ServerMetrics{}, errors.New("正在采集服务器资源，请稍候")
	}
	defer t.monitorMu.Unlock()

	if t.sshClient != nil {
		raw, err := runMonitorScript(ctx, t.sshClient)
		if err != nil {
			return ServerMetrics{}, err
		}
		metrics, nextState, err := parseServerMetrics(raw, t.monitorState, time.Now())
		if err != nil {
			return ServerMetrics{}, err
		}
		t.monitorState = nextState
		return metrics, nil
	}
	if t.wslDistro != "" {
		raw, err := runWSLMonitorScript(ctx, t.wslPath, t.wslDistro)
		if err != nil {
			return ServerMetrics{}, err
		}
		metrics, nextState, err := parseServerMetrics(raw, t.monitorState, time.Now())
		if err != nil {
			return ServerMetrics{}, err
		}
		t.monitorState = nextState
		return metrics, nil
	}
	metrics, nextState, err := collectLocalMetrics(t.monitorState, time.Now())
	if err != nil {
		return ServerMetrics{}, err
	}
	t.monitorState = nextState
	return metrics, nil
}

func runMonitorScript(ctx context.Context, client *ssh.Client) (string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sess, err := client.NewSession()
	if err != nil {
		return "", errors.New("无法打开 SSH 命令通道，请检查服务器会话限制")
	}
	defer sess.Close()
	stop := context.AfterFunc(cmdCtx, func() { _ = sess.Close() })
	defer stop()
	out := &boundedOutput{limit: 32 << 10}
	sess.Stdout = out
	err = sess.Run(monitorScript)
	if cmdCtx.Err() != nil {
		return "", errors.New("采集服务器资源超时")
	}
	if err != nil && out.Len() == 0 {
		return "", errors.New("当前远程主机不支持资源监控")
	}
	return out.String(), nil
}

func parseServerMetrics(raw string, prev monitorState, now time.Time) (ServerMetrics, monitorState, error) {
	sections := splitMonitorSections(raw)
	result := ServerMetrics{
		CPUPercent:  -1,
		NetRxPerSec: -1,
		NetTxPerSec: -1,
		Load1:       -1,
	}
	next := monitorState{at: now}
	valid := false

	if total, idle, ok := parseProcStat(sections["CPU"]); ok {
		valid = true
		next.hasCPU = true
		next.cpuTotal = total
		next.cpuIdle = idle
		if prev.hasCPU && total > prev.cpuTotal && idle >= prev.cpuIdle {
			dTotal := float64(total - prev.cpuTotal)
			dIdle := float64(idle - prev.cpuIdle)
			pct := (1 - dIdle/dTotal) * 100
			result.CPUPercent = clampPercent(pct)
		}
	}

	if used, total, ok := parseProcMeminfo(sections["MEM"]); ok {
		valid = true
		result.MemUsed = used
		result.MemTotal = total
		result.MemPercent = clampPercent(float64(used) / float64(total) * 100)
	}

	if used, total, ok := parseDfRoot(sections["DISK"]); ok {
		valid = true
		result.DiskUsed = used
		result.DiskTotal = total
		result.DiskPercent = clampPercent(float64(used) / float64(total) * 100)
	}

	if l1, l5, l15, ok := parseLoadAvg(sections["LOAD"]); ok {
		valid = true
		result.Load1 = l1
		result.Load5 = l5
		result.Load15 = l15
	}

	if rx, tx, ok := parseProcNetDev(sections["NET"]); ok {
		next.hasNet = true
		next.netRx = rx
		next.netTx = tx
		if prev.hasNet {
			dt := now.Sub(prev.at).Seconds()
			if dt > 0 {
				if rx >= prev.netRx {
					result.NetRxPerSec = float64(rx-prev.netRx) / dt
				} else {
					result.NetRxPerSec = 0
				}
				if tx >= prev.netTx {
					result.NetTxPerSec = float64(tx-prev.netTx) / dt
				} else {
					result.NetTxPerSec = 0
				}
			}
		}
	}

	if up, ok := parseProcUptime(sections["UPTIME"]); ok {
		result.UptimeSeconds = up
	}

	if !valid {
		return ServerMetrics{}, prev, errors.New("当前远程主机不支持资源监控")
	}
	return result, next, nil
}

func splitMonitorSections(raw string) map[string]string {
	sections := map[string]string{}
	var current string
	var buf strings.Builder
	flush := func() {
		if current != "" {
			sections[current] = buf.String()
		}
		buf.Reset()
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "===") && strings.HasSuffix(trimmed, "===") && len(trimmed) > 6 {
			flush()
			current = trimmed[3 : len(trimmed)-3]
			continue
		}
		if current != "" {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	flush()
	return sections
}

func parseProcStat(section string) (total, idle uint64, ok bool) {
	for line := range strings.SplitSeq(section, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		var vals [10]uint64
		count := min(len(fields)-1, len(vals))
		for i := range count {
			v, err := strconv.ParseUint(fields[i+1], 10, 64)
			if err != nil {
				return 0, 0, false
			}
			vals[i] = v
			total += v
		}
		idle = vals[3] + vals[4] // idle + iowait
		return total, idle, total > 0
	}
	return 0, 0, false
}

func parseProcMeminfo(section string) (used, total uint64, ok bool) {
	values := map[string]uint64{}
	for line := range strings.SplitSeq(section, "\n") {
		key, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		kb, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		values[strings.TrimSpace(key)] = kb * 1024
	}
	total = values["MemTotal"]
	if total == 0 {
		return 0, 0, false
	}
	avail, hasAvail := values["MemAvailable"]
	if !hasAvail {
		avail = values["MemFree"] + values["Buffers"] + values["Cached"]
	}
	if avail > total {
		avail = total
	}
	return total - avail, total, true
}

func parseDfRoot(section string) (used, total uint64, ok bool) {
	for line := range strings.SplitSeq(section, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		blocks, err1 := strconv.ParseUint(fields[1], 10, 64)
		usedBlocks, err2 := strconv.ParseUint(fields[2], 10, 64)
		if err1 != nil || err2 != nil || blocks == 0 {
			continue
		}
		return usedBlocks * 1024, blocks * 1024, true
	}
	return 0, 0, false
}

func parseLoadAvg(section string) (l1, l5, l15 float64, ok bool) {
	for line := range strings.SplitSeq(section, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if _, after, found := strings.Cut(trimmed, "load average:"); found {
			parts := strings.FieldsFunc(after, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
			if len(parts) >= 3 {
				a, err1 := strconv.ParseFloat(parts[0], 64)
				b, err2 := strconv.ParseFloat(parts[1], 64)
				c, err3 := strconv.ParseFloat(parts[2], 64)
				if err1 == nil && err2 == nil && err3 == nil {
					return a, b, c, true
				}
			}
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 3 {
			a, err1 := strconv.ParseFloat(fields[0], 64)
			b, err2 := strconv.ParseFloat(fields[1], 64)
			c, err3 := strconv.ParseFloat(fields[2], 64)
			if err1 == nil && err2 == nil && err3 == nil {
				return a, b, c, true
			}
		}
	}
	return 0, 0, 0, false
}

func parseProcNetDev(section string) (rx, tx uint64, ok bool) {
	for line := range strings.SplitSeq(section, "\n") {
		iface, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		name := strings.TrimSpace(iface)
		if name == "" || name == "lo" {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			continue
		}
		r, err1 := strconv.ParseUint(fields[0], 10, 64)
		t, err2 := strconv.ParseUint(fields[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		rx += r
		tx += t
		ok = true
	}
	return rx, tx, ok
}

func parseProcUptime(section string) (uint64, bool) {
	fields := strings.Fields(section)
	if len(fields) == 0 {
		return 0, false
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || secs < 0 {
		return 0, false
	}
	return uint64(secs), true
}

func clampPercent(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(max(0, min(100, v))*10) / 10
}

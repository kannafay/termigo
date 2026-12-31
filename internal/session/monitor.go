package session

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type DiskMetric struct {
	Mount      string  `json:"mount"`
	Label      string  `json:"label,omitempty"`
	Filesystem string  `json:"filesystem,omitempty"`
	Used       uint64  `json:"used"`
	Total      uint64  `json:"total"`
	Percent    float64 `json:"percent"`
}

type NetMetric struct {
	Name     string  `json:"name"`
	RxPerSec float64 `json:"rxPerSec"`
	TxPerSec float64 `json:"txPerSec"`
	RxTotal  uint64  `json:"rxTotal,omitempty"`
	TxTotal  uint64  `json:"txTotal,omitempty"`
}

type ServerMetrics struct {
	CPUPercent       float64      `json:"cpuPercent"`
	CPUUserPercent   float64      `json:"cpuUserPercent"`
	CPUSysPercent    float64      `json:"cpuSysPercent"`
	CPUIOWaitPercent float64      `json:"cpuIOWaitPercent"`
	CPUCores         int          `json:"cpuCores,omitempty"`
	MemUsed          uint64       `json:"memUsed"`
	MemTotal         uint64       `json:"memTotal"`
	MemAvail         uint64       `json:"memAvail,omitempty"`
	MemCached        uint64       `json:"memCached,omitempty"`
	MemPercent       float64      `json:"memPercent"`
	SwapUsed         uint64       `json:"swapUsed,omitempty"`
	SwapTotal        uint64       `json:"swapTotal,omitempty"`
	SwapPercent      float64      `json:"swapPercent,omitempty"`
	SwapKind         string       `json:"swapKind,omitempty"` // "swap" | "commit"
	DiskUsed         uint64       `json:"diskUsed"`
	DiskTotal        uint64       `json:"diskTotal"`
	DiskPercent      float64      `json:"diskPercent"`
	DiskLabel        string       `json:"diskLabel,omitempty"`
	Disks            []DiskMetric `json:"disks,omitempty"`
	NetRxPerSec      float64      `json:"netRxPerSec"`
	NetTxPerSec      float64      `json:"netTxPerSec"`
	NetRxTotal       uint64       `json:"netRxTotal,omitempty"`
	NetTxTotal       uint64       `json:"netTxTotal,omitempty"`
	NetInterfaces    []NetMetric  `json:"netInterfaces,omitempty"`
	Load1            float64      `json:"load1"`
	Load5            float64      `json:"load5"`
	Load15           float64      `json:"load15"`
	ProcsRunning     int          `json:"procsRunning,omitempty"`
	ProcsTotal       int          `json:"procsTotal,omitempty"`
	UptimeSeconds    uint64       `json:"uptimeSeconds"`
}

type netCounters struct {
	rx uint64
	tx uint64
}

type monitorState struct {
	hasCPU    bool
	cpuTotal  uint64
	cpuIdle   uint64
	cpuUser   uint64
	cpuSys    uint64
	cpuIOWait uint64
	hasNet    bool
	netRx     uint64
	netTx     uint64
	netIfaces map[string]netCounters
	at        time.Time
}

const monitorScriptBody = `
LC_ALL=C
printf "===CPU===\n"
grep -E "^cpu([0-9]+)? " /proc/stat 2>/dev/null || head -n 1 /proc/stat 2>/dev/null || true
printf "===MEM===\n"
grep -E "^(MemTotal|MemAvailable|MemFree|Buffers|Cached|SReclaimable|SwapTotal|SwapFree):" /proc/meminfo 2>/dev/null || true
printf "===LOAD===\n"
cat /proc/loadavg 2>/dev/null || uptime 2>/dev/null || true
printf "===DISK===\n"
df -PTk 2>/dev/null || df -Pk 2>/dev/null || true
printf "===NET===\n"
cat /proc/net/dev 2>/dev/null || true
printf "===UPTIME===\n"
cat /proc/uptime 2>/dev/null || true
`

const monitorScript = "sh -c '" + monitorScriptBody + "'"

// Metrics samples CPU, memory, swap/commit, mounted disks, network throughput,
// processes, and load average on demand for built-in SSH, WSL, and local Windows terminals.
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
	stdout, _, err := runSSHExec(ctx, client, 5*time.Second, 64<<10, 0, monitorScript, "")
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return "", errors.New("采集服务器资源超时")
		}
		if err.Error() == "无法打开 SSH 命令通道，请检查服务器会话限制" {
			return "", err
		}
		if len(stdout) == 0 {
			return "", errors.New("当前远程主机不支持资源监控")
		}
	}
	return stdout, nil
}

func newBaseMetrics() ServerMetrics {
	return ServerMetrics{
		CPUPercent:       -1,
		CPUUserPercent:   -1,
		CPUSysPercent:    -1,
		CPUIOWaitPercent: -1,
		NetRxPerSec:      -1,
		NetTxPerSec:      -1,
		Load1:            -1,
	}
}

func parseServerMetrics(raw string, prev monitorState, now time.Time) (ServerMetrics, monitorState, error) {
	sections := splitMonitorSections(raw)
	result := newBaseMetrics()
	next := monitorState{at: now}
	valid := false

	if cpuSample, ok := parseProcStat(sections["CPU"]); ok {
		valid = true
		next.hasCPU = true
		next.cpuTotal = cpuSample.total
		next.cpuIdle = cpuSample.idle
		next.cpuUser = cpuSample.user
		next.cpuSys = cpuSample.sys
		next.cpuIOWait = cpuSample.iowait
		result.CPUCores = cpuSample.cores
		if prev.hasCPU && cpuSample.total > prev.cpuTotal && cpuSample.idle >= prev.cpuIdle {
			dTotal := float64(cpuSample.total - prev.cpuTotal)
			dIdle := float64(cpuSample.idle - prev.cpuIdle)
			result.CPUPercent = clampPercent((1 - dIdle/dTotal) * 100)
			if cpuSample.user >= prev.cpuUser {
				result.CPUUserPercent = clampPercent(float64(cpuSample.user-prev.cpuUser) / dTotal * 100)
			}
			if cpuSample.sys >= prev.cpuSys {
				result.CPUSysPercent = clampPercent(float64(cpuSample.sys-prev.cpuSys) / dTotal * 100)
			}
			if cpuSample.iowait >= prev.cpuIOWait {
				result.CPUIOWaitPercent = clampPercent(float64(cpuSample.iowait-prev.cpuIOWait) / dTotal * 100)
			}
		}
	}

	if mem, ok := parseProcMeminfo(sections["MEM"]); ok {
		valid = true
		result.MemUsed = mem.used
		result.MemTotal = mem.total
		result.MemAvail = mem.avail
		result.MemCached = mem.cached
		result.MemPercent = clampPercent(float64(mem.used) / float64(mem.total) * 100)
		if mem.swapTotal > 0 {
			result.SwapUsed = mem.swapUsed
			result.SwapTotal = mem.swapTotal
			result.SwapPercent = clampPercent(float64(mem.swapUsed) / float64(mem.swapTotal) * 100)
			result.SwapKind = "swap"
		}
	}

	if disks := parseDfDisks(sections["DISK"]); len(disks) > 0 {
		valid = true
		result.Disks = disks
		primary := disks[0]
		result.DiskUsed = primary.Used
		result.DiskTotal = primary.Total
		result.DiskPercent = primary.Percent
		if primary.Mount != "/" {
			result.DiskLabel = primary.Mount
		}
	}

	if load, ok := parseLoadAvg(sections["LOAD"]); ok {
		valid = true
		result.Load1 = load.l1
		result.Load5 = load.l5
		result.Load15 = load.l15
		result.ProcsRunning = load.procsRunning
		result.ProcsTotal = load.procsTotal
	}

	if rx, tx, ifaces, ok := parseProcNetDev(sections["NET"]); ok {
		next.hasNet = true
		next.netRx = rx
		next.netTx = tx
		next.netIfaces = ifaces
		result.NetRxTotal = rx
		result.NetTxTotal = tx
		dt := now.Sub(prev.at).Seconds()
		if prev.hasNet && dt > 0 {
			result.NetRxPerSec, result.NetTxPerSec = sumNetRate(ifaces, prev.netIfaces, rx, tx, prev.netRx, prev.netTx, dt)
		}
		result.NetInterfaces = buildNetMetrics(ifaces, prev.netIfaces, prev.hasNet, dt, true)
	}

	if up, ok := parseProcUptime(sections["UPTIME"]); ok {
		result.UptimeSeconds = up
	}

	if !valid {
		return ServerMetrics{}, prev, errors.New("当前远程主机不支持资源监控")
	}
	return result, next, nil
}

func sumNetRate(cur, prev map[string]netCounters, rx, tx, prevRx, prevTx uint64, dt float64) (float64, float64) {
	if len(cur) > 0 && len(prev) > 0 {
		var drx, dtx uint64
		matched := false
		for name, c := range cur {
			p, ok := prev[name]
			if !ok {
				continue
			}
			matched = true
			if c.rx >= p.rx {
				drx += c.rx - p.rx
			}
			if c.tx >= p.tx {
				dtx += c.tx - p.tx
			}
		}
		if matched {
			return float64(drx) / dt, float64(dtx) / dt
		}
	}
	var rxRate, txRate float64
	if rx >= prevRx {
		rxRate = float64(rx-prevRx) / dt
	}
	if tx >= prevTx {
		txRate = float64(tx-prevTx) / dt
	}
	return rxRate, txRate
}

func buildNetMetrics(cur, prev map[string]netCounters, hasPrev bool, dt float64, includeTotals bool) []NetMetric {
	if len(cur) == 0 {
		return nil
	}
	list := make([]NetMetric, 0, len(cur))
	for name, c := range cur {
		item := NetMetric{
			Name:     name,
			RxPerSec: -1,
			TxPerSec: -1,
		}
		if includeTotals {
			item.RxTotal = c.rx
			item.TxTotal = c.tx
		}
		if hasPrev && dt > 0 {
			if p, ok := prev[name]; ok {
				if c.rx >= p.rx {
					item.RxPerSec = float64(c.rx-p.rx) / dt
				} else {
					item.RxPerSec = 0
				}
				if c.tx >= p.tx {
					item.TxPerSec = float64(c.tx-p.tx) / dt
				} else {
					item.TxPerSec = 0
				}
			}
		}
		list = append(list, item)
	}
	slices.SortFunc(list, func(a, b NetMetric) int {
		aRate := max(0, a.RxPerSec) + max(0, a.TxPerSec)
		bRate := max(0, b.RxPerSec) + max(0, b.TxPerSec)
		if aRate != bRate {
			if aRate > bRate {
				return -1
			}
			return 1
		}
		aTot := a.RxTotal + a.TxTotal
		bTot := b.RxTotal + b.TxTotal
		if aTot != bTot {
			if aTot > bTot {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(list) > 6 {
		list = list[:6]
	}
	return list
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

type procCPUSample struct {
	total  uint64
	idle   uint64
	user   uint64
	sys    uint64
	iowait uint64
	cores  int
}

func parseProcStat(section string) (procCPUSample, bool) {
	var out procCPUSample
	var hasSummary bool
	for line := range strings.SplitSeq(section, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		if fields[0] == "cpu" {
			var vals [10]uint64
			count := min(len(fields)-1, len(vals))
			for i := range count {
				v, err := strconv.ParseUint(fields[i+1], 10, 64)
				if err != nil {
					return procCPUSample{}, false
				}
				vals[i] = v
				// In Linux /proc/stat, guest (8) and guest_nice (9) are already included in user (0) and nice (1).
				if i < 8 {
					out.total += v
				}
			}
			out.user = vals[0] + vals[1]
			out.sys = vals[2] + vals[5] + vals[6] + vals[7]
			out.iowait = vals[4]
			out.idle = vals[3] + vals[4]
			hasSummary = out.total > 0
			continue
		}
		if strings.HasPrefix(fields[0], "cpu") && len(fields[0]) > 3 {
			if _, err := strconv.Atoi(fields[0][3:]); err == nil {
				out.cores++
			}
		}
	}
	return out, hasSummary
}

type procMemSample struct {
	used      uint64
	total     uint64
	avail     uint64
	cached    uint64
	swapUsed  uint64
	swapTotal uint64
}

func parseProcMeminfo(section string) (procMemSample, bool) {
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
	total := values["MemTotal"]
	if total == 0 {
		return procMemSample{}, false
	}
	avail, hasAvail := values["MemAvailable"]
	if !hasAvail {
		avail = values["MemFree"] + values["Buffers"] + values["Cached"]
	}
	if avail > total {
		avail = total
	}
	cached := values["Buffers"] + values["Cached"] + values["SReclaimable"]
	if cached > total {
		cached = total
	}
	swapTotal := values["SwapTotal"]
	swapFree := min(values["SwapFree"], swapTotal)
	return procMemSample{
		used:      total - avail,
		total:     total,
		avail:     avail,
		cached:    cached,
		swapUsed:  swapTotal - swapFree,
		swapTotal: swapTotal,
	}, true
}

var ignoredFSTypes = map[string]bool{
	"tmpfs":       true,
	"devtmpfs":    true,
	"squashfs":    true,
	"overlay":     true,
	"proc":        true,
	"sysfs":       true,
	"cgroup":      true,
	"cgroup2":     true,
	"devpts":      true,
	"debugfs":     true,
	"tracefs":     true,
	"securityfs":  true,
	"pstore":      true,
	"autofs":      true,
	"mqueue":      true,
	"hugetlbfs":   true,
	"fusectl":     true,
	"configfs":    true,
	"efivarfs":    true,
	"ramfs":       true,
	"nsfs":        true,
	"rpc_pipefs":  true,
	"binfmt_misc": true,
	"bpf":         true,
	"iso9660":     true,
	"fuse.lxcfs":  true,
	"fuse.portal": true,
	"none":        true,
}

func isIgnoredLinuxMount(fs, fsType, mount string) bool {
	if mount == "" || !strings.HasPrefix(mount, "/") {
		return true
	}
	if mount != "/" && fsType != "" && ignoredFSTypes[strings.ToLower(fsType)] {
		return true
	}
	if mount != "/" && fsType == "" {
		lowerFS := strings.ToLower(fs)
		if ignoredFSTypes[lowerFS] || strings.HasPrefix(lowerFS, "/dev/loop") {
			return true
		}
	}
	if strings.HasPrefix(fs, "/dev/loop") {
		return true
	}
	for _, prefix := range []string{"/proc", "/sys", "/dev", "/run", "/snap", "/usr/lib/wsl", "/init", "/mnt/wsl", "/mnt/wslg"} {
		if mount == prefix || strings.HasPrefix(mount, prefix+"/") {
			return true
		}
	}
	return false
}

func parseDfDisks(section string) []DiskMetric {
	type parsedDisk struct {
		source string
		metric DiskMetric
	}
	var raw []parsedDisk
	for line := range strings.SplitSeq(section, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "Filesystem") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 6 {
			continue
		}
		var source, fsType, mount string
		var blocks, usedBlocks uint64
		var ok bool

		// Try df -PTk format first: Filesystem Type 1024-blocks Used Avail Capacity Mount...
		if len(fields) >= 7 {
			b, err1 := strconv.ParseUint(fields[2], 10, 64)
			u, err2 := strconv.ParseUint(fields[3], 10, 64)
			if err1 == nil && err2 == nil && b > 0 && strings.HasSuffix(fields[5], "%") {
				source = fields[0]
				fsType = fields[1]
				blocks = b
				usedBlocks = u
				mount = strings.Join(fields[6:], " ")
				ok = true
			}
		}
		// Fallback to df -Pk format: Filesystem 1024-blocks Used Avail Capacity Mount...
		if !ok {
			b, err1 := strconv.ParseUint(fields[1], 10, 64)
			u, err2 := strconv.ParseUint(fields[2], 10, 64)
			if err1 == nil && err2 == nil && b > 0 {
				source = fields[0]
				blocks = b
				usedBlocks = u
				mount = strings.Join(fields[5:], " ")
				ok = true
			}
		}
		if !ok || isIgnoredLinuxMount(source, fsType, mount) {
			continue
		}
		totalBytes := blocks * 1024
		usedBytes := min(usedBlocks*1024, totalBytes)
		raw = append(raw, parsedDisk{
			source: source,
			metric: DiskMetric{
				Mount:      mount,
				Filesystem: fsType,
				Used:       usedBytes,
				Total:      totalBytes,
				Percent:    clampPercent(float64(usedBytes) / float64(totalBytes) * 100),
			},
		})
	}
	if len(raw) == 0 {
		return nil
	}

	// Deduplicate identical block devices (bind mounts), keeping "/" or the shortest mount path.
	byDevice := make(map[string]int, len(raw))
	byMount := make(map[string]bool, len(raw))
	out := make([]DiskMetric, 0, len(raw))
	for _, item := range raw {
		if byMount[item.metric.Mount] {
			continue
		}
		if strings.HasPrefix(item.source, "/dev/") {
			if idx, exists := byDevice[item.source]; exists {
				prev := out[idx]
				if item.metric.Mount == "/" || (prev.Mount != "/" && len(item.metric.Mount) < len(prev.Mount)) {
					delete(byMount, prev.Mount)
					out[idx] = item.metric
					byMount[item.metric.Mount] = true
				}
				continue
			}
			byDevice[item.source] = len(out)
		}
		byMount[item.metric.Mount] = true
		out = append(out, item.metric)
	}

	slices.SortFunc(out, func(a, b DiskMetric) int {
		if a.Mount == "/" && b.Mount != "/" {
			return -1
		}
		if b.Mount == "/" && a.Mount != "/" {
			return 1
		}
		return strings.Compare(a.Mount, b.Mount)
	})
	return out
}

type loadSample struct {
	l1           float64
	l5           float64
	l15          float64
	procsRunning int
	procsTotal   int
}

func parseLoadAvg(section string) (loadSample, bool) {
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
					return loadSample{l1: a, l5: b, l15: c}, true
				}
			}
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 3 {
			a, err1 := strconv.ParseFloat(fields[0], 64)
			b, err2 := strconv.ParseFloat(fields[1], 64)
			c, err3 := strconv.ParseFloat(fields[2], 64)
			if err1 == nil && err2 == nil && err3 == nil {
				out := loadSample{l1: a, l5: b, l15: c}
				if len(fields) >= 4 {
					if runStr, totStr, ok := strings.Cut(fields[3], "/"); ok {
						if r, errR := strconv.Atoi(runStr); errR == nil {
							if tot, errT := strconv.Atoi(totStr); errT == nil && tot > 0 {
								out.procsRunning = r
								out.procsTotal = tot
							}
						}
					}
				}
				return out, true
			}
		}
	}
	return loadSample{}, false
}

func parseProcNetDev(section string) (rx, tx uint64, ifaces map[string]netCounters, ok bool) {
	ifaces = make(map[string]netCounters)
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
		ifaces[name] = netCounters{rx: r, tx: t}
		ok = true
	}
	return rx, tx, ifaces, ok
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

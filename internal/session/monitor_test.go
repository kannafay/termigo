package session

import (
	"math"
	"testing"
	"time"
)

func TestParseServerMetrics(t *testing.T) {
	sample1 := `===CPU===
cpu  1000 100 300 8000 600 0 0 0 0 0
===MEM===
MemTotal:       16384000 kB
MemFree:         2000000 kB
MemAvailable:    8192000 kB
Buffers:          500000 kB
Cached:          4000000 kB
===LOAD===
0.42 0.38 0.31 1/240 12345
===DISK===
/dev/sda1 104857600 52428800 52428800 50% /
===NET===
Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 9999999 100 0 0 0 0 0 0 9999999 100 0 0 0 0 0 0
  eth0: 1000000 100 0 0 0 0 0 0 500000 100 0 0 0 0 0 0
===UPTIME===
123456.78 200000.00
`
	t0 := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	m1, st1, err := parseServerMetrics(sample1, monitorState{}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if m1.CPUPercent != -1 || m1.NetRxPerSec != -1 || m1.NetTxPerSec != -1 {
		t.Fatalf("first sample should warm up deltas: %+v", m1)
	}
	if m1.MemPercent != 50 || m1.DiskPercent != 50 || m1.Load1 != 0.42 || m1.UptimeSeconds != 123456 {
		t.Fatalf("unexpected first metrics: %+v", m1)
	}

	// 2 seconds later: CPU total +1000 (idle +750 -> 25% busy), eth0 rx +200000 (100KB/s), tx +100000 (50KB/s).
	sample2 := `===CPU===
cpu  1200 100 350 8700 650 0 0 0 0 0
===MEM===
MemTotal:       16384000 kB
MemAvailable:    4096000 kB
===LOAD===
0.80 0.55 0.40 2/240 12399
===DISK===
/dev/sda1 104857600 62914560 41943040 60% /
===NET===
    lo: 99999999 100 0 0 0 0 0 0 99999999 100 0 0 0 0 0 0
  eth0: 1200000 120 0 0 0 0 0 0 600000 110 0 0 0 0 0 0
===UPTIME===
123458.78 200001.00
`
	m2, _, err := parseServerMetrics(sample2, st1, t0.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(m2.CPUPercent-25.0) > 0.1 {
		t.Fatalf("cpu percent = %v, want 25.0", m2.CPUPercent)
	}
	if m2.MemPercent != 75 || m2.DiskPercent != 60 {
		t.Fatalf("mem/disk mismatch: %+v", m2)
	}
	if math.Abs(m2.NetRxPerSec-100000) > 1 || math.Abs(m2.NetTxPerSec-50000) > 1 {
		t.Fatalf("net rate mismatch: rx=%v tx=%v", m2.NetRxPerSec, m2.NetTxPerSec)
	}
}

func TestParseServerMetricsUnsupported(t *testing.T) {
	if _, _, err := parseServerMetrics("not linux output", monitorState{}, time.Now()); err == nil {
		t.Fatal("expected unsupported error")
	}
}

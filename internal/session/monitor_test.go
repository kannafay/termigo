package session

import (
	"math"
	"testing"
	"time"
)

func TestParseServerMetrics(t *testing.T) {
	sample1 := `===CPU===
cpu  1000 100 300 8000 600 0 0 0 0 0
cpu0 500 50 150 4000 300 0 0 0 0 0
cpu1 500 50 150 4000 300 0 0 0 0 0
===MEM===
MemTotal:       16384000 kB
MemFree:         2000000 kB
MemAvailable:    8192000 kB
Buffers:          500000 kB
Cached:          4000000 kB
SReclaimable:     500000 kB
SwapTotal:       4194304 kB
SwapFree:        3145728 kB
===LOAD===
0.42 0.38 0.31 1/240 12345
===DISK===
Filesystem     Type     1024-blocks      Used Available Capacity Mounted on
tmpfs          tmpfs        1638400      1200   1637200       1% /run
/dev/sda1      ext4       104857600  52428800  52428800      50% /
/dev/sdb1      xfs        209715200 157286400  52428800      75% /data
/dev/sda1      ext4       104857600  52428800  52428800      50% /var/lib/docker/overlay2
overlay        overlay    104857600  52428800  52428800      50% /var/lib/docker/merged
/dev/loop0     squashfs      100000    100000         0     100% /snap/core/1
===NET===
Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 9999999 100 0 0 0 0 0 0 9999999 100 0 0 0 0 0 0
  eth0: 1000000 100 0 0 0 0 0 0 500000 100 0 0 0 0 0 0
docker0: 200000 20 0 0 0 0 0 0 100000 10 0 0 0 0 0 0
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
	if m1.CPUCores != 2 || m1.MemPercent != 50 || m1.SwapPercent != 25 || m1.SwapKind != "swap" {
		t.Fatalf("unexpected cpu/mem/swap metrics: %+v", m1)
	}
	if m1.MemCached != 5000000*1024 || m1.MemAvail != 8192000*1024 {
		t.Fatalf("unexpected cached/avail memory: %+v", m1)
	}
	if m1.ProcsRunning != 1 || m1.ProcsTotal != 240 || m1.Load1 != 0.42 || m1.UptimeSeconds != 123456 {
		t.Fatalf("unexpected load/procs/uptime: %+v", m1)
	}
	if len(m1.Disks) != 2 || m1.Disks[0].Mount != "/" || m1.Disks[1].Mount != "/data" || m1.Disks[1].Percent != 75 {
		t.Fatalf("expected 2 real disks (/ and /data), got %+v", m1.Disks)
	}
	if m1.DiskPercent != 50 || m1.NetRxTotal != 1200000 || m1.NetTxTotal != 600000 || len(m1.NetInterfaces) != 2 {
		t.Fatalf("unexpected primary disk or net totals: %+v", m1)
	}

	// 2 seconds later: CPU total +1000 (user +200, sys +50, idle +700, iowait +50 -> 25% busy),
	// eth0 rx +200000 (100KB/s), tx +100000 (50KB/s); docker0 unchanged.
	sample2 := `===CPU===
cpu  1200 100 350 8700 650 0 0 0 0 0
cpu0 600 50 175 4350 325 0 0 0 0 0
cpu1 600 50 175 4350 325 0 0 0 0 0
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
docker0: 200000 20 0 0 0 0 0 0 100000 10 0 0 0 0 0 0
===UPTIME===
123458.78 200001.00
`
	m2, _, err := parseServerMetrics(sample2, st1, t0.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(m2.CPUPercent-25.0) > 0.1 || math.Abs(m2.CPUUserPercent-20.0) > 0.1 || math.Abs(m2.CPUSysPercent-5.0) > 0.1 || math.Abs(m2.CPUIOWaitPercent-5.0) > 0.1 {
		t.Fatalf("cpu breakdown mismatch: total=%v user=%v sys=%v iowait=%v", m2.CPUPercent, m2.CPUUserPercent, m2.CPUSysPercent, m2.CPUIOWaitPercent)
	}
	if m2.MemPercent != 75 || m2.DiskPercent != 60 || len(m2.Disks) != 1 {
		t.Fatalf("mem/disk mismatch: %+v", m2)
	}
	if math.Abs(m2.NetRxPerSec-100000) > 1 || math.Abs(m2.NetTxPerSec-50000) > 1 {
		t.Fatalf("net rate mismatch: rx=%v tx=%v", m2.NetRxPerSec, m2.NetTxPerSec)
	}
	if len(m2.NetInterfaces) != 2 || m2.NetInterfaces[0].Name != "eth0" || math.Abs(m2.NetInterfaces[0].RxPerSec-100000) > 1 {
		t.Fatalf("net interface breakdown mismatch: %+v", m2.NetInterfaces)
	}
}

func TestParseServerMetricsUnsupported(t *testing.T) {
	if _, _, err := parseServerMetrics("not linux output", monitorState{}, time.Now()); err == nil {
		t.Fatal("expected unsupported error")
	}
}

func TestParseProcStatDoesNotDoubleCountGuestCPU(t *testing.T) {
	// Fields 9 & 10 (guest, guest_nice) are already included inside user & nice on Linux.
	s1 := `===CPU===
cpu  1000 0 0 9000 0 0 0 0 500 0
cpu0 1000 0 0 9000 0 0 0 0 500 0
===MEM===
MemTotal: 1000 kB
MemAvailable: 500 kB
`
	s2 := `===CPU===
cpu  1500 0 0 9500 0 0 0 0 1000 0
cpu0 1500 0 0 9500 0 0 0 0 1000 0
===MEM===
MemTotal: 1000 kB
MemAvailable: 500 kB
`
	t0 := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	_, st1, err := parseServerMetrics(s1, monitorState{}, t0)
	if err != nil {
		t.Fatal(err)
	}
	m2, _, err := parseServerMetrics(s2, st1, t0.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	// Delta: user +500, idle +500 => total +1000 (NOT +1500), so CPU must be 50%.
	if math.Abs(m2.CPUPercent-50.0) > 0.1 || math.Abs(m2.CPUUserPercent-50.0) > 0.1 {
		t.Fatalf("guest time was double-counted: cpu=%v user=%v", m2.CPUPercent, m2.CPUUserPercent)
	}
}

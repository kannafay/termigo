package session

import (
	"testing"
	"time"
)

func TestWSLDistroFromSpec(t *testing.T) {
	t.Parallel()
	if got := wslDistroFromSpec(`C:\Windows\System32\wsl.exe`, []string{"-d", "Ubuntu", "--cd", "~"}); got != "Ubuntu" {
		t.Fatalf("got %q, want Ubuntu", got)
	}
	if got := wslDistroFromSpec(`C:\Windows\System32\powershell.exe`, []string{"-NoLogo"}); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestCollectLocalWindowsMetrics(t *testing.T) {
	t0 := time.Now()
	m1, st1, err := collectLocalMetrics(monitorState{}, t0)
	if err != nil {
		t.Fatalf("first collectLocalMetrics: %v", err)
	}
	if m1.CPUPercent != -1 {
		t.Fatalf("first CPU sample should warm up: %v", m1.CPUPercent)
	}
	if m1.Load1 >= 0 {
		t.Fatalf("Windows should signal no POSIX loadavg with Load1 < 0, got %v", m1.Load1)
	}
	if m1.MemTotal == 0 || m1.DiskTotal == 0 || m1.DiskLabel == "" || m1.UptimeSeconds == 0 {
		t.Fatalf("missing Windows host metrics: %+v", m1)
	}
	if m1.CPUCores <= 0 {
		t.Fatalf("expected positive CPUCores, got %d", m1.CPUCores)
	}
	if len(m1.Disks) == 0 || m1.Disks[0].Mount != m1.DiskLabel {
		t.Fatalf("expected populated Disks starting with %q, got %+v", m1.DiskLabel, m1.Disks)
	}
	if m1.ProcsTotal <= 0 {
		t.Fatalf("expected positive ProcsTotal, got %d", m1.ProcsTotal)
	}

	time.Sleep(60 * time.Millisecond)
	m2, _, err := collectLocalMetrics(st1, time.Now())
	if err != nil {
		t.Fatalf("second collectLocalMetrics: %v", err)
	}
	if m2.CPUPercent < 0 || m2.CPUPercent > 100 {
		t.Fatalf("invalid CPU percent on second sample: %v", m2.CPUPercent)
	}
	if m2.CPUUserPercent < 0 || m2.CPUSysPercent < 0 {
		t.Fatalf("expected non-negative CPU user/sys split, got user=%v sys=%v", m2.CPUUserPercent, m2.CPUSysPercent)
	}
}

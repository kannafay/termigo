//go:build integration

package session

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestTerminalHandleLifetime(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// Process-wide counts must not include other tests' servers or worker threads.
	if os.Getenv("TERMIGO_HANDLE_TEST") != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		cmd.Env = append(os.Environ(), "TERMIGO_HANDLE_TEST=1", "GOMAXPROCS=1", "GORACE=atexit_sleep_ms=0")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("terminal handle check: %v\n%s", err, output)
		}
		t.Logf("%s", output)
		return
	}

	getCount := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")
	handles := func() int {
		t.Helper()
		var n uint32
		ok, _, err := getCount.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&n)))
		if ok == 0 {
			t.Fatal(err)
		}
		return int(n)
	}
	missing := filepath.Join(t.TempDir(), "missing.exe")
	cycle := func(earlyClose bool) {
		t.Helper()
		term, err := start(exe, []string{"-test.run=^$"}, 80, 24)
		if err != nil {
			t.Fatal(err)
		}
		if !earlyClose {
			<-term.done
		}
		term.stop()
		for range term.out {
		}
	}
	round := func() {
		t.Helper()
		cycle(false)
		cycle(true)
		if term, err := start(missing, nil, 80, 24); err == nil {
			term.stop()
			t.Fatal("started a missing executable")
		}
	}
	// Warm up normal exit, early tab closure and the Windows launch error path.
	for range 4 {
		round()
	}
	runtime.GC()
	// An extra Go worker thread opens several handles. Repeat the sample
	// only when the thread count changed during measurement.
	for range 3 {
		threads, _ := runtime.ThreadCreateProfile(nil)
		before := handles()
		for range 12 {
			round()
		}
		after := handles()
		current, _ := runtime.ThreadCreateProfile(nil)
		t.Logf("24 terminal cycles: %d -> %d handles, %d -> %d threads", before, after, threads, current)
		if after-before <= 2 {
			return
		}
		if current == threads {
			t.Fatalf("terminal handles grew by %d", after-before)
		}
	}
	t.Fatal("terminal handles kept growing across three samples")
}

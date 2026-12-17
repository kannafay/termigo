//go:build integration && soak

package session

import (
	"fmt"
	"runtime"
	"testing"
	"time"
)

// Exercise real ConPTY processes without reading profiles or contacting hosts.
func TestTerminalSoak(t *testing.T) {
	s := New(nil, t.TempDir())
	t.Cleanup(s.Shutdown)
	open := func() string {
		t.Helper()
		session, err := s.Open(t.Context(), nil, 96, 28, Login{})
		if err != nil {
			t.Fatal(err)
		}
		readUntil(t, s, session.ID, "PS ")
		return session.ID
	}
	sample := func(cycles int) {
		runtime.GC()
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		t.Logf("cycles=%d heap=%d KiB goroutines=%d", cycles, mem.HeapAlloc>>10, runtime.NumGoroutine())
	}
	ids := []string{open(), open(), open(), open()}
	sample(0)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	const cycles = 480
	for n := 1; n <= cycles; n++ {
		<-tick.C
		// All four commands are in flight before the first reply is read.
		for i, id := range ids {
			if err := s.Resize(id, 90+n%12, 24+n%7); err != nil {
				t.Fatal(err)
			}
			if err := s.Write(id, fmt.Sprintf("Write-Output (100000 + %d)\r", n*10+i)); err != nil {
				t.Fatal(err)
			}
		}
		for i, id := range ids {
			readUntil(t, s, id, fmt.Sprint(100000+n*10+i))
		}
		if n%10 == 0 {
			s.Close(open())
		}
		if n%60 == 0 {
			sample(n)
		}
	}
	s.Shutdown()
	sample(cycles)
	if len(s.tabs)+len(s.pending) != 0 {
		t.Fatal("sessions still registered after shutdown")
	}
}

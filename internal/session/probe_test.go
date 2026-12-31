package session

import (
	"context"
	"net"
	"testing"

	"github.com/kannafay/termigo/internal/host"
)

func TestProbeHostAndBatch(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = conn.Write([]byte("SSH-2.0-OpenSSH_9.9\r\n"))
			}(c)
		}
	}()
	openPort := ln.Addr().(*net.TCPAddr).Port

	closedLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := closedLn.Addr().(*net.TCPAddr).Port
	_ = closedLn.Close()

	dir := t.TempDir()
	svc := New(host.New(dir), dir)

	okHost := host.Host{ID: "ok", Name: "OK", Address: "127.0.0.1", Port: openPort, User: "root"}
	badHost := host.Host{ID: "bad", Name: "Bad", Address: "127.0.0.1", Port: closedPort, User: "root"}

	single := svc.ProbeHost(context.Background(), okHost)
	if single.LatencyMs < 1 || single.Banner != "SSH-2.0-OpenSSH_9.9" || single.Error != "" {
		t.Fatalf("unexpected ProbeHost result: %+v", single)
	}

	batch := svc.ProbeHosts(context.Background(), []host.Host{okHost, badHost})
	if len(batch) != 2 {
		t.Fatalf("expected 2 results, got %d", len(batch))
	}
	if batch[0].HostID != "ok" || batch[0].LatencyMs < 1 {
		t.Fatalf("unexpected batch[0]: %+v", batch[0])
	}
	if batch[1].HostID != "bad" || batch[1].LatencyMs != -1 || batch[1].Error == "" {
		t.Fatalf("unexpected batch[1]: %+v", batch[1])
	}
}

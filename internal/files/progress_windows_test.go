//go:build integration

package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTransferProgress(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tree", "nested", "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	const size = 2 << 20
	for _, name := range []string{"tree/a", "tree/nested/b"} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
	}

	check := func(req TransferRequest, total int64) {
		t.Helper()
		meter := &Meter{}
		if meter.Snapshot().Ready {
			t.Fatal("ready before scanning")
		}
		var previous int64
		var intermediate bool
		result, err := Transfer(t.Context(), client, req, meter, func() {
			p := meter.Snapshot()
			if p.Ready && (p.Total != total || p.Bytes < previous || p.Bytes > p.Total) {
				t.Errorf("unexpected progress %+v", p)
			}
			if p.Bytes > 0 && p.Bytes < p.Total {
				intermediate = true
			}
			previous = p.Bytes
		})
		if err != nil {
			t.Fatal(err)
		}
		p := meter.Snapshot()
		if !p.Ready || p.Total != total || p.Bytes != total || result.Bytes != total || (total > 0 && !intermediate) {
			t.Fatalf("progress %+v, result %+v, intermediate %v", p, result, intermediate)
		}
	}
	check(TransferRequest{Local: dir, Remote: "/", Name: "tree", Upload: true}, 2*size)
	check(TransferRequest{Local: t.TempDir(), Remote: "/", Name: "tree"}, 2*size)
	check(TransferRequest{Local: t.TempDir(), Remote: "/tree/nested", Name: "empty"}, 0)
}

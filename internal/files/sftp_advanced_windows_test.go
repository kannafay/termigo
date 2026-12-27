//go:build integration

package files

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResumableTransfer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	payload := bytes.Repeat([]byte("0123456789abcdef"), 65536) // 1 MiB
	localFile := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(localFile, payload, 0600); err != nil {
		t.Fatal(err)
	}

	// Upload interrupted by disconnect (non-cancel) preserves .part and resumes.
	client1 := transferClient(t)
	req := TransferRequest{Local: dir, Remote: "/", Name: "big.bin", Upload: true, Resume: true}
	// Pre-create a partial upload matching resumePartName to verify deterministic resume from offset.
	info, err := os.Stat(localFile)
	if err != nil {
		t.Fatal(err)
	}
	partName := resumePartName(req, info)
	pf, err := client1.Create("/" + partName)
	if err != nil {
		t.Fatal(err)
	}
	half := len(payload) / 2
	if _, err := pf.Write(payload[:half]); err != nil {
		t.Fatal(err)
	}
	_ = pf.Close()

	meter := &Meter{}
	res, err := Transfer(t.Context(), client1, req, meter, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if res.Resumed != int64(half) || res.Bytes != int64(len(payload)) {
		t.Fatalf("upload resume: %+v", res)
	}

	// Download resume from pre-existing local partial.
	dst := t.TempDir()
	downReq := TransferRequest{Local: dst, Remote: "/", Name: "big.bin", Upload: false, Resume: true}
	rInfo, err := client1.Lstat("/big.bin")
	if err != nil {
		t.Fatal(err)
	}
	downPart := resumePartName(downReq, rInfo)
	if err := os.WriteFile(filepath.Join(dst, downPart), payload[:half], 0600); err != nil {
		t.Fatal(err)
	}
	downRes, err := Transfer(t.Context(), client1, downReq, &Meter{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if downRes.Resumed != int64(half) || downRes.Bytes != int64(len(payload)) {
		t.Fatalf("download resume: %+v", downRes)
	}
	got, err := os.ReadFile(filepath.Join(dst, "big.bin"))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("resumed download bytes mismatch: len=%d err=%v", len(got), err)
	}

	// Explicit cancellation still deletes the staging .part file.
	dstCancel := t.TempDir()
	cancelReq := TransferRequest{Local: dstCancel, Remote: "/", Name: "big.bin", Upload: false, Resume: true}
	ctx, cancel := context.WithCancel(t.Context())
	ticks := 0
	_, err = Transfer(ctx, client1, cancelReq, &Meter{}, func() {
		ticks++
		if ticks == 3 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancel, got %v", err)
	}
	if entries, err := os.ReadDir(dstCancel); err != nil || len(entries) != 0 {
		t.Fatalf("cancel left partial file: %+v %v", entries, err)
	}
}

func TestCompareLocalAndRemote(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.conf"), []byte("port=80\nhost=localhost\nmode=dev\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rf, err := client.Create("/app.conf")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = rf.Write([]byte("port=80\nhost=0.0.0.0\nmode=prod\n"))
	_ = rf.Close()

	diff, err := Compare(t.Context(), client, dir, "app.conf", "/", "app.conf", func() {})
	if err != nil {
		t.Fatal(err)
	}
	if diff.Identical || diff.Added != 2 || diff.Removed != 2 || !strings.Contains(diff.Patch, "-host=localhost") || !strings.Contains(diff.Patch, "+host=0.0.0.0") {
		t.Fatalf("unexpected diff: %+v", diff)
	}

	if err := os.WriteFile(filepath.Join(dir, "same.txt"), []byte("hello\r\nworld\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	sf, err := client.Create("/same.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sf.Write([]byte("hello\nworld\n"))
	_ = sf.Close()
	same, err := Compare(t.Context(), client, dir, "same.txt", "/", "same.txt", func() {})
	if err != nil || !same.Identical {
		t.Fatalf("expected identical diff: %+v %v", same, err)
	}

	// Trailing-newline-only difference must produce a visible patch and raw RemoteSize.
	if err := os.WriteFile(filepath.Join(dir, "nl.txt"), []byte("line1\nline2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rawRemote := []byte(bom + "line1\r\nline2")
	nf, err := client.Create("/nl.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = nf.Write(rawRemote)
	_ = nf.Close()
	nlDiff, err := Compare(t.Context(), client, dir, "nl.txt", "/", "nl.txt", func() {})
	if err != nil {
		t.Fatal(err)
	}
	if nlDiff.Identical || nlDiff.Added != 1 || nlDiff.Removed != 1 || !strings.Contains(nlDiff.Patch, `\ No newline at end of file`) {
		t.Fatalf("expected trailing-newline patch, got: %+v", nlDiff)
	}
	if nlDiff.RemoteSize != int64(len(rawRemote)) {
		t.Fatalf("RemoteSize = %d, want raw %d", nlDiff.RemoteSize, len(rawRemote))
	}
}

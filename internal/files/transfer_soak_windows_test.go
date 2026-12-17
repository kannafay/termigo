//go:build integration && soak

package files

import (
	"bytes"
	"crypto/sha256"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

func TestLargeRoundTrip(t *testing.T) {
	// The in-memory SFTP server deliberately delays writes by 1 µs per byte.
	client := fileClientWithTimeout(t, withModes(sftp.InMemHandler()), 6*time.Minute)
	req := TransferRequest{Local: t.TempDir(), Remote: "/", Name: "large.bin", Upload: true}
	file, err := os.Create(filepath.Join(req.Local, req.Name))
	if err != nil {
		t.Fatal(err)
	}
	const size = 128 << 20
	want := sha256.New()
	_, err = io.CopyN(io.MultiWriter(file, want), rand.NewChaCha8([32]byte{}), size)
	if closeErr := file.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if result := send(t, client, req); result.Bytes != size {
		t.Fatalf("upload: %+v", result)
	}
	req.Local, req.Upload = t.TempDir(), false
	if result := send(t, client, req); result.Bytes != size {
		t.Fatalf("download: %+v", result)
	}
	download, err := os.Open(filepath.Join(req.Local, req.Name))
	if err != nil {
		t.Fatal(err)
	}
	defer download.Close()
	got := sha256.New()
	if n, err := io.Copy(got, download); err != nil || n != size || !bytes.Equal(got.Sum(nil), want.Sum(nil)) {
		t.Fatalf("round trip: bytes=%d sha256=%x want=%x err=%v", n, got.Sum(nil), want.Sum(nil), err)
	}
	t.Logf("round trip: %d bytes sha256=%x", size, got.Sum(nil))
}

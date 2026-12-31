package files

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadLocalPreview(t *testing.T) {
	dir := t.TempDir()
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	if err := os.WriteFile(filepath.Join(dir, "sample.PNG"), pngBytes, 0600); err != nil {
		t.Fatal(err)
	}
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`)
	if err := os.WriteFile(filepath.Join(dir, "icon.svg"), svgBytes, 0600); err != nil {
		t.Fatal(err)
	}
	pdfBytes := []byte("%PDF-1.7\n%%EOF\n")
	if err := os.WriteFile(filepath.Join(dir, "report.pdf"), pdfBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "clip.mp3"), []byte("ID3\x03\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo.mp4"), []byte("\x00\x00\x00\x18ftypmp42"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.png"), 0700); err != nil {
		t.Fatal(err)
	}

	doc, err := ReadLocalPreview(context.Background(), dir, "sample.PNG")
	if err != nil {
		t.Fatalf("ReadLocalPreview png failed: %v", err)
	}
	if doc.Mime != "image/png" || doc.Kind != "image" || doc.Size != int64(len(pngBytes)) {
		t.Fatalf("unexpected png doc metadata: %+v", doc)
	}
	decoded, err := base64.StdEncoding.DecodeString(doc.DataBase64)
	if err != nil || !bytes.Equal(decoded, pngBytes) {
		t.Fatalf("decoded bytes mismatch: err=%v len=%d", err, len(decoded))
	}

	svgDoc, err := ReadLocalPreview(context.Background(), dir, "icon.svg")
	if err != nil || svgDoc.Mime != "image/svg+xml" || svgDoc.Kind != "image" {
		t.Fatalf("ReadLocalPreview svg failed: %+v, %v", svgDoc, err)
	}
	pdfDoc, err := ReadLocalPreview(context.Background(), dir, "report.pdf")
	if err != nil || pdfDoc.Mime != "application/pdf" || pdfDoc.Kind != "pdf" {
		t.Fatalf("ReadLocalPreview pdf failed: %+v, %v", pdfDoc, err)
	}
	mp3Doc, err := ReadLocalPreview(context.Background(), dir, "clip.mp3")
	if err != nil || mp3Doc.Mime != "audio/mpeg" || mp3Doc.Kind != "audio" {
		t.Fatalf("ReadLocalPreview mp3 failed: %+v, %v", mp3Doc, err)
	}
	mp4Doc, err := ReadLocalPreview(context.Background(), dir, "demo.mp4")
	if err != nil || mp4Doc.Mime != "video/mp4" || mp4Doc.Kind != "video" {
		t.Fatalf("ReadLocalPreview mp4 failed: %+v, %v", mp4Doc, err)
	}

	if _, err := ReadLocalPreview(context.Background(), dir, "notes.txt"); !errors.Is(err, errPreviewUnsupported) {
		t.Fatalf("expected errPreviewUnsupported for .txt, got %v", err)
	}
	if _, err := ReadLocalPreview(context.Background(), dir, "../sample.PNG"); !errors.Is(err, errInvalidName) {
		t.Fatalf("expected errInvalidName for traversal, got %v", err)
	}
	if _, err := ReadLocalPreview(context.Background(), dir, "sub.png"); err == nil {
		t.Fatal("expected error for directory named sub.png")
	}

	oversize := bytes.NewReader(make([]byte, maxImagePreviewSize+1))
	if _, err := readPreviewStream(context.Background(), oversize, maxImagePreviewSize, maxImagePreviewSize, "image/png", "image"); !errors.Is(err, errPreviewTooLarge) {
		t.Fatalf("expected errPreviewTooLarge, got %v", err)
	}
}

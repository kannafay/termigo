package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/webp"
)

func TestVerifyPixelsIncludesTransparentRGB(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	original, err := encode(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, pixel := range []color.NRGBA{{R: 1}, {A: 1}} {
		img.SetNRGBA(0, 0, pixel)
		modified, err := encode(img)
		if err != nil {
			t.Fatal(err)
		}
		if verifyPixels(original, modified) == nil {
			t.Errorf("missed a pixel change to %v", pixel)
		}
	}
}

func TestRejectNonSquareMaster(t *testing.T) {
	raw, err := encode(image.NewNRGBA(image.Rect(0, 0, 3, 2)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := render(raw); err == nil {
		t.Fatal("expected a non-square master to be rejected")
	}
}

func TestWorkspaceIllustration(t *testing.T) {
	data, err := os.ReadFile("../../frontend/src/assets/termigo-workspace.webp")
	if err != nil {
		t.Fatal(err)
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size != (image.Point{X: 512, Y: 425}) {
		t.Fatalf("unexpected workspace illustration size %v", size)
	}
	if _, _, _, alpha := img.At(0, 0).RGBA(); alpha != 0 {
		t.Fatal("expected a transparent workspace background")
	}
}

func TestBrandAssets(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("../..", master))
	if err != nil {
		t.Fatal(err)
	}
	square, err := decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	check := func(data []byte, expected *image.NRGBA) {
		t.Helper()
		img, err := decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds() != expected.Bounds() || !bytes.Equal(img.Pix, expected.Pix) {
			t.Fatalf("unexpected pixels for %d px image", expected.Bounds().Dx())
		}
	}
	data, err := os.ReadFile(filepath.Join("../..", icon))
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if len(data) < 6+19*16 || le.Uint32(data) != 0x10000 || le.Uint16(data[4:]) != 19 {
		t.Fatal("expected a 19-frame ICO")
	}
	offset := 6 + 19*16
	for i, size := range sizes {
		entry := data[6+16*i:]
		if entry[0] != byte(size) || entry[1] != byte(size) || le.Uint16(entry[6:]) != 32 {
			t.Fatalf("invalid %d px directory entry", size)
		}
		end := offset + int(le.Uint32(entry[8:]))
		if int(le.Uint32(entry[12:])) != offset || end > len(data) {
			t.Fatalf("invalid %d px frame bounds", size)
		}
		check(data[offset:end], resize(square, size))
		offset = end
	}
	if offset != len(data) {
		t.Fatal("unexpected data after the ICO frames")
	}
}

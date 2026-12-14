package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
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

func TestBrandAssets(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("../..", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	src, err := decode(read(source))
	if err != nil {
		t.Fatal(err)
	}
	square, err := prepareMaster(src)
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
	check(read(master), square)
	check(read(workbench), resize(square, 512))

	data := read(icon)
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

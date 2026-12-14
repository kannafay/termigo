// Command icons builds Termigo's native and web icons from one square PNG master.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/image/draw"
)

const (
	master        = "build/icons/master/termigo.png"
	icon          = "build/windows/termigo.ico"
	workbench     = "frontend/public/termigo-workspace.png"
	workbenchSize = 512
	optimizer     = "frontend/scripts/optimize-png.mjs"
	stamp         = "bin/tools/icons.sha256"
)

var sizes = []int{256, 128, 96, 84, 80, 72, 64, 60, 56, 48, 42, 40, 36, 32, 30, 28, 24, 20, 16}

func main() {
	force := flag.Bool("force", false, "regenerate even when all icon files are current")
	flag.Parse()
	previous, _ := os.ReadFile(stamp)
	if !*force && len(previous) == sha256.Size && bytes.Equal(previous, fingerprint()) {
		return
	}
	if err := generate(); err != nil {
		log.Fatal(err)
	}
	sum := fingerprint()
	if sum == nil {
		log.Fatal("could not read generated icon assets")
	}
	if err := writeAsset(stamp, sum); err != nil {
		log.Fatal(err)
	}
}

// Ordinary builds can skip the optimizer only when both inputs and outputs match.
func fingerprint() []byte {
	files := []string{master, icon, workbench, "build/icons/main.go", optimizer, "frontend/package-lock.json", "go.mod"}
	h := sha256.New()
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		h.Write(data)
	}
	return h.Sum(nil)
}

func generate() error {
	raw, err := os.ReadFile(master)
	if err != nil {
		return err
	}
	images, err := render(raw)
	if err != nil {
		return err
	}
	compressed, err := optimize(images)
	if err != nil {
		return err
	}
	if err := writeAsset(icon, packICO(compressed)); err != nil {
		return err
	}
	return writeAsset(workbench, compressed[workbenchSize])
}

func render(raw []byte) (map[int][]byte, error) {
	square, err := decode(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", master, err)
	}
	if square.Bounds().Dx() != square.Bounds().Dy() {
		return nil, fmt.Errorf("%s must be square", master)
	}
	frames := make(map[int][]byte, len(sizes)+1)
	for _, size := range append([]int{workbenchSize}, sizes...) {
		frame, err := encode(resize(square, size))
		if err != nil {
			return nil, fmt.Errorf("%d px: %w", size, err)
		}
		frames[size] = frame
	}
	return frames, nil
}

// Match Wails' premultiplied Catmull-Rom resampling for every size, directly from the master.
func resize(src *image.NRGBA, size int) *image.NRGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	straight := image.NewNRGBA(dst.Bounds())
	draw.Draw(straight, straight.Bounds(), dst, image.Point{}, draw.Src)
	return straight
}

func encode(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}

func decode(data []byte) (*image.NRGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.NRGBA); ok {
		return rgba, nil
	}
	dst := image.NewNRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	return dst, nil
}

func optimize(images map[int][]byte) (map[int][]byte, error) {
	input, err := json.Marshal(images)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("node", optimizer)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("optimize PNGs: %w", err)
	}
	var result map[int][]byte
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}
	for size, original := range images {
		if err := verifyPixels(original, result[size]); err != nil {
			return nil, fmt.Errorf("%d px: %w", size, err)
		}
	}
	return result, nil
}

func verifyPixels(before, after []byte) error {
	a, err := decode(before)
	if err != nil {
		return err
	}
	b, err := decode(after)
	if err != nil {
		return err
	}
	// Compare straight RGBA to include the RGB of completely transparent pixels.
	if a.Bounds() != b.Bounds() || !bytes.Equal(a.Pix, b.Pix) {
		return fmt.Errorf("compression changed image dimensions or RGBA values")
	}
	return nil
}

func packICO(frames map[int][]byte) []byte {
	le := binary.LittleEndian
	data := make([]byte, 6+16*len(sizes))
	le.PutUint16(data[2:], 1)
	le.PutUint16(data[4:], uint16(len(sizes)))
	for i, size := range sizes {
		frame := frames[size]
		entry := data[6+16*i:]
		entry[0], entry[1] = byte(size), byte(size) // 0 encodes 256 px in ICO.
		le.PutUint16(entry[4:], 1)
		le.PutUint16(entry[6:], 32)
		le.PutUint32(entry[8:], uint32(len(frame)))
		le.PutUint32(entry[12:], uint32(len(data)))
		data = append(data, frame...)
	}
	return data
}

func writeAsset(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

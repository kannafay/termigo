// Command icons builds Termigo's native and web icons from one RGBA source.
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
	source    = "build/icons/source/termigo.png"
	master    = "build/icons/master/termigo.png"
	icon      = "build/windows/termigo.ico"
	optimizer = "frontend/scripts/optimize-png.mjs"
	stamp     = "bin/tools/icons.sha256"
)

var sizes = []int{256, 128, 96, 84, 80, 72, 64, 60, 56, 48, 42, 40, 36, 32, 30, 28, 24, 20, 16}

func webPath(size int) string {
	return fmt.Sprintf("frontend/public/icons/%d/termigo.png", size)
}

var workbench = webPath(512)

// Only the title bar, tray and favicon need standalone copies of ICO frames.
var assets = []string{source, master, icon, workbench, webPath(56), webPath(64), webPath(84), webPath(128), webPath(256)}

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
	files := []string{"build/icons/main.go", optimizer, "frontend/package-lock.json", "go.mod"}
	h := sha256.New()
	for _, path := range append(files, assets...) {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		h.Write(data)
	}
	return h.Sum(nil)
}

func generate() error {
	raw, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	src, err := decode(raw)
	if err != nil {
		return err
	}
	square, err := prepareMaster(src)
	if err != nil {
		return err
	}
	variants := map[string]*image.NRGBA{master: square, workbench: resize(square, 512)}
	for _, size := range sizes {
		variants[webPath(size)] = resize(square, size)
	}
	images := map[string][]byte{source: raw}
	for name, img := range variants {
		if images[name], err = encode(img); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	compressed, err := optimize(images)
	if err != nil {
		return err
	}
	compressed[icon] = packICO(compressed)
	for _, path := range assets {
		if err := writeAsset(path, compressed[path]); err != nil {
			return err
		}
	}
	return nil
}

func prepareMaster(src *image.NRGBA) (*image.NRGBA, error) {
	img := image.NewNRGBA(src.Bounds())
	copy(img.Pix, src.Pix)
	var subject image.Rectangle
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			i := img.PixOffset(x, y)
			// The source contains isolated alpha=1 specks across the canvas.
			if img.Pix[i+3] <= 1 {
				clear(img.Pix[i : i+4])
				continue
			}
			subject = subject.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	if subject.Empty() {
		return nil, fmt.Errorf("%s has no visible pixels", source)
	}
	// Fit the longer side on a 16 px grid with at least 4 px clear per edge.
	side := (max(subject.Dx(), subject.Dy()) + 8 + 15) / 16 * 16
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	offset := image.Pt((side-subject.Dx())/2, (side-subject.Dy())/2)
	draw.Draw(dst, subject.Sub(subject.Min).Add(offset), img, subject.Min, draw.Src)
	return dst, nil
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

func optimize(images map[string][]byte) (map[string][]byte, error) {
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
	var result map[string][]byte
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, err
	}
	for name, original := range images {
		if err := verifyPixels(original, result[name]); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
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

func packICO(frames map[string][]byte) []byte {
	le := binary.LittleEndian
	data := make([]byte, 6+16*len(sizes))
	le.PutUint16(data[2:], 1)
	le.PutUint16(data[4:], uint16(len(sizes)))
	for i, size := range sizes {
		frame := frames[webPath(size)]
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

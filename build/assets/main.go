// Command assets packs the Vite output without including build timestamps.
package main

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"strings"
)

func main() {
	out, err := os.Create("frontend/dist.zip")
	if err != nil {
		log.Fatal(err)
	}
	archive := zip.NewWriter(out)
	dist := os.DirFS("frontend/dist")
	err = fs.WalkDir(dist, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		src, err := dist.Open(name)
		if err != nil {
			return err
		}
		defer src.Close()
		var dst io.Writer
		if strings.HasSuffix(name, ".woff2") || strings.HasSuffix(name, ".webp") {
			dst, err = archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		} else {
			dst, err = archive.Create(name)
		}
		if err != nil {
			return err
		}
		_, err = io.Copy(dst, src)
		return err
	})
	if err := errors.Join(err, archive.Close(), out.Close()); err != nil {
		log.Fatal(err)
	}
}

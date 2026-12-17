//go:build production

// Package frontend provides the built Vue application for the desktop window.
package frontend

import (
	"archive/zip"
	_ "embed"
	"strings"
)

//go:embed dist.zip
var bundle string

// Wails streams each requested asset from the executable. Lazy editor chunks
// remain compressed until the user opens them, including in portable mode.
var Assets = func() *zip.Reader {
	reader, err := zip.NewReader(strings.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		panic(err)
	}
	return reader
}()

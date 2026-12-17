// Package storage handles local file writes shared by Termigo services.
package storage

import (
	"io"
	"os"
	"path/filepath"
)

// Replace stages the new contents beside path. A failed write, sync or close
// must never publish a partial file, even on removable storage.
func Replace(path, pattern string, write func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := WriteAndClose(f, write); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// WriteAndClose takes ownership of f. Callers that require exclusive creation
// or a directory-scoped handle keep control over opening and publishing it.
func WriteAndClose(f *os.File, write func(io.Writer) error) (err error) {
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	if err := write(f); err != nil {
		return err
	}
	return f.Sync()
}

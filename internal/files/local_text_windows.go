package files

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

var errLocalTextEncoding = errors.New("仅支持 UTF-8 文本，二进制或其他编码的文件请使用本地程序打开")

type localTextSource struct {
	data []byte
	mode fs.FileMode
}

func (s localTextSource) revision() string {
	h := sha256.New()
	fmt.Fprintf(h, "%o:", s.mode.Perm())
	h.Write(s.data)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func readLocalTextSource(ctx context.Context, root *os.Root, name string) (localTextSource, error) {
	if !validName(name) {
		return localTextSource{}, errInvalidName
	}
	if err := ctx.Err(); err != nil {
		return localTextSource{}, err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return localTextSource{}, changeError(err)
	}
	if !info.Mode().IsRegular() {
		return localTextSource{}, errors.New("只能打开普通文件")
	}
	file, err := root.Open(name)
	if err != nil {
		return localTextSource{}, changeError(err)
	}
	defer func() { _ = file.Close() }()
	reader := readerFunc(func(p []byte) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		return file.Read(p)
	})
	if info.Size() > maxTextSize {
		sample, err := io.ReadAll(io.LimitReader(reader, binarySniffSize))
		if err == nil && looksBinary(sample) {
			return localTextSource{}, errLocalTextEncoding
		}
		return localTextSource{}, errTextTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxTextSize+1))
	if err != nil {
		return localTextSource{}, changeError(err)
	}
	if err := ctx.Err(); err != nil {
		return localTextSource{}, err
	}
	if err := validateText(data); err != nil {
		if errors.Is(err, errTextEncoding) {
			return localTextSource{}, errLocalTextEncoding
		}
		return localTextSource{}, err
	}
	if int64(len(data)) != info.Size() {
		return localTextSource{}, errTextConflict
	}
	return localTextSource{data: data, mode: info.Mode()}, nil
}

func ReadLocalText(ctx context.Context, dir, name string) (TextDocument, error) {
	if !isValidLocalDir(dir) || filepath.Clean(dir) != dir {
		return TextDocument{}, errors.New("无效的本地目录")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return TextDocument{}, changeError(err)
	}
	defer func() { _ = root.Close() }()
	src, err := readLocalTextSource(ctx, root, name)
	if err != nil {
		return TextDocument{}, err
	}
	data := string(src.data)
	doc := TextDocument{Revision: src.revision(), BOM: strings.HasPrefix(data, bom), Ending: "LF"}
	data = strings.TrimPrefix(data, bom)
	pairs := strings.Count(data, "\r\n")
	cr, lf := strings.Count(data, "\r")-pairs, strings.Count(data, "\n")-pairs
	switch {
	case pairs > 0 && cr+lf > 0 || cr > 0 && lf > 0:
		doc.Ending = "混合换行"
	case pairs > 0:
		doc.Ending = "CRLF"
	case cr > 0:
		doc.Ending = "CR"
	}
	doc.Text = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n")
	return doc, nil
}

func SaveLocalText(ctx context.Context, edit TextEdit) (string, error) {
	if !isValidLocalDir(edit.Path) || filepath.Clean(edit.Path) != edit.Path {
		return "", errors.New("无效的本地目录")
	}
	root, err := os.OpenRoot(edit.Path)
	if err != nil {
		return "", changeError(err)
	}
	defer func() { _ = root.Close() }()
	src, err := readLocalTextSource(ctx, root, edit.Name)
	if err != nil {
		return "", err
	}
	if src.revision() != edit.Revision {
		return "", errTextConflict
	}
	encoded, err := (textSource{data: src.data}).encode(edit.Text)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Always create the staging file writable (0600) so defer cleanup succeeds
	// if MoveFileEx fails (e.g. when the target file is read-only on Windows).
	tmpName := ".termigo-tmp-" + rand.Text()
	tmp, err := root.OpenFile(tmpName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", changeError(err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = root.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return "", changeError(err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", changeError(err)
	}
	if err := tmp.Close(); err != nil {
		return "", changeError(err)
	}
	// Re-check revision before replacing so concurrent external edits are never clobbered.
	latest, err := readLocalTextSource(ctx, root, edit.Name)
	if err != nil {
		return "", err
	}
	if latest.revision() != edit.Revision {
		return "", errTextConflict
	}
	from, err := windows.UTF16PtrFromString(extendedLocalPath(filepath.Join(root.Name(), tmpName)))
	if err != nil {
		return "", err
	}
	to, err := windows.UTF16PtrFromString(extendedLocalPath(filepath.Join(root.Name(), edit.Name)))
	if err != nil {
		return "", err
	}
	if err := windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return "", changeError(err)
	}
	cleanup = false
	updated := localTextSource{data: encoded, mode: src.mode}
	return updated.revision(), nil
}

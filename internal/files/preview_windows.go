package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

func ReadLocalPreview(ctx context.Context, dir, name string) (PreviewDocument, error) {
	if !isValidLocalDir(dir) || filepath.Clean(dir) != dir {
		return PreviewDocument{}, errors.New("无效的本地目录")
	}
	if !validName(name) {
		return PreviewDocument{}, errInvalidName
	}
	mime, kind, limit, ok := previewMime(name)
	if !ok {
		return PreviewDocument{}, errPreviewUnsupported
	}
	if err := ctx.Err(); err != nil {
		return PreviewDocument{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return PreviewDocument{}, changeError(err)
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(name)
	if err != nil {
		return PreviewDocument{}, changeError(err)
	}
	if !info.Mode().IsRegular() {
		return PreviewDocument{}, errors.New("只能打开普通文件")
	}
	if info.Size() > limit {
		return PreviewDocument{}, errPreviewTooLarge
	}
	file, err := root.Open(name)
	if err != nil {
		return PreviewDocument{}, changeError(err)
	}
	defer func() { _ = file.Close() }()
	reader := readerFunc(func(p []byte) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		return file.Read(p)
	})
	return readPreviewStream(ctx, reader, info.Size(), limit, mime, kind)
}

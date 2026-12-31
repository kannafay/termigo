package files

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"path"
	"strings"

	"github.com/pkg/sftp"
)

const (
	maxImagePreviewSize = 16 << 20
	maxMediaPreviewSize = 32 << 20
)

var (
	errPreviewTooLarge    = errors.New("预览仅支持 16 MiB 以内的图片或 32 MiB 以内的文档与媒体文件")
	errPreviewUnsupported = errors.New("暂不支持预览此文件格式")
)

type PreviewDocument struct {
	DataBase64 string `json:"dataBase64"`
	Mime       string `json:"mime"`
	Size       int64  `json:"size"`
	Kind       string `json:"kind"`
}

func previewMime(name string) (mime, kind string, limit int64, ok bool) {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png", "image", maxImagePreviewSize, true
	case ".jpg", ".jpeg":
		return "image/jpeg", "image", maxImagePreviewSize, true
	case ".gif":
		return "image/gif", "image", maxImagePreviewSize, true
	case ".webp":
		return "image/webp", "image", maxImagePreviewSize, true
	case ".bmp":
		return "image/bmp", "image", maxImagePreviewSize, true
	case ".ico":
		return "image/x-icon", "image", maxImagePreviewSize, true
	case ".avif":
		return "image/avif", "image", maxImagePreviewSize, true
	case ".svg":
		return "image/svg+xml", "image", maxImagePreviewSize, true
	case ".pdf":
		return "application/pdf", "pdf", maxMediaPreviewSize, true
	case ".mp3":
		return "audio/mpeg", "audio", maxMediaPreviewSize, true
	case ".wav":
		return "audio/wav", "audio", maxMediaPreviewSize, true
	case ".ogg":
		return "audio/ogg", "audio", maxMediaPreviewSize, true
	case ".flac":
		return "audio/flac", "audio", maxMediaPreviewSize, true
	case ".m4a":
		return "audio/mp4", "audio", maxMediaPreviewSize, true
	case ".aac":
		return "audio/aac", "audio", maxMediaPreviewSize, true
	case ".opus":
		return "audio/opus", "audio", maxMediaPreviewSize, true
	case ".mp4", ".m4v":
		return "video/mp4", "video", maxMediaPreviewSize, true
	case ".webm":
		return "video/webm", "video", maxMediaPreviewSize, true
	case ".mov":
		return "video/quicktime", "video", maxMediaPreviewSize, true
	default:
		return "", "", 0, false
	}
}

func readPreviewStream(ctx context.Context, r io.Reader, size, limit int64, mime, kind string) (PreviewDocument, error) {
	if size > limit {
		return PreviewDocument{}, errPreviewTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return PreviewDocument{}, changeError(err)
	}
	if err := ctx.Err(); err != nil {
		return PreviewDocument{}, err
	}
	if int64(len(data)) > limit {
		return PreviewDocument{}, errPreviewTooLarge
	}
	return PreviewDocument{
		DataBase64: base64.StdEncoding.EncodeToString(data),
		Mime:       mime,
		Size:       int64(len(data)),
		Kind:       kind,
	}, nil
}

func ReadPreview(ctx context.Context, client *sftp.Client, dir, name string, activity func()) (PreviewDocument, error) {
	d := remoteFolder{client, dir, activity}
	if !d.valid(name) {
		return PreviewDocument{}, errInvalidName
	}
	mime, kind, limit, ok := previewMime(name)
	if !ok {
		return PreviewDocument{}, errPreviewUnsupported
	}
	if err := d.checkPath(ctx); err != nil {
		return PreviewDocument{}, err
	}
	if err := ctx.Err(); err != nil {
		return PreviewDocument{}, err
	}
	info, err := d.stat(name)
	if err != nil {
		return PreviewDocument{}, changeError(err)
	}
	if !info.Mode().IsRegular() {
		return PreviewDocument{}, errors.New("只能打开普通文件")
	}
	if info.Size() > limit {
		return PreviewDocument{}, errPreviewTooLarge
	}
	file, err := d.client.Open(path.Join(d.path, name))
	if err != nil {
		return PreviewDocument{}, changeError(err)
	}
	defer func() { _ = file.Close() }()
	reader := readerFunc(func(p []byte) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if d.activity != nil {
			d.activity()
		}
		return file.Read(p)
	})
	return readPreviewStream(ctx, reader, info.Size(), limit, mime, kind)
}

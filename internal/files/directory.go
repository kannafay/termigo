// Package files describes read-only local and remote directory listings.
package files

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"github.com/pkg/sftp"
)

// Parent is empty at the top of a filesystem.
type Directory struct {
	Path    string  `json:"path"`
	Parent  string  `json:"parent"`
	Entries []Entry `json:"entries"`
}

type Entry struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

func entry(info fs.FileInfo) Entry {
	kind := "other"
	switch {
	case info.IsDir():
		kind = "directory"
	case info.Mode()&fs.ModeSymlink != 0:
		kind = "link"
	case info.Mode().IsRegular():
		kind = "file"
	}
	return Entry{Name: info.Name(), Kind: kind, Size: info.Size(), Modified: info.ModTime().Unix()}
}

// Remote resolves the directory on the server, including symlinks. Avoid an
// extra Stat request for every child. Links are followed only when opened.
func Remote(ctx context.Context, client *sftp.Client, name string) (Directory, error) {
	if name == "" {
		name = "."
	}
	current, err := client.RealPath(name)
	if err != nil {
		return Directory{}, readError(err)
	}
	if !path.IsAbs(current) {
		return Directory{}, errors.New("服务器返回的目录路径无效")
	}
	current = path.Clean(current)
	items, err := client.ReadDirContext(ctx, current)
	if err != nil {
		return Directory{}, readError(err)
	}
	dir := Directory{Path: current, Entries: make([]Entry, 0, len(items))}
	if current != "/" {
		dir.Parent = path.Dir(current)
	}
	for _, item := range items {
		dir.Entries = append(dir.Entries, entry(item))
	}
	return dir, nil
}

func readError(err error) error {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return errors.New("没有权限访问该目录")
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("目录不存在或已移动")
	default:
		return errors.New("无法打开该目录，请检查路径和访问权限")
	}
}

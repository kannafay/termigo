package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

// Change identifies children of one displayed directory. Items are snapshots
// from that listing, so a replaced file cannot turn into a recursive delete.
type Change struct {
	Path        string  `json:"path"`
	Action      string  `json:"action"`
	Name        string  `json:"name"`
	Items       []Entry `json:"items"`
	Permissions string  `json:"permissions,omitempty"`
}

var (
	errChanged     = errors.New("文件列表已变化，请刷新后重试")
	errDuplicate   = errors.New("同名文件或文件夹已存在")
	errInvalidName = errors.New("名称无效，请输入单个文件或文件夹名称")
)

type folder interface {
	valid(string) bool
	stat(string) (fs.FileInfo, error)
	create(string, bool) error
	rename(string, string) error
	remove(context.Context, Entry) error
}

func (c Change) apply(ctx context.Context, dir folder) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch c.Action {
	case "file", "directory":
		if len(c.Items) != 0 {
			return errChanged
		}
	case "rename":
		if len(c.Items) != 1 || c.Name == c.Items[0].Name {
			return errChanged
		}
	case "delete":
		if len(c.Items) == 0 || c.Name != "" {
			return errChanged
		}
	default:
		return errors.New("未知的文件操作")
	}
	if c.Action != "delete" && (strings.TrimSpace(c.Name) == "" || strings.ContainsFunc(c.Name, unicode.IsControl) || !dir.valid(c.Name)) {
		return errInvalidName
	}
	// Check the entire selection before changing anything. In particular,
	// never treat a stale link or regular file as permission to delete a tree.
	seen := make(map[string]bool, len(c.Items))
	for _, item := range c.Items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if seen[item.Name] {
			return errInvalidName
		}
		if _, err := checkItem(dir, item); err != nil {
			return err
		}
		seen[item.Name] = true
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	switch c.Action {
	case "file", "directory":
		return changeError(dir.create(c.Name, c.Action == "directory"))
	case "rename":
		return changeError(dir.rename(c.Items[0].Name, c.Name))
	default:
		for i, item := range c.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			// Earlier items may have taken a long time to delete.
			_, err := checkItem(dir, item)
			if err == nil {
				err = dir.remove(ctx, item)
			}
			if err != nil {
				if i == 0 {
					return fmt.Errorf("删除「%s」失败。%w", item.Name, changeError(err))
				}
				return fmt.Errorf("已删除 %d 项，删除「%s」失败。%w", i, item.Name, changeError(err))
			}
		}
	}
	return nil
}

func checkItem(dir folder, item Entry) (Entry, error) {
	if !dir.valid(item.Name) {
		return Entry{}, errInvalidName
	}
	if item.Kind != "file" && item.Kind != "directory" && item.Kind != "link" {
		return Entry{}, errChanged
	}
	info, err := dir.stat(item.Name)
	if err != nil {
		return Entry{}, changeError(err)
	}
	actual := entry(info)
	if actual.Kind != item.Kind || actual.Modified != item.Modified || (item.Kind == "file" && actual.Size != item.Size) {
		return Entry{}, errChanged
	}
	return actual, nil
}

func changeError(err error) error {
	switch {
	case err == nil, errors.Is(err, errChanged):
		return err
	case errors.Is(err, fs.ErrExist):
		return errDuplicate
	case errors.Is(err, fs.ErrNotExist):
		return errChanged
	case errors.Is(err, fs.ErrPermission):
		return errors.New("没有权限执行此操作")
	case errors.Is(err, context.Canceled):
		return errors.New("操作已取消")
	default:
		return fmt.Errorf("文件操作失败，%w", err)
	}
}

type remoteFolder struct {
	client   *sftp.Client
	path     string
	activity func()
}

func (d remoteFolder) checkPath(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !path.IsAbs(d.path) || path.Clean(d.path) != d.path || strings.ContainsAny(d.path, "\\\x00") {
		return errors.New("无效的远程目录")
	}
	// The listing uses the server's canonical path. Refuse to act on a
	// directory replaced with a symlink since the listing was read.
	real, err := d.client.RealPath(d.path)
	if err != nil {
		return changeError(err)
	}
	if path.Clean(real) != d.path {
		return errChanged
	}
	return nil
}

func ChangeRemote(ctx context.Context, client *sftp.Client, c Change, activity func()) error {
	dir := remoteFolder{client, c.Path, activity}
	if err := dir.checkPath(ctx); err != nil {
		return err
	}
	if c.Action == "permissions" {
		return dir.chmod(ctx, c)
	}
	return c.apply(ctx, dir)
}

func (remoteFolder) valid(name string) bool {
	return name != "" && name != "." && name != ".." && utf8.ValidString(name) && !strings.ContainsAny(name, "/\\\x00")
}

func (d remoteFolder) touch() {
	if d.activity != nil {
		d.activity()
	}
}

func (d remoteFolder) stat(name string) (fs.FileInfo, error) {
	d.touch()
	return d.client.Lstat(path.Join(d.path, name))
}

// SFTP v3 may report a generic failure for duplicate names. Preflight for
// a useful message and still use exclusive creation and non-replacing rename.
func (d remoteFolder) available(name string) error {
	_, err := d.stat(name)
	if err == nil {
		return fs.ErrExist
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (d remoteFolder) create(name string, directory bool) error {
	if err := d.available(name); err != nil {
		return err
	}
	target := path.Join(d.path, name)
	if directory {
		return d.client.Mkdir(target)
	}
	file, err := d.client.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL)
	if err != nil {
		return err
	}
	return file.Close()
}

func (d remoteFolder) rename(old, name string) error {
	if err := d.available(name); err != nil {
		return err
	}
	return d.client.Rename(path.Join(d.path, old), path.Join(d.path, name))
}

func (d remoteFolder) remove(ctx context.Context, item Entry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target := path.Join(d.path, item.Name)
	if item.Kind != "directory" {
		return d.client.Remove(target)
	}
	children, err := d.client.ReadDirContext(ctx, target)
	if err != nil {
		return err
	}
	d.path = target
	for _, child := range children {
		if err := ctx.Err(); err != nil {
			return err
		}
		item, err := checkItem(d, entry(child))
		if err != nil {
			return err
		}
		if err := d.remove(ctx, item); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	d.touch()
	return d.client.RemoveDirectory(target)
}

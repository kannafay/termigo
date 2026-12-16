package files

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pkg/sftp"
	"golang.org/x/sys/windows"
)

// Local and Remote are the selected directories, never full file paths.
// Keep the name separate so a remote entry cannot change the local root.
type TransferRequest struct {
	Local    string `json:"local"`
	Remote   string `json:"remote"`
	Name     string `json:"name"`
	Upload   bool   `json:"upload"`
	Conflict string `json:"conflict,omitempty"`
}

type TransferResult struct {
	Name       string `json:"name"`
	Conflict   bool   `json:"conflict"`
	CanReplace bool   `json:"canReplace"`
}

type transfer struct {
	local    *os.Root
	remote   *sftp.Client
	upload   bool
	activity func()
	created  []stagedEntry
}

type stagedEntry struct {
	name      string
	directory bool
}

func validName(name string) bool {
	// Device names with extensions are treated differently across Windows versions.
	stem, _, _ := strings.Cut(name, ".")
	if stem != "" && !filepath.IsLocal(strings.TrimRight(stem, " ")) {
		return false
	}
	return utf8.ValidString(name) && filepath.IsLocal(name) &&
		!strings.ContainsAny(name, "\\/:\"<>|?*") && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ") &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < 32 })
}

// Transfer stages one selection, including its entire directory tree, beside
// the destination. Only a complete selection is renamed into place.
func Transfer(ctx context.Context, client *sftp.Client, req TransferRequest, activity func()) (TransferResult, error) {
	if !validName(req.Name) || !filepath.IsAbs(req.Local) || len(filepath.VolumeName(req.Local)) != 2 ||
		!path.IsAbs(req.Remote) || strings.ContainsRune(req.Remote, 0) {
		return TransferResult{}, errors.New("无效的传输目录或文件名")
	}
	if err := ctx.Err(); err != nil {
		return TransferResult{}, err
	}
	root, err := os.OpenRoot(filepath.Clean(req.Local))
	if err != nil {
		return TransferResult{}, errors.New("无法打开本地目录")
	}
	defer func() { _ = root.Close() }()
	t := transfer{local: root, remote: client, upload: req.Upload, activity: activity}
	remote := path.Join(req.Remote, req.Name)
	source, err := t.source(req.Name, remote)
	if err != nil {
		return TransferResult{}, err
	}
	result, replace, err := t.destination(ctx, req, source.IsDir())
	if err != nil || result.Conflict {
		return result, err
	}

	tmp := ".termigo-" + rand.Text() + ".part"
	local := req.Name
	if req.Upload {
		remote = path.Join(req.Remote, tmp)
	} else {
		local = tmp
	}
	err = t.copy(ctx, local, remote, source)
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = t.publish(req.Remote, tmp, result.Name, replace)
	}
	if err != nil {
		t.rollback()
		return TransferResult{}, err
	}
	return result, nil
}

func (t *transfer) destination(ctx context.Context, req TransferRequest, directory bool) (TransferResult, fs.FileInfo, error) {
	name := req.Name
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return TransferResult{}, nil, err
		}
		t.activity()
		var target fs.FileInfo
		var err error
		if t.upload {
			target, err = t.remote.Lstat(path.Join(req.Remote, name))
		} else {
			target, err = t.local.Lstat(name)
		}
		if errors.Is(err, fs.ErrNotExist) {
			return TransferResult{Name: name}, nil, nil
		}
		if err != nil {
			return TransferResult{}, nil, fmt.Errorf("无法检查目标文件，%w", err)
		}
		if req.Conflict == "keep" {
			ext := path.Ext(req.Name)
			if directory || ext == req.Name {
				ext = ""
			}
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(req.Name, ext), n, ext)
			continue
		}
		_, posix := t.remote.HasExtension("posix-rename@openssh.com")
		canReplace := !directory && target.Mode().IsRegular() && (!t.upload || posix)
		if req.Conflict == "replace" && canReplace {
			return TransferResult{Name: name}, target, nil
		}
		return TransferResult{Name: name, Conflict: true, CanReplace: canReplace}, nil, nil
	}
}

func (t *transfer) publish(dir, tmp, name string, replace fs.FileInfo) error {
	if t.upload {
		from, to := path.Join(dir, tmp), path.Join(dir, name)
		if replace != nil {
			if err := t.remote.Chmod(from, replace.Mode().Perm()); err != nil {
				return fmt.Errorf("无法保留原文件权限，%w", err)
			}
			return t.remote.PosixRename(from, to)
		}
		return t.remote.Rename(from, to)
	}
	if replace != nil {
		return t.local.Rename(tmp, name)
	}
	// os.Rename replaces existing files on Windows. MoveFile fails if a
	// different process created the destination during the transfer.
	from, err := windows.UTF16PtrFromString(`\\?\` + filepath.Join(t.local.Name(), tmp))
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(`\\?\` + filepath.Join(t.local.Name(), name))
	if err != nil {
		return err
	}
	return windows.MoveFile(from, to)
}

// Remove only entries created by this operation, children first. A dropped
// transport can leave a remote .part, but never requires deleting a target.
func (t *transfer) rollback() {
	for i := len(t.created) - 1; i >= 0; i-- {
		t.activity()
		item := t.created[i]
		if !t.upload {
			_ = t.local.Remove(item.name)
		} else if item.directory {
			_ = t.remote.RemoveDirectory(item.name)
		} else {
			_ = t.remote.Remove(item.name)
		}
	}
}

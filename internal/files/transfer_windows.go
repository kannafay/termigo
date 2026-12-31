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
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"
)

// Local and Remote are the selected directories, never full file paths.
// Keep the name separate so a remote entry cannot change the local root.
type TransferRequest struct {
	Task     string `json:"task,omitempty"`
	Local    string `json:"local"`
	Remote   string `json:"remote"`
	Name     string `json:"name"`
	Upload   bool   `json:"upload"`
	Conflict string `json:"conflict,omitempty"`
	Resume   bool   `json:"resume,omitempty"`
	// Opening an external copy must not accidentally download a directory
	// if the selected file has since been replaced (or vice versa).
	Kind string `json:"kind,omitempty"`
}

type TransferResult struct {
	Bytes      int64  `json:"bytes"`
	Resumed    int64  `json:"resumed,omitempty"`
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
	meter    *Meter
	replace  fs.FileInfo
	digest   [sha256.Size]byte
}

type stagedEntry struct {
	name      string
	directory bool
}

// Transfer stages one selection, including its entire directory tree, beside
// the destination. Only a complete selection is renamed into place.
func Transfer(ctx context.Context, client *sftp.Client, req TransferRequest, meter *Meter, activity func()) (TransferResult, error) {
	if !validName(req.Name) || !isValidLocalDir(req.Local) ||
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
	t := transfer{local: root, remote: client, upload: req.Upload, activity: activity, meter: meter}
	remote := path.Join(req.Remote, req.Name)
	source, err := t.source(req.Name, remote)
	if err != nil {
		return TransferResult{}, err
	}
	if req.Kind != "" {
		if req.Upload || req.Conflict != "keep" || entry(source).Kind != req.Kind {
			return TransferResult{}, errChanged
		}
		// A project tree may have cached a parent which is now a symlink.
		resolved, err := client.RealPath(remote)
		if err != nil || path.Clean(resolved) != remote {
			return TransferResult{}, errChanged
		}
	}
	result, replace, err := t.destination(ctx, req, source.IsDir())
	if err != nil || result.Conflict {
		return result, err
	}
	if replace != nil {
		t.replace = replace
		t.digest, err = t.targetDigest(req.Remote, result.Name)
		if err != nil {
			return TransferResult{}, err
		}
	}

	tree, err := t.scan(ctx, req.Name, remote, source)
	if err != nil {
		return TransferResult{}, fmt.Errorf("无法读取「%s」，%w", req.Name, err)
	}
	meter.total.Store(tree.size)
	meter.ready.Store(true)
	resumable := req.Resume && !source.IsDir() && tree.size > 0
	tmp := ".termigo-" + rand.Text() + ".part"
	if resumable {
		tmp = resumePartName(req, source)
	}
	local := req.Name
	if req.Upload {
		remote = path.Join(req.Remote, tmp)
	} else {
		local = tmp
	}
	var resumed int64
	if resumable {
		resumed, err = t.copyResumableFile(ctx, local, remote, tree.size)
	} else {
		err = t.copy(ctx, local, remote, tree)
	}
	if err == nil {
		err = ctx.Err()
	}
	copied := err == nil
	if err == nil {
		err = t.publish(ctx, req.Remote, tmp, result.Name, tree.size)
	}
	if err != nil {
		// Keep a resumable single-file partial on mid-copy network/transport failure
		// so a retry or reconnect can continue from the written offset. Always remove
		// staging files when 0 bytes were written, on explicit cancellation, source
		// mutation, or publish failure.
		if !resumable || copied || t.meter.bytes.Load() == 0 || errors.Is(err, context.Canceled) || errors.Is(err, errSourceChanged) || errors.Is(err, errSourceSizeChanged) {
			t.rollback()
		}
		return TransferResult{}, err
	}
	result.Bytes = tree.size
	result.Resumed = resumed
	return result, nil
}

func resumePartName(req TransferRequest, source fs.FileInfo) string {
	dir := "down"
	if req.Upload {
		dir = "up"
	}
	h := sha256.New()
	fmt.Fprintf(h, "termigo/resume/1:%s:%s:%s:%s:%d:%d", dir, filepath.Clean(req.Local), path.Clean(req.Remote), req.Name, source.Size(), source.ModTime().Unix())
	return fmt.Sprintf(".termigo-resume-%x.part", h.Sum(nil)[:8])
}

func (t *transfer) touch() {
	if t.activity != nil {
		t.activity()
	}
}

func (t *transfer) destination(ctx context.Context, req TransferRequest, directory bool) (TransferResult, fs.FileInfo, error) {
	name := req.Name
	for n := 1; ; n++ {
		if err := ctx.Err(); err != nil {
			return TransferResult{}, nil, err
		}
		t.touch()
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

// SFTP timestamps can have one-second resolution. Check the contents of
// small targets too, without downloading an entire large file twice.
func (t *transfer) targetDigest(dir, name string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	if t.replace.Size() > maxTextSize {
		return sum, nil
	}
	var f io.ReadCloser
	var err error
	if t.upload {
		f, err = t.remote.Open(path.Join(dir, name))
	} else {
		f, err = t.local.Open(name)
	}
	if err != nil {
		return sum, changeError(err)
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, t.replace.Size()+1))
	if err != nil || n != t.replace.Size() {
		return sum, errChanged
	}
	h.Sum(sum[:0])
	return sum, nil
}

func (t *transfer) verifyTarget(dir, tmp, name string, size int64) error {
	old := t.replace
	var current fs.FileInfo
	var err error
	if t.upload {
		original, ok := old.Sys().(*sftp.FileStat)
		if !ok || original.Mode == 0 {
			return errors.New("无法读取原文件权限")
		}
		if err := verifyReplacement(t.remote, path.Join(dir, tmp), size, original); err != nil {
			return err
		}
		current, err = t.remote.Lstat(path.Join(dir, name))
		if err != nil {
			return changeError(err)
		}
		stat, ok := current.Sys().(*sftp.FileStat)
		if !ok || stat.UID != original.UID || stat.GID != original.GID {
			return errChanged
		}
	} else {
		current, err = t.local.Lstat(name)
		if err != nil {
			return changeError(err)
		}
		if !os.SameFile(old, current) {
			return errChanged
		}
	}
	if current.Mode() != old.Mode() || current.Size() != old.Size() || !current.ModTime().Equal(old.ModTime()) {
		return errChanged
	}
	sum, err := t.targetDigest(dir, name)
	if err != nil || sum != t.digest {
		return errChanged
	}
	return nil
}

func (t *transfer) publish(ctx context.Context, dir, tmp, name string, size int64) error {
	if t.replace != nil {
		if err := t.verifyTarget(dir, tmp, name, size); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if t.upload {
		from, to := path.Join(dir, tmp), path.Join(dir, name)
		if t.replace != nil {
			return t.remote.PosixRename(from, to)
		}
		return t.remote.Rename(from, to)
	}
	if t.replace != nil {
		return t.local.Rename(tmp, name)
	}
	return moveLocal(t.local, tmp, name)
}

// Remove only entries created by this operation, children first. A dropped
// transport can leave a remote .part, but never requires deleting a target.
func (t *transfer) rollback() {
	for i := len(t.created) - 1; i >= 0; i-- {
		t.touch()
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

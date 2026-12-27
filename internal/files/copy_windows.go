package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

var (
	errSourceChanged     = errors.New("源文件已变化，请刷新后重试")
	errSourceSizeChanged = errors.New("源文件大小已变化，请刷新后重试")
)

func (t *transfer) source(local, remote string) (fs.FileInfo, error) {
	t.activity()
	var info fs.FileInfo
	var err error
	if t.upload {
		info, err = t.local.Lstat(local)
	} else {
		info, err = t.remote.Lstat(remote)
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取源文件，%w", err)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("不支持传输链接或特殊文件「%s」", info.Name())
	}
	return info, nil
}

func (t *transfer) copy(ctx context.Context, local, remote string, node sourceTree) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// The source may have changed since the preflight scan.
	info, err := t.source(local, remote)
	if err != nil {
		return err
	}
	if info.IsDir() != node.directory || (!node.directory && info.Size() != node.size) {
		return errSourceChanged
	}
	if !node.directory {
		if err := t.copyFile(ctx, local, remote, node.size); err != nil {
			return fmt.Errorf("传输「%s」失败，%w", node.name, err)
		}
		return nil
	}
	target := local
	if t.upload {
		target = remote
		err = t.remote.Mkdir(remote)
	} else {
		err = t.local.Mkdir(local, 0700)
	}
	if err != nil {
		return fmt.Errorf("无法复制目录「%s」，%w", node.name, err)
	}
	t.created = append(t.created, stagedEntry{target, true})
	for _, child := range node.children {
		if err := t.copy(ctx, filepath.Join(local, child.name), path.Join(remote, child.name), child); err != nil {
			return err
		}
	}
	return nil
}

// Keep pkg/sftp's pipelined reads and writes. Only a bounded number of
// packets is in flight and the WebView never sees the file contents.
func (t *transfer) copyFile(ctx context.Context, local, remote string, size int64) error {
	const create = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	var n int64
	var err, closeErr error
	if t.upload {
		src, e := t.local.Open(local)
		if e != nil {
			return e
		}
		defer func() { _ = src.Close() }()
		dst, e := t.remote.OpenFile(remote, create)
		if e != nil {
			return e
		}
		t.created = append(t.created, stagedEntry{remote, false})
		if t.replace != nil {
			if err := restrictReplacement(t.remote, remote); err != nil {
				_ = dst.Close()
				return err
			}
		}
		n, err = dst.ReadFromWithConcurrency(readerFunc(func(p []byte) (int, error) {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			t.activity()
			count, e := src.Read(p)
			t.meter.bytes.Add(int64(count))
			return count, e
		}), 16)
		closeErr = dst.Close()
	} else {
		src, e := t.remote.Open(remote)
		if e != nil {
			return e
		}
		defer func() { _ = src.Close() }()
		dst, e := t.local.OpenFile(local, create, 0600)
		if e != nil {
			return e
		}
		t.created = append(t.created, stagedEntry{local, false})
		n, err = src.WriteTo(writerFunc(func(p []byte) (int, error) {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			t.activity()
			count, e := dst.Write(p)
			t.meter.bytes.Add(int64(count))
			return count, e
		}))
		closeErr = dst.Close()
	}
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	if n != size {
		return errSourceSizeChanged
	}
	return nil
}

// copyResumableFile checks for a matching partial staging file and resumes
// copying from its written offset when valid. Resumable uploads write
// sequentially so an abrupt disconnect never leaves sparse holes before the
// remote file's reported size.
func (t *transfer) copyResumableFile(ctx context.Context, local, remote string, size int64) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	info, err := t.source(local, remote)
	if err != nil {
		return 0, err
	}
	if info.IsDir() || info.Size() != size {
		return 0, errSourceChanged
	}

	var offset int64
	if t.upload {
		if existing, e := t.remote.Lstat(remote); e == nil {
			if existing.Mode().IsRegular() && existing.Size() > 0 && existing.Size() <= size {
				offset = existing.Size()
			} else {
				_ = t.remote.Remove(remote)
			}
		}
	} else {
		if existing, e := t.local.Lstat(local); e == nil {
			if existing.Mode().IsRegular() && existing.Size() > 0 && existing.Size() <= size {
				offset = existing.Size()
			} else {
				_ = t.local.Remove(local)
			}
		}
	}

	// Resumable downloads at offset 0 can use copyFile because sftp.File.WriteTo
	// writes sequentially to the local file. Resumable uploads must NOT use
	// ReadFromWithConcurrency, whose out-of-order writes can create sparse holes
	// on disconnect and corrupt subsequent resumes.
	if offset == 0 && !t.upload {
		if err := t.copyFile(ctx, local, remote, size); err != nil {
			return 0, fmt.Errorf("传输「%s」失败，%w", path.Base(remote), err)
		}
		return 0, nil
	}

	if offset > 0 {
		t.meter.bytes.Store(offset)
		if t.upload {
			t.created = append(t.created, stagedEntry{remote, false})
		} else {
			t.created = append(t.created, stagedEntry{local, false})
		}
		if offset == size {
			if t.upload && t.replace != nil {
				if err := restrictReplacement(t.remote, remote); err != nil {
					return offset, err
				}
			}
			return offset, nil
		}
	}

	const bufSize = 256 << 10
	buf := make([]byte, bufSize)
	var written int64
	var copyErr, closeErr error
	if t.upload {
		src, e := t.local.Open(local)
		if e != nil {
			return offset, e
		}
		defer func() { _ = src.Close() }()
		if offset > 0 {
			if _, e := src.Seek(offset, io.SeekStart); e != nil {
				return offset, e
			}
		}
		flags := os.O_WRONLY
		if offset == 0 {
			flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
		}
		dst, e := t.remote.OpenFile(remote, flags)
		if e != nil {
			return offset, e
		}
		if offset == 0 {
			t.created = append(t.created, stagedEntry{remote, false})
		}
		if t.replace != nil {
			if err := restrictReplacement(t.remote, remote); err != nil {
				_ = dst.Close()
				return offset, err
			}
		}
		if offset > 0 {
			if _, e := dst.Seek(offset, io.SeekStart); e != nil {
				_ = dst.Close()
				return offset, e
			}
		}
		written, copyErr = io.CopyBuffer(dst, readerFunc(func(p []byte) (int, error) {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			t.activity()
			count, e := src.Read(p)
			t.meter.bytes.Add(int64(count))
			return count, e
		}), buf)
		closeErr = dst.Close()
	} else {
		src, e := t.remote.Open(remote)
		if e != nil {
			return offset, e
		}
		defer func() { _ = src.Close() }()
		if _, e := src.Seek(offset, io.SeekStart); e != nil {
			return offset, e
		}
		dst, e := t.local.OpenFile(local, os.O_WRONLY, 0600)
		if e != nil {
			return offset, e
		}
		if _, e := dst.Seek(offset, io.SeekStart); e != nil {
			_ = dst.Close()
			return offset, e
		}
		written, copyErr = io.CopyBuffer(writerFunc(func(p []byte) (int, error) {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			t.activity()
			count, e := dst.Write(p)
			t.meter.bytes.Add(int64(count))
			return count, e
		}), src, buf)
		closeErr = dst.Close()
	}
	if copyErr != nil || closeErr != nil {
		return offset, errors.Join(copyErr, closeErr)
	}
	if offset+written != size {
		return offset, errSourceSizeChanged
	}
	return offset, nil
}

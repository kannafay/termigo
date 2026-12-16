package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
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
		return errors.New("源文件已变化，请刷新后重试")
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
		return errors.New("源文件大小已变化，请刷新后重试")
	}
	return nil
}

type readerFunc func([]byte) (int, error)

func (read readerFunc) Read(p []byte) (int, error) { return read(p) }

type writerFunc func([]byte) (int, error)

func (write writerFunc) Write(p []byte) (int, error) { return write(p) }

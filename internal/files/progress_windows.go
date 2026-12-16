package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"sync/atomic"
)

// A Meter belongs to exactly one transfer attempt. A zero-length transfer
// is distinct from a directory whose total has not yet been calculated.
type Meter struct {
	total atomic.Int64
	bytes atomic.Int64
	ready atomic.Bool
}

type Progress struct {
	Total int64 `json:"total"`
	Bytes int64 `json:"bytes"`
	Ready bool  `json:"ready"`
}

func (m *Meter) Snapshot() Progress {
	if !m.ready.Load() {
		return Progress{}
	}
	return Progress{Total: m.total.Load(), Bytes: m.bytes.Load(), Ready: true}
}

type sourceTree struct {
	name      string
	size      int64
	directory bool
	children  []sourceTree
}

// Enumerate each directory once. Keep names and lengths, never file contents.
func (t *transfer) scan(ctx context.Context, local, remote string, info fs.FileInfo) (sourceTree, error) {
	if err := ctx.Err(); err != nil {
		return sourceTree{}, err
	}
	node := sourceTree{name: info.Name(), directory: info.IsDir()}
	if !node.directory {
		if !info.Mode().IsRegular() || info.Size() < 0 {
			return node, fmt.Errorf("不支持传输链接或特殊文件「%s」", info.Name())
		}
		node.size = info.Size()
		return node, nil
	}
	t.activity()
	var entries []fs.FileInfo
	if t.upload {
		items, err := fs.ReadDir(t.local.FS(), filepath.ToSlash(local))
		if err != nil {
			return node, err
		}
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return node, err
			}
			child, err := item.Info()
			if err != nil {
				return node, err
			}
			entries = append(entries, child)
		}
	} else {
		items, err := t.remote.ReadDirContext(ctx, remote)
		if err != nil {
			return node, err
		}
		entries = items
	}
	node.children = make([]sourceTree, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !validName(name) {
			return node, fmt.Errorf("Windows 不支持文件名「%s」", name)
		}
		if entry.IsDir() {
			current, err := t.source(filepath.Join(local, name), path.Join(remote, name))
			if err != nil {
				return node, err
			}
			if !current.IsDir() {
				return node, errChanged
			}
		}
		child, err := t.scan(ctx, filepath.Join(local, name), path.Join(remote, name), entry)
		if err != nil {
			return node, err
		}
		if child.size > math.MaxInt64-node.size {
			return node, errors.New("目录大小超出支持范围")
		}
		node.size += child.size
		node.children = append(node.children, child)
	}
	return node, nil
}

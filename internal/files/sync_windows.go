package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pkg/sftp"
)

const (
	DiffLocalOnly   = "localOnly"
	DiffRemoteOnly  = "remoteOnly"
	DiffLocalNewer  = "localNewer"
	DiffRemoteNewer = "remoteNewer"
	DiffDifferent   = "different"
	DiffSame        = "same"
)

type DirectoryDiffItem struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Status        string `json:"status"`
	LocalSize     int64  `json:"localSize,omitempty"`
	RemoteSize    int64  `json:"remoteSize,omitempty"`
	LocalModTime  int64  `json:"localModTime,omitempty"`
	RemoteModTime int64  `json:"remoteModTime,omitempty"`
}

type DirectoryDiff struct {
	LocalPath  string              `json:"localPath"`
	RemotePath string              `json:"remotePath"`
	Items      []DirectoryDiffItem `json:"items"`
	LocalOnly  int                 `json:"localOnly"`
	RemoteOnly int                 `json:"remoteOnly"`
	Modified   int                 `json:"modified"`
	Same       int                 `json:"same"`
}

type dirSnapshotEntry struct {
	name    string
	kind    string
	size    int64
	modTime int64
}

func isInternalStagingFile(name string) bool {
	return strings.HasPrefix(name, ".termigo-") && strings.HasSuffix(name, ".part")
}

func buildDirectoryDiff(localPath, remotePath string, localEntries, remoteEntries []dirSnapshotEntry) DirectoryDiff {
	localMap := make(map[string]dirSnapshotEntry, len(localEntries))
	for _, e := range localEntries {
		if !isInternalStagingFile(e.name) {
			localMap[e.name] = e
		}
	}
	remoteMap := make(map[string]dirSnapshotEntry, len(remoteEntries))
	for _, e := range remoteEntries {
		if !isInternalStagingFile(e.name) {
			remoteMap[e.name] = e
		}
	}

	seen := make(map[string]bool, len(localMap)+len(remoteMap))
	items := make([]DirectoryDiffItem, 0, len(localMap)+len(remoteMap))
	var out DirectoryDiff
	out.LocalPath = localPath
	out.RemotePath = remotePath

	classify := func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		l, hasL := localMap[name]
		r, hasR := remoteMap[name]
		switch {
		case hasL && !hasR:
			out.LocalOnly++
			items = append(items, DirectoryDiffItem{
				Name:         name,
				Kind:         l.kind,
				Status:       DiffLocalOnly,
				LocalSize:    l.size,
				LocalModTime: l.modTime,
			})
		case !hasL && hasR:
			out.RemoteOnly++
			items = append(items, DirectoryDiffItem{
				Name:          name,
				Kind:          r.kind,
				Status:        DiffRemoteOnly,
				RemoteSize:    r.size,
				RemoteModTime: r.modTime,
			})
		default:
			status := DiffSame
			kind := l.kind
			if l.kind != r.kind {
				status = DiffDifferent
				out.Modified++
			} else if l.kind == "file" {
				// Allow 2s SFTP timestamp granularity tolerance when file sizes match.
				delta := l.modTime - r.modTime
				if l.size == r.size && delta >= -2 && delta <= 2 {
					status = DiffSame
					out.Same++
				} else if delta > 2 {
					status = DiffLocalNewer
					out.Modified++
				} else if delta < -2 {
					status = DiffRemoteNewer
					out.Modified++
				} else {
					status = DiffDifferent
					out.Modified++
				}
			} else {
				out.Same++
			}
			items = append(items, DirectoryDiffItem{
				Name:          name,
				Kind:          kind,
				Status:        status,
				LocalSize:     l.size,
				RemoteSize:    r.size,
				LocalModTime:  l.modTime,
				RemoteModTime: r.modTime,
			})
		}
	}

	for name := range localMap {
		classify(name)
	}
	for name := range remoteMap {
		classify(name)
	}

	rank := func(status string) int {
		switch status {
		case DiffLocalOnly, DiffRemoteOnly, DiffLocalNewer, DiffRemoteNewer, DiffDifferent:
			return 0
		default:
			return 1
		}
	}
	slices.SortFunc(items, func(a, b DirectoryDiffItem) int {
		if ra, rb := rank(a.Status), rank(b.Status); ra != rb {
			return ra - rb
		}
		if a.Kind != b.Kind {
			if a.Kind == "directory" {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	out.Items = items
	return out
}

func snapshotFromFileInfo(info fs.FileInfo) (dirSnapshotEntry, bool) {
	mode := info.Mode()
	if mode&fs.ModeSymlink != 0 {
		return dirSnapshotEntry{}, false
	}
	if mode.IsDir() {
		return dirSnapshotEntry{
			name:    info.Name(),
			kind:    "directory",
			modTime: info.ModTime().Unix(),
		}, true
	}
	if mode.IsRegular() {
		return dirSnapshotEntry{
			name:    info.Name(),
			kind:    "file",
			size:    info.Size(),
			modTime: info.ModTime().Unix(),
		}, true
	}
	return dirSnapshotEntry{}, false
}

// CompareDirectories compares the top-level regular files and folders of a
// local directory against a remote SFTP directory for one-way sync preview.
func CompareDirectories(
	ctx context.Context,
	client *sftp.Client,
	localDir, remoteDir string,
	activity func(),
) (DirectoryDiff, error) {
	if !isValidLocalDir(localDir) || !path.IsAbs(remoteDir) || strings.ContainsRune(remoteDir, 0) {
		return DirectoryDiff{}, errors.New("无效的对比目录")
	}
	if err := ctx.Err(); err != nil {
		return DirectoryDiff{}, err
	}
	cleanLocal := filepath.Clean(localDir)
	localRaw, err := os.ReadDir(cleanLocal)
	if err != nil {
		return DirectoryDiff{}, errors.New("无法读取本地目录")
	}
	localEntries := make([]dirSnapshotEntry, 0, len(localRaw))
	for _, de := range localRaw {
		info, err := de.Info()
		if err != nil {
			continue
		}
		if snap, ok := snapshotFromFileInfo(info); ok {
			localEntries = append(localEntries, snap)
		}
	}
	if err := ctx.Err(); err != nil {
		return DirectoryDiff{}, err
	}
	if activity != nil {
		activity()
	}
	cleanRemote := path.Clean(remoteDir)
	remoteRaw, err := client.ReadDir(cleanRemote)
	if err != nil {
		return DirectoryDiff{}, changeError(err)
	}
	if err := ctx.Err(); err != nil {
		return DirectoryDiff{}, err
	}
	remoteEntries := make([]dirSnapshotEntry, 0, len(remoteRaw))
	for _, info := range remoteRaw {
		if snap, ok := snapshotFromFileInfo(info); ok {
			remoteEntries = append(remoteEntries, snap)
		}
	}
	return buildDirectoryDiff(cleanLocal, cleanRemote, localEntries, remoteEntries), nil
}

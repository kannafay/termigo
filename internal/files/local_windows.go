package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const computer = "此电脑"

// Local starts at the user's home. The parent of any drive root lists drives
// without probing removable media or waiting for network volumes to respond.
func Local(ctx context.Context, name string) (Directory, error) {
	if err := ctx.Err(); err != nil {
		return Directory{}, err
	}
	if name == computer {
		return drives()
	}
	if name == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Directory{}, errors.New("无法定位本地主目录")
		}
		name = home
	}

	if !filepath.IsAbs(name) || len(filepath.VolumeName(name)) != 2 {
		return Directory{}, errors.New("请输入以盘符开头的本地目录")
	}
	current := filepath.Clean(name)
	items, err := os.ReadDir(current)
	if err != nil {
		return Directory{}, readError(err)
	}
	dir := Directory{Path: current, Parent: filepath.Dir(current), Entries: make([]Entry, 0, len(items))}
	if dir.Parent == current {
		dir.Parent = computer
	}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return Directory{}, err
		}
		info, err := item.Info()
		if err != nil {
			// A concurrent rename or restricted child must not hide the rest.
			dir.Entries = append(dir.Entries, Entry{Name: item.Name(), Kind: "other"})
			continue
		}
		dir.Entries = append(dir.Entries, entry(info))
	}
	return dir, nil
}

func drives() (Directory, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return Directory{}, errors.New("无法读取本地磁盘列表")
	}
	dir := Directory{Path: computer, Entries: []Entry{}}
	for letter := 'A'; letter <= 'Z'; letter++ {
		if mask&(1<<(letter-'A')) != 0 {
			dir.Entries = append(dir.Entries, Entry{Name: string(letter) + `:\`, Kind: "drive"})
		}
	}
	return dir, nil
}

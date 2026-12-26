package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

const (
	computer = "此电脑"
	desktop  = "桌面"
)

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

type localFolder struct{ root *os.Root }

func isWSLShareVolume(vol string) bool {
	lower := strings.ToLower(vol)
	var rest string
	switch {
	case strings.HasPrefix(lower, `\\wsl.localhost\`):
		rest = vol[len(`\\wsl.localhost\`):]
	case strings.HasPrefix(lower, `\\wsl$\`):
		rest = vol[len(`\\wsl$\`):]
	default:
		return false
	}
	return rest != "" && validName(rest)
}

func isValidLocalDir(p string) bool {
	if p == "" || !filepath.IsAbs(p) || strings.ContainsFunc(p, func(r rune) bool { return r < 32 }) {
		return false
	}
	vol := filepath.VolumeName(p)
	if len(vol) == 2 && vol[1] == ':' {
		return true
	}
	return isWSLShareVolume(vol)
}

func extendedLocalPath(full string) string {
	if strings.HasPrefix(full, `\\`) {
		return `\\?\UNC\` + strings.TrimPrefix(full, `\\`)
	}
	return `\\?\` + full
}

func ChangeLocal(ctx context.Context, c Change) error {
	if !isValidLocalDir(c.Path) || filepath.Clean(c.Path) != c.Path {
		return errors.New("无效的本地目录")
	}
	root, err := os.OpenRoot(c.Path)
	if err != nil {
		return changeError(err)
	}
	defer func() { _ = root.Close() }()
	return c.apply(ctx, localFolder{root})
}

func (localFolder) valid(name string) bool { return validName(name) }

func (d localFolder) stat(name string) (fs.FileInfo, error) { return d.root.Lstat(name) }

func (d localFolder) create(name string, directory bool) error {
	if directory {
		return d.root.Mkdir(name, 0700)
	}
	file, err := d.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return file.Close()
}

func (d localFolder) remove(_ context.Context, item Entry) error {
	if item.Kind == "directory" {
		return d.root.RemoveAll(item.Name)
	}
	return d.root.Remove(item.Name)
}

func (d localFolder) rename(old, name string) error {
	return moveLocal(d.root, old, name)
}

func moveLocal(root *os.Root, old, name string) error {
	// os.Rename replaces existing files on Windows. MoveFile fails if a
	// different process created the destination in the meantime.
	from, err := windows.UTF16PtrFromString(extendedLocalPath(filepath.Join(root.Name(), old)))
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(extendedLocalPath(filepath.Join(root.Name(), name)))
	if err != nil {
		return err
	}
	return windows.MoveFile(from, to)
}

// Local starts at the user's home. The parent of any drive root lists drives
// without probing removable media or waiting for network volumes to respond.
func Local(ctx context.Context, name string) (Directory, error) {
	if err := ctx.Err(); err != nil {
		return Directory{}, err
	}
	if name == computer {
		return drives()
	}
	if name == desktop {
		dir, err := desktopDir()
		if err != nil {
			return Directory{}, err
		}
		name = dir
	}
	if name == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Directory{}, errors.New("无法定位本地主目录")
		}
		name = home
	}

	if !isValidLocalDir(name) {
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

func desktopDir() (string, error) {
	if path, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0); err == nil && path != "" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("无法定位本地桌面目录")
	}
	return filepath.Join(home, "Desktop"), nil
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

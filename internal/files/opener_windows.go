package files

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

// Program is selected in a native dialog. The WebView can re-use the selection
// for this run but cannot supply an executable path or command-line arguments.
type Program struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type Opener struct {
	pick   func(english bool) (string, error)
	system func(string) (bool, error)
	start  func(string, string) error
	reveal func(string, string) error
	mu     sync.Mutex
	last   Program
	info   os.FileInfo
}

func NewOpener(pick func(bool) (string, error), system func(string) (bool, error)) *Opener {
	return &Opener{pick: pick, system: system, start: startProgram, reveal: revealInExplorer}
}

func startProgram(exe, target string) error {
	// Use one absolute path argument. Never interpret a file name as a shell
	// command or use a downloaded folder as the working directory.
	cmd := exec.Command(exe, target)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func revealInExplorer(exe, target string) error {
	// Windows Explorer requires `/select,"<path>"` without a space after the comma
	// and without outer quotes around the `/select,` switch.
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: fmt.Sprintf(`"%s" /select,"%s"`, exe, target),
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func drivePath(path string) bool {
	return filepath.IsAbs(path) && len(filepath.VolumeName(path)) == 2 && filepath.Clean(path) == path
}

func (o *Opener) PickProgram(english bool) (Program, error) {
	file, err := o.pick(english)
	if err != nil {
		return Program{}, errors.New("无法打开程序选择窗口")
	}
	if file == "" {
		return Program{}, nil
	}
	if !drivePath(file) || !strings.EqualFold(filepath.Ext(file), ".exe") || !validName(filepath.Base(file)) {
		return Program{}, errors.New("请选择本机的 .exe 程序")
	}
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return Program{}, errors.New("请选择本机的 .exe 程序")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.last = Program{ID: rand.Text(), Path: file}
	o.info = info
	return o.last, nil
}

func (o *Opener) program(id string, target os.FileInfo) (string, error) {
	if id == "explorer" && target.IsDir() {
		dir, err := windows.GetWindowsDirectory()
		return filepath.Join(dir, "explorer.exe"), err
	}
	if id == "notepad" && target.Mode().IsRegular() {
		dir, err := windows.GetSystemDirectory()
		return filepath.Join(dir, "notepad.exe"), err
	}
	o.mu.Lock()
	last, info := o.last, o.info
	o.mu.Unlock()
	if id == "" || id != last.ID {
		return "", errors.New("请重新选择打开程序")
	}
	now, err := os.Lstat(last.Path)
	if err != nil || !os.SameFile(info, now) || !now.Mode().IsRegular() ||
		info.Size() != now.Size() || !info.ModTime().Equal(now.ModTime()) || os.SameFile(target, now) {
		return "", errors.New("打开程序已更改或不可用，请重新选择")
	}
	return last.Path, nil
}

// Open accepts a single local item. Remote content must first be published by
// a completed download. A false result without an error means user cancellation.
func (o *Opener) Open(dir, name, kind, program string) (bool, error) {
	if !isValidLocalDir(dir) || filepath.Clean(dir) != dir || !validName(name) || (kind != "file" && kind != "directory") {
		return false, errors.New("无效的本地目录或文件名")
	}
	target := filepath.Join(dir, name)
	info, err := os.Lstat(target)
	if err != nil || (kind == "file" && !info.Mode().IsRegular()) || (kind == "directory" && !info.IsDir()) {
		return false, errors.New("文件或目录已更改，请刷新后重试")
	}
	if program == "windows" && kind == "file" {
		return o.system(target)
	}
	exe, err := o.program(program, info)
	if err != nil {
		return false, err
	}
	if err := o.start(exe, target); err != nil {
		return false, errors.New("无法启动所选程序，请选择其他程序")
	}
	return true, nil
}

// OpenFolder opens a local directory in Windows File Explorer, or reveals a
// file selected inside its parent directory when name points to a non-directory.
func (o *Opener) OpenFolder(dir, name string) error {
	if !isValidLocalDir(dir) || filepath.Clean(dir) != dir || strings.ContainsRune(dir, '"') {
		return errors.New("无效的本地目录")
	}
	winDir, err := windows.GetWindowsDirectory()
	if err != nil {
		return errors.New("无法定位 Windows 系统目录")
	}
	exe := filepath.Join(winDir, "explorer.exe")
	if name == "" {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return errors.New("目录不存在或已移动")
		}
		if err := o.start(exe, dir); err != nil {
			return errors.New("无法打开文件资源管理器")
		}
		return nil
	}
	if !validName(name) {
		return errors.New("无效的本地目录或文件名")
	}
	target := filepath.Join(dir, name)
	info, err := os.Lstat(target)
	if err != nil {
		return errors.New("文件或目录已更改，请刷新后重试")
	}
	if info.IsDir() {
		if err := o.start(exe, target); err != nil {
			return errors.New("无法打开文件资源管理器")
		}
		return nil
	}
	if err := o.reveal(exe, target); err != nil {
		return errors.New("无法打开文件资源管理器")
	}
	return nil
}

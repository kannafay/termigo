package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// A binary-only update keeps the NSIS uninstaller. Only update its version
// when this process really belongs to that per-user installation.
func syncInstalledVersion(exe, version string) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\Termigo`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	dir, _, err := key.GetStringValue("InstallLocation")
	if err != nil || !strings.EqualFold(filepath.Join(dir, "Termigo.exe"), exe) {
		return
	}
	if current, _, err := key.GetStringValue("DisplayVersion"); err == nil && current != version {
		_ = key.SetStringValue("DisplayVersion", version)
	}
}

const restartParent = "TERMIGO_RESTART_PARENT"

// An update can hand off portable mode without any command-line flags.
// Rebuild the launch flags from the active profile on every tray restart.
func restartArgs(portable bool, positional []string) []string {
	var args []string
	if portable {
		args = append(args, "--portable")
	}
	if len(positional) > 0 {
		args = append(args, "--")
		args = append(args, positional...)
	}
	return args
}

// Start before quitting so a launch failure leaves the current sessions intact.
func startReplacement(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), restartParent+"="+strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Windows can keep the profile's single-instance mutex until the old process exits.
func waitForPreviousInstance() error {
	parent := os.Getenv(restartParent)
	if parent == "" {
		return nil
	}
	os.Unsetenv(restartParent)
	pid := os.Getppid()
	if parent != strconv.Itoa(pid) {
		return nil
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil // The previous instance has already exited.
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	status, err := windows.WaitForSingleObject(process, 15000)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("等待进程 %d 退出超时", pid)
	}
	return nil
}

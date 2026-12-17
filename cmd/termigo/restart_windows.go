package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"

	"golang.org/x/sys/windows"
)

const restartParent = "TERMIGO_RESTART_PARENT"

// An update can hand off portable mode without any command-line flags.
// Rebuild the launch flags from the active profile on every tray restart.
func restartArgs(portable bool, positional []string) []string {
	args := []string{"--portable=" + strconv.FormatBool(portable)}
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

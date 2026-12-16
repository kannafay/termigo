package session

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var updateProcThreadAttribute = windows.NewLazySystemDLL("kernel32.dll").NewProc("UpdateProcThreadAttribute")

// go-pty v0.2.3 leaves CreateProcess's process handle open when it calls
// os.FindProcess. Keep its console and pipes, but own both launch handles here.
func startConsoleProcess(console uintptr, program string, args []string) (*os.Process, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir, err := windows.UTF16PtrFromString(home)
	if err != nil {
		return nil, err
	}
	app, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{program}, args...)))
	if err != nil {
		return nil, err
	}

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	// ConPTY takes the handle value itself in the pointer slot. Pass it as
	// a uintptr to keep the Windows handle out of the Go pointer list.
	ok, _, err := updateProcThreadAttribute.Call(
		uintptr(unsafe.Pointer(attrs.List())), 0, windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
		console, unsafe.Sizeof(console), 0, 0,
	)
	if ok == 0 {
		return nil, os.NewSyscallError("UpdateProcThreadAttribute", err)
	}
	var info windows.StartupInfoEx
	info.Cb = uint32(unsafe.Sizeof(info))
	// Let ConPTY supply the standard streams, even when Termigo itself is redirected.
	info.Flags = windows.STARTF_USESTDHANDLES
	info.ProcThreadAttributeList = attrs.List()
	var child windows.ProcessInformation
	const flags = windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT
	if err := windows.CreateProcess(app, line, nil, nil, false, flags, nil, dir, &info.StartupInfo, &child); err != nil {
		return nil, os.NewSyscallError("CreateProcess", err)
	}
	defer windows.CloseHandle(child.Thread)
	defer windows.CloseHandle(child.Process)

	// FindProcess opens its own handle, shared safely by Wait and Kill.
	process, err := os.FindProcess(int(child.ProcessId))
	if err != nil {
		killErr := windows.TerminateProcess(child.Process, 1)
		return nil, errors.Join(err, os.NewSyscallError("TerminateProcess", killErr))
	}
	return process, nil
}

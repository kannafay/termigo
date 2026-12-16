package crash

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"syscall"

	"golang.org/x/sys/windows"
)

// File locations, not the panic value, function arguments, paths or memory addresses.
// Match both runtime/debug.Stack and Wails' "at file:line" format.
var location = regexp.MustCompile(`(?m)^\t(?:at )?(?:[^\r\n]*[/\\])?([a-zA-Z0-9_.-]+\.go:[0-9]+)(?: \+0x[0-9a-f]+)?\r?$`)

func goFrames(stack []byte) []string {
	var frames []string
	for _, match := range location.FindAllSubmatch(stack, maxFrames) {
		if frame.Match(match[1]) {
			frames = append(frames, string(match[1]))
		}
	}
	return frames
}

func Wails(s *Service, stack string) {
	s.record("go", "Wails", goFrames([]byte(stack)))
}

func Startup(s *Service) {
	s.record("go", "Startup", nil)
}

// A crashing runtime cannot run a cleanup goroutine. An isolated pipe reader
// survives the process long enough to filter the traceback before any disk I/O.
func Monitor(s *Service, input io.Reader) {
	raw, _ := io.ReadAll(io.LimitReader(input, 512<<10))
	_, _ = io.Copy(io.Discard, input)
	if len(raw) == 0 {
		return
	}
	kind := "Panic"
	if bytes.HasPrefix(raw, []byte("fatal error:")) {
		kind = "Fatal"
	}
	// Ignore even frame-looking text in an arbitrary multiline panic value.
	start := bytes.Index(raw, []byte("\ngoroutine "))
	if start < 0 {
		raw = nil
	} else {
		raw = raw[start:]
	}
	s.record("go", kind, goFrames(raw))
}

// Watch starts a hidden reader with no WebView, user sessions or network.
// On normal exit the pipe closes empty and the reader writes nothing.
func Watch(exe string, portable bool) error {
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	defer writer.Close()
	cmd := exec.Command(exe, "--crash-monitor")
	if portable {
		cmd.Args = append(cmd.Args, "--portable")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Stdin = reader
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return debug.SetCrashOutput(writer, debug.CrashOptions{})
}

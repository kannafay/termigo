package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kannafay/termigo/internal/host"
)

func TestAnsiStripperAcrossChunks(t *testing.T) {
	var s ansiStripper
	chunks := []string{
		"\x1b[32mhello\x1b",
		"[0m \x1b]0;Window Title\x07world\r\n",
		"\x1b(Bline\t2\x1b]11;rgb:0000/0000/0000\x1b",
		"\\ ok\x07\x00!\n",
	}
	var out strings.Builder
	for _, chunk := range chunks {
		out.Write(s.Filter([]byte(chunk)))
	}
	want := "hello world\nline\t2 ok!\n"
	if out.String() != want {
		t.Fatalf("filtered = %q, want %q", out.String(), want)
	}
}

func TestValidateLogPathAndDefaultName(t *testing.T) {
	profile := t.TempDir()
	outDir := t.TempDir()

	name := defaultLogName(`prod:api/01*<>`, time.Date(2026, 12, 24, 11, 22, 33, 0, time.UTC))
	if name != "prod-api-01-20261224-112233.log" {
		t.Fatalf("defaultLogName = %q", name)
	}
	if _, err := validateLogPath(profile, filepath.Join(profile, "session.log")); err == nil {
		t.Fatal("allowed saving log inside profile directory")
	}
	if _, err := validateLogPath(profile, filepath.Join(outDir, "session.exe")); err == nil {
		t.Fatal("allowed non-log extension")
	}
	existing := filepath.Join(outDir, "taken.log")
	if err := os.WriteFile(existing, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := validateLogPath(profile, filepath.Join(outDir, "taken")); err == nil {
		t.Fatal("appended .log silently over existing file")
	}
	got, err := validateLogPath(profile, filepath.Join(outDir, "fresh"))
	if err != nil || got != filepath.Join(outDir, "fresh.log") {
		t.Fatalf("fresh log path = %q, err=%v", got, err)
	}
}

func TestSessionStartStopAndExportLog(t *testing.T) {
	profile := t.TempDir()
	outDir := t.TempDir()
	svc := New(host.New(profile), profile)
	t.Cleanup(svc.Shutdown)

	livePath := filepath.Join(outDir, "live.log")
	exportPath := filepath.Join(outDir, "export.txt")
	var nextPick string
	svc.SetLogPicker(func(string, bool) (string, error) { return nextPick, nil })

	opened, err := svc.Open(t.Context(), nil, 90, 24, Login{Shell: "cmd"})
	if err != nil {
		t.Fatal(err)
	}
	nextPick = livePath
	gotPath, err := svc.StartLog(opened.ID, "CMD", false)
	if err != nil || gotPath != livePath {
		t.Fatalf("StartLog = %q, %v", gotPath, err)
	}
	if err := svc.Write(opened.ID, "echo LOG_MARKER_42\r"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, svc, opened.ID, "LOG_MARKER_42")
	if err := svc.StopLog(opened.ID); err != nil {
		t.Fatal(err)
	}
	svc.Close(opened.ID)

	raw, err := os.ReadFile(livePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "LOG_MARKER_42") || !strings.Contains(text, "session log ended") {
		t.Fatalf("live log missing expected content:\n%s", text)
	}

	nextPick = exportPath
	exported, err := svc.ExportLog("CMD", "line 1\nline 2\n", true)
	if err != nil || exported != exportPath {
		t.Fatalf("ExportLog = %q, %v", exported, err)
	}
	rawExport, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawExport) != "line 1\nline 2\n" {
		t.Fatalf("exported content = %q", string(rawExport))
	}
}

func TestAttachLoggerRejectsExitedTerminal(t *testing.T) {
	t.Parallel()
	closed := make(chan struct{})
	close(closed)
	term := &terminal{cancel: make(chan struct{}), done: closed, exited: true}
	logPath := filepath.Join(t.TempDir(), "exited.log")
	logger, err := newSessionLogger(logPath, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = logger.close() }()

	if term.attachLogger(logger) {
		t.Fatal("expected attachLogger to reject exited terminal")
	}
	if term.logger != nil {
		t.Fatal("exited terminal retained attached logger")
	}
}

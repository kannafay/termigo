package crash

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if dir := os.Getenv("TERMIGO_CRASH_TEST"); dir != "" {
		if len(os.Args) > 1 && os.Args[1] == "--crash-monitor" {
			Monitor(New(dir, "0.1.0"), os.Stdin)
			return
		}
		exe, err := os.Executable()
		if err != nil || Watch(exe, true) != nil {
			os.Exit(3)
		}
		go func() { panic("secret user@server password!") }()
		select {}
	}
	os.Exit(m.Run())
}

func TestUnhandledPanic(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = append(os.Environ(), "TERMIGO_CRASH_TEST="+dir)
	if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != 2 {
		t.Fatalf("expected runtime panic, got %v", err)
	}
	s := New(dir, "dev")
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		entries, err := s.List()
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 1 {
			entry := entries[0]
			if entry.Kind != "Panic" || entry.Version != "0.1.0" || !strings.Contains(strings.Join(entry.Frames, ","), "service_test.go:") {
				t.Fatalf("missing trace: %#v", entry)
			}
			checkSanitized(t, dir)
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("child crash log missing")
}

func checkSanitized(t *testing.T, dir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filename))
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"password", "secret", "user@server", dir, "goroutine", "0x"} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("sensitive content in log: %s", forbidden)
		}
	}
}

func TestLegacyLogValidation(t *testing.T) {
	dir := t.TempDir()
	service := New(dir, "dev")
	raw := `[
		{"at":1,"version":"0.1.0","source":"go","kind":"Startup"},
		{"at":2,"version":"dev","source":"vue","kind":"Error","frames":["C:/secret/path.vue:5"]},
		{"at":3,"version":"dev","source":"go","kind":"password"},
		{"at":4,"version":"user@server","source":"go","kind":"Wails"},
		{"at":5,"version":"dev","source":"script","kind":"TypeError","frames":["App.vue:3:6"]}
	]`
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	service.Report("go", "Fatal", nil)
	if entries, err := service.List(); err != nil || len(entries) != 2 || entries[0].Kind != "Startup" || entries[1].Kind != "TypeError" {
		t.Fatal(entries, err)
	}
	service.Report("script", "Error", nil)
	checkSanitized(t, dir)
	if entries, err := service.List(); err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
}

func TestEmptyExitAndPrivateFrames(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, "dev")
	Monitor(s, strings.NewReader(""))
	s.Report("invalid", "Error", nil)
	s.Report("script", "secret", nil)
	s.Report("vue", "TypeError", []string{"C:/secret/main.js:2"})
	if entries, err := s.List(); err != nil || len(entries) > 0 {
		t.Fatal(entries, err)
	}
	Wails(s, "secret.password(argument)\n\tat C:/secret/host.go:12\n")
	s.Report("vue", "TypeError", []string{"App.vue:21:5"})
	s.Report("promise", "Error", nil)
	Monitor(s, strings.NewReader("fatal error: secret\n\ngoroutine 1 [running]:\nf(password)\n\t/secret/main.go:42 +0xab\n"))
	list, err := s.List()
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	if list[0].Kind != "Fatal" || !slices.Equal(list[0].Frames, []string{"main.go:42"}) ||
		list[1].Kind != "TypeError" || !slices.Equal(list[2].Frames, []string{"host.go:12"}) {
		t.Fatal(list)
	}
	checkSanitized(t, dir)
}

func TestRotateAndClear(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hosts.json")
	if err := os.WriteFile(path, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(dir, "dev")
	Startup(s)
	for range maxReports {
		Wails(s, "")
	}
	list, err := s.List()
	if err != nil || len(list) != maxReports || list[len(list)-1].Kind != "Wails" {
		t.Fatal(list, err)
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "hosts.json" {
		t.Fatal(files, err)
	}
}

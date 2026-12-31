package session

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kannafay/termigo/internal/host"
)

func TestDetectAndResolveLocalShells(t *testing.T) {
	files := map[string]bool{
		`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`: true,
		`C:\Program Files\PowerShell\7\pwsh.exe`:                    true,
		`C:\Program Files\Git\bin\bash.exe`:                         true,
		`C:\Windows\System32\wsl.exe`:                               true,
		`C:\Windows\System32\cmd.exe`:                               true,
	}
	env := shellEnv{
		getenv: func(key string) string {
			switch key {
			case "SystemRoot":
				return `C:\Windows`
			case "ProgramFiles":
				return `C:\Program Files`
			default:
				return ""
			}
		},
		lookPath: func(string) (string, error) { return "", errors.New("not found") },
		isFile:   func(path string) bool { return files[filepath.Clean(path)] },
		gitPaths: func() []string { return nil },
		wslDistros: func() (string, []string) {
			return "Debian", []string{"Ubuntu", "docker-desktop", "Debian", "docker-desktop-data", "ubuntu"}
		},
	}

	specs := detectLocalShells(env)
	gotIDs := make([]string, len(specs))
	for i, s := range specs {
		gotIDs[i] = s.ID
	}
	wantIDs := []string{"powershell", "pwsh", "gitbash", "wsl", "wsl:Debian", "wsl:Ubuntu", "cmd"}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("detected shells = %v, want %v", gotIDs, wantIDs)
	}
	if specs[3].Name != "WSL" || !slices.Equal(specs[3].args, []string{"-d", "Debian", "--cd", "~"}) {
		t.Fatalf("default wsl spec = %+v", specs[3])
	}
	if specs[5].Name != "WSL · Ubuntu" || !slices.Equal(specs[5].args, []string{"-d", "Ubuntu", "--cd", "~"}) {
		t.Fatalf("ubuntu wsl spec = %+v", specs[5])
	}

	prog, args, err := resolveLocalShell(env, "gitbash")
	if err != nil || prog != `C:\Program Files\Git\bin\bash.exe` || !slices.Equal(args, []string{"--login", "-i"}) {
		t.Fatalf("gitbash resolve = %q %v %v", prog, args, err)
	}
	if _, _, err := resolveLocalShell(env, `C:\Windows\System32\calc.exe`); err == nil {
		t.Fatal("arbitrary executable path was accepted as shell ID")
	}

	// Single distro collapses to "wsl" while still accepting saved "wsl:<distro>".
	env.wslDistros = func() (string, []string) { return "docker-desktop", []string{"docker-desktop", "Ubuntu"} }
	specs = detectLocalShells(env)
	if specs[3].ID != "wsl" || specs[3].Name != "WSL · Ubuntu" {
		t.Fatalf("single wsl spec = %+v", specs[3])
	}
	prog, args, err = resolveLocalShell(env, "wsl:Ubuntu")
	if err != nil || prog != `C:\Windows\System32\wsl.exe` || !slices.Equal(args, []string{"-d", "Ubuntu", "--cd", "~"}) {
		t.Fatalf("single distro fallback = %q %v %v", prog, args, err)
	}

	// Built-in shells resolve directly without scanning PATH or unrelated registries.
	fastEnv := shellEnv{
		getenv:   env.getenv,
		isFile:   env.isFile,
		lookPath: func(name string) (string, error) { t.Fatalf("unexpected LookPath(%q)", name); return "", nil },
		gitPaths: func() []string { t.Fatal("unexpected gitPaths scan"); return nil },
		wslDistros: func() (string, []string) {
			t.Fatal("unexpected wslDistros scan")
			return "", nil
		},
	}
	if p, a, err := resolveLocalShell(fastEnv, "powershell"); err != nil || p != `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe` || !slices.Equal(a, []string{"-NoLogo", "-NoProfile"}) {
		t.Fatalf("powershell fast path = %q %v %v", p, a, err)
	}
	if p, a, err := resolveLocalShell(fastEnv, "cmd"); err != nil || p != `C:\Windows\System32\cmd.exe` || len(a) != 0 {
		t.Fatalf("cmd fast path = %q %v %v", p, a, err)
	}
}

func TestLocalCmdTerminal(t *testing.T) {
	dir := t.TempDir()
	svc := New(host.New(dir), dir)
	t.Cleanup(svc.Shutdown)

	shells := svc.LocalShells()
	if len(shells) < 2 {
		t.Fatalf("expected at least PowerShell and CMD, got %+v", shells)
	}
	opened, err := svc.Open(t.Context(), nil, 90, 24, Login{Shell: "cmd"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Write(opened.ID, "echo TERMIGO_CMD_OK\r"); err != nil {
		t.Fatal(err)
	}
	readUntil(t, svc, opened.ID, "TERMIGO_CMD_OK")
	svc.Close(opened.ID)
}

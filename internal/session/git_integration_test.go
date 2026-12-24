//go:build integration

package session

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the exact POSIX script and stdin protocol in a throwaway repository.
// Never inherit the caller's Git repository, credentials or signing settings.
func TestGitProject(t *testing.T) {
	t.Parallel()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git not installed")
	}
	shell := "sh"
	if runtime.GOOS == "windows" {
		shell = filepath.Join(filepath.Dir(git), "..", "bin", "sh.exe")
		if _, err := os.Stat(shell); err != nil {
			t.Skip("Git for Windows shell not found")
		}
	}
	dir := filepath.Join(t.TempDir(), "项目 ' $(echo test)")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	env := []string{}
	for _, line := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(line), "GIT_") {
			env = append(env, line)
		}
	}
	env = append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(dir, "absent"))
	run := func(script, input string) (string, error) {
		cmd := exec.CommandContext(
			t.Context(),
			shell,
			"-c",
			script,
		)
		cmd.Dir = dir
		cmd.Env = env
		cmd.Stdin = strings.NewReader(input)
		data, err := cmd.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Log(err, string(exit.Stderr))
		}
		return string(data), err
	}
	must := func(script string) string {
		t.Helper()
		out, err := run(script, "")
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	repo := gitRepo{root: must("pwd -P"), run: func(script, input string) (string, error) {
		return run(gitSetup+script+"\n'", input)
	}}
	if _, err := repo.status(); err == nil {
		t.Fatal("not a repository")
	}
	must("git init -q -b main && git config user.name Termigo && git config user.email test@example.test")
	status := func() GitStatus {
		t.Helper()
		s, err := repo.status()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if clean := status(); clean.Branch != "main" || len(clean.Files) > 0 {
		t.Fatal(clean)
	}
	const name = "-foo [ab] ' $(echo 文).txt"
	file := filepath.Join(dir, name)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	apply := func(action string, staged bool) string {
		t.Helper()
		out, err := repo.action(GitRequest{Version: status().Version, Action: action, Path: name, Staged: staged})
		if err != nil {
			t.Fatal(action, err)
		}
		return out
	}
	if patch := apply("diff", false); !strings.Contains(patch, "+first") {
		t.Fatal(patch)
	}
	apply("stage", false)
	apply("unstage", true)
	if first := status(); len(first.Files) != 1 || first.Files[0].Worktree != "?" {
		t.Fatal(first)
	}
	apply("stage", false)
	write("unstaged")
	if patch := apply("diff", true); !strings.Contains(patch, "+first") {
		t.Fatal(patch)
	}
	if patch := apply("diff", false); !strings.Contains(patch, "+unstaged") {
		t.Fatal(patch)
	}
	const message = "说明 ' $HOME $(echo literal)\n\n第二行"
	request := GitRequest{Action: "commit", Version: status().Version, Message: message}
	if _, err := repo.action(request); err != nil {
		t.Fatal(err)
	}
	if got := must("git log -1 --format=%B"); got != message {
		t.Fatal(got)
	}
	if got := status(); len(got.Files) != 1 || got.Files[0].Worktree != "M" {
		t.Fatal(got)
	}
	apply("stage", false)
	request.Version = status().Version
	write("another")
	apply("stage", false)
	if _, err := repo.action(request); !errors.Is(err, errGitChanged) {
		t.Fatal("stale commit was not rejected", err)
	}
	apply("unstage", true)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	apply("stage", false)
	if got := status(); len(got.Files) != 1 || got.Files[0].Index != "D" {
		t.Fatal(got)
	}
	apply("unstage", true)
	// Discard restores the deleted tracked file and deletes an untracked file.
	apply("discard", false)
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("discard did not restore tracked file: %v", err)
	}
	scratch := filepath.Join(dir, "scratch.tmp")
	if err := os.WriteFile(scratch, []byte("temp"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.action(GitRequest{Version: status().Version, Action: "discard", Path: "scratch.tmp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(scratch); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discard did not remove untracked file: %v", err)
	}

	// Branch create/switch, commit log, commit show, and fetch/push/pull against a local bare remote.
	if _, err := repo.action(GitRequest{Version: status().Version, Action: "checkout", Branch: "feat/test", CreateBranch: true}); err != nil {
		t.Fatal(err)
	}
	branches, err := repo.branches()
	if err != nil || len(branches) < 2 {
		t.Fatalf("branches: %+v %v", branches, err)
	}
	commits, err := repo.log(20)
	if err != nil || len(commits) != 1 {
		t.Fatalf("log: %+v %v", commits, err)
	}
	showPatch, err := repo.action(GitRequest{Action: "show", Ref: commits[0].Hash})
	if err != nil || !strings.Contains(showPatch, "+first") {
		t.Fatalf("show: %q %v", showPatch, err)
	}
	remoteDir := filepath.Join(t.TempDir(), "origin.git")
	must("git init --bare -q " + `"` + filepath.ToSlash(remoteDir) + `"`)
	must("git remote add origin " + `"` + filepath.ToSlash(remoteDir) + `"`)
	if _, err := repo.action(GitRequest{Version: status().Version, Action: "push"}); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	if _, err := repo.action(GitRequest{Version: status().Version, Action: "fetch"}); err != nil {
		t.Fatalf("fetch failed: %v", err)
	}
	if _, err := repo.action(GitRequest{Version: status().Version, Action: "pull"}); err != nil {
		t.Fatalf("pull failed: %v", err)
	}
	if _, err := repo.action(GitRequest{Version: status().Version, Action: "checkout", Branch: "main"}); err != nil {
		t.Fatalf("checkout main failed: %v", err)
	}
	if got := status(); got.Branch != "main" {
		t.Fatalf("expected main branch, got %q", got.Branch)
	}
}

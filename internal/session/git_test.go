package session

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const gitHeader = "# branch.oid abc123\x00# branch.head main\x00"

func TestParseGitStatus(t *testing.T) {
	t.Parallel()
	const raw = gitHeader + "# branch.upstream origin/main\x00# branch.ab +4 -2\x00" +
		"1 MM N... 100644 100644 100644 aaa bbb lib/ 文件.go\x00" +
		"1 .D N... 100644 100644 000000 aaa aaa removed\x00" +
		"?  leading space\x00u UU N... 1 2 3 4 a b c conflict file\x00"
	status, err := parseGitStatus(raw)
	if err != nil {
		t.Fatal(err)
	}
	if status.Branch != "main" || status.Head != "abc123" {
		t.Fatal(status)
	}
	if status.Upstream != "origin/main" || status.Ahead != 4 || status.Behind != 2 {
		t.Fatal(status)
	}
	want := []GitFile{
		{Path: "lib/ 文件.go", Index: "M", Worktree: "M"},
		{Path: "removed", Worktree: "D"},
		{Path: " leading space", Worktree: "?"},
		{Path: "conflict file", Index: "U", Worktree: "U", Conflict: true},
	}
	if !slices.Equal(status.Files, want) {
		t.Fatal(status.Files)
	}
	updated, err := parseGitStatus(strings.ReplaceAll(raw, "bbb", "ccc"))
	if err != nil || updated.Version == status.Version {
		t.Fatal("index version did not change")
	}
}

func TestParseGitFile(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, raw string }{
		{name: "missing header", raw: "? name\x00"},
		{name: "cut off", raw: gitHeader + "? name"},
		{name: "short XY", raw: gitHeader + "1 M N... 1 2 3 a b file\x00"},
		{name: "unknown", raw: gitHeader + "2 R. name\x00"},
		{name: "empty", raw: gitHeader + "? \x00"},
		{name: "absolute", raw: gitHeader + "? /tmp/other\x00"},
		{name: "traversal", raw: gitHeader + "? dir/../../other\x00"},
		{name: "extra input", raw: gitHeader + "? file\nother\x00"},
		{name: "non utf8", raw: gitHeader + "? \xff\x00"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseGitStatus(tt.raw); !errors.Is(err, errGitFormat) {
				t.Fatal(err)
			}
		})
	}
}

func TestGitActionsRejectInvalidTargets(t *testing.T) {
	t.Parallel()
	const raw = gitHeader + "? new\x001 M. N... 1 2 3 4 5 staged\x00"
	repo := gitRepo{root: "/work", run: func(script, input string) (string, error) {
		if !strings.HasPrefix(script, "git_cmd status ") {
			t.Fatal("unexpected write", script)
		}
		return raw, nil
	}}
	status, err := repo.status()
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range []GitRequest{
		{Action: "stage", Path: "."},
		{Action: "unstage", Staged: true, Path: "new"},
		{Action: "diff", Staged: true, Path: "new"},
		{Action: "stage", Path: "staged"},
		{Action: "commit", Message: "  "},
		{Action: "push", Path: "new"},
	} {
		req.Version = status.Version
		if _, err := repo.action(req); err == nil {
			t.Errorf("accepted %#v", req)
		}
	}
	status.Files = append(status.Files, GitFile{Path: "unmerged", Conflict: true})
	if _, err := repo.commit(status, "not ready"); err == nil {
		t.Fatal("committed a conflict")
	}
}

func TestGitNestedRepo(t *testing.T) {
	t.Parallel()
	status, err := parseGitStatus(gitHeader + "? inner/\x00? regular.txt\x00")
	if err != nil || len(status.Files) != 2 {
		t.Fatal(status, err)
	}
	if _, err := status.Files[0].command(GitRequest{Action: "stage"}); err == nil {
		t.Fatal("nested repository was staged")
	}
}

func TestGitBoundedOutput(t *testing.T) {
	t.Parallel()
	w := gitOutput{limit: 3}
	for _, part := range []string{"ab", "cd", "e"} {
		if n, err := w.Write([]byte(part)); err != nil || n != len(part) {
			t.Fatal(n, err)
		}
	}
	if !w.overflow || w.String() != "abc" {
		t.Fatal("cap not enforced")
	}
}

func TestGitSessionScope(t *testing.T) {
	t.Parallel()
	s := New(nil, t.TempDir())
	s.tabs["busy"] = &fileSession{cancel: func() {}}
	if _, err := s.GitStatus(t.Context(), "busy", "/workspace"); err == nil {
		t.Fatal("ignored active file operation")
	}
	if _, err := s.GitStatus(t.Context(), "missing", "/workspace"); err == nil {
		t.Fatal("accepted closed session")
	}
	if _, err := s.GitStatus(t.Context(), "busy", "/project/.."); err == nil {
		t.Fatal("accepted invalid project")
	}
}

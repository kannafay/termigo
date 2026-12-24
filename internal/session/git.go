package session

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type GitStatus struct {
	Branch   string    `json:"branch"`
	Head     string    `json:"head"`
	Upstream string    `json:"upstream"`
	Ahead    int       `json:"ahead"`
	Behind   int       `json:"behind"`
	Version  string    `json:"version"`
	Files    []GitFile `json:"files"`
}

type GitFile struct {
	Path     string `json:"path"`
	Index    string `json:"index"`
	Worktree string `json:"worktree"`
	Conflict bool   `json:"conflict"`
}

type GitBranch struct {
	Name     string `json:"name"`
	Current  bool   `json:"current,omitempty"`
	Remote   bool   `json:"remote,omitempty"`
	Upstream string `json:"upstream,omitempty"`
}

type GitCommit struct {
	Hash    string `json:"hash"`
	Short   string `json:"short"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
	Refs    string `json:"refs,omitempty"`
}

type GitRequest struct {
	Root         string `json:"root"`
	Action       string `json:"action"`
	Version      string `json:"version"`
	Path         string `json:"path"`
	Staged       bool   `json:"staged"`
	Message      string `json:"message"`
	Branch       string `json:"branch,omitempty"`
	CreateBranch bool   `json:"createBranch,omitempty"`
	Remote       bool   `json:"remote,omitempty"`
	Ref          string `json:"ref,omitempty"`
}

type gitRepo struct {
	root string
	run  func(script, input string) (string, error)
}

var (
	errGitFormat  = errors.New("无法解析 Git 状态，请检查仓库及文件名编码")
	errGitChanged = errors.New("仓库状态已变化，请刷新后重试")
)

func validGitPath(name string) bool {
	local := !path.IsAbs(name) && path.Clean(name) == name
	escapes := name == ".." || strings.HasPrefix(name, "../")
	if !local || escapes {
		return false
	}
	return name != "." && !strings.ContainsAny(name, "\x00\r\n")
}

func validBranchName(name string) bool {
	if name == "" || len(name) > 200 || !utf8.ValidString(name) {
		return false
	}
	if strings.HasPrefix(name, "-") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") ||
		strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock") ||
		strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{") ||
		name == "@" || strings.ContainsAny(name, " \t\r\n\\~^:?*[") {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func validCommitHash(ref string) bool {
	if len(ref) < 7 || len(ref) > 40 {
		return false
	}
	for i := range len(ref) {
		c := ref[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

// Porcelain v2 includes HEAD and the index object IDs, even when a new staged
// version has the same name and status as the one the user reviewed.
func parseGitStatus(raw string) (GitStatus, error) {
	digest := sha256.Sum256([]byte(raw))
	status := GitStatus{Version: hex.EncodeToString(digest[:]), Files: []GitFile{}}
	if !utf8.ValidString(raw) || !strings.HasSuffix(raw, "\x00") {
		return GitStatus{}, errGitFormat
	}
	for record := range strings.SplitSeq(strings.TrimSuffix(raw, "\x00"), "\x00") {
		if header, ok := strings.CutPrefix(record, "# "); ok {
			key, value, _ := strings.Cut(header, " ")
			switch key {
			case "branch.head":
				status.Branch = value
			case "branch.oid":
				status.Head = value
			case "branch.upstream":
				status.Upstream = value
			case "branch.ab":
				ahead, behind, _ := strings.Cut(value, " ")
				status.Ahead, _ = strconv.Atoi(strings.TrimPrefix(ahead, "+"))
				status.Behind, _ = strconv.Atoi(strings.TrimPrefix(behind, "-"))
			}
			continue
		}
		file, err := parseGitFile(record)
		if err != nil {
			return GitStatus{}, err
		}
		status.Files = append(status.Files, file)
	}
	if status.Branch == "" || status.Head == "" {
		return GitStatus{}, errGitFormat
	}
	return status, nil
}

func parseGitFile(record string) (GitFile, error) {
	var file GitFile
	switch {
	case strings.HasPrefix(record, "? "):
		file.Path = record[2:]
		file.Worktree = "?"
	case strings.HasPrefix(record, "1 "), strings.HasPrefix(record, "u "):
		file.Conflict = record[0] == 'u'
		fields := 9
		if file.Conflict {
			fields = 11
		}
		parts := strings.SplitN(record, " ", fields)
		if len(parts) != fields || len(parts[1]) != 2 {
			return GitFile{}, errGitFormat
		}
		file.Path = parts[fields-1]
		file.Index = strings.TrimSuffix(parts[1][:1], ".")
		file.Worktree = strings.TrimSuffix(parts[1][1:], ".")
	default:
		return GitFile{}, errGitFormat
	}
	// With -uall Git still lists an embedded untracked repository as dir/.
	name := file.Path
	if file.Worktree == "?" {
		name = strings.TrimSuffix(name, "/")
	}
	if !validGitPath(name) {
		return GitFile{}, errGitFormat
	}
	return file, nil
}

func parseGitBranches(raw string) []GitBranch {
	branches := []GitBranch{}
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 4 {
			continue
		}
		head, fullRef, shortName, upstream := parts[0], parts[1], parts[2], parts[3]
		if shortName == "" || strings.HasSuffix(shortName, "/HEAD") {
			continue
		}
		branches = append(branches, GitBranch{
			Name:     shortName,
			Current:  head == "*",
			Remote:   strings.HasPrefix(fullRef, "refs/remotes/"),
			Upstream: upstream,
		})
	}
	return branches
}

func parseGitLog(raw string) []GitCommit {
	commits := []GitCommit{}
	for rec := range strings.SplitSeq(raw, "\x1e") {
		rec = strings.TrimLeft(rec, "\r\n")
		if rec == "" {
			continue
		}
		parts := strings.SplitN(rec, "\x1f", 6)
		if len(parts) < 6 || !validCommitHash(parts[0]) {
			continue
		}
		commits = append(commits, GitCommit{
			Hash:    parts[0],
			Short:   parts[1],
			Author:  parts[2],
			Date:    parts[3],
			Refs:    strings.TrimSpace(parts[4]),
			Subject: strings.TrimRight(parts[5], "\r\n"),
		})
	}
	return commits
}

func (r gitRepo) status() (GitStatus, error) {
	raw, err := r.run("git_cmd status --porcelain=v2 -z --branch --no-renames --untracked-files=all", r.root+"\n")
	if err != nil {
		return GitStatus{}, err
	}
	return parseGitStatus(raw)
}

func (r gitRepo) branches() ([]GitBranch, error) {
	raw, err := r.run(
		`git_cmd for-each-ref --sort=-HEAD --sort=refname --format="%(HEAD)%09%(refname)%09%(refname:short)%09%(upstream:short)" refs/heads refs/remotes`,
		r.root+"\n",
	)
	if err != nil {
		return nil, err
	}
	return parseGitBranches(raw), nil
}

func (r gitRepo) log(limit int) ([]GitCommit, error) {
	if limit <= 0 {
		limit = 40
	}
	limit = min(limit, 100)
	// An unborn branch has no commits yet; check HEAD first so we return empty instead of exit 128.
	raw, err := r.run(
		`git_cmd rev-parse --verify -q HEAD >/dev/null 2>&1 || exit 0
git_cmd log -n `+strconv.Itoa(limit)+` --date=short --format="%H%x1f%h%x1f%an%x1f%ad%x1f%D%x1f%s%x1e"`,
		r.root+"\n",
	)
	if err != nil {
		return nil, err
	}
	return parseGitLog(raw), nil
}

func (r gitRepo) action(req GitRequest) (string, error) {
	if req.Action == "show" {
		if req.Path != "" || !validCommitHash(req.Ref) {
			return "", errors.New("无效的提交哈希")
		}
		return r.run(
			"IFS= read -r ref || exit 81\n"+`git_cmd show --stat --patch --no-color --no-ext-diff --no-textconv --no-renames "$ref"`,
			r.root+"\n"+req.Ref+"\n",
		)
	}
	status, err := r.status()
	if err != nil {
		return "", err
	}
	if status.Version != req.Version {
		return "", errGitChanged
	}
	switch req.Action {
	case "commit":
		if req.Path != "" {
			return "", errors.New("不支持此 Git 操作")
		}
		return r.commit(status, req.Message)
	case "fetch":
		if req.Path != "" {
			return "", errors.New("不支持此 Git 操作")
		}
		return r.run("git_cmd fetch --prune", r.root+"\n")
	case "pull":
		if req.Path != "" {
			return "", errors.New("不支持此 Git 操作")
		}
		if hasGitConflicts(status) {
			return "", errors.New("请先解决合并冲突")
		}
		return r.run("git_cmd pull --no-edit", r.root+"\n")
	case "push":
		if req.Path != "" {
			return "", errors.New("不支持此 Git 操作")
		}
		if hasGitConflicts(status) {
			return "", errors.New("请先解决合并冲突")
		}
		if status.Upstream != "" {
			return r.run("git_cmd push", r.root+"\n")
		}
		if status.Branch == "(detached)" || !validBranchName(status.Branch) {
			return "", errors.New("当前处于游离 HEAD，请先切换到本地分支后再推送")
		}
		return r.run("IFS= read -r branch || exit 81\n"+`git_cmd push -u origin "$branch"`, r.root+"\n"+status.Branch+"\n")
	case "checkout":
		if req.Path != "" || !validBranchName(req.Branch) {
			return "", errors.New("分支名称无效")
		}
		if hasGitConflicts(status) {
			return "", errors.New("请先解决合并冲突")
		}
		switch {
		case req.CreateBranch:
			return r.run("IFS= read -r branch || exit 81\n"+`git_cmd checkout -b "$branch"`, r.root+"\n"+req.Branch+"\n")
		case req.Remote:
			return r.run("IFS= read -r branch || exit 81\n"+`git_cmd checkout --track "$branch"`, r.root+"\n"+req.Branch+"\n")
		default:
			return r.run("IFS= read -r branch || exit 81\n"+`git_cmd checkout "$branch"`, r.root+"\n"+req.Branch+"\n")
		}
	}
	for _, file := range status.Files {
		if file.Path == req.Path {
			script, err := file.command(req)
			if err != nil {
				return "", err
			}
			return r.run("IFS= read -r file || exit 81\n"+script, r.root+"\n"+file.Path+"\n")
		}
	}
	return "", errGitChanged
}

func hasGitConflicts(status GitStatus) bool {
	for _, file := range status.Files {
		if file.Conflict {
			return true
		}
	}
	return false
}

func (r gitRepo) commit(status GitStatus, message string) (string, error) {
	invalid := strings.TrimSpace(message) == "" || strings.ContainsRune(message, 0) || len(message) > 16*1024
	if invalid {
		return "", errors.New("请填写有效的提交说明，最多 16 KiB")
	}
	var staged bool
	for _, file := range status.Files {
		if file.Conflict {
			return "", errors.New("请先解决合并冲突")
		}
		if file.Index != "" {
			staged = true
		}
	}
	if !staged {
		return "", errors.New("请先暂存要提交的文件")
	}
	return r.run("git_cmd commit --quiet --file=-", r.root+"\n"+message+"\n")
}

func (f GitFile) command(req GitRequest) (string, error) {
	const diff = "git_cmd diff --no-color --no-ext-diff --no-textconv --no-renames"
	const single = "[ ! -d \"$file\" ] || [ -L \"$file\" ] || exit 84\n"
	if strings.HasSuffix(f.Path, "/") {
		return "", errors.New("嵌套仓库请单独以项目打开")
	}
	if f.Conflict && req.Action != "diff" {
		return "", errors.New("请先在终端解决此文件的冲突")
	}
	switch req.Action {
	case "stage":
		if f.Worktree != "" && !req.Staged {
			return single + `git_cmd add -- "$file"`, nil
		}
	case "unstage":
		if f.Index != "" && req.Staged {
			return `git_cmd reset --quiet -- "$file"`, nil
		}
	case "discard":
		if f.Worktree != "" && !req.Staged {
			if f.Worktree == "?" {
				return single + `rm -f -- "$file"`, nil
			}
			return `git_cmd checkout -- "$file"`, nil
		}
	case "diff":
		switch {
		case req.Staged && f.Index != "":
			return diff + ` --cached -- "$file"`, nil
		case req.Staged:
			return "", errGitChanged
		case f.Worktree == "?":
			// --no-index returns 1 for a successful comparison with differences.
			return single + `[ -f "$file" ] || [ -L "$file" ] || exit 84
` + diff + ` --no-index -- /dev/null "$file" || [ "$?" = 1 ]`, nil
		case f.Worktree != "":
			return diff + ` -- "$file"`, nil
		}
	default:
		return "", errors.New("不支持此 Git 操作")
	}
	return "", errGitChanged
}

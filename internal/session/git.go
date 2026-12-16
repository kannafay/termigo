package session

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path"
	"strconv"
	"strings"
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

type GitRequest struct {
	Root    string `json:"root"`
	Action  string `json:"action"`
	Version string `json:"version"`
	Path    string `json:"path"`
	Staged  bool   `json:"staged"`
	Message string `json:"message"`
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

func (r gitRepo) status() (GitStatus, error) {
	raw, err := r.run("git_cmd status --porcelain=v2 -z --branch --no-renames --untracked-files=all", r.root+"\n")
	if err != nil {
		return GitStatus{}, err
	}
	return parseGitStatus(raw)
}

func (r gitRepo) action(req GitRequest) (string, error) {
	status, err := r.status()
	if err != nil {
		return "", err
	}
	if status.Version != req.Version {
		return "", errGitChanged
	}
	if req.Action == "commit" {
		return r.commit(status, req.Message)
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

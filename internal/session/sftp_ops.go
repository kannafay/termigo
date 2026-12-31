package session

import (
	"context"
	"errors"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/kannafay/termigo/internal/files"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type ArchiveRequest struct {
	Dir     string   `json:"dir"`
	Format  string   `json:"format"`
	Archive string   `json:"archive"`
	Names   []string `json:"names"`
}

type RemoteSearchHit struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func validRemoteEntryName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 {
		return false
	}
	if strings.ContainsAny(name, `/\`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return false
	}
	return true
}

func archiveExtractKind(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return "targz"
	case strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tbz2"):
		return "tarbz2"
	case strings.HasSuffix(lower, ".tar.xz"), strings.HasSuffix(lower, ".txz"):
		return "tarxz"
	case strings.HasSuffix(lower, ".tar"):
		return "tar"
	case strings.HasSuffix(lower, ".zip"):
		return "zip"
	default:
		return ""
	}
}

func runSSHExec(ctx context.Context, client *ssh.Client, timeout time.Duration, stdoutLimit, stderrLimit int, script, input string) (string, string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type execResult struct {
		stdout string
		stderr string
		err    error
		open   bool
	}
	done := make(chan execResult, 1)

	var (
		mu       sync.Mutex
		active   *ssh.Session
		canceled bool
	)

	go func() {
		sess, err := client.NewSession()
		if err != nil {
			done <- execResult{err: err, open: true}
			return
		}
		mu.Lock()
		if canceled {
			mu.Unlock()
			_ = sess.Close()
			return
		}
		active = sess
		mu.Unlock()
		defer sess.Close()

		stdout := &boundedOutput{limit: stdoutLimit}
		var stderr *boundedOutput
		if stderrLimit > 0 {
			stderr = &boundedOutput{limit: stderrLimit}
			sess.Stderr = stderr
		}
		if input != "" {
			sess.Stdin = strings.NewReader(input)
		}
		sess.Stdout = stdout
		runErr := sess.Run(script)
		errText := ""
		if stderr != nil {
			errText = stderr.String()
		}
		done <- execResult{stdout: stdout.String(), stderr: errText, err: runErr}
	}()

	select {
	case res := <-done:
		if res.open {
			return "", "", errors.New("无法打开 SSH 命令通道，请检查服务器会话限制")
		}
		if cmdCtx.Err() != nil {
			return "", "", cmdCtx.Err()
		}
		return res.stdout, res.stderr, res.err
	case <-cmdCtx.Done():
		mu.Lock()
		canceled = true
		sess := active
		mu.Unlock()
		if sess != nil {
			_ = sess.Signal(ssh.SIGKILL)
			_ = sess.Close()
		}
		return "", "", cmdCtx.Err()
	}
}

func runRemoteShell(ctx context.Context, client *ssh.Client, timeout time.Duration, limit int, script, input string) (string, error) {
	stdout, stderr, err := runSSHExec(ctx, client, timeout, limit, 2048, script, input)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return "", errors.New("远程操作超时或已取消")
		}
		var exit *ssh.ExitError
		if errors.As(err, &exit) {
			switch exit.ExitStatus() {
			case 81:
				return "", errors.New("远程目录已变化或无法访问")
			case 82:
				return "", errors.New("远程主机未安装所需的压缩或解压工具")
			case 84:
				return "", errors.New("不支持对符号链接或特殊文件执行此操作")
			case 85:
				return "", errors.New("目标压缩文件已存在，请更换名称")
			}
		}
		if detail := strings.TrimSpace(stderr); detail != "" {
			return "", errors.New(strings.ToValidUTF8(detail, ""))
		}
		if err.Error() == "无法打开 SSH 命令通道，请检查服务器会话限制" {
			return "", err
		}
		return "", errors.New("远程文件命令执行失败")
	}
	return stdout, nil
}

// CompressRemote packs selected remote entries into a tar.gz or zip archive in dir.
func (s *fileService) CompressRemote(ctx context.Context, id string, req ArchiveRequest) error {
	if !validRemoteDir(req.Dir) || !validRemoteEntryName(req.Archive) || len(req.Names) == 0 || len(req.Names) > 200 {
		return errors.New("无效的压缩参数或文件名")
	}
	for _, name := range req.Names {
		if !validRemoteEntryName(name) {
			return errors.New("无效的压缩参数或文件名")
		}
	}
	var cmd string
	zipGuard := ""
	switch req.Format {
	case "tar.gz":
		cmd = `command -v tar >/dev/null 2>&1 || exit 82
tar -czf "./$archive" -- "$@"`
	case "zip":
		cmd = `command -v zip >/dev/null 2>&1 || exit 82
zip -rq -- "./$archive" "$@"`
		if !strings.HasSuffix(strings.ToLower(req.Archive), ".zip") {
			zipGuard = "\n[ ! -e \"$archive.zip\" ] && [ ! -L \"$archive.zip\" ] || exit 85"
		}
	default:
		return errors.New("仅支持 tar.gz 或 zip 格式")
	}
	script := `sh -c '
IFS= read -r dir || exit 81
IFS= read -r archive || exit 81
cd -P "$dir" 2>/dev/null && [ "$PWD" = "$dir" ] || exit 81
[ ! -e "$archive" ] && [ ! -L "$archive" ] || exit 85` + zipGuard + `
set --
while IFS= read -r item; do
  [ -n "$item" ] || continue
  set -- "$@" "$item"
done
[ "$#" -gt 0 ] || exit 81
` + cmd + "\n'"
	var input strings.Builder
	input.WriteString(req.Dir)
	input.WriteByte('\n')
	input.WriteString(req.Archive)
	input.WriteByte('\n')
	for _, name := range req.Names {
		input.WriteString(name)
		input.WriteByte('\n')
	}
	f := s.sessions.file(id)
	return f.withOperation(ctx, "", nil, func(ctx context.Context, activity func()) error {
		activity()
		defer keepActivityAlive(ctx, activity)()
		_, err := runRemoteShell(ctx, f.transport, 120*time.Second, 64<<10, script, input.String())
		return err
	})
}

// ExtractRemote extracts a supported archive file in place inside dir.
func (s *fileService) ExtractRemote(ctx context.Context, id, dir, name string) error {
	if !validRemoteDir(dir) || !validRemoteEntryName(name) {
		return errors.New("无效的压缩文件路径")
	}
	kind := archiveExtractKind(name)
	if kind == "" {
		return errors.New("不支持解压此文件格式")
	}
	var cmd string
	switch kind {
	case "targz":
		cmd = `command -v tar >/dev/null 2>&1 || exit 82
tar -xzf "./$file"`
	case "tarbz2":
		cmd = `command -v tar >/dev/null 2>&1 || exit 82
tar -xjf "./$file"`
	case "tarxz":
		cmd = `command -v tar >/dev/null 2>&1 || exit 82
tar -xJf "./$file"`
	case "tar":
		cmd = `command -v tar >/dev/null 2>&1 || exit 82
tar -xf "./$file"`
	case "zip":
		cmd = `command -v unzip >/dev/null 2>&1 || exit 82
unzip -oq "./$file"`
	}
	script := `sh -c '
IFS= read -r dir || exit 81
IFS= read -r file || exit 81
cd -P "$dir" 2>/dev/null && [ "$PWD" = "$dir" ] || exit 81
[ -f "$file" ] && [ ! -L "$file" ] || exit 84
` + cmd + "\n'"
	f := s.sessions.file(id)
	return f.withOperation(ctx, "", nil, func(ctx context.Context, activity func()) error {
		activity()
		defer keepActivityAlive(ctx, activity)()
		_, err := runRemoteShell(ctx, f.transport, 120*time.Second, 64<<10, script, dir+"\n"+name+"\n")
		return err
	})
}

func buildFindPattern(query string) string {
	// If the caller already used glob wildcards, keep them; otherwise wrap in *...*.
	if strings.ContainsAny(query, "*?") {
		return query
	}
	var b strings.Builder
	b.WriteByte('*')
	for _, r := range query {
		if r == '[' || r == ']' || r == '\\' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('*')
	return b.String()
}

func parseRemoteSearchHits(baseDir, raw string) []RemoteSearchHit {
	hits := []RemoteSearchHit{}
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		kindCode, rel, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		rel = strings.TrimPrefix(rel, "./")
		if rel == "" || rel == "." {
			continue
		}
		full := path.Join(baseDir, rel)
		kind := "file"
		if kindCode == "d" {
			kind = "directory"
		}
		hits = append(hits, RemoteSearchHit{
			Dir:  path.Dir(full),
			Name: path.Base(full),
			Kind: kind,
		})
	}
	return hits
}

// SearchRemoteFiles searches filenames under dir (up to depth 8) over the existing SSH transport.
func (s *fileService) SearchRemoteFiles(ctx context.Context, id, dir, query string, limit int) ([]RemoteSearchHit, error) {
	query = strings.TrimSpace(query)
	if !validRemoteDir(dir) {
		return nil, errors.New("无效的搜索目录")
	}
	if query == "" || len(query) > 200 || strings.IndexFunc(query, unicode.IsControl) >= 0 {
		return nil, errors.New("请输入有效的搜索关键词")
	}
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, 200)
	f := s.sessions.file(id)
	if f == nil {
		return nil, errFileClosed
	}
	pat := buildFindPattern(query)
	script := `sh -c '
IFS= read -r dir || exit 81
IFS= read -r pat || exit 81
cd -P "$dir" 2>/dev/null && [ "$PWD" = "$dir" ] || exit 81
n=0
find . -maxdepth 8 ! -name . \( -type f -o -type d \) -iname "$pat" -print 2>/dev/null | while IFS= read -r p; do
  [ -d "$p" ] && printf "d\t%s\n" "$p" || printf "f\t%s\n" "$p"
  n=$((n + 1))
  [ "$n" -ge ` + strconv.Itoa(limit) + ` ] && break
done
'`
	raw, err := runRemoteShell(ctx, f.transport, 15*time.Second, 512<<10, script, dir+"\n"+pat+"\n")
	if err != nil {
		return nil, err
	}
	return parseRemoteSearchHits(dir, raw), nil
}

// CompareFiles computes a unified text diff between a local file and a remote file.
func (s *fileService) CompareFiles(ctx context.Context, id, localDir, localName, remoteDir, remoteName string) (files.FileDiff, error) {
	return readRemote(ctx, s.sessions.file(id), 30*time.Second, func(ctx context.Context, client *sftp.Client) (files.FileDiff, error) {
		return files.Compare(ctx, client, localDir, localName, remoteDir, remoteName, func() {})
	})
}

func (s *fileService) CompareDirectories(ctx context.Context, id, localDir, remoteDir string) (files.DirectoryDiff, error) {
	return readRemote(ctx, s.sessions.file(id), 30*time.Second, func(ctx context.Context, client *sftp.Client) (files.DirectoryDiff, error) {
		return files.CompareDirectories(ctx, client, localDir, remoteDir, func() {})
	})
}

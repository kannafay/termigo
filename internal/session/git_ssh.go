package session

import (
	"context"
	"errors"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Each action uses a separate exec channel on the project's authenticated SSH
// connection. Only fixed scripts reach the login shell. Paths and commit text
// travel on stdin, and Git treats paths as literal names, including wildcards.
const gitSetup = `sh -c '
IFS= read -r root || exit 81
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR CDPATH
export LC_ALL=C GIT_TERMINAL_PROMPT=0 GIT_OPTIONAL_LOCKS=0
command -v git >/dev/null 2>&1 || exit 82
cd -P "$root" 2>/dev/null && [ "$PWD" = "$root" ] || exit 81
[ -e .git ] || exit 83
git_cmd() { git --no-pager --literal-pathspecs -c color.ui=false -c core.quotePath=false "$@"; }
`

type gitOutput struct {
	strings.Builder
	limit    int
	overflow bool
}

func (w *gitOutput) Write(data []byte) (int, error) {
	n := len(data)
	if remaining := w.limit - w.Len(); n > remaining {
		data = data[:remaining]
		w.overflow = true
	}
	_, _ = w.Builder.Write(data)
	return n, nil
}

func gitError(err error, stderr string) error {
	var exit *ssh.ExitError
	if !errors.As(err, &exit) {
		return errors.New("无法执行 Git，请确认服务器允许 SSH 命令并支持 sh")
	}
	switch exit.ExitStatus() {
	case 81:
		return errors.New("远程目录已变化或无法访问，请重新打开项目")
	case 82:
		return errors.New("远程主机未安装 Git 或 Git 不在 PATH 中")
	case 83:
		return errors.New("当前项目不是 Git 仓库，请以仓库根目录打开")
	case 84:
		return errors.New("此操作只支持单个文件")
	}
	if detail := strings.TrimSpace(stderr); detail != "" {
		return errors.New(strings.ToValidUTF8(detail, "�"))
	}
	return errors.New("Git 操作失败，请刷新仓库状态")
}

func (f *fileSession) runGit(ctx context.Context, script, input string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	channel, err := f.transport.NewSession()
	if err != nil {
		return "", errors.New("无法打开 SSH 命令通道，请检查服务器会话限制")
	}
	defer channel.Close()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	stop := context.AfterFunc(ctx, func() { _ = channel.Close() })
	defer stop()
	stdout := &gitOutput{limit: 2 << 20}
	stderr := &gitOutput{limit: 2048}
	channel.Stdin = strings.NewReader(input)
	channel.Stdout = stdout
	channel.Stderr = stderr
	err = channel.Run(gitSetup + script + "\n'")
	if ctx.Err() != nil {
		return "", errors.New("Git 操作已取消或超时，请刷新确认仓库状态")
	}
	if err != nil {
		return "", gitError(err, stderr.String())
	}
	if stdout.overflow {
		return "", errors.New("Git 输出超过 2 MiB，请在终端查看")
	}
	return stdout.String(), nil
}

func validProjectRoot(root string) bool {
	return path.IsAbs(root) && path.Clean(root) == root && !strings.ContainsAny(root, "\x00\r\n")
}

func (s *Service) withGit(
	ctx context.Context,
	id string,
	root string,
	action func(gitRepo) error,
) error {
	if !validProjectRoot(root) {
		return errors.New("无效的项目路径")
	}
	f, ok := s.get(id).(*fileSession)
	if !ok {
		return errors.New("SFTP 会话已关闭")
	}
	return s.withFileOperation(
		ctx,
		id,
		"",
		nil,
		func(ctx context.Context, _ *sftp.Client, activity func()) error {
			return action(gitRepo{root: root, run: func(script, input string) (string, error) {
				activity()
				command, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return f.runGit(command, script, input)
			}})
		},
	)
}

// GitStatus inspects the workspace root without opening a new SSH connection.
func (s *Service) GitStatus(ctx context.Context, id, root string) (GitStatus, error) {
	var status GitStatus
	err := s.withGit(
		ctx,
		id,
		root,
		func(repo gitRepo) error {
			var err error
			status, err = repo.status()
			return err
		},
	)
	return status, err
}

// GitAction checks the reviewed snapshot before previewing, staging or committing.
func (s *Service) GitAction(ctx context.Context, id string, req GitRequest) (string, error) {
	var output string
	err := s.withGit(
		ctx,
		id,
		req.Root,
		func(repo gitRepo) error {
			var err error
			output, err = repo.action(req)
			return err
		},
	)
	return output, err
}

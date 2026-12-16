package session

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

// Only fixed executables reach the shell. Read the directory on stdin before
// switching the same channel to LSP. Never send drafts before the ready line.
const languageSetup = `sh -c '
IFS= read -r root || exit 1
unset CDPATH
cd -P "$root" 2>/dev/null && [ "$PWD" = "$root" ] || { echo directory; exit 1; }
command -v %s >/dev/null 2>&1 || { echo missing; exit 1; }
echo ready
exec %s
'`

func languageCommand(name string) (string, error) {
	switch name {
	case "gopls":
		return fmt.Sprintf(languageSetup, name, name), nil
	case "typescript-language-server", "pyright-langserver":
		return fmt.Sprintf(languageSetup, name, name+" --stdio"), nil
	default:
		return "", errors.New("不支持的语言服务")
	}
}

// Leave room for JSON escaping of 2 MiB text documents. Bound both header
// bytes and body length before allocating anything based on server input.
const maxLanguageFrame = 16 << 20

func readLanguageFrame(r *bufio.Reader) (string, error) {
	length := 0
	for left := 4096; ; {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return "", err
		}
		left -= len(line)
		if left < 0 {
			return "", errors.New("语言服务消息头过长")
		}
		if string(line) == "\r\n" {
			break
		}
		key, value, ok := strings.Cut(string(line), ":")
		if !ok {
			return "", errors.New("无效的语言服务消息头")
		}
		if strings.EqualFold(key, "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 1 || n > maxLanguageFrame || length != 0 {
				return "", errors.New("无效的语言服务消息长度")
			}
			length = n
		}
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return "", err
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return "", errors.New("无效的语言服务消息")
	}
	return string(data), nil
}

type languagePipe struct {
	cancel   context.CancelFunc
	done     <-chan struct{}
	messages chan string
	writeMu  sync.Mutex
	input    io.Writer
}

// The worker owns the exec channel. A cancelled startup can return even when
// NewSession is waiting on SSH. Any late channel is closed by the worker.
func (p *languagePipe) run(
	ctx context.Context,
	transport *ssh.Client,
	command, root, name string,
	ready chan<- error,
) {
	channel, err := transport.NewSession()
	if err != nil {
		p.cancel()
		ready <- errors.New("无法打开 SSH 命令通道")
		return
	}
	started := false
	defer func() {
		p.cancel()
		_ = channel.Close()
		if started {
			_ = channel.Wait()
		}
	}()
	if ctx.Err() != nil {
		ready <- ctx.Err()
		return
	}
	stop := context.AfterFunc(ctx, func() { _ = channel.Close() })
	defer stop()
	input, inputErr := channel.StdinPipe()
	output, outputErr := channel.StdoutPipe()
	if inputErr != nil || outputErr != nil || channel.Start(command) != nil {
		ready <- errors.New("无法启动语言服务，请确认远端支持 sh 和 SSH 命令")
		return
	}
	started = true
	reader := bufio.NewReader(output)
	if _, err := io.WriteString(input, root+"\n"); err != nil {
		ready <- errors.New("无法发送项目目录")
		return
	}
	line, _ := reader.ReadSlice('\n')
	switch string(line) {
	case "ready\n":
		p.input = input
		ready <- nil
	case "missing\n":
		ready <- fmt.Errorf("远程主机未安装 %s 或它不在 PATH 中", name)
		return
	case "directory\n":
		ready <- errors.New("远程项目目录不可用")
		return
	default:
		ready <- errors.New("语言服务启动失败，请检查远程登录环境")
		return
	}
	for {
		message, err := readLanguageFrame(reader)
		if err != nil {
			return
		}
		select {
		case p.messages <- message:
		case <-ctx.Done():
			return
		}
	}
}

// StartLanguage starts an independent stdio server on the existing SSH
// connection, without holding the file operation lock for the editor lifetime.
func (s *Service) StartLanguage(ctx context.Context, id, root, name string) (string, error) {
	command, err := languageCommand(name)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !validProjectRoot(root) {
		return "", errors.New("无效的项目路径")
	}
	f, ok := s.get(id).(*fileSession)
	if !ok {
		return "", errors.New("SFTP 会话已关闭")
	}

	token := rand.Text()
	lifetime, cancel := context.WithCancel(context.Background())
	p := &languagePipe{cancel: cancel, done: lifetime.Done(), messages: make(chan string)}
	f.mu.Lock()
	if f.closing {
		f.mu.Unlock()
		cancel()
		return "", errors.New("SFTP 会话已关闭")
	}
	if f.languages == nil {
		f.languages = make(map[string]*languagePipe)
	}
	f.languages[token] = p
	f.mu.Unlock()

	ready := make(chan error, 1)
	go p.run(
		lifetime,
		f.transport,
		command,
		root,
		name,
		ready,
	)
	select {
	case err = <-ready:
		if err == nil && ctx.Err() == nil {
			return token, nil
		}
		if err == nil {
			err = ctx.Err()
		}
	case <-ctx.Done():
		err = ctx.Err()
	case <-time.After(12 * time.Second):
		cancel()
		err = errors.New("语言服务启动超时")
	}
	s.CloseLanguage(id, token)
	return "", err
}

func (s *Service) language(id, token string) *languagePipe {
	if f, ok := s.get(id).(*fileSession); ok {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.languages[token]
	}
	return nil
}

var errLanguageClosed = errors.New("远程语言服务已停止")

func (s *Service) ReadLanguage(ctx context.Context, id, token string) (string, error) {
	if p := s.language(id, token); p != nil {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case message := <-p.messages:
			return message, nil
		case <-p.done:
		}
	}
	return "", nil
}

func (s *Service) WriteLanguage(ctx context.Context, id, token, message string) error {
	if len(message) > maxLanguageFrame || !json.Valid([]byte(message)) {
		return errors.New("语言服务消息无效或超过 16 MiB")
	}
	p := s.language(id, token)
	if p == nil {
		return errLanguageClosed
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	select {
	case <-p.done:
		return errLanguageClosed
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, p.cancel)
	defer stop()
	if _, err := fmt.Fprintf(p.input, "Content-Length: %d\r\n\r\n%s", len(message), message); err != nil {
		p.cancel()
		return errLanguageClosed
	}
	return nil
}

func (s *Service) CloseLanguage(id, token string) {
	if f, ok := s.get(id).(*fileSession); ok {
		f.mu.Lock()
		p := f.languages[token]
		delete(f.languages, token)
		f.mu.Unlock()
		if p != nil {
			p.cancel()
		}
	}
}

package session

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

// Only fixed executables reach the shell. Read the directory on stdin before
// speaking LSP or DAP. Never send source code before the ready line.
const toolSetup = `sh -c '
IFS= read -r root || exit 1
unset CDPATH
cd -P "$root" 2>/dev/null && [ "$PWD" = "$root" ] || { echo directory; exit 1; }
%s >/dev/null 2>&1 || { echo missing; exit 1; }
echo ready
exec %s
'`

func toolCommand(name string) (string, error) {
	switch name {
	case "gopls":
		return fmt.Sprintf(toolSetup, "command -v "+name, name), nil
	case "typescript-language-server", "pyright-langserver":
		return fmt.Sprintf(toolSetup, "command -v "+name, name+" --stdio"), nil
	case "debugpy":
		return fmt.Sprintf(toolSetup, `python3 -I -c "import debugpy.adapter"`, "python3 -I -m debugpy.adapter"), nil
	case "dlv":
		return fmt.Sprintf(toolSetup, "command -v dlv", "dlv dap --listen=127.0.0.1:0"), nil
	default:
		return "", errors.New("不支持的开发工具")
	}
}

// Delve announces the address it chose on stdout. Only connect to a numeric
// loopback endpoint, never to a host or port supplied by the project.
func delveAddress(line string) (string, error) {
	address, ok := strings.CutPrefix(strings.TrimSpace(line), "DAP server listening at: ")
	endpoint, err := netip.ParseAddrPort(address)
	if !ok || err != nil || endpoint.Addr().String() != "127.0.0.1" || endpoint.Port() == 0 {
		return "", errors.New("Delve 未返回有效的回环地址")
	}
	return endpoint.String(), nil
}

// Leave room for JSON escaping of 2 MiB text documents. Bound both header
// bytes and body length before allocating anything based on server input.
const maxToolFrame = 16 << 20

func readToolFrame(r *bufio.Reader) (string, error) {
	length := 0
	for left := 4096; ; {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return "", err
		}
		left -= len(line)
		if left < 0 {
			return "", errors.New("开发工具消息头过长")
		}
		if string(line) == "\r\n" {
			break
		}
		key, value, ok := strings.Cut(string(line), ":")
		if !ok {
			return "", errors.New("无效的开发工具消息头")
		}
		if strings.EqualFold(key, "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || n < 1 || n > maxToolFrame || length != 0 {
				return "", errors.New("无效的开发工具消息长度")
			}
			length = n
		}
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return "", err
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return "", errors.New("无效的开发工具消息")
	}
	return string(data), nil
}

type toolPipe struct {
	cancel   context.CancelFunc
	done     <-chan struct{}
	messages chan string
	writeMu  sync.Mutex
	input    io.Writer
}

// The worker owns the exec channel. A cancelled startup can return even when
// NewSession is waiting on SSH. Any late channel is closed by the worker.
func (p *toolPipe) run(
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
	stop := context.AfterFunc(ctx, func() {
		// Without a PTY an idle Delve listener can outlive a closed channel.
		if name == "dlv" {
			_ = channel.Signal(ssh.SIGTERM)
		}
		_ = channel.Close()
	})
	defer stop()
	input, inputErr := channel.StdinPipe()
	output, outputErr := channel.StdoutPipe()
	if inputErr != nil || outputErr != nil || channel.Start(command) != nil {
		ready <- errors.New("无法启动开发工具，请确认远端支持 sh 和 SSH 命令")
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
	case "missing\n":
		if name == "debugpy" {
			ready <- errors.New("远端 python3 -I 无法加载 debugpy，请检查 Python 环境")
			return
		}
		ready <- fmt.Errorf("远程主机未安装 %s 或它不在 PATH 中", name)
		return
	case "directory\n":
		ready <- errors.New("远程项目目录不可用")
		return
	default:
		ready <- errors.New("开发工具启动失败，请检查远程登录环境")
		return
	}
	if name == "dlv" {
		line, err := reader.ReadSlice('\n')
		if err != nil {
			_ = channel.Signal(ssh.SIGTERM)
			ready <- errors.New("Delve 启动失败")
			return
		}
		address, err := delveAddress(string(line))
		if err != nil {
			_ = channel.Signal(ssh.SIGTERM)
			ready <- err
			return
		}
		conn, err := transport.DialContext(ctx, "tcp", address)
		if err != nil {
			_ = channel.Signal(ssh.SIGTERM)
			ready <- errors.New("无法通过 SSH 连接 Delve，请检查 TCP 转发权限")
			return
		}
		defer conn.Close()
		closeConn := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer closeConn()
		// Drain any subsequent log lines so the SSH window stays open.
		go io.Copy(io.Discard, reader)
		reader = bufio.NewReader(conn)
		p.input = conn
	}
	ready <- nil
	for {
		message, err := readToolFrame(reader)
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

type toolService struct {
	lookup func(string) *fileSession
}

// StartTool starts a language server or debug adapter on the existing SSH
// connection, without holding the file operation lock for the editor lifetime.
func (s *toolService) StartTool(ctx context.Context, id, root, name string) (string, error) {
	command, err := toolCommand(name)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !validProjectRoot(root) {
		return "", errors.New("无效的项目路径")
	}
	f := s.lookup(id)
	if f == nil {
		return "", errFileClosed
	}

	token := rand.Text()
	lifetime, cancel := context.WithCancel(context.Background())
	p := &toolPipe{cancel: cancel, done: lifetime.Done(), messages: make(chan string)}
	f.mu.Lock()
	if f.closing {
		f.mu.Unlock()
		cancel()
		return "", errFileClosed
	}
	if f.tools == nil {
		f.tools = make(map[string]*toolPipe)
	}
	f.tools[token] = p
	f.mu.Unlock()

	ready := make(chan error, 1)
	go p.run(lifetime, f.transport, command, root, name, ready)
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
		err = errors.New("开发工具启动超时")
	}
	s.CloseTool(id, token)
	return "", err
}

func (s *toolService) tool(id, token string) *toolPipe {
	if f := s.lookup(id); f != nil {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.tools[token]
	}
	return nil
}

var errToolClosed = errors.New("远程开发工具已停止")

func (s *toolService) ReadTool(ctx context.Context, id, token string) (string, error) {
	if p := s.tool(id, token); p != nil {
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

func (s *toolService) WriteTool(ctx context.Context, id, token, message string) error {
	if len(message) > maxToolFrame || !json.Valid([]byte(message)) {
		return errors.New("开发工具消息无效或超过 16 MiB")
	}
	p := s.tool(id, token)
	if p == nil {
		return errToolClosed
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	select {
	case <-p.done:
		return errToolClosed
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
		return errToolClosed
	}
	return nil
}

func (s *toolService) CloseTool(id, token string) {
	if f := s.lookup(id); f != nil {
		f.mu.Lock()
		p := f.tools[token]
		delete(f.tools, token)
		f.mu.Unlock()
		if p != nil {
			p.cancel()
		}
	}
}

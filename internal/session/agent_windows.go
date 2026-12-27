package session

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"
)

const defaultWindowsAgentPipe = `\\.\pipe\openssh-ssh-agent`

var waitNamedPipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("WaitNamedPipeW")

type agentDialer func() (io.ReadWriteCloser, error)

func localAgentPipePath() string {
	if custom := strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK")); strings.HasPrefix(custom, `\\.\pipe\`) {
		return custom
	}
	return defaultWindowsAgentPipe
}

func dialLocalAgent() (io.ReadWriteCloser, error) {
	pipePath := localAgentPipePath()
	ptr, err := windows.UTF16PtrFromString(pipePath)
	if err != nil {
		return nil, err
	}
	for range 3 {
		handle, err := windows.CreateFile(
			ptr,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			0,
			nil,
			windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED,
			0,
		)
		if err == nil {
			return os.NewFile(uintptr(handle), pipePath), nil
		}
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) {
			return nil, err
		}
		ok, _, _ := waitNamedPipe.Call(uintptr(unsafe.Pointer(ptr)), 2000)
		if ok == 0 {
			return nil, err
		}
	}
	return nil, windows.ERROR_PIPE_BUSY
}

// enableAgentForwarding probes the local SSH agent and forwards every incoming
// auth-agent@openssh.com channel over a fresh local agent connection.
func enableAgentForwarding(client *ssh.Client, dial agentDialer) (func(), error) {
	probe, err := dial()
	if err != nil {
		return nil, errors.New("无法连接本机 SSH Agent，请确认已启动 OpenSSH Authentication Agent 服务")
	}
	_ = probe.Close()

	chans := client.HandleChannelOpen("auth-agent@openssh.com")
	if chans == nil {
		return nil, errors.New("无法注册 SSH Agent 转发通道")
	}

	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	slots := make(chan struct{}, 32)
	wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case req, ok := <-chans:
				if !ok {
					return
				}
				select {
				case slots <- struct{}{}:
					wg.Go(func() {
						defer func() { <-slots }()
						forwardAgentChannel(ctx, req, dial)
					})
				default:
					_ = req.Reject(ssh.ResourceShortage, "too many agent requests")
				}
			}
		}
	})
	return func() {
		cancel()
		wg.Wait()
	}, nil
}

func forwardAgentChannel(ctx context.Context, req ssh.NewChannel, dial agentDialer) {
	agentConn, err := dial()
	if err != nil {
		_ = req.Reject(ssh.ConnectionFailed, "local ssh agent unavailable")
		return
	}
	defer agentConn.Close()

	ch, requests, err := req.Accept()
	if err != nil {
		return
	}
	defer ch.Close()
	go ssh.DiscardRequests(requests)

	closeBoth := func() {
		_ = ch.Close()
		_ = agentConn.Close()
	}
	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()

	var wg sync.WaitGroup
	wg.Go(func() {
		_, _ = io.Copy(ch, agentConn)
		_ = ch.CloseWrite()
	})
	_, _ = io.Copy(agentConn, ch)
	closeBoth()
	wg.Wait()
}

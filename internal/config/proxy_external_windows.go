//go:build windows

package config

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/net/proxy"
	"golang.org/x/sys/windows"
	"gopkg.in/yaml.v3"
)

const maxExternalCoreProcesses = 6

type externalCoreProc struct {
	key       string
	coreName  string
	nodeID    string
	hash      [32]byte
	socksAddr string
	user      string
	pass      string
	cmd       *exec.Cmd
	tempDir   string
	exited    chan struct{}
	lastUsed  time.Time
	active    int
	evicted   bool
	stopOnce  sync.Once
}

func (p *externalCoreProc) stop() {
	p.stopOnce.Do(func() {
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		if p.exited != nil {
			select {
			case <-p.exited:
			case <-time.After(1500 * time.Millisecond):
			}
		}
		if p.tempDir != "" {
			_ = os.RemoveAll(p.tempDir)
		}
	})
}

func (p *externalCoreProc) alive() bool {
	if p.exited == nil {
		return false
	}
	select {
	case <-p.exited:
		return false
	default:
		return true
	}
}

type externalCoreManager struct {
	mu    sync.Mutex
	gen   uint64
	job   windows.Handle
	procs map[string]*externalCoreProc
}

func newExternalCoreManager() *externalCoreManager {
	return &externalCoreManager{
		procs: make(map[string]*externalCoreProc),
	}
}

func (m *externalCoreManager) ensureJobLocked() windows.Handle {
	if m.job != 0 {
		return m.job
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0
	}
	m.job = job
	return m.job
}

func (m *externalCoreManager) assignToJob(pid int) {
	if pid <= 0 {
		return
	}
	procHandle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(procHandle)
	// Hold m.mu across AssignProcessToJobObject so closeAll cannot close m.job mid-call.
	m.mu.Lock()
	job := m.ensureJobLocked()
	if job != 0 {
		_ = windows.AssignProcessToJobObject(job, procHandle)
	}
	m.mu.Unlock()
}

func (m *externalCoreManager) evictIdleOverflowLocked(excludeKey string) []*externalCoreProc {
	var toStop []*externalCoreProc
	for len(m.procs) > maxExternalCoreProcesses {
		var oldestKey string
		var oldest *externalCoreProc
		for k, item := range m.procs {
			if k == excludeKey || item.active > 0 {
				continue
			}
			if oldest == nil || item.lastUsed.Before(oldest.lastUsed) {
				oldest = item
				oldestKey = k
			}
		}
		if oldest == nil {
			break
		}
		oldest.evicted = true
		delete(m.procs, oldestKey)
		toStop = append(toStop, oldest)
	}
	return toStop
}

func (m *externalCoreManager) releaseProc(proc *externalCoreProc) {
	var toStop []*externalCoreProc
	m.mu.Lock()
	if proc.active > 0 {
		proc.active--
	}
	proc.lastUsed = time.Now()
	if proc.active == 0 {
		if proc.evicted {
			toStop = append(toStop, proc)
		} else if len(m.procs) > maxExternalCoreProcesses {
			toStop = append(toStop, m.evictIdleOverflowLocked("")...)
		}
	}
	m.mu.Unlock()
	for _, p := range toStop {
		p.stop()
	}
}

func (m *externalCoreManager) acquire(
	ctx context.Context,
	coreName, exePath, nodeID string,
	configJSON []byte,
) (*externalCoreProc, func(), error) {
	sum := sha256.Sum256(append([]byte(exePath+"\x00"), configJSON...))
	key := coreName + "\x00" + nodeID

	m.mu.Lock()
	gen := m.gen
	if existing, ok := m.procs[key]; ok && existing.hash == sum && existing.alive() {
		existing.lastUsed = time.Now()
		existing.active++
		m.mu.Unlock()
		var once sync.Once
		return existing, func() { once.Do(func() { m.releaseProc(existing) }) }, nil
	}
	m.mu.Unlock()

	proc, err := m.launchProcess(ctx, key, coreName, exePath, nodeID, sum, configJSON)
	if err != nil {
		return nil, nil, err
	}

	var toStop []*externalCoreProc
	m.mu.Lock()
	if m.gen != gen {
		m.mu.Unlock()
		proc.stop()
		return nil, nil, errors.New("代理运行环境已重置")
	}
	if existing, ok := m.procs[key]; ok {
		if existing.hash == sum && existing.alive() {
			existing.lastUsed = time.Now()
			existing.active++
			m.mu.Unlock()
			proc.stop()
			var once sync.Once
			return existing, func() { once.Do(func() { m.releaseProc(existing) }) }, nil
		}
		existing.evicted = true
		if existing.active == 0 {
			toStop = append(toStop, existing)
		}
	}
	proc.active = 1
	m.procs[key] = proc

	// Bound total idle child processes without evicting processes with active sessions or tests.
	toStop = append(toStop, m.evictIdleOverflowLocked(key)...)
	m.mu.Unlock()

	for _, p := range toStop {
		p.stop()
	}
	var once sync.Once
	return proc, func() { once.Do(func() { m.releaseProc(proc) }) }, nil
}

func (m *externalCoreManager) launchProcess(
	ctx context.Context,
	key, coreName, exePath, nodeID string,
	sum [32]byte,
	configJSON []byte,
) (*externalCoreProc, error) {
	port, err := pickFreeLoopbackPort()
	if err != nil {
		return nil, errors.New("无法分配本地代理通道端口")
	}
	user := randomHexToken(12)
	pass := randomHexToken(16)
	socksAddr := fmt.Sprintf("127.0.0.1:%d", port)

	var cmd *exec.Cmd
	var tempDir string

	switch coreName {
	case ProxyCoreXray:
		cfgBytes, cfgErr := buildExternalXrayConfig(port, user, pass, configJSON)
		if cfgErr != nil {
			return nil, errors.New("无法生成外部 Xray 配置")
		}
		cmd = exec.Command(exePath, "run", "-c", "stdin:")
		cmd.Stdin = bytes.NewReader(cfgBytes)
	case ProxyCoreMihomo:
		dir, cfgPath, cfgErr := writeExternalMihomoConfig(port, user, pass, configJSON)
		if cfgErr != nil {
			return nil, errors.New("无法生成外部 mihomo 配置")
		}
		tempDir = dir
		cmd = exec.Command(exePath, "-d", dir, "-f", cfgPath)
	default:
		return nil, errors.New("不支持的代理内核")
	}

	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}

	if err := cmd.Start(); err != nil {
		if tempDir != "" {
			_ = os.RemoveAll(tempDir)
		}
		return nil, errors.New("无法启动所选版本的代理内核，请在「设置 → 关于」中切回内置版本")
	}
	m.assignToJob(cmd.Process.Pid)

	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()

	proc := &externalCoreProc{
		key:       key,
		coreName:  coreName,
		nodeID:    nodeID,
		hash:      sum,
		socksAddr: socksAddr,
		user:      user,
		pass:      pass,
		cmd:       cmd,
		tempDir:   tempDir,
		exited:    exited,
		lastUsed:  time.Now(),
	}

	if err := waitLoopbackReady(ctx, socksAddr, exited); err != nil {
		proc.stop()
		return nil, errors.New("外部代理内核启动超时或异常退出，请在「设置 → 关于」中切换其他版本")
	}
	return proc, nil
}

type externalRefConn struct {
	net.Conn
	release func()
}

func (c *externalRefConn) Close() error {
	err := c.Conn.Close()
	c.release()
	return err
}

func (m *externalCoreManager) dial(
	ctx context.Context,
	coreName, exePath, nodeID string,
	configJSON []byte,
	addr string,
) (net.Conn, error) {
	proc, release, err := m.acquire(ctx, coreName, exePath, nodeID, configJSON)
	if err != nil {
		return nil, err
	}
	d, err := proxy.SOCKS5("tcp", proc.socksAddr, &proxy.Auth{User: proc.user, Password: proc.pass}, proxy.Direct)
	if err != nil {
		release()
		return nil, err
	}
	conn, err := d.(proxy.ContextDialer).DialContext(ctx, "tcp", addr)
	if err != nil {
		release()
		return nil, err
	}
	return &externalRefConn{Conn: conn, release: release}, nil
}

func (m *externalCoreManager) urlTest(
	ctx context.Context,
	coreName, exePath, nodeID string,
	configJSON []byte,
	testURL string,
) (int, error) {
	proc, release, err := m.acquire(ctx, coreName, exePath, nodeID, configJSON)
	if err != nil {
		return 0, err
	}
	defer release()
	d, err := proxy.SOCKS5("tcp", proc.socksAddr, &proxy.Auth{User: proc.user, Password: proc.pass}, proxy.Direct)
	if err != nil {
		return 0, err
	}
	tr := &http.Transport{
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 6 * time.Second,
		DialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			return d.(proxy.ContextDialer).DialContext(dialCtx, "tcp", addr)
		},
	}
	defer tr.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, testURL, nil)
	if err != nil {
		return 0, err
	}
	started := time.Now()
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	ms := int(time.Since(started).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ms, nil
}

func (m *externalCoreManager) evictNodes(ids ...string) {
	if len(ids) == 0 {
		return
	}
	idSet := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		idSet[id] = struct{}{}
	}
	var toStop []*externalCoreProc
	m.mu.Lock()
	m.gen++
	for k, p := range m.procs {
		if _, match := idSet[p.nodeID]; match {
			p.evicted = true
			toStop = append(toStop, p)
			delete(m.procs, k)
		}
	}
	m.mu.Unlock()
	for _, p := range toStop {
		p.stop()
	}
}

func (m *externalCoreManager) evictCore(coreName string) {
	var toStop []*externalCoreProc
	m.mu.Lock()
	m.gen++
	for k, p := range m.procs {
		if p.coreName == coreName {
			p.evicted = true
			toStop = append(toStop, p)
			delete(m.procs, k)
		}
	}
	m.mu.Unlock()
	for _, p := range toStop {
		p.stop()
	}
}

func (m *externalCoreManager) closeAll() {
	m.mu.Lock()
	m.gen++
	toStop := make([]*externalCoreProc, 0, len(m.procs))
	for _, p := range m.procs {
		p.evicted = true
		toStop = append(toStop, p)
	}
	clear(m.procs)
	job := m.job
	m.job = 0
	m.mu.Unlock()

	for _, p := range toStop {
		p.stop()
	}
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
}

func pickFreeLoopbackPort() (int, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port, nil
}

func randomHexToken(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func buildExternalXrayConfig(port int, user, pass string, outboundJSON []byte) ([]byte, error) {
	outboundJSON = normalizeXrayOutboundJSON(outboundJSON)
	cfg := map[string]any{
		"log": map[string]any{
			"loglevel": "none",
			"access":   "none",
			"error":    "none",
		},
		"inbounds": []any{
			map[string]any{
				"tag":      "socks-in",
				"listen":   "127.0.0.1",
				"port":     port,
				"protocol": "socks",
				"settings": map[string]any{
					"auth": "password",
					"accounts": []any{
						map[string]any{"user": user, "pass": pass},
					},
					"udp": false,
				},
			},
		},
		"outbounds": []json.RawMessage{outboundJSON},
	}
	return json.Marshal(cfg)
}

func writeExternalMihomoConfig(port int, user, pass string, nodeJSON []byte) (string, string, error) {
	var nodeMap map[string]any
	if err := json.Unmarshal(nodeJSON, &nodeMap); err != nil {
		return "", "", err
	}
	nodeMap = sanitizeProxyMap(nodeMap)
	nodeName := "node"
	nodeMap["name"] = nodeName

	doc := map[string]any{
		"socks-port":     port,
		"bind-address":   "127.0.0.1",
		"allow-lan":      false,
		"authentication": []string{user + ":" + pass},
		"mode":           "global",
		"log-level":      "silent",
		"proxies":        []any{nodeMap},
		"proxy-groups": []any{
			map[string]any{
				"name":    "GLOBAL",
				"type":    "select",
				"proxies": []string{nodeName},
			},
		},
	}
	yamlBytes, err := yaml.Marshal(doc)
	if err != nil {
		return "", "", err
	}
	dir, err := os.MkdirTemp("", "termigo-mihomo-*")
	if err != nil {
		return "", "", err
	}
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, yamlBytes, 0600); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	return dir, cfgPath, nil
}

func waitLoopbackReady(ctx context.Context, addr string, exited <-chan struct{}) error {
	deadline := time.Now().Add(3500 * time.Millisecond)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return errors.New("process exited")
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		c, err := net.DialTimeout("tcp4", addr, 120*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return nil
		}
		select {
		case <-exited:
			return errors.New("process exited")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(60 * time.Millisecond):
		}
	}
	return errors.New("timeout waiting for loopback listener")
}

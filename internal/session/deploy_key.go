package session

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/kannafay/termigo/internal/host"
	"golang.org/x/crypto/ssh"
)

const deployKeyScript = `umask 077 && mkdir -p "$HOME/.ssh" && chmod 700 "$HOME/.ssh" && auth="$HOME/.ssh/authorized_keys" && touch "$auth" && chmod 600 "$auth" && key=$(cat) && fp=$(printf '%s\n' "$key" | awk '{print $1" "$2}') && if [ -z "$fp" ]; then exit 2; fi && if awk '{print $1" "$2}' "$auth" | grep -Fqx -- "$fp"; then printf 'EXISTS\n'; else printf '%s\n' "$key" >> "$auth" && printf 'ADDED\n'; fi`

// canonicalAuthorizedKey parses and re-marshals a public key line so only a
// single valid OpenSSH authorized_keys line with a clean comment is ever sent.
func canonicalAuthorizedKey(raw string) (string, error) {
	pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(raw))
	if err != nil {
		return "", errors.New("公钥格式无效")
	}
	base := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	comment = strings.TrimSpace(comment)
	if comment != "" {
		if len([]rune(comment)) > 120 || strings.IndexFunc(comment, unicode.IsControl) >= 0 {
			comment = ""
		}
	}
	if comment != "" {
		return base + " " + comment, nil
	}
	return base, nil
}

func deployAuthorizedKey(ctx context.Context, client *ssh.Client, rawPubKey string) (string, error) {
	line, err := canonicalAuthorizedKey(rawPubKey)
	if err != nil {
		return "", err
	}
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	sess, err := client.NewSession()
	if err != nil {
		return "", errors.New("无法在远程服务器创建执行通道")
	}
	defer sess.Close()
	stop := context.AfterFunc(runCtx, func() { _ = sess.Close() })
	defer stop()

	sess.Stdin = strings.NewReader(line + "\n")
	var out, errBuf bytes.Buffer
	sess.Stdout = &out
	sess.Stderr = &errBuf
	if err := sess.Run("sh -c '" + deployKeyScript + "'"); err != nil {
		if runCtx.Err() != nil {
			return "", errors.New("部署公钥超时或已取消")
		}
		return "", errors.New("部署公钥失败，请确认远程服务器支持 POSIX Shell 且 ~/.ssh 可写")
	}
	status := strings.TrimSpace(out.String())
	if status == "EXISTS" {
		return "exists", nil
	}
	if status == "ADDED" {
		return "added", nil
	}
	return "added", nil
}

type noopConnection struct{}

func (noopConnection) stop() {}

// DeployPublicKeyToSession appends a managed public key to ~/.ssh/authorized_keys
// over an existing built-in SSH terminal session without shell interpolation.
func (s *terminalService) DeployPublicKeyToSession(ctx context.Context, sessionID, keyID string) (string, error) {
	t := s.sessions.terminal(sessionID)
	if t == nil || t.sshClient == nil {
		return "", errors.New("当前会话不支持直接部署公钥")
	}
	pubLine, err := s.sessions.book.LookupSSHKeyPublic(keyID)
	if err != nil {
		return "", err
	}
	return deployAuthorizedKey(ctx, t.sshClient, pubLine)
}

// DeployPublicKeyToHost connects to a saved host using the standard route/login
// pipeline (supporting proxies, jump hosts, host-key trust, and password prompt),
// deploys the public key to ~/.ssh/authorized_keys, and closes the temporary link.
func (s *terminalService) DeployPublicKeyToHost(ctx context.Context, target host.Host, keyID string, login Login) (OpenResult, error) {
	pubLine, err := s.sessions.book.LookupSSHKeyPublic(keyID)
	if err != nil {
		return OpenResult{}, err
	}
	timeout := 20 * time.Second
	if len(target.JumpChain()) > 0 {
		timeout = 35 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var deployStatus string
	conn, result, err := s.sessions.login(runCtx, &target, login, func(ctx context.Context, h *host.Host, jumps []host.Host, login Login) (connection, error) {
		rawConn, err := s.sessions.dialRoute(ctx, *h, jumps, login)
		if err != nil {
			return nil, err
		}
		client, err := s.sessions.sshClient(ctx, rawConn, *h, login.Confirmed, s.sessions.authMethods(*h, login.Secret)...)
		if errors.Is(err, errPasswordRequired) || errors.Is(err, host.ErrPassphrase) {
			return nil, errors.New("请输入登录凭据以部署公钥")
		}
		if err != nil {
			return nil, err
		}
		defer client.Close()
		status, err := deployAuthorizedKey(ctx, client, pubLine)
		if err != nil {
			return nil, err
		}
		deployStatus = status
		return noopConnection{}, nil
	})
	if err != nil || conn == nil {
		return result, err
	}
	// Reuse OpenResult.ID to carry the deploy outcome ("added" or "exists") cleanly.
	result.ID = deployStatus
	return result, nil
}

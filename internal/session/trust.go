package session

import (
	"errors"
	"net"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type unknownHost struct {
	fingerprint string
	jump        bool
	jumpIndex   int
}

func (e *unknownHost) Error() string { return "请先确认主机指纹" }

var (
	errHostKey   = errors.New("服务器密钥已更改或不受信任，连接已中止，请核对主机指纹")
	errTrustFile = errors.New("无法读写 known_hosts，请检查文件和目录权限")
)

// Check the profile again on the confirmation handshake. A key mismatch or
// revocation can never be overridden by confirming a new fingerprint.
func (s *sshConnector) verifyHost(confirmed string) ssh.HostKeyCallback {
	return func(addr string, remote net.Addr, key ssh.PublicKey) error {
		s.trustMu.Lock()
		defer s.trustMu.Unlock()
		fp := ssh.FingerprintSHA256(key)
		if confirmed != "" && confirmed != fp {
			return errHostKey
		}
		path := filepath.Join(s.directory, "known_hosts")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return errTrustFile
		}
		defer f.Close()
		check, err := knownhosts.New(path)
		if err != nil {
			return errTrustFile
		}
		err = check(addr, remote, key)
		if err == nil {
			return nil
		}
		var missing *knownhosts.KeyError
		if !errors.As(err, &missing) || len(missing.Want) > 0 {
			return errHostKey
		}
		if confirmed == "" {
			return &unknownHost{fingerprint: fp}
		}
		// Existing OpenSSH entries may lack a trailing newline.
		if _, err := f.WriteString("\n" + knownhosts.Line([]string{addr}, key) + "\n"); err != nil || f.Sync() != nil {
			return errTrustFile
		}
		return nil
	}
}

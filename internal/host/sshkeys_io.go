package host

import (
	"bytes"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kannafay/termigo/internal/storage"
	"golang.org/x/crypto/ssh"
)

type LocalSSHKeyCandidate struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Algorithm   string `json:"algorithm,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Encrypted   bool   `json:"encrypted"`
	Imported    bool   `json:"imported,omitempty"`
}

type ExportSSHKeyRequest struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"` // "public" | "private"
	Path       string `json:"path"`
	Passphrase string `json:"passphrase,omitempty"`
}

func isSkippedSSHFile(name string) bool {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".pub"),
		strings.HasSuffix(lower, ".bak"),
		strings.HasSuffix(lower, ".old"),
		strings.HasSuffix(lower, ".tmp"),
		lower == "config",
		strings.HasPrefix(lower, "config."),
		lower == "known_hosts",
		strings.HasPrefix(lower, "known_hosts."),
		lower == "authorized_keys",
		strings.HasPrefix(lower, "authorized_keys."),
		lower == "environment",
		lower == "rc":
		return true
	default:
		return false
	}
}

func hasPrivateKeyHeader(raw []byte) bool {
	return bytes.Contains(raw, []byte("PRIVATE KEY-----"))
}

func inspectSiblingPub(path string) (algorithm, fingerprint string) {
	raw, err := os.ReadFile(path + ".pub")
	if err != nil || len(raw) > 16*1024 {
		return "", ""
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(raw)
	if err != nil {
		return "", ""
	}
	return describeKeyAlgorithm(nil, pub), ssh.FingerprintSHA256(pub)
}

func scanSSHDir(dir string, importedFingerprints map[string]bool) ([]LocalSSHKeyCandidate, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []LocalSSHKeyCandidate{}, nil
	}
	if err != nil {
		return nil, errors.New("无法读取 ~/.ssh 目录")
	}

	candidates := make([]LocalSSHKeyCandidate, 0)
	for _, de := range entries {
		if de.IsDir() || isSkippedSSHFile(de.Name()) {
			continue
		}
		fullPath := filepath.Join(dir, de.Name())
		info, err := os.Lstat(fullPath)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxIdentitySize {
			continue
		}
		raw, err := os.ReadFile(fullPath)
		if err != nil || !hasPrivateKeyHeader(raw) {
			clear(raw)
			continue
		}
		key, parseErr := ssh.ParseRawPrivateKey(bytes.TrimSpace(raw))
		clear(raw)

		var missing *ssh.PassphraseMissingError
		if errors.As(parseErr, &missing) {
			alg, fp := inspectSiblingPub(fullPath)
			candidates = append(candidates, LocalSSHKeyCandidate{
				Name:        de.Name(),
				Path:        fullPath,
				Algorithm:   alg,
				Fingerprint: fp,
				Encrypted:   true,
				Imported:    fp != "" && importedFingerprints[fp],
			})
			continue
		}
		if parseErr != nil {
			continue
		}
		signer, err := ssh.NewSignerFromKey(key)
		if err != nil {
			continue
		}
		fp := ssh.FingerprintSHA256(signer.PublicKey())
		candidates = append(candidates, LocalSSHKeyCandidate{
			Name:        de.Name(),
			Path:        fullPath,
			Algorithm:   describeKeyAlgorithm(key, signer.PublicKey()),
			Fingerprint: fp,
			Encrypted:   false,
			Imported:    importedFingerprints[fp],
		})
	}
	slices.SortFunc(candidates, func(a, b LocalSSHKeyCandidate) int {
		if a.Imported != b.Imported {
			if a.Imported {
				return 1
			}
			return -1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return candidates, nil
}

// ScanLocalSSHKeys inspects ~/.ssh for importable OpenSSH/PEM private keys.
func (s *Service) ScanLocalSSHKeys() ([]LocalSSHKeyCandidate, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil, errors.New("无法定位用户主目录")
	}
	s.mu.Lock()
	existing, err := s.loadSSHKeysLocked()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	fps := make(map[string]bool, len(existing))
	for _, rec := range existing {
		fps[rec.Fingerprint] = true
	}
	return scanSSHDir(filepath.Join(home, ".ssh"), fps)
}

// ExportSSHKey writes either the OpenSSH public key (.pub) or private key (PEM)
// for a managed vault key to the user-selected destination path.
func (s *Service) ExportSSHKey(req ExportSSHKeyRequest) error {
	target := strings.TrimSpace(req.Path)
	if target == "" || !filepath.IsAbs(target) {
		return errors.New("请选择有效的导出文件路径")
	}
	target = filepath.Clean(target)
	if len(req.Passphrase) > 4096 {
		return errors.New("密码或私钥口令过长")
	}

	s.mu.Lock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	i := slices.IndexFunc(keys, func(r sshKeyRecord) bool { return r.ID == req.ID })
	if i < 0 {
		s.mu.Unlock()
		return errors.New("所选 SSH 密钥已不存在")
	}
	rec := keys[i]

	switch req.Kind {
	case "public":
		pub := strings.TrimSpace(rec.PublicKey) + "\n"
		s.mu.Unlock()
		return storage.Replace(target, ".sshpub-*.tmp", func(w io.Writer) error {
			_, err := io.WriteString(w, pub)
			return err
		})
	case "private":
		var pemRaw []byte
		if rec.isPlain() {
			pemRaw = []byte(rec.PrivateKey)
		} else {
			if err := s.checkVault(); err != nil {
				s.mu.Unlock()
				return err
			}
			box, err := aead(s.key)
			if err != nil {
				s.mu.Unlock()
				return err
			}
			pemRaw, err = box.Open(nil, nil, rec.Box, sshKeyBinding(rec.ID, rec.Fingerprint))
			if err != nil {
				s.mu.Unlock()
				return ErrInvalidCredential
			}
		}
		s.mu.Unlock()
		defer clear(pemRaw)

		outBytes := pemRaw
		if req.Passphrase != "" {
			rawKey, err := ssh.ParseRawPrivateKey(pemRaw)
			if err != nil {
				return ErrInvalidCredential
			}
			pw := []byte(req.Passphrase)
			defer clear(pw)
			block, err := ssh.MarshalPrivateKeyWithPassphrase(rawKey, rec.Comment, pw)
			if err != nil {
				return errors.New("加密导出私钥失败")
			}
			defer clear(block.Bytes)
			outBytes = pem.EncodeToMemory(block)
			defer clear(outBytes)
		}
		return storage.Replace(target, ".sshkey-*.tmp", func(w io.Writer) error {
			_, err := w.Write(outBytes)
			return err
		})
	default:
		s.mu.Unlock()
		return errors.New("不支持的导出类型")
	}
}

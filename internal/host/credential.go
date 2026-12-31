package host

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"

	"golang.org/x/crypto/ssh"
)

// CredentialEdit is input-only. Empty edits preserve existing credentials.
type CredentialEdit struct {
	Action     string `json:"action"`
	Secret     string `json:"secret"`
	PrivateKey string `json:"privateKey,omitempty"`
}

func (h Host) validSecretMetadata() bool {
	if !h.HasSecret {
		return h.KeyFingerprint == ""
	}
	if h.KeyID != "" {
		return false
	}
	if h.Auth == AuthPassword {
		return h.KeyFingerprint == "" && h.IdentityFile == ""
	}
	return h.Auth == AuthKey && h.IdentityFile == "" && h.KeyFingerprint != ""
}

func (r record) validSecret() bool {
	if !r.Host.validSecretMetadata() {
		return false
	}
	if !r.HasSecret {
		return len(r.Box) == 0 && r.Password == "" && r.PrivateKey == ""
	}
	if len(r.Box) != 0 {
		return r.Password == "" && r.PrivateKey == ""
	}
	if r.Auth == AuthPassword {
		return r.Password != "" && r.PrivateKey == ""
	}
	return r.Auth == AuthKey && r.PrivateKey != "" && r.Password == ""
}

// Bind ciphertext to the login target, but permit renames and reorganising while locked.
func binding(h Host) []byte {
	data, _ := json.Marshal([]any{
		"termigo/credential/1", h.ID, h.Auth, h.Address, h.Port, h.User, h.KeyFingerprint,
	})
	return data
}

func (s *Service) updateCredential(old record, h Host, edit CredentialEdit) (record, error) {
	h.HasSecret = false
	h.KeyFingerprint = ""
	r := record{Host: h}
	encrypted, err := s.encryptCredentialsLocked()
	if err != nil {
		return record{}, err
	}
	switch edit.Action {
	case "":
		if old.HasSecret {
			r.HasSecret = true
			r.KeyFingerprint = old.KeyFingerprint
			if old.Auth != r.Auth || r.IdentityFile != "" {
				return record{}, errors.New("登录目标或认证方式已更改，请重新提供凭据或移除原凭据")
			}
			if old.isPlainSecret() {
				if !encrypted {
					r.Password = old.Password
					r.PrivateKey = old.PrivateKey
				} else {
					if err := s.checkVault(); err != nil {
						return record{}, err
					}
					box, err := aead(s.key)
					if err != nil {
						return record{}, err
					}
					plain := old.plainSecretBytes()
					defer clear(plain)
					r.Box = box.Seal(nil, nil, plain, binding(r.Host))
				}
			} else if !bytes.Equal(binding(old.Host), binding(r.Host)) {
				if err := s.checkVault(); err != nil {
					return record{}, err
				}
				box, err := aead(s.key)
				if err != nil {
					return record{}, err
				}
				data, err := box.Open(nil, nil, old.Box, binding(old.Host))
				if err != nil {
					return record{}, ErrInvalidCredential
				}
				defer clear(data)
				if encrypted {
					r.Box = box.Seal(nil, nil, data, binding(r.Host))
				} else if r.Auth == AuthPassword {
					r.Password = string(data)
				} else {
					r.PrivateKey = string(data)
				}
			} else {
				r.Box = old.Box
			}
		}
	case "forget":
		// The original private key file is never modified.
	case "store":
		if encrypted {
			if err := s.checkVault(); err != nil {
				return record{}, err
			}
		}
		data, err := r.secretInput(edit)
		if err != nil {
			return record{}, err
		}
		defer clear(data)
		r.HasSecret = true
		if encrypted {
			box, err := aead(s.key)
			if err != nil {
				return record{}, err
			}
			r.Box = box.Seal(nil, nil, data, binding(r.Host))
		} else if r.Auth == AuthPassword {
			r.Password = string(data)
		} else {
			r.PrivateKey = string(data)
		}
	default:
		return record{}, errors.New("无效的凭据操作")
	}
	if r.Auth == AuthKey && r.KeyID != "" {
		ok, err := s.hasSSHKeyLocked(r.KeyID)
		if err != nil {
			return record{}, err
		}
		if !ok {
			return record{}, errors.New("所选 SSH 密钥已不存在")
		}
		r.HasSecret = false
		r.KeyFingerprint = ""
		r.IdentityFile = ""
		r.Box = nil
		r.Password = ""
		r.PrivateKey = ""
		return r, nil
	}
	if r.Auth == AuthKey && !r.HasSecret && r.IdentityFile == "" {
		return record{}, errors.New("请选择私钥文件")
	}
	return r, nil
}

func (r *record) secretInput(edit CredentialEdit) ([]byte, error) {
	secret := edit.Secret
	if len(secret) > 4096 {
		return nil, errors.New("密码或私钥口令过长")
	}
	switch r.Auth {
	case AuthPassword:
		if secret == "" {
			return nil, errors.New("请输入要保存的 SSH 密码")
		}
		return []byte(secret), nil
	case AuthKey:
		key, fp, err := importIdentity(r.IdentityFile, edit)
		if err != nil {
			return nil, err
		}
		r.IdentityFile = ""
		r.KeyFingerprint = fp
		return key, nil
	default:
		return nil, errors.New("自动认证不保存凭据")
	}
}

var ErrPassphrase = errors.New("该私钥已加密，请输入私钥口令")

const maxIdentitySize = 128 * 1024

func readIdentity(path, passphrase string) (any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("无法打开私钥文件")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxIdentitySize {
		return nil, errors.New("请选择不超过 128 KB 的私钥文件")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxIdentitySize+1))
	defer clear(raw)
	if err != nil || len(raw) > maxIdentitySize {
		return nil, errors.New("无法读取私钥文件")
	}
	return parseIdentity(raw, passphrase)
}

func parseIdentity(raw []byte, passphrase string) (any, error) {
	key, err := ssh.ParseRawPrivateKey(raw)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		if passphrase == "" {
			return nil, ErrPassphrase
		}
		password := []byte(passphrase)
		defer clear(password)
		key, err = ssh.ParseRawPrivateKeyWithPassphrase(raw, password)
	}
	if err != nil {
		return nil, errors.New("私钥格式不支持或口令错误")
	}
	return key, nil
}

func importIdentity(path string, edit CredentialEdit) ([]byte, string, error) {
	var key any
	var err error
	if edit.PrivateKey != "" {
		if len(edit.PrivateKey) > maxIdentitySize {
			return nil, "", errors.New("私钥不能超过 128 KB")
		}
		raw := []byte(edit.PrivateKey)
		defer clear(raw)
		key, err = parseIdentity(bytes.TrimSpace(raw), edit.Secret)
	} else {
		key, err = readIdentity(path, edit.Secret)
	}
	if err != nil {
		return nil, "", err
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return nil, "", errors.New("不支持该私钥类型")
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return nil, "", errors.New("无法导入该私钥类型")
	}
	defer clear(block.Bytes)
	return pem.EncodeToMemory(block), ssh.FingerprintSHA256(signer.PublicKey()), nil
}

// FileAuthentication reads a referenced key only when the verified server offers
// public-key authentication.
func FileAuthentication(h Host, passphrase string) ssh.AuthMethod {
	return ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
		key, err := readIdentity(h.IdentityFile, passphrase)
		if err != nil {
			return nil, err
		}
		signer, err := ssh.NewSignerFromKey(key)
		if err != nil {
			return nil, ErrInvalidCredential
		}
		return []ssh.Signer{signer}, nil
	})
}

// Authentication stays off the Wails service's exported method set. The SSH
// callbacks read credentials only after host verification and recheck the lock.
func Authentication(s *Service, h Host) ssh.AuthMethod {
	return AuthMethods(s, h)[0]
}

// AuthMethods returns the ordered SSH auth methods for a vaulted host,
// including single-prompt keyboard-interactive fallback for PAM-only servers.
func AuthMethods(s *Service, h Host) []ssh.AuthMethod {
	if h.Auth == AuthPassword {
		secret := func() (string, error) {
			data, err := s.credential(h)
			if err != nil {
				return "", err
			}
			defer clear(data)
			return string(data), nil
		}
		return []ssh.AuthMethod{
			ssh.PasswordCallback(secret),
			ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				if len(questions) == 0 {
					return nil, nil
				}
				if len(questions) != 1 || echos[0] {
					return nil, errors.New("服务器要求交互式多步验证")
				}
				pw, err := secret()
				if err != nil {
					return nil, err
				}
				return []string{pw}, nil
			}),
		}
	}
	if h.Auth == AuthKey && h.KeyID != "" {
		return []ssh.AuthMethod{ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			signer, err := s.sshKeySigner(h.KeyID)
			if err != nil {
				return nil, err
			}
			return []ssh.Signer{signer}, nil
		})}
	}
	return []ssh.AuthMethod{ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
		data, err := s.credential(h)
		if err != nil {
			return nil, err
		}
		defer clear(data)
		signer, err := ssh.ParsePrivateKey(data)
		if err != nil || ssh.FingerprintSHA256(signer.PublicKey()) != h.KeyFingerprint {
			return nil, ErrInvalidCredential
		}
		return []ssh.Signer{signer}, nil
	})}
}

var ErrInvalidCredential = errors.New("凭据无法验证，请检查主机信息或重新保存凭据")

func (s *Service) credential(h Host) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return nil, err
	}
	i := index(items, h.ID)
	if i < 0 || !items[i].HasSecret || !bytes.Equal(binding(h), binding(items[i].Host)) {
		return nil, errors.New("主机凭据已更改，请重新打开会话")
	}
	if items[i].isPlainSecret() {
		return items[i].plainSecretBytes(), nil
	}
	if err := s.checkVault(); err != nil {
		return nil, err
	}
	box, err := aead(s.key)
	if err != nil {
		return nil, err
	}
	data, err := box.Open(nil, nil, items[i].Box, binding(h))
	if err != nil {
		return nil, ErrInvalidCredential
	}
	return data, nil
}

package host

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/kannafay/termigo/internal/storage"
)

type securitySettings struct {
	Version            int  `json:"version"`
	EncryptCredentials bool `json:"encryptCredentials"`
}

func cloneRecords(src []record) []record {
	dst := make([]record, len(src))
	for i, r := range src {
		r.Box = append([]byte(nil), r.Box...)
		dst[i] = r
	}
	return dst
}

// EnablePlaintextDefault switches new profiles to store saved credentials in
// plaintext locally by default while keeping optional encrypted storage.
//
//wails:ignore
func (s *Service) EnablePlaintextDefault() {
	s.mu.Lock()
	s.plaintextDefault = true
	s.mu.Unlock()
}

// SetOnEncryptionChange registers a callback invoked whenever the user switches
// credential encryption mode (e.g., to convert saved proxy passwords in lockstep).
//
//wails:ignore
func (s *Service) SetOnEncryptionChange(fn func(bool) error) {
	s.mu.Lock()
	s.onEncryptionChange = fn
	s.mu.Unlock()
}

// IsCredentialEncryptionEnabled returns the active credential encryption mode.
//
//wails:ignore
func (s *Service) IsCredentialEncryptionEnabled() bool {
	encrypted, err := s.CredentialEncryption()
	if err != nil {
		s.mu.Lock()
		fallback := !s.plaintextDefault
		s.mu.Unlock()
		return fallback
	}
	return encrypted
}

// CredentialEncryption reports whether saved host and proxy credentials are
// currently stored encrypted (true) or in plaintext (false).
func (s *Service) CredentialEncryption() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.encryptCredentialsLocked()
}

func (s *Service) encryptCredentialsLocked() (bool, error) {
	data, err := os.ReadFile(s.securityPath)
	if err == nil {
		var cfg securitySettings
		if json.Unmarshal(data, &cfg) != nil {
			return false, errors.New("无法读取安全设置，原文件已保留")
		}
		return cfg.EncryptCredentials, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, errors.New("无法访问安全设置")
	}
	if !s.plaintextDefault {
		return true, nil
	}
	items, err := s.load()
	if err != nil {
		return false, err
	}
	for _, r := range items {
		if r.isEncryptedSecret() {
			return true, nil
		}
	}
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return false, err
	}
	for _, k := range keys {
		if k.isEncrypted() {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) persistSecurityLocked(encrypted bool) error {
	data, err := json.MarshalIndent(securitySettings{
		Version:            1,
		EncryptCredentials: encrypted,
	}, "", "  ")
	if err != nil {
		return errors.New("保存安全设置失败")
	}
	data = append(data, '\n')
	if err := storage.Replace(s.securityPath, ".security-*.tmp", func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return errors.New("保存安全设置失败")
	}
	return nil
}

// SetCredentialEncryption switches between plaintext and encrypted local
// credential storage and immediately converts all saved host and proxy credentials.
func (s *Service) SetCredentialEncryption(encrypted bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.load()
	if err != nil {
		return err
	}
	original := cloneRecords(items)
	changed := false

	if encrypted {
		if err := s.checkVault(); err != nil {
			return err
		}
		box, err := aead(s.key)
		if err != nil {
			return err
		}
		for i := range items {
			if !items[i].isPlainSecret() {
				continue
			}
			plain := items[i].plainSecretBytes()
			items[i].Box = box.Seal(nil, nil, plain, binding(items[i].Host))
			clear(plain)
			items[i].Password = ""
			items[i].PrivateKey = ""
			changed = true
		}
	} else {
		hasEncrypted := slices.ContainsFunc(items, func(r record) bool { return r.isEncryptedSecret() })
		if hasEncrypted {
			if err := s.checkVault(); err != nil {
				return err
			}
			box, err := aead(s.key)
			if err != nil {
				return err
			}
			for i := range items {
				if !items[i].isEncryptedSecret() {
					continue
				}
				plain, err := box.Open(nil, nil, items[i].Box, binding(items[i].Host))
				if err != nil {
					return ErrInvalidCredential
				}
				if items[i].Auth == AuthPassword {
					items[i].Password = string(plain)
				} else {
					items[i].PrivateKey = string(plain)
				}
				clear(plain)
				items[i].Box = nil
				changed = true
			}
		}
	}

	if changed {
		if err := s.persist(items); err != nil {
			return err
		}
	}
	keysChanged, originalKeys, err := s.convertSSHKeysEncryptionLocked(encrypted)
	if err != nil {
		if changed {
			_ = s.persist(original)
		}
		return err
	}
	if s.onEncryptionChange != nil {
		if err := s.onEncryptionChange(encrypted); err != nil {
			if changed {
				_ = s.persist(original)
			}
			if keysChanged {
				_ = s.persistSSHKeysLocked(originalKeys)
			}
			return err
		}
	}
	if err := s.persistSecurityLocked(encrypted); err != nil {
		if changed {
			_ = s.persist(original)
		}
		if keysChanged {
			_ = s.persistSSHKeysLocked(originalKeys)
		}
		if s.onEncryptionChange != nil {
			_ = s.onEncryptionChange(!encrypted)
		}
		return err
	}
	return nil
}

// NeedsVault reports whether any of the given host IDs stores an encrypted
// credential requiring the vault to be unlocked.
//
//wails:ignore
func (s *Service) NeedsVault(ids ...string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return false, err
	}
	var keys []sshKeyRecord
	keysLoaded := false
	for _, id := range ids {
		if id == "" {
			continue
		}
		i := index(items, id)
		if i < 0 {
			continue
		}
		if items[i].isEncryptedSecret() {
			return true, nil
		}
		if items[i].KeyID != "" {
			if !keysLoaded {
				keys, err = s.loadSSHKeysLocked()
				if err != nil {
					return false, err
				}
				keysLoaded = true
			}
			if ki := slices.IndexFunc(keys, func(r sshKeyRecord) bool { return r.ID == items[i].KeyID }); ki >= 0 && keys[ki].isEncrypted() {
				return true, nil
			}
		}
	}
	return false, nil
}

// RevealPassword returns the saved SSH password for a single host on explicit user request.
func (s *Service) RevealPassword(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return "", err
	}
	i := index(items, id)
	if i < 0 {
		return "", ErrNotFound
	}
	rec := items[i]
	if !rec.HasSecret || rec.Auth != AuthPassword {
		return "", errors.New("该主机未保存密码")
	}
	if rec.isPlainSecret() {
		return rec.Password, nil
	}
	if err := s.checkVault(); err != nil {
		return "", err
	}
	box, err := aead(s.key)
	if err != nil {
		return "", err
	}
	plain, err := box.Open(nil, nil, rec.Box, binding(rec.Host))
	if err != nil {
		return "", ErrInvalidCredential
	}
	defer clear(plain)
	return string(plain), nil
}

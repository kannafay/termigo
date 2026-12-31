package host

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/kannafay/termigo/internal/storage"
)

var ErrLocked = errors.New("请先解锁凭据库")

const vaultVersion = "termigo/vault/1"

type envelope struct {
	Version string `json:"version"`
	Salt    []byte `json:"salt,omitempty"`
	Wrapped []byte `json:"wrappedKey"`
}

func aead(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Version 1 uses the memory-constrained Argon2id profile from RFC 9106.
func wrappingCipher(password string, salt []byte) (cipher.AEAD, error) {
	input := []byte(password)
	defer clear(input)
	key := argon2.IDKey(input, salt, 3, 64*1024, 4, 32)
	defer clear(key)
	return aead(key)
}

func (s *Service) VaultState() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.key) != 0 {
		if err := s.checkVault(); err != nil {
			return "", err
		}
		return "open", nil
	}
	if s.autoVault {
		opened, err := s.openOrCreateAutoVault()
		if err != nil {
			return "", err
		}
		if opened {
			return "open", nil
		}
		return "locked", nil
	}
	if _, err := os.Stat(s.vaultPath); errors.Is(err, os.ErrNotExist) {
		if err := s.checkNewVault(); err != nil {
			return "", err
		}
		return "new", nil
	} else if err != nil {
		return "", errors.New("无法访问凭据库")
	}
	return "locked", nil
}

func (s *Service) LockVault() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lockVault()
}

func (s *Service) lockVault() {
	clear(s.key)
	s.key = nil
	s.vaultDigest = [sha256.Size]byte{}
}

func (s *Service) readVault() ([]byte, error) {
	const limit = 4096
	f, err := os.Open(s.vaultPath)
	if err != nil {
		return nil, errors.New("无法打开 vault.json，请检查凭据库文件")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("凭据库格式无效，原文件已保留")
	}
	return data, nil
}

// A portable profile can disappear or change while the process stays open.
// The caller holds mu. Never keep using the old data key after a mismatch.
func (s *Service) checkVault() error {
	if len(s.key) == 0 {
		if s.autoVault {
			opened, err := s.openOrCreateAutoVault()
			if err != nil {
				return err
			}
			if opened {
				return nil
			}
		}
		return ErrLocked
	}
	data, err := s.readVault()
	if err != nil || sha256.Sum256(data) != s.vaultDigest {
		s.lockVault()
		return errors.New("凭据库已变化或无法读取，请恢复原文件并重新解锁")
	}
	return nil
}

func (s *Service) openOrCreateAutoVault() (bool, error) {
	if _, err := os.Stat(s.vaultPath); errors.Is(err, os.ErrNotExist) {
		if err := s.checkNewVault(); err != nil {
			return false, err
		}
		key := make([]byte, 32)
		defer clear(key)
		rand.Read(key)
		data, err := s.writeDPAPIVault(key, true)
		if err != nil {
			return false, err
		}
		clear(s.key)
		s.key = append([]byte{}, key...)
		s.vaultDigest = sha256.Sum256(data)
		return true, nil
	} else if err != nil {
		return false, errors.New("无法访问凭据库")
	}
	data, err := s.readVault()
	if err != nil {
		return false, err
	}
	var v envelope
	if json.Unmarshal(data, &v) != nil {
		return false, errors.New("凭据库格式无效，原文件已保留")
	}
	if v.Version == vaultVersion && len(v.Salt) == 16 {
		// Legacy master-password vault: requires one final unlock to migrate to DPAPI.
		return false, nil
	}
	if v.Version != vaultVersionDPAPI || len(v.Wrapped) == 0 {
		return false, errors.New("凭据库格式无效，原文件已保留")
	}
	key, err := dpapiUnprotect(v.Wrapped)
	if err != nil {
		return false, err
	}
	if len(key) != 32 {
		clear(key)
		return false, errors.New("凭据库格式无效，原文件已保留")
	}
	clear(s.key)
	s.key = key
	s.vaultDigest = sha256.Sum256(data)
	return true, nil
}

func (s *Service) writeDPAPIVault(key []byte, exclusive bool) ([]byte, error) {
	wrapped, err := dpapiProtect(key)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(envelope{Version: vaultVersionDPAPI, Wrapped: wrapped})
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if exclusive {
		f, err := os.OpenFile(s.vaultPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, errors.New("无法创建凭据库，请检查目录或重新打开设置")
		}
		if err := storage.WriteAndClose(f, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}); err != nil {
			_ = os.Remove(s.vaultPath)
			return nil, errors.New("凭据库写入失败")
		}
		return data, nil
	}
	if err := storage.Replace(s.vaultPath, "vault-*.tmp", func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}); err != nil {
		return nil, errors.New("凭据库写入失败")
	}
	return data, nil
}

func (s *Service) UnlockVault(password string, create bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(password) > 1024 || utf8.RuneCountInString(password) < 8 {
		return errors.New("主密码至少需要 8 个字符，最多 1024 字节")
	}
	if create {
		return s.createVault(password)
	}
	data, err := s.readVault()
	if err != nil {
		return err
	}
	var v envelope
	if json.Unmarshal(data, &v) != nil || v.Version != vaultVersion || len(v.Salt) != 16 {
		return errors.New("凭据库格式无效，原文件已保留")
	}
	box, err := wrappingCipher(password, v.Salt)
	if err != nil {
		return err
	}
	key, err := box.Open(nil, nil, v.Wrapped, []byte(v.Version))
	if err != nil || len(key) != 32 {
		return errors.New("主密码错误或凭据库已损坏")
	}
	clear(s.key)
	s.key = key
	s.vaultDigest = sha256.Sum256(data)
	if s.autoVault {
		if migrated, err := s.writeDPAPIVault(key, false); err == nil {
			s.vaultDigest = sha256.Sum256(migrated)
		}
	}
	return nil
}

func (s *Service) checkNewVault() error {
	items, err := s.load()
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.isEncryptedSecret() {
			return errors.New("已有加密凭据，请恢复原来的 vault.json")
		}
	}
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return err
	}
	for _, k := range keys {
		if k.isEncrypted() {
			return errors.New("已有加密凭据，请恢复原来的 vault.json")
		}
	}
	return nil
}

func (s *Service) createVault(password string) error {
	if err := s.checkNewVault(); err != nil {
		return err
	}
	v := envelope{Version: vaultVersion, Salt: make([]byte, 16)}
	rand.Read(v.Salt)
	box, err := wrappingCipher(password, v.Salt)
	if err != nil {
		return err
	}
	key := make([]byte, 32)
	defer clear(key)
	rand.Read(key)
	v.Wrapped = box.Seal(nil, nil, key, []byte(v.Version))
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	// Never overwrite an existing vault, including on a removable drive.
	f, err := os.OpenFile(s.vaultPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("无法创建凭据库，请检查目录或重新打开设置")
	}
	err = storage.WriteAndClose(f, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
	if err != nil {
		_ = os.Remove(s.vaultPath)
		return errors.New("凭据库写入失败")
	}
	clear(s.key)
	s.key = append([]byte{}, key...)
	s.vaultDigest = sha256.Sum256(data)
	return nil
}

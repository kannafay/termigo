package host

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kannafay/termigo/internal/storage"
	"golang.org/x/crypto/ssh"
)

const (
	SSHKeyAlgEd25519 = "ed25519"
	SSHKeyAlgRSA2048 = "rsa2048"
	SSHKeyAlgRSA4096 = "rsa4096"
)

// SSHKey exposes only public metadata of a managed key in the key vault.
type SSHKey struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Algorithm   string `json:"algorithm"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	Comment     string `json:"comment,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
	UsedBy      int    `json:"usedBy,omitempty"`
	Encrypted   bool   `json:"encrypted,omitempty"`
}

type GenerateSSHKeyRequest struct {
	Name      string `json:"name"`
	Algorithm string `json:"algorithm"`
	Comment   string `json:"comment,omitempty"`
}

type ImportSSHKeyRequest struct {
	Name       string `json:"name"`
	Path       string `json:"path,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

type sshKeyRecord struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Algorithm   string `json:"algorithm"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	Comment     string `json:"comment,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
	Box         []byte `json:"sealed,omitempty"`
	PrivateKey  string `json:"privateKey,omitempty"`
}

func (r sshKeyRecord) isEncrypted() bool {
	return len(r.Box) != 0
}

func (r sshKeyRecord) isPlain() bool {
	return r.PrivateKey != ""
}

func (r sshKeyRecord) valid() bool {
	if r.ID == "" || r.Name == "" || r.Fingerprint == "" || r.PublicKey == "" {
		return false
	}
	if r.isEncrypted() == r.isPlain() {
		return false
	}
	return true
}

func sshKeyBinding(id, fingerprint string) []byte {
	data, _ := json.Marshal([]any{"termigo/sshkey/1", id, fingerprint})
	return data
}

func cleanSSHKeyName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New("请输入密钥名称")
	}
	if len([]rune(name)) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errors.New("密钥名称长度不能超过 80 个字符且不能包含控制字符")
	}
	return name, nil
}

func cleanSSHKeyComment(raw string) (string, error) {
	comment := strings.TrimSpace(raw)
	if comment == "" {
		return "", nil
	}
	if len([]rune(comment)) > 120 || strings.IndexFunc(comment, unicode.IsControl) >= 0 {
		return "", errors.New("公钥备注不能超过 120 个字符且不能包含控制字符")
	}
	return comment, nil
}

func describeKeyAlgorithm(key any, pub ssh.PublicKey) string {
	switch k := key.(type) {
	case ed25519.PrivateKey, *ed25519.PrivateKey:
		return "Ed25519"
	case *rsa.PrivateKey:
		return fmt.Sprintf("RSA-%d", k.N.BitLen())
	case *ecdsa.PrivateKey:
		return fmt.Sprintf("ECDSA-%d", k.Curve.Params().BitSize)
	}
	switch pub.Type() {
	case ssh.KeyAlgoED25519:
		return "Ed25519"
	case ssh.KeyAlgoRSA:
		return "RSA"
	case ssh.KeyAlgoECDSA256:
		return "ECDSA-256"
	case ssh.KeyAlgoECDSA384:
		return "ECDSA-384"
	case ssh.KeyAlgoECDSA521:
		return "ECDSA-521"
	default:
		return pub.Type()
	}
}

func formatAuthorizedKeyLine(pub ssh.PublicKey, comment string) string {
	base := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	if comment != "" {
		return base + " " + comment
	}
	return base
}

func cloneSSHKeyRecords(src []sshKeyRecord) []sshKeyRecord {
	dst := make([]sshKeyRecord, len(src))
	for i, r := range src {
		r.Box = append([]byte(nil), r.Box...)
		dst[i] = r
	}
	return dst
}

func (s *Service) loadSSHKeysLocked() ([]sshKeyRecord, error) {
	data, err := os.ReadFile(s.keysPath)
	if errors.Is(err, os.ErrNotExist) {
		return []sshKeyRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []sshKeyRecord
	if json.Unmarshal(data, &items) != nil || items == nil {
		return nil, errors.New("无法读取 keys.json，原文件已保留，请检查文件格式")
	}
	seen := make(map[string]bool, len(items))
	for i, rec := range items {
		if seen[rec.ID] || !rec.valid() {
			return nil, fmt.Errorf("keys.json 中第 %d 条密钥无效，原文件已保留", i+1)
		}
		seen[rec.ID] = true
	}
	return items, nil
}

func (s *Service) persistSSHKeysLocked(items []sshKeyRecord) error {
	return storage.Replace(s.keysPath, ".keys-*.tmp", func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(items)
	})
}

func (s *Service) hasSSHKeyLocked(id string) (bool, error) {
	items, err := s.loadSSHKeysLocked()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(items, func(r sshKeyRecord) bool { return r.ID == id }), nil
}

func (s *Service) publicSSHKeysLocked(keys []sshKeyRecord) []SSHKey {
	usage := map[string]int{}
	if hosts, err := s.load(); err == nil {
		for _, h := range hosts {
			if h.KeyID != "" {
				usage[h.KeyID]++
			}
		}
	}
	out := make([]SSHKey, len(keys))
	for i, rec := range keys {
		out[i] = SSHKey{
			ID:          rec.ID,
			Name:        rec.Name,
			Algorithm:   rec.Algorithm,
			Fingerprint: rec.Fingerprint,
			PublicKey:   rec.PublicKey,
			Comment:     rec.Comment,
			CreatedAt:   rec.CreatedAt,
			UsedBy:      usage[rec.ID],
			Encrypted:   rec.isEncrypted(),
		}
	}
	return out
}

func (s *Service) sealSSHKeyLocked(rec *sshKeyRecord, pemBytes []byte) error {
	encrypted, err := s.encryptCredentialsLocked()
	if err != nil {
		return err
	}
	if encrypted {
		if err := s.checkVault(); err != nil {
			return err
		}
		box, err := aead(s.key)
		if err != nil {
			return err
		}
		rec.Box = box.Seal(nil, nil, pemBytes, sshKeyBinding(rec.ID, rec.Fingerprint))
		rec.PrivateKey = ""
		return nil
	}
	rec.Box = nil
	rec.PrivateKey = string(pemBytes)
	return nil
}

func (s *Service) ListSSHKeys() ([]SSHKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return nil, err
	}
	return s.publicSSHKeysLocked(keys), nil
}

func (s *Service) GenerateSSHKey(req GenerateSSHKeyRequest) (SSHKey, error) {
	name, err := cleanSSHKeyName(req.Name)
	if err != nil {
		return SSHKey{}, err
	}
	comment, err := cleanSSHKeyComment(req.Comment)
	if err != nil {
		return SSHKey{}, err
	}
	if comment == "" {
		comment = name
	}

	var privKey any
	switch strings.ToLower(strings.TrimSpace(req.Algorithm)) {
	case "", SSHKeyAlgEd25519:
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return SSHKey{}, errors.New("生成 SSH 密钥失败")
		}
		privKey = key
	case SSHKeyAlgRSA2048:
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return SSHKey{}, errors.New("生成 SSH 密钥失败")
		}
		privKey = key
	case SSHKeyAlgRSA4096:
		key, err := rsa.GenerateKey(rand.Reader, 4096)
		if err != nil {
			return SSHKey{}, errors.New("生成 SSH 密钥失败")
		}
		privKey = key
	default:
		return SSHKey{}, errors.New("不支持的密钥算法")
	}

	signer, err := ssh.NewSignerFromKey(privKey)
	if err != nil {
		return SSHKey{}, errors.New("生成 SSH 密钥失败")
	}
	block, err := ssh.MarshalPrivateKey(privKey, comment)
	if err != nil {
		return SSHKey{}, errors.New("生成 SSH 密钥失败")
	}
	defer clear(block.Bytes)
	pemBytes := pem.EncodeToMemory(block)
	defer clear(pemBytes)

	rec := sshKeyRecord{
		ID:          rand.Text(),
		Name:        name,
		Algorithm:   describeKeyAlgorithm(privKey, signer.PublicKey()),
		Fingerprint: ssh.FingerprintSHA256(signer.PublicKey()),
		PublicKey:   formatAuthorizedKeyLine(signer.PublicKey(), comment),
		Comment:     comment,
		CreatedAt:   time.Now().UnixMilli(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return SSHKey{}, err
	}
	if err := s.sealSSHKeyLocked(&rec, pemBytes); err != nil {
		return SSHKey{}, err
	}
	keys = append(keys, rec)
	if err := s.persistSSHKeysLocked(keys); err != nil {
		return SSHKey{}, err
	}
	return SSHKey{
		ID:          rec.ID,
		Name:        rec.Name,
		Algorithm:   rec.Algorithm,
		Fingerprint: rec.Fingerprint,
		PublicKey:   rec.PublicKey,
		Comment:     rec.Comment,
		CreatedAt:   rec.CreatedAt,
		Encrypted:   rec.isEncrypted(),
	}, nil
}

func (s *Service) ImportSSHKey(req ImportSSHKeyRequest) (SSHKey, error) {
	name, err := cleanSSHKeyName(req.Name)
	if err != nil {
		return SSHKey{}, err
	}
	if len(req.Passphrase) > 4096 {
		return SSHKey{}, errors.New("密码或私钥口令过长")
	}
	var privKey any
	if strings.TrimSpace(req.PrivateKey) != "" {
		if len(req.PrivateKey) > maxIdentitySize {
			return SSHKey{}, errors.New("私钥不能超过 128 KB")
		}
		raw := []byte(strings.TrimSpace(req.PrivateKey))
		defer clear(raw)
		privKey, err = parseIdentity(raw, req.Passphrase)
	} else if strings.TrimSpace(req.Path) != "" {
		privKey, err = readIdentity(strings.TrimSpace(req.Path), req.Passphrase)
	} else {
		return SSHKey{}, errors.New("请选择私钥文件或粘贴私钥内容")
	}
	if err != nil {
		return SSHKey{}, err
	}
	signer, err := ssh.NewSignerFromKey(privKey)
	if err != nil {
		return SSHKey{}, errors.New("不支持该私钥类型")
	}
	block, err := ssh.MarshalPrivateKey(privKey, name)
	if err != nil {
		return SSHKey{}, errors.New("无法导入该私钥类型")
	}
	defer clear(block.Bytes)
	pemBytes := pem.EncodeToMemory(block)
	defer clear(pemBytes)

	rec := sshKeyRecord{
		ID:          rand.Text(),
		Name:        name,
		Algorithm:   describeKeyAlgorithm(privKey, signer.PublicKey()),
		Fingerprint: ssh.FingerprintSHA256(signer.PublicKey()),
		PublicKey:   formatAuthorizedKeyLine(signer.PublicKey(), name),
		Comment:     name,
		CreatedAt:   time.Now().UnixMilli(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return SSHKey{}, err
	}
	if err := s.sealSSHKeyLocked(&rec, pemBytes); err != nil {
		return SSHKey{}, err
	}
	keys = append(keys, rec)
	if err := s.persistSSHKeysLocked(keys); err != nil {
		return SSHKey{}, err
	}
	return SSHKey{
		ID:          rec.ID,
		Name:        rec.Name,
		Algorithm:   rec.Algorithm,
		Fingerprint: rec.Fingerprint,
		PublicKey:   rec.PublicKey,
		Comment:     rec.Comment,
		CreatedAt:   rec.CreatedAt,
		Encrypted:   rec.isEncrypted(),
	}, nil
}

func (s *Service) RenameSSHKey(id, name string) ([]SSHKey, error) {
	cleaned, err := cleanSSHKeyName(name)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(keys, func(r sshKeyRecord) bool { return r.ID == id })
	if i < 0 {
		return nil, errors.New("所选 SSH 密钥已不存在")
	}
	keys[i].Name = cleaned
	if err := s.persistSSHKeysLocked(keys); err != nil {
		return nil, err
	}
	return s.publicSSHKeysLocked(keys), nil
}

func (s *Service) DeleteSSHKey(id string) ([]SSHKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(keys, func(r sshKeyRecord) bool { return r.ID == id })
	if i < 0 {
		return nil, errors.New("所选 SSH 密钥已不存在")
	}
	hosts, err := s.load()
	if err != nil {
		return nil, err
	}
	for _, h := range hosts {
		if h.KeyID == id {
			return nil, fmt.Errorf("「%s」正在使用此密钥，请先更改该主机的认证方式", h.Name)
		}
	}
	keys = slices.Delete(keys, i, i+1)
	if err := s.persistSSHKeysLocked(keys); err != nil {
		return nil, err
	}
	return s.publicSSHKeysLocked(keys), nil
}

// LookupSSHKeyPublic returns the canonical OpenSSH authorized_keys line for key deployment.
//
//wails:ignore
func (s *Service) LookupSSHKeyPublic(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(keys, func(r sshKeyRecord) bool { return r.ID == id })
	if i < 0 {
		return "", errors.New("所选 SSH 密钥已不存在")
	}
	return keys[i].PublicKey, nil
}

func (s *Service) sshKeySigner(id string) (ssh.Signer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(keys, func(r sshKeyRecord) bool { return r.ID == id })
	if i < 0 {
		return nil, errors.New("所选 SSH 密钥已不存在")
	}
	rec := keys[i]
	var data []byte
	if rec.isPlain() {
		data = []byte(rec.PrivateKey)
	} else {
		if err := s.checkVault(); err != nil {
			return nil, err
		}
		box, err := aead(s.key)
		if err != nil {
			return nil, err
		}
		data, err = box.Open(nil, nil, rec.Box, sshKeyBinding(rec.ID, rec.Fingerprint))
		if err != nil {
			return nil, ErrInvalidCredential
		}
	}
	defer clear(data)
	signer, err := ssh.ParsePrivateKey(data)
	if err != nil || ssh.FingerprintSHA256(signer.PublicKey()) != rec.Fingerprint {
		return nil, ErrInvalidCredential
	}
	return signer, nil
}

func (s *Service) convertSSHKeysEncryptionLocked(encrypted bool) (changed bool, original []sshKeyRecord, err error) {
	keys, err := s.loadSSHKeysLocked()
	if err != nil {
		return false, nil, err
	}
	original = cloneSSHKeyRecords(keys)
	if encrypted {
		hasPlain := slices.ContainsFunc(keys, func(r sshKeyRecord) bool { return r.isPlain() })
		if !hasPlain {
			return false, original, nil
		}
		if err := s.checkVault(); err != nil {
			return false, original, err
		}
		box, err := aead(s.key)
		if err != nil {
			return false, original, err
		}
		for i := range keys {
			if !keys[i].isPlain() {
				continue
			}
			plain := []byte(keys[i].PrivateKey)
			keys[i].Box = box.Seal(nil, nil, plain, sshKeyBinding(keys[i].ID, keys[i].Fingerprint))
			clear(plain)
			keys[i].PrivateKey = ""
			changed = true
		}
	} else {
		hasEncrypted := slices.ContainsFunc(keys, func(r sshKeyRecord) bool { return r.isEncrypted() })
		if !hasEncrypted {
			return false, original, nil
		}
		if err := s.checkVault(); err != nil {
			return false, original, err
		}
		box, err := aead(s.key)
		if err != nil {
			return false, original, err
		}
		for i := range keys {
			if !keys[i].isEncrypted() {
				continue
			}
			plain, err := box.Open(nil, nil, keys[i].Box, sshKeyBinding(keys[i].ID, keys[i].Fingerprint))
			if err != nil {
				return false, original, ErrInvalidCredential
			}
			keys[i].PrivateKey = string(plain)
			clear(plain)
			keys[i].Box = nil
			changed = true
		}
	}
	if changed {
		if err := s.persistSSHKeysLocked(keys); err != nil {
			return false, original, err
		}
	}
	return changed, original, nil
}

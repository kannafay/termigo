package host

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	plainBackupFormat      = "termigo"
	plainBackupVersion     = 2
	encryptedBackupFormat  = "termigo-encrypted"
	encryptedBackupVersion = 1
	encryptedBackupAAD     = "termigo-encrypted/1"
)

type EncryptedBackupEnvelope struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	KDF        string `json:"kdf"`
	Salt       []byte `json:"salt"`
	Ciphertext []byte `json:"ciphertext"`
}

type plainBackupHost struct {
	Host   Host   `json:"host"`
	Secret string `json:"secret,omitempty"`
}

type plainBackupEnvelope struct {
	Format     string            `json:"format"`
	Version    int               `json:"version"`
	Hosts      []plainBackupHost `json:"hosts"`
	ClientData json.RawMessage   `json:"clientData"`
}

type encryptedHost struct {
	Host   Host   `json:"host"`
	Secret []byte `json:"secret,omitempty"`
}

type encryptedPayload struct {
	Hosts      []encryptedHost `json:"hosts"`
	ClientData json.RawMessage `json:"clientData"`
}

type EncryptedImportResult struct {
	Hosts      []Host `json:"hosts"`
	Added      int    `json:"added"`
	Skipped    int    `json:"skipped"`
	Secrets    int    `json:"secrets"`
	Keys       int    `json:"keys"`
	ClientData string `json:"clientData"`
}

func validBackupPassphrase(passphrase string) error {
	if len(passphrase) > 1024 || utf8.RuneCountInString(passphrase) < 8 {
		return errors.New("备份口令至少需要 8 个字符，最多 1024 字节")
	}
	return nil
}

func (s *Service) exportBackupHostsLocked() ([]encryptedHost, error) {
	items, err := s.load()
	if err != nil {
		return nil, err
	}
	var keys []sshKeyRecord
	hasKeyRef := slices.ContainsFunc(items, func(r record) bool { return r.KeyID != "" })
	if hasKeyRef {
		keys, err = s.loadSSHKeysLocked()
		if err != nil {
			return nil, err
		}
	}
	keyByID := make(map[string]sshKeyRecord, len(keys))
	for _, k := range keys {
		keyByID[k.ID] = k
	}

	hasEncryptedSecrets := false
	for _, r := range items {
		if r.isEncryptedSecret() {
			hasEncryptedSecrets = true
			break
		}
		if r.KeyID != "" {
			if k, ok := keyByID[r.KeyID]; ok && k.isEncrypted() {
				hasEncryptedSecrets = true
				break
			}
		}
	}
	var vaultBox interface {
		Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
	}
	if hasEncryptedSecrets {
		if err := s.checkVault(); err != nil {
			return nil, err
		}
		box, err := aead(s.key)
		if err != nil {
			return nil, err
		}
		vaultBox = box
	}

	exported := make([]encryptedHost, 0, len(items))
	for _, r := range items {
		h := r.Host
		var secret []byte
		if r.isPlainSecret() {
			secret = r.plainSecretBytes()
		} else if r.isEncryptedSecret() {
			plain, err := vaultBox.Open(nil, nil, r.Box, binding(r.Host))
			if err != nil {
				for i := range exported {
					clear(exported[i].Secret)
				}
				return nil, ErrInvalidCredential
			}
			secret = plain
		} else if h.Auth == AuthKey && h.KeyID != "" {
			k, ok := keyByID[h.KeyID]
			if !ok {
				h.KeyID = ""
			} else {
				var pemBytes []byte
				if k.isPlain() {
					pemBytes = []byte(k.PrivateKey)
				} else {
					plain, err := vaultBox.Open(nil, nil, k.Box, sshKeyBinding(k.ID, k.Fingerprint))
					if err != nil {
						for i := range exported {
							clear(exported[i].Secret)
						}
						return nil, ErrInvalidCredential
					}
					pemBytes = plain
				}
				h.KeyID = ""
				h.IdentityFile = ""
				h.HasSecret = true
				h.KeyFingerprint = k.Fingerprint
				secret = pemBytes
			}
		} else if h.Auth == AuthKey {
			// Machine-specific local key paths do not transfer across devices.
			h.IdentityFile = ""
		}
		exported = append(exported, encryptedHost{Host: h, Secret: secret})
	}
	return exported, nil
}

// ExportBackup exports all hosts, saved credentials (plaintext), and WebView
// clientData as a version 2 Termigo JSON backup.
func (s *Service) ExportBackup(clientData string) (string, error) {
	if len(clientData) > 4<<20 || !json.Valid([]byte(clientData)) {
		return "", errors.New("配置数据无效")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	exported, err := s.exportBackupHostsLocked()
	if err != nil {
		return "", err
	}
	defer func() {
		for i := range exported {
			clear(exported[i].Secret)
		}
	}()

	plainHosts := make([]plainBackupHost, 0, len(exported))
	for _, entry := range exported {
		plainHosts = append(plainHosts, plainBackupHost{
			Host:   entry.Host,
			Secret: string(entry.Secret),
		})
	}
	env := plainBackupEnvelope{
		Format:     plainBackupFormat,
		Version:    plainBackupVersion,
		Hosts:      plainHosts,
		ClientData: json.RawMessage(clientData),
	}
	encoded, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded) + "\n", nil
}

// PreviewBackup validates a version 2 plaintext backup without touching disk
// or requiring the local vault to be unlocked.
func (s *Service) PreviewBackup(data string) (EncryptedImportResult, error) {
	return s.importPlainBackup(data, false)
}

// ImportBackup merges hosts and imports any saved credentials from a version 2
// plaintext backup, sealing them if local credential encryption is enabled.
func (s *Service) ImportBackup(data string) (EncryptedImportResult, error) {
	return s.importPlainBackup(data, true)
}

func (s *Service) importPlainBackup(data string, apply bool) (EncryptedImportResult, error) {
	if len(data) > 8<<20 {
		return EncryptedImportResult{}, errors.New("备份文件不能超过 8 MiB")
	}
	var env plainBackupEnvelope
	dec := json.NewDecoder(strings.NewReader(strings.TrimPrefix(data, "\uFEFF")))
	dec.DisallowUnknownFields()
	if dec.Decode(&env) != nil || dec.Decode(new(any)) != io.EOF ||
		env.Format != plainBackupFormat || env.Version != plainBackupVersion ||
		env.Hosts == nil || len(env.ClientData) == 0 {
		return EncryptedImportResult{}, errors.New("不支持的 Termigo 配置版本")
	}
	hosts := make([]encryptedHost, 0, len(env.Hosts))
	for _, entry := range env.Hosts {
		var secret []byte
		if entry.Secret != "" {
			secret = []byte(entry.Secret)
		}
		hosts = append(hosts, encryptedHost{Host: entry.Host, Secret: secret})
	}
	defer func() {
		for i := range hosts {
			clear(hosts[i].Secret)
		}
	}()
	return s.mergeBackupPayload(encryptedPayload{
		Hosts:      hosts,
		ClientData: env.ClientData,
	}, apply)
}

// ExportEncryptedBackup encrypts all hosts, vault-stored secrets (decrypted
// inside Go and immediately cleared), and WebView clientData using Argon2id + AES-256-GCM.
func (s *Service) ExportEncryptedBackup(passphrase string, clientData string) (string, error) {
	if err := validBackupPassphrase(passphrase); err != nil {
		return "", err
	}
	if len(clientData) > 4<<20 || !json.Valid([]byte(clientData)) {
		return "", errors.New("配置数据无效")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	exported, err := s.exportBackupHostsLocked()
	if err != nil {
		return "", err
	}
	defer func() {
		for i := range exported {
			clear(exported[i].Secret)
		}
	}()

	plain, err := json.Marshal(encryptedPayload{
		Hosts:      exported,
		ClientData: json.RawMessage(clientData),
	})
	if err != nil {
		return "", err
	}
	defer clear(plain)

	salt := make([]byte, 16)
	rand.Read(salt)
	box, err := wrappingCipher(passphrase, salt)
	if err != nil {
		return "", err
	}
	env := EncryptedBackupEnvelope{
		Format:     encryptedBackupFormat,
		Version:    encryptedBackupVersion,
		KDF:        "argon2id",
		Salt:       salt,
		Ciphertext: box.Seal(nil, nil, plain, []byte(encryptedBackupAAD)),
	}
	encoded, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded) + "\n", nil
}

// PreviewEncryptedBackup decrypts and validates an encrypted backup without
// touching hosts.json or requiring the local vault to be unlocked.
func (s *Service) PreviewEncryptedBackup(data string, passphrase string) (EncryptedImportResult, error) {
	return s.importEncryptedBackup(data, passphrase, false)
}

// ImportEncryptedBackup merges hosts and re-seals any imported secrets under
// the current machine's unlocked vault key in one atomic file replacement.
func (s *Service) ImportEncryptedBackup(data string, passphrase string) (EncryptedImportResult, error) {
	return s.importEncryptedBackup(data, passphrase, true)
}

func (s *Service) importEncryptedBackup(data string, passphrase string, apply bool) (EncryptedImportResult, error) {
	if len(data) > 8<<20 {
		return EncryptedImportResult{}, errors.New("备份文件不能超过 8 MiB")
	}
	if len(passphrase) == 0 || len(passphrase) > 1024 {
		return EncryptedImportResult{}, errors.New("请输入有效的备份口令")
	}
	var env EncryptedBackupEnvelope
	dec := json.NewDecoder(strings.NewReader(strings.TrimPrefix(data, "\uFEFF")))
	dec.DisallowUnknownFields()
	if dec.Decode(&env) != nil || dec.Decode(new(any)) != io.EOF ||
		env.Format != encryptedBackupFormat || env.Version != encryptedBackupVersion ||
		env.KDF != "argon2id" || len(env.Salt) != 16 || len(env.Ciphertext) == 0 {
		return EncryptedImportResult{}, errors.New("不支持的加密备份格式")
	}
	box, err := wrappingCipher(passphrase, env.Salt)
	if err != nil {
		return EncryptedImportResult{}, err
	}
	plain, err := box.Open(nil, nil, env.Ciphertext, []byte(encryptedBackupAAD))
	if err != nil {
		return EncryptedImportResult{}, errors.New("备份口令错误或文件已损坏")
	}
	defer clear(plain)

	var payload encryptedPayload
	pdec := json.NewDecoder(strings.NewReader(string(plain)))
	pdec.DisallowUnknownFields()
	if pdec.Decode(&payload) != nil || payload.Hosts == nil || pdec.Decode(new(any)) != io.EOF {
		return EncryptedImportResult{}, errors.New("加密备份内容无效")
	}
	defer func() {
		for i := range payload.Hosts {
			clear(payload.Hosts[i].Secret)
		}
	}()

	return s.mergeBackupPayload(payload, apply)
}

func (s *Service) mergeBackupPayload(payload encryptedPayload, apply bool) (EncryptedImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return EncryptedImportResult{}, err
	}
	existing := make(map[bookmark]string, len(items))
	for _, r := range items {
		existing[bookmarkOf(r.Host)] = r.ID
	}

	mapped := make(map[string]string, len(payload.Hosts))
	start := len(items)
	var result EncryptedImportResult
	result.ClientData = string(payload.ClientData)

	type pendingSecret struct {
		index  int
		secret []byte
	}
	var secretsToSeal []pendingSecret

	for i, entry := range payload.Hosts {
		h := entry.Host
		if h.ID == "" || mapped[h.ID] != "" || h.IdentityFile != "" || h.KeyID != "" {
			return EncryptedImportResult{}, fmt.Errorf("配置中的第 %d 台主机无效", i+1)
		}
		if h.HasSecret != (len(entry.Secret) > 0) {
			return EncryptedImportResult{}, fmt.Errorf("配置中的第 %d 台主机无效", i+1)
		}
		requiresKey := !h.HasSecret && h.Auth == AuthKey
		if requiresKey {
			h.Auth = AuthPassword
		}
		h, err = Normalize(h)
		if err != nil {
			return EncryptedImportResult{}, err
		}
		if !h.validSecretMetadata() {
			return EncryptedImportResult{}, fmt.Errorf("配置中的第 %d 台主机无效", i+1)
		}
		key := bookmarkOf(h)
		if id := existing[key]; id != "" {
			mapped[h.ID] = id
			result.Skipped++
			continue
		}
		id := rand.Text()
		mapped[h.ID] = id
		existing[key] = id
		h.ID = id
		rec := record{Host: h}
		if h.HasSecret {
			result.Secrets++
			secretsToSeal = append(secretsToSeal, pendingSecret{index: len(items), secret: entry.Secret})
		} else if requiresKey {
			result.Keys++
		}
		items = append(items, rec)
	}

	for i := start; i < len(items); i++ {
		h := &items[i].Host
		chain := h.JumpChain()
		if len(chain) == 0 {
			continue
		}
		remapped := make([]string, len(chain))
		for j, ref := range chain {
			id := mapped[ref]
			if id == "" || id == h.ID {
				return EncryptedImportResult{}, errors.New("配置中的跳板机引用无效")
			}
			remapped[j] = id
		}
		h.JumpID, h.JumpIDs, err = normalizeJumpChain(h.ID, "", remapped)
		if err != nil {
			return EncryptedImportResult{}, errors.New("配置中的跳板机引用无效")
		}
	}
	if err := validateJumpGraph(items); err != nil {
		return EncryptedImportResult{}, errors.New("配置中的跳板机引用无效")
	}

	result.Added = len(items) - start
	if apply && result.Added > 0 {
		if len(secretsToSeal) > 0 {
			encrypted, err := s.encryptCredentialsLocked()
			if err != nil {
				return EncryptedImportResult{}, err
			}
			if encrypted {
				if err := s.checkVault(); err != nil {
					return EncryptedImportResult{}, err
				}
				vaultBox, err := aead(s.key)
				if err != nil {
					return EncryptedImportResult{}, err
				}
				for _, ps := range secretsToSeal {
					items[ps.index].Box = vaultBox.Seal(nil, nil, ps.secret, binding(items[ps.index].Host))
				}
			} else {
				for _, ps := range secretsToSeal {
					if items[ps.index].Auth == AuthPassword {
						items[ps.index].Password = string(ps.secret)
					} else {
						items[ps.index].PrivateKey = string(ps.secret)
					}
				}
			}
		}
		if err := s.persist(items); err != nil {
			return EncryptedImportResult{}, err
		}
	}
	result.Hosts = public(items)
	return result, nil
}

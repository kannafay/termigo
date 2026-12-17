package host

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

// WebView storage holds only the envelope. Its associated data isolates it
// from credentials and binds it to one remote account and file.
const maxDraft = 4 << 20

var errDraft = errors.New("无法验证恢复草稿，请检查凭据库和文件")

func (s *Service) SealDraft(identity, value string) (string, error) {
	if identity == "" || len(identity) > 16384 || len(value) == 0 || len(value) > maxDraft {
		return "", errors.New("草稿过大，未保存恢复副本")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkVault(); err != nil {
		return "", err
	}
	box, err := aead(s.key)
	if err != nil {
		return "", err
	}
	plain := []byte(value)
	defer clear(plain)
	binding := sha256.Sum256([]byte("termigo/draft/1\x00" + identity))
	data := box.Seal(nil, nil, plain, binding[:])
	return base64.StdEncoding.EncodeToString(data), nil
}

func (s *Service) UnsealDraft(identity, sealed string) (string, error) {
	if identity == "" || len(identity) > 16384 || len(sealed) > base64.StdEncoding.EncodedLen(maxDraft+28) {
		return "", errDraft
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkVault(); err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", errDraft
	}
	box, err := aead(s.key)
	if err != nil {
		return "", err
	}
	binding := sha256.Sum256([]byte("termigo/draft/1\x00" + identity))
	plain, err := box.Open(nil, nil, data, binding[:])
	if err != nil {
		return "", errDraft
	}
	defer clear(plain)
	return string(plain), nil
}

package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// SaveBackup obtains the destination from the native picker, never from the
// WebView. A cancellation leaves existing files untouched.
func (s *Service) SaveBackup(data string) (bool, error) {
	if len(data) > 8<<20 || !json.Valid([]byte(data)) {
		return false, errors.New("配置无效或超过 8 MiB")
	}
	path, err := s.chooseBackup()
	if err != nil || path == "" {
		return false, err
	}
	if filepath.Ext(path) == "" {
		path += ".json"
		// The picker has not confirmed overwriting this different filename.
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return false, errors.New("目标文件已存在，请明确选择要替换的 JSON 文件")
		}
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return false, errors.New("请选择 JSON 文件")
	}
	dir := filepath.Dir(path)
	target, err := os.Stat(dir)
	if err != nil {
		return false, err
	}
	profile, err := os.Stat(s.profile.Directory)
	if err != nil {
		return false, err
	}
	if os.SameFile(target, profile) {
		return false, errors.New("请将备份保存到应用数据目录之外")
	}
	f, err := os.CreateTemp(dir, ".termigo-*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	return err == nil, err
}

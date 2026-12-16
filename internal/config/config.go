// Package config resolves a single data directory for each running copy of Termigo.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var version = "dev"

type Profile struct {
	Directory string `json:"directory"`
	Portable  bool   `json:"portable"`
	Version   string `json:"version"`
}

func Resolve(executable string, portable bool) (Profile, error) {
	dir := filepath.Dir(executable)
	if !portable {
		_, err := os.Stat(filepath.Join(dir, "portable.flag"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Profile{}, fmt.Errorf("检查便携模式失败: %w", err)
		}
		portable = err == nil
	}
	if portable {
		dir = filepath.Join(dir, "data")
	} else {
		userDir, err := os.UserConfigDir()
		if err != nil {
			return Profile{}, err
		}
		dir = filepath.Join(userDir, "Termigo")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Profile{}, fmt.Errorf("无法创建数据目录: %w", err)
	}
	return Profile{Directory: dir, Portable: portable, Version: version}, nil
}

type Service struct {
	profile      Profile
	chooseBackup func() (string, error)
}

func New(profile Profile, chooseBackup func() (string, error)) *Service {
	return &Service{profile: profile, chooseBackup: chooseBackup}
}

func (s *Service) Current() Profile { return s.profile }

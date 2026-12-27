// Package config resolves a single data directory for each running copy of Termigo.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var version = "dev"

type Profile struct {
	Directory string `json:"directory"`
	Portable  bool   `json:"portable"`
	Version   string `json:"version"`
}

func Resolve(executable string, portable bool) (Profile, error) {
	dir := filepath.Dir(executable)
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
	profile             Profile
	chooseBackup        func() (string, error)
	proxyMu             sync.Mutex
	proxy               storedProxy
	proxyLoaded         bool
	proxyEncrypt        bool
	proxyGen            uint64
	proxyNodesMu        sync.Mutex
	proxyNodes          storedProxyNodes
	proxyNodesLoad      bool
	proxyRuntime        *proxyNodeRuntime
	proxyCoresMu        sync.Mutex
	proxyCoreInstallMu  sync.Mutex
	proxyCoreReleases   map[string][]cachedCoreRelease
	coreAPIBaseOverride string
	systemProxyReader   func() rawSystemProxy
	testURLOverride     string
	windowMu            sync.Mutex
	resetWindow         func()
}

func New(profile Profile, chooseBackup func() (string, error)) *Service {
	return &Service{profile: profile, chooseBackup: chooseBackup, proxyEncrypt: true}
}

func (s *Service) Current() Profile { return s.profile }

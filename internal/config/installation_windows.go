package config

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Termigo`

// Only the executable registered by the per-user installer uses AppData.
// Copies on another drive or in another directory are independent.
func matchesInstallation(exe, dir string) bool {
	return filepath.IsAbs(dir) && strings.EqualFold(filepath.Join(dir, "Termigo.exe"), filepath.Clean(exe))
}

func installation(exe string, access uint32) (registry.Key, bool) {
	key, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|access)
	if err != nil {
		return 0, false
	}
	dir, _, err := key.GetStringValue("InstallLocation")
	if err != nil || !matchesInstallation(exe, dir) {
		key.Close()
		return 0, false
	}
	return key, true
}

func DefaultPortable(exe string) bool {
	key, installed := installation(exe, 0)
	if installed {
		key.Close()
	}
	return !installed
}

// A binary-only update keeps the NSIS uninstaller and its registry entry.
func SyncInstalledVersion(exe string) {
	key, ok := installation(exe, registry.SET_VALUE)
	if !ok {
		return
	}
	defer key.Close()
	if current, _, err := key.GetStringValue("DisplayVersion"); err == nil && current != version {
		_ = key.SetStringValue("DisplayVersion", version)
	}
}

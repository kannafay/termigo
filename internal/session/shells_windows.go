package session

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// LocalShell describes an installed Windows shell available for local tabs.
type LocalShell struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type shellSpec struct {
	LocalShell
	args []string
}

type shellEnv struct {
	getenv     func(string) string
	lookPath   func(string) (string, error)
	isFile     func(string) bool
	gitPaths   func() []string
	wslDistros func() (defaultName string, names []string)
}

func defaultShellEnv() shellEnv {
	return shellEnv{
		getenv:     os.Getenv,
		lookPath:   exec.LookPath,
		isFile:     isRegularFile,
		gitPaths:   readGitInstallPaths,
		wslDistros: readWSLDistros,
	}
}

func isRegularFile(path string) bool {
	if path == "" || !filepath.IsAbs(path) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func readGitInstallPaths() []string {
	var paths []string
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, subkey := range []string{`SOFTWARE\GitForWindows`, `SOFTWARE\WOW6432Node\GitForWindows`} {
			key, err := registry.OpenKey(root, subkey, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			if val, _, err := key.GetStringValue("InstallPath"); err == nil && val != "" {
				paths = append(paths, val)
			}
			_ = key.Close()
		}
	}
	return paths
}

func readWSLDistros() (string, []string) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Lxss`, registry.READ)
	if err != nil {
		return "", nil
	}
	defer key.Close()

	defaultGUID, _, _ := key.GetStringValue("DefaultDistribution")
	subkeys, err := key.ReadSubKeyNames(-1)
	if err != nil {
		return "", nil
	}
	var defaultName string
	var names []string
	for _, sub := range subkeys {
		sk, err := registry.OpenKey(key, sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, err := sk.GetStringValue("DistributionName")
		_ = sk.Close()
		if err != nil {
			continue
		}
		name = strings.TrimSpace(name)
		if !isInteractiveWSLDistro(name) {
			continue
		}
		names = append(names, name)
		if defaultGUID != "" && strings.EqualFold(sub, defaultGUID) {
			defaultName = name
		}
	}
	return defaultName, names
}

func isInteractiveWSLDistro(name string) bool {
	if name == "" {
		return false
	}
	lower := strings.ToLower(name)
	return lower != "docker-desktop" && lower != "docker-desktop-data"
}

func detectLocalShells(env shellEnv) []shellSpec {
	var specs []shellSpec
	systemRoot := env.getenv("SystemRoot")
	system32 := ""
	if systemRoot != "" && filepath.IsAbs(systemRoot) {
		system32 = filepath.Join(systemRoot, "System32")
	}

	if system32 != "" {
		ps := filepath.Join(system32, "WindowsPowerShell", "v1.0", "powershell.exe")
		if env.isFile(ps) {
			specs = append(specs, shellSpec{
				LocalShell: LocalShell{ID: "powershell", Name: "PowerShell", Path: ps},
				args:       []string{"-NoLogo", "-NoProfile"},
			})
		}
	}

	if pwsh := findPwsh(env); pwsh != "" {
		specs = append(specs, shellSpec{
			LocalShell: LocalShell{ID: "pwsh", Name: "PowerShell 7", Path: pwsh},
			args:       []string{"-NoLogo"},
		})
	}

	if gitBash := findGitBash(env); gitBash != "" {
		specs = append(specs, shellSpec{
			LocalShell: LocalShell{ID: "gitbash", Name: "Git Bash", Path: gitBash},
			args:       []string{"--login", "-i"},
		})
	}

	if system32 != "" {
		wsl := filepath.Join(system32, "wsl.exe")
		if env.isFile(wsl) {
			defaultDistro, distros := env.wslDistros()
			distros = normalizeWSLDistros(defaultDistro, distros)
			if len(distros) == 1 {
				specs = append(specs, shellSpec{
					LocalShell: LocalShell{ID: "wsl", Name: "WSL · " + distros[0], Path: wsl},
					args:       []string{"-d", distros[0], "--cd", "~"},
				})
			} else if len(distros) > 1 {
				specs = append(specs, shellSpec{
					LocalShell: LocalShell{ID: "wsl", Name: "WSL", Path: wsl},
					args:       []string{"-d", distros[0], "--cd", "~"},
				})
				for _, distro := range distros {
					specs = append(specs, shellSpec{
						LocalShell: LocalShell{ID: "wsl:" + distro, Name: "WSL · " + distro, Path: wsl},
						args:       []string{"-d", distro, "--cd", "~"},
					})
				}
			}
		}
	}

	if system32 != "" {
		cmd := filepath.Join(system32, "cmd.exe")
		if env.isFile(cmd) {
			specs = append(specs, shellSpec{
				LocalShell: LocalShell{ID: "cmd", Name: "CMD", Path: cmd},
			})
		}
	}
	return specs
}

func normalizeWSLDistros(defaultName string, names []string) []string {
	var unique []string
	seen := make(map[string]struct{}, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if !isInteractiveWSLDistro(name) {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, name)
	}
	slices.SortFunc(unique, func(a, b string) int {
		aDefault := defaultName != "" && strings.EqualFold(a, defaultName)
		bDefault := defaultName != "" && strings.EqualFold(b, defaultName)
		if aDefault != bDefault {
			if aDefault {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return unique
}

func firstExisting(env shellEnv, candidates []string) string {
	for _, c := range candidates {
		if c != "" && env.isFile(c) {
			return c
		}
	}
	return ""
}

func findPwsh(env shellEnv) string {
	var candidates []string
	if found, err := env.lookPath("pwsh.exe"); err == nil {
		candidates = append(candidates, found)
	}
	for _, root := range []string{env.getenv("ProgramFiles"), env.getenv("ProgramFiles(x86)")} {
		if root != "" {
			candidates = append(candidates, filepath.Join(root, "PowerShell", "7", "pwsh.exe"))
		}
	}
	if local := env.getenv("LocalAppData"); local != "" {
		candidates = append(candidates, filepath.Join(local, "Microsoft", "WindowsApps", "pwsh.exe"))
	}
	return firstExisting(env, candidates)
}

func findGitBash(env shellEnv) string {
	var candidates []string
	for _, root := range env.gitPaths() {
		candidates = append(candidates, filepath.Join(root, "bin", "bash.exe"))
	}
	for _, root := range []string{env.getenv("ProgramFiles"), env.getenv("ProgramFiles(x86)")} {
		if root != "" {
			candidates = append(candidates, filepath.Join(root, "Git", "bin", "bash.exe"))
		}
	}
	if local := env.getenv("LocalAppData"); local != "" {
		candidates = append(candidates, filepath.Join(local, "Programs", "Git", "bin", "bash.exe"))
	}
	if gitExe, err := env.lookPath("git.exe"); err == nil && filepath.IsAbs(gitExe) {
		dir := filepath.Dir(gitExe)
		base := strings.ToLower(filepath.Base(dir))
		if base == "cmd" || base == "bin" {
			candidates = append(candidates, filepath.Join(filepath.Dir(dir), "bin", "bash.exe"))
		}
	}
	return firstExisting(env, candidates)
}

func system32Dir(env shellEnv) string {
	systemRoot := env.getenv("SystemRoot")
	if systemRoot == "" || !filepath.IsAbs(systemRoot) {
		return ""
	}
	return filepath.Join(systemRoot, "System32")
}

func resolveLocalShell(env shellEnv, id string) (string, []string, error) {
	system32 := system32Dir(env)
	switch id {
	case "", "powershell":
		if system32 == "" {
			return "", nil, errors.New("无法定位 Windows 系统目录")
		}
		ps := filepath.Join(system32, "WindowsPowerShell", "v1.0", "powershell.exe")
		if id != "" && !env.isFile(ps) {
			return "", nil, errors.New("未找到指定的本地 Shell")
		}
		return ps, []string{"-NoLogo", "-NoProfile"}, nil
	case "cmd":
		if system32 == "" {
			return "", nil, errors.New("无法定位 Windows 系统目录")
		}
		cmd := filepath.Join(system32, "cmd.exe")
		if !env.isFile(cmd) {
			return "", nil, errors.New("未找到指定的本地 Shell")
		}
		return cmd, nil, nil
	case "pwsh":
		if pwsh := findPwsh(env); pwsh != "" {
			return pwsh, []string{"-NoLogo"}, nil
		}
		return "", nil, errors.New("未找到指定的本地 Shell")
	case "gitbash":
		if gitBash := findGitBash(env); gitBash != "" {
			return gitBash, []string{"--login", "-i"}, nil
		}
		return "", nil, errors.New("未找到指定的本地 Shell")
	}

	if id == "wsl" || strings.HasPrefix(id, "wsl:") {
		if system32 == "" {
			return "", nil, errors.New("无法定位 Windows 系统目录")
		}
		wsl := filepath.Join(system32, "wsl.exe")
		if !env.isFile(wsl) {
			return "", nil, errors.New("未找到指定的本地 Shell")
		}
		defaultDistro, distros := env.wslDistros()
		distros = normalizeWSLDistros(defaultDistro, distros)
		if len(distros) == 0 {
			return "", nil, errors.New("未找到指定的本地 Shell")
		}
		if id == "wsl" {
			return wsl, []string{"-d", distros[0], "--cd", "~"}, nil
		}
		distro := strings.TrimPrefix(id, "wsl:")
		if distro != "" {
			for _, candidate := range distros {
				if strings.EqualFold(candidate, distro) {
					return wsl, []string{"-d", candidate, "--cd", "~"}, nil
				}
			}
		}
	}
	return "", nil, errors.New("未找到指定的本地 Shell")
}

// LocalShells returns all detected local Windows shells in display order.
func (s *terminalService) LocalShells() []LocalShell {
	specs := detectLocalShells(defaultShellEnv())
	shells := make([]LocalShell, len(specs))
	for i, spec := range specs {
		shells[i] = spec.LocalShell
	}
	return shells
}

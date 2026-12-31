package host

import (
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const (
	maxSSHConfigBytes = 1 << 20
	maxSSHConfigDepth = 5
	maxSSHConfigFiles = 32
)

type SSHConfigEntry struct {
	Alias       string   `json:"alias"`
	Host        Host     `json:"host"`
	JumpAliases []string `json:"jumpAliases,omitempty"`
	Duplicate   bool     `json:"duplicate,omitempty"`
}

type SSHConfigPreview struct {
	Token     string           `json:"token"`
	Source    string           `json:"source"`
	Entries   []SSHConfigEntry `json:"entries"`
	Ignored   int              `json:"ignored,omitempty"`
	Missing   bool             `json:"missing,omitempty"`
	Cancelled bool             `json:"cancelled,omitempty"`
}

// PreviewSSHConfig parses ~/.ssh/config or a user-chosen OpenSSH config file
// without modifying hosts.json. The parsed snapshot is bound to a random token
// so ImportSSHConfig never accepts arbitrary file paths from the renderer.
func (s *Service) PreviewSSHConfig(pickFile bool, english bool) (SSHConfigPreview, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return SSHConfigPreview{}, errors.New("无法定位用户主目录")
	}
	var source string
	if pickFile {
		s.mu.Lock()
		pick := s.pickSSHConfig
		s.mu.Unlock()
		if pick == nil {
			return SSHConfigPreview{}, errors.New("无法打开选择文件窗口")
		}
		source, err = pick(english)
		if err != nil {
			return SSHConfigPreview{}, errors.New("无法打开选择文件窗口")
		}
		if source == "" {
			return SSHConfigPreview{Cancelled: true, Entries: []SSHConfigEntry{}}, nil
		}
	} else {
		source = filepath.Join(home, ".ssh", "config")
	}
	return s.previewSSHConfigFrom(source, home, currentOSUser())
}

func (s *Service) previewSSHConfigFrom(source, home, defaultUser string) (SSHConfigPreview, error) {
	info, err := os.Stat(source)
	if errors.Is(err, os.ErrNotExist) {
		return SSHConfigPreview{Source: source, Entries: []SSHConfigEntry{}, Missing: true}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return SSHConfigPreview{}, errors.New("无法读取 SSH 配置文件")
	}
	entries, ignored, err := parseSSHConfigFile(source, home, defaultUser)
	if err != nil {
		return SSHConfigPreview{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return SSHConfigPreview{}, err
	}
	existing := make(map[bookmark]bool, len(items))
	for _, r := range items {
		existing[bookmarkOf(r.Host)] = true
	}
	for i := range entries {
		entries[i].Duplicate = existing[bookmarkOf(entries[i].Host)]
	}
	token := rand.Text()
	s.sshPreviewToken = token
	s.sshPreview = slices.Clone(entries)
	return SSHConfigPreview{
		Token:   token,
		Source:  source,
		Entries: entries,
		Ignored: ignored,
	}, nil
}

// ImportSSHConfig merges the selected aliases from the most recent preview into hosts.json.
func (s *Service) ImportSSHConfig(token string, aliases []string, group string) (ImportResult, error) {
	group = strings.TrimSpace(group)
	if len([]rune(group)) > 40 || strings.IndexFunc(group, unicode.IsControl) >= 0 {
		return ImportResult{}, errors.New("请检查名称和分组长度及特殊字符")
	}
	if len(aliases) == 0 {
		return ImportResult{}, errors.New("请至少选择一台要导入的主机")
	}
	selected := make(map[string]bool, len(aliases))
	for _, alias := range aliases {
		selected[alias] = true
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if token == "" || token != s.sshPreviewToken || len(s.sshPreview) == 0 {
		return ImportResult{}, errors.New("导入预览已过期，请重新扫描 SSH 配置")
	}
	items, err := s.load()
	if err != nil {
		return ImportResult{}, err
	}
	existing := make(map[bookmark]string, len(items))
	byName := make(map[string]string, len(items))
	for _, r := range items {
		existing[bookmarkOf(r.Host)] = r.ID
		key := strings.ToLower(r.Name)
		if byName[key] == "" {
			byName[key] = r.ID
		}
	}

	aliasIDs := make(map[string]string, len(s.sshPreview))
	for _, entry := range s.sshPreview {
		if id := existing[bookmarkOf(entry.Host)]; id != "" {
			aliasIDs[strings.ToLower(entry.Alias)] = id
		}
	}

	type pendingJump struct {
		index   int
		aliases []string
	}
	var jumps []pendingJump
	start := len(items)
	var result ImportResult

	for _, entry := range s.sshPreview {
		if !selected[entry.Alias] {
			continue
		}
		h := entry.Host
		h.ID = ""
		h.Group = group
		h.JumpID = ""
		h.JumpIDs = nil
		h, err = Normalize(h)
		if err != nil {
			return ImportResult{}, err
		}
		key := bookmarkOf(h)
		if id := existing[key]; id != "" {
			aliasIDs[strings.ToLower(entry.Alias)] = id
			result.Skipped++
			continue
		}
		id := rand.Text()
		h.ID = id
		existing[key] = id
		aliasIDs[strings.ToLower(entry.Alias)] = id
		if byName[strings.ToLower(h.Name)] == "" {
			byName[strings.ToLower(h.Name)] = id
		}
		idx := len(items)
		items = append(items, record{Host: h})
		if len(entry.JumpAliases) > 0 {
			jumps = append(jumps, pendingJump{index: idx, aliases: entry.JumpAliases})
		}
	}

	// Resolve ProxyJump chains against newly imported aliases and existing saved hosts.
	for _, pj := range jumps {
		h := &items[pj.index].Host
		resolved := make([]string, 0, len(pj.aliases))
		complete := true
		for _, hopAlias := range pj.aliases {
			lookup := strings.ToLower(hopAlias)
			id := aliasIDs[lookup]
			if id == "" {
				id = byName[lookup]
			}
			if id == "" || id == h.ID {
				complete = false
				break
			}
			resolved = append(resolved, id)
		}
		if !complete || len(resolved) == 0 {
			continue
		}
		jumpID, jumpIDs, err := normalizeJumpChain(h.ID, "", resolved)
		if err != nil {
			continue
		}
		prevID, prevIDs := h.JumpID, h.JumpIDs
		h.JumpID, h.JumpIDs = jumpID, jumpIDs
		if validateJumpGraph(items) != nil {
			h.JumpID, h.JumpIDs = prevID, prevIDs
		}
	}

	result.Added = len(items) - start
	if result.Added > 0 {
		if err := s.persist(items); err != nil {
			return ImportResult{}, err
		}
	}
	s.sshPreviewToken = ""
	s.sshPreview = nil
	result.Hosts = public(items)
	return result, nil
}

type sshOption struct {
	key  string
	args []string
}

type sshBlock struct {
	scopes   [][]string // enclosing Host scopes from conditional Include directives
	patterns []string
	ignored  bool // Match blocks are skipped to avoid conditional pollution
	options  []sshOption
}

func cloneSSHScopes(scopes [][]string) [][]string {
	if len(scopes) == 0 {
		return nil
	}
	out := make([][]string, len(scopes))
	for i, s := range scopes {
		out[i] = slices.Clone(s)
	}
	return out
}

func blockMatchesAlias(block sshBlock, alias string) bool {
	for _, scope := range block.scopes {
		if !matchSSHPatterns(scope, alias) {
			return false
		}
	}
	return matchSSHPatterns(block.patterns, alias)
}

type sshParseState struct {
	home  string
	files int
}

func parseSSHConfigFile(path, home, defaultUser string) ([]SSHConfigEntry, int, error) {
	state := &sshParseState{home: home}
	blocks, err := state.readBlocks(path, 0, nil)
	if err != nil {
		return nil, 0, err
	}
	var aliases []string
	seenAlias := map[string]bool{}
	for _, b := range blocks {
		if b.ignored {
			continue
		}
		for _, pat := range b.patterns {
			if pat == "" || strings.HasPrefix(pat, "!") || strings.ContainsAny(pat, "*?") {
				continue
			}
			if !blockMatchesAlias(b, pat) {
				continue
			}
			if !seenAlias[pat] {
				seenAlias[pat] = true
				aliases = append(aliases, pat)
			}
		}
	}
	entries := make([]SSHConfigEntry, 0, len(aliases))
	ignored := 0
	for _, alias := range aliases {
		entry, ok := buildSSHConfigEntry(alias, blocks, home, defaultUser)
		if !ok {
			ignored++
			continue
		}
		entries = append(entries, entry)
	}
	return entries, ignored, nil
}

func (st *sshParseState) readBlocks(path string, depth int, inherited [][]string) ([]sshBlock, error) {
	if depth > maxSSHConfigDepth || st.files >= maxSSHConfigFiles {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		if depth > 0 {
			return nil, nil
		}
		return nil, errors.New("无法读取 SSH 配置文件")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSSHConfigBytes {
		if depth > 0 {
			return nil, nil
		}
		return nil, errors.New("SSH 配置文件不能超过 1 MiB")
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxSSHConfigBytes+1))
	if err != nil || len(raw) > maxSSHConfigBytes {
		if depth > 0 {
			return nil, nil
		}
		return nil, errors.New("无法读取 SSH 配置文件")
	}
	st.files++

	text := strings.TrimPrefix(string(raw), "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	dir := filepath.Dir(path)

	var blocks []sshBlock
	current := sshBlock{scopes: cloneSSHScopes(inherited), patterns: []string{"*"}}
	hasCurrent := false

	flush := func() {
		if hasCurrent && (len(current.options) > 0 || (!current.ignored && len(current.patterns) > 0)) {
			blocks = append(blocks, current)
		}
		hasCurrent = false
	}

	for _, line := range strings.Split(text, "\n") {
		key, args := parseSSHLine(line)
		if key == "" || len(args) == 0 {
			continue
		}
		switch key {
		case "host":
			flush()
			current = sshBlock{scopes: cloneSSHScopes(inherited), patterns: args}
			hasCurrent = true
		case "match":
			flush()
			current = sshBlock{ignored: true}
			hasCurrent = true
		case "include":
			if current.ignored {
				continue
			}
			nextScopes := cloneSSHScopes(inherited)
			var resumePatterns []string
			if hasCurrent {
				resumePatterns = slices.Clone(current.patterns)
				nextScopes = append(nextScopes, slices.Clone(current.patterns))
				flush()
			}
			for _, pattern := range args {
				resolved := expandTilde(pattern, st.home)
				if !filepath.IsAbs(resolved) {
					resolved = filepath.Join(dir, resolved)
				}
				matches, err := filepath.Glob(resolved)
				if err != nil || len(matches) == 0 {
					continue
				}
				sort.Strings(matches)
				for _, m := range matches {
					sub, err := st.readBlocks(m, depth+1, nextScopes)
					if err == nil {
						blocks = append(blocks, sub...)
					}
				}
			}
			if len(resumePatterns) > 0 {
				current = sshBlock{scopes: cloneSSHScopes(inherited), patterns: resumePatterns}
				hasCurrent = true
			}
		default:
			if current.ignored {
				continue
			}
			hasCurrent = true
			current.options = append(current.options, sshOption{key: key, args: args})
		}
	}
	flush()
	return blocks, nil
}

func parseSSHLine(line string) (string, []string) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "#") {
		return "", nil
	}
	i := 0
	for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '=' {
		i++
	}
	key := strings.ToLower(s[:i])
	rest := strings.TrimSpace(s[i:])
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimSpace(rest[1:])
	}
	if key == "" || rest == "" {
		return "", nil
	}
	var args []string
	for len(rest) > 0 {
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			break
		}
		if rest[0] == '"' {
			end := strings.IndexByte(rest[1:], '"')
			if end < 0 {
				args = append(args, rest[1:])
				break
			}
			args = append(args, rest[1:1+end])
			rest = rest[2+end:]
			continue
		}
		j := 0
		for j < len(rest) && rest[j] != ' ' && rest[j] != '\t' {
			j++
		}
		args = append(args, rest[:j])
		rest = rest[j:]
	}
	return key, args
}

func buildSSHConfigEntry(alias string, blocks []sshBlock, home, defaultUser string) (SSHConfigEntry, bool) {
	var (
		hostName      string
		userName      string
		port          int
		agentSet      bool
		agentForward  bool
		jumpSet       bool
		jumpAliases   []string
		identityFiles []string
		forwards      []Forward
	)
	type listener struct {
		side string
		port int
	}
	usedPorts := map[listener]bool{}

	for _, block := range blocks {
		if block.ignored || !blockMatchesAlias(block, alias) {
			continue
		}
		for _, opt := range block.options {
			switch opt.key {
			case "hostname":
				if hostName == "" && len(opt.args) > 0 {
					hostName = strings.ReplaceAll(opt.args[0], "%h", alias)
				}
			case "user":
				if userName == "" && len(opt.args) > 0 {
					userName = opt.args[0]
				}
			case "port":
				if port == 0 && len(opt.args) > 0 {
					if p, err := strconv.Atoi(opt.args[0]); err == nil && p >= 1 && p <= 65535 {
						port = p
					}
				}
			case "forwardagent":
				if !agentSet && len(opt.args) > 0 {
					switch strings.ToLower(opt.args[0]) {
					case "yes", "true":
						agentForward = true
						agentSet = true
					case "no", "false":
						agentForward = false
						agentSet = true
					}
				}
			case "identityfile":
				if len(opt.args) > 0 {
					p := filepath.Clean(filepath.FromSlash(expandTilde(opt.args[0], home)))
					if validIdentityPath(p) {
						identityFiles = append(identityFiles, p)
					}
				}
			case "proxyjump":
				if !jumpSet && len(opt.args) > 0 {
					jumpSet = true
					raw := strings.Join(opt.args, "")
					if !strings.EqualFold(raw, "none") {
						jumpAliases = parseProxyJump(raw)
					}
				}
			case "localforward":
				if f, ok := parseForwardSpec(ForwardLocal, opt.args); ok {
					k := listener{ForwardLocal, f.ListenPort}
					if !usedPorts[k] {
						usedPorts[k] = true
						forwards = append(forwards, f)
					}
				}
			case "remoteforward":
				if f, ok := parseForwardSpec(ForwardRemote, opt.args); ok {
					k := listener{ForwardRemote, f.ListenPort}
					if !usedPorts[k] {
						usedPorts[k] = true
						forwards = append(forwards, f)
					}
				}
			case "dynamicforward":
				if f, ok := parseForwardSpec(ForwardDynamic, opt.args); ok {
					k := listener{ForwardLocal, f.ListenPort}
					if !usedPorts[k] {
						usedPorts[k] = true
						forwards = append(forwards, f)
					}
				}
			}
		}
	}

	if hostName == "" {
		hostName = alias
	}
	if port == 0 {
		port = 22
	}
	if userName == "" {
		userName = defaultUser
	}
	var auth, identity string
	if len(identityFiles) > 0 {
		identity = identityFiles[0]
		for _, candidate := range identityFiles {
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				identity = candidate
				break
			}
		}
		auth = AuthKey
	}
	h := Host{
		Name:         alias,
		Address:      hostName,
		Port:         port,
		User:         userName,
		Auth:         auth,
		IdentityFile: identity,
		AgentForward: agentForward,
		Forwards:     forwards,
	}
	normalized, err := Normalize(h)
	if err != nil {
		return SSHConfigEntry{}, false
	}
	return SSHConfigEntry{
		Alias:       alias,
		Host:        normalized,
		JumpAliases: jumpAliases,
	}, true
}

func parseProxyJump(raw string) []string {
	var hops []string
	for _, part := range strings.Split(raw, ",") {
		spec := strings.TrimSpace(part)
		if spec == "" {
			continue
		}
		if at := strings.LastIndexByte(spec, '@'); at >= 0 {
			spec = spec[at+1:]
		}
		if strings.HasPrefix(spec, "[") {
			if end := strings.IndexByte(spec, ']'); end > 1 {
				spec = spec[1:end]
			}
		} else if h, _, err := net.SplitHostPort(spec); err == nil {
			spec = h
		}
		if spec != "" {
			hops = append(hops, spec)
		}
	}
	return hops
}

func parseForwardSpec(direction string, args []string) (Forward, bool) {
	if direction == ForwardDynamic {
		if len(args) != 1 {
			return Forward{}, false
		}
		listenPort, ok := parseBindPort(args[0])
		if !ok {
			return Forward{}, false
		}
		return Forward{Direction: ForwardDynamic, ListenPort: listenPort}, true
	}
	if len(args) != 2 {
		return Forward{}, false
	}
	listenPort, ok := parseBindPort(args[0])
	if !ok {
		return Forward{}, false
	}
	hostAddr, portStr, err := net.SplitHostPort(args[1])
	if err != nil {
		return Forward{}, false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return Forward{}, false
	}
	hostAddr = cleanAddress(hostAddr)
	if !validAddress(hostAddr) {
		return Forward{}, false
	}
	return Forward{
		Direction:  direction,
		ListenPort: listenPort,
		Address:    hostAddr,
		Port:       port,
	}, true
}

func parseBindPort(spec string) (int, bool) {
	if strings.HasPrefix(spec, "/") {
		return 0, false
	}
	if p, err := strconv.Atoi(spec); err == nil {
		return p, p >= 1 && p <= 65535
	}
	_, portStr, err := net.SplitHostPort(spec)
	if err != nil {
		return 0, false
	}
	p, err := strconv.Atoi(portStr)
	return p, err == nil && p >= 1 && p <= 65535
}

func expandTilde(path, home string) string {
	if home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return filepath.Join(home, path[2:])
	}
	return path
}

func matchSSHPatterns(patterns []string, name string) bool {
	matched := false
	for _, pat := range patterns {
		if strings.HasPrefix(pat, "!") {
			if matchSSHPattern(pat[1:], name) {
				return false
			}
			continue
		}
		if matchSSHPattern(pat, name) {
			matched = true
		}
	}
	return matched
}

func matchSSHPattern(pattern, text string) bool {
	p, t := 0, 0
	star, match := -1, 0
	for t < len(text) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == text[t]):
			p++
			t++
		case p < len(pattern) && pattern[p] == '*':
			star = p
			match = t
			p++
		case star >= 0:
			p = star + 1
			match++
			t = match
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

func currentOSUser() string {
	u, err := user.Current()
	if err != nil || u.Username == "" {
		return "root"
	}
	name := u.Username
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		name = name[i+1:]
	}
	if login.MatchString(name) {
		return name
	}
	return "root"
}

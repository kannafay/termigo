// Package crash stores bounded local diagnostics, never raw exception text.
package crash

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/kannafay/termigo/internal/storage"
)

const (
	filename   = "crashes.json"
	maxReports = 10
	maxFrames  = 16
)

type Entry struct {
	At      int64    `json:"at"`
	Version string   `json:"version"`
	Source  string   `json:"source"`
	Kind    string   `json:"kind"`
	Frames  []string `json:"frames"`
}

type Service struct {
	mu                 sync.Mutex
	directory, version string
	lastReport         time.Time
}

func New(directory, version string) *Service {
	return &Service{directory: directory, version: version}
}

var (
	frame        = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,95}\.(go|js|ts|vue):[0-9]{1,8}(:[0-9]{1,8})?$`)
	sources      = []string{"vue", "script", "promise", "startup"}
	buildVersion = regexp.MustCompile(`^(dev|[0-9]{1,5}(\.[0-9]{1,5}){2,3})$`)
	goKinds      = []string{"Panic", "Fatal", "Wails", "Startup"}
	kinds        = []string{"Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "URIError", "AggregateError"}
	errRead      = errors.New("无法读取崩溃日志")
	errClear     = errors.New("无法清空崩溃日志")
)

// Report accepts only prefiltered browser diagnostics. Revalidate on the Go
// side so the RPC cannot be used as a free-form file writer.
func (s *Service) Report(source, kind string, frames []string) {
	if source == "go" {
		return
	}
	s.record(source, kind, frames)
}

func (e Entry) valid() bool {
	if e.At <= 0 || !buildVersion.MatchString(e.Version) || len(e.Frames) > maxFrames {
		return false
	}
	for _, f := range e.Frames {
		if !frame.MatchString(f) {
			return false
		}
	}
	if e.Source == "go" {
		return slices.Contains(goKinds, e.Kind)
	}
	return slices.Contains(sources, e.Source) && slices.Contains(kinds, e.Kind)
}

func (s *Service) record(source, kind string, frames []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	entry := Entry{At: now.UnixMilli(), Version: s.version, Source: source, Kind: kind, Frames: frames}
	if !entry.valid() {
		return
	}
	// A single bad render may produce many exceptions in the same tick.
	if slices.Contains(sources, source) {
		if now.Sub(s.lastReport) < time.Second {
			return
		}
		s.lastReport = now
	}
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return
	}
	defer root.Close()
	previous, _ := read(root)
	entries := append([]Entry{entry}, previous[:min(len(previous), maxReports-1)]...)
	// Keep a valid prior file if the disk fills or a portable drive is removed.
	name := ".crashes-" + rand.Text() + ".tmp"
	out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return
	}
	defer root.Remove(name)
	err = storage.WriteAndClose(out, func(w io.Writer) error {
		return json.NewEncoder(w).Encode(entries)
	})
	if err == nil {
		_ = root.Rename(name, filename)
	}
}

func read(root *os.Root) ([]Entry, error) {
	file, err := root.Open(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errRead
	}
	defer file.Close()
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	var entries []Entry
	if err != nil || len(data) > limit || json.Unmarshal(data, &entries) != nil || len(entries) > maxReports {
		return nil, errRead
	}
	return slices.DeleteFunc(entries, func(e Entry) bool { return !e.valid() }), nil
}

func (s *Service) List() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return nil, errRead
	}
	defer root.Close()
	return read(root)
}

func (s *Service) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return errClear
	}
	defer root.Close()
	if err := root.Remove(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errClear
	}
	s.lastReport = time.Time{}
	return nil
}

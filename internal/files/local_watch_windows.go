package files

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const localWatchDebounce = 80 * time.Millisecond

type watchEntry struct {
	id       string
	dirKey   string
	dir      string
	name     string
	onChange func(id string)
	timer    *time.Timer
}

// LocalFileWatcher observes local files by watching their parent directories so
// atomic rename-based saves (VS Code, Termigo, etc.) trigger live sync events.
type LocalFileWatcher struct {
	debounce time.Duration

	mu      sync.Mutex
	closed  bool
	watcher *fsnotify.Watcher
	done    chan struct{}
	entries map[string]*watchEntry
	byDir   map[string]map[string]*watchEntry
	dirPath map[string]string
}

func NewLocalFileWatcher() *LocalFileWatcher {
	return &LocalFileWatcher{
		debounce: localWatchDebounce,
		entries:  make(map[string]*watchEntry),
		byDir:    make(map[string]map[string]*watchEntry),
		dirPath:  make(map[string]string),
	}
}

func (w *LocalFileWatcher) Watch(dir, name string, onChange func(id string)) (string, error) {
	if !isValidLocalDir(dir) || filepath.Clean(dir) != dir {
		return "", errors.New("无效的本地目录")
	}
	if !validName(name) {
		return "", errInvalidName
	}
	if onChange == nil {
		return "", errors.New("missing change callback")
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return "", errors.New("file watcher closed")
	}
	if w.watcher == nil {
		fw, err := fsnotify.NewWatcher()
		if err != nil {
			return "", err
		}
		w.watcher = fw
		w.done = make(chan struct{})
		go w.loop(fw, w.done)
	}

	dirKey := watchDirKey(dir)
	group := w.byDir[dirKey]
	if len(group) == 0 {
		if err := w.watcher.Add(dir); err != nil {
			return "", err
		}
		group = make(map[string]*watchEntry)
		w.byDir[dirKey] = group
		w.dirPath[dirKey] = dir
	}

	id := rand.Text()
	entry := &watchEntry{
		id:       id,
		dirKey:   dirKey,
		dir:      dir,
		name:     name,
		onChange: onChange,
	}
	w.entries[id] = entry
	group[id] = entry
	return id, nil
}

func (w *LocalFileWatcher) Unwatch(id string) {
	if id == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	entry, ok := w.entries[id]
	if !ok {
		return
	}
	delete(w.entries, id)
	if entry.timer != nil {
		entry.timer.Stop()
		entry.timer = nil
	}
	if group := w.byDir[entry.dirKey]; group != nil {
		delete(group, id)
		if len(group) == 0 {
			delete(w.byDir, entry.dirKey)
			watchedDir := w.dirPath[entry.dirKey]
			delete(w.dirPath, entry.dirKey)
			if w.watcher != nil && watchedDir != "" {
				_ = w.watcher.Remove(watchedDir)
			}
		}
	}
}

func (w *LocalFileWatcher) Close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	for _, entry := range w.entries {
		if entry.timer != nil {
			entry.timer.Stop()
			entry.timer = nil
		}
	}
	clear(w.entries)
	clear(w.byDir)
	clear(w.dirPath)
	fw := w.watcher
	done := w.done
	w.watcher = nil
	w.done = nil
	w.mu.Unlock()

	if fw != nil {
		_ = fw.Close()
		<-done
	}
}

func (w *LocalFileWatcher) loop(fw *fsnotify.Watcher, done chan struct{}) {
	defer close(done)
	for {
		select {
		case ev, ok := <-fw.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename|fsnotify.Remove|fsnotify.Chmod) == 0 {
				continue
			}
			w.dispatch(ev.Name)
		case _, ok := <-fw.Errors:
			if !ok {
				return
			}
		}
	}
}

func watchDirKey(dir string) string {
	return strings.ToLower(filepath.Dir(filepath.Join(filepath.Clean(dir), "_")))
}

func (w *LocalFileWatcher) dispatch(fullPath string) {
	dirKey := watchDirKey(filepath.Dir(fullPath))
	base := filepath.Base(fullPath)

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	group := w.byDir[dirKey]
	if len(group) == 0 {
		return
	}
	delay := w.debounce
	for _, entry := range group {
		if !strings.EqualFold(entry.name, base) {
			continue
		}
		if entry.timer != nil {
			entry.timer.Stop()
		}
		target := entry
		target.timer = time.AfterFunc(delay, func() {
			w.fire(target.id, target)
		})
	}
}

func (w *LocalFileWatcher) fire(id string, target *watchEntry) {
	w.mu.Lock()
	if w.closed || w.entries[id] != target {
		w.mu.Unlock()
		return
	}
	target.timer = nil
	cb := target.onChange
	w.mu.Unlock()
	cb(id)
}

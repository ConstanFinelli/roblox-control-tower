package watcher

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// ProjectWatchTarget binds a project ID to its root directory.
type ProjectWatchTarget struct {
	ID   string
	Path string
}

// Watcher monitors harness and doc directories across projects and debounces change callbacks.
type Watcher struct {
	fsw      *fsnotify.Watcher
	debounce time.Duration
	onChange func(projectID string)

	mu      sync.Mutex
	dirToID map[string]string
	timers  map[string]*time.Timer
}

// New creates a debounced filesystem watcher for the given project directories.
func New(debounce time.Duration, onChange func(projectID string)) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	return &Watcher{
		fsw:      fsw,
		debounce: debounce,
		onChange: onChange,
		dirToID:  make(map[string]string),
		timers:   make(map[string]*time.Timer),
	}, nil
}

// SyncTargets registers watched subdirectories for all active projects.
func (w *Watcher) SyncTargets(targets []ProjectWatchTarget) {
	subDirs := []string{
		".agents",
		"docs",
		filepath.Join("docs", "plans"),
		filepath.Join("docs", "qa"),
		filepath.Join("docs", "reports"),
		filepath.Join("docs", "architecture"),
		filepath.Join("docs", "specs"),
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	for _, t := range targets {
		absRoot, err := filepath.Abs(t.Path)
		if err != nil {
			continue
		}
		for _, sub := range subDirs {
			full := filepath.Join(absRoot, sub)
			info, err := os.Stat(full)
			if err != nil || !info.IsDir() {
				continue
			}
			if _, exists := w.dirToID[full]; exists {
				continue
			}
			if err := w.fsw.Add(full); err != nil {
				log.Printf("[watcher] add %s: %v", full, err)
				continue
			}
			w.dirToID[full] = t.ID
		}
	}
}

// Run processes filesystem events until ctx is cancelled.
func (w *Watcher) Run(ctx context.Context) {
	defer func() {
		w.mu.Lock()
		for _, tm := range w.timers {
			tm.Stop()
		}
		w.mu.Unlock()
		_ = w.fsw.Close()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			w.handlePath(ev.Name)
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			log.Printf("[watcher] error: %v", err)
		}
	}
}

func (w *Watcher) handlePath(changedPath string) {
	clean := filepath.Clean(changedPath)
	base := filepath.Base(clean)
	if strings.HasPrefix(base, ".") && base != ".agents" {
		return
	}

	w.mu.Lock()
	projectID := w.resolveProjectIDLocked(clean)
	if projectID == "" {
		w.mu.Unlock()
		return
	}
	if existing, ok := w.timers[projectID]; ok {
		existing.Stop()
	}
	w.timers[projectID] = time.AfterFunc(w.debounce, func() {
		if w.onChange != nil {
			w.onChange(projectID)
		}
	})
	w.mu.Unlock()
}

func (w *Watcher) resolveProjectIDLocked(path string) string {
	dir := filepath.Dir(path)
	if id, ok := w.dirToID[path]; ok {
		return id
	}
	if id, ok := w.dirToID[dir]; ok {
		return id
	}
	for watchedDir, id := range w.dirToID {
		if strings.HasPrefix(path, watchedDir+string(filepath.Separator)) {
			return id
		}
	}
	return ""
}

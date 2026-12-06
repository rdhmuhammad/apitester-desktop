package watcher

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

type TreeOp int

const (
	OpUpsert TreeOp = iota
	OpRemove
	OpRename
	OpDirChanged
)

const (
	defaultTreeDebounce     = 250 * time.Millisecond
	defaultTreeRenameWindow = 500 * time.Millisecond
	defaultIgnoreTTL        = 2 * time.Second
	dirChangedDebounceKey   = "__dir__"
)

type TreeEvent struct {
	Op      TreeOp
	Path    string
	OldPath string
}

type TreeOptions struct {
	SkipDir      func(name string) bool
	Match        func(path string) bool
	Debounce     time.Duration
	RenameWindow time.Duration
}

func (o TreeOptions) withDefaults() TreeOptions {
	if o.Debounce <= 0 {
		o.Debounce = defaultTreeDebounce
	}
	if o.RenameWindow <= 0 {
		o.RenameWindow = defaultTreeRenameWindow
	}
	return o
}

type TreeWatcher struct {
	logger logger.Logger

	mu          sync.Mutex
	running     bool
	root        string
	normRoot    string
	watcher     *fsnotify.Watcher
	stopCh      chan struct{}
	readyCh     chan struct{}
	doneCh      chan struct{}
	walkDoneCh  chan struct{}
	watchedDirs map[string]bool

	ignoreMu sync.Mutex
	ignored  map[string]time.Time
}

type debounceFire struct {
	key string
	seq uint64
}

type debounceEntry struct {
	ev    TreeEvent
	seq   uint64
	timer *time.Timer
}

type pendingRename struct {
	id      uint64
	oldPath string
	timer   *time.Timer
}

func DefaultTree(lg logger.Logger) *TreeWatcher {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultTree == nil {
		defaultTree = NewTree(lg)
	}
	return defaultTree
}

func NewTree(lg logger.Logger) *TreeWatcher {
	return &TreeWatcher{
		logger:  lg,
		ignored: make(map[string]time.Time),
	}
}

func (t *TreeWatcher) WatchingRoot() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.running {
		return ""
	}
	return t.root
}

func (t *TreeWatcher) IsWatching(root string) bool {
	if t == nil || strings.TrimSpace(root) == "" {
		return false
	}
	norm := normalizeTreePath(root)
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running && t.normRoot == norm
}

func (t *TreeWatcher) WaitReady() {
	if t == nil {
		return
	}
	t.mu.Lock()
	ready := t.readyCh
	t.mu.Unlock()
	if ready != nil {
		<-ready
	}
}

func (t *TreeWatcher) Ignore(path string) {
	if t == nil {
		return
	}
	norm := normalizeTreePath(path)
	if norm == "" {
		return
	}
	now := time.Now()
	t.ignoreMu.Lock()
	defer t.ignoreMu.Unlock()
	if t.ignored == nil {
		t.ignored = make(map[string]time.Time)
	}
	for k, exp := range t.ignored {
		if now.After(exp) {
			delete(t.ignored, k)
		}
	}
	t.ignored[norm] = now.Add(defaultIgnoreTTL)
}

func (t *TreeWatcher) isIgnored(path string) bool {
	norm := normalizeTreePath(path)
	if norm == "" {
		return false
	}
	now := time.Now()
	t.ignoreMu.Lock()
	defer t.ignoreMu.Unlock()
	exp, ok := t.ignored[norm]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(t.ignored, norm)
		return false
	}
	return true
}

func (t *TreeWatcher) Start(root string, opts TreeOptions, h func(TreeEvent)) error {
	if t == nil {
		return errors.New("tree watcher is nil")
	}
	if strings.TrimSpace(root) == "" {
		return errors.New("root path is empty")
	}

	cleanRoot := filepath.Clean(strings.TrimSpace(root))
	normRoot := normalizeTreePath(cleanRoot)
	opts = opts.withDefaults()

	t.mu.Lock()
	if t.running && t.normRoot == normRoot {
		t.mu.Unlock()
		return nil
	}
	t.mu.Unlock()

	if err := t.Stop(); err != nil {
		return err
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	if err := w.Add(cleanRoot); err != nil {
		_ = w.Close()
		return err
	}

	stopCh := make(chan struct{})
	readyCh := make(chan struct{})
	doneCh := make(chan struct{})
	walkDoneCh := make(chan struct{})

	t.mu.Lock()
	t.running = true
	t.root = cleanRoot
	t.normRoot = normRoot
	t.watcher = w
	t.stopCh = stopCh
	t.readyCh = readyCh
	t.doneCh = doneCh
	t.walkDoneCh = walkDoneCh
	t.watchedDirs = map[string]bool{normRoot: true}
	t.mu.Unlock()

	go t.walkInitial(cleanRoot, opts, w, stopCh, readyCh, walkDoneCh)
	go t.loop(cleanRoot, opts, h, w, stopCh, doneCh)
	return nil
}

func (t *TreeWatcher) Stop() error {
	if t == nil {
		return nil
	}

	t.mu.Lock()
	if !t.running {
		t.mu.Unlock()
		return nil
	}
	t.running = false
	t.root = ""
	t.normRoot = ""
	w := t.watcher
	t.watcher = nil
	stopCh := t.stopCh
	doneCh := t.doneCh
	walkDoneCh := t.walkDoneCh
	t.watchedDirs = nil
	t.mu.Unlock()

	close(stopCh)
	var closeErr error
	if w != nil {
		closeErr = w.Close()
	}
	if walkDoneCh != nil {
		<-walkDoneCh
	}
	if doneCh != nil {
		<-doneCh
	}
	return closeErr
}

func (t *TreeWatcher) walkInitial(
	cleanRoot string,
	opts TreeOptions,
	w *fsnotify.Watcher,
	stopCh <-chan struct{},
	readyCh chan<- struct{},
	walkDoneCh chan<- struct{},
) {
	defer close(walkDoneCh)
	defer close(readyCh)

	_ = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, walkErr error) error {
		select {
		case <-stopCh:
			return fs.SkipAll
		default:
		}
		if walkErr != nil || !d.IsDir() {
			return nil
		}
		if path != cleanRoot && opts.SkipDir != nil && opts.SkipDir(d.Name()) {
			return filepath.SkipDir
		}
		if path != cleanRoot {
			if err := w.Add(path); err == nil {
				t.addWatchedDir(path)
			}
		}
		return nil
	})
}

func (t *TreeWatcher) addWatchedDir(dir string) {
	norm := normalizeTreePath(dir)
	if norm == "" {
		return
	}
	t.mu.Lock()
	if t.watchedDirs != nil {
		t.watchedDirs[norm] = true
	}
	t.mu.Unlock()
}

func (t *TreeWatcher) isWatchedDir(path string) bool {
	norm := normalizeTreePath(path)
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.watchedDirs != nil && t.watchedDirs[norm]
}

func (t *TreeWatcher) removeWatchedDirPrefix(dir string) {
	norm := normalizeTreePath(dir)
	if norm == "" {
		return
	}
	prefix := norm + string(filepath.Separator)
	t.mu.Lock()
	for k := range t.watchedDirs {
		if k == norm || strings.HasPrefix(k, prefix) {
			delete(t.watchedDirs, k)
		}
	}
	t.mu.Unlock()
}

func (t *TreeWatcher) loop(
	cleanRoot string,
	opts TreeOptions,
	h func(TreeEvent),
	w *fsnotify.Watcher,
	stopCh <-chan struct{},
	doneCh chan<- struct{},
) {
	defer close(doneCh)

	debounced := make(map[string]*debounceEntry)
	fireCh := make(chan debounceFire, 64)
	renameExpireCh := make(chan uint64, 32)
	var pending []pendingRename
	var seq uint64
	var renameSeq uint64

	stopTimers := func() {
		for _, entry := range debounced {
			entry.timer.Stop()
		}
		for _, pr := range pending {
			pr.timer.Stop()
		}
	}
	defer stopTimers()

	schedule := func(key string, ev TreeEvent) {
		seq++
		currentSeq := seq
		if existing, ok := debounced[key]; ok {
			existing.timer.Stop()
		}
		timer := time.AfterFunc(opts.Debounce, func() {
			select {
			case fireCh <- debounceFire{key: key, seq: currentSeq}:
			case <-stopCh:
			}
		})
		debounced[key] = &debounceEntry{ev: ev, seq: currentSeq, timer: timer}
	}

	cancelDebounce := func(key string) {
		if existing, ok := debounced[key]; ok {
			existing.timer.Stop()
			delete(debounced, key)
		}
	}

	emit := func(ev TreeEvent) {
		if h != nil {
			h(ev)
		}
	}

	for {
		select {
		case <-stopCh:
			return
		case fire := <-fireCh:
			entry, ok := debounced[fire.key]
			if !ok || entry.seq != fire.seq {
				continue
			}
			delete(debounced, fire.key)
			emit(entry.ev)
		case expiredID := <-renameExpireCh:
			for i, pr := range pending {
				if pr.id == expiredID {
					pending = append(pending[:i], pending[i+1:]...)
					emit(TreeEvent{Op: OpRemove, Path: pr.oldPath})
					break
				}
			}
		case err, ok := <-w.Errors:
			if !ok {
				return
			}
			t.errorf("tree watcher error: %v", err)
		case ev, ok := <-w.Events:
			if !ok {
				return
			}
			if t.isIgnored(ev.Name) {
				continue
			}

			if ev.Has(fsnotify.Create) {
				if info, statErr := os.Stat(ev.Name); statErr == nil && info.IsDir() {
					if !isSkippedRelativeDir(cleanRoot, ev.Name, opts.SkipDir) {
						t.walkNewDir(ev.Name, opts, w, schedule)
						schedule(dirChangedDebounceKey, TreeEvent{Op: OpDirChanged, Path: ev.Name})
					}
					continue
				}
			}

			if t.isWatchedDir(ev.Name) {
				if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
					t.removeWatchedDirPrefix(ev.Name)
					_ = w.Remove(ev.Name)
					schedule(dirChangedDebounceKey, TreeEvent{Op: OpDirChanged, Path: ev.Name})
				}
				continue
			}

			if isSkippedRelativeDir(cleanRoot, filepath.Dir(ev.Name), opts.SkipDir) {
				continue
			}
			if opts.Match != nil && !opts.Match(ev.Name) {
				continue
			}

			norm := normalizeTreePath(ev.Name)
			switch {
			case ev.Has(fsnotify.Remove):
				cancelDebounce(norm)
				schedule(norm, TreeEvent{Op: OpRemove, Path: ev.Name})
			case ev.Has(fsnotify.Rename):
				cancelDebounce(norm)
				renameSeq++
				id := renameSeq
				timer := time.AfterFunc(opts.RenameWindow, func() {
					select {
					case renameExpireCh <- id:
					case <-stopCh:
					}
				})
				pending = append(pending, pendingRename{id: id, oldPath: ev.Name, timer: timer})
			case ev.Has(fsnotify.Create):
				if len(pending) > 0 {
					pr := pending[0]
					pending = pending[1:]
					pr.timer.Stop()
					if normalizeTreePath(pr.oldPath) == norm {
						schedule(norm, TreeEvent{Op: OpUpsert, Path: ev.Name})
					} else {
						schedule(norm, TreeEvent{Op: OpRename, OldPath: pr.oldPath, Path: ev.Name})
					}
				} else {
					schedule(norm, TreeEvent{Op: OpUpsert, Path: ev.Name})
				}
			case ev.Has(fsnotify.Write):
				if existing, ok := debounced[norm]; ok && existing.ev.Op == OpRename {
					schedule(norm, existing.ev)
				} else {
					schedule(norm, TreeEvent{Op: OpUpsert, Path: ev.Name})
				}
			}
		}
	}
}

func (t *TreeWatcher) walkNewDir(
	dir string,
	opts TreeOptions,
	w *fsnotify.Watcher,
	schedule func(key string, ev TreeEvent),
) {
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if opts.SkipDir != nil && opts.SkipDir(d.Name()) {
				return filepath.SkipDir
			}
			if err := w.Add(path); err == nil {
				t.addWatchedDir(path)
			}
			return nil
		}
		if t.isIgnored(path) {
			return nil
		}
		if opts.Match == nil || opts.Match(path) {
			schedule(normalizeTreePath(path), TreeEvent{Op: OpUpsert, Path: path})
		}
		return nil
	})
}

func isSkippedRelativeDir(root, dir string, skipDir func(string) bool) bool {
	if skipDir == nil {
		return false
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || rel == "" {
		return false
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "" || part == "." || part == ".." {
			continue
		}
		if skipDir(part) {
			return true
		}
	}
	return false
}

func normalizeTreePath(path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return ""
	}
	return strings.ToLower(filepath.Clean(trimmed))
}

func (t *TreeWatcher) errorf(format string, args ...any) {
	if t != nil && t.logger != nil {
		t.logger.Errorf(format, args...)
		return
	}
	log.Printf(format, args...)
}

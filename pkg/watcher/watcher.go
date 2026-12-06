package watcher

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

type FileWatcher struct {
	watcher   *fsnotify.Watcher
	State     *FileState
	pathCh    chan string
	done      chan struct{}
	closeOnce sync.Once
	closed    atomic.Bool
	logger    logger.Logger
	mu        sync.RWMutex
	onChanges []func(data []byte)
}

var (
	defaultMu      sync.Mutex
	defaultWatcher *FileWatcher
	defaultTree    *TreeWatcher
)

func Default(lg logger.Logger) *FileWatcher {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultWatcher == nil || defaultWatcher.closed.Load() {
		defaultWatcher = New(lg)
	}
	return defaultWatcher
}

// CloseDefault closes the singleton default FileWatcher and TreeWatcher if initialized.
func CloseDefault() error {
	defaultMu.Lock()
	fw := defaultWatcher
	defaultWatcher = nil
	tw := defaultTree
	defaultTree = nil
	defaultMu.Unlock()

	var errs []error
	if fw != nil {
		if err := fw.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if tw != nil {
		if err := tw.Stop(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func New(lg logger.Logger) *FileWatcher {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		elog.Panicf(elog.EIDGenericError, "failed to initialize fsnotify watcher: %v", err)
	}

	fw := &FileWatcher{
		watcher: w,
		State:   &FileState{},
		pathCh:  make(chan string, 1),
		done:    make(chan struct{}),
		logger:  lg,
	}

	go fw.listen()

	return fw
}

func (fw *FileWatcher) Watch(path string) {
	if fw == nil || path == "" || fw.closed.Load() {
		return
	}
	select {
	case fw.pathCh <- path:
	case <-fw.done:
	}
}

func (fw *FileWatcher) OnChanges(fun func(data []byte)) {
	if fw == nil || fun == nil {
		return
	}
	fw.mu.Lock()
	defer fw.mu.Unlock()
	fw.onChanges = append(fw.onChanges, fun)
}

func (fw *FileWatcher) Close() error {
	if fw == nil {
		return nil
	}
	var closeErr error
	fw.closeOnce.Do(func() {
		fw.closed.Store(true)
		close(fw.done)
		if fw.watcher != nil {
			closeErr = fw.watcher.Close()
		}
	})
	return closeErr
}

func (fw *FileWatcher) infof(format string, args ...any) {
	if fw.logger != nil {
		fw.logger.Infof(format, args...)
		return
	}
	log.Printf(format, args...)
}

func (fw *FileWatcher) errorf(format string, args ...any) {
	if fw.logger != nil {
		fw.logger.Errorf(format, args...)
		return
	}
	log.Printf(format, args...)
}

func (fw *FileWatcher) listen() {
	var currentPath string

	for {
		select {
		case <-fw.done:
			return
		case path := <-fw.pathCh:
			if path == "" {
				continue
			}
			if currentPath != "" {
				_ = fw.watcher.Remove(filepath.Dir(currentPath))
			}
			currentPath = path
			if err := fw.watcher.Add(filepath.Dir(path)); err != nil {
				fw.errorf("error adding watch for %s: %v", path, err)
				continue
			}
			fw.infof("watching file: %s", path)

		case event, ok := <-fw.watcher.Events:
			if !ok {
				fw.infof("file watcher events channel closed")
				return
			}
			if currentPath == "" || filepath.Clean(event.Name) != filepath.Clean(currentPath) {
				continue
			}
			if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) {
				data, err := os.ReadFile(currentPath)
				if err != nil {
					fw.errorf("error reading file: %v", err)
					continue
				}
				info, err := os.Stat(currentPath)
				if err != nil {
					fw.errorf("error stating file: %v", err)
					continue
				}

				if content, _, _ := fw.State.Read(); string(data) == content {
					continue
				}

				fw.mu.RLock()
				callbacks := make([]func(data []byte), len(fw.onChanges))
				copy(callbacks, fw.onChanges)
				fw.mu.RUnlock()

				for _, fn := range callbacks {
					if fn != nil {
						fn(data)
					}
				}

				fw.State.Update(string(data), info.ModTime())
				fw.infof("file changed: %s at %s", currentPath, info.ModTime().Format(time.RFC3339))
			}

		case err, ok := <-fw.watcher.Errors:
			if !ok {
				return
			}
			fw.errorf("watcher error: %v", err)
		}
	}
}

type FileState struct {
	mu      sync.RWMutex
	content string
	changed bool
	lastMod time.Time
}

func (f *FileState) Update(content string, modTime time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.content = content
	f.changed = true
	f.lastMod = modTime
}

func (f *FileState) Read() (string, bool, time.Time) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.content, f.changed, f.lastMod
}

package main

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/board"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/history"
)

const (
	EventDocChanged    = "docs:changed"
	EventTreeChanged   = "docs:tree"
	EventStatusChanged = "status:changed"
	debounce           = 300 * time.Millisecond
)

func notifyStatus() {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventStatusChanged, "")
	}
}

// watcher follows the docs folder: it tells the frontend when docs or the
// Notion and share state change, and records each saved doc in the history.
type watcher struct {
	dir string

	mu      sync.Mutex
	pending map[string]*time.Timer
}

func (w *watcher) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	w.pending = map[string]*time.Timer{}
	w.addTree(fw, w.dir)
	go w.seed()
	go func() {
		defer fw.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case err, ok := <-fw.Errors:
				if !ok {
					return
				}
				log.Println("dgm: watching the docs folder:", err)
			case ev, ok := <-fw.Events:
				if !ok {
					return
				}
				w.handle(fw, ev)
			}
		}
	}()
	return nil
}

// addTree watches dir and its folders, skipping hidden ones except the docs
// folder's own state files, which are watched through the docs folder itself.
func (w *watcher) addTree(fw *fsnotify.Watcher, dir string) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if p != w.dir && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if err := fw.Add(p); err != nil {
			log.Println("dgm: watching", p+":", err)
		}
		return nil
	})
}

func (w *watcher) handle(fw *fsnotify.Watcher, ev fsnotify.Event) {
	rel, err := filepath.Rel(w.dir, ev.Name)
	if err != nil {
		return
	}
	base := filepath.Base(ev.Name)
	if rel == ".notion.json" || rel == ".share.json" {
		w.later("status", func() { w.emit(EventStatusChanged, "") })
		return
	}
	if hidden(rel) {
		return
	}
	if ev.Has(fsnotify.Create) {
		if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
			w.addTree(fw, ev.Name)
			w.later("tree", func() { w.emit(EventTreeChanged, "") })
			return
		}
	}
	if board.IsBoard(base) {
		if ev.Has(fsnotify.Create) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
			w.later("tree", func() { w.emit(EventTreeChanged, "") })
		}
		r := filepath.ToSlash(rel)
		w.later(rel, func() { w.emit(EventBoardsChanged, r) })
		return
	}
	if !docs.IsMarkdown(base) {
		if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
			w.later("tree", func() { w.emit(EventTreeChanged, "") })
		}
		return
	}
	if ev.Has(fsnotify.Create) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
		w.later("tree", func() { w.emit(EventTreeChanged, "") })
	}
	if ev.Has(fsnotify.Write) || ev.Has(fsnotify.Create) || ev.Has(fsnotify.Rename) {
		w.later(rel, func() {
			if _, err := os.Stat(ev.Name); err != nil {
				return
			}
			history.RecordFile(w.dir, rel, history.Edit)
			w.emit(EventDocChanged, filepath.ToSlash(rel))
			w.emit(EventStatusChanged, "")
		})
	}
}

func hidden(rel string) bool {
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

// later runs fn once events for key have been quiet for a moment: editors
// often save in several steps.
func (w *watcher) later(key string, fn func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if t, ok := w.pending[key]; ok {
		t.Stop()
	}
	w.pending[key] = time.AfterFunc(debounce, func() {
		w.mu.Lock()
		delete(w.pending, key)
		w.mu.Unlock()
		fn()
	})
}

func (w *watcher) emit(name, data string) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

// seed records docs that have no history yet, and edits made while the app
// was closed.
func (w *watcher) seed() {
	for _, f := range docs.MarkdownFiles(w.dir) {
		reason := history.Edit
		if versions, err := history.List(w.dir, f.Rel); err == nil && len(versions) == 0 {
			reason = history.Seed
		}
		history.RecordFile(w.dir, f.Rel, reason)
	}
}

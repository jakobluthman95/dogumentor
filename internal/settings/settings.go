// Package settings keeps the desktop app's settings in
// ~/.config/dogumentor/settings.json: the repos listed for code review and
// the base-branch rules per repo.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

type Settings struct {
	Repos     []string                     `json:"repos"`
	BaseRules map[string][]codereview.Rule `json:"baseRules"`
	// SetupDone: the app's first-run setup was finished or skipped.
	SetupDone bool `json:"setupDone,omitempty"`
	// PRWatch says which review requests the app checks for.
	PRWatch PRWatch `json:"prWatch"`
}

// PRWatch is which pull requests the app tells the user about when they're
// asked to review them. Nothing is checked until Repos has an entry.
type PRWatch struct {
	// Minutes between checks; 0 means DefaultPRInterval.
	Minutes int           `json:"minutes,omitempty"`
	Repos   []PRWatchRepo `json:"repos"`
	// Notify: send a desktop notification for each new request.
	Notify *bool `json:"notify,omitempty"`
}

// PRWatchRepo is one watched repo, "owner/name", and the branches its PRs
// must be about to be merged into (globs such as "release/*"; empty: any).
type PRWatchRepo struct {
	Repo  string   `json:"repo"`
	Bases []string `json:"bases"`
}

const DefaultPRInterval = 10

// Interval is how often to check, clamped to 2 minutes to a day.
func (w PRWatch) Interval() int {
	if w.Minutes <= 0 {
		return DefaultPRInterval
	}
	return min(max(w.Minutes, 2), 24*60)
}

// Notifies reports whether new requests should send a notification.
func (w PRWatch) Notifies() bool { return w.Notify == nil || *w.Notify }

var mu sync.Mutex

func path() string { return filepath.Join(setup.ConfigDir(), "settings.json") }

// Load reads the settings; a missing file gives empty settings.
func Load() (*Settings, error) {
	mu.Lock()
	defer mu.Unlock()
	return load()
}

func load() (*Settings, error) {
	s := &Settings{Repos: []string{}, BaseRules: map[string][]codereview.Rule{}}
	b, err := os.ReadFile(path())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if s.Repos == nil {
		s.Repos = []string{}
	}
	if s.BaseRules == nil {
		s.BaseRules = map[string][]codereview.Rule{}
	}
	if s.PRWatch.Repos == nil {
		s.PRWatch.Repos = []PRWatchRepo{}
	}
	return s, nil
}

// Update changes the settings under a lock and saves them.
func Update(fn func(*Settings)) (*Settings, error) {
	mu.Lock()
	defer mu.Unlock()
	s, err := load()
	if err != nil {
		return nil, err
	}
	fn(s)
	slices.Sort(s.Repos)
	s.Repos = slices.Compact(s.Repos)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path()), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path()), ".settings-*")
	if err != nil {
		return nil, err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, err
	}
	tmp.Close()
	if err := os.Rename(tmp.Name(), path()); err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	return s, nil
}

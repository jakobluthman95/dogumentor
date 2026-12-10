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
}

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

package preview

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// RequestOpen is how long a preview request from the app is accepted,
// including correction rounds.
const RequestOpen = 2 * time.Hour

// ErrNotRequested is returned when an agent saves a preview the user
// didn't ask for in the app.
var ErrNotRequested = errors.New("Dogumentor only saves a preview the user asked for with Generate preview in the app, and there's no open request for this file; don't make previews on your own")

var requestsMu sync.Mutex

func requestsFile() string { return filepath.Join(dir(), "requests.json") }

func loadRequests() map[string]time.Time {
	m := map[string]time.Time{}
	if b, err := os.ReadFile(requestsFile()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Request records that the user asked for a preview of a file, so an
// agent's document for it is accepted until RequestOpen has passed.
func Request(root, path string, now time.Time) error {
	requestsMu.Lock()
	defer requestsMu.Unlock()
	m := loadRequests()
	for k, t := range m {
		if now.Sub(t) > RequestOpen {
			delete(m, k)
		}
	}
	m[key(root, filepath.ToSlash(filepath.Clean(path)))] = now
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir(), 0o700); err != nil {
		return err
	}
	tmp := requestsFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, requestsFile())
}

// Requested reports whether the user asked for a preview of the file
// within RequestOpen.
func Requested(root, path string, now time.Time) bool {
	requestsMu.Lock()
	defer requestsMu.Unlock()
	t, ok := loadRequests()[key(root, filepath.ToSlash(filepath.Clean(path)))]
	return ok && now.Sub(t) <= RequestOpen && !t.After(now.Add(time.Minute))
}

package review

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const sessionsFile = "sessions.json"

// PlansInApp and PlansInEditor are where a session shows its plans.
const (
	PlansInApp    = "app"
	PlansInEditor = "editor"
)

type Session struct {
	ID       string    `json:"id"`
	Cwd      string    `json:"cwd"`
	LastSeen time.Time `json:"lastSeen"`
	Plans    string    `json:"plans,omitempty"`
	Client   string    `json:"client,omitempty"`
}

func sessionsPath(docsDir string) string { return filepath.Join(Dir(docsDir), sessionsFile) }

func loadSessions(docsDir string) map[string]Session {
	m := map[string]Session{}
	b, err := os.ReadFile(sessionsPath(docsDir))
	if err == nil {
		_ = json.Unmarshal(b, &m)
	}
	for id, sess := range m {
		if sess.Plans == "mdv" {
			sess.Plans = PlansInApp
			m[id] = sess
		}
	}
	return m
}

// UpdateSession records a session and applies fn to it. Sessions not seen
// for 30 days are dropped.
func UpdateSession(docsDir, id string, fn func(*Session)) error {
	m := loadSessions(docsDir)
	s := m[id]
	s.ID = id
	fn(&s)
	m[id] = s
	cutoff := time.Now().Add(-30 * 24 * time.Hour)
	for k, v := range m {
		if v.LastSeen.Before(cutoff) {
			delete(m, k)
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(sessionsPath(docsDir), b)
}

func GetSession(docsDir, id string) (Session, bool) {
	s, ok := loadSessions(docsDir)[id]
	return s, ok
}

// RecentSessions returns sessions seen within the window, newest first.
func RecentSessions(docsDir string, window time.Duration) []Session {
	cutoff := time.Now().Add(-window)
	var out []Session
	for _, s := range loadSessions(docsDir) {
		if s.LastSeen.After(cutoff) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

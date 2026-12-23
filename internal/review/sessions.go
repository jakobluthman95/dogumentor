package review

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	Agent    string    `json:"agent,omitempty"`
}

// agentDefault is the key that holds an agent's own choice of where plans
// show, for agents that don't tell shell commands their session.
func agentDefault(agentID string) string { return "agent-default:" + agentID }

// PlansFor is where a session shows its plans: its own choice, else its
// agent's, else the editor.
func PlansFor(docsDir, agentID, sessionID string) string {
	m := loadSessions(docsDir)
	if s, ok := m[sessionID]; ok && sessionID != "" && s.Plans != "" {
		return s.Plans
	}
	if s, ok := m[agentDefault(agentID)]; ok && s.Plans != "" {
		return s.Plans
	}
	return PlansInEditor
}

// SetAgentPlans records where an agent's sessions show their plans.
func SetAgentPlans(docsDir, agentID, where string) error {
	return UpdateSession(docsDir, agentDefault(agentID), func(s *Session) {
		s.Plans = where
		s.Agent = agentID
		s.LastSeen = time.Now().Add(100 * 365 * 24 * time.Hour)
	})
}

func isAgentDefault(id string) bool { return strings.HasPrefix(id, "agent-default:") }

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
		}
		if sess.Agent == "" && !isAgentDefault(id) {
			sess.Agent = "claude-code"
		}
		m[id] = sess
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

// RecentSessions returns sessions seen within the window, newest first:
// those that called a hook, and those in an agent's own records.
func RecentSessions(docsDir string, window time.Duration) []Session {
	cutoff := time.Now().Add(-window)
	found := map[string]Session{}
	for id, s := range loadSessions(docsDir) {
		if !isAgentDefault(id) && s.LastSeen.After(cutoff) && !isHelper(s) {
			found[id] = s
		}
	}
	for _, s := range storedSessions(cutoff) {
		if known, ok := found[s.ID]; ok {
			if known.LastSeen.After(s.LastSeen) {
				s.LastSeen = known.LastSeen
			}
			s.Plans = known.Plans
			if known.Agent == s.Agent && known.Client != "" {
				s.Client = known.Client
			}
		}
		found[s.ID] = s
	}
	out := make([]Session, 0, len(found))
	for _, s := range found {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

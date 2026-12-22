package review

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

// queueTimeout is how long an agent's command gets to queue a message.
const queueTimeout = 20 * time.Second

var plainID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// storeMeta is the first line of a session file, which never changes.
type storeMeta struct {
	ID     string `json:"id"`
	Cwd    string `json:"cwd"`
	Thread string `json:"thread_source"`
}

var storeMetas sync.Map // path to storeMeta

func readStoreMeta(path string) (storeMeta, bool) {
	if m, ok := storeMetas.Load(path); ok {
		return m.(storeMeta), true
	}
	f, err := os.Open(path)
	if err != nil {
		return storeMeta{}, false
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadBytes('\n')
	if err != nil {
		return storeMeta{}, false
	}
	var first struct {
		Payload storeMeta `json:"payload"`
	}
	if json.Unmarshal(line, &first) != nil {
		return storeMeta{}, false
	}
	storeMetas.Store(path, first.Payload)
	return first.Payload, true
}

func inHome(pattern, id string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, filepath.FromSlash(strings.ReplaceAll(pattern, "{id}", id)))
}

// storedSessions reads the sessions agents record themselves, active since
// cutoff. Only those the user started count, not helpers or imported ones.
func storedSessions(cutoff time.Time) []Session {
	var out []Session
	for _, a := range agents.All() {
		if a.Sessions == nil {
			continue
		}
		files, _ := filepath.Glob(inHome(a.Sessions.Files, ""))
		for _, f := range files {
			info, err := os.Stat(f)
			if err != nil || info.ModTime().Before(cutoff) {
				continue
			}
			m, ok := readStoreMeta(f)
			if !ok || m.Thread != "user" || !plainID.MatchString(m.ID) {
				continue
			}
			out = append(out, Session{ID: m.ID, Cwd: m.Cwd, LastSeen: info.ModTime(), Agent: a.ID, Client: a.Label})
		}
	}
	return out
}

// isHelper reports whether a session that called a hook is one the agent
// started for itself: its records have no such session, or say so.
func isHelper(s Session) bool {
	a, ok := agents.Find(s.Agent)
	if !ok || a.Sessions == nil || !plainID.MatchString(s.ID) {
		return false
	}
	files, _ := filepath.Glob(inHome(a.Sessions.Files, s.ID))
	for _, f := range files {
		if m, ok := readStoreMeta(f); !ok || m.Thread == "" || m.Thread == "user" {
			return false
		}
	}
	return true
}

// storedTitle is the session's name, else the user's latest message.
func storedTitle(st *agents.SessionStore, id string) string {
	if !plainID.MatchString(id) {
		return ""
	}
	name := ""
	b, _ := os.ReadFile(inHome(st.Names, ""))
	for _, line := range strings.Split(string(b), "\n") {
		var n struct {
			ID   string `json:"id"`
			Name string `json:"thread_name"`
		}
		if strings.Contains(line, id) && json.Unmarshal([]byte(line), &n) == nil && n.ID == id {
			name = strings.Join(strings.Fields(n.Name), " ")
		}
	}
	if name != "" {
		return name
	}
	files, _ := filepath.Glob(inHome(st.Files, id))
	for _, f := range files {
		if t := lastUserMessage(tail(f, 1<<20)); t != "" {
			return t
		}
	}
	return ""
}

func lastUserMessage(text string) string {
	found := ""
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, `"user"`) {
			continue
		}
		var m struct {
			Payload struct {
				Type    string `json:"type"`
				Role    string `json:"role"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"payload"`
		}
		if json.Unmarshal([]byte(line), &m) != nil || m.Payload.Type != "message" || m.Payload.Role != "user" || len(m.Payload.Content) == 0 {
			continue
		}
		t := strings.Join(strings.Fields(m.Payload.Content[0].Text), " ")
		if t != "" && !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "# ") {
			found = t
		}
	}
	return found
}

// queueAgent is the agent that has the session open and can be sent
// messages with its own command.
func queueAgent(sessionID string) (agents.Agent, bool) {
	if !plainID.MatchString(sessionID) {
		return agents.Agent{}, false
	}
	for _, a := range agents.All() {
		if a.Sessions != nil && len(a.Queue) > 0 && locked(inHome(a.Sessions.Lock, sessionID)) {
			return a, true
		}
	}
	return agents.Agent{}, false
}

// locked reports whether another process holds a lock on the file.
func locked(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// SessionOpen reports whether a message can reach the session at once.
func SessionOpen(sessionID string) bool {
	if _, ok := InboxFor(sessionID); ok {
		return true
	}
	a, ok := queueAgent(sessionID)
	if !ok {
		return false
	}
	home, _ := os.UserHomeDir()
	return len(a.Executables(home)) > 0
}

// SessionSend sends text to an open session, which starts on it at once.
func SessionSend(ctx context.Context, sessionID, text string) error {
	if in, ok := InboxFor(sessionID); ok {
		return InboxDeliver(in, text)
	}
	a, ok := queueAgent(sessionID)
	if !ok {
		return ErrNoInbox
	}
	home, _ := os.UserHomeDir()
	err := fmt.Errorf("%s's command wasn't found", a.Label)
	for _, exe := range a.Executables(home) {
		if err = queueWith(ctx, exe, a.Queue, sessionID, text); err == nil || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
	}
	return err
}

func queueWith(ctx context.Context, exe string, args []string, sessionID, text string) error {
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	full := make([]string, len(args))
	for i, arg := range args {
		full[i] = strings.NewReplacer("{id}", sessionID, "{text}", text).Replace(arg)
	}
	cmd := exec.CommandContext(ctx, exe, full...)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("it took too long: %w", ctx.Err())
	}
	if first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n"); first != "" {
		return errors.New(first)
	}
	return err
}

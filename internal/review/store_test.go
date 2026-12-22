package review

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

func storeAgent(t *testing.T) agents.Agent {
	t.Helper()
	for _, a := range agents.All() {
		if a.Sessions != nil {
			return a
		}
	}
	t.Fatal("no agent records its sessions")
	return agents.Agent{}
}

func putFile(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func putSession(t *testing.T, home string, a agents.Agent, id, source string, lines ...string) string {
	t.Helper()
	p := filepath.Join(home, strings.NewReplacer("*/*/*", "2026/01/02", "rollout-*", "rollout-x-", "{id}", id).Replace(a.Sessions.Files))
	first := `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"/work/app","thread_source":` + source + `}}`
	putFile(t, p, strings.Join(append([]string{first}, lines...), "\n")+"\n", 0o644)
	return p
}

func TestStoredSessions(t *testing.T) {
	home, docs := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	a := storeAgent(t)
	user := func(text string) string {
		return `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"` + text + `"}]}}`
	}
	putSession(t, home, a, "named", `"user"`)
	putSession(t, home, a, "unnamed", `"user"`, user("Fix the  form"), user("<context>"), user("# AGENTS.md instructions"))
	putSession(t, home, a, "imported", `null`)
	putSession(t, home, a, "helper", `"guardian_review"`)
	old := putSession(t, home, a, "old", `"user"`)
	past := time.Now().Add(-100 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(home, a.Sessions.Names), `{"id":"named","thread_name":"First"}`+"\n"+`{"id":"named","thread_name":"Renamed"}`+"\n", 0o644)
	if err := UpdateSession(docs, "named", func(s *Session) {
		s.Agent, s.Client, s.LastSeen, s.Plans = "another", "Another", time.Now().Add(-time.Hour), PlansInApp
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"helper", "unrecorded", "imported"} {
		if err := UpdateSession(docs, id, func(s *Session) { s.Agent, s.LastSeen = a.ID, time.Now() }); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]Session{}
	for _, s := range RecentSessions(docs, 72*time.Hour) {
		got[s.ID] = s
	}
	if _, ok := got["imported"]; !ok || len(got) != 3 {
		t.Fatalf("sessions = %+v, want named, unnamed and the imported one in use", got)
	}
	if s := got["named"]; s.Agent != a.ID || s.Client != a.Label || s.Cwd != "/work/app" || s.Plans != PlansInApp {
		t.Errorf("the agent's own record should win: %+v", s)
	}
	for id, want := range map[string]string{"named": "Renamed", "unnamed": "Fix the form"} {
		if title, used := SessionTitle(got[id]); title != want || !used {
			t.Errorf("%s: title %q, used %v, want %q", id, title, used, want)
		}
	}
}

func TestSessionSendQueues(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	a := storeAgent(t)
	log := filepath.Join(home, "log")
	script := filepath.Join(home, "agent")
	putFile(t, script, "#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+log+"'\n", 0o755)
	if err := queueWith(context.Background(), script, a.Queue, "s1", "-two\nlines {id}"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); string(b) != "queue\n--thread=s1\n--message=-two\nlines {id}\n" {
		t.Errorf("arguments:\n%s", b)
	}
	putFile(t, script, "#!/bin/sh\necho 'no such session' >&2\nexit 1\n", 0o755)
	if err := queueWith(context.Background(), script, a.Queue, "s1", "x"); err == nil || err.Error() != "no such session" {
		t.Errorf("error = %v", err)
	}

	lock := filepath.Join(home, strings.ReplaceAll(a.Sessions.Lock, "{id}", "s1"))
	if _, ok := queueAgent("s1"); ok {
		t.Error("open without a lock file")
	}
	putFile(t, lock, "", 0o644)
	if _, ok := queueAgent("s1"); ok {
		t.Error("open with a lock file nobody holds")
	}
	if err := SessionSend(context.Background(), "s1", "x"); err != ErrNoInbox {
		t.Errorf("sending to a closed session: %v", err)
	}
	f, err := os.Open(lock)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if got, ok := queueAgent("s1"); !ok || got.ID != a.ID {
		t.Error("a held lock should mean open")
	}
	if _, ok := queueAgent("../s1"); ok {
		t.Error("a path isn't a session ID")
	}
}

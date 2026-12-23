package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

func TestSessionTitle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var a agents.Agent
	for _, x := range agents.All() {
		if x.Transcripts != "" {
			a = x
			break
		}
	}
	own, auto := a.TitleKeys[0], a.TitleKeys[1]
	write := func(id string, lines ...string) Session {
		p := filepath.Join(home, strings.NewReplacer("*", "-my-repo", "{id}", id).Replace(a.Transcripts))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return Session{ID: id, Agent: a.ID}
	}
	line := func(k, v string) string { return `{"` + k + `":"` + v + `"}` }
	filler := `{"text":"` + strings.Repeat("x", 300<<10) + `"}`
	for _, c := range []struct {
		name string
		s    Session
		want string
		used bool
	}{
		{"last one wins", write("s1", line(auto, "Old"), line(auto, "Fix the  login")), "Fix the login", true},
		{"the user's own wins", write("s2", line(own, "Mine"), line(auto, "Auto")), "Mine", true},
		{"before a long entry", write("s3", line(auto, "Far back"), filler), "Far back", true},
		{"quoted in a message", write("s4", `{"text":"{\"`+auto+`\":\"No\"}"}`), "", true},
		{"no title", write("s5", `{"text":"hi"}`), "", true},
		{"the latest message", write("s6", line(a.TitleKeys[2], strings.Repeat("å", 90))), strings.Repeat("å", 80) + "…", true},
		{"no transcript", Session{ID: "gone", Agent: a.ID}, "", false},
		{"a pattern as ID", Session{ID: "*", Agent: a.ID}, "", true},
	} {
		if got, used := SessionTitle(c.s); got != c.want || used != c.used {
			t.Errorf("%s: %q, %v, want %q, %v", c.name, got, used, c.want, c.used)
		}
	}
}

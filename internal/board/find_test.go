package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("web-monorepo/TAP-12-auth.excalidraw", sample)
	write("dogumentor/features.excalidraw", strings.Replace(sample, "Auth flow", "Features", 1))
	write(".dogumentor/hidden.excalidraw", sample)
	write("web-monorepo/notes.md", "# Login notes\n")

	refs := func(ms []Match) string {
		var out []string
		for _, m := range ms {
			out = append(out, m.Ref)
		}
		return strings.Join(out, ",")
	}
	if got := refs(Find(dir, Query{Terms: []string{"auth"}}, 10)); got != "web-monorepo/TAP-12-auth.excalidraw" {
		t.Errorf("auth: %s", got)
	}
	ms := Find(dir, Query{Terms: []string{"login"}}, 10)
	if len(ms) != 2 || len(ms[0].Texts) != 1 || ms[0].Texts[0] != "Login" {
		t.Errorf("login: %+v", ms)
	}
	if got := refs(Find(dir, Query{Repo: "dogumentor"}, 10)); got != "dogumentor/features.excalidraw" {
		t.Errorf("repo: %s", got)
	}
	if got := refs(Find(dir, Query{Ticket: "tap-12"}, 10)); got != "web-monorepo/TAP-12-auth.excalidraw" {
		t.Errorf("ticket: %s", got)
	}
	if got := Find(dir, Query{Terms: []string{"nothing-here"}}, 10); len(got) != 0 {
		t.Errorf("no match: %+v", got)
	}
}

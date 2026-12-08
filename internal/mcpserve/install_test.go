package mcpserve

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetServerKeepsOrderAndIsIdempotent(t *testing.T) {
	old := []byte(`{"theme": "dark", "mcpServers": {"other": {"command": "x"}}, "zzz": 1}`)
	entry := stdioEntry("/bin/dgm")
	got, changed, err := setServer(old, "mcpServers", entry, false)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	s := string(got)
	if strings.Index(s, `"theme"`) > strings.Index(s, `"mcpServers"`) || strings.Index(s, `"mcpServers"`) > strings.Index(s, `"zzz"`) {
		t.Fatalf("key order changed:\n%s", s)
	}
	if strings.Index(s, `"other"`) > strings.Index(s, `"dogumentor"`) {
		t.Fatalf("dogumentor should be added after existing servers:\n%s", s)
	}
	var v map[string]any
	if err := json.Unmarshal(got, &v); err != nil {
		t.Fatal(err)
	}
	again, changed, err := setServer(got, "mcpServers", entry, false)
	if err != nil || changed || string(again) != string(got) {
		t.Fatalf("second run should change nothing: changed=%v err=%v", changed, err)
	}
}

func TestSetServerRefusesConflictsAndComments(t *testing.T) {
	old := []byte(`{"mcpServers": {"dogumentor": {"command": "/elsewhere/dgm", "args": ["mcp"]}}}`)
	if _, _, err := setServer(old, "mcpServers", stdioEntry("/bin/dgm"), false); err == nil {
		t.Fatal("a different dogumentor entry should be refused without --force")
	}
	if _, changed, err := setServer(old, "mcpServers", stdioEntry("/bin/dgm"), true); err != nil || !changed {
		t.Fatalf("--force should replace it: changed=%v err=%v", changed, err)
	}
	if _, _, err := setServer([]byte("{\n // comment\n}"), "mcpServers", stdioEntry("/bin/dgm"), false); err == nil {
		t.Fatal("JSON with comments should be refused")
	}
}

func TestInstallWritesBackupAndCreatesFiles(t *testing.T) {
	home := t.TempDir()
	c, err := findClient("cursor")
	if err != nil {
		t.Fatal(err)
	}
	path := c.file(home)
	if err := Install(c, "/bin/dgm", home, true, false); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), `"/bin/dgm"`) {
		t.Fatalf("new file not written: %v\n%s", err, b)
	}
	if _, err := os.Stat(path + ".dogumentor-backup"); !os.IsNotExist(err) {
		t.Fatal("no backup expected for a new file")
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers": {}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(c, "/bin/dgm", home, true, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path + ".dogumentor-backup"); string(b) != `{"mcpServers": {}}` {
		t.Fatalf("backup = %q", b)
	}
}

func TestInstallCodexAppendsOnce(t *testing.T) {
	home := t.TempDir()
	c, _ := findClient("codex")
	path := c.file(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("model = \"x\""), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Install(c, "/bin/dgm", home, true, false); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(path)
	if strings.Count(string(b), "[mcp_servers.dogumentor]") != 1 || !strings.HasPrefix(string(b), "model = \"x\"\n\n") {
		t.Fatalf("codex config:\n%s", b)
	}
}

func TestApplyRefusesFileChangedSincePlan(t *testing.T) {
	home := t.TempDir()
	p, err := PlanInstall("cursor", "/bin/dgm", home, false)
	if err != nil || p.Kind != PlanFile {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	path := p.Path
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers": {"x": {}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyInstall(p); err == nil {
		t.Fatal("apply should refuse a file that changed since the plan")
	}
	sts := Statuses("/bin/dgm", home)
	for _, s := range sts {
		if s.Name == "cursor" && s.Installed {
			t.Fatal("cursor shouldn't count as installed")
		}
	}
}

func TestSetServerReplacesTheOldMdvEntry(t *testing.T) {
	old := []byte(`{"mcpServers": {"mdv": {"command": "/old/mdv", "args": ["mcp"]}, "other": {}}}`)
	got, changed, err := setServer(old, "mcpServers", stdioEntry("/bin/dgm"), false)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	s := string(got)
	if strings.Contains(s, `"mdv"`) || !strings.Contains(s, `"dogumentor"`) || !strings.Contains(s, `"other"`) {
		t.Fatalf("got:\n%s", s)
	}
}

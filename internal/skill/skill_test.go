package skill

import (
	"encoding/json"
	"github.com/jakobluthman95/dogumentor/internal/agents"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/version"
)

func init() { SetFS(os.DirFS("../../skills")) }

func TestBundledSkillHasSkillMD(t *testing.T) {
	files, err := bundledSkill()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.name == "SKILL.md" && strings.HasPrefix(string(f.data), "---\nname: dogumentor") {
			return
		}
	}
	t.Fatalf("SKILL.md not bundled: %v", files)
}

func readSkill(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSkillFreshInstallWritesMarker(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dogumentor")
	if state, _, err := Status(dir); err != nil || state != Missing {
		t.Fatalf("empty dir: state %v, err %v", state, err)
	}
	if err := skillInstallCmd([]string{"--dir", dir, "--yes"}); err != nil {
		t.Fatal(err)
	}
	if state, _, _ := Status(dir); state != Matches {
		t.Fatalf("after install: state %v", state)
	}
	m, ok := readSkillMarker(dir)
	if !ok || m.Version != version.Get() || m.Files["SKILL.md"] == "" || m.Files["notion-markdown.md"] == "" {
		t.Fatalf("marker: %+v, ok %v", m, ok)
	}
}

func TestSkillOutdatedUpdatesWithoutForce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dogumentor")
	if err := installSkill(dir); err != nil {
		t.Fatal(err)
	}
	old := "---\nname: dogumentor\n---\nold version\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ := readSkillMarker(dir)
	m.Version, m.Files["SKILL.md"] = "v0.2.0", docs.HashBytes([]byte(old))
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, skillMarkerFile), b, 0o644); err != nil {
		t.Fatal(err)
	}

	if state, differing, _ := Status(dir); state != Outdated || len(differing) != 1 {
		t.Fatalf("state %v, differing %v", state, differing)
	}
	if err := skillInstallCmd([]string{"--dir", dir, "--yes"}); err != nil {
		t.Fatalf("outdated skill should update without --force: %v", err)
	}
	if state, _, _ := Status(dir); state != Matches {
		t.Fatalf("after update: state %v", state)
	}
}

func TestSkillCustomisedNeedsForce(t *testing.T) {
	for name, withMarker := range map[string]bool{"edited after install": true, "not installed by Dogumentor": false} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "dogumentor")
			if err := installSkill(dir); err != nil {
				t.Fatal(err)
			}
			if !withMarker {
				os.Remove(filepath.Join(dir, skillMarkerFile))
			}
			custom := "---\nname: dogumentor\n---\ncustomised\n"
			if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(custom), 0o644); err != nil {
				t.Fatal(err)
			}
			if state, _, _ := Status(dir); state != Customised {
				t.Fatalf("state %v", state)
			}
			if diff, _, err := skillDiff(dir); err != nil || !strings.Contains(diff, "-customised") {
				t.Fatalf("diff %q, err %v", diff, err)
			}
			err := skillInstallCmd([]string{"--dir", dir, "--yes"})
			if err == nil || !strings.Contains(err.Error(), "--force") {
				t.Fatalf("should refuse without --force, got %v", err)
			}
			if readSkill(t, dir) != custom {
				t.Fatal("refused install still changed the skill")
			}
			if err := skillInstallCmd([]string{"--dir", dir, "--yes", "--force"}); err != nil {
				t.Fatal(err)
			}
			if state, _, _ := Status(dir); state != Matches {
				t.Fatalf("after --force: state %v", state)
			}
		})
	}
}

func TestSkillMatchingWithoutMarkerGetsMarker(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dogumentor")
	if err := installSkill(dir); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(dir, skillMarkerFile))
	if err := skillInstallCmd([]string{"--dir", dir, "--yes"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := readSkillMarker(dir); !ok {
		t.Fatal("a matching skill without a marker should get one, so later updates work")
	}
}

func TestLegacySkillIsOnlyRemovedWhenUnchanged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := filepath.Join(home, ".claude", "skills", "mdv-docs")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("---\nname: mdv-docs\n---\n")
	if err := os.WriteFile(filepath.Join(old, "SKILL.md"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".claude", "skills", "dogumentor")
	if LegacyDir(dir) != old {
		t.Fatal("the old skill should be found next to the skill folder")
	}
	if err := tidyLegacySkill(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("a skill without mdv's marker counts as changed and must be kept")
	}
	marker := `{"version":"v1","files":{"SKILL.md":"` + docs.HashBytes(content) + `"}}`
	if err := os.WriteFile(filepath.Join(old, ".mdv-skill.json"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tidyLegacySkill(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("an unchanged old skill should be removed")
	}
}

func TestDanglingLegacyLinkIsRemoved(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	shared := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(shared, "mdv-docs")
	if err := os.Symlink(filepath.Join(home, "gone", "mdv-docs"), old); err != nil {
		t.Fatal(err)
	}
	if LegacyDir(DefaultDir()) != old {
		t.Fatal("a link to mdv's removed skill should be found")
	}
	if err := tidyLegacySkill(DefaultDir(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatal("the dangling link should be removed")
	}
}

func TestPlanAgentLinksOwnFolderToSharedCopy(t *testing.T) {
	home := t.TempDir()
	a, _ := agents.Find("claude-code")
	steps, err := PlanAgent(home, a, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || steps[0].Kind != StepInstall || steps[1].Kind != StepLink {
		t.Fatalf("want install + link, got %+v", steps)
	}
	for _, st := range steps {
		if err := st.Apply(); err != nil {
			t.Fatal(err)
		}
	}
	if state, _, _ := Status(a.SkillPath(home)); state != Matches {
		t.Fatal("the agent's folder should read the shared copy")
	}
	steps, _ = PlanAgent(home, a, false)
	for _, st := range steps {
		if st.Changes() && st.Kind != StepUpToDate {
			t.Fatalf("second run should change nothing, got %+v", st)
		}
	}
	codex, _ := agents.Find("codex")
	steps, _ = PlanAgent(home, codex, false)
	if len(steps) != 1 || steps[0].Kind != StepUpToDate {
		t.Fatalf("codex reads the shared copy only, got %+v", steps)
	}
}

func TestPlanAgentLeavesCustomisedCopy(t *testing.T) {
	home := t.TempDir()
	a, _ := agents.Find("claude-code")
	own := a.SkillPath(home)
	if err := os.MkdirAll(own, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(own, "SKILL.md"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	steps, err := PlanAgent(home, a, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0].Kind != StepCustomised || steps[0].Changes() {
		t.Fatalf("an agent with its own copy only needs that copy, left alone when customised; got %+v", steps)
	}
}

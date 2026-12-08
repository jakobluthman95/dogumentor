package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateConfigMovesOnceAndRenamesKeys(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("DGM_ENV_FILE", "")
	oldFile := filepath.Join(base, "mdv", ".env")
	if err := os.MkdirAll(filepath.Dir(oldFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldFile, []byte("MDV_DIR=~/docs\nexport MDV_REPOS_DIR=~/src\nNOTION_API_TOKEN=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if notes := MigrateConfig(); len(notes) != 1 {
		t.Fatalf("notes = %v", notes)
	}
	b, err := os.ReadFile(ConfigEnvFile())
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != "DGM_DIR=~/docs\nexport DGM_REPOS_DIR=~/src\nNOTION_API_TOKEN=x\n" {
		t.Fatalf("moved file:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(base, "mdv")); !os.IsNotExist(err) {
		t.Fatal("the emptied old folder should be gone")
	}
	if notes := MigrateConfig(); len(notes) != 0 {
		t.Fatalf("second run should do nothing: %v", notes)
	}
}

func TestMigrateConfigNeverOverwrites(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("DGM_ENV_FILE", "")
	for p, content := range map[string]string{
		filepath.Join(base, "mdv", ".env"):        "MDV_DIR=old\n",
		filepath.Join(base, "dogumentor", ".env"): "DGM_DIR=new\n",
	} {
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if notes := MigrateConfig(); len(notes) != 0 {
		t.Fatalf("should leave both alone: %v", notes)
	}
	if b, _ := os.ReadFile(filepath.Join(base, "dogumentor", ".env")); string(b) != "DGM_DIR=new\n" {
		t.Fatalf("new file changed: %q", b)
	}
}

func TestMigrateDocsDirMovesDataAndDropsSockets(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, ".mdv")
	for _, p := range []string{"history/a.md/v1.md", "reviews/r1.json", "desktop.sock"} {
		full := filepath.Join(old, p)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	notes := MigrateDocsDir(dir)
	if len(notes) != 1 || !strings.Contains(notes[0], "moved") {
		t.Fatalf("notes = %v", notes)
	}
	for _, p := range []string{"history/a.md/v1.md", "reviews/r1.json"} {
		if _, err := os.Stat(filepath.Join(dir, ".dogumentor", p)); err != nil {
			t.Errorf("%s not moved: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".dogumentor", "desktop.sock")); !os.IsNotExist(err) {
		t.Error("the old socket should not be moved")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("the old folder should be gone")
	}
	if notes := MigrateDocsDir(dir); len(notes) != 0 {
		t.Fatalf("second run should do nothing: %v", notes)
	}
}

func TestLegacyEnvVars(t *testing.T) {
	t.Setenv("MDV_DIR", "x")
	got := LegacyEnvVars()
	if len(got) == 0 || !strings.Contains(strings.Join(got, ","), "MDV_DIR (now DGM_DIR)") {
		t.Fatalf("got %v", got)
	}
}

package a11y

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnRealBranch(t *testing.T) {
	root := os.Getenv("DGM_A11Y_REPO")
	if root == "" {
		t.Skip("set DGM_A11Y_REPO")
	}
	mb, _ := exec.Command("git", "-C", root, "merge-base", "main", "HEAD").Output()
	base := strings.TrimSpace(string(mb))
	out, _ := exec.Command("git", "-C", root, "diff", "--name-only", base).Output()
	for _, p := range strings.Fields(string(out)) {
		if !Checkable(p) {
			continue
		}
		old, _ := exec.Command("git", "-C", root, "show", base+":"+p).Output()
		cur, _ := os.ReadFile(filepath.Join(root, p))
		for _, f := range Check(p, string(old), string(cur)) {
			t.Logf("%s:%d %s existing=%v %s", p, f.Line, f.Rule, f.Existing, f.Message)
		}
	}
}

func TestSweep(t *testing.T) {
	dir := os.Getenv("DGM_A11Y_SWEEP")
	if dir == "" {
		t.Skip("set DGM_A11Y_SWEEP")
	}
	counts := map[string]int{}
	files := 0
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !Checkable(p) {
			return nil
		}
		files++
		b, _ := os.ReadFile(p)
		for _, f := range Check(p, "", string(b)) {
			counts[f.Rule]++
			if counts[f.Rule] <= 3 {
				t.Logf("%s:%d %s", strings.TrimPrefix(p, dir), f.Line, f.Message)
			}
		}
		return nil
	})
	t.Logf("%d files: %v", files, counts)
}

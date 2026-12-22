package prreview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMayHaveWritten(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo, other := t.TempDir(), t.TempDir()
	for _, d := range []string{repo, other} {
		git(t, d, "init", "-q", "-b", "main")
		git(t, d, "commit", "-q", "--allow-empty", "-m", "base")
	}
	sub := filepath.Join(repo, "apps", "web")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(t.TempDir(), "feature")
	git(t, repo, "worktree", "add", "-q", wt)
	for folder, want := range map[string]bool{repo: true, sub: true, wt: true, other: false, "": false, t.TempDir(): false} {
		if got := MayHaveWritten(repo, folder); got != want {
			t.Errorf("MayHaveWritten(repo, %q) = %v", folder, got)
		}
	}
	if got := RepoFolder(wt); got != filepath.Base(repo) {
		t.Errorf("RepoFolder = %q", got)
	}
}

func TestVerdictByItsAuthor(t *testing.T) {
	j, _ := newTestJob(t)
	v := goodVerdict(goodFinding())
	v.Static = []StaticNote{{ID: "S1", Verdict: "dismissed"}}
	v.ByAuthor = true
	got, err := SubmitVerdict(j.ID, "agent", v, time.Now())
	if err != nil || !got.Verdict.ByAuthor {
		t.Fatalf("%+v %v", got, err)
	}
	if md, _ := Summary(got); !strings.Contains(md, "also wrote some of these changes") {
		t.Errorf("the summary should say so:\n%s", md)
	}
}

package review

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestCodeFeedbackFormat(t *testing.T) {
	r := &Review{Kind: Code, Repo: "/x/web", Base: "origin/main", Decision: Changes, Comments: []Comment{
		{File: "app/a.vue", Side: "new", StartLine: 10, EndLine: 12, Code: "<input />\n<input />", Body: "Label these"},
		{File: "b.ts", Side: "old", StartLine: 4, Body: "Why was this removed?", Author: "github:anna", URL: "https://github.com/x/1"},
	}}
	got := Feedback(r)
	for _, want := range []string{
		"code changes in /x/web (compared with origin/main)",
		"`app/a.vue:10-12` (new)", "```\n<input />\n<input />\n```", "Label these",
		"`b.ts:4` (old, before the change), from @anna on the pull request", "(https://github.com/x/1)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestNewCodeReviewAndRounds(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	gitRun(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "base")
	gitRun(t, repo, "checkout", "-q", "-b", "work")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewCodeReview(filepath.Join(repo), "main")
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != Code || r.Base != "main" || r.Files["a.txt"] != "one\ntwo\n" || !strings.HasSuffix(r.Title, "· work") {
		t.Fatalf("review = %+v", r)
	}
	docs := t.TempDir()
	r.ID, r.Origin, r.Decision = "r1", FromAgent, Changes
	if err := Save(docs, r); err != nil {
		t.Fatal(err)
	}
	next, _ := NewCodeReview(repo, "main")
	LinkRound(docs, next)
	if next.PrevID != "r1" || next.Round != 2 {
		t.Fatalf("round linking: prev=%q round=%d", next.PrevID, next.Round)
	}
}

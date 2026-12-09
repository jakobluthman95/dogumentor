package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/review"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestCodeReviewServiceFlow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.vue"), []byte("<input />\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "base")
	gitIn(t, repo, "checkout", "-q", "-b", "work")
	if err := os.WriteFile(filepath.Join(repo, "a.vue"), []byte("<label>Name<input /></label>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, _ := filepath.EvalSymlinks(repo)

	docs := t.TempDir()
	s := &CodeReviewService{dir: docs, reviews: newReviewService(docs)}
	if err := s.AddRepos([]string{repo}); err != nil {
		t.Fatal(err)
	}
	repos := s.Repos()
	if len(repos) != 1 || repos[0].Branch != "work" || repos[0].Changed != 1 {
		t.Fatalf("repos = %+v", repos)
	}
	sess, err := s.Open(root, "")
	if err != nil || sess.Base.Ref != "main" || len(sess.Files) != 1 {
		t.Fatalf("open = %+v %v", sess, err)
	}
	v := s.Versions(sess.Root, sess.MergeBase, sess.Files[0])
	if v.Old != "<input />\n" || v.New != "<label>Name<input /></label>\n" {
		t.Fatalf("versions = %+v", v)
	}
	r, err := s.Start(sess.Root, sess.Base.Ref)
	if err != nil || r.Kind != review.Code || r.Origin != review.FromApp {
		t.Fatalf("start = %+v %v", r, err)
	}
	if again, _ := s.Start(sess.Root, ""); again.ID != r.ID {
		t.Fatal("a second Start should return the open draft")
	}
	if err := s.RemoveRepo(repos[0].Path); err != nil || len(s.Repos()) != 0 {
		t.Fatalf("remove: %v", err)
	}
}

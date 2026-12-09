package codereview

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repo makes a repo with main and staging, and a feature branch off main
// with every kind of change.
func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "keep.txt", "one\ntwo\n")
	write(t, dir, "gone.txt", "bye\n")
	write(t, dir, "old-name.txt", "moved content\nthat is long enough\nto be a rename\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "base")
	run(t, dir, "branch", "staging")
	run(t, dir, "checkout", "-q", "-b", "feature")
	write(t, dir, "keep.txt", "one\ntwo changed\nthree\n")
	run(t, dir, "rm", "-q", "gone.txt")
	run(t, dir, "mv", "old-name.txt", "new-name.txt")
	write(t, dir, "added.txt", "new\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "feature work")
	write(t, dir, "keep.txt", "one\ntwo changed\nthree\nuncommitted\n")
	write(t, dir, "untracked.txt", "a\nb\n")
	write(t, dir, "image.bin", "\x00\x01\x02")
	return dir
}

func TestChangesCoverEveryKind(t *testing.T) {
	dir := repo(t)
	mb, err := MergeBase(dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Changes(dir, mb)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]FileChange{}
	for _, f := range files {
		got[f.Path] = f
	}
	for path, status := range map[string]string{
		"keep.txt": "modified", "gone.txt": "deleted", "new-name.txt": "renamed",
		"added.txt": "added", "untracked.txt": "untracked", "image.bin": "untracked",
	} {
		if got[path].Status != status {
			t.Errorf("%s: status %q, want %q (all: %+v)", path, got[path].Status, status, files)
		}
	}
	if got["new-name.txt"].OldPath != "old-name.txt" {
		t.Errorf("rename source = %q", got["new-name.txt"].OldPath)
	}
	if k := got["keep.txt"]; k.Additions != 3 || k.Deletions != 1 {
		t.Errorf("keep.txt counts = +%d -%d", k.Additions, k.Deletions)
	}
	if !got["image.bin"].Binary || got["untracked.txt"].Additions != 2 {
		t.Errorf("binary or untracked counts wrong: %+v %+v", got["image.bin"], got["untracked.txt"])
	}
}

func TestVersionsReadBothSides(t *testing.T) {
	dir := repo(t)
	mb, _ := MergeBase(dir, "main")
	old, now, err := Versions(dir, mb, FileChange{Path: "keep.txt", Status: "modified"})
	if err != nil || old != "one\ntwo\n" || !strings.HasSuffix(now, "uncommitted\n") {
		t.Fatalf("keep.txt: %q / %q / %v", old, now, err)
	}
	old, now, err = Versions(dir, mb, FileChange{Path: "new-name.txt", OldPath: "old-name.txt", Status: "renamed"})
	if err != nil || old == "" || old != now {
		t.Fatalf("rename: %q / %q / %v", old, now, err)
	}
	if _, now, err := Versions(dir, mb, FileChange{Path: "gone.txt", Status: "deleted"}); err != nil || now != "" {
		t.Fatalf("deleted: %q %v", now, err)
	}
	if _, _, err := Versions(dir, mb, FileChange{Path: "image.bin", Status: "untracked", Binary: true}); err != ErrNotLoaded {
		t.Fatalf("binary: %v", err)
	}
	for _, bad := range []string{"../outside.txt", "/etc/passwd", "a/../../x"} {
		if _, _, err := Versions(dir, mb, FileChange{Path: bad, Status: "modified"}); err == nil {
			t.Errorf("%s should be refused", bad)
		}
	}
}

func TestDetectBaseOrder(t *testing.T) {
	dir := repo(t)
	rules := []Rule{{Pattern: "*feature*", Base: "staging"}}

	if got := DetectBase(dir, "feature", &PR{Number: 7, Base: "main"}, rules); got.Ref != "main" || got.Reason != "from PR #7" {
		t.Errorf("PR should win: %+v", got)
	}
	if got := DetectBase(dir, "feature", nil, rules); got.Ref != "staging" || !strings.HasPrefix(got.Reason, "rule:") {
		t.Errorf("rule should apply: %+v", got)
	}
	if err := RememberBase(dir, "feature", "main"); err != nil {
		t.Fatal(err)
	}
	if got := DetectBase(dir, "feature", nil, rules); got.Ref != "main" || got.Reason != "remembered for this branch" {
		t.Errorf("remembered base should beat rules: %+v", got)
	}
	run(t, dir, "config", "--unset", "branch.feature.dogumentorBase")
	got := DetectBase(dir, "feature", nil, []Rule{{Pattern: "*nomatch*", Base: "staging"}})
	if got.Ref != DefaultBranch(dir) {
		t.Errorf("a tie between main and staging should go to the default branch: %+v", got)
	}
}

func TestLearnPrefersAppNames(t *testing.T) {
	merged := [][2]string{
		{"tap-1-auth-client-login", "auth/staging"},
		{"tap-2-auth-client-copy", "auth/staging"},
		{"tap-3-web-app-copy", "main"},
		{"tap-4-vetpanel-sentry", "vetpanel/staging"},
		{"tap-5-vetpanel-sentry-two", "vetpanel/staging"},
		{"tap-6-web-app-cleanup", "main"},
	}
	rules := learn(merged, "main", []string{"auth-client", "web-app", "vetpanel"})
	got := map[string]string{}
	for _, r := range rules {
		got[r.Pattern] = r.Base
	}
	if got["*auth-client*"] != "auth/staging" || got["*vetpanel*"] != "vetpanel/staging" {
		t.Fatalf("app rules missing: %+v", rules)
	}
	if _, ok := got["*sentry*"]; ok {
		t.Errorf("a base already covered by an app rule shouldn't get word rules: %+v", rules)
	}
	if _, ok := got["*web-app*"]; ok {
		t.Errorf("the default base never gets rules: %+v", rules)
	}
}

func TestParseFeedback(t *testing.T) {
	data := []byte(`{"repository":{"pullRequest":{
	  "reviewThreads":{"nodes":[
	    {"id":"T1","path":"a.vue","line":12,"startLine":10,"originalLine":12,"diffSide":"RIGHT","isResolved":false,"isOutdated":false,
	     "comments":{"nodes":[{"body":"Label this input","url":"https://x/1","createdAt":"2026-12-01T10:00:00Z","author":{"login":"anna"}},
	                          {"body":"Done?","url":"https://x/2","createdAt":"2026-12-01T11:00:00Z","author":null}]}},
	    {"id":"T2","path":"b.ts","line":null,"startLine":null,"originalLine":4,"diffSide":"LEFT","isResolved":true,"isOutdated":true,
	     "comments":{"nodes":[{"body":"old","url":"https://x/3","createdAt":"2026-11-30T10:00:00Z","author":{"login":"bo"}}]}}]},
	  "reviews":{"nodes":[
	    {"state":"CHANGES_REQUESTED","body":"","url":"https://x/r1","submittedAt":"2026-12-01T12:00:00Z","author":{"login":"anna"}},
	    {"state":"COMMENTED","body":"","url":"https://x/r2","submittedAt":"2026-12-01T12:00:00Z","author":{"login":"bo"}},
	    {"state":"APPROVED","body":"LGTM","url":"https://x/r3","submittedAt":"2026-12-02T12:00:00Z","author":{"login":"cy"}}]}}}}`)
	fb, err := parseFeedback(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(fb.Threads) != 2 || len(fb.Reviews) != 2 {
		t.Fatalf("threads=%d reviews=%d", len(fb.Threads), len(fb.Reviews))
	}
	t1, t2 := fb.Threads[0], fb.Threads[1]
	if t1.Line != 12 || t1.StartLine != 10 || t1.Side != "new" || t1.Comments[1].Author != "ghost" {
		t.Errorf("thread 1: %+v", t1)
	}
	if t2.Line != 4 || t2.Side != "old" || !t2.Resolved || !t2.Outdated {
		t.Errorf("thread 2: %+v", t2)
	}
	if fb.Reviews[0].State != "CHANGES_REQUESTED" || fb.Reviews[1].Body != "LGTM" {
		t.Errorf("reviews: %+v", fb.Reviews)
	}
}

func TestFindRepos(t *testing.T) {
	parent := t.TempDir()
	for _, p := range []string{"a", "group/b", "node_modules/c", ".hidden/d", "deep/x/y/e"} {
		dir := filepath.Join(parent, p)
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := FindRepos(parent, 2)
	want := map[string]bool{filepath.Join(parent, "a"): true, filepath.Join(parent, "group/b"): true}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, g := range got {
		if !want[g] {
			t.Errorf("unexpected %s", g)
		}
	}
}

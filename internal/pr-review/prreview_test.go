package prreview

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/settings"
)

func TestWatched(t *testing.T) {
	w := settings.PRWatch{Repos: []settings.PRWatchRepo{
		{Repo: "acme/web", Bases: []string{"main", "release/*"}},
		{Repo: "acme/api"},
	}}
	cases := []struct {
		repo, base string
		want       bool
	}{
		{"acme/web", "main", true},
		{"ACME/Web", "release/2.1", true},
		{"acme/web", "develop", false},
		{"acme/api", "anything", true},
		{"acme/other", "main", false},
	}
	for _, c := range cases {
		if got := Watched(w, c.repo, c.base); got != c.want {
			t.Errorf("Watched(%s, %s) = %v, want %v", c.repo, c.base, got, c.want)
		}
	}
	if q := SearchQuery(w); !strings.Contains(q, "review-requested:@me") || !strings.Contains(q, "repo:acme/web") || !strings.Contains(q, "repo:acme/api") {
		t.Errorf("query: %s", q)
	}
}

func TestParseSearch(t *testing.T) {
	raw := []byte(`{"data":{"search":{"nodes":[
	  {"number":7,"title":"Old","url":"u7","baseRefName":"main","headRefName":"a","updatedAt":"2026-01-01T00:00:00Z","author":{"login":"ann"},"repository":{"nameWithOwner":"acme/web"}},
	  {},
	  {"number":9,"title":"New","url":"u9","baseRefName":"main","headRefName":"b","updatedAt":"2026-02-01T00:00:00Z","author":null,"repository":{"nameWithOwner":"acme/web"}}
	]}}}`)
	got, err := parseSearch(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Number != 9 || got[0].Author != "ghost" || got[1].Author != "ann" {
		t.Fatalf("got %+v", got)
	}
}

func TestRecordNotifiesOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := Request{Repo: "acme/web", Number: 1}
	b := Request{Repo: "acme/web", Number: 2}
	now := time.Now()
	if _, fresh := Record([]Request{a}, nil, now); len(fresh) != 1 {
		t.Fatalf("first: %v", fresh)
	}
	if _, fresh := Record([]Request{a, b}, nil, now); len(fresh) != 1 || fresh[0].Number != 2 {
		t.Fatalf("second: %v", fresh)
	}
	if s, fresh := Record(nil, errors.New("offline"), now); fresh != nil || s.Error != "offline" || len(s.Requests) != 2 {
		t.Fatalf("an error keeps the last requests: %+v", s)
	}
	Record([]Request{b}, nil, now)
	if _, fresh := Record([]Request{a, b}, nil, now); len(fresh) != 1 || fresh[0].Number != 1 {
		t.Fatalf("asked again: %v", fresh)
	}
}

func TestParseRef(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/acme/web/pull/1850":         "acme/web#1850",
		"https://github.com/acme/web/pull/12/files?x=1": "acme/web#12",
		"acme/web#3": "acme/web#3",
	} {
		repo, n, err := ParseRef(in)
		if err != nil || Key(repo, n) != want {
			t.Errorf("ParseRef(%q) = %s#%d, %v", in, repo, n, err)
		}
	}
	if _, _, err := ParseRef("1850"); err == nil {
		t.Error("a bare number has no repo")
	}
}

func TestAddedLinesAndRules(t *testing.T) {
	diff := `diff --git a/src/a.ts b/src/a.ts
--- a/src/a.ts
+++ b/src/a.ts
@@ -10,0 +11,3 @@ function x() {
+  console.log(user)
+  const apiKey = "abcdefghijklmnop1234"
+  // TODO: remove
@@ -40 +43 @@
+  debugger
diff --git a/src/a.spec.ts b/src/a.spec.ts
--- /dev/null
+++ b/src/a.spec.ts
@@ -0,0 +1,2 @@
+it.only("works", () => {})
+console.log("fine in tests")
`
	lines := AddedLines([]byte(diff))
	if len(lines) != 6 || lines[0].Line != 11 || lines[3].Line != 43 || lines[4].File != "src/a.spec.ts" || lines[4].Line != 1 {
		t.Fatalf("lines: %+v", lines)
	}
	got := map[string]StaticFinding{}
	for _, f := range CheckLines(lines) {
		got[f.Rule+"@"+f.File] = f
	}
	for _, want := range []string{"console@src/a.ts", "hardcoded-secret@src/a.ts", "todo@src/a.ts", "debugger@src/a.ts", "focused-test@src/a.spec.ts"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if _, ok := got["console@src/a.spec.ts"]; ok {
		t.Error("console output in tests is fine")
	}
	if c := got["hardcoded-secret@src/a.ts"].Code; strings.Contains(c, "abcdefghijklmnop") {
		t.Errorf("secret not hidden: %s", c)
	}
}

func TestCheckFiles(t *testing.T) {
	out := checkFiles([]codereview.FileChange{
		{Path: "apps/web/package.json", Status: "modified"},
		{Path: "apps/web/src/x.ts", Status: "modified"},
		{Path: ".env", Status: "added"},
		{Path: ".env.example", Status: "added"},
	})
	rules := map[string]bool{}
	for _, f := range out {
		rules[f.Rule+":"+f.File] = true
	}
	for _, want := range []string{"env-file:.env", "lockfile:apps/web/package.json", "no-tests:"} {
		if !rules[want] {
			t.Errorf("missing %s in %v", want, rules)
		}
	}
	if rules["env-file:.env.example"] {
		t.Error(".env.example is fine")
	}
}

func newTestJob(t *testing.T) (*Job, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	src := "package a\n\nfunc f(xs []int) int {\n\treturn xs[0]\n}\n"
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	j := &Job{Root: root, Files: []string{"a.go", "b.go"}, Static: []StaticFinding{{ID: "S1", Rule: "todo", Severity: "info"}}}
	if err := NewJob(j); err != nil {
		t.Fatal(err)
	}
	return j, root
}

func goodFinding() Finding {
	return Finding{
		Title: "Panics on an empty slice", Severity: "high", Category: "bug",
		File: "a.go", StartLine: 4, Problem: "xs[0] with no length check",
		Why: "An index out of range panics and takes the request down", When: "GET /items?ids= sends an empty list and the handler crashes",
		Suggestion: &Suggestion{Description: "Guard the empty case", Replacement: "\tif len(xs) == 0 {\n\t\treturn 0\n\t}\n\treturn xs[0]"},
	}
}

func goodVerdict(fs ...Finding) Verdict {
	return Verdict{Recommendation: "changes_needed", Reason: "One crash", Overview: "Adds f.",
		Risk:     Risk{Level: "medium", Reason: "Request path", HumanChecks: []string{"Can ids be empty in production?"}},
		Findings: fs, Coverage: Coverage{Total: 2, Reviewed: 1, Skipped: []Excluded{{Path: "b.go", Reason: "only moved"}}}}
}

func TestVerdictTemplate(t *testing.T) {
	j, _ := newTestJob(t)
	now := time.Now()
	if _, err := AddStep(j.ID, "agent", Step{File: "a.go", StartLine: 3, What: "f", Why: "hot path", How: "read it"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := AddStep(j.ID, "", Step{File: "../etc/passwd", What: "x", Why: "y", How: "z"}, now); err == nil {
		t.Error("a path outside the repo is refused")
	}
	bad := goodFinding()
	bad.When, bad.StartLine, bad.Suggestion, bad.Title = "", 99, nil, strings.Repeat("x", 81)
	_, err := SubmitVerdict(j.ID, "", Verdict{Recommendation: "changes_needed", Risk: Risk{Level: "low", HumanChecks: []string{"x"}},
		Findings: []Finding{bad}, Coverage: Coverage{Total: 3, Skipped: []Excluded{{Path: "c.go", Reason: "r"}}},
		Static: []StaticNote{{ID: "S9", Verdict: "maybe"}}}, now)
	if err == nil {
		t.Fatal("an incomplete verdict is refused")
	}
	for _, want := range []string{"reason is empty", "overview is empty", "risk.reason is empty", "human_checks must be empty when the risk is low",
		"longer than 80", "when is empty", "say how to fix it", "aren't in a.go",
		"coverage.total is 3", "c.go isn't one of the files", "must add up", "S9 doesn't match", "confirmed or dismissed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%v", want, err)
		}
	}
	medium := goodFinding()
	medium.Severity = "medium"
	v := goodVerdict(medium)
	if _, err := SubmitVerdict(j.ID, "", v, now); err == nil || !strings.Contains(err.Error(), "at least one critical or high") {
		t.Errorf("changes_needed with only medium findings: %v", err)
	}
	v.Recommendation = "approve_with_suggestions"
	v.Findings = []Finding{goodFinding()}
	if _, err := SubmitVerdict(j.ID, "", v, now); err == nil || !strings.Contains(err.Error(), "low and medium findings only") {
		t.Errorf("approve_with_suggestions with a high finding: %v", err)
	}
	v = goodVerdict()
	v.Recommendation, v.Risk.HumanChecks = "needs_closer_look", nil
	if _, err := SubmitVerdict(j.ID, "", v, now); err == nil || !strings.Contains(err.Error(), "needs at least one question") {
		t.Errorf("needs_closer_look without a question: %v", err)
	}
	v = goodVerdict(goodFinding())
	v.Static = []StaticNote{{ID: "S1", Verdict: "dismissed", Note: "intended"}}
	got, err := SubmitVerdict(j.ID, "agent", v, now)
	if err != nil {
		t.Fatal(err)
	}
	f := got.Verdict.Findings[0]
	if got.Status != Done || f.ID != "F1" || f.CodeStart != 1 || !strings.Contains(f.Code, "return xs[0]") || f.Suggestion.Original != "\treturn xs[0]" {
		t.Fatalf("got %+v / %+v", got, f)
	}
	if _, err := AddStep(j.ID, "", Step{What: "x", Why: "y", How: "z"}, now); !errors.Is(err, ErrNotRequested) {
		t.Errorf("a finished review takes no more steps: %v", err)
	}
	md, err := Summary(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"🛑 Changes needed — One crash", "🟡 Medium — Request path", "- [ ] Can ids be empty", "🟠 High · bug · `a.go:4`",
		"**When it goes wrong:** GET /items", "```go\n\tif len(xs) == 0", "Reviewed 1 of 2 files.", "Skipped `b.go`: only moved"} {
		if !strings.Contains(md, want) {
			t.Errorf("summary misses %q:\n%s", want, md)
		}
	}
}

func TestApplyAndUndo(t *testing.T) {
	j, root := newTestJob(t)
	if _, err := SubmitVerdict(j.ID, "", goodVerdict(goodFinding()), time.Now()); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.ReadFile(filepath.Join(root, "a.go"))
	a, err := Apply(j.ID, "F1")
	if err != nil {
		t.Fatal(err)
	}
	now, _ := os.ReadFile(filepath.Join(root, "a.go"))
	if !strings.Contains(string(now), "if len(xs) == 0") || a.StartLine != 4 || a.EndLine != 7 || a.Before != string(orig) {
		t.Fatalf("applied %+v:\n%s", a, now)
	}
	if _, err := Apply(j.ID, "F1"); err == nil {
		t.Error("applying twice is refused")
	}
	if err := Undo(j.ID, "F1"); err != nil {
		t.Fatal(err)
	}
	back, _ := os.ReadFile(filepath.Join(root, "a.go"))
	if string(back) != string(orig) {
		t.Fatalf("undo left:\n%s", back)
	}
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(j.ID, "F1"); err == nil || !strings.Contains(err.Error(), "changed since the review") {
		t.Errorf("a changed file is refused: %v", err)
	}
}

func TestSplit(t *testing.T) {
	review, excluded := Split([]codereview.FileChange{
		{Path: "apps/web/src/a.ts"}, {Path: "pnpm-lock.yaml"}, {Path: "src/__snapshots__/a.snap"},
		{Path: "public/app.min.js"}, {Path: "packages/x/dist/index.js"}, {Path: "logo.png", Binary: true},
	})
	if strings.Join(review, ",") != "apps/web/src/a.ts" || len(excluded) != 5 {
		t.Fatalf("review %v, excluded %v", review, excluded)
	}
}

func TestGuideOverride(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	text, src := Guide()
	if src != "bundled" || !strings.Contains(text, "submit_verdict") {
		t.Fatalf("bundled guide: %s", src)
	}
	_ = os.MkdirAll(filepath.Dir(GuideOverride()), 0o700)
	_ = os.WriteFile(GuideOverride(), []byte("my rules"), 0o600)
	if text, src = Guide(); text != "my rules" || src != GuideOverride() {
		t.Fatalf("override: %q %s", text, src)
	}
	text2 := RequestText(&Job{ID: "ar-1", Root: "/r", Repo: "acme/web", PR: 5, Title: "T", Base: "origin/main", MergeBase: "abc",
		Files: []string{"a.ts"}, Note: "Focus on auth", Static: []StaticFinding{{ID: "S1", Rule: "todo", Severity: "info", File: "a.ts", Line: 3, Message: "New TODO"}}})
	for _, want := range []string{"ar-1", "acme/web#5", "code-review.md", "Focus on auth", "comments.md, checks.md", "S1 [info, todo] a.ts:3", "Files to review: 1"} {
		if !strings.Contains(text2, want) {
			t.Errorf("request misses %q", want)
		}
	}
}

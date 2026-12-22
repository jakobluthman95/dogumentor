package prreview

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func branchJob(t *testing.T) (*Job, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "feature")
	writeFile(t, root, "a.go", "package a\n\nfunc f(xs []int) int {\n\treturn xs[0]\n}\n")
	writeFile(t, root, "b.go", "package a\n")
	return startJob(t, root, nil, nil), root
}

func writeFile(t *testing.T, root, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func startJob(t *testing.T, root string, prev *Job, changed []string) *Job {
	t.Helper()
	files := []string{"a.go", "b.go"}
	j := &Job{Root: root, Branch: "feature", Files: files, Snapshot: Snapshot(root, files)}
	j.Follow(prev, changed)
	if err := NewJob(j); err != nil {
		t.Fatal(err)
	}
	return j
}

func submit(t *testing.T, j *Job, recommendation string, checks []string, fs ...Finding) *Job {
	t.Helper()
	level := "low"
	if len(checks) > 0 {
		level = "medium"
	}
	got, err := SubmitVerdict(j.ID, "", Verdict{Recommendation: recommendation, Reason: "r", Overview: "o",
		Risk: Risk{Level: level, Reason: "r", HumanChecks: checks}, Findings: fs,
		Coverage: Coverage{Total: len(j.Files), Reviewed: len(j.Files)}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func state(t *testing.T, root string) *Standing {
	t.Helper()
	return StandingOf(Latest(root, "feature"), []string{"a.go", "b.go"})
}

func medium(title, file string, line int) Finding {
	return Finding{Title: title, Severity: "medium", Category: "bug", File: file, StartLine: line,
		Problem: "p", Why: "w", When: "w", Fix: "f"}
}

func TestStandingFollowsTheFindings(t *testing.T) {
	j, root := branchJob(t)
	if s := StandingOf(Latest(root, "feature"), nil); s.State != StandingNone {
		t.Fatalf("before a verdict: %s", s.State)
	}
	if Working(root, "feature", time.Now()) == nil || Working(root, "other", time.Now()) != nil || Working(root, "feature", time.Now().Add(JobOpen+time.Hour)) != nil {
		t.Error("working must follow the branch and expire")
	}
	submit(t, j, "changes_needed", []string{"Is ids ever empty?"}, goodFinding(), medium("Comment missing", "b.go", 1))
	if s := state(t, root); s.State != StandingFindings {
		t.Fatalf("open findings: %s", s.State)
	}
	if err := Resolve(j.ID, "F1", ResolvedDone, " "); err == nil {
		t.Error("a high finding needs a comment")
	}
	if _, err := Apply(j.ID, "F1"); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(j.ID, "F2", ResolvedNotNeeded, ""); err != nil {
		t.Fatal(err)
	}
	s := state(t, root)
	if s.State != StandingReady || len(s.Changed) != 0 || s.Review.Approval == nil || s.Review.Approval.By != ByUser {
		t.Fatalf("an applied suggestion isn't a new change: %s %v %+v", s.State, s.Changed, s.Review.Approval)
	}
	if md, _ := Summary(s.Review); !strings.Contains(md, "✅ Approve") || !strings.Contains(md, "- [ ] Is ids ever empty?") {
		t.Errorf("summary:\n%s", md)
	}
	if err := Undo(j.ID, "F1"); err != nil {
		t.Fatal(err)
	}
	if s = state(t, root); s.State != StandingFindings || len(s.Changed) != 0 || s.Review.Approval != nil {
		t.Fatalf("undo opens the finding again: %s %v", s.State, s.Changed)
	}
	if _, err := Apply(j.ID, "F1"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "b.go", "package a\n\nvar x int\n")
	if s = state(t, root); s.State != StandingChanged || !slices.Equal(s.Changed, []string{"b.go"}) {
		t.Fatalf("an own edit is a change: %s %v", s.State, s.Changed)
	}
	writeFile(t, root, "b.go", "package a\n")
	if s = state(t, root); s.State != StandingReady {
		t.Errorf("back to the reviewed version: %s", s.State)
	}
}

func TestEditBeforeApplyStillCounts(t *testing.T) {
	j, root := branchJob(t)
	submit(t, j, "changes_needed", nil, goodFinding())
	b, _ := os.ReadFile(filepath.Join(root, "a.go"))
	writeFile(t, root, "a.go", string(b)+"\nvar mine int\n")
	if _, err := Apply(j.ID, "F1"); err != nil {
		t.Fatal(err)
	}
	if s := state(t, root); s.State != StandingChanged || !slices.Equal(s.Changed, []string{"a.go"}) {
		t.Fatalf("%s %v", s.State, s.Changed)
	}
}

func TestReReviewKeepsWhatIsOpen(t *testing.T) {
	first, root := branchJob(t)
	docs := medium("Docs missing", "a.go", 1)
	prev := submit(t, first, "approve_with_suggestions", []string{"Does the owner agree?", "Is the flag on?"}, docs, medium("Name is unclear", "a.go", 3), medium("Old problem", "b.go", 1))
	if err := Resolve(first.ID, "F1", ResolvedDone, "Only a proof of concept."); err != nil {
		t.Fatal(err)
	}
	if err := TickCheck(first.ID, "Is the flag on?", true); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "b.go", "package a\n\nvar x int\n")
	prev = Latest(root, "feature")
	next := startJob(t, root, prev, prev.ChangedSince([]string{"a.go", "b.go"}))
	if !slices.Equal(next.Files, []string{"b.go"}) || !slices.Equal(next.Unchanged, []string{"a.go"}) || next.Round != 2 {
		t.Fatalf("only b.go changed: %v %v round %d", next.Files, next.Unchanged, next.Round)
	}
	h := historyMarkdown(next)
	for _, want := range []string{"Only a proof of concept.", "## Still open", "**Old problem**", "## Open in files that haven't changed", "**Name is unclear**", "- Does the owner agree?"} {
		if !strings.Contains(h, want) {
			t.Errorf("history misses %q:\n%s", want, h)
		}
	}
	if strings.Contains(h, "Is the flag on?") {
		t.Error("a ticked check doesn't come back")
	}
	if p := PhaseOne(next); !strings.Contains(p, "history.md") {
		t.Errorf("the agent isn't told about the history:\n%s", p)
	}

	got := submit(t, next, "approve", nil)
	if len(got.Checks) != 1 || got.Checks[0].Text != "Does the owner agree?" {
		t.Fatalf("an approval still shows the unticked checks: %+v", got.Checks)
	}
	if s := state(t, root); s.State != StandingFindings || len(got.Verdict.Findings) != 1 || got.Verdict.Findings[0].Title != "Name is unclear" {
		t.Fatalf("the open finding in the unchanged file must stay: %s %+v", s.State, got.Verdict.Findings)
	}
	if err := Resolve(got.ID, "F1", ResolvedDone, ""); err != nil {
		t.Fatal(err)
	}
	if s := state(t, root); s.State != StandingReady {
		t.Fatalf("all dealt with: %s", s.State)
	}
	third := startJob(t, root, Latest(root, "feature"), nil)
	if !strings.Contains(historyMarkdown(third), "Only a proof of concept.") || len(third.Files) != 2 {
		t.Error("a full review again keeps the whole history")
	}
}

func TestCloserLookWaitsForItsChecks(t *testing.T) {
	j, root := branchJob(t)
	submit(t, j, "needs_closer_look", []string{"Is the migration safe?"})
	if s := state(t, root); s.State != StandingChecks || s.Review.Approval != nil {
		t.Fatalf("%s", s.State)
	}
	if err := TickCheck(j.ID, "Is the migration safe?", true); err != nil {
		t.Fatal(err)
	}
	if s := state(t, root); s.State != StandingReady || s.Review.Approval.By != ByUser {
		t.Fatalf("%s", s.State)
	}
}

package prreview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRepoInstructions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "remote", "add", "origin", "git@github.com:acme/shop.git")
	wt := filepath.Join(t.TempDir(), "pr-1")
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("x\n"), 0o644)
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "base")
	git(t, repo, "worktree", "add", "-q", wt)

	ri, err := LoadRepoInstructions(repo)
	if err != nil || ri.Exists || ri.Repo != "acme/shop" {
		t.Fatalf("empty: %+v %v", ri, err)
	}
	if _, err := SaveRepoAnswers(repo, map[string]string{"focus": "  "}); err == nil {
		t.Fatal("no answers should be refused")
	}
	ri, err = SaveRepoAnswers(repo, map[string]string{"security": "Never log tokens.", "blocking": "Data loss.", "bogus": "x"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Review instructions for acme/shop", "## Security and privacy", "Never log tokens.", "## What should block a merge", "Data loss."} {
		if !strings.Contains(ri.Text, want) {
			t.Errorf("text misses %q:\n%s", want, ri.Text)
		}
	}
	if strings.Contains(ri.Text, "## Accessibility") || strings.Contains(ri.Text, "bogus") {
		t.Errorf("empty or unknown fields leaked:\n%s", ri.Text)
	}
	if ri.Edited || len(ri.Answers) != 2 {
		t.Errorf("fresh build: %+v", ri)
	}

	shared, err := LoadRepoInstructions(wt)
	if err != nil || shared.Text != ri.Text {
		t.Fatalf("a worktree of the same repo shares the instructions: %+v %v", shared, err)
	}

	ri, err = SaveRepoText(wt, ri.Text+"\nAlso check migrations.")
	if err != nil || !ri.Edited || ri.Answers["security"] != "Never log tokens." {
		t.Fatalf("hand edit: %+v %v", ri, err)
	}
	if _, err := SaveRepoText(repo, "  "); err == nil {
		t.Error("empty text should be refused")
	}

	j := &Job{Root: wt, Note: "Look at the cache.", Instructions: []Instruction{{Path: ".github/copilot-instructions.md"}}, Files: []string{"a.txt"}}
	if err := NewJob(j); err != nil {
		t.Fatal(err)
	}
	if err := WriteYours(j); err != nil || j.Yours == nil || j.Yours.Repo != "acme/shop" {
		t.Fatalf("WriteYours: %+v %v", j.Yours, err)
	}
	if _, err := UpdateJob(j.ID, func(s *Job) error { s.Yours = j.Yours; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := RemoveRepoInstructions(repo); err != nil {
		t.Fatal(err)
	}
	if ri, _ := LoadRepoInstructions(repo); ri.Exists {
		t.Error("still there after remove")
	}

	text := PhaseOne(j)
	note, yours, files, guide := strings.Index(text, "Look at the cache."), strings.Index(text, "Also check migrations."), strings.Index(text, "copilot-instructions.md"), strings.Index(text, "code-review.md")
	if note < 0 || yours < note || files < yours || guide < yours {
		t.Errorf("phase one order wrong (%d %d %d %d):\n%s", note, yours, files, guide, text)
	}
	if !strings.Contains(text, "## 3. The repo's instruction files and the review guide, together") || strings.Contains(text, "## 4.") {
		t.Errorf("the repo's files and the guide should share one level:\n%s", text)
	}
	bare := *j
	bare.Instructions = nil
	if alone := PhaseOne(&bare); !strings.Contains(alone, "## 3. The review guide") || !strings.Contains(alone, "no instruction files of its own") {
		t.Errorf("without repo files the guide should stand alone:\n%s", alone)
	}
	if !strings.Contains(text, "### Security and privacy") {
		t.Errorf("headings of the user's instructions should be nested:\n%s", text)
	}
	if !strings.Contains(RequestText(j), "start_review") {
		t.Error("request should say to call start_review")
	}
}

func TestPhases(t *testing.T) {
	j, _ := newTestJob(t)
	now := time.Now()
	if _, err := SetPhase(j.ID, "", "nap", now); err == nil {
		t.Error("unknown phase accepted")
	}
	got, err := SetPhase(j.ID, "agent", PhaseInstructions, now)
	if err != nil || got.Phase != PhaseInstructions || got.Status != Reviewing {
		t.Fatalf("instructions: %+v %v", got, err)
	}
	got, _ = AddStep(j.ID, "", Step{File: "a.go", What: "w", Why: "y", How: "h"}, now)
	if got.Phase != PhaseReview {
		t.Errorf("a step should move to review, got %q", got.Phase)
	}
	if _, err := SubmitVerdict(j.ID, "", Verdict{Recommendation: "approve"}, now); err == nil {
		t.Fatal("bad verdict accepted")
	}
	got, _ = LoadJob(j.ID)
	if got.Phase != PhaseVerdict || got.Status != Reviewing {
		t.Errorf("a refused verdict should mark the verdict phase: %+v", got)
	}
	got, _ = AddStep(j.ID, "", Step{What: "w", Why: "y", How: "h"}, now)
	if got.Phase != PhaseVerdict {
		t.Errorf("a late step shouldn't leave the verdict phase, got %q", got.Phase)
	}
}

func TestReviewingBeforeTheFirstCheck(t *testing.T) {
	j, _ := newTestJob(t)
	now := time.Now()
	if _, err := UpdateJob(j.ID, func(j *Job) error { j.Files = []string{"a.go", "b.go"}; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := SetPhase(j.ID, "agent", PhaseInstructions, now); err != nil {
		t.Fatal(err)
	}
	got, err := SetReviewing(j.ID, "agent", "a.go", now)
	if err != nil || got.Phase != PhaseReview || got.Now != "a.go" || len(got.Steps) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := SetReviewing(j.ID, "agent", "../x", now); err == nil {
		t.Error("a file outside the repo was accepted")
	}
	got, err = AddStep(j.ID, "agent", Step{File: "a.go", What: "w", Why: "y", How: "h"}, now)
	if err != nil || got.Now != "" || strings.Join(got.Unreported(), ",") != "b.go" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := SetPhase(j.ID, "agent", PhaseVerdict, now); err != nil {
		t.Fatal(err)
	}
	if got, err = SetReviewing(j.ID, "agent", "b.go", now); err != nil || got.Phase != PhaseVerdict {
		t.Fatalf("the verdict phase went back: %+v, %v", got, err)
	}
}

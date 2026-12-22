package prreview

import (
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/review"
)

func TestFixRequest(t *testing.T) {
	j, root := branchJob(t)
	f := goodFinding()
	f.Suggestion, f.Fix, f.NoSuggestion = nil, "Check the length first", "It needs a decision on the default"
	got := submit(t, j, "changes_needed", nil, f)
	r, err := FixRequest(got, "F1", "Return zero")
	if err != nil {
		t.Fatal(err)
	}
	r.Decision = review.Changes
	msg := review.Feedback(r)
	for _, want := range []string{root, "Panics on an empty slice", "`a.go:4`", "\treturn xs[0]", "Check the length first", "Return zero", "Don't commit or push"} {
		if !strings.Contains(msg, want) {
			t.Errorf("misses %q:\n%s", want, msg)
		}
	}
	if err := MarkAsked(j.ID, "F1", "New session"); err != nil {
		t.Fatal(err)
	}
	s := state(t, root)
	if f := s.Review.Verdict.Findings[0]; s.State != StandingFindings || f.Asked == nil || f.Asked.To != "New session" {
		t.Fatalf("asking isn't fixing: %s %+v", s.State, f.Asked)
	}
	if err := Resolve(j.ID, "F1", ResolvedDone, "Handled by the caller."); err != nil {
		t.Fatal(err)
	}
	if _, err := FixRequest(Latest(root, "feature"), "F1", ""); err == nil {
		t.Error("a resolved finding needs no fix")
	}
}

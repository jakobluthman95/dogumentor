package review

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestFeedbackQuotesComments(t *testing.T) {
	r := &Review{
		Kind:     Doc,
		Rel:      "tap/notes.md",
		Decision: Changes,
		Comments: []Comment{{Quote: "line one\nline two", Section: "Setup", Body: "Too vague"}},
		Note:     "Shorter please",
	}
	got := Feedback(r)
	for _, want := range []string{"tap/notes.md", "requested changes", `In "Setup"`, "> line one\n> line two", "Too vague", "## Overall", "Shorter please"} {
		if !strings.Contains(got, want) {
			t.Errorf("feedback misses %q:\n%s", want, got)
		}
	}
}

func TestPlanHookLeavesEditorWhenSessionDidNotChooseApp(t *testing.T) {
	dir := t.TempDir()
	in := `{"session_id":"s1","cwd":"/x","tool_input":{"plan":"# P"}}`
	var out bytes.Buffer
	if err := PlanHook(dir, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("hook should stay silent, wrote %s", out.String())
	}
	if err := UpdateSession(dir, "s1", func(s *Session) { s.Plans = PlansInEditor; s.LastSeen = time.Now() }); err != nil {
		t.Fatal(err)
	}
	if err := PlanHook(dir, strings.NewReader(in), &out); err != nil || out.Len() != 0 {
		t.Fatalf("editor session: err=%v out=%s", err, out.String())
	}
}

func TestPromptHookDeliversSentReviewsOnce(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for _, r := range []*Review{
		{ID: "a", Kind: Doc, Origin: FromApp, Rel: "a.md", Decision: Changes, Created: now, Comments: []Comment{{Quote: "q", Body: "fix"}}},
		{ID: "b", Kind: Doc, Origin: FromApp, Rel: "b.md", Decision: Changes, Target: TargetSession + "other", Created: now},
		{ID: "c", Kind: Doc, Origin: FromApp, Rel: "c.md", Decision: Open, Created: now},
	} {
		if err := Save(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	in := `{"session_id":"s1","cwd":"/repo","prompt":"hi"}`
	var out bytes.Buffer
	if err := PromptHook(dir, strings.NewReader(in), &out, now); err != nil {
		t.Fatal(err)
	}
	var got struct {
		HookSpecificOutput struct{ AdditionalContext string } `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("bad output %q: %v", out.String(), err)
	}
	ctx := got.HookSpecificOutput.AdditionalContext
	if !strings.Contains(ctx, "a.md") || strings.Contains(ctx, "b.md") || strings.Contains(ctx, "c.md") {
		t.Fatalf("wrong reviews delivered:\n%s", ctx)
	}
	if s, ok := GetSession(dir, "s1"); !ok || s.Cwd != "/repo" {
		t.Fatalf("session not recorded: %+v", s)
	}
	out.Reset()
	if err := PromptHook(dir, strings.NewReader(in), &out, now); err != nil || out.Len() != 0 {
		t.Fatalf("second prompt should get nothing: err=%v out=%s", err, out.String())
	}
}

func TestLoadRejectsPathIDs(t *testing.T) {
	if _, err := Load(t.TempDir(), "../x"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestOldPlanSettingCountsAsApp(t *testing.T) {
	dir := t.TempDir()
	if err := UpdateSession(dir, "s1", func(s *Session) { s.Plans = "mdv"; s.LastSeen = time.Now() }); err != nil {
		t.Fatal(err)
	}
	if s, _ := GetSession(dir, "s1"); s.Plans != PlansInApp {
		t.Fatalf("plans = %q", s.Plans)
	}
}

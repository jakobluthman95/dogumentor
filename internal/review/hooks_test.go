package review

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sentReview(t *testing.T, dir, session string, now time.Time) {
	t.Helper()
	r := &Review{ID: NewID(), Kind: Doc, Origin: FromApp, Rel: "a.md", Decision: Changes,
		Target: TargetSession + session, Created: now, Note: "Fix the intro"}
	if err := Save(dir, r); err != nil {
		t.Fatal(err)
	}
}

func TestDeliveryPerAgent(t *testing.T) {
	now := time.Now()
	cases := []struct {
		agent, event, input string
		check               func(map[string]any) string
	}{
		{"codex", HookPrompt, `{"session_id":"s1","cwd":"/r","prompt":"hi"}`, func(m map[string]any) string {
			return str(m, "hookSpecificOutput", "additionalContext")
		}},
		{"codex", HookSession, `{"session_id":"s1","cwd":"/r","source":"startup"}`, func(m map[string]any) string {
			if str(m, "hookSpecificOutput", "hookEventName") != "SessionStart" {
				return ""
			}
			return str(m, "hookSpecificOutput", "additionalContext")
		}},
		{"cursor", HookSession, `{"session_id":"s1","workspace_roots":["/r"]}`, func(m map[string]any) string {
			return str(m, "additional_context")
		}},
		{"gemini", HookPrompt, `{"session_id":"s1","cwd":"/r","prompt":"hi"}`, func(m map[string]any) string {
			return str(m, "hookSpecificOutput", "additionalContext")
		}},
		{"antigravity", HookPrompt, `{"conversationId":"s1","workspacePaths":["/r"]}`, func(m map[string]any) string {
			steps, _ := m["injectSteps"].([]any)
			if len(steps) != 1 {
				return ""
			}
			step, _ := steps[0].(map[string]any)
			return str(step, "systemMessage", "systemMessage")
		}},
		{"omp", HookPrompt, `{"session_id":"s1","cwd":"/r"}`, func(m map[string]any) string {
			return str(m, "context")
		}},
	}
	for _, c := range cases {
		t.Run(c.agent+"/"+c.event, func(t *testing.T) {
			dir := t.TempDir()
			sentReview(t, dir, "s1", now)
			var out bytes.Buffer
			if err := RunHook(dir, c.agent, c.event, strings.NewReader(c.input), &out, now); err != nil {
				t.Fatal(err)
			}
			var m map[string]any
			if err := json.Unmarshal(out.Bytes(), &m); err != nil {
				t.Fatalf("not JSON: %q", out.String())
			}
			if text := c.check(m); !strings.Contains(text, "Fix the intro") {
				t.Fatalf("review not delivered in %s's format: %s", c.agent, out.String())
			}
			s, ok := GetSession(dir, "s1")
			if !ok || s.Agent != c.agent || s.Cwd != "/r" {
				t.Fatalf("session not recorded: %+v", s)
			}
			out.Reset()
			if err := RunHook(dir, c.agent, c.event, strings.NewReader(c.input), &out, now); err != nil || out.Len() != 0 {
				t.Fatalf("a delivered review must not come again: %q %v", out.String(), err)
			}
		})
	}
}

func TestPlanHookOnlyWhenAppChosen(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	in := `{"session_id":"g1","cwd":"/r","tool_name":"exit_plan_mode","tool_input":{"plan":"# P"}}`
	if err := RunHook(dir, "gemini", HookPlan, strings.NewReader(in), &out, time.Now()); err != nil || out.Len() != 0 {
		t.Fatalf("without a choice the agent keeps its own plan view: %q %v", out.String(), err)
	}
	if err := RunHook(dir, "cursor", HookPlan, strings.NewReader(in), &out, time.Now()); err == nil {
		t.Fatal("cursor has no plan hook")
	}
}

func TestGeminiPlanFromFile(t *testing.T) {
	plans := t.TempDir()
	if err := os.WriteFile(filepath.Join(plans, "p.md"), []byte("# From file"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEMINI_PLANS_DIR", plans)
	ev := adapters["gemini"].parse(HookPlan, map[string]any{"tool_input": map[string]any{"plan_filename": "p.md"}})
	if ev.Plan != "# From file" {
		t.Fatalf("plan = %q", ev.Plan)
	}
}

func TestAgentPlansDefault(t *testing.T) {
	dir := t.TempDir()
	if PlansFor(dir, "omp", "x") != PlansInEditor {
		t.Fatal("default is the editor")
	}
	if err := SetAgentPlans(dir, "omp", PlansInApp); err != nil {
		t.Fatal(err)
	}
	if PlansFor(dir, "omp", "x") != PlansInApp || PlansFor(dir, "gemini", "x") != PlansInEditor {
		t.Fatal("the agent default applies to that agent only")
	}
	for _, s := range RecentSessions(dir, time.Hour) {
		if isAgentDefault(s.ID) {
			t.Fatal("agent defaults aren't sessions")
		}
	}
}

func TestLinkPlan(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	prev := &Review{ID: NewID(), Kind: Plan, Origin: FromAgent, Content: "# v1", Agent: "a1", Client: "Cursor", Cwd: "/r",
		Decision: Changes, Created: now.Add(-time.Hour), Decided: now.Add(-time.Minute), Round: 1}
	if err := Save(dir, prev); err != nil {
		t.Fatal(err)
	}
	next := &Review{Kind: Plan, Agent: "a1", Client: "Cursor", Cwd: "/r", Round: 1}
	LinkPlan(dir, next, now)
	if next.PrevID != prev.ID || next.Round != 2 || next.Previous != "# v1" {
		t.Fatalf("a revision without previous_review_id should become round 2: %+v", next)
	}

	other := &Review{Kind: Plan, Agent: "a2", Client: "Cursor", Cwd: "/elsewhere", Round: 1}
	LinkPlan(dir, other, now)
	if other.PrevID != "" {
		t.Fatal("a plan from another agent and folder must not be linked")
	}

	sameFolder := &Review{Kind: Plan, Agent: "a9", Client: "Cursor", Cwd: "/r", Round: 1}
	LinkPlan(dir, sameFolder, now)
	if sameFolder.PrevID != prev.ID {
		t.Fatal("the same app in the same folder (a new MCP connection) should link")
	}

	next.ID = NewID()
	next.Created = now
	if err := Save(dir, next); err != nil {
		t.Fatal(err)
	}
	again := &Review{Kind: Plan, Agent: "a1", Client: "Cursor", Cwd: "/r", Round: 1}
	LinkPlan(dir, again, now)
	if again.PrevID != "" {
		t.Fatal("the newest plan (round 2) is still open, so a new plan starts fresh")
	}

	old := &Review{Kind: Plan, Agent: "a1", Client: "Cursor", Cwd: "/r", Round: 1}
	LinkPlan(dir, old, now.Add(48*time.Hour))
	if old.PrevID != "" {
		t.Fatal("plans decided more than a day ago aren't linked")
	}
}

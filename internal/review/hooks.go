package review

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

// Hook events Dogumentor handles, whatever the agent calls them.
const (
	HookPlan    = "plan"    // the agent finished a plan and waits for approval
	HookPrompt  = "prompt"  // the user sent a message
	HookSession = "session" // a session started
)

// hookEvent is what an adapter reads from an agent's hook input.
type hookEvent struct {
	SessionID string
	Cwd       string
	Plan      string
}

// planResult is the user's decision on a plan, for an adapter to answer with.
type planResult struct {
	Review   *Review
	Feedback string
}

type adapter struct {
	parse func(event string, raw map[string]any) hookEvent
	// context writes text for the agent to read this turn.
	context func(event string, text string, out io.Writer) error
	// plan answers a plan hook; nil result means leave the agent's own UI.
	plan  func(res *planResult, out io.Writer) error
	label func() string
}

var adapters = map[string]adapter{
	"claude-code": {
		parse: func(_ string, raw map[string]any) hookEvent {
			return hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd"), Plan: str(raw, "tool_input", "plan")}
		},
		context: func(event string, text string, out io.Writer) error {
			name := "UserPromptSubmit"
			if event == HookSession {
				name = "SessionStart"
			}
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": name, "additionalContext": text}})
		},
		plan: func(res *planResult, out io.Writer) error {
			var decision map[string]any
			switch res.Review.Decision {
			case Approved:
				decision = map[string]any{"behavior": "allow"}
				if res.Review.Mode != "" {
					decision["updatedPermissions"] = []map[string]any{
						{"type": "setMode", "mode": res.Review.Mode, "destination": "session"},
					}
				}
			case Changes:
				decision = map[string]any{"behavior": "deny", "message": res.Feedback +
					"\nRevise the plan to address every comment, then call ExitPlanMode again so the user can review the new version."}
			default:
				return nil
			}
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": "PermissionRequest", "decision": decision}})
		},
		label: claudeCodeLabel,
	},
	"codex": {
		parse: func(_ string, raw map[string]any) hookEvent {
			return hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd")}
		},
		context: func(event string, text string, out io.Writer) error {
			name := "UserPromptSubmit"
			if event == HookSession {
				name = "SessionStart"
			}
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": name, "additionalContext": text}})
		},
	},
	"cursor": {
		parse: func(_ string, raw map[string]any) hookEvent {
			cwd := str(raw, "cwd")
			if roots, ok := raw["workspace_roots"].([]any); ok && cwd == "" && len(roots) > 0 {
				cwd, _ = roots[0].(string)
			}
			id := str(raw, "session_id")
			if id == "" {
				id = str(raw, "conversation_id")
			}
			return hookEvent{SessionID: id, Cwd: cwd}
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"additional_context": text})
		},
	},
	"gemini": {
		parse: func(_ string, raw map[string]any) hookEvent {
			ev := hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd")}
			if name := str(raw, "tool_input", "plan_filename"); name != "" {
				ev.Plan = readPlanFile(name, ev.Cwd, os.Getenv("GEMINI_PLANS_DIR"))
			}
			if ev.Plan == "" {
				ev.Plan = str(raw, "tool_input", "plan")
			}
			return ev
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{"additionalContext": text}})
		},
		plan: func(res *planResult, out io.Writer) error {
			switch res.Review.Decision {
			case Approved:
				return writeJSON(out, map[string]any{"decision": "allow"})
			case Changes:
				return writeJSON(out, map[string]any{"decision": "deny", "reason": res.Feedback +
					"\nRevise the plan to address every comment, then exit plan mode again so the user can review the new version."})
			}
			return nil
		},
	},
	"antigravity": {
		parse: func(_ string, raw map[string]any) hookEvent {
			cwd := str(raw, "cwd")
			if paths, ok := raw["workspacePaths"].([]any); ok && cwd == "" && len(paths) > 0 {
				cwd, _ = paths[0].(string)
			}
			return hookEvent{SessionID: str(raw, "conversationId"), Cwd: cwd}
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"injectSteps": []any{
				map[string]any{"systemMessage": map[string]any{"systemMessage": text}}}})
		},
	},
	"omp": {
		parse: func(_ string, raw map[string]any) hookEvent {
			return hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd"), Plan: str(raw, "plan")}
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"context": text})
		},
		plan: func(res *planResult, out io.Writer) error {
			switch res.Review.Decision {
			case Approved:
				return writeJSON(out, map[string]any{"decision": "approve"})
			case Changes:
				return writeJSON(out, map[string]any{"decision": "changes", "feedback": res.Feedback +
					"\nRevise the plan to address every comment, then submit it for review again."})
			}
			return nil
		},
	},
}

// HookAgents lists the agents dgm review hook has an adapter for.
func HookAgents() []string {
	var out []string
	for _, a := range agents.All() {
		if _, ok := adapters[a.ID]; ok {
			out = append(out, a.ID)
		}
	}
	return out
}

// HasHook reports whether the agent has an adapter for event.
func HasHook(agentID, event string) bool {
	ad, ok := adapters[agentID]
	if !ok {
		return false
	}
	if event == HookPlan {
		return ad.plan != nil
	}
	return ad.context != nil
}

// RunHook handles one hook call from an agent: it reads the agent's hook
// input from in and answers on out in that agent's format.
func RunHook(dir, agentID, event string, in io.Reader, out io.Writer, now time.Time) error {
	ad, ok := adapters[agentID]
	if !ok {
		return fmt.Errorf("no hooks for agent %q (one of: %s)", agentID, strings.Join(HookAgents(), ", "))
	}
	var raw map[string]any
	if err := json.NewDecoder(in).Decode(&raw); err != nil {
		return err
	}
	ev := ad.parse(event, raw)
	label := agents.Label(agentID)
	if ad.label != nil {
		label = ad.label()
	}
	switch event {
	case HookPlan:
		if ad.plan == nil {
			return fmt.Errorf("%s has no plan hook", label)
		}
		return planHook(dir, agentID, label, ev, ad, out)
	case HookPrompt, HookSession:
		if ev.SessionID == "" {
			return nil
		}
		_ = UpdateSession(dir, ev.SessionID, func(s *Session) {
			s.LastSeen = now
			s.Agent = agentID
			s.Client = label
			if ev.Cwd != "" {
				s.Cwd = ev.Cwd
			}
		})
		if a, ok := agents.Find(agentID); ok && a.InboxEnv[0] != "" {
			_ = RecordInbox(ev.SessionID, os.Getenv(a.InboxEnv[0]), os.Getenv(a.InboxEnv[1]), now)
		}
		text := InboxText(TakeInbox(dir, []string{TargetSession + ev.SessionID}, now))
		if text == "" {
			return nil
		}
		return ad.context(event, text, out)
	}
	return fmt.Errorf("unknown hook %q (plan, prompt or session)", event)
}

func planHook(dir, agentID, label string, ev hookEvent, ad adapter, out io.Writer) error {
	if strings.TrimSpace(ev.Plan) == "" || PlansFor(dir, agentID, ev.SessionID) != PlansInApp {
		return nil
	}
	r := &Review{
		Kind:    Plan,
		Title:   PlanTitle(ev.Plan),
		Content: ev.Plan,
		Session: ev.SessionID,
		Client:  label,
		Cwd:     ev.Cwd,
		Round:   1,
	}
	if a, ok := agents.Find(agentID); ok {
		r.Modes = a.PermissionModes
	}
	LinkPlan(dir, r, time.Now())
	got, err := Request(dir, r)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dgm:", err, "- showing the plan in the agent instead.")
		return nil
	}
	return ad.plan(&planResult{Review: got, Feedback: Feedback(got)}, out)
}

// PlanHook handles Claude Code's PermissionRequest for ExitPlanMode.
func PlanHook(dir string, in io.Reader, out io.Writer) error {
	return RunHook(dir, "claude-code", HookPlan, in, out, time.Now())
}

// PromptHook handles Claude Code's UserPromptSubmit.
func PromptHook(dir string, in io.Reader, out io.Writer, now time.Time) error {
	return RunHook(dir, "claude-code", HookPrompt, in, out, now)
}

// claudeCodeLabel names Claude Code and the app it runs in, from the
// CLAUDE_CODE_ENTRYPOINT it sets for commands and hooks.
func claudeCodeLabel() string {
	switch ep := os.Getenv("CLAUDE_CODE_ENTRYPOINT"); {
	case ep == "claude-vscode":
		return "Claude Code (VS Code)"
	case ep == "cli":
		return "Claude Code (terminal)"
	case strings.Contains(ep, "desktop"):
		return "Claude Code (desktop app)"
	case strings.Contains(ep, "jetbrains"):
		return "Claude Code (JetBrains)"
	default:
		return "Claude Code"
	}
}

// shellAgent is the agent running this dgm command, when it says so through
// its session variable, with its session ID.
func shellAgent() (agents.Agent, string) {
	for _, a := range agents.All() {
		if a.SessionEnv == "" {
			continue
		}
		if id := os.Getenv(a.SessionEnv); id != "" {
			return a, id
		}
	}
	return agents.Agent{}, ""
}

func shellClient() string {
	a, id := shellAgent()
	if id == "" {
		return ""
	}
	if ad, ok := adapters[a.ID]; ok && ad.label != nil {
		return ad.label()
	}
	return a.Label
}

func shellSession() string {
	_, id := shellAgent()
	return id
}

func readPlanFile(name, cwd, plansDir string) string {
	var tries []string
	if filepath.IsAbs(name) {
		tries = append(tries, name)
	} else {
		if plansDir != "" {
			tries = append(tries, filepath.Join(plansDir, name))
		}
		if cwd != "" {
			tries = append(tries, filepath.Join(cwd, name))
		}
	}
	for _, p := range tries {
		if b, err := os.ReadFile(p); err == nil {
			return string(b)
		}
	}
	return ""
}

func str(m map[string]any, path ...string) string {
	var cur any = m
	for _, k := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = obj[k]
	}
	s, _ := cur.(string)
	return s
}

func writeJSON(out io.Writer, v any) error { return json.NewEncoder(out).Encode(v) }

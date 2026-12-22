package connect

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/jsonedit"
)

// marker is in every hook command Dogumentor adds, so it can find them again.
const marker = " review hook "

// hookSpec is one hook Dogumentor registers with an agent.
type hookSpec struct {
	event   string // the agent's event name
	matcher string
	ours    string // plan, prompt or session
	timeout int    // in the agent's unit
}

// hookFile describes how an agent keeps hooks in a JSON file.
type hookFile struct {
	path   func(home string) string
	style  string // "groups" (event: [{matcher, hooks: [...]}]), "flat" (event: [{command}]), "named" (name: {event: [...]})
	top    string // the key holding events ("hooks"), or "" for the file's top level
	extra  map[string]any
	quiet  bool // append "2>/dev/null || true" so a failing hook never blocks
	specs  []hookSpec
	planOf string // the event+matcher whose other hooks count as another tool's plan hook
}

var hookFiles = map[string]hookFile{
	"claude-code": {
		path:  func(h string) string { return filepath.Join(h, ".claude", "settings.json") },
		style: "groups", top: "hooks", quiet: true,
		specs: []hookSpec{
			{event: "PermissionRequest", matcher: "ExitPlanMode", ours: "plan", timeout: 86400},
			{event: "SessionStart", matcher: "startup|resume", ours: "session", timeout: 10},
			{event: "UserPromptSubmit", ours: "prompt", timeout: 10},
		},
		planOf: "PermissionRequest/ExitPlanMode",
	},
	"codex": {
		path:  func(h string) string { return filepath.Join(h, ".codex", "hooks.json") },
		style: "groups", top: "hooks",
		specs: []hookSpec{
			{event: "SessionStart", matcher: "startup|resume", ours: "session", timeout: 10},
			{event: "UserPromptSubmit", ours: "prompt", timeout: 10},
		},
	},
	"cursor": {
		path:  func(h string) string { return filepath.Join(h, ".cursor", "hooks.json") },
		style: "flat", top: "hooks", extra: map[string]any{"version": 1},
		specs: []hookSpec{{event: "sessionStart", ours: "session", timeout: 10}},
	},
	"gemini": {
		path:  func(h string) string { return filepath.Join(h, ".gemini", "settings.json") },
		style: "groups", top: "hooks",
		specs: []hookSpec{
			{event: "SessionStart", ours: "session", timeout: 10000},
			{event: "BeforeAgent", ours: "prompt", timeout: 10000},
			{event: "BeforeTool", matcher: "exit_plan_mode", ours: "plan", timeout: 86400000},
		},
		planOf: "BeforeTool/exit_plan_mode",
	},
	"antigravity": {
		path:  func(h string) string { return filepath.Join(h, ".gemini", "config", "hooks.json") },
		style: "named",
		specs: []hookSpec{
			{event: "SessionStart", ours: "session", timeout: 10},
			{event: "PreInvocation", ours: "prompt", timeout: 10},
		},
	},
}

func hookCommand(exe, agentID, ours string, quiet bool) string {
	cmd := shellQuote(exe) + marker + ours + " --agent " + agentID
	if quiet {
		cmd += " 2>/dev/null || true"
	}
	return cmd
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " '\"$`\\") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// isOurs reports whether a hook command is one of Dogumentor's for ours.
func isOurs(cmd, ours string) bool {
	return strings.Contains(cmd, marker+ours+" ") || strings.HasSuffix(cmd, marker+ours) ||
		strings.Contains(cmd, marker+ours+"\t") || strings.Contains(cmd, marker+ours+" 2>")
}

func isAnyOurs(cmd string) bool {
	for _, o := range []string{"plan", "prompt", "session"} {
		if isOurs(cmd, o) {
			return true
		}
	}
	return false
}

type hookEntry struct {
	Matcher string `json:"matcher,omitempty"`
	Hooks   []struct {
		Command string `json:"command"`
	} `json:"hooks,omitempty"`
	Command string `json:"command,omitempty"`
	Type    string `json:"type,omitempty"`
}

func commandsIn(raw json.RawMessage) []string {
	var entries []hookEntry
	if json.Unmarshal(raw, &entries) != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.Command != "" {
			out = append(out, e.Command)
		}
		for _, h := range e.Hooks {
			out = append(out, h.Command)
		}
	}
	return out
}

// hookResult is the outcome of editing an agent's hook file.
type hookResult struct {
	updated []byte
	changed bool
	present []string // ours already there
	other   string   // another tool's plan hook, left in charge
}

// setHooks adds Dogumentor's hooks that are missing.
func setHooks(old []byte, hf hookFile, exe, agentID string, takePlan bool) (hookResult, error) {
	top, err := jsonedit.Parse(old)
	if err != nil {
		return hookResult{}, fmt.Errorf("not plain JSON, so Dogumentor won't edit it (%v); add the hooks by hand", err)
	}
	res := hookResult{}
	if hf.style == "named" {
		group, err := jsonedit.Parse(top.Get("dogumentor"))
		if err != nil {
			return res, err
		}
		for _, sp := range hf.specs {
			if cmds := commandsIn(group.Get(sp.event)); len(cmds) > 0 && isOurs(cmds[0], sp.ours) {
				res.present = append(res.present, sp.ours)
				continue
			}
			entry := []map[string]any{{"type": "command", "command": hookCommand(exe, agentID, sp.ours, hf.quiet), "timeout": sp.timeout}}
			b, _ := json.Marshal(entry)
			group.Set(sp.event, b)
			res.changed = true
		}
		if res.changed {
			top.Set("dogumentor", group.Marshal())
		}
		return finish(top, res)
	}
	if len(top.Keys()) == 0 {
		for k, v := range hf.extra {
			b, _ := json.Marshal(v)
			top.Set(k, b)
		}
	}
	events := top
	if hf.top != "" {
		events, err = jsonedit.Parse(top.Get(hf.top))
		if err != nil {
			return res, fmt.Errorf("%q isn't an object", hf.top)
		}
	}
	for _, sp := range hf.specs {
		raw := events.Get(sp.event)
		var entries []json.RawMessage
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &entries); err != nil {
				return res, fmt.Errorf("%q isn't a list", sp.event)
			}
		}
		found := false
		var kept []json.RawMessage
		for _, e := range entries {
			var he hookEntry
			_ = json.Unmarshal(e, &he)
			cmds := commandsIn(append(append([]byte("["), e...), ']'))
			ours := false
			for _, c := range cmds {
				if isOurs(c, sp.ours) {
					ours = true
				}
			}
			if ours {
				found = true
			} else if sp.ours == "plan" && he.Matcher == sp.matcher && len(cmds) > 0 {
				if takePlan {
					res.changed = true
					continue
				}
				res.other = cmds[0]
			}
			kept = append(kept, e)
		}
		if found {
			res.present = append(res.present, sp.ours)
			continue
		}
		if sp.ours == "plan" && res.other != "" {
			continue
		}
		cmd := hookCommand(exe, agentID, sp.ours, hf.quiet)
		var entry any
		if hf.style == "flat" {
			e := map[string]any{"command": cmd, "timeout": sp.timeout}
			if sp.matcher != "" {
				e["matcher"] = sp.matcher
			}
			entry = e
		} else {
			e := map[string]any{"hooks": []map[string]any{{"type": "command", "command": cmd, "timeout": sp.timeout}}}
			if sp.matcher != "" {
				e["matcher"] = sp.matcher
			}
			entry = e
		}
		b, _ := json.Marshal(entry)
		kept = append(kept, b)
		list, _ := json.Marshal(kept)
		events.Set(sp.event, list)
		res.changed = true
	}
	if res.changed {
		if hf.top != "" {
			top.Set(hf.top, events.Marshal())
		}
		for k, v := range hf.extra {
			if top.Get(k) == nil {
				b, _ := json.Marshal(v)
				top.Set(k, b)
			}
		}
	}
	return finish(top, res)
}

// removeHooks drops every Dogumentor hook and leaves the rest as it was.
func removeHooks(old []byte, hf hookFile) (hookResult, error) {
	top, err := jsonedit.Parse(old)
	if err != nil {
		return hookResult{}, fmt.Errorf("not plain JSON, so Dogumentor won't edit it (%v); remove the hooks by hand", err)
	}
	res := hookResult{}
	if hf.style == "named" {
		res.changed = top.Remove("dogumentor")
		return finish(top, res)
	}
	events := top
	if hf.top != "" {
		if events, err = jsonedit.Parse(top.Get(hf.top)); err != nil {
			return res, err
		}
	}
	for _, name := range events.Keys() {
		var entries []json.RawMessage
		if json.Unmarshal(events.Get(name), &entries) != nil {
			continue
		}
		var kept []json.RawMessage
		for _, e := range entries {
			cmds := commandsIn(append(append([]byte("["), e...), ']'))
			if len(cmds) > 0 && allOurs(cmds) {
				res.changed = true
				continue
			}
			kept = append(kept, e)
		}
		if len(kept) == len(entries) {
			continue
		}
		if len(kept) == 0 {
			events.Remove(name)
			continue
		}
		b, _ := json.Marshal(kept)
		events.Set(name, b)
	}
	if res.changed && hf.top != "" {
		if len(events.Keys()) == 0 {
			top.Remove(hf.top)
		} else {
			top.Set(hf.top, events.Marshal())
		}
	}
	return finish(top, res)
}

func allOurs(cmds []string) bool {
	for _, c := range cmds {
		if !isAnyOurs(c) {
			return false
		}
	}
	return true
}

func finish(top *jsonedit.Object, res hookResult) (hookResult, error) {
	if !res.changed {
		return res, nil
	}
	out, err := jsonedit.Indent(top.Marshal())
	res.updated = out
	return res, err
}

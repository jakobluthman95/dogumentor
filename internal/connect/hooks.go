package connect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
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
	trust  string // the TOML file, relative to home, where the agent saves which hooks the user approved
	// approve tells the user how to approve the hooks, for agents that need it.
	approve string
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
		trust: ".codex/config.toml",
		approve: "Codex only runs hooks you've approved. In the ChatGPT app, open Settings → Hooks and trust the ones with \"dgm review hook\". " +
			"In a terminal, run /hooks in Codex. You only need to do this once.",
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

// marshal is json.Marshal that leaves <, > and & as they are, so other
// tools' commands aren't rewritten.
func marshal(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(b.Bytes()), nil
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
	fixed   bool     // hooks of ours meant for another agent were replaced
	present []string // ours already there
	other   string   // another tool's plan hook, left in charge
}

// agentFlag finds the agent a hook command names. Hooks from before agents
// were named are Claude Code's.
var agentFlag = regexp.MustCompile(`--agent[ =](\S+)`)

func hookAgent(cmd string) string {
	if m := agentFlag.FindStringSubmatch(cmd); m != nil {
		return m[1]
	}
	return "claude-code"
}

// misplaced reports whether cmd is a hook of ours that doesn't belong in
// agentID's file, such as one copied over with another agent's settings.
func misplaced(cmd, agentID string) bool {
	return isAnyOurs(cmd) && hookAgent(cmd) != agentID
}

// hookGroup is a new entry for one of our hooks.
func hookGroup(hf hookFile, sp hookSpec, exe, agentID string) json.RawMessage {
	cmd := hookCommand(exe, agentID, sp.ours, hf.quiet)
	e := map[string]any{"command": cmd, "timeout": sp.timeout}
	if hf.style != "flat" {
		e["type"] = "command"
		e = map[string]any{"hooks": []map[string]any{e}}
	}
	if sp.matcher != "" {
		e["matcher"] = sp.matcher
	}
	b, _ := marshal(e)
	return b
}

// fixMisplaced replaces misplaced hooks with agentID's own where they stand,
// so other tools' hooks keep their positions (agents may store trust by
// position), and drops those the agent has no use for.
func fixMisplaced(events *jsonedit.Object, hf hookFile, exe, agentID string) (bool, error) {
	fixed := false
	for _, name := range events.Keys() {
		var entries []json.RawMessage
		if json.Unmarshal(events.Get(name), &entries) != nil {
			continue
		}
		right := map[string]bool{}
		for _, c := range commandsIn(events.Get(name)) {
			for _, sp := range hf.specs {
				if isOurs(c, sp.ours) && !misplaced(c, agentID) {
					right[sp.ours] = true
				}
			}
		}
		changed := false
		var kept []json.RawMessage
		for _, e := range entries {
			cmds := commandsIn(append(append([]byte("["), e...), ']'))
			var wrong []string
			for _, c := range cmds {
				if misplaced(c, agentID) {
					wrong = append(wrong, c)
				}
			}
			if len(wrong) == 0 {
				kept = append(kept, e)
				continue
			}
			changed = true
			if len(wrong) < len(cmds) {
				rest, err := withoutMisplaced(e, agentID)
				if err != nil {
					return false, err
				}
				kept = append(kept, rest)
				continue
			}
			for _, sp := range hf.specs {
				if sp.event == name && !right[sp.ours] && slices.ContainsFunc(wrong, func(c string) bool { return isOurs(c, sp.ours) }) {
					right[sp.ours] = true
					kept = append(kept, hookGroup(hf, sp, exe, agentID))
				}
			}
		}
		if !changed {
			continue
		}
		fixed = true
		if len(kept) == 0 {
			events.Remove(name)
			continue
		}
		b, err := marshal(kept)
		if err != nil {
			return false, err
		}
		events.Set(name, b)
	}
	return fixed, nil
}

// withoutMisplaced drops the misplaced hooks from an entry that also has
// another tool's.
func withoutMisplaced(entry json.RawMessage, agentID string) (json.RawMessage, error) {
	obj, err := jsonedit.Parse(entry)
	if err != nil {
		return nil, err
	}
	var hooks, kept []json.RawMessage
	if err := json.Unmarshal(obj.Get("hooks"), &hooks); err != nil {
		return nil, err
	}
	for _, h := range hooks {
		var one hookEntry
		if json.Unmarshal(h, &one) == nil && misplaced(one.Command, agentID) {
			continue
		}
		kept = append(kept, h)
	}
	b, err := marshal(kept)
	if err != nil {
		return nil, err
	}
	obj.Set("hooks", b)
	return obj.Marshal(), nil
}

// needsApproval reports whether the agent is still waiting for the user to
// approve one of our hooks in hooks, going by the approvals it saved. An
// approval names the hook's file, event and position.
func needsApproval(hooks, saved []byte, hf hookFile, path, agentID string) bool {
	top, err := jsonedit.Parse(hooks)
	if err != nil {
		return false
	}
	events, err := jsonedit.Parse(top.Get(hf.top))
	if err != nil {
		return false
	}
	ok := approvedHooks(string(saved))
	for _, sp := range hf.specs {
		var entries []hookEntry
		if json.Unmarshal(events.Get(sp.event), &entries) != nil {
			continue
		}
		for i, e := range entries {
			for k, h := range e.Hooks {
				if isOurs(h.Command, sp.ours) && !misplaced(h.Command, agentID) && !ok[fmt.Sprintf("%s:%s:%d:%d", path, snakeCase(sp.event), i, k)] {
					return true
				}
			}
		}
	}
	return false
}

// approvedHooks reads the approved hooks' keys from [hooks.state."key"]
// tables that have a trusted_hash and aren't turned off.
func approvedHooks(toml string) map[string]bool {
	ok := map[string]bool{}
	key := ""
	off := map[string]bool{}
	for _, line := range strings.Split(toml, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			key = ""
			if rest, found := strings.CutPrefix(line, `[hooks.state."`); found {
				key, _, _ = strings.Cut(rest, `"]`)
			}
			continue
		}
		name, value, _ := strings.Cut(line, "=")
		switch name, value = strings.TrimSpace(name), strings.TrimSpace(value); {
		case key == "":
		case name == "trusted_hash":
			ok[key] = true
		case name == "enabled" && strings.HasPrefix(value, "false"):
			off[key] = true
		}
	}
	for k := range off {
		delete(ok, k)
	}
	return ok
}

func snakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// setHooks adds Dogumentor's hooks that are missing, and puts right those
// meant for another agent.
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
			if cmds := commandsIn(group.Get(sp.event)); len(cmds) > 0 && isOurs(cmds[0], sp.ours) && !misplaced(cmds[0], agentID) {
				res.present = append(res.present, sp.ours)
				continue
			}
			entry := []map[string]any{{"type": "command", "command": hookCommand(exe, agentID, sp.ours, hf.quiet), "timeout": sp.timeout}}
			b, _ := marshal(entry)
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
			b, _ := marshal(v)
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
	if res.fixed, err = fixMisplaced(events, hf, exe, agentID); err != nil {
		return res, err
	}
	res.changed = res.fixed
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
		kept = append(kept, hookGroup(hf, sp, exe, agentID))
		list, _ := marshal(kept)
		events.Set(sp.event, list)
		res.changed = true
	}
	if res.changed {
		if hf.top != "" {
			top.Set(hf.top, events.Marshal())
		}
		for k, v := range hf.extra {
			if top.Get(k) == nil {
				b, _ := marshal(v)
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
		b, _ := marshal(kept)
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

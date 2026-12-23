// Package connect sets up an agent to work with Dogumentor in one step: the
// skill (instructions), the MCP server (tools) and, where the agent has
// them, hooks that open plans in the app and deliver reviews. Every change is
// planned and shown first, and config files are backed up before writing.
package connect

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/mcpserve"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/skill"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// Parts of a connection.
const (
	PartInstructions = "instructions"
	PartTools        = "tools"
	PartHooks        = "hooks"
)

// Step kinds.
const (
	KindUpToDate = "up-to-date"
	KindChange   = "change"
	KindManual   = "manual"
	KindKept     = "kept" // left alone on purpose (customised, another tool's hook)
)

// Step is one change, checked but not applied.
type Step struct {
	Part    string   `json:"part"`
	Kind    string   `json:"kind"`
	Note    string   `json:"note"`
	Path    string   `json:"path,omitempty"`
	Diff    string   `json:"diff,omitempty"`
	Command []string `json:"command,omitempty"`
	apply   func() (string, error)
}

// Plan is everything connecting (or disconnecting) an agent would do.
type Plan struct {
	Agent  string   `json:"agent"`
	Label  string   `json:"label"`
	Remove bool     `json:"remove"`
	Steps  []Step   `json:"steps"`
	Hints  []string `json:"hints,omitempty"`
}

// Changes reports whether applying the plan would change anything.
func (p *Plan) Changes() bool {
	for _, s := range p.Steps {
		if s.apply != nil {
			return true
		}
	}
	return false
}

// Options for planning a connection.
type Options struct {
	Home     string
	Exe      string // the dgm command agents start
	DocsDir  string
	Force    bool // replace customised skills and different MCP entries
	TakePlan bool // replace another tool's plan hook
}

// PlanConnect works out how to connect an agent, without writing.
func PlanConnect(id string, o Options) (*Plan, error) {
	a, ok := agents.Find(id)
	if !ok {
		return nil, unknown(id)
	}
	p := &Plan{Agent: a.ID, Label: a.Label}

	steps, err := skill.PlanAgent(o.Home, a, o.Force)
	if err != nil {
		return nil, err
	}
	for _, st := range steps {
		p.Steps = append(p.Steps, skillStep(st))
	}
	if len(steps) == 0 {
		p.Steps = append(p.Steps, Step{Part: PartInstructions, Kind: KindManual,
			Note: a.Label + " has no skills folder; the MCP server's instructions tell it how to use Dogumentor."})
	}

	mp, err := mcpserve.PlanInstall(a.ID, o.Exe, o.Home, o.Force)
	if err != nil {
		return nil, err
	}
	p.Steps = append(p.Steps, mcpStep(mp))
	pending := map[string][]byte{}
	if mp.Kind == mcpserve.PlanFile {
		pending[mp.Path] = mp.NewContent()
	}

	hs, hints, err := planHooks(a, o, pending)
	if err != nil {
		return nil, err
	}
	p.Steps = append(p.Steps, hs...)
	p.Hints = append(p.Hints, hints...)
	return p, nil
}

// PlanDisconnect works out how to remove Dogumentor from an agent. The shared
// skill stays, since other agents read it too.
func PlanDisconnect(id string, o Options) (*Plan, error) {
	a, ok := agents.Find(id)
	if !ok {
		return nil, unknown(id)
	}
	p := &Plan{Agent: a.ID, Label: a.Label, Remove: true}
	for _, st := range skill.PlanRemove(o.Home, a) {
		p.Steps = append(p.Steps, skillStep(st))
	}
	mp, err := mcpserve.PlanUninstall(a.ID, o.Home)
	if err != nil {
		return nil, err
	}
	p.Steps = append(p.Steps, mcpStep(mp))
	if hf, ok := hookFiles[a.ID]; ok {
		path := hf.path(o.Home)
		old, err := readOptional(path)
		if err != nil {
			return nil, err
		}
		backup := true
		if mp.Kind == mcpserve.PlanFile && mp.Path == path {
			old, backup = mp.NewContent(), false
		}
		if old != nil {
			res, err := removeHooks(old, hf)
			if err != nil {
				p.Steps = append(p.Steps, Step{Part: PartHooks, Kind: KindManual, Path: path, Note: term.Tildify(path) + ": " + err.Error()})
			} else if res.changed {
				st, err := fileStep(PartHooks, path, old, res.updated, "Remove Dogumentor's hooks from "+term.Tildify(path), backup)
				if err != nil {
					return nil, err
				}
				p.Steps = append(p.Steps, st)
			}
		}
	}
	if a.ID == "omp" {
		path := ompExtensionPath(o.Home)
		if b, err := os.ReadFile(path); err == nil {
			if bytes.HasPrefix(b, []byte(ompMarker)) {
				p.Steps = append(p.Steps, Step{Part: PartHooks, Kind: KindChange, Path: path,
					Note:  "Remove the Dogumentor extension " + term.Tildify(path),
					apply: func() (string, error) { return "Removed " + term.Tildify(path), os.Remove(path) }})
			} else {
				p.Steps = append(p.Steps, Step{Part: PartHooks, Kind: KindKept, Path: path, Note: term.Tildify(path) + " was changed, so it's left in place"})
			}
		}
	}
	if review.HasHook(a.ID, review.HookPlan) && review.PlansFor(o.DocsDir, a.ID, "") == review.PlansInApp {
		p.Steps = append(p.Steps, Step{Part: PartHooks, Kind: KindChange,
			Note: "Show " + a.Label + "'s plans in the agent again",
			apply: func() (string, error) {
				return "", review.SetAgentPlans(o.DocsDir, a.ID, review.PlansInEditor)
			}})
	}
	return p, nil
}

// planHooks plans the hook files; pending holds files an earlier step will
// already have rewritten.
func planHooks(a agents.Agent, o Options, pending map[string][]byte) ([]Step, []string, error) {
	read := func(path string) ([]byte, error) {
		if b, ok := pending[path]; ok {
			return b, nil
		}
		return readOptional(path)
	}
	var steps []Step
	var hints []string
	if a.ID == "omp" {
		path := ompExtensionPath(o.Home)
		want := ompExtension(o.Exe)
		old, err := readOptional(path)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case bytes.Equal(old, want):
			steps = append(steps, Step{Part: PartHooks, Kind: KindUpToDate, Path: path, Note: "The Dogumentor extension is in " + term.Tildify(path)})
		case old != nil && !bytes.HasPrefix(old, []byte(ompMarker)):
			steps = append(steps, Step{Part: PartHooks, Kind: KindKept, Path: path, Note: term.Tildify(path) + " exists and wasn't written by Dogumentor, so it's left alone"})
		default:
			st, err := fileStep(PartHooks, path, old, want, "Add an OMP extension that opens plans in the app and delivers reviews ("+term.Tildify(path)+")", true)
			if err != nil {
				return nil, nil, err
			}
			steps = append(steps, st)
		}
	} else if hf, ok := hookFiles[a.ID]; ok {
		path := hf.path(o.Home)
		old, err := read(path)
		if err != nil {
			return nil, nil, err
		}
		_, rewritten := pending[path]
		res, err := setHooks(old, hf, o.Exe, a.ID, o.TakePlan)
		switch {
		case err != nil:
			steps = append(steps, Step{Part: PartHooks, Kind: KindManual, Path: path, Note: term.Tildify(path) + ": " + err.Error()})
		case res.changed:
			note := "Add Dogumentor's hooks to " + term.Tildify(path)
			if res.fixed {
				note = "Update Dogumentor's hooks in " + term.Tildify(path) + ": some were set up for another agent"
			}
			st, err := fileStep(PartHooks, path, old, res.updated, note, !rewritten)
			if err != nil {
				return nil, nil, err
			}
			steps = append(steps, st)
		default:
			steps = append(steps, Step{Part: PartHooks, Kind: KindUpToDate, Path: path, Note: "Dogumentor's hooks are in " + term.Tildify(path)})
		}
		if res.other != "" {
			steps = append(steps, Step{Part: PartHooks, Kind: KindKept, Path: path,
				Note: "Another tool already handles plans (" + res.other + "), so Dogumentor's plan hook wasn't added. " +
					"Use --take-plan-hook (or Take over in the app) to let Dogumentor handle them instead."})
		}
		if hf.approve != "" && res.changed {
			hints = append(hints, "One more step after connecting: "+hf.approve+" Also approve any other tool's hook it lists as new, if you use it.")
		}
	} else {
		note := a.Label + " has no hooks Dogumentor can use. "
		switch a.Delivery {
		case agents.DeliverNotes:
			note += "Plans reach the app when the agent calls review_plan; reviews you send from the app reach it when it next uses a Dogumentor tool."
		}
		steps = append(steps, Step{Part: PartHooks, Kind: KindManual, Note: note})
	}
	if review.HasHook(a.ID, review.HookPlan) && a.SessionEnv == "" {
		if review.PlansFor(o.DocsDir, a.ID, "") != review.PlansInApp {
			steps = append(steps, Step{Part: PartHooks, Kind: KindChange,
				Note: "Open " + a.Label + "'s plans in the Dogumentor app (dgm review plans editor --agent " + a.ID + " turns it off)",
				apply: func() (string, error) {
					return "", review.SetAgentPlans(o.DocsDir, a.ID, review.PlansInApp)
				}})
		}
	} else if a.SessionEnv != "" {
		hints = append(hints, "Plans open in the app per session: run dgm review plans app from a "+a.Label+" session (the skill asks before planning).")
	}
	return steps, hints, nil
}

func skillStep(st skill.Step) Step {
	s := Step{Part: PartInstructions, Note: st.Note, Path: st.Path, Diff: st.Diff}
	switch st.Kind {
	case skill.StepUpToDate:
		s.Kind = KindUpToDate
	case skill.StepManual:
		s.Kind = KindManual
	case skill.StepCustomised:
		s.Kind = KindKept
	default:
		s.Kind = KindChange
	}
	if st.Changes() {
		s.apply = func() (string, error) { return "", st.Apply() }
	}
	return s
}

func mcpStep(mp *mcpserve.InstallPlan) Step {
	s := Step{Part: PartTools, Note: mp.Note, Path: mp.Path, Diff: mp.Diff, Command: mp.Command}
	switch mp.Kind {
	case mcpserve.PlanUpToDate:
		s.Kind = KindUpToDate
	case mcpserve.PlanManual:
		s.Kind = KindManual
		if mp.Snippet != "" {
			s.Note += "\n\n" + mp.Snippet
		}
	default:
		s.Kind = KindChange
		if s.Note == "" {
			s.Note = "Add the Dogumentor MCP server"
			if s.Path != "" {
				s.Note += " to " + term.Tildify(s.Path)
			}
		}
		s.apply = func() (string, error) { return mcpserve.ApplyInstall(mp) }
	}
	return s
}

// fileStep writes after to path, refusing if the file changed since the
// plan and keeping a backup of what was there.
func fileStep(part, path string, before, after []byte, note string, backup bool) (Step, error) {
	diff, err := gitx.Diff("current", "new", filepath.Base(path), before, after)
	if err != nil {
		return Step{}, err
	}
	hash := docs.HashBytes(before)
	existed := before != nil && backup
	return Step{Part: part, Kind: KindChange, Path: path, Diff: diff, Note: note, apply: func() (string, error) {
		cur, err := readOptional(path)
		if err != nil {
			return "", err
		}
		if docs.HashBytes(cur) != hash {
			return "", fmt.Errorf("%s changed since the preview; review the change again", term.Tildify(path))
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		msg := ""
		if existed {
			if err := os.WriteFile(path+".dogumentor-backup", before, 0o600); err != nil {
				return "", err
			}
			msg = "The previous " + filepath.Base(path) + " is in " + term.Tildify(path+".dogumentor-backup") + "."
		}
		return msg, os.WriteFile(path, after, 0o644)
	}}, nil
}

// Apply carries out a plan, step by step, and returns what it did.
func Apply(p *Plan) ([]string, error) {
	var out []string
	for _, s := range p.Steps {
		if s.apply == nil {
			continue
		}
		msg, err := s.apply()
		if err != nil {
			return out, fmt.Errorf("%s: %w", s.Note, err)
		}
		if msg != "" {
			out = append(out, msg)
		}
	}
	if p.Remove {
		out = append(out, "Disconnected "+p.Label+". Restart it (or start a new session) to drop Dogumentor.")
	} else {
		out = append(out, "Connected "+p.Label+". Restart it (or start a new session) to load Dogumentor.")
	}
	return out, nil
}

func readOptional(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

func unknown(id string) error {
	return fmt.Errorf("unknown agent %q (one of: %s)", id, joinIDs())
}

package connect

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// Part states.
const (
	StateOK      = "ok"
	StateMissing = "missing"
	StateUpdate  = "update"  // installed, but older or different
	StateManual  = "manual"  // can't be done from here
	StateNone    = "none"    // the agent has no such feature
	StateOther   = "other"   // another tool handles it
	StateNotes   = "notes"   // reviews arrive through tool results only
	StatePending = "pending" // set up, but plans show in the agent
	StateApprove = "approve" // set up, but the user hasn't approved the hooks in the agent
)

// Status is how one agent is connected, part by part.
type Status struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Note         string `json:"note,omitempty"`
	Detected     bool   `json:"detected"`
	Connected    bool   `json:"connected"`
	Instructions string `json:"instructions"`
	Tools        string `json:"tools"`
	PlanHook     string `json:"planHook"`
	Delivery     string `json:"delivery"`
	// Approve says how to approve the hooks, while the agent waits for it.
	Approve string `json:"approve,omitempty"`
}

// Statuses lists every agent and how far it's connected.
func Statuses(o Options) []Status {
	var out []Status
	for _, a := range agents.All() {
		out = append(out, statusOf(a, o))
	}
	return out
}

// StatusOf is one agent's status.
func StatusOf(id string, o Options) (Status, error) {
	a, ok := agents.Find(id)
	if !ok {
		return Status{}, unknown(id)
	}
	return statusOf(a, o), nil
}

func statusOf(a agents.Agent, o Options) Status {
	st := Status{ID: a.ID, Label: a.Label, Note: a.Note, Detected: a.Detected(o.Home)}
	p, err := PlanConnect(a.ID, o)
	if err != nil {
		st.Instructions, st.Tools, st.PlanHook, st.Delivery = StateManual, StateManual, StateNone, StateNotes
		return st
	}
	st.Instructions = partState(p, PartInstructions)
	st.Tools = partState(p, PartTools)
	hooks := partState(p, PartHooks)

	st.PlanHook = StateNone
	if review.HasHook(a.ID, review.HookPlan) {
		st.PlanHook = hooks
		for _, s := range p.Steps {
			if s.Part == PartHooks && s.Kind == KindKept && strings.Contains(s.Note, "Another tool") {
				st.PlanHook = StateOther
			}
		}
		if st.PlanHook == StateOK && a.SessionEnv == "" && review.PlansFor(o.DocsDir, a.ID, "") != review.PlansInApp {
			st.PlanHook = StatePending
		}
	}
	st.Delivery = StateNotes
	if review.HasHook(a.ID, review.HookPrompt) || review.HasHook(a.ID, review.HookSession) {
		if _, ok := hookFiles[a.ID]; ok || a.ID == "omp" {
			st.Delivery = hooks
			if st.Delivery == StatePending {
				st.Delivery = StateOK
			}
			if hf := hookFiles[a.ID]; st.Delivery == StateOK && hf.trust != "" {
				path := hf.path(o.Home)
				hooks, _ := os.ReadFile(path)
				saved, _ := os.ReadFile(filepath.Join(o.Home, filepath.FromSlash(hf.trust)))
				if needsApproval(hooks, saved, hf, path, a.ID) {
					st.Delivery, st.Approve = StateApprove, hf.approve
				}
			}
		}
	}
	st.Connected = st.Tools == StateOK
	return st
}

func partState(p *Plan, part string) string {
	state := StateOK
	seen := false
	for _, s := range p.Steps {
		if s.Part != part {
			continue
		}
		seen = true
		switch s.Kind {
		case KindManual:
			if state == StateOK {
				state = StateManual
			}
		case KindKept:
			if state == StateOK && !strings.Contains(s.Note, "Another tool") {
				state = StateUpdate
			}
		case KindChange:
			if strings.HasPrefix(s.Note, "Open ") {
				if state == StateOK {
					state = StatePending
				}
				continue
			}
			if strings.HasPrefix(s.Note, "Update") || strings.HasPrefix(s.Note, "Replace") {
				state = StateUpdate
			} else {
				state = StateMissing
			}
		}
	}
	if !seen {
		return StateNone
	}
	return state
}

func joinIDs() string { return strings.Join(agents.IDs(), ", ") }

const usage = `Usage:
  dgm connect                         list agents and how far each is connected (read-only)
  dgm connect <agent> [--yes] [--force] [--take-plan-hook]
                                      give an agent Dogumentor's skill, MCP server and hooks;
                                      shows every change first and backs up files it edits
  dgm disconnect <agent> [--yes]      remove them again (the shared skill stays)

  --force           replace a customised skill or a different MCP entry
  --take-plan-hook  let Dogumentor handle plans when another tool's plan hook is there

Agents: %s`

// Run is dgm connect and dgm disconnect.
func Run(docsDir, exe string, remove bool, args []string) error {
	fs := flag.NewFlagSet("connect", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "don't ask before writing")
	force := fs.Bool("force", false, "replace customised or different entries")
	take := fs.Bool("take-plan-hook", false, "replace another tool's plan hook")
	fs.Usage = func() { fmt.Printf(usage+"\n", joinIDs()) }
	var id string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	o := Options{Home: home, Exe: exe, DocsDir: docsDir, Force: *force, TakePlan: *take}
	if id == "" {
		if remove {
			return errors.New("usage: dgm disconnect <agent>")
		}
		printStatuses(Statuses(o))
		return nil
	}
	var p *Plan
	if remove {
		p, err = PlanDisconnect(id, o)
	} else {
		p, err = PlanConnect(id, o)
	}
	if err != nil {
		return err
	}
	return confirmAndApply(p, *yes)
}

func confirmAndApply(p *Plan, yes bool) error {
	for _, s := range p.Steps {
		mark := map[string]string{KindUpToDate: "✓", KindChange: "+", KindManual: "·", KindKept: "·"}[s.Kind]
		if p.Remove && s.Kind == KindChange {
			mark = "-"
		}
		fmt.Printf("%s %-12s %s\n", mark, s.Part, firstLine(s.Note))
		if s.Diff != "" && s.Kind == KindChange {
			fmt.Print(indent(s.Diff))
		}
		if len(s.Command) > 0 && s.Kind == KindChange {
			fmt.Println("    will run:", strings.Join(s.Command, " "))
		}
		if s.Kind == KindManual && strings.Contains(s.Note, "\n") {
			fmt.Print(indent(s.Note[strings.Index(s.Note, "\n")+1:]))
		}
	}
	for _, h := range p.Hints {
		fmt.Println("💡", h)
	}
	if !p.Changes() {
		if p.Remove {
			fmt.Println(p.Label, "has nothing from Dogumentor to remove.")
		} else {
			fmt.Println(p.Label, "is connected; nothing to change.")
		}
		return nil
	}
	q := "Connect " + p.Label + "?"
	if p.Remove {
		q = "Disconnect " + p.Label + "?"
	}
	if err := term.Confirm(q, yes); err != nil {
		return err
	}
	msgs, err := Apply(p)
	for _, m := range msgs {
		fmt.Println(m)
	}
	return err
}

func printStatuses(list []Status) {
	sym := map[string]string{StateOK: "✓", StateMissing: "✗", StateUpdate: "↻", StateManual: "·", StateNone: "–", StateOther: "◐", StateNotes: "·", StatePending: "◐", StateApprove: "!"}
	fmt.Printf("%-20s %-13s %-6s %-6s %-7s %s\n", "Agent", "Instructions", "Tools", "Plans", "Reviews", "ID")
	for _, s := range list {
		if !s.Detected && !s.Connected {
			continue
		}
		fmt.Printf("%-20s %-13s %-6s %-6s %-7s %s\n", s.Label, sym[s.Instructions], sym[s.Tools], sym[s.PlanHook], sym[s.Delivery], s.ID)
	}
	for _, s := range list {
		if s.Approve != "" {
			fmt.Println("\n! " + s.Approve)
		}
	}
	fmt.Println("\n✓ set up  ✗ missing  ↻ needs an update  ! needs your approval in the agent  ◐ partly (another tool, or plans still show in the agent)  · by hand / tool results  – not available")
	fmt.Println("Connect one with: dgm connect <agent>. Agents not found on this Mac are hidden; dgm connect <agent> works for them too.")
}

func firstLine(s string) string {
	if i := strings.Index(s, "\n"); i >= 0 {
		return s[:i]
	}
	return s
}

func indent(s string) string {
	var b bytes.Buffer
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		b.WriteString("    " + l + "\n")
	}
	return b.String()
}

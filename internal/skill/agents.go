package skill

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/term"
	"github.com/jakobluthman95/dogumentor/internal/version"
)

// Step kinds.
const (
	StepUpToDate   = "up-to-date"
	StepInstall    = "install"
	StepUpdate     = "update"
	StepLink       = "link"
	StepCustomised = "customised"
	StepManual     = "manual"
	StepRemove     = "remove"
)

// Step is one change that makes the skill available somewhere, checked but
// not applied.
type Step struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Diff  string `json:"diff,omitempty"`
	Note  string `json:"note"`
	apply func() error
}

func (s Step) Changes() bool { return s.apply != nil }

func (s Step) Apply() error {
	if s.apply == nil {
		return nil
	}
	return s.apply()
}

// PlanShared works out what installing the shared copy would do.
func PlanShared(home string, force bool) (Step, error) {
	return planCopy(agents.SharedSkillDir(home), force)
}

func planCopy(dir string, force bool) (Step, error) {
	state, differing, err := Status(dir)
	if err != nil {
		return Step{}, err
	}
	st := Step{Path: dir}
	switch state {
	case Matches:
		st.Kind, st.Note = StepUpToDate, term.Tildify(dir)+" matches dgm "+version.Get()
		if _, ok := readSkillMarker(dir); !ok {
			st.apply = func() error { return writeSkillMarker(dir) }
		}
	case Missing:
		files, err := bundledSkill()
		if err != nil {
			return Step{}, err
		}
		var names []string
		for _, f := range files {
			names = append(names, f.name)
		}
		st.Kind, st.Note = StepInstall, "Install the skill in "+term.Tildify(dir)+" ("+strings.Join(names, ", ")+")"
		st.apply = func() error { return writeSkill(dir) }
	case Outdated:
		d, _, err := skillDiff(dir)
		if err != nil {
			return Step{}, err
		}
		st.Kind, st.Diff, st.Note = StepUpdate, d, "Update the skill in "+term.Tildify(dir)+" to dgm "+version.Get()
		st.apply = func() error { return writeSkill(dir) }
	case Customised:
		d, _, err := skillDiff(dir)
		if err != nil {
			return Step{}, err
		}
		st.Diff = d
		if force {
			st.Kind, st.Note = StepUpdate, "Replace the customised skill in "+term.Tildify(dir)+" ("+strings.Join(differing, ", ")+" differ)"
			st.apply = func() error { return writeSkill(dir) }
		} else {
			st.Kind = StepCustomised
			st.Note = term.Tildify(dir) + " was changed after Dogumentor installed it, so it's left as it is (" +
				strings.Join(differing, ", ") + " differ from dgm " + version.Get() + "; --force replaces it)"
		}
	}
	return st, nil
}

// PlanAgent works out what makes the skill available to one agent: the
// shared copy, plus a link in the agent's own folder when it has one.
func PlanAgent(home string, a agents.Agent, force bool) ([]Step, error) {
	if a.SkillManual != "" {
		return []Step{{Kind: StepManual, Note: a.SkillManual}}, nil
	}
	if !a.ReadsShared && a.SkillDir == "" {
		return nil, nil
	}
	if a.SkillDir != "" {
		own := a.SkillPath(home)
		if info, err := os.Lstat(own); err == nil && info.IsDir() {
			st, err := planCopy(own, force)
			if err != nil {
				return nil, err
			}
			return []Step{st}, nil
		}
	}
	shared, err := PlanShared(home, force)
	if err != nil {
		return nil, err
	}
	steps := []Step{shared}
	if a.SkillDir == "" {
		return steps, nil
	}
	own := a.SkillPath(home)
	info, err := os.Lstat(own)
	switch {
	case errors.Is(err, os.ErrNotExist):
		target, rerr := filepath.Rel(filepath.Dir(own), agents.SharedSkillDir(home))
		if rerr != nil {
			target = agents.SharedSkillDir(home)
		}
		steps = append(steps, Step{
			Kind: StepLink, Path: own,
			Note: fmt.Sprintf("Link %s to the shared copy, so %s reads it", term.Tildify(own), a.Label),
			apply: func() error {
				if err := os.MkdirAll(filepath.Dir(own), 0o755); err != nil {
					return err
				}
				return os.Symlink(target, own)
			},
		})
	case err != nil:
		return nil, err
	case info.Mode()&os.ModeSymlink != 0:
		if dest, err := filepath.EvalSymlinks(own); err == nil && sameDir(dest, agents.SharedSkillDir(home)) {
			steps = append(steps, Step{Kind: StepUpToDate, Path: own, Note: term.Tildify(own) + " links to the shared copy"})
		} else {
			steps = append(steps, Step{Kind: StepCustomised, Path: own, Note: term.Tildify(own) + " links somewhere else, so it's left as it is"})
		}
	default:
		st, err := planCopy(own, force)
		if err != nil {
			return nil, err
		}
		steps = append(steps, st)
	}
	return steps, nil
}

// PlanRemove works out how to take the skill away from one agent. The
// shared copy stays: other agents read it too.
func PlanRemove(home string, a agents.Agent) []Step {
	if a.SkillDir == "" {
		return nil
	}
	own := a.SkillPath(home)
	info, err := os.Lstat(own)
	if err != nil {
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return []Step{{Kind: StepRemove, Path: own, Note: "Remove the link " + term.Tildify(own),
			apply: func() error { return os.Remove(own) }}}
	}
	if state, _, err := Status(own); err == nil && state == Matches {
		return []Step{{Kind: StepRemove, Path: own, Note: "Remove the skill copy in " + term.Tildify(own),
			apply: func() error { return os.RemoveAll(own) }}}
	}
	return []Step{{Kind: StepCustomised, Path: own, Note: term.Tildify(own) + " was changed, so it's left in place"}}
}

func sameDir(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// AgentState is how the skill stands for one agent, for status lists.
func AgentState(home string, a agents.Agent) (string, string) {
	if a.SkillManual != "" {
		return StepManual, a.SkillManual
	}
	p := a.SkillPath(home)
	if p == "" {
		return StepManual, ""
	}
	state, _, err := Status(p)
	if err != nil {
		return StepManual, err.Error()
	}
	switch state {
	case Matches:
		return StepUpToDate, term.Tildify(p)
	case Outdated:
		return StepUpdate, term.Tildify(p) + " is from an older dgm"
	case Customised:
		return StepCustomised, term.Tildify(p) + " is customised"
	}
	return StepInstall, "not in " + term.Tildify(p)
}

func installForAgent(home string, a agents.Agent, yes, force bool) error {
	steps, err := PlanAgent(home, a, force)
	if err != nil {
		return err
	}
	var todo []Step
	for _, st := range steps {
		if st.Diff != "" && st.Kind != StepCustomised {
			fmt.Print(st.Diff)
		}
		fmt.Println("-", st.Note)
		if st.Changes() {
			todo = append(todo, st)
		}
	}
	if len(todo) == 0 {
		return tidyLegacySkill(agents.SharedSkillDir(home), yes)
	}
	if err := term.Confirm("Go ahead?", yes); err != nil {
		return err
	}
	for _, st := range todo {
		if err := st.Apply(); err != nil {
			return err
		}
	}
	fmt.Printf("%s can use the dogumentor skill (start a new session to load it).\n", a.Label)
	return tidyLegacySkill(agents.SharedSkillDir(home), yes)
}

package setup

import (
	"context"
	"fmt"
	"github.com/jakobluthman95/dogumentor/internal/agents"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/ghcli"
	"github.com/jakobluthman95/dogumentor/internal/notion"
	"github.com/jakobluthman95/dogumentor/internal/share"
	"github.com/jakobluthman95/dogumentor/internal/skill"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// CheckState is how one doctor check came out.
type CheckState string

const (
	CheckOK      CheckState = "ok"
	CheckInfo    CheckState = "info"
	CheckProblem CheckState = "problem"
)

// Check is one line of dgm doctor.
type Check struct {
	Name   string     `json:"name"`
	State  CheckState `json:"state"`
	Detail string     `json:"detail"`
}

// Checks runs every doctor check without changing anything.
func Checks(dir string) []Check {
	var out []Check
	add := func(name string, state CheckState, detail string) {
		out = append(out, Check{Name: name, State: state, Detail: detail})
	}
	report := func(name string, good bool, detail string) {
		if good {
			add(name, CheckOK, detail)
		} else {
			add(name, CheckProblem, detail)
		}
	}
	optional := func(name string, state term.Access, detail string) {
		if state == term.NotSetUp {
			add(name, CheckInfo, detail)
		} else {
			report(name, state == term.AccessOK, detail)
		}
	}

	if _, err := os.Stat(ConfigEnvFile()); err == nil {
		detail := term.Tildify(ConfigEnvFile())
		if EnvFileExplicit() {
			detail += " (from DGM_ENV_FILE)"
		}
		add("config", CheckOK, detail)
	} else {
		add("config", CheckInfo, term.Tildify(ConfigEnvFile())+" not found (optional; run dgm init to create it)")
	}

	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		add("docs", CheckOK, fmt.Sprintf("%s (%d docs)", term.Tildify(dir), len(docs.MarkdownFiles(dir))))
	} else {
		report("docs", false, term.Tildify(dir)+" does not exist yet (Dogumentor creates it on first run)")
	}

	state, detail := notion.CheckAccess()
	optional("notion", state, detail)

	gh, ghDetail := share.CheckAccess()
	switch _, err := exec.LookPath("git"); {
	case err == nil:
		add("git", CheckOK, "found")
	case gh != term.NotSetUp:
		report("git", false, "git not found; dgm share needs it to upload images")
	default:
		add("git", CheckInfo, "not found (needed for dgm share, notion diff and skill diff)")
	}
	optional("github", gh, ghDetail)
	switch st := ghcli.Check(context.Background()); st.State {
	case ghcli.Ready:
		add("gh", CheckOK, st.Detail)
	case ghcli.Missing:
		add("gh", CheckInfo, st.Detail)
	default:
		add("gh", CheckProblem, st.Detail)
	}

	skillChecks(add)
	if old := LegacyEnvVars(); len(old) > 0 {
		add("settings", CheckProblem, "old mdv settings are still set and ignored: "+strings.Join(old, ", "))
	}
	return out
}

// Doctor checks the setup without changing anything.
func Doctor(dir string) error {
	var problems []string
	for _, c := range Checks(dir) {
		mark := map[CheckState]string{CheckOK: "✓", CheckInfo: "·", CheckProblem: "✗"}[c.State]
		fmt.Printf("%s %-8s %s\n", mark, c.Name, c.Detail)
		if c.State == CheckProblem {
			problems = append(problems, c.Name)
		}
	}
	if len(problems) > 0 {
		fmt.Println(term.DimStyle.Render("\nFix the ✗ items above (" + strings.Join(problems, ", ") + "); Notion and GitHub are optional."))
	}
	return nil
}

func skillChecks(add func(string, CheckState, string)) {
	home, _ := os.UserHomeDir()
	shared := skill.DefaultDir()
	switch state, _, err := skill.Status(shared); {
	case err != nil:
		add("skill", CheckInfo, err.Error())
	case state == skill.Matches:
		add("skill", CheckOK, term.Tildify(shared)+" matches this dgm version")
	case state == skill.Outdated:
		add("skill", CheckInfo, term.Tildify(shared)+" is from an older dgm: run dgm skill install to update it")
	case state == skill.Customised:
		add("skill", CheckInfo, term.Tildify(shared)+" is customised (changed after install, or not installed by Dogumentor): dgm skill diff")
	default:
		add("skill", CheckInfo, "not installed in "+term.Tildify(shared)+": dgm skill install (or dgm connect <agent>)")
	}
	for _, a := range agents.All() {
		if a.SkillDir == "" || !a.Detected(home) {
			continue
		}
		switch kind, detail := skill.AgentState(home, a); kind {
		case skill.StepUpToDate:
			add("skill", CheckOK, a.Label+": "+detail)
		case skill.StepInstall:
			add("skill", CheckInfo, a.Label+": "+detail+": dgm skill install --agent "+a.ID)
		default:
			add("skill", CheckInfo, a.Label+": "+detail)
		}
	}
	if old := skill.LegacyDir(shared); old != "" {
		add("skill", CheckInfo, "mdv's old skill (or a link to it) is still in "+term.Tildify(old)+": dgm skill install removes it")
	}
	if home != "" {
		if old := skill.LegacyDir(filepath.Join(home, ".claude", "skills", agents.SkillName)); old != "" {
			add("skill", CheckInfo, "mdv's old skill is still in "+term.Tildify(old)+": move any changes into the dogumentor skill and delete it")
		}
	}
}

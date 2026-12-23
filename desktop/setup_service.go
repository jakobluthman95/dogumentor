package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/connect"
	"github.com/jakobluthman95/dogumentor/internal/guide"
	"github.com/jakobluthman95/dogumentor/internal/render"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// SetupService backs the Setup page and first-run setup (the same checks as
// dgm doctor, installing dgm, connecting agents as dgm connect does) and the
// Help view.
type SetupService struct {
	dir   string
	plans *plans[*connect.Plan]
}

// HelpPage is one guide, rendered.
type HelpPage struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	HTML  string `json:"html"`
}

// ConnectPlanView is a previewed connection (or disconnection) of an agent.
type ConnectPlanView struct {
	ID     string         `json:"id"`
	Agent  string         `json:"agent"`
	Label  string         `json:"label"`
	Remove bool           `json:"remove"`
	Steps  []connect.Step `json:"steps"`
	Hints  []string       `json:"hints"`
}

func (s *SetupService) Checks() []setup.Check { return setup.Checks(s.dir) }

// dgmCLI is the Dogumentor command agents should start. The app itself isn't it.
func dgmCLI() (string, error) {
	if p, err := exec.LookPath("dgm"); err == nil {
		if abs, err := filepath.EvalSymlinks(p); err == nil {
			return abs, nil
		}
		return p, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".local", "bin", "dgm")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("the dgm command isn't installed yet; agents need it to talk to Dogumentor (Setup installs it)")
}

func (s *SetupService) connectOptions(takePlan bool) (connect.Options, error) {
	exe, err := dgmCLI()
	if err != nil {
		return connect.Options{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return connect.Options{}, err
	}
	return connect.Options{Home: home, Exe: exe, DocsDir: s.dir, TakePlan: takePlan}, nil
}

// Agents lists every agent and how far it's connected.
func (s *SetupService) Agents() ([]connect.Status, error) {
	o, err := s.connectOptions(false)
	if err != nil {
		return nil, err
	}
	return connect.Statuses(o), nil
}

// PlanConnect previews connecting an agent (or disconnecting it), without
// writing anything.
func (s *SetupService) PlanConnect(agent string, remove, takePlan bool) (ConnectPlanView, error) {
	o, err := s.connectOptions(takePlan)
	if err != nil {
		return ConnectPlanView{}, err
	}
	var p *connect.Plan
	if remove {
		p, err = connect.PlanDisconnect(agent, o)
	} else {
		p, err = connect.PlanConnect(agent, o)
	}
	if err != nil {
		return ConnectPlanView{}, err
	}
	v := ConnectPlanView{Agent: p.Agent, Label: p.Label, Remove: p.Remove, Steps: p.Steps, Hints: p.Hints}
	for i := range v.Steps {
		v.Steps[i].Diff = plain(v.Steps[i].Diff)
	}
	if v.Hints == nil {
		v.Hints = []string{}
	}
	if p.Changes() {
		v.ID = s.plans.put(p)
	}
	return v, nil
}

// ApplyConnect carries out a previewed plan once.
func (s *SetupService) ApplyConnect(id string) ([]string, error) {
	p, err := s.plans.take(id)
	if err != nil {
		return nil, err
	}
	return connect.Apply(p)
}

// HelpTopics lists the guides.
func (s *SetupService) HelpTopics() []guide.Topic { return guide.Topics() }

// Help renders one guide.
func (s *SetupService) Help(name string) (HelpPage, error) {
	md, err := guide.Get(name)
	if err != nil {
		return HelpPage{}, err
	}
	html, err := render.ToHTML(md, "")
	if err != nil {
		return HelpPage{}, err
	}
	title := name
	for _, t := range guide.Topics() {
		if t.Name == name {
			title = t.Title
		}
	}
	return HelpPage{Name: name, Title: title, HTML: string(html)}, nil
}

// Locations are where Dogumentor keeps things, for the settings dialog.
type Locations struct {
	DocsDir      string `json:"docsDir"`
	EnvFile      string `json:"envFile"`
	EnvFileFound bool   `json:"envFileFound"`
	SettingsFile string `json:"settingsFile"`
}

func (s *SetupService) Locations() Locations {
	env := setup.ConfigEnvFile()
	_, err := os.Stat(env)
	return Locations{
		DocsDir:      s.dir,
		EnvFile:      env,
		EnvFileFound: err == nil,
		SettingsFile: filepath.Join(setup.ConfigDir(), "settings.json"),
	}
}

// Reveal shows one of the known locations in Finder: "docs" or "config".
func (s *SetupService) Reveal(which string) error {
	switch which {
	case "docs":
		return exec.Command("open", s.dir).Run()
	case "config":
		dir := setup.ConfigDir()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return exec.Command("open", dir).Run()
	}
	return errors.New("unknown location")
}

// ReportError appends an error from the app's page to app.log in the
// config folder, so a crash can be looked into afterwards.
func (s *SetupService) ReportError(text string) {
	path := filepath.Join(setup.ConfigDir(), "app.log")
	if info, err := os.Stat(path); err == nil && info.Size() > 512<<10 {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n\n", time.Now().Format(time.RFC3339), strings.TrimSpace(text))
}

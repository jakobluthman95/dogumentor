package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/jakobluthman95/dogumentor/internal/guide"
	"github.com/jakobluthman95/dogumentor/internal/mcpserve"
	"github.com/jakobluthman95/dogumentor/internal/render"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// SetupService backs the Setup page (the same checks as dgm doctor, and
// connecting agents through dgm mcp install) and the Help view.
type SetupService struct {
	dir   string
	plans *plans[*mcpserve.InstallPlan]
}

// HelpPage is one guide, rendered.
type HelpPage struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	HTML  string `json:"html"`
}

// ConnectPlanView is a previewed agent connection.
type ConnectPlanView struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Path    string   `json:"path"`
	Diff    string   `json:"diff"`
	Command []string `json:"command"`
	Snippet string   `json:"snippet"`
	Note    string   `json:"note"`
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
	return "", errors.New("the dgm command isn't installed; agents need it to talk to Dogumentor (see Help → Setup)")
}

// Agents lists the agents Dogumentor can connect to, and which already are.
func (s *SetupService) Agents() ([]mcpserve.ClientStatus, error) {
	exe, err := dgmCLI()
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return mcpserve.Statuses(exe, home), nil
}

// PlanConnect previews connecting an agent, without writing anything.
func (s *SetupService) PlanConnect(client string) (ConnectPlanView, error) {
	exe, err := dgmCLI()
	if err != nil {
		return ConnectPlanView{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ConnectPlanView{}, err
	}
	p, err := mcpserve.PlanInstall(client, exe, home, false)
	if err != nil {
		return ConnectPlanView{}, err
	}
	v := ConnectPlanView{
		Label:   p.Label,
		Kind:    p.Kind,
		Path:    p.Path,
		Diff:    plain(p.Diff),
		Command: p.Command,
		Snippet: p.Snippet,
		Note:    p.Note,
	}
	if p.Kind == mcpserve.PlanFile || p.Kind == mcpserve.PlanCommand {
		v.ID = s.plans.put(p)
	}
	return v, nil
}

// ApplyConnect carries out a previewed connection once.
func (s *SetupService) ApplyConnect(id string) (string, error) {
	p, err := s.plans.take(id)
	if err != nil {
		return "", err
	}
	return mcpserve.ApplyInstall(p)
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

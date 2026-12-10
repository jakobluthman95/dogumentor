package mcpserve

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/jsonedit"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// Plan kinds: what applying an install does.
const (
	PlanUpToDate = "up-to-date" // nothing to do
	PlanFile     = "file"       // write a config file (with a backup)
	PlanCommand  = "command"    // run the client's own CLI
	PlanManual   = "manual"     // Dogumentor can't do it; Snippet says how
)

// InstallPlan is what dgm mcp install would do, checked but not applied.
type InstallPlan struct {
	Client       string   `json:"client"`
	Label        string   `json:"label"`
	Kind         string   `json:"kind"`
	Path         string   `json:"path,omitempty"`
	Diff         string   `json:"diff,omitempty"`
	Command      []string `json:"command,omitempty"`
	Snippet      string   `json:"snippet,omitempty"`
	Note         string   `json:"note,omitempty"`
	old, new     []byte
	oldHash      string
	replace      bool
	removeLegacy bool
	remove       bool
}

// PlanInstall works out how to add Dogumentor to a client, without writing.
func PlanInstall(name, exe, home string, force bool) (*InstallPlan, error) {
	c, err := findClient(name)
	if err != nil {
		return nil, err
	}
	p := &InstallPlan{Client: c.name, Label: c.label, Snippet: Snippet(c, exe, home)}
	switch {
	case c.print != nil:
		p.Kind = PlanManual
		p.Note = "Dogumentor can't edit " + c.label + "'s config safely; add it by hand."
		return p, nil
	case c.kind == agents.MCPCommand:
		return planClaudeCode(p, exe, force)
	}
	p.Path = c.file(home)
	old, err := os.ReadFile(p.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if errors.Is(err, os.ErrNotExist) {
		old = nil
	}
	var updated []byte
	var changed bool
	if c.kind == agents.MCPTOML {
		updated, changed, err = appendCodex(old, exe)
	} else {
		updated, changed, err = setServer(old, c.section, c.entry(exe), force)
	}
	if err != nil {
		p.Kind = PlanManual
		p.Note = term.Tildify(p.Path) + ": " + err.Error()
		return p, nil
	}
	if !changed {
		p.Kind = PlanUpToDate
		p.Note = c.label + " already starts Dogumentor (" + term.Tildify(p.Path) + ")."
		return p, nil
	}
	diff, err := gitx.Diff("current", "new", filepath.Base(p.Path), old, updated)
	if err != nil {
		return nil, err
	}
	p.Kind, p.Diff, p.old, p.new, p.oldHash = PlanFile, diff, old, updated, docs.HashBytes(old)
	return p, nil
}

func appendCodex(old []byte, exe string) ([]byte, bool, error) {
	block := codexBlock(exe)
	if bytes.Contains(old, []byte(block)) {
		return old, false, nil
	}
	if bytes.Contains(old, []byte("[mcp_servers.dogumentor]")) {
		return nil, false, errors.New("it already has a different [mcp_servers.dogumentor]; replace it by hand")
	}
	if bytes.Contains(old, []byte("[mcp_servers.mdv]")) {
		return nil, false, errors.New("it still has mdv's [mcp_servers.mdv] (Dogumentor's old name); remove that block by hand, then run this again")
	}
	updated := append([]byte{}, old...)
	if len(updated) > 0 && !bytes.HasSuffix(updated, []byte("\n")) {
		updated = append(updated, '\n')
	}
	if len(updated) > 0 {
		updated = append(updated, '\n')
	}
	return append(updated, block...), true, nil
}

func planClaudeCode(p *InstallPlan, exe string, force bool) (*InstallPlan, error) {
	claude, err := exec.LookPath("claude")
	if err != nil {
		p.Kind = PlanManual
		p.Note = "The claude CLI isn't on PATH."
		return p, nil
	}
	p.removeLegacy = exec.Command(claude, "mcp", "get", legacyServerKey).Run() == nil
	if exec.Command(claude, "mcp", "get", ServerKey).Run() == nil {
		if !force && !p.removeLegacy {
			p.Kind = PlanUpToDate
			p.Note = "Claude Code already has the Dogumentor server (claude mcp get " + ServerKey + " shows it). Use --force to replace it."
			return p, nil
		}
		p.replace = force
	}
	p.Kind = PlanCommand
	p.Command = []string{claude, "mcp", "add", "--scope", "user", ServerKey, "--", exe, "mcp"}
	return p, nil
}

// ApplyInstall carries out a plan. A config file that changed since the plan
// is refused rather than overwritten.
func ApplyInstall(p *InstallPlan) (string, error) {
	switch p.Kind {
	case PlanUpToDate, PlanManual:
		return p.Note, nil
	case PlanCommand:
		if p.removeLegacy {
			_ = exec.Command(p.Command[0], "mcp", "remove", "--scope", "user", legacyServerKey).Run()
		}
		if p.replace {
			_ = exec.Command(p.Command[0], "mcp", "remove", "--scope", "user", ServerKey).Run()
		}
		out, err := exec.Command(p.Command[0], p.Command[1:]...).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("%s: %s", err, bytes.TrimSpace(out))
		}
		if p.remove {
			return "Removed Dogumentor from " + p.Label + ".", nil
		}
		return "Added Dogumentor to " + p.Label + ". Start a new session to load it.", nil
	}
	cur, err := os.ReadFile(p.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if docs.HashBytes(cur) != p.oldHash {
		return "", fmt.Errorf("%s changed since the preview; review the change again", term.Tildify(p.Path))
	}
	if err := os.MkdirAll(filepath.Dir(p.Path), 0o755); err != nil {
		return "", err
	}
	msg := "Added Dogumentor to " + p.Label + ". Restart it (or start a new session) to load it."
	if p.remove {
		msg = "Removed Dogumentor from " + p.Label + "."
	}
	if p.old != nil {
		if err := os.WriteFile(p.Path+".dogumentor-backup", p.old, 0o600); err != nil {
			return "", err
		}
		msg += " The previous file is in " + term.Tildify(p.Path+".dogumentor-backup") + "."
	}
	if err := os.WriteFile(p.Path, p.new, 0o644); err != nil {
		return "", err
	}
	return msg, nil
}

// Install is dgm mcp install: preview, confirm, apply.
func Install(c client, exe, home string, yes, force bool) error {
	p, err := PlanInstall(c.name, exe, home, force)
	if err != nil {
		return err
	}
	switch p.Kind {
	case PlanUpToDate:
		fmt.Println(p.Note)
		return nil
	case PlanManual:
		fmt.Printf("%s\n\n%s", p.Note, p.Snippet)
		return nil
	case PlanCommand:
		if p.removeLegacy {
			fmt.Println("Will run: claude mcp remove --scope user " + legacyServerKey + "   (mdv's old entry)")
		}
		if p.replace {
			fmt.Println("Will run: claude mcp remove --scope user " + ServerKey)
		}
		fmt.Printf("Will run: %s\n", shellJoin(p.Command))
		if err := term.Confirm("Go ahead?", yes); err != nil {
			return err
		}
	case PlanFile:
		fmt.Print(p.Diff)
		if err := term.Confirm(fmt.Sprintf("Write this to %s?", term.Tildify(p.Path)), yes); err != nil {
			return err
		}
	}
	msg, err := ApplyInstall(p)
	if err != nil {
		return err
	}
	fmt.Println(msg)
	return nil
}

// ClientStatus is a client as listed in the desktop app's Setup page.
type ClientStatus struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	Installed bool   `json:"installed"`
	Manual    bool   `json:"manual"`
}

// Statuses lists every client and whether it already starts this Dogumentor.
func Statuses(exe, home string) []ClientStatus {
	var out []ClientStatus
	for _, c := range allClients() {
		st := ClientStatus{Name: c.name, Label: c.label, Manual: c.print != nil}
		if !st.Manual {
			if p, err := PlanInstall(c.name, exe, home, false); err == nil {
				st.Installed = p.Kind == PlanUpToDate
				st.Manual = p.Kind == PlanManual
			}
		}
		out = append(out, st)
	}
	return out
}

func shellJoin(args []string) string {
	var b bytes.Buffer
	for i, a := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(a)
	}
	return b.String()
}

// PlanUninstall works out how to remove Dogumentor from a client's MCP
// config, without writing. Other servers are left as they are.
func PlanUninstall(name, home string) (*InstallPlan, error) {
	c, err := findClient(name)
	if err != nil {
		return nil, err
	}
	p := &InstallPlan{Client: c.name, Label: c.label, remove: true}
	switch c.kind {
	case agents.MCPManual:
		p.Kind, p.Note = PlanManual, "Remove the "+ServerKey+" server from "+c.label+"'s settings by hand."
		return p, nil
	case agents.MCPCommand:
		claude, err := exec.LookPath("claude")
		if err != nil || exec.Command(claude, "mcp", "get", ServerKey).Run() != nil {
			p.Kind, p.Note = PlanUpToDate, c.label+" doesn't start Dogumentor."
			return p, nil
		}
		p.Kind, p.Command = PlanCommand, []string{claude, "mcp", "remove", "--scope", "user", ServerKey}
		return p, nil
	}
	p.Path = c.file(home)
	old, err := os.ReadFile(p.Path)
	if errors.Is(err, os.ErrNotExist) {
		p.Kind, p.Note = PlanUpToDate, c.label+" doesn't start Dogumentor."
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	var updated []byte
	changed := false
	if c.kind == agents.MCPTOML {
		updated, changed = removeTOMLTable(old, "[mcp_servers."+ServerKey+"]")
	} else {
		top, perr := jsonedit.Parse(old)
		if perr != nil {
			p.Kind, p.Note = PlanManual, term.Tildify(p.Path)+" isn't plain JSON; remove the "+ServerKey+" server by hand."
			return p, nil
		}
		if servers, serr := jsonedit.Parse(top.Get(c.section)); serr == nil && servers.Remove(ServerKey) {
			top.Set(c.section, servers.Marshal())
			updated, err = jsonedit.Indent(top.Marshal())
			if err != nil {
				return nil, err
			}
			changed = true
		}
	}
	if !changed {
		p.Kind, p.Note = PlanUpToDate, c.label+" doesn't start Dogumentor."
		return p, nil
	}
	diff, err := gitx.Diff("current", "new", filepath.Base(p.Path), old, updated)
	if err != nil {
		return nil, err
	}
	p.Kind, p.Diff, p.old, p.new, p.oldHash = PlanFile, diff, old, updated, docs.HashBytes(old)
	p.Note = "Remove Dogumentor from " + term.Tildify(p.Path)
	return p, nil
}

func removeTOMLTable(old []byte, header string) ([]byte, bool) {
	lines := strings.Split(string(old), "\n")
	var out []string
	skipping, changed := false, false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == header {
			skipping, changed = true, true
			continue
		}
		if skipping && strings.HasPrefix(t, "[") {
			skipping = false
		}
		if !skipping {
			out = append(out, l)
		}
	}
	s := strings.Join(out, "\n")
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return []byte(s), changed
}

// Changes reports whether applying the plan would change anything.
func (p *InstallPlan) Changes() bool { return p.Kind == PlanFile || p.Kind == PlanCommand }

// NewContent is the file content a file plan would write.
func (p *InstallPlan) NewContent() []byte { return p.new }

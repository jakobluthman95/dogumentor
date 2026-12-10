package skill

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	skillfiles "github.com/jakobluthman95/dogumentor/skills"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/term"
	"github.com/jakobluthman95/dogumentor/internal/version"
)

var skillFS fs.FS = skillfiles.FS

func SetFS(f fs.FS) { skillFS = f }

const skillRoot = "dogumentor"

const skillUsage = `Usage:
  dgm skill print                 print the dogumentor agent skill bundled with this dgm
  dgm skill diff [--dir <dir>]    compare the installed skill with the bundled one (read-only)
  dgm skill install [--dir <dir>] [--agent <id>]
                                  install the bundled skill

  --dir <dir>    the skill folder (default ~/.agents/skills/dogumentor, which most agents read)
  --agent <id>   also make it available to an agent that reads its own skills
                 folder, as a link to the shared copy (dgm connect lists the agents)
  --force      replace a skill that was changed after Dogumentor installed it
  --yes        skip the confirmation prompt

After upgrading Dogumentor, install updates a skill it installed earlier. It never
overwrites a skill that was changed since (or that Dogumentor didn't install) unless
--force is given; run dgm skill diff first to see what would change.`

type skillFile struct {
	name string
	data []byte
}

func bundledSkill() ([]skillFile, error) {
	var files []skillFile
	err := fs.WalkDir(skillFS, skillRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(skillFS, p)
		if err != nil {
			return err
		}
		files = append(files, skillFile{strings.TrimPrefix(p, skillRoot+"/"), b})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	return files, err
}

// DefaultDir is the shared skills folder most agents read.
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return agents.SharedSkillDir(home)
}

type State int

const (
	Missing State = iota
	Matches
	Outdated
	Customised
)

const skillMarkerFile = ".dogumentor-skill.json"

type skillMarker struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}

func readSkillMarker(dir string) (skillMarker, bool) {
	var m skillMarker
	b, err := os.ReadFile(filepath.Join(dir, skillMarkerFile))
	if err != nil || json.Unmarshal(b, &m) != nil || len(m.Files) == 0 {
		return m, false
	}
	return m, true
}

func Status(dir string) (State, []string, error) {
	files, err := bundledSkill()
	if err != nil {
		return 0, nil, err
	}
	if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); errors.Is(err, os.ErrNotExist) {
		return Missing, nil, nil
	}
	var differing []string
	for _, f := range files {
		installed, err := os.ReadFile(filepath.Join(dir, f.name))
		if err != nil || !bytes.Equal(installed, f.data) {
			differing = append(differing, f.name)
		}
	}
	if len(differing) == 0 {
		return Matches, nil, nil
	}
	marker, ok := readSkillMarker(dir)
	if !ok {
		return Customised, differing, nil
	}
	for name, sha := range marker.Files {
		installed, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || docs.HashBytes(installed) != sha {
			return Customised, differing, nil
		}
	}
	return Outdated, differing, nil
}

func Run(args []string) error {
	if len(args) == 0 {
		fmt.Println(skillUsage)
		return nil
	}
	switch args[0] {
	case "print":
		files, err := bundledSkill()
		if err != nil {
			return err
		}
		for _, f := range files {
			if f.name == "SKILL.md" {
				fmt.Print(string(f.data))
			}
		}
		return nil
	case "diff":
		return skillDiffCmd(args[1:])
	case "install":
		return skillInstallCmd(args[1:])
	case "-h", "--help", "help":
		fmt.Println(skillUsage)
		return nil
	}
	return fmt.Errorf("unknown skill command %q (see dgm skill --help)", args[0])
}

func skillDirFlag(fs *flag.FlagSet) *string {
	return fs.String("dir", DefaultDir(), "skill folder")
}

func skillDiffCmd(args []string) error {
	fs := flag.NewFlagSet("skill diff", flag.ContinueOnError)
	dir := skillDirFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	out, state, err := skillDiff(*dir)
	if err != nil {
		return err
	}
	switch state {
	case Missing:
		fmt.Printf("No skill installed in %s (dgm skill install)\n", term.Tildify(*dir))
	case Matches:
		fmt.Printf("%s matches the skill bundled with dgm %s\n", term.Tildify(*dir), version.Get())
	case Outdated:
		fmt.Print(out)
		fmt.Printf("The installed skill is from an older dgm and unchanged since; dgm skill install updates it.\n")
	default:
		fmt.Print(out)
		fmt.Printf("The installed skill was changed after Dogumentor installed it (or not installed by Dogumentor); dgm skill install --force replaces it.\n")
	}
	return nil
}

func skillDiff(dir string) (string, State, error) {
	state, differing, err := Status(dir)
	if err != nil || (state != Outdated && state != Customised) {
		return "", state, err
	}
	files, err := bundledSkill()
	if err != nil {
		return "", state, err
	}
	var b strings.Builder
	for _, f := range files {
		if !slices.Contains(differing, f.name) {
			continue
		}
		installed, _ := os.ReadFile(filepath.Join(dir, f.name))
		d, err := gitx.Diff("installed", "bundled", f.name, installed, f.data)
		if err != nil {
			return "", state, err
		}
		b.WriteString(d)
	}
	return b.String(), state, nil
}

func skillInstallCmd(args []string) error {
	fs := flag.NewFlagSet("skill install", flag.ContinueOnError)
	dir := skillDirFlag(fs)
	force := fs.Bool("force", false, "install over a skill that differs")
	yes := fs.Bool("yes", false, "skip the confirmation prompt")
	agent := fs.String("agent", "", "also make the skill available to this agent")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *agent != "" {
		a, ok := agents.Find(*agent)
		if !ok {
			return fmt.Errorf("unknown agent %q (one of: %s)", *agent, strings.Join(agents.IDs(), ", "))
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		return installForAgent(home, a, *yes, *force)
	}
	state, differing, err := Status(*dir)
	if err != nil {
		return err
	}
	question := fmt.Sprintf("Install the dogumentor skill (dgm %s) into %s?", version.Get(), term.Tildify(*dir))
	switch state {
	case Matches:
		if _, ok := readSkillMarker(*dir); !ok {
			if err := writeSkillMarker(*dir); err != nil {
				return err
			}
		}
		fmt.Printf("Already installed: %s matches dgm %s\n", term.Tildify(*dir), version.Get())
		return tidyLegacySkill(*dir, *yes)
	case Customised:
		if !*force {
			return fmt.Errorf("%s has a skill that was changed after Dogumentor installed it, or that Dogumentor didn't install (%s differs); run dgm skill diff to see how, and pass --force to replace it", term.Tildify(*dir), strings.Join(differing, ", "))
		}
		out, _, err := skillDiff(*dir)
		if err != nil {
			return err
		}
		fmt.Print(out)
		question = fmt.Sprintf("Replace the customised skill in %s with the one from dgm %s?", term.Tildify(*dir), version.Get())
	case Outdated:
		marker, _ := readSkillMarker(*dir)
		question = fmt.Sprintf("Update the dogumentor skill in %s from dgm %s to %s (%s)?", term.Tildify(*dir), marker.Version, version.Get(), strings.Join(differing, ", "))
	}
	if err := term.Confirm(question, *yes); err != nil {
		return err
	}
	if err := installSkill(*dir); err != nil {
		return err
	}
	return tidyLegacySkill(*dir, *yes)
}

// LegacyDir is where mdv, Dogumentor's old name, left its skill (mdv-docs,
// next to dir), or "" when there's none. A link whose target is gone counts.
func LegacyDir(dir string) string {
	old := filepath.Join(filepath.Dir(dir), "mdv-docs")
	info, err := os.Lstat(old)
	if err != nil {
		return ""
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if _, err := os.Stat(old); err != nil {
			return old
		}
	}
	if _, err := os.Stat(filepath.Join(old, "SKILL.md")); err != nil {
		return ""
	}
	return old
}

func danglingLink(p string) bool {
	info, err := os.Lstat(p)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return false
	}
	_, err = os.Stat(p)
	return err != nil
}

// legacyUnchanged reports whether mdv installed the old skill and nobody
// changed it since.
func legacyUnchanged(old string) bool {
	var m skillMarker
	b, err := os.ReadFile(filepath.Join(old, ".mdv-skill.json"))
	if err != nil || json.Unmarshal(b, &m) != nil || len(m.Files) == 0 {
		return false
	}
	for name, sha := range m.Files {
		installed, err := os.ReadFile(filepath.Join(old, name))
		if err != nil || docs.HashBytes(installed) != sha {
			return false
		}
	}
	return true
}

// tidyLegacySkill removes mdv's old skill when it is unchanged, so agents
// don't see two skills. A changed one is left alone.
func tidyLegacySkill(dir string, yes bool) error {
	old := LegacyDir(dir)
	if old == "" {
		return nil
	}
	if !danglingLink(old) && !legacyUnchanged(old) {
		fmt.Printf("mdv's old skill in %s was changed after it was installed, so it was left in place.\n"+
			"Agents now see two skills: move your changes into %s, then delete the old folder.\n", term.Tildify(old), term.Tildify(dir))
		return nil
	}
	question := fmt.Sprintf("Remove mdv's old skill in %s? Dogumentor's skill replaces it.", term.Tildify(old))
	if danglingLink(old) {
		question = fmt.Sprintf("Remove %s? It links to mdv's old skill, which no longer exists.", term.Tildify(old))
	}
	if err := term.Confirm(question, yes); err != nil {
		fmt.Println("Left", term.Tildify(old), "in place.")
		return nil
	}
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	fmt.Println("Removed", term.Tildify(old))
	return nil
}

func writeSkillMarker(dir string) error {
	files, err := bundledSkill()
	if err != nil {
		return err
	}
	m := skillMarker{Version: version.Get(), Files: map[string]string{}}
	for _, f := range files {
		m.Files[f.name] = docs.HashBytes(f.data)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, skillMarkerFile), append(b, '\n'), 0o644)
}

func installSkill(dir string) error {
	if err := writeSkill(dir); err != nil {
		return err
	}
	fmt.Println("Installed the dogumentor skill in", term.Tildify(dir))
	return nil
}

func writeSkill(dir string) error {
	files, err := bundledSkill()
	if err != nil {
		return err
	}
	for _, f := range files {
		p := filepath.Join(dir, f.name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, f.data, 0o644); err != nil {
			return err
		}
	}
	return writeSkillMarker(dir)
}

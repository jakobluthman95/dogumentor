package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/connect"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/settings"
	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/jakobluthman95/dogumentor/internal/term"
	"github.com/jakobluthman95/dogumentor/internal/version"
)

// CLIState is how the dgm command stands on this Mac.
type CLIState struct {
	// Path is the dgm agents are given ("" when there's none).
	Path    string `json:"path"`
	Version string `json:"version"`
	// Bundled is the dgm inside the app, if this build has one.
	Bundled        string `json:"bundled"`
	BundledVersion string `json:"bundledVersion"`
	// Managed: Path is the copy the app installs (~/.local/bin/dgm).
	Managed     bool   `json:"managed"`
	CanInstall  bool   `json:"canInstall"`
	NeedsUpdate bool   `json:"needsUpdate"`
	OnPath      bool   `json:"onPath"`
	PathFile    string `json:"pathFile"`
}

func managedCLI() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin", "dgm")
}

// bundledCLI is the dgm shipped inside Dogumentor.app, or "".
func bundledCLI() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	p := filepath.Join(filepath.Dir(exe), "..", "Resources", "bin", "dgm")
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return filepath.Clean(p)
	}
	return ""
}

func cliVersion(path string) string {
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "dgm ")
}

func onPath(dir string) bool {
	for _, p := range filepath.SplitList(loginPath()) {
		if filepath.Clean(p) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

// loginPath is PATH as a new terminal sets it; apps started from Finder
// don't have the shell's.
func loginPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	out, err := exec.Command(shell, "-l", "-c", "printf %s \"$PATH\"").Output()
	if err != nil {
		return os.Getenv("PATH")
	}
	return string(out)
}

func profileFile() string {
	home, _ := os.UserHomeDir()
	if strings.HasSuffix(os.Getenv("SHELL"), "bash") {
		return filepath.Join(home, ".bash_profile")
	}
	return filepath.Join(home, ".zprofile")
}

const pathLine = `export PATH="$HOME/.local/bin:$PATH"`

// CLI reports the dgm command agents use and whether the app should
// install or update it.
func (s *SetupService) CLI() CLIState {
	st := CLIState{Bundled: bundledCLI(), PathFile: term.Tildify(profileFile())}
	if st.Bundled != "" {
		st.BundledVersion = cliVersion(st.Bundled)
	}
	if p, err := dgmCLI(); err == nil {
		st.Path, st.Version = p, cliVersion(p)
		st.Managed = p == managedCLI()
	}
	st.CanInstall = st.Bundled != "" && (st.Path == "" || st.Managed)
	st.NeedsUpdate = st.CanInstall && st.Path != "" && version.Compare(st.Version, st.BundledVersion) < 0
	st.OnPath = onPath(filepath.Dir(managedCLI()))
	if st.Path != "" && !st.Managed {
		st.OnPath = true
	}
	return st
}

// InstallCLI copies the app's dgm to ~/.local/bin/dgm (no admin password)
// and clears the download quarantine on that copy.
func (s *SetupService) InstallCLI() (string, error) {
	src := bundledCLI()
	if src == "" {
		return "", errors.New("this build of the app doesn't include the dgm command; install it with install.sh (see Help → Setup)")
	}
	dst := managedCLI()
	if p, err := dgmCLI(); err == nil && p != dst {
		return "", fmt.Errorf("dgm is already installed at %s; Dogumentor uses that one", term.Tildify(p))
	}
	if err := copyCLI(src, dst); err != nil {
		return "", err
	}
	return "Installed dgm " + cliVersion(dst) + " in " + term.Tildify(dst) + ".", nil
}

func copyCLI(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".new"
	if err := os.WriteFile(tmp, b, 0o755); err != nil {
		return err
	}
	_ = exec.Command("xattr", "-d", "com.apple.quarantine", tmp).Run()
	return os.Rename(tmp, dst)
}

// PathPlan is the line that puts ~/.local/bin on PATH for new terminals.
type PathPlan struct {
	File string `json:"file"`
	Diff string `json:"diff"`
}

// PlanPath previews adding ~/.local/bin to PATH in the shell profile.
func (s *SetupService) PlanPath() (PathPlan, error) {
	path := profileFile()
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return PathPlan{}, err
	}
	if strings.Contains(string(old), pathLine) {
		return PathPlan{File: term.Tildify(path)}, nil
	}
	updated := appendLine(old)
	diff, err := gitx.Diff("current", "new", filepath.Base(path), old, updated)
	if err != nil {
		return PathPlan{}, err
	}
	return PathPlan{File: term.Tildify(path), Diff: plain(diff)}, nil
}

func appendLine(old []byte) []byte {
	out := append([]byte{}, old...)
	if len(out) > 0 && !strings.HasSuffix(string(out), "\n") {
		out = append(out, '\n')
	}
	return append(out, []byte("\n# Added by Dogumentor: commands in ~/.local/bin, such as dgm\n"+pathLine+"\n")...)
}

// AddPath adds the PATH line to the shell profile, once.
func (s *SetupService) AddPath() (string, error) {
	path := profileFile()
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if strings.Contains(string(old), pathLine) {
		return "Already there.", nil
	}
	if old != nil {
		if err := os.WriteFile(path+".dogumentor-backup", old, 0o600); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(path, appendLine(old), 0o644); err != nil {
		return "", err
	}
	return "Added it to " + term.Tildify(path) + ". New terminal windows find dgm.", nil
}

// DocsFolder is the docs folder now, and whether it was chosen or is the
// default.
type DocsFolder struct {
	Path      string `json:"path"`
	Default   string `json:"default"`
	Suggested string `json:"suggested"`
	Docs      int    `json:"docs"`
}

func (s *SetupService) DocsFolder() DocsFolder {
	home, _ := os.UserHomeDir()
	def := filepath.Join(home, "dev", "md")
	sug := def
	if _, err := os.Stat(filepath.Join(home, "dev")); err != nil {
		sug = filepath.Join(home, "Documents", "Dogumentor")
	}
	return DocsFolder{Path: s.dir, Default: def, Suggested: sug, Docs: len(docs.MarkdownFiles(s.dir))}
}

// PickDocsFolder asks for a folder for the docs.
func (s *SetupService) PickDocsFolder() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("no app")
	}
	return app.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).
		SetTitle("Choose the folder for your docs").PromptForSingleSelection()
}

// SetDocsFolder records a new docs folder and restarts the app with it.
func (s *SetupService) SetDocsFolder(path string) error {
	abs, err := docs.ExpandPath(path)
	if err != nil {
		return err
	}
	if abs == s.dir {
		return nil
	}
	if err := setup.EnsureDocsDir(abs); err != nil {
		return err
	}
	value := abs
	if home, _ := os.UserHomeDir(); abs == filepath.Join(home, "dev", "md") {
		value = ""
	}
	if err := setup.SetDocsDirSetting(value); err != nil {
		return err
	}
	return relaunch()
}

func relaunch() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bundle := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", ".."))
	if strings.HasSuffix(bundle, ".app") {
		if err := exec.Command("open", "-n", bundle).Start(); err != nil {
			return err
		}
	} else if err := exec.Command(exe).Start(); err != nil {
		return err
	}
	if app := application.Get(); app != nil {
		app.Quit()
	}
	return nil
}

// NeedsSetup reports whether to show the first-run setup: it hasn't been
// finished, and no agent is connected yet.
func (s *SetupService) NeedsSetup() bool {
	st, err := settings.Load()
	if err != nil || st.SetupDone {
		return false
	}
	if exe, err := dgmCLI(); err == nil {
		home, _ := os.UserHomeDir()
		for _, a := range connect.Statuses(connect.Options{Home: home, Exe: exe, DocsDir: s.dir}) {
			if a.Connected {
				_ = s.FinishSetup()
				return false
			}
		}
	}
	return true
}

// FinishSetup marks the first-run setup as done (or skipped).
func (s *SetupService) FinishSetup() error {
	_, err := settings.Update(func(st *settings.Settings) { st.SetupDone = true })
	return err
}

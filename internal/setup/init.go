package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/ghcli"
	"github.com/jakobluthman95/dogumentor/internal/notion"
	"github.com/jakobluthman95/dogumentor/internal/share"
	"github.com/jakobluthman95/dogumentor/internal/term"
	xterm "golang.org/x/term"
)

var envTemplate string

func SetEnvTemplate(t string) { envTemplate = t }

// initKeys are the settings dgm init asks about, in order.
var initKeys = []string{"DGM_DIR", "NOTION_API_TOKEN", "GITHUB_TOKEN"}

func Init(args []string) error {
	path := ConfigEnvFile()
	if len(args) == 1 && (args[0] == "--edit" || args[0] == "-e") {
		return initEdit(path)
	}
	if len(args) > 0 {
		if args[0] == "-h" || args[0] == "--help" {
			fmt.Println(initUsage)
			return nil
		}
		return fmt.Errorf("unknown argument %q (see dgm init --help)", args[0])
	}
	if !xterm.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("dgm init asks questions and needs a terminal; use dgm init --edit, or copy .env.example by hand")
	}

	current, order, err := parseEnvFile(path)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if current == nil {
		current = map[string]string{}
	}
	// Values in the environment that differ from the file come from the shell
	// and take priority over whatever is written here.
	fromShell := map[string]bool{}
	for _, key := range initKeys {
		if v, ok := os.LookupEnv(key); ok && v != current[key] {
			fromShell[key] = true
		}
	}

	fmt.Println("Dogumentor works fully without Notion or GitHub. Connecting them is optional and")
	fmt.Println("only lets you push or share single docs later. Nothing is uploaded now.")
	fmt.Println()
	if exists {
		fmt.Printf("Updating %s. Press enter to keep a value.\n\n", term.Tildify(path))
	} else {
		fmt.Printf("Creating %s. Every question can be skipped.\n\n", term.Tildify(path))
	}
	values := map[string]string{}
	for k, v := range current {
		values[k] = v
	}

	// Docs folder
	def := current["DGM_DIR"]
	if def == "" {
		def = "~/dev/md"
	}
	fmt.Printf("Docs folder [%s]: ", def)
	if dir := readLine(); dir != "" {
		values["DGM_DIR"] = dir
	} else if current["DGM_DIR"] != "" {
		values["DGM_DIR"] = current["DGM_DIR"]
	}
	if fromShell["DGM_DIR"] {
		fmt.Println(term.DimStyle.Render("  note: DGM_DIR is also set in your shell, which takes priority over the file"))
	}

	askPublishing(values, current, fromShell, publishing{
		name:     "Notion",
		question: "Connect Notion, so you can push docs to it later with dgm notion? (optional)",
		key:      "NOTION_API_TOKEN",
		intro:    "Notion: paste an integration token (https://www.notion.so/profile/integrations)",
		cli:      "ntn",
		check:    notion.CheckAccess,
	})
	askPublishing(values, current, fromShell, publishing{
		name:     "GitHub",
		question: "Connect GitHub, so you can share docs by secret link later with dgm share? (optional)",
		key:      "GITHUB_TOKEN",
		intro:    "GitHub: paste a token with gist read/write access (https://github.com/settings/personal-access-tokens)",
		cli:      "gh",
		check:    share.CheckAccess,
	})
	ghNotice()

	if exists && sameValues(current, values) {
		fmt.Println("\nNothing changed.")
		return nil
	}
	fmt.Printf("\nWrite %s? [Y/n] ", term.Tildify(path))
	if a := strings.ToLower(readLine()); a != "" && a != "y" && a != "yes" {
		return errors.New("cancelled, nothing was written")
	}
	if err := writeEnvFile(path, values, order, exists); err != nil {
		return err
	}
	fmt.Printf("Wrote %s (only readable by you).\n", term.Tildify(path))
	if dir, err := docs.ExpandPath(values["DGM_DIR"]); err == nil && values["DGM_DIR"] != "" {
		_ = EnsureDocsDir(dir)
	}
	fmt.Println(term.DimStyle.Render(`
Next:
  dgm connect         list your agents; dgm connect <agent> sets one up
  dgm doctor          check everything`))
	return nil
}

const initUsage = `Usage:
  dgm init          set up ~/.config/dogumentor/.env interactively (docs folder,
                    Notion token, GitHub token); tokens are checked right away
  dgm init --edit   open the settings file in $EDITOR (created from the
                    built-in template if it doesn't exist)

Dogumentor works fully without Notion or GitHub. Connecting them is optional: init
asks whether to connect each one, and only then how (a token, or the ntn / gh
CLI). Connecting uploads nothing; you push or share single docs later, and
every push or share asks first.
Running it again shows the current values and lets you change them.`

type publishing struct {
	name, question, key, intro, cli string
	check                           func() (term.Access, string)
}

func askYesNo(question string) bool {
	fmt.Printf("%s [y/N] ", question)
	a := strings.ToLower(readLine())
	return a == "y" || a == "yes"
}

// ghNotice says that some features need the GitHub CLI itself, whatever
// token dgm share uses, and how gh stands now.
func ghNotice() {
	fmt.Println()
	fmt.Println("GitHub CLI: " + ghcli.Features + " in the desktop app work only through the gh CLI; a token isn't enough.")
	st := ghcli.Check(context.Background())
	switch st.State {
	case ghcli.Ready:
		fmt.Println(term.DimStyle.Render("  ✓ gh is " + st.Detail))
	case ghcli.Missing:
		fmt.Println(term.DimStyle.Render("  · gh isn't installed. To turn these on: brew install gh, then gh auth login"))
	case ghcli.LoggedOut:
		fmt.Println(term.DimStyle.Render("  · gh is installed but not logged in. To turn these on: gh auth login"))
	default:
		fmt.Println(term.DimStyle.Render("  · couldn't check gh: " + st.Detail))
	}
}

func askPublishing(values, current map[string]string, fromShell map[string]bool, p publishing) {
	if current[p.key] != "" || fromShell[p.key] {
		askToken(values, current, fromShell, p.key, p.intro, "use the "+p.cli+" CLI instead", p.check)
		return
	}
	fmt.Println()
	if state, detail := p.check(); state == term.AccessOK {
		fmt.Printf("%s is already set up: %s.\n", p.name, detail)
		if askYesNo("Use an API token instead?") {
			askToken(values, current, fromShell, p.key, p.intro, "keep using the "+p.cli+" CLI", p.check)
		}
		return
	}
	if !askYesNo(p.question) {
		delete(values, p.key)
		fmt.Println(term.DimStyle.Render("  · " + p.name + " skipped. Run dgm init again any time to set it up."))
		return
	}
	askToken(values, current, fromShell, p.key, p.intro, "use the "+p.cli+" CLI instead", p.check)
}

// askToken asks for one token, hidden, and checks it right away.
func askToken(values, current map[string]string, fromShell map[string]bool, key, intro, fallback string, check func() (term.Access, string)) {
	fmt.Println("\n" + intro)
	for {
		if cur := current[key]; cur != "" {
			fmt.Printf("  %s [keep %s] (enter = keep, - = remove): ", key, maskToken(cur))
		} else {
			fmt.Printf("  %s (enter = %s): ", key, fallback)
		}
		b, err := xterm.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			fmt.Println("  could not read input:", err)
			return
		}
		input := strings.TrimSpace(string(b))
		switch {
		case input == "" && current[key] != "":
			values[key] = current[key]
		case input == "" || input == "-":
			delete(values, key)
		default:
			values[key] = input
		}

		// Check with exactly what will be written.
		if v, ok := values[key]; ok {
			os.Setenv(key, v)
		} else {
			os.Unsetenv(key)
		}
		state, detail := check()
		switch state {
		case term.AccessOK:
			fmt.Println("  ✓ " + detail)
		case term.NotSetUp:
			fmt.Println("  · " + detail)
		default:
			fmt.Println("  ✗ " + detail)
		}
		if fromShell[key] {
			fmt.Println(term.DimStyle.Render("  note: " + key + " is also set in your shell, which takes priority over the file"))
		}
		if state != term.AccessBroken || values[key] == "" {
			return
		}
		fmt.Print("  Try another token? n keeps this one anyway [Y/n] ")
		if a := strings.ToLower(readLine()); a == "n" || a == "no" {
			return
		}
	}
}

func readLine() string {
	s, _ := term.Stdin.ReadString('\n')
	return strings.TrimSpace(s)
}

// maskToken shows a token's prefix and last four characters.
func maskToken(t string) string {
	if len(t) <= 8 {
		return "••••"
	}
	prefix := ""
	if i := strings.Index(t, "_"); i > 0 && i < 12 {
		prefix = t[:i+1]
	}
	return prefix + "…" + t[len(t)-4:]
}

func sameValues(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// writeEnvFile renders the built-in template with the values filled in.
// Settings Dogumentor doesn't know are kept at the end. An existing file is backed
// up to <file>.bak first, since its comments are replaced by the template's.
func writeEnvFile(path string, values map[string]string, order []string, exists bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if exists {
		old, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(path+".bak", old, 0o600); err != nil {
			return err
		}
		fmt.Printf("Backed up the old file to %s.\n", term.Tildify(path+".bak"))
	}
	content := renderEnv(values, order)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

var templateSetting = regexp.MustCompile(`(?m)^# ([A-Z_]+)=.*$`)

func renderEnv(values map[string]string, order []string) string {
	known := map[string]bool{}
	out := templateSetting.ReplaceAllStringFunc(envTemplate, func(line string) string {
		key := templateSetting.FindStringSubmatch(line)[1]
		known[key] = true
		if v, ok := values[key]; ok && v != "" {
			return key + "=" + quoteEnv(v)
		}
		return line
	})
	out = "# Written by dgm init on " + time.Now().Format("2006-01-02") + ".\n" + out
	var extra []string
	for _, key := range order {
		if !known[key] {
			if v, ok := values[key]; ok {
				extra = append(extra, key+"="+quoteEnv(v))
			}
		}
	}
	if len(extra) > 0 {
		out = strings.TrimRight(out, "\n") + "\n\n# --- Other settings (kept from the previous file) ---\n" + strings.Join(extra, "\n") + "\n"
	}
	return out
}

func quoteEnv(v string) string {
	switch {
	case !strings.ContainsAny(v, " #\"'\t"):
		return v
	case strings.Contains(v, `"`):
		return "'" + v + "'"
	}
	return `"` + v + `"`
}

// initEdit opens the settings file in the user's editor, creating it from
// the template first if needed.
func initEdit(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(envTemplate), 0o600); err != nil {
			return err
		}
		fmt.Printf("Created %s from the built-in template.\n", term.Tildify(path))
	}
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	cmd := exec.Command(parts[0], append(parts[1:], path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

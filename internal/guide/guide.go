// Package guide serves Dogumentor's user guides (docs/guide/*.md, embedded in the
// binary) to dgm help and the desktop app.
package guide

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"

	guidefiles "github.com/jakobluthman95/dogumentor/docs/guide"
	"github.com/jakobluthman95/dogumentor/internal/render"
)

var guideFS fs.FS = guidefiles.FS

// Order is the order topics are listed in, with a one-line description.
var Order = []struct{ Name, Summary string }{
	{"setup", "Installing, dgm init, checking and updating"},
	{"agents", "Connecting agents, what each gets, the skill, the MCP server and safety"},
	{"docs", "Viewing, the agent index, dgm find, templates, signals and impact"},
	{"notion", "Publishing to Notion, databases, connecting Notion"},
	{"sharing", "Secret links, connecting GitHub"},
	{"app", "Reading, publishing and reviewing in the desktop app"},
	{"configuration", "Settings, and the files Dogumentor keeps in the docs folder"},
	{"troubleshooting", "Common errors and fixes"},
}

type Topic struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

var emojiPrefix = regexp.MustCompile(`^[^\p{L}\p{N}]+`)

// Topics lists the guides with their title and first sentence.
func Topics() []Topic {
	var out []Topic
	for _, o := range Order {
		b, err := Get(o.Name)
		if err != nil {
			continue
		}
		t := describe(o.Name, string(b))
		t.Summary = o.Summary
		out = append(out, t)
	}
	return out
}

func describe(name, md string) Topic {
	t := Topic{Name: name, Title: name}
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "# ") {
			t.Title = strings.TrimSpace(emojiPrefix.ReplaceAllString(strings.TrimPrefix(line, "# "), ""))
			break
		}
	}
	return t
}

// Get returns one guide's Markdown.
func Get(name string) ([]byte, error) {
	name = strings.TrimSuffix(strings.ToLower(name), ".md")
	if strings.ContainsAny(name, `/\.`) {
		return nil, fmt.Errorf("no guide %q", name)
	}
	b, err := fs.ReadFile(guideFS, name+".md")
	if err != nil {
		return nil, fmt.Errorf("no guide %q (dgm help lists them)", name)
	}
	return b, nil
}

// Run is dgm help [topic].
func Run(args []string) error {
	if len(args) == 0 {
		fmt.Println("Guides (dgm help <topic>):")
		fmt.Println()
		for _, t := range Topics() {
			fmt.Printf("  %-16s %s\n", t.Name, t.Summary)
		}
		fmt.Println("\ndgm --help lists every command. The desktop app shows the same guides under Help.")
		return nil
	}
	b, err := Get(args[0])
	if err != nil {
		return err
	}
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		_, err := os.Stdout.Write(b)
		return err
	}
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		width = 100
	}
	style := "light"
	if lipgloss.HasDarkBackground() {
		style = "dark"
	}
	out, err := render.ForTerminal(linksAsTopics(string(b)), style, min(width-2, 110))
	if err != nil {
		return err
	}
	fmt.Print(out)
	return nil
}

var guideLink = regexp.MustCompile(`\[([^\]]+)\]\(([a-z-]+)\.md(#[^)]*)?\)`)

// linksAsTopics turns links between guides into "dgm help <topic>" hints,
// since relative links mean nothing in a terminal.
func linksAsTopics(md string) string {
	return guideLink.ReplaceAllString(md, "$1 (`dgm help $2`)")
}

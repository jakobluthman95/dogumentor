package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jakobluthman95/dogumentor/internal/board"
	"github.com/jakobluthman95/dogumentor/internal/check"
	"github.com/jakobluthman95/dogumentor/internal/connect"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/guide"
	"github.com/jakobluthman95/dogumentor/internal/mcpserve"
	"github.com/jakobluthman95/dogumentor/internal/notion"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/safeguard"
	"github.com/jakobluthman95/dogumentor/internal/search"
	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/jakobluthman95/dogumentor/internal/share"
	"github.com/jakobluthman95/dogumentor/internal/skill"
	ver "github.com/jakobluthman95/dogumentor/internal/version"
	"github.com/jakobluthman95/dogumentor/internal/viewer"
)

// version is set at build time by GoReleaser and make install
// (-ldflags "-X main.version=..."). go install builds fall back to the module
// version Go records in the binary.
var version = ""

const usage = `Dogumentor — docs for you and your coding agent

Usage:
  dgm              browse .md files in the docs folder (%s)
  dgm <file.md>    open a single file (relative or absolute path, ~ supported)
  dgm --dir        print the docs folder path
  dgm new ...      start a doc from a template (see dgm new --help)
  dgm check ...    check docs against the agent-index and template rules
  dgm find ...     find docs by agent index and text (see dgm find --help)
  dgm signals ...  look for signs that a doc's work regressed (see dgm signals --help)
  dgm impact ...   list the docs that build on a doc (see dgm impact --help)
  dgm notion ...   sync docs to Notion (API token or ntn CLI; see dgm notion --help)
  dgm share ...    share a doc by secret link (GitHub gist; see dgm share --help)
  dgm review ...   review docs and plans in the desktop app (see dgm review --help)
  dgm board ...    whiteboards (Excalidraw) in the docs folder (see dgm board --help)
  dgm connect ...  set up an agent: skill, MCP server and hooks (see dgm connect --help)
  dgm mcp ...      MCP server for agents: reviews and doc search (see dgm mcp --help)
  dgm docs own <file>  let agents update an existing doc through MCP (update_doc)
  dgm skill ...    print, diff or install the dogumentor agent skill (see dgm skill --help)
  dgm init         set up tokens and the docs folder (~/.config/dogumentor/.env)
  dgm doctor       check the setup (docs folder, Notion and GitHub access)
  dgm help [topic] guides: setup, agents, notion, sharing, app, troubleshooting, …
  dgm --version    print the version
  dgm -h, --help   show this help

Set DGM_DIR to use a different docs folder. Settings (DGM_DIR, NOTION_API_TOKEN,
GITHUB_TOKEN) can also go in ~/.config/dogumentor/.env, or in any file named by
DGM_ENV_FILE; see .env.example.

Keys:
  ↑/↓ j/k, mouse wheel   scroll / move
  PgUp/PgDn, space, b    page
  u/d                    half page
  g/G                    top / bottom
  /                      filter (list)
  enter                  open file
  r                      reload file
  esc, backspace         back to list
  q, ctrl+c              quit
`

func main() {
	ver.Set(version)
	setup.SetEnvTemplate(envTemplate)

	for _, note := range setup.MigrateConfig() {
		fmt.Fprintln(os.Stderr, "dgm:", note)
	}
	if err := setup.LoadEnvFile(setup.ConfigEnvFile()); err != nil {
		if setup.EnvFileExplicit() {
			fail(fmt.Errorf("DGM_ENV_FILE: %w", err))
		}
		fail(fmt.Errorf("reading %s: %w", setup.ConfigEnvFile(), err))
	}
	dir, err := docs.Dir()
	if err != nil {
		fail(err)
	}
	for _, note := range setup.MigrateDocsDir(dir) {
		fmt.Fprintln(os.Stderr, "dgm:", note)
	}

	args := os.Args[1:]
	if len(args) > 0 && args[0] == "notion" {
		if err := notion.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "init" {
		if err := setup.Init(args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "doctor" {
		if err := setup.Doctor(dir); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "new" {
		if err := setup.New(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "check" {
		if err := check.Run(dir, args[1:]); err != nil {
			if errors.Is(err, check.ErrFailed) {
				os.Exit(1)
			}
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "find" {
		if err := search.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "signals" {
		if err := safeguard.RunSignals(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "impact" {
		if err := safeguard.RunImpact(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "skill" {
		if err := skill.Run(args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "help" {
		if err := guide.Run(args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "docs" {
		if len(args) != 3 || args[1] != "own" {
			fail(errors.New("usage: dgm docs own <file>   let agents update this doc through update_doc (MCP)"))
		}
		_, rel, err := docs.ResolveDoc(dir, args[2])
		if err != nil {
			fail(err)
		}
		if err := docs.MarkCreated(dir, rel, "dgm docs own"); err != nil {
			fail(err)
		}
		fmt.Println("Agents can now update", filepath.ToSlash(rel), "through update_doc.")
		return
	}
	if len(args) > 0 && (args[0] == "connect" || args[0] == "disconnect") {
		exe, err := mcpserve.Executable()
		if err != nil {
			fail(err)
		}
		if err := connect.Run(dir, exe, args[0] == "disconnect", args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "mcp" {
		if err := mcpserve.Run(dir, ver.Get(), args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "review" {
		if err := review.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "board" {
		if err := board.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "share" {
		if err := share.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 1 {
		fail(errors.New("expected at most one argument (see dgm --help)"))
	}

	var file string
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Printf(usage, dir)
			return
		case "--dir":
			fmt.Println(dir)
			return
		case "-v", "--version", "version":
			fmt.Println("dgm", ver.Get())
			return
		}
		if file, err = docs.ResolveFile(args[0]); err != nil {
			fail(err)
		}
	}

	if err := setup.EnsureDocsDir(dir); err != nil {
		fail(err)
	}

	if err := viewer.Run(dir, file); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "dgm:", err)
	os.Exit(1)
}

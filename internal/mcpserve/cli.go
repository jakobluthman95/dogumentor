package mcpserve

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

const usage = `Usage:
  dgm mcp                               run Dogumentor's MCP server over stdio (agents start this)
  dgm mcp config [--client <name>]      print the config a client needs (read-only)
  dgm mcp install --client <name> [--yes] [--force]
                                        add Dogumentor to a client's MCP config; shows the change
                                        and backs up the old file first

Clients: %s

Tools: review_doc, review_plan, review_code, preview_document, wait_for_review, pending_reviews
(reviews in the desktop app); find_docs, read_doc and check_doc (read-only);
new_doc and update_doc (write docs; update_doc only changes docs created through
Dogumentor). The server never writes to Notion or gists.

dgm connect <agent> sets up the MCP server together with the skill and hooks.`

func Run(dir, version string, args []string) error {
	if len(args) == 0 {
		return Serve(dir, version)
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Printf(usage+"\n", strings.Join(clientNames(), ", "))
		return nil
	case "config":
		return configCmd(args[1:])
	case "install":
		return installCmd(args[1:])
	}
	return fmt.Errorf("unknown mcp command %q (see dgm mcp --help)", args[0])
}

func configCmd(args []string) error {
	fs := flag.NewFlagSet("mcp config", flag.ContinueOnError)
	name := fs.String("client", "", "client")
	if err := fs.Parse(args); err != nil {
		return err
	}
	exe, err := Executable()
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	if *name != "" {
		c, err := findClient(*name)
		if err != nil {
			return err
		}
		fmt.Print(Snippet(c, exe, home))
		return nil
	}
	for i, c := range allClients() {
		if i > 0 {
			fmt.Println()
		}
		fmt.Printf("## %s (--client %s)\n\n%s", c.label, c.name, Snippet(c, exe, home))
	}
	return nil
}

func installCmd(args []string) error {
	fs := flag.NewFlagSet("mcp install", flag.ContinueOnError)
	name := fs.String("client", "", "client")
	yes := fs.Bool("yes", false, "don't ask before writing")
	force := fs.Bool("force", false, "replace a different existing Dogumentor entry")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("pass --client <name> (" + strings.Join(clientNames(), ", ") + ")")
	}
	c, err := findClient(*name)
	if err != nil {
		return err
	}
	exe, err := Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return Install(c, exe, home, *yes, *force)
}

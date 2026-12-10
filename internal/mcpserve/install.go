package mcpserve

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/jsonedit"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// client is an agent that dgm mcp install can set up.
type client struct {
	name    string
	label   string
	kind    agents.MCPFormat
	file    func(home string) string
	section string
	entry   func(exe string) any
	print   func(exe string) string
}

type stdioServer struct {
	Type    string   `json:"type,omitempty"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func stdioEntry(exe string) any { return stdioServer{Command: exe, Args: []string{"mcp"}} }

var manualSnippets = map[string]func(exe string) string{
	"zed": func(exe string) string {
		return "Add to Zed's settings.json (Zed: open settings), then check Zed's MCP docs if it changed:\n\n" +
			mustJSON(map[string]any{"context_servers": map[string]any{ServerKey: stdioEntry(exe)}})
	},
	"opencode": func(exe string) string {
		return "Add to opencode.json (global: ~/.config/opencode/opencode.json):\n\n" +
			mustJSON(map[string]any{"mcp": map[string]any{ServerKey: map[string]any{"type": "local", "command": []string{exe, "mcp"}}}})
	},
	"other": func(exe string) string {
		return "Most clients take a stdio server in this shape (JetBrains, Cline and others add it in their MCP settings):\n\n" +
			mustJSON(map[string]any{"mcpServers": map[string]any{ServerKey: stdioEntry(exe)}})
	},
}

func typedEntry(exe string) any {
	return stdioServer{Type: "stdio", Command: exe, Args: []string{"mcp"}}
}

func clientFor(a agents.Agent) client {
	c := client{name: a.ID, label: a.Label, kind: a.MCP.Format}
	switch a.MCP.Format {
	case agents.MCPJSON:
		c.section, c.entry = a.MCP.Section, stdioEntry
		if a.MCP.Typed {
			c.entry = typedEntry
		}
		c.file = a.MCPFile
	case agents.MCPTOML:
		c.file = a.MCPFile
	case agents.MCPManual:
		c.print = manualSnippets[a.ID]
	}
	return c
}

func allClients() []client {
	var out []client
	for _, a := range agents.All() {
		out = append(out, clientFor(a))
	}
	return append(out, client{name: "other", label: "Any other MCP client", kind: agents.MCPManual, print: manualSnippets["other"]})
}

func findClient(name string) (client, error) {
	if a, ok := agents.Find(name); ok {
		return clientFor(a), nil
	}
	var names []string
	for _, c := range allClients() {
		if c.name == name {
			return c, nil
		}
		names = append(names, c.name)
	}
	return client{}, fmt.Errorf("unknown client %q (one of: %s)", name, strings.Join(names, ", "))
}

func mustJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}

// Executable is the dgm binary agents should start: an absolute path, since
// apps started from Finder don't have the shell's PATH.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return exe, nil
}

// Snippet is what a client needs, for dgm mcp config.
func Snippet(c client, exe, home string) string {
	switch {
	case c.print != nil:
		return c.print(exe)
	case c.kind == agents.MCPCommand:
		return "Run:\n\n  claude mcp add --scope user " + ServerKey + " -- " + exe + " mcp\n"
	case c.kind == agents.MCPTOML:
		return "Add to " + term.Tildify(c.file(home)) + ":\n\n" + codexBlock(exe)
	default:
		return "Add to " + term.Tildify(c.file(home)) + ":\n\n" +
			mustJSON(map[string]any{c.section: map[string]any{ServerKey: c.entry(exe)}})
	}
}

func codexBlock(exe string) string {
	return fmt.Sprintf("[mcp_servers.dogumentor]\ncommand = %q\nargs = [\"mcp\"]\n", exe)
}

// ServerKey is the name agents know the MCP server by.
const ServerKey = "dogumentor"

// legacyServerKey is the name mdv, Dogumentor's old name, registered.
const legacyServerKey = "mdv"

// setServer adds the Dogumentor entry under section, keeping the file's key
// order, and drops an entry left by Dogumentor. It refuses to replace a different
// Dogumentor entry unless force is set.
func setServer(old []byte, section string, entry any, force bool) ([]byte, bool, error) {
	top, err := jsonedit.Parse(old)
	if err != nil {
		return nil, false, fmt.Errorf("not plain JSON, so Dogumentor won't edit it (%v); add it by hand", err)
	}
	servers, err := jsonedit.Parse(top.Get(section))
	if err != nil {
		return nil, false, fmt.Errorf("%q isn't an object", section)
	}
	want, _ := json.Marshal(entry)
	legacy := servers.Remove(legacyServerKey)
	if cur := servers.Get(ServerKey); cur != nil {
		if jsonedit.Equal(cur, want) && !legacy {
			return old, false, nil
		}
		if !jsonedit.Equal(cur, want) && !force {
			return nil, false, fmt.Errorf("it already has a different %q server; pass --force to replace it", ServerKey)
		}
	}
	servers.Set(ServerKey, want)
	top.Set(section, servers.Marshal())
	out, err := jsonedit.Indent(top.Marshal())
	return out, true, err
}

func clientNames() []string {
	var out []string
	for _, c := range allClients() {
		out = append(out, c.name)
	}
	sort.Strings(out)
	return out
}

package mcpserve

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/term"
)

// client is an agent that dgm mcp install can set up.
type client struct {
	name    string
	label   string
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

var clients = []client{
	{name: "claude-code", label: "Claude Code"},
	{
		name: "claude-desktop", label: "Claude Desktop", section: "mcpServers", entry: stdioEntry,
		file: func(h string) string {
			return filepath.Join(h, "Library", "Application Support", "Claude", "claude_desktop_config.json")
		},
	},
	{
		name: "cursor", label: "Cursor", section: "mcpServers", entry: stdioEntry,
		file: func(h string) string { return filepath.Join(h, ".cursor", "mcp.json") },
	},
	{
		name: "vscode", label: "VS Code (Copilot)", section: "servers",
		entry: func(exe string) any { return stdioServer{Type: "stdio", Command: exe, Args: []string{"mcp"}} },
		file: func(h string) string {
			return filepath.Join(h, "Library", "Application Support", "Code", "User", "mcp.json")
		},
	},
	{name: "codex", label: "Codex", file: func(h string) string { return filepath.Join(h, ".codex", "config.toml") }},
	{
		name: "gemini", label: "Gemini CLI", section: "mcpServers", entry: stdioEntry,
		file: func(h string) string { return filepath.Join(h, ".gemini", "settings.json") },
	},
	{
		name: "windsurf", label: "Windsurf", section: "mcpServers", entry: stdioEntry,
		file: func(h string) string { return filepath.Join(h, ".codeium", "windsurf", "mcp_config.json") },
	},
	{
		name: "omp", label: "OMP (oh-my-pi)", section: "mcpServers", entry: stdioEntry,
		file: func(h string) string { return filepath.Join(h, ".omp", "agent", "mcp.json") },
	},
	{
		name: "zed", label: "Zed",
		print: func(exe string) string {
			return "Add to Zed's settings.json (Zed: open settings), then check Zed's MCP docs if it changed:\n\n" +
				mustJSON(map[string]any{"context_servers": map[string]any{ServerKey: stdioEntry(exe)}})
		},
	},
	{
		name: "opencode", label: "opencode",
		print: func(exe string) string {
			return "Add to opencode.json (global: ~/.config/opencode/opencode.json):\n\n" +
				mustJSON(map[string]any{"mcp": map[string]any{ServerKey: map[string]any{"type": "local", "command": []string{exe, "mcp"}}}})
		},
	},
	{
		name: "other", label: "Any other MCP client",
		print: func(exe string) string {
			return "Most clients take a stdio server in this shape (JetBrains, Cline and others add it in their MCP settings):\n\n" +
				mustJSON(map[string]any{"mcpServers": map[string]any{ServerKey: stdioEntry(exe)}})
		},
	},
}

func findClient(name string) (client, error) {
	var names []string
	for _, c := range clients {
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
	case c.name == "claude-code":
		return "Run:\n\n  claude mcp add --scope user dgm -- " + exe + " mcp\n"
	case c.name == "codex":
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
	top, err := parseObject(old)
	if err != nil {
		return nil, false, fmt.Errorf("not plain JSON, so Dogumentor won't edit it (%v); add it by hand", err)
	}
	servers, err := parseObject(top.get(section))
	if err != nil {
		return nil, false, fmt.Errorf("%q isn't an object", section)
	}
	want, _ := json.Marshal(entry)
	legacy := servers.remove(legacyServerKey)
	if cur := servers.get(ServerKey); cur != nil {
		if jsonEqual(cur, want) && !legacy {
			return old, false, nil
		}
		if !jsonEqual(cur, want) && !force {
			return nil, false, fmt.Errorf("it already has a different %q server; pass --force to replace it", ServerKey)
		}
	}
	servers.set(ServerKey, want)
	top.set(section, servers.marshal())
	out, err := indentJSON(top.marshal())
	return out, true, err
}

type member struct {
	key string
	val json.RawMessage
}

type object struct{ members []member }

func parseObject(b []byte) (*object, error) {
	o := &object{}
	if len(bytes.TrimSpace(b)) == 0 {
		return o, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("not a JSON object")
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		o.members = append(o.members, member{key, val})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing data")
	}
	return o, nil
}

func (o *object) get(key string) json.RawMessage {
	for _, m := range o.members {
		if m.key == key {
			return m.val
		}
	}
	return nil
}

func (o *object) remove(key string) bool {
	for i, m := range o.members {
		if m.key == key {
			o.members = append(o.members[:i], o.members[i+1:]...)
			return true
		}
	}
	return false
}

func (o *object) set(key string, val json.RawMessage) {
	for i, m := range o.members {
		if m.key == key {
			o.members[i].val = val
			return
		}
	}
	o.members = append(o.members, member{key, val})
}

func (o *object) marshal() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range o.members {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(m.key)
		b.Write(k)
		b.WriteByte(':')
		b.Write(m.val)
	}
	b.WriteByte('}')
	return b.Bytes()
}

func indentJSON(b []byte) ([]byte, error) {
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return bytes.Equal(xa, ya)
}

func clientNames() []string {
	var out []string
	for _, c := range clients {
		out = append(out, c.name)
	}
	sort.Strings(out)
	return out
}

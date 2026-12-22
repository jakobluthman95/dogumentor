// Package agents is the one list of coding agents Dogumentor works with:
// where each keeps skills, MCP servers and hooks, and what it supports. Other
// packages ask this list instead of naming agents themselves.
package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// SharedSkills is the skills folder many agents read (the Agent Skills
// convention), relative to the home folder.
const SharedSkills = ".agents/skills"

// SkillName is the folder name of Dogumentor's skill.
const SkillName = "dogumentor"

type MCPFormat string

const (
	MCPJSON    MCPFormat = "json"    // a JSON file with a section of servers
	MCPTOML    MCPFormat = "toml"    // Codex's config.toml
	MCPCommand MCPFormat = "command" // the agent's own CLI adds it
	MCPManual  MCPFormat = "manual"  // printed instructions only
)

type MCP struct {
	Format  MCPFormat
	Files   []string // relative to home; the first existing one is used, else the first
	Section string
	Typed   bool // entries carry "type": "stdio"
}

type Delivery string

const (
	DeliverPush    Delivery = "push"    // reviews arrive with the user's next message
	DeliverSession Delivery = "session" // reviews arrive when a session starts
	DeliverNotes   Delivery = "notes"   // tool results say reviews are waiting
)

type Agent struct {
	ID    string
	Label string
	Note  string
	// ClientNames are the MCP clientInfo names the agent sends, lowercased.
	ClientNames []string
	// Detection: a command on PATH, an app bundle, or a folder in home.
	Commands []string
	Apps     []string
	Dirs     []string
	// SkillDir is the agent's own skills folder, relative to home, when it
	// doesn't read SharedSkills.
	SkillDir    string
	ReadsShared bool
	// SkillManual explains how to add the skill when it can't be a file.
	SkillManual string
	MCP         MCP
	// PlanHook: Dogumentor can open the agent's plans in the app
	// automatically. Delivery: how reviews sent from the app reach it.
	PlanHook        bool
	Delivery        Delivery
	PermissionModes bool
	// SessionEnv is the variable holding the session ID in commands the
	// agent runs, when it sets one.
	SessionEnv string
	// InboxEnv holds the variables with the session's message inbox socket
	// and its token, in hook commands; a review posted there arrives at once.
	InboxEnv [2]string
	// Transcripts is where the agent keeps a session's transcript, relative
	// to home, with {id} for the session ID. TitleKeys are the fields in its
	// JSON lines that name the session, best first: the user's own title,
	// the agent's, then the latest message.
	Transcripts string
	TitleKeys   []string
	// Bundled are the agent's command inside an app, relative to an
	// Applications folder, for when it isn't on PATH.
	Bundled []string
	// Queue is the command's arguments for sending {text} to session {id}.
	// A running session starts on it at once.
	Queue []string
	// Sessions is the agent's own record of its sessions, when it keeps one.
	Sessions *SessionStore
	// RepoInstructions are the instruction files the agent reads from a
	// repo's root, which code review also reads as review instructions.
	RepoInstructions []string
}

// SessionStore is where an agent records its sessions, relative to home.
type SessionStore struct {
	// Files matches the session files; {id} is the session ID.
	Files string
	// Names has a JSON line with id and thread_name per named session.
	Names string
	// Lock is a file the agent holds a lock on while session {id} is open.
	Lock string
}

// SharedRepoInstructions is the instruction file most agents read.
const SharedRepoInstructions = "AGENTS.md"

// RepoInstructionFiles lists every agent's repo instruction files, the
// shared one first, without repeats.
func RepoInstructionFiles() []string {
	out := []string{SharedRepoInstructions}
	for _, a := range list {
		for _, f := range a.RepoInstructions {
			if !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	return out
}

var list = []Agent{
	{
		ID: "claude-code", Label: "Claude Code",
		ClientNames: []string{"claude-code"},
		Commands:    []string{"claude"}, Dirs: []string{".claude"},
		SkillDir: ".claude/skills",
		MCP:      MCP{Format: MCPCommand},
		PlanHook: true, Delivery: DeliverPush, PermissionModes: true,
		SessionEnv:       "CLAUDE_CODE_SESSION_ID",
		InboxEnv:         [2]string{"CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_MESSAGING_TOKEN"},
		Transcripts:      ".claude/projects/*/{id}.jsonl",
		TitleKeys:        []string{"customTitle", "aiTitle", "lastPrompt"},
		RepoInstructions: []string{"CLAUDE.md"},
	},
	{
		ID: "codex", Label: "Codex",
		ClientNames: []string{"codex-mcp-client", "codex"},
		Commands:    []string{"codex"}, Apps: []string{"Codex.app"}, Dirs: []string{".codex"},
		Bundled:     []string{"ChatGPT.app/Contents/Resources/codex-cli/bin/codex"},
		ReadsShared: true,
		MCP:         MCP{Format: MCPTOML, Files: []string{".codex/config.toml"}},
		Delivery:    DeliverPush,
		Queue:       []string{"queue", "--thread={id}", "--message={text}"},
		Sessions: &SessionStore{
			Files: ".codex/sessions/*/*/*/rollout-*{id}.jsonl",
			Names: ".codex/session_index.jsonl",
			Lock:  ".codex/thread-writer-locks/{id}.lock",
		},
	},
	{
		ID: "cursor", Label: "Cursor", Note: "also Grok Build",
		RepoInstructions: []string{".cursorrules"},
		ClientNames:      []string{"cursor-vscode", "cursor"},
		Commands:         []string{"cursor-agent", "cursor"}, Apps: []string{"Cursor.app"}, Dirs: []string{".cursor"},
		ReadsShared: true,
		MCP:         MCP{Format: MCPJSON, Files: []string{".cursor/mcp.json"}, Section: "mcpServers"},
		Delivery:    DeliverSession,
	},
	{
		ID: "gemini", Label: "Gemini CLI",
		ClientNames: []string{"gemini-cli-mcp-client", "gemini-cli"},
		Commands:    []string{"gemini"},
		ReadsShared: true,
		MCP:         MCP{Format: MCPJSON, Files: []string{".gemini/settings.json"}, Section: "mcpServers"},
		PlanHook:    true, Delivery: DeliverPush,
		RepoInstructions: []string{"GEMINI.md"},
	},
	{
		ID: "antigravity", Label: "Antigravity",
		ClientNames: []string{"antigravity", "google antigravity"},
		Commands:    []string{"agy", "antigravity"}, Apps: []string{"Antigravity.app"}, Dirs: []string{".gemini/config", ".gemini/antigravity"},
		SkillDir: ".gemini/config/skills",
		MCP:      MCP{Format: MCPJSON, Files: []string{".gemini/config/mcp_config.json"}, Section: "mcpServers"},
		Delivery: DeliverPush,
	},
	{
		ID: "vscode", Label: "VS Code (Copilot)",
		ClientNames: []string{"visual studio code", "vscode", "github-copilot"},
		Commands:    []string{"code"}, Apps: []string{"Visual Studio Code.app"}, Dirs: []string{".copilot", "Library/Application Support/Code/User"},
		SkillDir: ".copilot/skills",
		MCP:      MCP{Format: MCPJSON, Files: []string{"Library/Application Support/Code/User/mcp.json"}, Section: "servers", Typed: true},
		Delivery: DeliverNotes,
	},
	{
		ID: "devin", Label: "Devin Desktop", Note: "formerly Windsurf",
		ClientNames: []string{"windsurf-client", "windsurf", "devin"},
		Apps:        []string{"Devin.app", "Windsurf.app"}, Dirs: []string{".config/devin", ".codeium/windsurf"},
		ReadsShared: true,
		MCP: MCP{Format: MCPJSON, Section: "mcpServers",
			Files: []string{".config/devin/mcp_config.json", ".codeium/windsurf/mcp_config.json"}},
		Delivery: DeliverNotes,
	},
	{
		ID: "omp", Label: "OMP (oh-my-pi)",
		ClientNames: []string{"omp", "omp-coding-agent", "oh-my-pi", "pi"},
		Commands:    []string{"omp"}, Dirs: []string{".omp/agent"},
		ReadsShared: true,
		MCP:         MCP{Format: MCPJSON, Files: []string{".omp/agent/mcp.json"}, Section: "mcpServers"},
		PlanHook:    true, Delivery: DeliverPush,
	},
	{
		ID: "claude-desktop", Label: "Claude Desktop",
		ClientNames: []string{"claude-ai"},
		Apps:        []string{"Claude.app"}, Dirs: []string{"Library/Application Support/Claude"},
		SkillManual: "Claude Desktop takes skills as a ZIP upload in its settings (Capabilities → Skills). Zip the dogumentor folder from ~/.agents/skills and upload it there.",
		MCP: MCP{Format: MCPJSON, Section: "mcpServers",
			Files: []string{"Library/Application Support/Claude/claude_desktop_config.json"}},
		Delivery: DeliverNotes,
	},
	{
		ID: "zed", Label: "Zed",
		ClientNames: []string{"zed"},
		Commands:    []string{"zed"}, Apps: []string{"Zed.app"}, Dirs: []string{".config/zed"},
		ReadsShared: true,
		MCP:         MCP{Format: MCPManual},
		Delivery:    DeliverNotes,
	},
	{
		ID: "opencode", Label: "opencode",
		ClientNames: []string{"opencode"},
		Commands:    []string{"opencode"}, Dirs: []string{".config/opencode"},
		ReadsShared: true,
		MCP:         MCP{Format: MCPManual},
		Delivery:    DeliverNotes,
	},
}

// legacyIDs are names earlier versions used for an agent.
var legacyIDs = map[string]string{"windsurf": "devin"}

// All lists every agent, in display order.
func All() []Agent { return append([]Agent(nil), list...) }

// Find returns the agent with this ID (or an old name for it).
func Find(id string) (Agent, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if n, ok := legacyIDs[id]; ok {
		id = n
	}
	for _, a := range list {
		if a.ID == id {
			return a, true
		}
	}
	return Agent{}, false
}

// IDs lists every agent ID.
func IDs() []string {
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

// ByClient returns the agent whose MCP clientInfo name is name.
func ByClient(name string) (Agent, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, a := range list {
		for _, n := range a.ClientNames {
			if n == name {
				return a, true
			}
		}
	}
	return Agent{}, false
}

// Detected reports whether the agent looks installed on this machine.
func (a Agent) Detected(home string) bool {
	for _, c := range a.Commands {
		if _, err := exec.LookPath(c); err == nil {
			return true
		}
		if _, err := os.Stat(filepath.Join(home, ".local", "bin", c)); err == nil {
			return true
		}
	}
	for _, app := range a.Apps {
		for _, d := range []string{"/Applications", filepath.Join(home, "Applications")} {
			if _, err := os.Stat(filepath.Join(d, app)); err == nil {
				return true
			}
		}
	}
	for _, d := range a.Dirs {
		if _, err := os.Stat(filepath.Join(home, d)); err == nil {
			return true
		}
	}
	return false
}

// Executables are the agent's commands on this computer: the ones inside
// its apps first, since they match the running app, then those on PATH.
func (a Agent) Executables(home string) []string {
	var out []string
	for _, b := range a.Bundled {
		for _, d := range []string{"/Applications", filepath.Join(home, "Applications")} {
			p := filepath.Join(d, filepath.FromSlash(b))
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				out = append(out, p)
			}
		}
	}
	for _, c := range a.Commands {
		if p, err := exec.LookPath(c); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// SharedSkillDir is where the shared copy of Dogumentor's skill lives.
func SharedSkillDir(home string) string { return filepath.Join(home, SharedSkills, SkillName) }

// SkillPath is where this agent finds Dogumentor's skill, or "" when it
// can't read one from a file.
func (a Agent) SkillPath(home string) string {
	switch {
	case a.SkillDir != "":
		return filepath.Join(home, a.SkillDir, SkillName)
	case a.ReadsShared:
		return SharedSkillDir(home)
	}
	return ""
}

// MCPFile is the agent's MCP config file: the first that exists, else the
// first listed.
func (a Agent) MCPFile(home string) string {
	if len(a.MCP.Files) == 0 {
		return ""
	}
	for _, f := range a.MCP.Files {
		if _, err := os.Stat(filepath.Join(home, f)); err == nil {
			return filepath.Join(home, f)
		}
	}
	return filepath.Join(home, a.MCP.Files[0])
}

// Label returns the label for an agent ID, or the ID itself.
func Label(id string) string {
	if a, ok := Find(id); ok {
		return a.Label
	}
	return id
}

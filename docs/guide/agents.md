# 🤖 Agents

Dogumentor is built for coding agents: they write findings, plans and summaries to the docs folder, search earlier docs before new work, and publish only after you approve. Three pieces connect an agent:

| Piece | What it gives the agent | Set up with |
|---|---|---|
| **The skill** | Where docs go, the format, and to ask before every write | `dgm skill install` |
| **The MCP server** | Tools for reviews in the desktop app and doc search | `dgm mcp install --client <name>` |
| **Safety rules** | Approval the agent can't skip | your agent's settings (below) |

Once they're set up, just talk to your agent: "write up these findings", "push that doc to Notion under the team page", "let me review the plan in Dogumentor".

## The skill

The [dogumentor skill](https://github.com/jakobluthman95/dogumentor/blob/main/skills/dogumentor/SKILL.md) tells the agent to search earlier docs with `dgm find` before starting work, where docs go and how to name them, to start every doc with an agent index, the Notion-ready format, and to **always ask before any write**. It uses the open `SKILL.md` format and reads fine as plain Markdown.

```sh
dgm skill install   # into ~/.claude/skills/dogumentor (--dir for another agent's skills folder)
dgm skill diff      # compare the installed skill with this dgm version's
dgm skill print     # print it, e.g. to paste into AGENTS.md
```

- The skill is built into the dgm binary, so it always matches your dgm version. Run `dgm skill install` again after upgrading.
- A skill you changed is never overwritten silently: `install` refuses and points you to `dgm skill diff`. `--force` replaces it.
- **Several agents at once:** `pnpx skills add https://github.com/jakobluthman95/dogumentor --skill dogumentor --global` installs it into every agent the [skills CLI](https://github.com/vercel-labs/skills) finds. Update with `pnpx skills update`.
- **By hand:** copy `skills/dogumentor` into the agent's skills folder, or reference it from your `AGENTS.md`.

## The MCP server

`dgm mcp` is a local MCP server that the agent starts by itself. It gives the agent these tools:

- `review_doc`, `review_plan`, `wait_for_review`: open a doc or a plan in the desktop app and wait for your decision.
- `review_code`: open the agent's code changes (compared with the base branch, like a pull request) for you to review line by line.
- `pending_reviews`: pick up reviews you sent from the app.
- `find_docs`, `read_doc`: search and read the docs folder (read-only).

It never writes to Notion or gists. It tells the agent to check for reviews at the start of a task and to get plans reviewed before starting work.

```sh
dgm mcp install --client cursor     # shows the change, asks, backs up the old file
dgm mcp config --client zed         # prints the config to add by hand
```

`--client` takes `claude-code`, `claude-desktop`, `cursor`, `vscode`, `codex`, `gemini`, `windsurf` and `omp`. For `zed`, `opencode` and `other` it prints the config instead, because their files can't be edited safely. The desktop app's **Setup** page has the same buttons.

Agents without MCP can do the same from a shell: `dgm review <doc>`, `dgm review plan <file>`, `dgm review inbox` and `dgm find`.

## What works with which agent

Every feature works with any agent; the agent-specific parts make it stronger, never required.

| Feature | Any MCP agent | Any agent with a shell | Claude Code + Dogumentor hooks | Agent in an Orca terminal |
|---|---|---|---|---|
| Review a doc on request | `review_doc` | `dgm review <doc>` | same | same |
| Code review | `review_code` | `dgm review code` | same | same |
| Plan review | `review_plan` (the agent follows instructions) | `dgm review plan <file>` | enforced: every finished plan opens in Dogumentor | same as its agent |
| Reviews you start in the app | fetched with `pending_reviews` | fetched with `dgm review inbox` | delivered with your next message | delivered at once |
| Doc search | `find_docs`, `read_doc` | `dgm find` | same | same |

### Claude Code hooks (optional)

Two hooks make reviews stricter in Claude Code. Add them to `~/.claude/settings.json`:

```json
"PermissionRequest": [{ "matcher": "ExitPlanMode", "hooks": [{ "type": "command", "command": "dgm review hook plan 2>/dev/null || true", "timeout": 86400 }] }],
"UserPromptSubmit": [{ "hooks": [{ "type": "command", "command": "dgm review hook prompt 2>/dev/null || true", "timeout": 10 }] }]
```

- After `dgm review plans app` in a session, every finished plan opens in the app. **Approve** lets Claude Code start; **Request changes** sends it back. From a terminal outside Claude Code, add `--session <id>`.
- Reviews sent from the app to a Claude Code session arrive with your next message there.
- Both hooks do nothing for sessions that didn't choose the app, or when the app isn't reachable.

### Orca

Agents running in Orca use their own MCP config, so the MCP server works there as is. The app also lists agents in Orca *terminals* under **Send to** and delivers reviews to them at once. Orca's chat agents can't be messaged from outside; they pick reviews up with `pending_reviews`.

## Safety

The skill tells the agent to ask before every write, but that's an instruction, not a guarantee. The `[y/N]` prompt doesn't help either, because agents have no terminal and must pass `--yes`. Make your agent harness ask you instead.

| The agent may | Approval |
|---|---|
| Write and update docs in the docs folder | Your normal doc rules |
| Run read-only commands (`status`, `diff`, `schema`, `info`, `find`, `check`, `doctor`…) | None |
| Create pages, or update pages and gists Dogumentor created | **Required** |
| Touch anything Dogumentor didn't create, call `ntn` / `gh gist` directly, or edit `.notion.json` / `.share.json` | Never |

**Claude Code:** add this to `~/.claude/settings.json`, merging with any `permissions` you have:

```json
{
  "permissions": {
    "ask": ["Bash(dgm *--yes*)", "Bash(dgm notion push *)", "Bash(dgm share rm *)", "Bash(ntn *)", "Bash(gh gist *)"]
  }
}
```

Permission rules match how a command is written, so `./dgm …` or `cd x && dgm …` can slip past them. For a guard that catches those too, add the [Dogumentor-guard hook](https://github.com/jakobluthman95/dogumentor/blob/main/contrib/claude-code/dogumentor-guard.sh) (needs `jq`):

```sh
mkdir -p ~/.claude/hooks && curl -fsSL https://raw.githubusercontent.com/jakobluthman95/dogumentor/main/contrib/claude-code/dogumentor-guard.sh -o ~/.claude/hooks/dogumentor-guard.sh && chmod +x ~/.claude/hooks/dogumentor-guard.sh
```

```json
{ "hooks": { "PreToolUse": [{ "matcher": "Bash", "hooks": [{ "type": "command", "command": "~/.claude/hooks/dogumentor-guard.sh" }] }] } }
```

**Other agents:** use their equivalent, for example a command allowlist or an "ask before running" rule for the same commands.

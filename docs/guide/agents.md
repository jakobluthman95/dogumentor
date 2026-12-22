# 🤖 Agents

Dogumentor works with any coding agent. Agents write findings, plans and summaries to the docs folder, search earlier docs before new work, send plans and code to you for review, and publish only after you approve.

Connecting an agent sets up three things:

| Part | What it gives the agent |
|---|---|
| **Instructions** (the skill) | Where docs go, the format, and to ask before every write |
| **Tools** (the MCP server) | Reviews in the desktop app, finding docs, and writing docs |
| **Hooks**, where the agent has them | Plans open in the app by themselves, and reviews you send arrive in the agent by themselves |

```sh
dgm connect                # which agents are on this Mac, and how far each is connected
dgm connect cursor         # shows every change, asks once, backs up files it edits
dgm disconnect cursor      # removes them again
```

The desktop app's **Setup** page (and its first-run setup) does the same with a **Connect** button per agent.

Then just talk to your agent: "write up these findings", "push that doc to Notion under the team page", "let me review the plan in Dogumentor".

## What each agent gets

Every agent with MCP can send plans, docs and code to the app, find docs and write docs. The last two columns are extras that depend on what the agent allows.

| Agent | Instructions | Tools | Plans open in the app by themselves | Reviews arrive by themselves |
|---|---|---|---|---|
| Claude Code | `~/.claude/skills` (a link to the shared copy) | ✓ | ✓ per session, after `dgm review plans app` | ✓ with your next message |
| Codex | shared | ✓ | – | ✓ right away when the session is open, else with your next message (trust the new hooks once, see below) |
| Cursor | shared | ✓ | – | when a new session starts |
| Gemini CLI | shared | ✓ | ✓ | ✓ with your next message |
| Antigravity | `~/.gemini/config/skills` (a link) | ✓ | – | ✓ with the agent's next step |
| VS Code (Copilot) | `~/.copilot/skills` (a link) | ✓ | – | through tool results |
| Devin Desktop (formerly Windsurf) | shared | ✓ | – | through tool results |
| OMP | shared | ✓ | ✓ through a small extension | ✓ with your next message |
| Zed, opencode | shared | config shown to add by hand | – | through tool results |
| Claude Desktop | upload in its settings | ✓ | – | through tool results |

- **"Shared"** is `~/.agents/skills/dogumentor`, the folder most agents read. Agents with their own folder get a link to it, so one update covers them all.
- **"–" for plans:** the agent sends its plans with `review_plan` because the skill and the MCP server tell it to. That works, but it depends on the agent following instructions, while a hook can't be skipped.
- **"Through tool results":** every Dogumentor tool result says when reviews are waiting, and the agent picks them up with `pending_reviews`.
- **Plans in the app or in the agent:** for agents whose hook knows its session, choose per session with `dgm review plans app` (or `editor`). For the others, connecting turns it on for the agent, and `dgm review plans editor --agent <id>` turns it off.
- **Another tool's plan hook** (for example Plannotator) is left in charge. `dgm connect <agent> --take-plan-hook`, or **Take over plans** in the app, lets Dogumentor handle plans instead.

## The skill

The [dogumentor skill](https://github.com/jakobluthman95/dogumentor/blob/main/skills/dogumentor/SKILL.md) tells the agent to search earlier docs before starting work, where docs go and how to name them, to start every doc with an agent index, the Notion-ready format, and to **always ask before any write**. It uses the open `SKILL.md` format and reads fine as plain Markdown.

```sh
dgm skill install                  # the shared copy, ~/.agents/skills/dogumentor
dgm skill install --agent vscode   # also an agent that reads its own folder
dgm skill diff                     # compare the installed skill with this dgm version's
dgm skill print                    # print it, e.g. to paste into AGENTS.md
```

- The skill is built into dgm, so it always matches your version. `dgm connect` (or the app's **Update** button) updates it after an upgrade.
- A skill you changed is never overwritten: Dogumentor shows the difference and leaves it, unless you pass `--force`.

## The MCP server

`dgm mcp` is a local MCP server the agent starts by itself. Its tools:

| Tool | Does |
|---|---|
| `review_doc`, `review_plan`, `review_code`, `wait_for_review` | Open a doc, a plan or the agent's code changes in the app and wait for your decision |
| `pending_reviews` | Pick up reviews you sent from the app, with any images you attached |
| `start_review`, `review_progress`, `submit_verdict` | Hand the agent the instructions for an agent PR review you started with **Agent review**, report its steps and phases, and finish it with a verdict in Dogumentor's template |
| `find_docs`, `read_doc`, `check_doc` | Search, read and check docs (read-only); `find_docs` also finds whiteboards |
| `open_in_app` | Show a doc or a whiteboard in the app, for when the agent has something for you to look at |
| `new_doc`, `update_doc` | Start a doc from its template, and update docs created through Dogumentor |
| `new_board`, `read_board`, `update_board`, `export_board` | Make, look at, change and export whiteboards; each returns a picture of the board so the agent can check its drawing |

- **Writing docs through the tools** means the agent doesn't need access to the docs folder.
- `update_doc` and `update_board` refuse docs and boards that weren't created through Dogumentor, since they may be someone else's. `dgm docs own <file>` lets agents update one of yours.
- It never writes to Notion or gists.

`dgm mcp install --client <agent>` sets up only the tools, and `dgm mcp config` prints the config to add by hand.

Agents without MCP can do the same from a shell: `dgm review <doc>`, `dgm review plan <file>`, `dgm review code`, `dgm review inbox`, `dgm board …`, `dgm new` and `dgm find`.

### Reviews that arrive right away

A review you send to a running **Claude Code** or **Codex** session arrives at once, even when the session is idle, and the agent starts on it. **Send to** says "right away" for those sessions. The same goes for agent reviews, requests to write a preview setup file and **Ask an agent to fix…**.

- **Claude Code** (v2.1.224 or later) takes messages in the session's inbox. It tells Dogumentor about the inbox through the session hook, so connect it again (`dgm connect claude-code`, or **Update** under **Setup**) after updating Dogumentor. A session that runs without permission prompts holds messages for your approval. To let Dogumentor's reviews in without asking, add `"crossSessionInbound": "accept"` to `~/.claude/settings.json`.
- **Codex** gets messages through its own `codex queue` command, which needs no hooks. Dogumentor uses the `codex` on your `PATH` or the one inside the ChatGPT app. Tested with sessions in the ChatGPT app (Codex 0.178.0). If your version doesn't have the command, reviews wait as described below.
- A closed session gets the review with your next message there. For Codex that takes the hooks, and Codex only runs hooks you trust: after connecting it, open **Settings → Hooks** in the ChatGPT app, or run `/hooks` in Codex in a terminal, and trust Dogumentor's. **Setup** reminds you until it's done.
- Other agents that wake up when a background command finishes can keep `dgm review watch` running: it exits when a review arrives, which wakes the agent.

If Codex imported its hooks from another agent, **Setup** shows that Codex needs an update. **Update** (or `dgm connect codex`) replaces Dogumentor's copied hooks with the right ones and leaves other tools' hooks alone.

### Orca

Agents running in Orca use their own MCP config, so everything above works there as is. The app also lists agents in Orca *terminals* under **Send to** and delivers reviews to them at once.

## Safety

The skill tells the agent to ask before every write, but that's an instruction, not a guarantee. The `[y/N]` prompt doesn't help either, because agents have no terminal and must pass `--yes`. Make your agent ask you instead.

| The agent may | Approval |
|---|---|
| Write and update docs it created | Your normal doc rules |
| Run read-only commands (`status`, `diff`, `schema`, `info`, `find`, `check`, `doctor`…) | None |
| Create pages, or update pages and gists Dogumentor created | **Required** |
| Touch anything Dogumentor didn't create, call `ntn` / `gh gist` directly, or edit `.notion.json` / `.share.json` | Never |

**Ask before these commands:** `dgm … --yes`, `dgm notion push`, `dgm share rm`, `ntn` and `gh gist`. How depends on the agent:

| Agent | Where |
|---|---|
| Claude Code | `~/.claude/settings.json`: `"permissions": { "ask": ["Bash(dgm *--yes*)", "Bash(dgm notion push *)", "Bash(dgm share rm *)", "Bash(ntn *)", "Bash(gh gist *)"] }` |
| Codex | its approval policy (`approval_policy` in `~/.codex/config.toml`) |
| Cursor | its command allowlist; leave these commands off it |
| Others | their "ask before running commands" setting |

Rules like these match how a command is written, so `./dgm …` or `cd x && dgm …` can slip past them. The [Dogumentor guard](https://github.com/jakobluthman95/dogumentor/blob/main/contrib/hooks/dogumentor-guard.sh) catches those too (needs `jq`). It answers in Claude Code's format by default and in Cursor's with the argument `cursor`:

```sh
mkdir -p ~/.config/dogumentor/hooks && curl -fsSL https://raw.githubusercontent.com/jakobluthman95/dogumentor/main/contrib/hooks/dogumentor-guard.sh -o ~/.config/dogumentor/hooks/dogumentor-guard.sh && chmod +x ~/.config/dogumentor/hooks/dogumentor-guard.sh
```

| Agent | Register it as |
|---|---|
| Claude Code | `~/.claude/settings.json`: `{ "hooks": { "PreToolUse": [{ "matcher": "Bash", "hooks": [{ "type": "command", "command": "~/.config/dogumentor/hooks/dogumentor-guard.sh" }] }] } }` |
| Cursor | `~/.cursor/hooks.json`: `{ "version": 1, "hooks": { "beforeShellExecution": [{ "command": "~/.config/dogumentor/hooks/dogumentor-guard.sh cursor" }] } }` |

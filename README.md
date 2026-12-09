# Dogumentor

One place for the docs your coding agent writes. Your agent saves its findings, plans and summaries to a local folder. You read and review them in the terminal or the desktop app, and nothing is published to Notion or a link until you approve.

- **Write:** agents put docs in one folder outside your repos, in a format that publishes cleanly.
- **Find:** before new work, agents search earlier docs instead of rediscovering the same code and pitfalls.
- **Review:** comment on a plan, a doc or your code changes (before or after opening a pull request) and send it back to the agent.
- **Publish, with approval:** push a doc to Notion or share it by secret link. Every write asks first.

Everything works offline. Notion and GitHub are only needed for publishing.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/jakobluthman95/dogumentor/main/install.sh | sh
dgm init       # where your docs live; optionally connect Notion and GitHub
dgm doctor     # check the setup
```

macOS or Linux. See the [setup guide](docs/guide/setup.md) for other ways to install and for updating.

## Use it

```sh
dgm                      # browse your docs, newest first
dgm find axios fetch     # search earlier docs
dgm notion push doc.md   # publish to Notion (asks first)
dgm share doc.md         # share by secret link (asks first)
dgm help                 # guides for everything else
```

## Connect your agent

```sh
dgm skill install                  # teach your agent where docs go and to ask before publishing
dgm mcp install --client cursor    # optional: review and search tools (claude-code, codex, vscode, …)
```

Then just ask: "write up these findings", "push that doc to Notion under the team page", "let me review the plan in Dogumentor". See [Agents](docs/guide/agents.md), including how to make approval something the agent can't skip.

## Desktop app

A macOS app for the same docs: a file tree with sync status, a rendered preview, Notion and share buttons, history, and review mode for sending comments to your agent. Its **Setup** page checks your setup and connects agents, and **Help** has all the guides.

Download `Dogumentor-macos.zip` from the [latest release](https://github.com/jakobluthman95/dogumentor/releases/latest) and move `Dogumentor.app` to Applications. The app isn't signed by Apple, so macOS asks you to allow it once; see [Setup](docs/guide/setup.md#the-desktop-app-optional). More in [The desktop app](docs/guide/app.md).

## Guides

The same guides are available as `dgm help <topic>` in the terminal and under **Help** in the app.

| Guide | About |
|---|---|
| [Setup](docs/guide/setup.md) | Installing, `dgm init`, updating |
| [Agents](docs/guide/agents.md) | The skill, the MCP server, Claude Code hooks, safety |
| [Writing and finding docs](docs/guide/docs.md) | Viewing, the agent index, `dgm find`, templates, `signals` and `impact` |
| [Notion](docs/guide/notion.md) | Pushing, databases, connecting Notion |
| [Sharing](docs/guide/sharing.md) | Secret links, connecting GitHub |
| [The desktop app](docs/guide/app.md) | Reading, publishing and reviewing in the app |
| [Configuration](docs/guide/configuration.md) | Settings and the files Dogumentor keeps |
| [Troubleshooting](docs/guide/troubleshooting.md) | Common errors and fixes |

Working on Dogumentor itself? See [CONTRIBUTING.md](CONTRIBUTING.md).

# 🩺 Troubleshooting

Start with `dgm doctor` (or **Setup** in the desktop app). It's read-only and points at most problems.

| Problem | Fix |
|---|---|
| `dgm: command not found` | Put `~/.local/bin` on your `PATH`. See [Setup](setup.md). |
| `no terminal to confirm on` | Run it in a terminal, or pass `--yes` once you're sure. |
| Notion: page not found / `object_not_found` | With a token: connect the integration to the page (**•••** → **Connections**). |
| Notion: `API token is invalid` | Check `NOTION_API_TOKEN` in `~/.config/dogumentor/.env`, or run `dgm init`. |
| `… was edited in Notion since the last push` | Intentional. Copy the Notion edits into your local doc, or ask before overwriting. Dogumentor won't work around it. |
| Share: `HTTP 401/403/404` from GitHub | The token is wrong or lacks *Gists: read and write*. |
| Share: `gh is logged in without the gist scope` | `gh auth refresh -s gist` |
| `⚠️ Notion: unsupported_tag …` | A tag Notion doesn't know was kept as text. Escape it as `\<tag>`. |
| `Markdown errors blocked parsing` | The doc isn't valid Notion-flavored Markdown. Nothing was saved. See [notion-markdown.md](https://github.com/jakobluthman95/dogumentor/blob/main/skills/dogumentor/notion-markdown.md). |
| A review never reaches the agent | Agents fetch reviews when they check. Ask the agent to check its Dogumentor reviews, or pick a target under **Send to** that delivers. See [Agents](agents.md). |
| The agent says the Dogumentor app didn't start | Install the app into Applications, or set `DGM_DESKTOP_APP`. |
| Anything else | Run `dgm doctor`. |

# ⚙️ Configuration

Dogumentor reads `~/.config/dogumentor/.env` (or `$XDG_CONFIG_HOME/dogumentor/.env`) on start. Real environment variables take priority over the file. All settings are optional.

- **`dgm init`** creates or updates the file interactively. Tokens are typed hidden and checked, and the previous file is backed up to `.env.bak`.
- **`dgm init --edit`** opens it in `$EDITOR`.

| Variable | Default | Effect |
|---|---|---|
| `DGM_DIR` | `~/dev/md` | The docs folder |
| `NOTION_API_TOKEN` | unset | Talk to Notion with this token instead of `ntn` |
| `GITHUB_TOKEN` | unset | Create gists with this token instead of `gh` |
| `DGM_ENV_FILE` | unset | Read settings from this file instead |
| `DGM_REPOS_DIR` | `~/dev` | Where `dgm signals` finds your local clones |
| `DGM_DESKTOP_APP` | unset | The desktop app to start for reviews, if it isn't in Applications |

## Keeping the settings file somewhere else

Point `DGM_ENV_FILE` at it from your shell profile:

```sh
echo 'export DGM_ENV_FILE=~/dev/dogumentor/.env' >> ~/.zshrc && source ~/.zshrc
```

- It has to be set in your shell; Dogumentor can't read it from inside a settings file.
- If it's set, the file must exist, otherwise Dogumentor stops instead of running without your settings.
- An agent working in that folder can read the file unless your agent blocks `.env` files (for example `Read(**/.env)` in Claude Code's deny list).

## Files Dogumentor keeps in the docs folder

| File | Holds |
|---|---|
| `.notion.json` | Which Notion pages Dogumentor created, and their sync state |
| `.share.json` | Which gists Dogumentor created |
| `.notion/` | The last pushed version of each page, for diffs |
| `.dogumentor/history/` | Earlier versions of each doc (last 7 days in full, then one per day, at most 200) |
| `.dogumentor/reviews/` | Reviews made in the desktop app |

Don't edit these by hand.

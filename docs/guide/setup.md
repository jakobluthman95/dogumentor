# 🚀 Setup

Install Dogumentor, connect what you need, and check it works. Only the first step is required: viewing, finding, checking and writing docs work fully offline.

## Requirements

- **macOS or Linux** (Intel or ARM). That's all you need to view, find, check and write docs.
- **`git`** (optional): used by `dgm share` to upload images, for diffs (`dgm notion diff`, `dgm skill diff`), by `dgm signals`, and by `dgm new` to fill in the repo and branch.
- **To publish** (optional): a Notion token *or* the `ntn` CLI for `dgm notion`, and a GitHub token *or* the `gh` CLI for `dgm share`. See [Notion](notion.md) and [Sharing](sharing.md).

## 1. Install Dogumentor

Pick one:

- **Install script (recommended):** downloads the right prebuilt binary from the [latest release](https://github.com/jakobluthman95/dogumentor/releases/latest), checks its checksum and puts it in `~/.local/bin`:

  ```sh
  curl -fsSL https://raw.githubusercontent.com/jakobluthman95/dogumentor/main/install.sh | sh
  ```

  `DGM_VERSION=v0.1.0` installs a specific version, and `DGM_INSTALL_DIR=…` installs somewhere else. You can [read the script](https://github.com/jakobluthman95/dogumentor/blob/main/install.sh) first.

- **With Go:** `go install github.com/jakobluthman95/dogumentor@latest` (installs into `~/go/bin`).
- **From source:** `git clone https://github.com/jakobluthman95/dogumentor.git ~/dev/dogumentor && cd ~/dev/dogumentor && make install`.

`dgm --version` shows what you have. The docs folder (`~/dev/md`) and a welcome doc are created the first time you run `dgm`.

If the shell says `dgm: command not found`, put the install folder on your `PATH`:

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc
```

## 2. Run the setup

```sh
dgm init
```

It asks for the docs folder, then whether to connect Notion and GitHub. **Both are optional:** answer no and Dogumentor works fully without them.

- Connecting uploads nothing. It only makes `dgm notion push` and `dgm share` possible later, one doc at a time, and every push or share asks first.
- If you answer yes, paste a token (checked right away) or use the `ntn` / `gh` CLI. If one of those CLIs is already logged in, init says so.

It writes `~/.config/dogumentor/.env`, readable only by you. Run it again any time, or use `dgm init --edit` to open the file in your editor. See [Configuration](configuration.md).

## 3. Connect your agent

```sh
dgm skill install                  # teaches the agent where docs go and how to publish safely
dgm mcp install --client cursor    # optional: reviews in the desktop app and doc search as tools
```

See [Agents](agents.md) for other agents and the safety settings.

## The desktop app (optional)

1. Download `Dogumentor-macos.zip` from the [latest release](https://github.com/jakobluthman95/dogumentor/releases/latest) and unzip it.
2. Move `Dogumentor.app` to **Applications**.
3. Open it. The app isn't signed by Apple, so macOS blocks it the first time. Go to **System Settings → Privacy & Security**, scroll to the message about Dogumentor and click **Open Anyway**. You only do this once per version.

The app runs on Apple silicon and Intel Macs. It uses the same docs folder and settings as `dgm`, so install `dgm` too: agents need it, and the app's **Setup** page checks for it.

## 4. Check everything

```sh
dgm doctor
```

It's read-only. It checks the settings file, the docs folder, Notion and GitHub access, `git` and the installed skill. `✓` is fine, `·` is information (for example "not set up (optional)"), and `✗` means something is set up but broken. The desktop app shows the same checks under **Setup**.

## Updating

Run the install command again (or `go install …@latest`, or `git pull && make install`), download the app again if you use it, then update the skill:

```sh
dgm skill install
```

It updates a skill it installed earlier. If you changed the skill since, it refuses and points you to `dgm skill diff`. Your settings and your docs are never touched by an update.

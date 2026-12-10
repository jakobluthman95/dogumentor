# 🖥️ The desktop app

A macOS app over the same docs folder, settings, Notion and share state as the terminal. Everything it does can also be done with `dgm` commands. To install it, see [Setup](setup.md#the-desktop-app-optional).

The left edge has a thin **rail** with the app's three parts: **Docs**, **Plan review** and **Code review** (⌘1, ⌘2, ⌘3). Plan review holds the plans and docs your agents send you, split into **Open** (waiting for you, or being revised) and **Approved**, with dismissed ones folded away at the bottom. Each plan or doc is one row: rounds of the same plan are grouped under it (press › to list them), and the row opens the approved round, or the latest one while it's still open. Code review holds your projects (git repos or plain folders) and their changes. The sidebar next to it shows the part you picked. A badge on the rail counts what's waiting for you, and when an agent sends you a plan, a doc or code to review, the app switches to the right part by itself. Setup, Settings and Help sit at the bottom of the rail.

The app is dark by default. **Settings → Appearance** switches to light or to your system's setting.

## Reading

- **File tree** (under **Docs**): every Markdown doc in the docs folder. ✓ means synced to Notion, ● changed since the last push, 🔗 shared by link. Filter with the box at the top.
- **Preview:** the rendered doc. It updates by itself when the doc is saved, by you or an agent.
- **Images:** click one to open it full size. Pinch or ⌘-scroll to zoom, drag to move, double-click to switch between fitted and actual size, and Esc to close. An image that's also a link opens the link; ⌥-click zooms it instead.
- **History:** every saved version of a doc, kept for you automatically. Open one to read it or compare it with the current doc. History starts when Dogumentor first opens a doc, and a version is saved each time the file changes while the app is running.
- **⋯** (at the right of the bar above the doc) holds the rest: open in your editor, reveal in Finder, open in Notion, and the publishing actions when the window is too narrow to show them.

## Publishing

- **Publish / Push** sends the doc to Notion, after showing what will change. See [Notion](notion.md).
- **Notion diff** compares the doc with what's on Notion, side by side.
- **Share link** turns the doc into a secret link. See [Sharing](sharing.md).

These buttons only show once Notion or GitHub is set up (or the doc is already published or shared). Until then, ⋯ → **Set up publishing…** explains how.

Every write goes through the same checks as the terminal commands, and the app refuses if the doc, the page or the share changed while you were looking.

## Reviewing

Comment on passages of a doc or a plan and send the comments to your coding agent.

1. Press **Review** on a doc (or open a plan an agent sent you, under **Plan review**).
2. Select text and press **Comment**. Comments stay pinned to their passage and are saved until you send them.
3. Add an overall note if you like, then **Request changes**. For a plan, **Approve** lets the agent start.

- **Images:** paste a screenshot into a comment, or press **Image** to pick files. The agent gets them with your comments.
- **Send to** picks the agent: any agent, one that's connected, a recent agent session or an agent in Orca. It also says how the review arrives.
- **History** sits next to your comments while you review, so you can look at earlier versions without leaving the review.
- **Revised plans** highlight what changed since the round you commented on. Alt+↑/↓ jumps between changes, and your earlier comments show whether their passage changed.
- **A doc you reviewed** shows the same highlights once the agent has edited it.

See [Agents](agents.md) to connect an agent.

## Code review

Review your code changes before a pull request exists, or bring in the comments reviewers left on one, and send them to your agent.

1. In **Code review** (on the rail), press **+** next to **Projects** and pick a repo, a project folder that isn't a git repo, or a folder of repos: Dogumentor finds the repos inside it and you tick the ones you want. Projects your agents worked in recently show under **Suggested**.
2. Open a repo. It's compared with its **base branch**, the way a pull request is: your commits, uncommitted edits and new files.
   - Which base is used is shown next to the branch, with the reason. The open pull request's base comes first, then the base you picked for this branch, then the rules under **Settings**, then the default branch.
   - Pick another base in the list; it's remembered for the branch.
3. Scroll through the changed files, or pick one in the file tree.
4. Hover a line number and click **+** to comment. Select several lines first to comment on all of them. Paste a screenshot into the comment, or press **Image**, to attach images.
5. **With an open pull request:** reviewers' comments show between the lines, marked resolved or outdated. Tick **Include in my review** for the ones to pass on, and the review summaries in the file list.
6. **Request changes** sends everything to the agent you pick in **Send to**, each comment with its file, lines and code.

When an agent asks for a code review itself (`review_code`), the app opens it. After the agent's fix, files show **Changed since your review**, so you can see just what it changed.

### Folders that aren't git repos

A plain project folder has no base branch to compare with, so Dogumentor compares it with a **snapshot** of its files instead:

- The snapshot is taken by itself when you add the folder, and again when you approve a plan an agent made for it. The review then shows exactly what changed since.
- **New snapshot** at the top makes the current files the new starting point.
- Hidden folders, `node_modules`, build output and anything in a `.gitignore` or `.dogumentorignore` are skipped. Folders with more than 5,000 files (or 100 MB) can't be tracked.
- Branches, pull requests and base-branch rules don't apply, so they're hidden.

Snapshots are kept in `~/.config/dogumentor/snapshots/`.

Nothing is written to the repo or to GitHub: the review only reads. Your choices are stored in `~/.config/dogumentor/settings.json`, and a branch's base in the repo's local git config.

## Settings

A code review compares your branch with the branch it will be merged into. Dogumentor works that out by itself: the pull request's target branch, then a base you picked earlier for the branch, then the rules in **Settings**, then the repo's main branch.

Rules are only needed in repos where different kinds of branches merge into different places. For example, in a monorepo where auth-client branches merge into `auth/staging`: "branch name contains `auth-client` → compare with `auth/staging`". **Suggest rules** proposes them from the repo's merged pull requests.

## Setup and help

- **First start:** a short setup chooses the docs folder, installs the `dgm` command from the app, connects your agents and explains publishing. Run it again from **Settings → General → Run setup again**.
- **Updates:** when a new release is out, **Update to v…** appears at the top of the window and installs it, `dgm` included. **Settings → Updates** checks right away.
- **Setup** shows the same checks as `dgm doctor`, installs or updates `dgm`, and connects agents with one click: their instructions, tools and hooks. Each agent shows what it gets, as in [Agents](agents.md).
- **Help** opens these guides. In the terminal, `dgm help <topic>` shows them too.

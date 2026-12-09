# 🖥️ The desktop app

A macOS app over the same docs folder, settings, Notion and share state as the terminal. Everything it does can also be done with `dgm` commands. To install it, see [Setup](setup.md#the-desktop-app-optional).

## Reading

- **File tree:** every Markdown doc in the docs folder. ✓ means synced to Notion, ● changed since the last push, 🔗 shared by link. Filter with the box at the top.
- **Preview:** the rendered doc. It updates by itself when the doc is saved, by you or an agent.
- **History:** every saved version of a doc, kept for you automatically. Open one to read it or compare it with the current doc.

## Publishing

- **Publish / Push** sends the doc to Notion, after showing what will change. See [Notion](notion.md).
- **Notion diff** compares the doc with what's on Notion, side by side.
- **Share link** turns the doc into a secret link. See [Sharing](sharing.md).

Every write goes through the same checks as the terminal commands, and the app refuses if the doc, the page or the share changed while you were looking.

## Reviewing

Comment on passages of a doc or a plan and send the comments to your coding agent.

1. Press **Review** on a doc (or open a plan an agent sent you).
2. Select text and press **Comment**. Comments stay pinned to their passage and are saved until you send them.
3. Add an overall note if you like, then **Request changes**. For a plan, **Approve** lets the agent start.

- **Send to** picks the agent: any agent, one that's connected, a Claude Code session or an agent in Orca. It also says how the review arrives.
- **Revised plans** highlight what changed since the round you commented on. Alt+↑/↓ jumps between changes, and your earlier comments show whether their passage changed.
- **A doc you reviewed** shows the same highlights once the agent has edited it.

See [Agents](agents.md) to connect an agent.

## Code review

Review your code changes before a pull request exists, or bring in the comments reviewers left on one, and send them to your agent.

1. Under **Code** in the sidebar, press **+** and pick a repo, or a folder: Dogumentor finds the repos inside it and you tick the ones you want. Repos your agents worked in recently show under **Suggested**.
2. Open a repo. It's compared with its **base branch**, the way a pull request is: your commits, uncommitted edits and new files.
   - Which base is used is shown next to the branch, with the reason. The open pull request's base comes first, then the base you picked for this branch, then the rules under **Settings**, then the default branch.
   - Pick another base in the list; it's remembered for the branch.
3. Click a file and read the changes side by side (or inline).
4. Hover a line number and click **+** to comment. Select several lines first to comment on all of them.
5. **With an open pull request:** reviewers' comments show between the lines, marked resolved or outdated. Tick **Include in my review** for the ones to pass on, and the review summaries in the file list.
6. **Request changes** sends everything to the agent you pick in **Send to**, each comment with its file, lines and code.

When an agent asks for a code review itself (`review_code`), the app opens it. After the agent's fix, files show **Changed since your review**, so you can see just what it changed.

Nothing is written to the repo or to GitHub: the review only reads. Your choices are stored in `~/.config/dogumentor/settings.json`, and a branch's base in the repo's local git config.

## Settings

A code review compares your branch with the branch it will be merged into. Dogumentor works that out by itself: the pull request's target branch, then a base you picked earlier for the branch, then the rules in **Settings**, then the repo's main branch.

Rules are only needed in repos where different kinds of branches merge into different places. For example, in a monorepo where auth-client branches merge into `auth/staging`: "branch name contains `auth-client` → compare with `auth/staging`". **Suggest rules** proposes them from the repo's merged pull requests.

## Setup and help

- **Setup** shows the same checks as `dgm doctor`, and connects agents with one click.
- **Help** opens these guides. In the terminal, `dgm help <topic>` shows them too.

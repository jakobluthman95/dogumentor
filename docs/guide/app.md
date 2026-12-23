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
- **Your comments** are listed in the review panel, where each can be edited or deleted; **Remove all** clears them (the overall note stays).
- **Send to** picks the agent: any agent, one that's connected, a recent agent session or an agent in Orca. A new session you haven't written in yet comes first, then the other agents that are open now. Sessions show their title, or your latest message when they have none, if the agent keeps one Dogumentor can read (otherwise "Untitled session"), with the folder, the agent and when they were last active. It also says how the review arrives: sessions marked "right away" get it at once (see [Agents](agents.md#reviews-that-arrive-right-away)).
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
4. Hover a line number and click **+** to comment. Select several lines first to comment on all of them. Paste a screenshot into the comment, or press **Image**, to attach images. The bin next to a comment deletes it; **N comments** at the bottom opens the list of all your comments, where you can edit or delete each one, or **Remove all**.
5. **With an open pull request:** reviewers' comments show between the lines, marked resolved or outdated. Tick **Include in my review** for the ones to pass on, and the review summaries in the file list.
6. Click **Send my comments…**, which shows once you've written a comment. **Request changes** then sends everything to the agent you pick in **Send to**, each comment with its file, lines and code.

When an agent asks for a code review itself (`review_code`), the app opens it and says that the agent is waiting. Comment as usual, or click **Answer the agent…** and pick **Looks good**. After the agent's fix, files show **Changed since your review**, so you can see just what it changed.

### Component previews

Changed Vue and React components get **Generate preview** in their file header. It shows the old and the new version side by side, each running for real: Dogumentor builds them with your project's own Vite or Nuxt and its installed packages. No agent is involved, and nothing is written to your repo. The first preview of an app takes a few seconds to start.

- **What can be previewed:** `.vue`, `.jsx` and `.tsx` files that a Vite or Nuxt app in the repo builds, also in a shared package the app uses. The project's packages must be installed. Other UI files say **No preview**; hover it for the reason. Plain `.html` files show as they are.
- **Several components in one file** show as tabs.
- **Width and theme:** 360, 768 or 1280 px, or fit to the window; light, dark or the app's default. Hover, clicks and inputs work.
- **Props:** the side panel lists the component's props, read from its types. Required ones start with a sample value; change any of them and both versions update. If nothing shows, **Configure preview inputs** helps you find values that render something.
- **Cases** are states you want to come back to, such as "empty" or "long name". Each has its own props and route. **Record clicks** adds the clicks that lead to a state, such as an open menu. Cases are saved for the next time.
- **Data:** a preview doesn't call your backend. Requests with a type in the code get a sample answer, and others an empty one, so parts that need real data may look empty.
- **Setup file:** components often need something around them, such as providers, plugins or a container with a width. Dogumentor writes a first version from your app's entry file and keeps it in its own folder. If a component doesn't render as it does in the app, **Edit** the file, or choose **Write with agent** to have an agent do it.
- **Accessibility:** each preview is checked too; see below.

### Accessibility

UI files are checked in two ways, and the file's header sums both up in one indicator: a spinner while a check runs, ✓ when nothing was found, or the number of problems (red when some are new). Hover it for both parts; click it for the details.

- **In the code,** always, without a preview or an agent: images without `alt`, clicks the keyboard can't reach, fields without a label, buttons and links without a name, unknown roles and ARIA attributes, positive `tabindex`, `autofocus`, and focusable elements hidden with `aria-hidden`. Only changed lines count. Values from code (`:alt="user.name"`) count as present. Each problem shows its line, with **Comment** to put it in your review.
- **In the preview,** with your project's real CSS: axe-core, plus a few rules of Dogumentor's own, checks the component in every case, at the width you're looking at (tick **Every width** for 360, 768 and 1280 px). This adds what the code can't show, such as contrast, target size and names worked out from the final markup. The old version is only checked when the new one has problems, to tell new problems from ones that were there before.
- **While the preview is open:** one check runs at a time, and the header shows its progress. Closing the preview stops its checks and, a few seconds later, the preview server; the next preview starts a new one.
- **Results are kept** until the file, the preview or your accessibility settings change, also across restarts. They're cleared when you send the project's review, and after 30 days.

In the preview's **Accessibility** panel:
- **Rules that failed** lists every rule that found something, new or not, with a link to what it means.
- **Show** on a problem switches the preview to the case and width it was found in and outlines it in red.
- **Watch** (while checking) and **Replay** (afterwards) open the check viewer: the page part by part, with the part being checked outlined in blue and problems in red. Click any element, in the page or the list, to see every rule it was checked against and how it came out; elements no rule applies to say so.

Under **Settings → Accessibility**, pick the WCAG version and level, turn on best-practice or experimental axe rules, choose whether previews are checked when they open and whether problems from before the change are shown, and set any of the rules (axe-core's and Dogumentor's) to off, note or warning.

Not checked automatically: focus order and what a screen reader announces. Check those by hand with the keyboard and VoiceOver.

### Review requests

**Review requests** sits above **Projects** in Code review. It lists the pull requests that ask you for a review, so you can review them in Dogumentor, with an agent's help if you like.

- **It needs the GitHub CLI.** Review requests, importing pull requests and agent PR reviews work only through the `gh` CLI. A `GITHUB_TOKEN` isn't enough, even though sharing by link works with one. Install it with `brew install gh`, then run `gh auth login`. Until then the section says **Needs the GitHub CLI** and nothing is checked, so you get no errors. **Settings → Review requests → Check again** looks again. The app also looks at launch, and again whenever GitHub refuses its login.
- **Only the repos and branches you choose.** In **Settings → Review requests**, add repos as `owner/name` (your projects' repos are offered). For each repo you can list the branches its PRs are to be merged into, such as `main` or `release/*`. Leave them empty for every PR. Nothing is checked until you add a repo.
- **Checked every few minutes** (10 by default; set it in Settings). A new request shows here and, unless you turn it off, as a desktop notification. Clicking the notification opens it. **Send a test** checks that notifications reach you. macOS asks once whether Dogumentor may send them.
- **Not opened yet:** a blue dot and a bold title mark requests you haven't opened in Dogumentor. They come first, and the number on the **Code review** icon counts them. Hover the icon to see what the number stands for.
- **Import a pull request** by clicking it, or with the import button next to the heading (paste a link or `owner/name#123`). Dogumentor checks it out in a worktree of its own, made from your local clone under Projects, so your own checkout and uncommitted work aren't touched. It's then compared with the branch it's to be merged into, and reviewers' comments show between the lines as usual. **Update to latest commit** fetches it again, and **Remove worktree** deletes the worktree.

### Agent review

**Agent review** in the code review header opens a panel where an agent reviews the changes. It works for an imported pull request or for any branch.

1. **Start review** first runs Dogumentor's own checks on the added lines (leftover debug output, focused tests, conflict markers, things that look like secrets, `.env` files, switched-off type or lint checks, new TODOs, a manifest changed without its lock file, code without tests, and accessibility problems in UI files). Add anything the agent should focus on, and pick a running session or an agent in Orca. **Copy the request** lets you paste it into any agent. Pick a session that didn't write the code, since an agent easily misses its own mistakes. Sessions that work in the same repo, and so may be the author, are marked in the list, and Dogumentor warns you when you pick one.
2. Dogumentor prepares a **context folder** for the agent:
   - **The files:** which files to review, and the ones left out (lock files, snapshots, minified, generated and binary files).
   - **Review instructions:** `.github/copilot-instructions.md`, `.github/instructions/*.instructions.md` with the paths in their `applyTo`, `CONTRIBUTING.md`, and the agents' instruction files at the repo root and in the changed files' folders. They're taken from the base branch, so a pull request can't change the rules it's reviewed by.
   - **For a pull request:** its description, earlier comments with the status of each discussion, and the CI results.
   - **Your instructions** for the repo, if you set them (see below).
   - **Earlier reviews of the branch:** what they found, and what you decided.
3. **Progress** shows which phase the agent is in: reading instructions, review in progress (with how many files it has covered), summarizing the verdict, and done.
4. The agent first calls `start_review`, which hands it every instruction in the order to follow them: your note for this review, your instructions for the repo, what you decided in earlier reviews of the branch, then the repo's own files and Dogumentor's **review guide** together. The repo's files add what's specific to the project, and the guide covers the rest. If those two contradict each other, the repo's files decide what the code should look like, and the guide decides how to review and report. The panel shows the step it's on and each check it reports; if it reports nothing for a while, the panel says so. By the guide:
   - every file to review ends up reviewed, or skipped with a reason
   - bugs come first
   - only problems it's certain of
   - nothing people already raised
   - failed checks are explained when the change caused them
   - nothing is changed or posted

   You don't have to wait in its chat.
5. **What the agent checked** grows as it works. Hover a step for what it checked, why and how, and click it to jump to the file.
6. **The verdict** has:
   - **A recommendation:** approve, approve with suggestions, needs a closer look, or changes needed.
   - **Reviewed by its author**, if the agent says it wrote some of the changes itself.
   - **An overview** of what the change does.
   - **The risk** (low, medium or high), with its reason.
   - **The findings.** Each has a severity (critical to low), the lines it's about highlighted, why it matters, when it goes wrong and how to fix it. Findings outside the changed lines are marked.
   - **Coverage:** how many files were reviewed, and any skipped with why.
   - **The agent's call** on each of Dogumentor's own checks.
7. **Apply change** on a suggested fix writes it into the worktree and shows the file with the change highlighted. Pick **Looks right**, or **Undo**. An applied fix resolves its finding. Findings without a ready-made change say why, and have **Ask an agent to fix…** instead: it sends the finding to a session you pick, with a note if you like. When the agent is done, choose **Review the changes**.
8. **Resolve** a finding when you're done with it. The arrow next to it has **Resolve with comment** and **Resolve as not needed**. A critical or high finding needs a comment, unless you applied its suggested fix. After a comment, Dogumentor asks whether to add your explanation to the repo's review instructions, so agents don't report the same thing again. You choose what the rule covers (only this problem, or for example all accessibility problems) and where (the file, its folder, the app or the whole repo), and see exactly where the text goes before anything is saved. If the repo has no instructions yet, Dogumentor offers to create them on top of its review guide. **Edit rule** changes a rule you added. **Reopen** brings a finding back; its rule stays until you remove it, and resolving with a new comment updates it.
9. **For a person to check** lists what the agent couldn't confirm itself. Tick each one when you've checked it. Unticked checks stay in later reviews of the branch, also when the agent recommends approval.
10. **Copy summary**, once approval is recommended, copies the review as Markdown to paste into the pull request yourself. Resolved findings are left out. Nothing is posted on GitHub.

**Where the review stands:** each branch has one ongoing review. The card at the top of the panel shows its status and the next step:

| Status | What it means | Next step |
|---|---|---|
| **Findings left** | Some findings aren't resolved yet | **Next finding** jumps to the next one |
| **Checks left for you** | The agent said "needs a closer look", and its checks aren't ticked yet | Tick them in the list below the card |
| **Files changed since the review** | You changed code the agent hasn't seen | **Review the changes** |
| **Approval recommended** | Nothing is left to deal with, and nothing has changed since | **Copy summary** |

- **The approval is recorded** for exactly that version of the code. Open the panel again without changing anything, and it still recommends approval, with no new review needed. **Review again anyway** starts one if you want it.
- **What counts as a change:** any edit to a reviewed file, or a new changed file. Fixes you apply from the review don't count, and neither does committing.
- **Review the changes** sends only the files that changed. Open findings in the other files stay in the list. **Review everything again** sends all files.
- **The agent knows the history.** It gets the earlier findings with your comments, and is told not to report the resolved ones again unless the code has changed so that your reason no longer holds.

**Your instructions for a repo:** in **Settings → Code review**, each repo has **Agent review instructions** (also reachable from the Agent review panel). **Build from the template** asks about the project, what matters most, security and privacy, conventions, accessibility, performance, tests, areas that need extra care, what not to report, and what should block a merge. Each field says how it changes the review. Dogumentor fills its template with your answers, and you can edit the result under **Active instructions**. They're kept per GitHub repo (`~/.config/dogumentor/review/repos/`), so a project and the pull requests you import from it share them, and they come before the repo's own instruction files and the review guide.

**Change how agents review** in **Settings → Review requests → Customize the guide**. It makes your own copy of the guide (`~/.config/dogumentor/review/code-review.md`) and opens it. Agents get your copy from then on, and **Use the bundled guide** goes back. Keep the verdict's field names, since Dogumentor checks the verdict against them.

### Folders that aren't git repos

A plain project folder has no base branch to compare with, so Dogumentor compares it with a **snapshot** of its files instead:

- The snapshot is taken by itself when you add the folder, and again when you approve a plan an agent made for it. The review then shows exactly what changed since.
- **New snapshot** at the top makes the current files the new starting point.
- Hidden folders, `node_modules`, build output and anything in a `.gitignore` or `.dogumentorignore` are skipped. Folders with more than 5,000 files (or 100 MB) can't be tracked.
- Branches, pull requests and base-branch rules don't apply, so they're hidden.

Snapshots are kept in `~/.config/dogumentor/snapshots/`.

Nothing is written to the repo or to GitHub: the review only reads. Your choices are stored in `~/.config/dogumentor/settings.json`, and a branch's base in the repo's local git config.

## Whiteboards

**Whiteboards** in the rail (⌘4) holds Excalidraw boards that you and your agents both draw on.

- **New whiteboard** opens a blank board. Until you **Save** it to the docs folder, it's a draft: kept as you draw, also across restarts, and listed under **Unsaved** for 30 days after you last open it.
- **Saved boards** are `.excalidraw` files in the docs folder, next to your docs, so they also open in excalidraw.com and other Excalidraw tools. Changes save by themselves.
- **Mermaid:** the toolbar's extra tools include **Mermaid to Excalidraw**, which turns a flowchart, sequence or class diagram into shapes you can edit.
- **Export** as PNG (also transparent, dark or at 2×), SVG or an `.excalidraw` file, or copy the board as an image.
- **Add to doc** puts an image of the board in a doc (PNG works in Notion), in the folder named after the doc. The image is exported again when the board changes, so the doc, its Notion page and its shared link stay current.
- **Send to agent** gives the board to an agent session with a note, such as "tidy this up" or "turn this into a plan". It arrives the same way reviews do.
- **Agents** can make boards, from Mermaid or from shapes, and look at and change them (see [Agents](agents.md#the-mcp-server)). If you have the board open, their changes show up as they make them and merge with yours; an agent's change is only turned back when you changed the same shapes since it last looked. They can only change boards made through Dogumentor, and can open a board (or a doc) in the app when they have something for you to look at.
- Everything stays on your computer: the editor and its fonts are part of the app, and Excalidraw's sharing and collaboration links are off.

## Settings

A code review compares your branch with the branch it will be merged into. Dogumentor works that out by itself: the pull request's target branch, then a base you picked earlier for the branch, then the rules in **Settings**, then the repo's main branch.

Rules are only needed in repos where different kinds of branches merge into different places. For example, where hotfix branches merge into `release`: "branch name contains `hotfix` → compare with `release`". **Suggest rules** proposes them from the repo's merged pull requests.

## Setup and help

- **First start:** a short setup chooses the docs folder, installs the `dgm` command from the app, connects your agents and explains publishing. Run it again from **Settings → General → Run setup again**.
- **Updates:** when a new release is out, **Update to v…** appears at the top of the window and installs it, `dgm` included. **Settings → Updates** checks right away.
- **Setup** shows the same checks as `dgm doctor`, installs or updates `dgm`, and connects agents with one click: their instructions, tools and hooks. Each agent shows what it gets, as in [Agents](agents.md).
- **Help** opens these guides. In the terminal, `dgm help <topic>` shows them too.

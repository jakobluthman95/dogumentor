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
- **Send to** picks the agent: any agent, one that's connected, a recent agent session or an agent in Orca. It also says how the review arrives: sessions marked "right away" get it at once (see [Agents](agents.md#reviews-that-arrive-right-away)).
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
6. **Request changes** sends everything to the agent you pick in **Send to**, each comment with its file, lines and code.

When an agent asks for a code review itself (`review_code`), the app opens it. After the agent's fix, files show **Changed since your review**, so you can see just what it changed.

### Component previews

UI files (Vue, Svelte, JSX/TSX, Astro, HTML and other templates) get **Generate preview** in their header. It asks your agent to describe the changed components: a running session that takes messages right away (see [Agents](agents.md#reviews-that-arrive-right-away)), an agent in Orca, or any agent with **Copy the request**; the button shows **View preview** once it has. **Regenerate** next to it asks for a new one (it says **Update** when the file changed after the preview was made). Previews are only made when you ask: Dogumentor refuses a preview from an agent unless you used **Generate preview** for that file in the last two hours.

- **The component that changed, whole:** a label added inside a time slot shows the whole time slot with the label in place, not the label alone, and not the page around it. Its states (such as selected or loading) are cases you switch between. Separate components show as tabs, and components that affect each other show together.
- **Old and new side by side,** with your project's own Tailwind and CSS (from its `node_modules`, nothing extra installed). Switch the width (360, 768 or 1280 px, scaled down to fit the window with the proportions kept, or fit to the window), light or dark, and the states the agent described; hover, clicks and inputs work. Data such as names, times and prices is made up; text from translation files is the project's own (English when the project has it), and the styles and structure come from the code.
- **Checked against the source:** classes that aren't in the code, elements or accessibility attributes that differ from it, parts of child components that were left out, a page context that differs from the elements around the component in the code, and list items, table rows, options or tabs shown without the parent they need, are listed with **Ask agent to fix**.
- **Components from packages** (such as a form field or a select from a UI library) are rendered too, as the package draws them. The agent reads the installed package in `node_modules` and points to the code that creates each element; Dogumentor checks that the code creates that element with those attributes, and that the preview leaves none of them out. **From packages** in the side panel shows each such part as checked against its package, or not checked (when the agent couldn't point to the code, or the package isn't installed).
- **Accessibility:** each preview is checked too; see below.
- **Images:** pictures from your project's files (logos, illustrations) show as they are. Content that comes from data, such as avatars and pet photos, shows as sample images, since previews never load anything from the internet.
- Plain `.html` files preview without an agent.

### Accessibility

UI files are checked in two ways, and the file's header sums both up in one indicator: a spinner while a check runs, ✓ when nothing was found, or the number of problems (red when some are new). Hover it for both parts; click it for the details.

- **In the code,** always, without a preview or an agent: images without `alt`, clicks the keyboard can't reach, fields without a label, buttons and links without a name, unknown roles and ARIA attributes, positive `tabindex`, `autofocus`, and focusable elements hidden with `aria-hidden`. Only changed lines count. Values from code (`:alt="pet.name"`) count as present. Each problem shows its line, with **Comment** to put it in your review.
- **In the preview,** with your project's real CSS: axe-core, plus a few rules of Dogumentor's own, checks the page in every state the agent described, at the width you're looking at (tick **Every width** for 360, 768 and 1280 px). This adds what the code can't show, such as contrast, target size and names worked out from the final markup. The old version is only checked when the new one has problems, to tell new problems from ones that were there before.
- **While the preview is open:** one check runs at a time, and the header shows its progress. Closing the preview stops its checks and, a few seconds later, the preview server; the next preview starts a new one.
- **Results are kept** until the file, the preview or your accessibility settings change, also across restarts. They're cleared when you send the project's review, and after 30 days.

In the preview's **Accessibility** panel:
- **Rules that failed** lists every rule that found something, new or not, with a link to what it means.
- **Show** on a problem switches the preview to the state and width it was found in and outlines it in red.
- **Watch** (while checking) and **Replay** (afterwards) open the check viewer: the page part by part, with the part being checked outlined in blue and problems in red. Click any element, in the page or the list, to see every rule it was checked against and how it came out; elements no rule applies to say so.

Under **Settings → Accessibility**, pick the WCAG version and level, turn on best-practice or experimental axe rules, choose whether previews are checked when they open and whether problems from before the change are shown, and set any of the rules (axe-core's and Dogumentor's) to off, note or warning.

Not checked automatically: focus order and what a screen reader announces. Check those by hand with the keyboard and VoiceOver.

### Review requests

**Review requests** sits above **Projects** in Code review. It lists the pull requests that ask you for a review, so you can review them in Dogumentor, with an agent's help if you like.

- **It needs the GitHub CLI.** Review requests, importing pull requests and agent PR reviews work only through the `gh` CLI. A `GITHUB_TOKEN` isn't enough, even though sharing by link works with one. Install it with `brew install gh`, then run `gh auth login`. Until then the section says **Needs the GitHub CLI** and nothing is checked, so you get no errors. **Settings → Review requests → Check again** looks again. The app also looks at launch, and again whenever GitHub refuses its login.
- **Only the repos and branches you choose.** In **Settings → Review requests**, add repos as `owner/name` (your projects' repos are offered). For each repo you can list the branches its PRs are to be merged into, such as `main` or `release/*`. Leave them empty for every PR. Nothing is checked until you add a repo.
- **Checked every few minutes** (10 by default; set it in Settings). A new request shows here and, unless you turn it off, as a desktop notification. Clicking the notification opens it. **Send a test** checks that notifications reach you. macOS asks once whether Dogumentor may send them.
- **Import a pull request** by clicking it, or with the import button next to the heading (paste a link or `owner/name#123`). Dogumentor checks it out in a worktree of its own, made from your local clone under Projects, so your own checkout and uncommitted work aren't touched. It's then compared with the branch it's to be merged into, and reviewers' comments show between the lines as usual. **Update to latest commit** fetches it again, and **Remove worktree** deletes the worktree.

### Agent review

**Agent review** in the code review header opens a panel where an agent reviews the changes. It works for an imported pull request or for any branch.

1. **Start review** first runs Dogumentor's own checks on the added lines (leftover debug output, focused tests, conflict markers, things that look like secrets, `.env` files, switched-off type or lint checks, new TODOs, a manifest changed without its lock file, code without tests, and accessibility problems in UI files). Add anything the agent should focus on, and pick a running session or an agent in Orca. **Copy the request** lets you paste it into any agent. Pick a session that didn't write the code, since an agent easily misses its own mistakes. Dogumentor warns you when a session works in the same repo and so may be the author.
2. Dogumentor prepares a **context folder** for the agent:
   - **The files:** which files to review, and the ones left out (lock files, snapshots, minified, generated and binary files).
   - **Review instructions:** `.github/copilot-instructions.md`, `.github/instructions/*.instructions.md` with the paths in their `applyTo`, `CONTRIBUTING.md`, and the agents' instruction files at the repo root and in the changed files' folders. They're taken from the base branch, so a pull request can't change the rules it's reviewed by.
   - **For a pull request:** its description, earlier comments with the status of each discussion, and the CI results.
   - **Your instructions** for the repo, if you set them (see below).
3. **Progress** shows which phase the agent is in: reading instructions, review in progress (with how many files it has covered), summarizing the verdict, and done.
4. The agent first calls `start_review`, which hands it every instruction in the order to follow them: your note for this review, your instructions for the repo, then the repo's own files and Dogumentor's **review guide** together. The repo's files add what's specific to the project, and the guide covers the rest. If those two contradict each other, the repo's files decide what the code should look like, and the guide decides how to review and report. By the guide:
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
   - **The risk** (low, medium or high), with its reason and any questions only a person can answer.
   - **The findings.** Each has a severity (critical to low), the lines it's about highlighted, why it matters, when it goes wrong and how to fix it. Findings outside the changed lines are marked.
   - **Coverage:** how many files were reviewed, and any skipped with why.
   - **The agent's call** on each of Dogumentor's own checks.
7. **Apply change** on a suggested fix writes it into the worktree and shows the file with the change highlighted. Pick **Looks right**, or **Undo**.
8. **Resolve** a finding when you're done with it. The arrow next to it has **Resolve with comment** and **Resolve as not needed**. After a comment, Dogumentor asks whether to add your explanation to the repo's review instructions, so agents don't report the same thing again. You choose what the rule covers (only this problem, or for example all accessibility problems) and where (the file, its folder, the app or the whole repo), and see exactly where the text goes before anything is saved. If the repo has no instructions yet, Dogumentor offers to create them on top of its review guide. **Edit rule** changes a rule you added. **Reopen** brings a finding back; its rule stays until you remove it, and resolving with a new comment updates it.
9. **Copy as GitHub summary** copies the verdict as Markdown, without the resolved findings, to paste into the pull request yourself. Nothing is posted on GitHub.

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

Rules are only needed in repos where different kinds of branches merge into different places. For example, in a monorepo where mobile branches merge into `mobile/develop`: "branch name contains `mobile` → compare with `mobile/develop`". **Suggest rules** proposes them from the repo's merged pull requests.

## Setup and help

- **First start:** a short setup chooses the docs folder, installs the `dgm` command from the app, connects your agents and explains publishing. Run it again from **Settings → General → Run setup again**.
- **Updates:** when a new release is out, **Update to v…** appears at the top of the window and installs it, `dgm` included. **Settings → Updates** checks right away.
- **Setup** shows the same checks as `dgm doctor`, installs or updates `dgm`, and connects agents with one click: their instructions, tools and hooks. Each agent shows what it gets, as in [Agents](agents.md).
- **Help** opens these guides. In the terminal, `dgm help <topic>` shows them too.

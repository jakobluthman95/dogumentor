---
name: dogumentor
description: Find, write, update, push to Notion or share by secret link the local Markdown documentation kept in the Dogumentor docs folder. Use before starting work on a ticket or change (to find earlier docs with `dgm find`), and whenever documentation, findings, plans, notes or a work summary are written, updated, moved, uploaded to Notion (`dgm notion`), shared by link (`dgm share`) or reviewed in the Dogumentor desktop app (`dgm review`), in any repository. Also use when Dogumentor sends an agent PR review request (a review id starting with `ar-`). Also use before planning, to ask whether the plan should be reviewed in the Dogumentor desktop app.
---

# Dogumentor docs

All documentation lives in one local docs folder, viewed with the `dgm` terminal viewer. Run `dgm --dir` to print its path (default `~/dev/md`, changed with `DGM_DIR`). Don't write docs into the repository you're working in unless the user asks for that.

This file follows the open Agent Skills format (`SKILL.md`). Agents without skill support can read it as plain instructions, for example by referencing it from `AGENTS.md`. `dgm skill diff` shows whether this copy matches the installed dgm version.

## Before you start work: find earlier docs

Earlier docs often already explain the code, decisions and pitfalls behind a new task. Before you start work on a ticket or a change in a repo, search the docs folder:

```sh
dgm find --json --ticket ABC-1234
dgm find --json --repo my-repo fetch headers
```

- Search with the ticket, the repo (and app, `--app`), and 2–4 key terms from the task. Use `--path` for a folder or file you'll change.
- `dgm find` is read-only. Results are ranked, say why they matched, and include each doc's agent index: summary, status, PR and caveats. Docs without an index are matched by text, folder and file name.
- With the MCP tools, `find_docs` runs the same search and also lists matching whiteboards under `boards`, by title, path and the text on them.
- Read the summary and caveats of the top matches, and open the docs that are relevant.
- Tell the user which earlier docs you found and how they affect the plan, for example "ABC-120 notes that the interceptors moved to the API client".

## Agent index (every new doc)

Every new doc starts with an **agent index**: YAML frontmatter that lets agents find and understand the doc without reading all of it. Dogumentor strips it before Notion and gists, shows it as a header in the viewer, and ignores it when deciding whether a doc needs re-pushing.

```yaml
---
ticket: ABC-1234                 # if there is one
repo: my-repo                    # required: repo folder name
apps: [web]                      # monorepo apps or packages involved
type: investigation              # required: investigation | plan | summary | how-to | reference | bug
status: in-progress              # required: in-progress | done | regressed | abandoned | superseded
summary: >                       # required: 1–3 sentences, what was done or found, and how
  Replaced axios with the built-in fetch in the web app; the api package keeps its adapter.
keywords: [axios, fetch]         # required: terms someone would search for
paths: [packages/http]           # key files or folders changed or studied
branch: abc-1234-remove-axios
pr: 42                           # number or URL, once there is one
caveats:                         # what future work must know
  - Interceptors moved to the API client
related: [ABC-98]                # tickets or doc paths
builds_on: [ABC-120]             # earlier work this relies on (confirmed with the user, see below)
verification:                    # how the work was checked
  - Unit tests in packages/http; manually tested login in staging
merged: 2026-11-27               # when the PR merged
issues: []                       # problems found later: {ticket, found, note, fixed_by}
created: 2026-11-27
updated: 2026-11-27              # required
---
# 🔍 ABC-1234: Remove axios from the web app
```

- The summary says **what** and **how**, not just the topic.
- Caveats are concrete: pitfalls, workarounds, things that broke, decisions others must respect.
- Keep it current. When work progresses, update `status`, `pr`, `branch` and `updated`, for example after the PR is merged.
- Never put secrets, credentials or customer data in it.
- Add an index to every new doc. Don't add one to existing docs unless the user asks. `dgm find --unindexed` lists docs without one.
- When a newer doc replaces this one, set `status: superseded` and `superseded_by: <doc path>`.

## Starting and checking a doc

Every doc type has a fixed set of `##` sections, in order, so later agents can jump straight to "Caveats" or "For future work". The types are `investigation`, `plan`, `summary`, `bug`, `how-to` and `reference`. [templates.md](templates.md), next to this file, lists each type's sections and what goes in them, plus how to write for the next agent. **Read it before writing a doc.**

1. **Start** a new doc with `dgm new <type> [TICKET] <slug>`, run from inside the repo (and app) the work is about. It writes the skeleton with the agent index filled in (repo, app, branch, dates) and never overwrites an existing doc. Use `--repo`/`--app` when you're not in the repo.
2. **Fill it in.**
   - Write the summary and keywords.
   - Write each section with concrete anchors: paths, names, commands, links.
   - Give decisions with their reasons.
   - Make the state explicit (write "None." for empty sections in a done doc).
   - No wording like "yesterday" or "as discussed".
3. **Check** with `dgm check <file>`. It's read-only, exits with 1 on errors, and lists warnings. Fix the errors before you report the doc as done, and fix the warnings unless there's a reason not to. `dgm notion push` and `dgm share` also warn when a doc has issues.

## Building on earlier work

A merged PR isn't proof that the work holds up: a bug can surface weeks later. Before new work relies on an earlier doc (its code, its decisions or its "it works"), check that doc first.

1. **Pick** the docs from `dgm find` that the new work will actually rely on.
2. **Check each one:**
   - Run `dgm signals <doc or ticket> --json`. It's read-only and reports, since the doc's `merged` date:
     - fix, revert, hotfix and regression commits on the doc's `paths`
     - reverted PRs
     - recorded `issues`
     - regressed docs it builds on

     If it can't check something (no `paths`, repo not found locally, no `gh`), it says so. Treat that as unknown, not as clean.
   - **Jira** (if you have an Atlassian/Jira connector; read-only): bug tickets linked to the doc's ticket, a reopened ticket, or new comments since `merged`.
   - **Sentry** (if you have a Sentry connector): new or rising issues in the doc's area (its `paths`, `apps` or feature) since `merged`.
   - **If you don't have a connector, say so plainly,** for example: "I couldn't check Jira or Sentry (not connected), so regressions reported there won't show up here."
3. **Ask the user** to confirm the doc is still valid before you rely on it. Show what you checked and what you found, including what you couldn't check.
4. **Record** the confirmed docs under `builds_on` in the new doc's agent index.

## When a regression is found

When earlier work turns out to be broken, for example a bug traced back to it:

1. **With the user's approval,** update that doc's agent index:
   - set `status: regressed`
   - add an `issues` entry with `ticket`, `found` (date) and a short `note`
   - update `updated`
2. **Run `dgm impact <doc or ticket>`** and report everything that builds on it, directly or indirectly, to the user as work to re-check. Docs that only list it under `related` are shown separately, as "may be affected".
3. **Don't edit the downstream docs.** `dgm find`, `dgm check` and the viewer flag them automatically.
4. **When it's fixed,** add `fixed_by: <ticket>` to the issue and set `status` back (`done`, or `in-progress` while the fix is open).

While writing any doc:
- Fill in `verification` (how the work was tested).
- Set `merged` (the date) and `pr` when the PR merges.
- Keep `builds_on` honest: list only what the work really relies on.

## Where files go

| Situation | Path inside the docs folder |
|---|---|
| Single-app repo | `{repo}/{name}.md` |
| Monorepo, one app | `{repo}/{app}/{name}.md` |
| Monorepo, several apps or the whole repo | `{repo}/{name}.md` |
| Not about one repo | Ask the user where it should go |

- `{repo}` is the repository folder name. `{app}` is the folder under `apps/` (or `packages/`) in a monorepo.
- Name files `TICKET-123-kebab-slug.md` when there is a ticket, and `kebab-slug.md` otherwise.
- If a doc for this work already exists, update it instead of creating a new one.
- Never edit documentation files you didn't create unless the user asks.

## Notion-ready format (all new files)

- One `# H1` on the first line after the agent index. `dgm notion push` sends it as the page title. A leading emoji in the H1 becomes the page icon.
- Use only `##` and `###` below it.
- No YAML frontmatter other than the agent index, and no raw HTML except the Notion tags below.
- GFM: tables, `- [ ]` checklists, fenced code blocks with a language tag, and `> 💡 …` blockquotes for callouts.
- Use absolute URLs. Relative links to other docs break in Notion and in shared gists. Write repo paths as `code`.
- **Images:** put them in a folder named after the doc (`{name}/` next to `{name}.md`) and reference them by relative path, each on its own line: `![caption](name/screenshot.png)`. Both `dgm notion push` and `dgm share` upload local images. Images outside the docs folder are refused.
- Keep paragraphs short. Put key facts (repo, ticket, branch, scope) in a short bold-label list under the H1.
- Emoji help scanning in the H1 and on callouts (✅ done, ⚠️ risk, 💡 tip, 🐛 bug, 📋 plan, 🔍 findings). Don't put one on every heading.

### Two styles: plain GFM and Notion tags

Dogumentor sends docs to Notion as Notion-flavored Markdown, which is GFM plus XML-style tags. **Plain GFM is the default and always works.** Notion tags are optional. Use them only when they clearly help, for example a `<toggle>` (drawer) around a long log. They look native only in Notion. The Dogumentor viewer and `dgm share` show a readable fallback.

The full list of elements, syntax and fallbacks is in [notion-markdown.md](notion-markdown.md), next to this file. Read it before using any tag. In short:

1. **Recommended:**
   - `<toggle>`, `<toggle heading="h2">`
   - `<callout icon color>`
   - `<columns>`/`<column>`, `<tabs>`/`<tab>`
   - colored `<quote>`, `<p>`, `<h1>`–`<h4>`, `<li>`, `<todo>`
   - `<span color>`, `<u>`
   - `<equation>`, `$…$`
   - styled `<table>`, `<table-of-contents />`, `<date />`
2. **Notion-only, fallback is a link:** `<mention>`, `<bookmark>`, `<embed>`, `<file>`, `<pdf>`, `<audio>`, `<video>`, `<image source>`.
3. **Never in local docs:** `<page>`, `<folder>`, `<database>`, synced blocks, meeting notes, custom blocks, `<mail>`, `<link-preview>`, `<details>`.
4. **Rules that apply to every doc:**
   - Blank line between blocks, and after a `>` quote.
   - Images on their own line.
   - Code always fenced.
   - Nested lists indented with spaces.
   - Escape literal tags in text as `\<tag>`.

## Before you write anything outside the docs folder

**Publishing is optional.** Dogumentor works fully without Notion or GitHub. Before offering to push to Notion or share a link, check that it's set up: `dgm doctor` shows `not set up (optional …)` when it isn't. If it isn't set up, don't offer it, and don't ask about Notion after writing a doc.

Reading is always fine. **Every Notion write and every share needs the user's explicit approval first.** Tell the user exactly what will happen, then wait. The user's agent may also be set up to prompt for every `dgm … --yes` command. That's expected: it's the second half of the approval, not an error.

Only use `dgm` for Notion and gists. **Never** call `ntn`, `gh gist`, or the Notion or GitHub APIs directly, not even to read. `dgm notion schema` and `dgm notion info` cover the reads.

Run `dgm doctor` if a command fails because of setup. It's read-only and checks the docs folder, Notion access and GitHub access.

## Uploading to Notion (`dgm notion`)

Dogumentor only writes to pages it created, which are recorded in `<docs>/.notion.json`.

1. Ask whether the doc should go to Notion and **where**: a parent page or a database. A new page gets the access of where it's created. `--private` pages are visible only to the user, and Dogumentor can't change sharing, so for a doc others should read, suggest a shared page or database.
2. `dgm notion status` lists docs and their sync state. It's read-only.
3. New pages always get a title. Suggest one based on the H1 (or a readable form of the file name) and let the user change it.
4. Ask for approval with the exact action:
   - "Create a new page **`<title>`** from `<file>` under `<parent>`", or
   - "Create a new entry **`<title>`** from `<file>` in the database `<database>` with `<Name=value; …>`", or
   - "Replace the content of `<url>`". For updates, run `dgm notion diff <file>` first (read-only) and show the full diff.
5. Once approved:
   - New: `dgm notion push <file> --parent <page URL or ID> --title "<title>" --yes` (or `--private` for a top-level private page)
   - New database entry: `dgm notion push <file> --database <database URL or ID> --title "<title>" --prop "Name=value" … --yes`
   - Update: `dgm notion push <file> --yes`. Add `--prop "Name=value"` to change a property of a database entry Dogumentor created.
6. Report the page URL, and any `⚠️ Notion:` warnings Dogumentor printed (see [notion-markdown.md](notion-markdown.md#warnings-from-notion)).

To check a parent page or a page link before asking, run `dgm notion info <page URL or ID>`. It's read-only and shows the title, parent and whether Dogumentor created the page.

**Database properties (`--prop`):** before asking, run `dgm notion schema <database URL or ID>`. It's read-only. It lists every property, its options, and whether `--prop` can set it. Propose values from the existing options, and let the user confirm or change them. Dogumentor refuses new options and two-way relations. Don't try to get around that: tell the user to set those by hand in Notion. Never create or change databases.

If Dogumentor refuses because a page was edited in Notion since the last push, stop and tell the user. Don't work around it. Don't edit `.notion.json` by hand, and don't write to Notion with other tools.

## Sharing by secret link (`dgm share`)

`dgm share` publishes a doc as a **secret GitHub gist**: anyone with the link can read it, it isn't listed or searchable, and the local doc never changes. Use it when the user wants to share a doc **without** Notion. If the user just says "share", ask whether they mean Notion or a link.

1. `dgm share status` lists shared docs (✓ shared / ● changed). It's read-only.
2. Ask for approval with the exact action:
   - "Share `<file>` as a secret gist (anyone with the link can read it)", or
   - "Update the shared gist `<url>` with `<file>`" (same link), or
   - "Delete the gist `<url>`" (the link stops working for everyone).
3. Once approved, run `dgm share <file> --yes` or `dgm share rm <file> --yes`.
4. Report the link.

A gist is unlisted, not access-controlled. Warn the user before sharing anything that looks like it contains secrets, credentials or personal/customer data. Don't create or delete gists with other tools, and don't edit `.share.json` by hand.

## Reviews in the Dogumentor desktop app

The Dogumentor desktop app lets the user comment on selected passages of a plan or doc and send the comments to you. Use the Dogumentor MCP tools when you have them; otherwise the `dgm review` commands do the same from a shell. `dgm review status` is read-only and shows whether the app is running.

| To | With MCP tools | From a shell |
|---|---|---|
| Get a doc reviewed | `review_doc`, then `wait_for_review` | `dgm review <doc>` |
| Get a plan reviewed | `review_plan`, then `wait_for_review` | `dgm review plan <file or ->` |
| Get your code changes reviewed | `review_code`, then `wait_for_review` | `dgm review code [--base <branch>]` |
| Pick up reviews the user sent from the app | `pending_reviews` | `dgm review inbox` |
| Be woken when the user sends a review | | `dgm review watch`, in the background |
| Save a component preview the user asked for | `preview_document` | `dgm review preview <file.json or ->` |
| Read one review again | | `dgm review show <id>` |
| Show a doc or a board in the app | `open_in_app` | |

- **Waiting for a decision:** `wait_for_review` returns within a minute. While the status is `waiting`, call it again; the user may take a while. The shell commands wait until the user decides, so run them in the background with a long timeout if your tools allow it, and don't kill them to finish early.
- **Approved:** go ahead. **Changes:** first tell the user briefly that you got their comments and what you'll change, then address every comment; for a plan, revise it and review the new version (`review_plan` with `previous_review_id`). **Dismissed:** ask the user how to continue.
- **Code review comments** come with the file, the lines and the code they refer to, and say when a comment came from a reviewer on the pull request. Fix each one, then call `review_code` again so the user sees what changed since their review.
- **Reviews sent from the app:** check `pending_reviews` (or `dgm review inbox`) at the start of a task, and whenever a tool result says reviews are waiting. Address each comment. The usual rules for docs still apply: only edit docs you created, and ask first otherwise.
- **Reviews that arrive by themselves:** for agents with a session inbox, the app posts a review straight into your session, so it may arrive as a new message while you're idle. Treat it like a review from `pending_reviews`. Other agents that wake up when a background command finishes can keep `dgm review watch` running in the background: it exits and prints the review when one arrives. Start it again afterwards.

**Before planning:** with the other pre-planning questions (such as whether the plan should be documented), ask whether the user wants to review the plan in the Dogumentor desktop app or in the editor.

### If your agent has Dogumentor's plan hook

Some agents can open their plans in the app by themselves when plan mode ends (`dgm connect` shows which, under "Plans"). After the user chooses the app, run `dgm review plans app` (or `dgm review plans editor`); if that says your agent doesn't tell commands its session, the choice applies to the agent as a whole. Don't also call `review_plan` for a plan the hook shows. The plan comes back either approved (the user may also have chosen how you continue) or rejected with the user's comments: revise it and leave plan mode again. Reviews sent from the app to your session may arrive with the user's next message, headed "Reviews the user sent from the Dogumentor desktop app".

### Writing docs through the MCP tools

When you have the Dogumentor MCP tools, start docs with `new_doc` and change them with `update_doc` (pass the `hash` from `read_doc`), instead of writing files in the docs folder yourself. `update_doc` only accepts docs created through Dogumentor; for any other doc, ask the user first. Run `check_doc` before you report a doc as done.

### Component previews

In code review, the user can ask for a preview of a changed UI component, in any framework. You write a short, framework-free **preview document**; Dogumentor checks it against the source and renders the old and new version side by side, with the project's own Tailwind and CSS, and checks it for accessibility. Requests come as a message ("Dogumentor asks for a component preview of …") naming the file, the repo and where the old version is. **Only make a preview when such a request arrives:** the user starts each one with Generate preview, and Dogumentor refuses previews for files without an open request. Never decide on your own that a preview is needed.

1. **One preview per changed component, showing the whole component.** Compare the two versions and, for each change, pick the component (or the self-contained block, such as a card, a form row or a dialog) that contains it, and render all of it with the change in place. If a label was added inside a time slot, the target is the whole time slot with the label in it. Don't split a component into parts: show its states (selected, loading, licensed or not) as `cases` of the one target. Don't render the page around it: if a page only changes one button's props, the target is that button, rendered through its component's template. Separate components that do different things are separate targets (tabs in the app); when they affect each other (a filter that changes which slots show), make one target of the section that holds both. If nothing visible changed (logic or text only), save the document with `skipped` and a one-line reason.
2. **Write the markup:** plain HTML for each target, once as `old` and once as `new` (leave one out when the piece is new or removed).
   - Work out the final classes the code produces: `:class`, `clsx`, `cva`, colour maps, props. Every class must appear in the source; list the extra files the classes come from (child components, style maps) in `sources`.
   - **Keep the real accessibility:** the same elements (`button`, `a`, `h2`, `input`…), and the same `role`, `aria-*`, `alt`, `for`, `tabindex`, `type` and `title` as the source, including attributes set on a component's use. Never add, drop or change them. A child that doesn't matter for the change can be a simple box, but keep its real element and role.
   - Put `pv-line="42"` on every element: the line in the changed file it comes from, or `pv-line="path/to/Child.vue:12"` for a line in another file. For the root element of a child component, point `pv-line` at the element in the component's file and `pv-use="42"` (or `pv-use="path:line"`) at where the component is used, so attributes set there are checked too.
   - **Render child components in full:** every element and class from a child component's template goes in, such as the pill around a tag or the wrapper around a price. Never replace a child with plain text, a bare `<span>` or a stand-in. The source check flags elements of the files you use that are missing from the preview.
   - **Components from packages** (from `node_modules` rather than the project's own files). The preview must match what they really render, so read each one in `node_modules`, the version that's installed:
     - **Renderless** (it only passes slot props or render props to what's inside it, adding no element of its own): add no element for it. Render what's inside, with `pv-line` pointing at the lines in your file, and model what those props control (such as an error state) as `state` in `cases`.
     - **It ships templates** (`.vue`, `.svelte` and the like): render its elements in full and point `pv-line` at the package's file (`pv-line="node_modules/<package>/src/Select.vue:12"`), so it's checked like the project's own files.
     - **It draws its elements in built code:** find where in the installed package each element is created, and write the element with the same tag and every `role`, `aria-*` and `data-*` attribute that code sets. Mark it `pv-lib="<id>"` instead of `pv-line` (add `pv-use` for the line where the component is used), and add an entry to the target's `libs`: `{"id": "<id>", "package": "<package>", "file": "node_modules/<package>/dist/index.mjs", "line": 120, "endLine": 131, "tag": "button", "attrs": ["role", "aria-expanded", "data-state"], "optional": ["aria-controls"]}`. `attrs` are what the code always sets; `optional` are what it sets only in some states (such as `aria-controls` only while open, or a value that's `undefined` otherwise), which the element may leave out. For minified code, give byte offsets `at` and `until` instead of lines (`grep -bo` finds them). Cite only the code that creates that one element, at most 20,000 bytes; Dogumentor checks that it creates the tag and sets those attributes, and flags any `role`, `aria-*` or `data-*` it sets that the preview leaves out, and any other element it creates. Show values decided while the page runs (open or closed, selected or not) as `cases`.
     - **The package has its own stylesheet:** copy the rules the component needs into `css`, each with `pv-from="node_modules/<package>/<file>:<line>"`.
     - **The package isn't installed:** say so in the target's `reason` and leave out `file`; the element is then shown as not checked.
   - **Copy drawings exactly:** SVGs, icons and placeholders come from their component's source, shape for shape. Never draw your own stand-in; the source check compares what each `<svg>` draws.
   - **Text from translations is real:** when the project uses internationalization (`$t('…')`, `t('…')`, `useTranslation`, `<FormattedMessage>` and the like), look up each key in the project's own translation files and use its value. Use English when the project has it (the variant for the market the change is for, such as `en_US` for a US-only feature); if the files have only one language, use that one. Fill placeholders such as `{state}` with sample values.
   - Data can be made up and should look realistic: names, times, prices, and text that comes from data at runtime.
   - CSS that isn't Tailwind (CSS modules, styled-components, SCSS, `<style>` blocks) goes into the version's `css`, translated to plain CSS.
   - **Images:** for content that comes from data at runtime (avatars, pet photos, user pictures), use a sample image: `src="pv:avatar"` (or `pv:avatar:2` to `pv:avatar:5` for different ones), `pv:pet`, `pv:photo` or `pv:logo`. For images that are files in the repo (logos, illustrations), keep the path as the code has it (`~/assets/…`, `/images/…` from a public folder, or relative to the file): Dogumentor embeds the real file. Images from the internet don't load in previews.
3. **State, when the piece is interactive:** `pv-if="open"` takes the element out of the page (use it for `v-if`, `{#if}` and `{open && …}`), `pv-show="open"` only hides it (use it for `v-show` and `hidden` styles), so spacing between siblings matches the app; `pv-on:click="open = !open"`, `pv-model="email"`, `pv-for="item in items"` (not nested), `pv-text="count + ' items'"` and `pv-class="open ? 'rotate-180' : ''"`. Expressions support names, `a.b`, literals, `!`, `+ - * /`, comparisons, `&& || ?:` and assignments. `cases` are named starting states (`state`, and `storage` for `localStorage`), such as "default", "loading" and "error". No other script runs.
4. **Context:** `context` is a wrapper with `{target}` in it, made from the real classes of every ancestor that sets width, max-width, padding, gap, flex or grid around the target, up to and including the app layout (such as `layouts/default.vue`). Without it the target stretches to the preview width and its proportions are wrong. Leave it out only when no ancestor constrains it. Dogumentor checks the context too: its classes must be in the source, so list the files they come from (the parent page, the layout) in `sources`, and every element around the component in the changed file must be in it with its classes. When the target needs its parent to be valid (a list item, a table row, an option, a tab), the context must include that parent (`ul`/`ol`, `table`, `select`, `tablist`) with its real attributes.
5. **Styles:** Dogumentor finds the Tailwind config from the file. For a file in a shared package without one, set `app` to the app folder whose styles apply (such as `apps/web`), and `globalCss` if its main stylesheet isn't found.
6. **Save** with `preview_document` (or `dgm review preview`). The reply lists any place where the markup doesn't match the source; fix those and save again. First tell the user in one sentence that you're making the preview.

```json
{ "path": "app/pages/Home.vue",
  "targets": [{ "name": "Book button", "reason": "variant changed from secondary to primary",
    "old": { "markup": "<button pv-line=\"ui/BaseButton.vue:2\" class=\"rounded-full px-4 bg-buttons/secondary/fill/default\" type=\"button\">Book</button>" },
    "new": { "markup": "<button pv-line=\"ui/BaseButton.vue:2\" class=\"rounded-full px-4 bg-buttons/primary/fill/default\" type=\"button\">Book</button>" },
    "sources": ["ui/BaseButton.vue"],
    "context": "<div class=\"max-w-md p-4\">{target}</div>" }] }
```

### Whiteboards

The app has Excalidraw whiteboards that you and the user can both draw on. Use them when the user asks for a drawing, diagram, sketch or whiteboard, or sends you a board from the app (the message names it and what they want).

- **Make one** with `new_board` (or `dgm board new`). Give a `path` in the docs folder ending in `.excalidraw`, placed like docs (`{repo}/{name}.excalidraw`, `TICKET-123-slug.excalidraw` with a ticket). Without a path it's an unsaved draft the user can save later.
- **Mermaid or shapes:** use `mermaid` for flowcharts, sequence and class diagrams; it becomes editable shapes. For free layouts, use element skeletons: `{type: "rectangle", id: "api", x: 0, y: 0, width: 160, height: 80, label: {text: "API"}}`, and arrows `{type: "arrow", start: {id: "api"}, end: {id: "db"}, label: {text: "reads"}}` (arrows are routed between their ends). Give elements short, stable ids so you can change them later.
- **Look before you change:** `read_board` (or `dgm board show`) lists the elements with their ids, text, position and arrow ends, and returns a PNG. Change with `update_board` (or `dgm board edit`) and the `hash` from your last read or change: `add` (skeletons or Mermaid), `update` (by `ids`, with `set`), `delete` (by `ids`) or `replace_all`. If the user has the board open, your change merges with theirs. If the board changed since your read, the change still goes through unless the user changed the elements it touches; the result names what changed, so look at it before your next change.
- **Check the PNG** every tool returns, and fix overlaps, cut-off text or arrows in the wrong place.
- **Show it:** when the board is ready for the user to look at, `open_in_app` opens it in the app.
- `update_board` only changes boards made through Dogumentor; for any other board, ask the user first.
- **Export** with `export_board`: a PNG, SVG or `.excalidraw` file outside the docs folder, or `doc` to add an image of the board to a doc created through Dogumentor. That image is kept up to date when the board changes.

### Agent PR reviews

The user can have an agent review a branch or a pull request from the app's code review, with **Agent review**. Requests come as a message ("Dogumentor asks you to review …") with a review id (`ar-…`) and a context folder. **Only review when such a request arrives**, because Dogumentor refuses progress and verdicts without one.

Follow [code-review.md](code-review.md), the review guide. The request also points to a copy of it in its context folder, which may be the user's own edited version: follow that copy when they differ. Call `start_review` first: it returns the instructions for the review, the user's own ones for the repo included, in the order to follow them. The guide says what to read first, what to look for, how to report each step with `review_progress`, and how to build the verdict for `submit_verdict`. Don't change files, and don't post anything on GitHub.

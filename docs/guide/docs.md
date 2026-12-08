# 📚 Writing and finding docs

How docs are viewed, indexed, searched and structured, and how Dogumentor keeps work that builds on earlier work honest.

## Viewing

```sh
dgm                  # browse all docs in the docs folder (recursive, newest first)
dgm path/to/doc.md   # open one file (relative, absolute or ~ path)
dgm --dir            # print the docs folder
```

| Keys | Action |
|---|---|
| `↑/↓` `j/k`, mouse wheel | scroll / move |
| `space` `b`, `PgUp/PgDn` | page |
| `u/d` | half page |
| `g/G` | top / bottom |
| `/` | filter the list |
| `enter` | open file |
| `r` | reload file |
| `esc`, `backspace` | back to the list |
| `q`, `ctrl+c` | quit |

The desktop app shows the same docs with a file tree, sync status and history. See [The desktop app](app.md).

## The agent index

Every new doc starts with an **agent index**: YAML frontmatter that tells an agent what the doc is about without reading all of it.

```yaml
---
ticket: TAP-4968
repo: web-monorepo
apps: [web-app]
type: investigation        # investigation | plan | summary | how-to | reference | bug
status: done               # in-progress | done | regressed | abandoned | superseded
summary: >
  web-app can drop Axios for Nuxt $fetch; api-sdk already uses HttpAdapter.
keywords: [axios, fetch, ofetch, http]
paths: [packages/http, packages/api-sdk]
pr: 1787
caveats:
  - Interceptors move to ofetch hooks
related: [TAP-4398]
updated: 2026-11-16
---
```

Required: `repo`, `type`, `status`, `summary`, `keywords`, `updated`. The full field list is in the [skill](https://github.com/jakobluthman95/dogumentor/blob/main/skills/dogumentor/SKILL.md).

- **It stays local:** Dogumentor strips it before Notion and gists.
- **Editing only the index doesn't count as a change,** so updating the status or PR doesn't mark a published doc as needing a re-push.

## Finding docs: `dgm find`

Read-only, best match first, with no index file to keep in sync:

```sh
dgm find axios fetch                       # words: ticket, keywords, paths, title, summary, caveats, text
dgm find --ticket TAP-4968                 # a ticket, and docs that list it under related
dgm find --repo web-monorepo --app web-app --status in-progress
dgm find --path packages/http              # docs whose paths overlap a folder or file
dgm find fetch --json                      # for agents: full index, score, and why it matched
dgm find --unindexed                       # docs without an agent index
```

Docs without an index still match: their repo and app come from the folder (`{repo}/{app}/…`) and the ticket from the file name (`TAP-1234-…`).

## Templates: `dgm new` and `dgm check`

Each doc type has a fixed set of sections, so a later reader can jump straight to what they need. The writing guide is [templates.md](https://github.com/jakobluthman95/dogumentor/blob/main/skills/dogumentor/templates.md).

| Type | Sections |
|---|---|
| `investigation` | Question · Findings · Options considered · Recommendation · Open questions · For future work |
| `plan` | Goal · Approach · Steps · Risks · Out of scope · For future work |
| `summary` | What changed · Why · How to verify · Caveats · Follow-ups · For future work |
| `bug` | Symptom · Root cause · Fix · How to verify · Related areas at risk · For future work |
| `how-to` | When to use · Steps · Troubleshooting |
| `reference` | Overview · Details · Gotchas |

```sh
dgm new summary TAP-333 fetch-header-bug   # skeleton with the agent index filled in
dgm check web-monorepo/web-app/TAP-333-fetch-header-bug.md
dgm check --all                            # every doc with an agent index
```

- **`dgm new`** takes repo and app from the folder you're in, the branch from git, and the ticket from the arguments. `--repo`/`--app` override them, `--print` prints instead of writing, and it never overwrites a doc.
- **`dgm check`** is read-only and exits with 1 on errors: a missing or invalid index, missing fields or sections. It warns about empty sections in a done doc, relative links, wording like "yesterday", and in-progress docs not updated for 30 days.

## Building on earlier work: `dgm signals` and `dgm impact`

A merged PR isn't proof the work holds up. These fields make dependencies visible, so nothing is built on broken work without anyone noticing:

```yaml
merged: 2026-11-23         # when the PR merged; signals are checked from here
builds_on: [TAP-222]       # earlier work this relies on
verification:
  - Unit tests in packages/http; manually tested login in staging
issues:                    # problems found later
  - ticket: TAP-555
    found: 2026-12-07
    note: $fetch drops custom headers on retries
    fixed_by: TAP-556
```

```sh
dgm signals TAP-222        # warning signs since the merge (read-only)
dgm impact TAP-222         # everything that builds on it, directly or indirectly (read-only)
```

- **`dgm signals`** reports fix, revert and regression commits on the doc's `paths` in your local clone (`~/dev/<repo>`, or `DGM_REPOS_DIR`), a reverted PR if `gh` is available, and recorded issues. Anything it couldn't check is listed as **not checked**, never as clean. Jira and Sentry aren't checked by Dogumentor.
- **When something turns out broken,** the agent marks that doc `regressed` (with your approval), and `dgm find`, `dgm check` and the viewer flag every doc that builds on it.

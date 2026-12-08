# 📤 Notion

Publish a doc as a Notion page, and keep it in sync. Optional: skip this if you don't use Notion.

## Pushing

```sh
dgm notion status                                  # every doc and its sync state (read-only)
dgm notion push doc.md --parent <page URL or ID>   # create a page under a parent page
dgm notion push doc.md --private                   # create a top-level private page
dgm notion push doc.md --database <database URL>   # add a new entry to an existing database
dgm notion push doc.md                             # update the page Dogumentor created
dgm notion diff doc.md                             # what an update would change (read-only)
dgm notion schema <database URL>                   # a database's properties and options (read-only)
dgm notion info <page URL>                         # a page's title, parent, and whether Dogumentor created it (read-only)
```

- The doc's `# H1` becomes the page title, and a leading emoji the icon. New pages ask for a title; `--title` sets it.
- Local images (`![caption](doc/screenshot.png)`) are uploaded and placed where they appear.
- Every push asks first (`--yes` skips the prompt). Updates show a diff first.
- Dogumentor only touches pages listed in `<docs>/.notion.json`, and refuses to push over edits made in Notion since the last push.
- **Who can see the page:** a new page gets the access of where it's created. To share a doc with your team, push it under a shared page or into a shared database. Dogumentor can't change sharing.

In the desktop app, **Publish** / **Push** does the same with a preview, and the **Notion diff** tab shows what changed side by side.

## Databases

`--database` takes a database URL (a link to one of its views works too) or ID. `--prop "Name=value"` fills in the entry's properties:

```sh
dgm notion push doc.md --database <database URL> \
  --prop "Category=Explanation" --prop "Audience=Developer,QA" --prop "Date=2026-11-16"
dgm notion push doc.md --prop "Category=Reference"   # later: change a property of the entry Dogumentor created
```

| Property type | Value |
|---|---|
| select, status | one existing option |
| multi_select | existing options, comma-separated |
| date | `YYYY-MM-DD` or an RFC 3339 timestamp |
| text, number, checkbox, url, email, phone | the value (`true`/`false` for checkboxes) |
| relation (one-way only) | page URLs or IDs, comma-separated |

Option names match without case, and a leading emoji can be left out. Dogumentor keeps databases as they are: it never creates databases, never adds options, and never sets two-way relations.

## Notion-flavored Markdown

Dogumentor sends docs as [Notion-flavored Markdown](https://developers.notion.com/guides/data-apis/notion-flavored-markdown.md): GFM plus optional tags for blocks Markdown doesn't have.

- **Plain GFM is the default and always works.**
- **Notion tags are optional:** toggles, callouts, columns, colored text and more. The viewer, the app and `dgm share` show a readable fallback.
- Every element is documented in [notion-markdown.md](https://github.com/jakobluthman95/dogumentor/blob/main/skills/dogumentor/notion-markdown.md).

```md
<callout icon="⚠️" color="yellow_bg">
Run the migration before deploying.
</callout>
```

## Connecting Notion

Pick one. Dogumentor uses the token if `NOTION_API_TOKEN` is set, otherwise `ntn`. Both send the same requests, so pages pushed with one can be updated with the other.

**Option A: integration token.** No extra tools needed.

1. Go to https://www.notion.so/profile/integrations → **New integration**, type **Internal**.
2. Under **Capabilities**, enable *Read content*, *Update content* and *Insert content*.
3. Put the secret in `~/.config/dogumentor/.env` as `NOTION_API_TOKEN=ntn_…` (or run `dgm init`).
4. **Give the integration access** to the pages you'll push under: open the page → **•••** → **Connections** → add it. Child pages inherit access.

> 💡 An integration only sees pages connected to it. If a push says the page can't be found, connect the integration to that page. `--private` may be refused for internal integrations; use `--parent` or `--database`.

**Option B: the `ntn` CLI.** Install Notion's `ntn` CLI and run `ntn login`. It uses your own login, so it sees everything you can.

# 🔗 Sharing by link

Turn a doc into a secret link anyone can read, without Notion. Optional: skip this if you don't share docs by link.

## Sharing

```sh
dgm share doc.md         # create a secret gist and print the link
dgm share doc.md         # after edits: updates the same link
dgm share status         # shared docs: ✓ shared / ● changed / ✗ missing
dgm share rm doc.md      # delete the gist; the link stops working
```

- Local images are uploaded into the gist. Your file is never changed.
- The gist page shows the rendered doc. Viewers don't need a GitHub account.
- Shares are recorded in `<docs>/.share.json`. Dogumentor only updates or deletes gists listed there.

In the desktop app, **Share link** does the same and copies the link.

> ⚠️ A secret gist is **unlisted, not access-controlled**. Anyone who gets the link can read it. Don't share credentials, customer data or security findings this way.

## Connecting GitHub

Pick one. Dogumentor uses the token if `GITHUB_TOKEN` is set, otherwise `gh`.

**Option A: personal access token.**

1. Go to https://github.com/settings/personal-access-tokens → **Generate new token** (fine-grained).
2. Under **Account permissions**, set **Gists** to *Read and write*. No repository access is needed.
3. Put it in `~/.config/dogumentor/.env` as `GITHUB_TOKEN=github_pat_…` (or run `dgm init`). A classic token with only the `gist` scope works too.

**Option B: the `gh` CLI.**

```sh
brew install gh
gh auth login
gh auth refresh -s gist   # if needed
```

Gists are created on the account the token or `gh` belongs to. Images are pushed over HTTPS, so no SSH key is needed.

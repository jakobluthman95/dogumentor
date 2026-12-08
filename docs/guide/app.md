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

## Setup and help

- **Setup** shows the same checks as `dgm doctor`, and connects agents with one click.
- **Help** opens these guides. In the terminal, `dgm help <topic>` shows them too.

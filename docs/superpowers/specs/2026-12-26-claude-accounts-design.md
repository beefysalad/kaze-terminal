# KT-9: Quick switch between Claude accounts

Date: 2026-12-26. Status: approved by the owner on 2026-12-28, starting with the spike below. Copied from the ticket's design page.

## Why

The owner has two Claude accounts and switches between them often. Today that means signing out and in again. Kaze should make it one action, at any time, for any reason, and keep the same chat going.

## What it does

- **Switching.** The status bar shows the account of the current tab. Clicking it lists the accounts with their usage. A new shortcut action, `switch_account`, flips to the other account; with three or more it opens the list. The command palette has it too.
- **The current tab** changes account:
  - Claude is idle there: Kaze closes it and reopens the same chat on the other account.
  - Claude is mid-reply or asking for approval: the switch waits, and the status bar says so. Choosing the original account again cancels it.
  - There is unsent text in the prompt: Kaze does not switch, and asks the owner to send or clear it first.
  - The shell is at its prompt: the next `claude` typed there uses the new account.
  - Codex or another program is running: that tab is left alone, and a notice says only new tabs changed.
- **New tabs** use the account picked last, also after Kaze restarts.
- **Other open tabs** keep their account. Workers use their parent's. Restored tabs return on the account they had.
- **Usage** is kept per account, for information only.
- **Setup** is in Settings, Agents, Claude accounts: add one, name it, and sign in through Claude's own login in a new tab. The existing login is the first account and needs no setup. With one account, nothing new shows.

## Not included

- Switching automatically, or prompting because of usage.
- Moving every open tab at once.
- Codex accounts.
- Kaze reading, storing or copying login tokens. This must never happen.

## Approaches

- **A. A second Claude folder that shares everything but the login (picked).** Uses Claude Code's documented `CLAUDE_CONFIG_DIR`. Claude handles each login. Cost: Kaze keeps the shared parts linked.
- **B. One folder and a saved one-year token per account.** Less setup, but Kaze would store a secret, and these tokens cannot use claude.ai connectors or Remote Control.
- **C. Swapping the login inside the one folder.** Rejected: it handles Claude's private credentials and could disrupt running tabs.

## How it works

- **Main account:** `~/.claude`, always with `CLAUDE_CONFIG_DIR` unset, since Claude ties the login to that setting. An added account gets its own folder in Kaze's data directory.
- **Shared by link:** `projects` (chats and memory), `settings.json`, `CLAUDE.md`, `skills`, `agents`, `commands`, `plugins`, and since the review of PR 246 the other personal and per-chat entries listed in `internal/accounts/shared.go`.
- **Copied one way, main to added:** MCP servers and trusted folders from `~/.claude.json`, and only while no Claude runs on the added account. Account details in that file are never copied.
- **Everything else stays separate.** If a shared item is no longer a link, Kaze reports it and does not overwrite it.
- **Launching:** new tabs get the setting in their environment. In an open tab, Kaze types the change and `claude --resume <id>` at the shell prompt, quoted for that shell (zsh, bash, sh, PowerShell).
- **Closing safely:** Kaze types the resume line only after it sees that Claude has quit and the shell is back at its prompt. If that does not happen in time, it stops and says so. The chat stays saved.
- **Knowing the account:** `kaze notify` and `kaze statusline` report the folder Claude is really using, so the label is right even if the owner starts Claude by hand.
- **Removing an account** signs it out and removes its folder and links. Files of yours that are not links are moved to `claude-accounts-kept` first. It never follows a link into `~/.claude`.

## Risks to test first

A spike comes before any UI work, and needs the owner to sign in once to the second account:

1. A chat started on one account gets a real reply after resuming on the other, and again after switching back. So far only this is proven: with `projects` linked, Claude 2.1.358 finds the chat, then stops at the login.
2. Changing a setting or plugin on the added account keeps the links intact.
3. Both accounts can run at the same time without signing each other out.
4. Windows: whether links work without administrator rights. If not, Windows ships later.

If 1 or 3 fails, the work stops and comes back to the owner. If 2 fails, settings are copied instead of linked.

The spike and its results so far: `spike/claude-accounts/`.

## Good to know

- The first message after a switch re-reads the chat, so a long chat uses a noticeable part of the new account's limit.
- Some connectors may need signing in again on the second account.
- Chats are shared, so each account can open chats started on the other.

## Testing

Test first, with temporary home folders and a fake `claude`; no real account in automated tests. Cover each current-tab case above, quoting per shell, usage kept apart, restore, workers, and removal leaving `~/.claude` untouched.

## Left to the plan

The default shortcut (one that is free on both systems), the exact wording, how long to wait for Claude to quit, and the Windows link type.

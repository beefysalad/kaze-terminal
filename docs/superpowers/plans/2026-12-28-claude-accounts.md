# Claude accounts: plan

Spec: `docs/superpowers/specs/2026-12-26-claude-accounts-design.md`. The spike passed on the owner's Mac
(`spike/claude-accounts/README.md`). Each task: failing test first (bounded), smallest change, `gofmt`, `go vet`,
package tests, a commit.

## What the spec left open

- **Shortcut:** Cmd+Shift+U on macOS, Ctrl+Shift+U elsewhere. Hidden, and does nothing, with one account.
- **Windows:** later. Links there need Developer Mode or an administrator, so the feature is off on Windows.
- **Closing Claude:** Ctrl+C twice, through the same key encoder as `kaze keys`. Tried on Claude 2.1.358: it quits
  in under a second from an empty prompt. `/exit` would misfire in vim mode.
- **How long to wait:** 10 seconds for Claude to quit and the shell to show its prompt.
- **Claude's own question:** Claude asks before it opens a chat that another account owns. Kaze never answers it.

## Decisions

- `accounts.json` sits beside `config.toml`: the names, the ids and the account picked last. Never a login.
  Folders are `claude-accounts/<random id>` beside it, mode 0700.
- A shared item that `~/.claude` lacks: a folder is created there and linked; a file is linked once it exists.
- From `~/.claude.json` an added account gets `mcpServers`, each project's trust and MCP choices, and, when it has
  none yet, the "onboarding done" flag and theme, so a moved chat does not stop at the first-run screens. The
  main account wins on a clash; nothing is deleted. Nothing else is read across.
- A tab has a shell account (its environment, or what Kaze typed) and a live one (what `kaze notify` or
  `kaze statusline` reported while Claude runs). The live one is shown. A folder Kaze does not know is "Other".
- Shell at its prompt means: the shell itself is the program in front of the pty. When Kaze cannot tell, it
  leaves the tab alone.
- Messages from other tabs are refused while a tab is closing and reopening.
- Worker tabs are left alone: their account is their parent's.

## Tasks

1. **`internal/accounts`:** load and save, add, links and their check, one-way copy, removal, folder to account.
2. **Tabs:** an environment hook per new tab; `StartOpts.Account`.
3. **Reports:** `config_dir` in `notify.Msg`, sent by `kaze notify` and `kaze statusline`.
4. **Window state:** account per tab, usage per account, restore with the account, workers.
5. **Switching:** the cases in the spec, waiting, closing, typing the line per shell, stopping on a timeout.
6. **Controls:** status bar group and list, `switch_account`, palette.
7. **Settings:** Agents, Claude accounts: name, sign in, remove, add; a warning when two logins are the same.
8. **Close out:** renders, a run against a fake `claude` in a real shell, full tests, vet, race, README, HANDOFF.

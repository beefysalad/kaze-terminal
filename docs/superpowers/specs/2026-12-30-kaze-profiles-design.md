# Kaze Profiles

Draft for owner review, 30 December 2026. Design only. Review this first, then the
[implementation plan](../plans/2026-12-30-kaze-profiles.md). Wait for approval before building.

[Interactive mockup](../../design/profiles-mockup.html) · [Two windows](../../design/profiles-mockup.png)

## Why

Everything the owner uses today is personal. Next week they want to open Kaze, create Work,
sign in with work accounts and add projects from scratch. At the end of the day they want to
go back to Personal without stopping a work agent or accidentally using its account.

## What the owner chose

- Each profile has its own accounts, agent data, settings, spaces and workspaces.
  Support multiple accounts per provider within a profile. Switching accounts stays inside
  the profile. Switching profiles changes the whole environment.
- Switch in the current window or open another window. Keep background tabs and agents alive.
- Put the switcher above Spaces. Each profile has an optional default project directory.
- Leave moving spaces and workspaces between profiles for later.

## First use

Keep the current installation as Personal in place, including its existing login arrangements,
saved sessions, workspaces, settings and start folder. No migration wizard or new sign-in.
With only Personal, hide the switcher and preserve today's sidebar spacing. Settings > Profiles
remains available. The mockup starts one step later, with Work already created.

In Settings > Profiles, choose New profile. Enter Work, choose blue and optionally enter or
pick ~/Documents/work. Show the letter preview as the name changes. Create profile opens
a fresh shell there. Work has no saved projects, connected accounts, imported instructions or
running agents. Cancel leaves everything as it was. No copying from Personal by default.

## What belongs where

| Scope | Data and behavior |
| --- | --- |
| Profile | Spaces, tabs, task board, workers, workspace recipes, startup choices, recent folders, restore state, layout and current selection |
| Profile | Theme, keys, notification preferences, terminal and environment settings, templates, agent controls, consent and hook configuration |
| Profile and provider | Account list and default, conversations, history, memory, user instructions, skills, plugins, MCP configuration and provider preferences |
| Account | Provider-managed login, account-specific state and usage. Keep any provider-required separation within the profile. |
| Application | Profile directory listing, display names, colors, last active profile, app version, update installation and About |

Never copy or inspect login secrets. A disconnected Work account must never silently use
Personal. The existing Claude workflow can share chats among accounts in the same profile.
Keep its wait, resume and failure behavior. For Codex and GitHub, verify provider support
before promising an equivalent switch. Git author identity and GitHub authentication are
separate choices. An account change should never rewrite global Git settings.

**Boundary.** Profiles separate Kaze-managed state and supported launch environments.
They run as the same OS user. Files, repository instructions, project-local MCP files,
shell startup scripts, keychains and external services can still be shared. Opening the
same checkout in both profiles exposes the same project files. Explain this during setup.
Do not claim a sandbox. A provider that cannot reliably separate its accounts must say
so before use. Treat any gap in the requested coverage as a decision for the owner.

## Interaction

1. **Sidebar.** Use a colored initial, the name and a chevron above Spaces. Keep the name
   visible in the title bar when multiple profiles exist. Color is a secondary cue.
   In rail mode offer the initial with a tooltip. In hidden mode use the command palette
   or Settings. Reuse the current shell, rounded sheet, Geist and JetBrains Mono.
2. **Switcher.** Mark the current profile. For others show at most a running count.
   Keep project names, chat text and account details out of this menu. Clicking the name
   switches here. The window button or right-click action opens a separate window.
   Include New profile and Manage profiles. Support keyboard navigation, Escape and
   focus return. The top navigation in the HTML is for reviewing the mockup only.
3. **Switch here.** Restore the destination's last space, tab and layout. Never type
   into a hidden tab, answer a consent prompt, or relaunch a running workspace on switch.
   If opening fails, leave the original view and its input focus intact.
4. **Two windows.** If the destination is visible, focus its window and leave the
   source alone. A hidden profile can return in either window. A profile has only one
   live set of sessions. Personal can have Claude running while Work shows an empty shell.
5. **Settings.** Select a profile to inspect its directory and account counts, edit its
   name, color or directory, or explicitly switch. Selecting a row alone never redirects
   other Settings pages. Those edit the window's active profile. Manage accounts there.
6. **Directory.** Use the existing Start folder setting for plain terminals and the
   project picker. Explicit project, restored tab and workspace paths win. Blank means
   home. Validate on save. If a saved folder disappears, warn and fall back to home.
   Changing it leaves existing terminals where they are.

## Proposed details for review

- Use trimmed, nonempty, case-insensitively unique names, up to 32 characters. Renaming
  changes the label only. Use stable internal IDs. Allow repeated colors.
- Remember the most recently focused profile for normal startup. Restore other profiles
  on demand. Resolve a named workspace in the selected profile only. Report a missing
  workspace without searching other profiles.
- A hidden profile can show a generic system alert with its name and no task content,
  respecting its notification preferences. Clicking it returns to the originating tab.
  Kaze agent commands stay inside one profile even with cross-space access enabled.
- Closing a window follows Kaze's existing close protections for that profile. Other
  windows survive. On last-window close or Quit, include hidden sessions and workers
  in the close decision. Cancel keeps them alive. Switching alone never closes anything.
- Leave profile deletion, cloning, synchronization and shared settings out of this first
  design. The mockup uses sample counts, paths and terminal output. It simulates two
  windows and discards edits on reload.

## Acceptance walkthrough

Start with a populated Personal installation. Create Work without touching the original
files. Connect two accounts for a supported provider in Work and switch between them.
Confirm Personal's accounts, instructions and conversations never appear there. Create
a workspace with the same name in each profile and different commands. Start a long
task in Personal, switch to Work, then bring Personal back in another window. The task
continues once, with the same tab and account. Change Work's theme and directory. Quit
and reopen. Verify each profile restores its own state and Personal retains its settings.
Repeat with a failed provider connection and a missing Work directory.

# Kaze Profiles implementation plan

Draft handoff for Claude. No implementation authorized. The owner asked to build later.
Read `docs/HANDOFF.md`, then `CLAUDE.md`, the [design](../specs/2026-12-30-kaze-profiles-design.md)
and the [mockup](../../design/profiles-mockup.html). Confirm approval of the written design
and then the plan before starting. Recheck the code against baseline `786a11c`.
The mockup and its [preview](../../design/profiles-mockup.png) are local files. Include
them with the documents if transferring to another checkout.

## Approach

Keep one application coordinator, one live runtime per open profile and at most one visible
window per runtime. The coordinator owns the profile registry, window routing, global
updates and final shutdown. A runtime owns its configuration, tabs, PTYs, account stores,
agents, control endpoint, workspace runner, alerts and restore writer. The view owns
native handles, input, drawing and transient overlays. A hidden runtime keeps processing
events without drawing. Do not swap global paths, change the app process environment
or move a live PTY into a different profile.

The main risks are Gio's window lifetime and provider behavior. Prove both before
building the settings UI. Each numbered step below starts with a bounded failing test,
then the smallest change to pass, focused tests, formatting and vet. Use temporary homes,
fake provider executables and fake credentials. Never touch the owner's real configuration
or inject global input. Do not commit, push or contact other agents without a request.

## 1. Prove the boundaries

- [ ] In a disposable harness test two Gio windows, hide or detach one view, reattach it,
  close either window and keep the other responsive. Check macOS and Windows. Today
  `cmd/kaze/main.go` starts one `ui.Run`, cleans its Codex launcher and calls `os.Exit`
  when it returns. `internal/ui/window.go` initializes the services inside that window.
  Record which callbacks require a live window. Test queued PTY output, agent completion,
  consent and close while hidden. No background frame loop.
- [ ] Build a capability table by OS, provider and tested version. Verify two distinct
  profiles, two accounts in each, concurrent shells, sign-in state, logout, restart,
  history, settings, hooks, user instructions, plugins, memory and MCP. Test both Kaze
  launches and commands typed in a normal shell. Record results without secrets.
  A fake CLI proves routing only. Confirm real behavior with disposable test identities
  when available. Mark unknowns explicitly.
- [ ] Check Claude's default and added account directories, Codex home and any shared
  daemon or OS credential store, GitHub CLI active account and credential helper,
  Git author identity and existing repo overrides. Check shell startup files and
  inherited API tokens overriding a selection. Verify before treating any environment
  variable as sufficient. Include Windows where `internal/ui/accounts.go` currently
  disables Claude multi-account links.
- [ ] If a provider falls back to Personal or a required platform lacks a safe mechanism,
  block that integration in the new profile, document the precise limitation and
  bring the scope decision to the owner before claiming support. Continue independent
  work. Do not silently reduce the multi-account requirement to Claude alone.

## 2. Add the registry without moving Personal

- [ ] Add `internal/profiles` with a versioned registry, immutable ID, validated display
  name, palette color and last-focused ID. Keep project paths and account metadata out
  of the global file. Use a reserved Personal ID independent of its editable label.
  Proposed paths relative to the existing directory containing `config.Path()` are
  `profiles.json` and `profiles/<generated-id>/config.toml`. Personal keeps the existing
  config path, account directories and provider defaults. No copying or relinking.
- [ ] Test empty install, populated upgrade, repeated upgrade, name collisions, invalid
  IDs, path traversal, links or junctions escaping a managed root, corrupt or newer
  registry, concurrent launches and interrupted writes. A missing registry with existing
  profile directories needs recovery, never automatic replacement. Preserve unknown data.
- [ ] Serialize registry changes across processes, validate a fresh read under lock,
  stage new directories privately, publish with atomic replacement and report write errors.
  On failure keep the old selection and files. Clean only verified newly created staging
  data. Never delete existing profiles. With no writable config directory preserve existing
  single-profile behavior and explain why creation is unavailable.

## 3. Route storage and startup explicitly

- [ ] Pass a resolved profile descriptor through `cmd/kaze/main.go` and `ui.Options`.
  Remove the second implicit `config.Path()` lookup in `internal/ui/window.go`.
  Resolve profile before loading config, shell, keys, accounts, restore and startup.
  Keep CLI hooks and control commands on their early dispatch paths.
- [ ] Audit `cfgPath`, user-home lookups and package globals. Cover `internal/config`,
  `workspaces`, `sessionstate`, `internal/ui/{startup,session_restore,workspace_run}.go`,
  templates, tour state, agent docs, skills, usage, account selection and notification
  settings. Keep updates app-wide. Coordinate single-instance integrations such as
  Discord so a hidden profile never publishes the wrong project.
- [ ] Reuse `start_dir`, `config.ResolveStartDir` and `internal/ui/start_dir.go` for
  both settings entry points and the project picker. Preserve explicit launch directories.
  Bind asynchronous picker replies to their originating profile. Test missing directories,
  blank paths, cancellation and switching while a picker is open.
- [ ] Use duplicate workspace names and tab IDs in separate test roots. Verify startup,
  `--workspace`, autosave, crash recovery, lock contention, key reload and settings writes
  stay local. A second process must focus or refuse an already owned runtime before
  launching its startup commands. Never restore from another root after a load failure.

## 4. Bind providers and accounts to the runtime

- [ ] Build child environments per profile and account in `internal/tabs`, launchers,
  workspace commands, restored tabs, workers and status probes. Replace conflicting
  inherited provider selectors and credentials for fresh profiles, including Windows
  case variants. Keep required OS variables. Avoid logging values. Recheck after shell
  startup. Never redirect the owner's real home globally.
- [ ] In `internal/accounts/{accounts,shared,sync,remove,login}.go` make the primary
  Claude directory explicit. Currently `mainDir()` derives it from home and Main
  normally unsets `CLAUDE_CONFIG_DIR`. Work's Main must use its own explicit directory,
  even with only one account. Resolve hook reports against that runtime's store.
  Limit sharing, sync, recovery and removal to that profile. Test malformed links,
  missing accounts, switching while busy, resume failure and identical account names.
- [ ] Align `internal/agentdocs`, `skills`, `claudesetup`, `codexsetup`, `codexlaunch`
  and the corresponding UI paths. The existing window builds paths under the OS home
  while agent docs can honor `CODEX_HOME`. Ensure hook installation, editing, detection,
  status and launches agree. Preserve launcher cleanup after PTYs release it.
- [ ] For each verified provider store local account IDs, labels and default selection.
  Use provider-native login and logout. Never store tokens or copy login files. Implement
  Codex and GitHub selection using the verified mechanisms from step 1. Keep Git author
  configuration scoped and visible separately. Distinguish switching a default for future
  tabs from migrating an active chat. Never restart an unsupported live session silently.

## 5. Separate runtime lifetime from window lifetime

- [ ] Extract runtime ownership from `internal/ui/window.go` incrementally behind tests.
  Keep exactly one event owner per runtime. Queue callbacks against stable runtime IDs
  and view generations. Detach input, overlays and stale redraw callbacks on switch.
  Preserve terminal buffers, workers, timers and pending prompts. Never run Gio calls
  inline on the AppKit callback thread.
- [ ] Implement activate, open separately, focus existing, close and quit in the coordinator.
  Prepare the destination before detaching the source. If initialization fails, keep the
  source usable. Test rapid switches, simultaneous opens, close cancellation, partial
  startup failure, hidden completion, stale events and same-profile reselection.
- [ ] Bind `internal/notify`, `internal/control`, `cmd/kaze/control.go` and worker
  ownership to the originating runtime. Use separate endpoint credentials. Never trust
  a caller-supplied profile name as authority. Test identical tab IDs, names and folders
  with cross-space access enabled. Lists, reads, sends, waits, consent, reports and kills
  must never cross profiles. Route system notification clicks back to the owning tab.
- [ ] Save each runtime independently. Coordinate last-window close and global update
  restart across hidden sessions. Clean up each listener and launcher once, only after
  its sessions release them. Exit only after final shutdown. Test a timed-out ConPTY.

## 6. Build the approved views

- [ ] Extend `internal/ui/sidebar*.go`, frame layout, title bar and palette. Reuse
  existing popup, ink, focus and motion helpers. With one profile preserve the current
  layout exactly. Test rail, hidden sidebar, long labels, narrow windows, DPI, all themes
  and reduced motion. Verify hit areas and overlay ordering with pending consent.
- [ ] Add Settings > Profiles, create and edit forms, live initial and color preview,
  validated directory picker, account summary, active indicator and explicit Switch.
  No mockup navigation bar or sample data. Test cancel, keyboard focus, duplicate names,
  failed saves, renames with live sessions and opening a profile already visible elsewhere.
- [ ] Compare all five mockup views by eye. Verify first-run Personal with hidden switcher
  separately. Check both native window frames on macOS and Windows.

## 7. Verify and hand back

- [ ] Run focused package tests after each step. Finish with `go test ./...`,
  `go vet ./...` and race tests for the registry, runtime, control and account paths
  on supported hosts. Run timing-sensitive failures alone and record unresolved gaps.
- [ ] Run the design walkthrough on a disposable populated install and a fresh install.
  Compare Personal fixtures before and after creating Work. Include a bundled macOS
  launch with a temporary home and a Windows build. Check idle CPU with a hidden runtime.
  Record verified versions, platform limitations and any remaining owner decisions.
- [ ] Confirm rollback with a disposable older build after clean shutdown. Personal must
  remain readable. Keep new profile directories intact. Never downgrade a live session.
- [ ] Update user guidance, handoff and screenshot needs as part of the future feature.
  Follow the repository's branch, review and post-merge release rules when authorized.
  This document alone does not start a feature branch or a release.

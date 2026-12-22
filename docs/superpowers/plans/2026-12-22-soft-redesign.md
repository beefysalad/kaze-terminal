# Soft redesign: plan

Spec: `docs/superpowers/specs/2026-12-22-soft-redesign-design.md`. Branch `feat/soft-redesign`, main checkout,
no worktree. One implementer at a time: all tasks share package `internal/ui`.

Each task: failing test first (bounded), smallest change, `gofmt`, `go vet`, package tests, headless PNGs in
Midnight and Washi compared with the mockup, one or more local commits. Existing tests that pin an old
size, line or capital label are updated on purpose and named in the report; tests of behaviour are not weakened.

1. **Surfaces and frame.** Derived surface tokens with contrast tests over all themes. Bar 48, status 36,
   gutters, rounded sheet holding strip, terminal, dock, board, documents, empty state. Traffic lights and caption buttons.
2. **Title bar and status bar.** Crumb, search field, icon buttons, badge, groups, meters, popovers of the status bar.
3. **Sidebar and rail.** Spaces, agents, worker lines, docs, trays, workspaces section, filter, tooltip.
4. **Tab strip and dock tabs.** Filled selected tab, rename editor, overflow scroll, dock header.
5. **Floating surfaces.** Palette, alert cards, find bar, workspace banner, worker consent, tour card, board cards.
6. **Settings.** Sheet, menu, cards, every control, workspaces list and editor, dialogs, updates, about.
7. **Motion.** Config key, settings row, transition helper, glides and fades, wake and allocation tests.
8. **Close out.** Whole-app renders in all ten themes and at narrow sizes, full tests, vet, race, Windows
   cross-build, README and HANDOFF, final review.

# Soft redesign: one rounded sheet (design)

Date: 2026-12-22. The owner approved the mockup and said to build it.
Mockup: https://claude.ai/artifact/12bBd78UgG8x8XFDRWH8LY (private), source in
`docs/design/soft-redesign-mockup.html`. The mockup decides looks; the 0.49.1 code decides behaviour.
Builder's calls are marked **(call)**.

## Intent

Kaze feels sharp: hairlines, square joins, tight rows. Make it soft and premium without changing what
anything does. Areas are separated by shade, not lines. No feature, shortcut, label meaning or hit target is lost.

## Surfaces

Derived from each of the ten themes, never per-theme constants:

| Token | Value | Used for |
|---|---|---|
| Shell | `UI.Chrome` 30% toward black (light themes 4%) | title bar, sidebar, status bar, gutters |
| Sheet | `Term.BG`, unchanged | terminal, tab strip, board, documents, settings pane |
| Lift | `Term.BG` 9% toward `Term.FG` | selected tab, buttons on the sheet |
| Side | Shell 12% toward `Term.FG` | selected row on the shell, meter tracks |
| Hover | `Term.BG` 4.5% toward `Term.FG` | hovered rows, settings cards |
| Pop | `UI.ToastBG` | palette, alert cards, popovers |

Text is nudged with `render.Readable` to 4.5:1 on every surface it is drawn on, in all ten themes.

## Geometry (dp)

- Title bar 48, status bar 36, 10 gutter left and right of the body; the body is sidebar plus sheet.
- Sheet radius 16, clipped on all four corners. The strip (48: 6 padding round 36 tabs) is inside the sheet.
  Terminal padding 14 sideways **(call)**, so no cell reaches a rounded corner.
- Sidebar 258 full, rail 52 and hidden as today, left or right as today. Space rows 40, agent rows 34, radius 10.
- Palette 600 wide, radius 18, rows 40. Alert card 380, radius 16. Settings sheet 880 x 640, radius 20, cards 14.
- Buttons, fields and segmented controls radius 10 to 11; key caps 6.
- Removed: the title, sidebar, strip and status hairlines, the accent bar on the active space, and the accent
  line on the active tab. A fill marks the selection. Keyboard focus rings stay.

## Text

Geist in the chrome, JetBrains Mono for the grid, folders, branches, commands, keys. No new font. Section
labels change from capitals to sentence case (Spaces, Agents, Waiting on you). No emoji or symbol icons.

## Motion

New `motion` key in config.toml, `"full"` (default) or `"off"`, and a row in Settings, Appearance.
Full: the selection fill glides (240 ms, ease out) between tabs, spaces and settings pages, toggles and
segmented controls; the palette, settings sheet and alert cards fade in. Off: every change is instant.
Floating surfaces (popovers and cards too) only fade: they are painted at their final place, so a click lands
on what is seen, and on the frame where one is still wholly transparent it takes no click.
Terminal content never animates and input is never delayed: hit targets move at once, only paint glides.
Frames are requested only while a transition runs; an idle window requests none. An unfocused window and
bench mode snap **(call)**. Changing the sidebar width snaps, so the PTY resizes once **(call)**.

## Must not regress

- 0 allocations on unchanged frames, existing caches, no idle wakeups; hit rectangles match what is drawn.
- Windows caption buttons, drag areas and macOS traffic lights work at the new bar height.
- Narrow windows still compact as today; the dock, find bar, board, documents, tour, banners, consent and
  rename or filter editors stay usable and inside the sheet.

## Out of scope

New features, website, version bump and release (a release PR follows the owner's merge).

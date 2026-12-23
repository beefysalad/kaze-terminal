# Quiet idle agents, and dragging tabs and spaces: design

Date: 2026-12-24. Branches: `feat/quiet-idle-agents`, then `feat/drag-reorder`.
The owner picked option A of four mockups and approved the drag prototype and its rules.

## Intent

Idle agents take as much room and attention as working ones, and tabs and spaces cannot be put in the
owner's own order. Make idle agents quiet, and make both lists draggable with smooth motion.

## Part 1: quiet idle agents

- An idle row is 28 dp (others stay 34): dimmed logo, the task first, then the space in muted text, then
  how long it has been idle. No grey dot.
- Newest first. A freshly finished agent is bright with its green dot until its tab is seen.
- Three rows show, then "N more" opens the rest and "Show fewer" closes it. Never "1 more": that row shows.
- Never tucked under "N more": a finished agent not seen yet, the shown session, an agent with workers,
  running subagents or open documents.
- A click on "Idle N" folds the group. While folded, a parent whose worker needs you or is working still
  shows, and the heading has a green dot when a finished agent is hidden.
- A filter shows every match, ignoring the fold and the limit.
- The idle time counts from the end of the last turn, or from the start of a session with no turn yet. An
  agent found only by its process has no time.
- The fold and "N more" last while Kaze runs, like the other folds. The rail does not change.

## Part 2: dragging

- Tabs drag sideways in the strip, spaces up and down in the sidebar. A drag starts after 5 dp; a plain
  click still selects.
- The held one lifts and follows the pointer, the others slide aside, and it settles on release. All of it
  goes through the motion gate: with Motion off, everything jumps into place.
- The order is kept across restarts.
- A tab stays in its space (a space is its project folder). Shell can go anywhere.
- An agent's workers move with it; a worker cannot be dragged on its own.
- Holding a tab or space at the edge of a list that scrolls, scrolls it.
- Escape, or losing the pointer, puts it back.

## Approaches

A (picked): a quiet list in place. B: one line with logos, smallest but hides most. C: idle agents under
their space, a calmer Agents list but one more click.

## Non-goals

Dragging a tab to another space or window, dragging agents or workspaces, reordering in the rail.

## Constraints

No allocation and no wake on an unchanged frame. Ink stays at 4.5:1 or better in every theme.

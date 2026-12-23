package ui

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/beefysalad/kaze-terminal/internal/subagents"
)

// Idle agents are quieter than the rest: shorter rows, and past idleShown of
// them the others wait behind an "N more" line.
const (
	sideIdleHeadH, sideIdleRowH = 28, 28
	idleShown                   = 3
)

// agentsView is the part of the Agents list the sidebar draws.
type agentsView struct {
	Rows   []agentRow
	Counts [3]int // agents per group, the ones not drawn included
	Hidden int    // idle agents behind the "N more" line
	Toggle bool   // the "N more" or "Show fewer" line is drawn
	Unseen bool   // the folded idle group hides a finished agent not seen yet
}

// shownAgents leaves out the idle agents that are folded away or past the
// first few. A filter shows them all. Rows are in buildAgents' order: idle last.
func shownAgents(rows []agentRow, st sideState) agentsView {
	v := agentsView{Rows: rows, Counts: agentCounts(rows)}
	n := v.Counts[agentIdle]
	if st.filter != "" || n == 0 || !st.idleFolded && n <= idleShown {
		return v
	}
	first := 0
	for rows[first].Worker || rows[first].State != agentIdle {
		first++
	}
	kept := append(make([]agentRow, 0, len(rows)), rows[:first]...)
	for i, nth := first, 0; i < len(rows); nth++ {
		block := agentBlock(rows, i)
		i += len(block)
		if !hidesIdle(block, nth, st) {
			kept = append(kept, block...)
			continue
		}
		v.Hidden++
		for _, r := range block {
			v.Unseen = v.Unseen || st.idleFolded && r.Mark == markDone
		}
	}
	switch {
	case st.idleFolded:
		v.Rows, v.Hidden = kept, 0
	case v.Hidden <= 1:
		v.Hidden = 0 // the line would take the room of the one row it hides
	case st.idleAll:
		v.Hidden, v.Toggle = 0, true
	default:
		v.Rows, v.Toggle = kept, true
	}
	return v
}

// agentBlock is the agent at i with its workers.
func agentBlock(rows []agentRow, i int) []agentRow {
	end := i + 1
	for end < len(rows) && rows[end].Worker {
		end++
	}
	return rows[i:end]
}

// hidesIdle reports whether an idle agent's block, the nth of them, is folded
// away or past the first few.
func hidesIdle(block []agentRow, nth int, st sideState) bool {
	if st.idleFolded {
		return !liveWorker(block[1:])
	}
	return nth >= idleShown && !idleStays(block[0], len(block) > 1, st)
}

// idleAllDrawn reports whether shownAgents leaves nothing out.
func idleAllDrawn(rows []agentRow, st sideState) bool {
	if st.filter != "" {
		return true
	}
	if st.idleFolded {
		return false
	}
	hidden, nth := 0, 0
	for i := 0; i < len(rows); {
		block := agentBlock(rows, i)
		i += len(block)
		if block[0].State == agentIdle {
			if hidesIdle(block, nth, st) {
				hidden++
			}
			nth++
		}
	}
	return st.idleAll || hidden <= 1
}

// idleStays reports whether an idle agent is drawn however far down it is.
func idleStays(r agentRow, workers bool, st sideState) bool {
	if workers || r.Mark == markDone || r.ID == st.shown || len(r.Docs) > 0 || r.Hidden.Waiting+r.Hidden.Running > 0 {
		return true
	}
	for _, a := range r.Agents {
		if a.State != subagents.Done {
			return true
		}
	}
	return false
}

// liveWorker reports whether a worker row needs the owner or is working.
func liveWorker(rows []agentRow) bool {
	for _, r := range rows {
		if r.State != agentIdle {
			return true
		}
	}
	return false
}

// quiet reports whether r is drawn as an idle agent's short row.
func (r agentRow) quiet() bool { return !r.Worker && r.State == agentIdle }

// agentLabelHeight is the height of a group's label.
func agentLabelHeight(gtx layout.Context, g agentGroup) int {
	if g == agentIdle {
		return gtx.Dp(sideIdleHeadH)
	}
	return gtx.Dp(sideAgentLabelH)
}

// idleHeading draws the idle group's label, a button that folds it.
func (c *chrome) idleHeading(gtx layout.Context, h *sideHits, v agentsView, st sideState, x0, x1, y int) {
	ops, th := gtx.Ops, c.sideTheme()
	r := image.Rect(x0, y, x1, y+gtx.Dp(sideIdleHeadH))
	mid := (r.Min.Y + r.Max.Y) / 2
	fg := th.Muted
	if st.hoverIdle == idleHead {
		fg = th.ActiveFG
	}
	call, sz := c.label(gtx, "Idle "+strconv.Itoa(v.Counts[agentIdle]), 11.5, fg)
	place(ops, call, image.Pt(x0+gtx.Dp(sidePad), mid-sz.Y/2))
	if st.filter != "" {
		return // a filter shows every match: nothing to fold
	}
	icon, side := "down", gtx.Dp(10)
	if st.idleFolded {
		icon = "chevright"
	}
	slot := sidebarAgentColumns(gtx, r, false).dot
	cx := slot + gtx.Dp(7)
	c.icon(gtx, icon, image.Rect(cx-side/2, mid-side/2, cx-side/2+side, mid-side/2+side), fg)
	if v.Unseen {
		d := gtx.Dp(7)
		at := image.Pt(slot-gtx.Dp(9)-d, mid-d/2)
		paint.FillShape(ops, th.Done, clip.Ellipse(image.Rectangle{Min: at, Max: at.Add(image.Pt(d, d))}).Op(ops))
	}
	h.idleHead = r.Intersect(h.list)
}

// idleMoreLine draws the line under the idle agents that opens or closes the rest.
func (c *chrome) idleMoreLine(gtx layout.Context, h *sideHits, v agentsView, st sideState, x0, x1, y int) {
	th := c.sideTheme()
	r := image.Rect(x0, y, x1, y+gtx.Dp(sideIdleRowH))
	text, fg := "Show fewer", th.Muted
	if v.Hidden > 0 {
		text = strconv.Itoa(v.Hidden) + " more"
	}
	if st.hoverIdle == idleMore {
		fg = th.ActiveFG
	}
	call, sz := c.label(gtx, text, 12, fg)
	place(gtx.Ops, call, image.Pt(sidebarAgentColumns(gtx, r, false).name, (r.Min.Y+r.Max.Y-sz.Y)/2))
	h.idleMore = r.Intersect(h.list)
}

// idleLine draws an idle agent: its logo, its task, its space, how long it has
// been idle and, until its tab is seen, the green dot of a finished turn.
func (c *chrome) idleLine(gtx layout.Context, r agentRow, st sideState, rect image.Rectangle) {
	ops, th := gtx.Ops, c.sideTheme()
	on := c.rowShown(r.ID, st)
	under := c.selFill(gtx, rect, on, r.ID == st.hover, st.under)
	bright := on || r.Mark == markDone
	fg, weight, fade := th.Folder, font.Normal, float32(0.4)
	if bright {
		fg, fade = th.ActiveFG, 0
	}
	if r.Mark == markDone {
		weight = font.SemiBold
	}
	mid := (rect.Min.Y + rect.Max.Y) / 2
	cols := sidebarAgentColumns(gtx, rect, false)
	c.rowLogo(gtx, r.Name, cols.logo, mid, fg, fade)
	if r.Mark != markNone {
		m := gtx.Dp(14)
		c.sideMark(gtx, image.Rect(cols.dot, mid-m/2, cols.dot+m, mid-m/2+m), r.Mark, false, under)
	}
	if age := agentAge(gtx.Now, r.Since); age != "" {
		call, sz := c.fitSide(gtx, age, 11.5, gtx.Dp(30), th.Muted)
		place(ops, call, image.Pt(cols.ageRight-sz.X, mid-sz.Y/2))
	}
	task, space := r.Subtitle, r.Space
	if task == "" || task == space {
		task, space = r.Space, ""
	}
	x, room := cols.name, max(cols.right-cols.name, 0)
	call, sz := c.fitSideWeight(gtx, task, 12.5, room, fg, weight)
	place(ops, call, image.Pt(x, mid-sz.Y/2))
	x += sz.X + gtx.Dp(8)
	if room := cols.right - x; space != "" && room > gtx.Dp(16) {
		call, sz := c.fitSide(gtx, space, 11.5, room, th.Muted)
		place(ops, call, image.Pt(x, mid-sz.Y/2))
	}
}

// rowLogo draws an agent's logo in its 14 dp slot at x, faded into the sidebar by
// fade. Claude's is drawn a little wider than the slot.
func (c *chrome) rowLogo(gtx layout.Context, name string, x, mid int, fg color.NRGBA, fade float32) {
	slot := gtx.Dp(14)
	px := slot
	if name == "claude" {
		px = gtx.Dp(17)
	}
	shell := c.surf.Shell
	if logo, img := agentLogo(name, px, mix(agentLogoColor(name, fg), shell, fade)); img != nil {
		off := op.Offset(image.Pt(x+(slot-px)/2, mid-px/2)).Push(gtx.Ops)
		logo.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		off.Pop()
		return
	}
	c.icon(gtx, "terminal", image.Rect(x, mid-slot/2, x+slot, mid+slot/2), mix(fg, shell, fade))
}

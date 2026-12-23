package ui

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// badgeInk is the dark letter on a space's coloured badge, the same in every theme.
var badgeInk = color.NRGBA{R: 0x0b, G: 0x0d, B: 0x12, A: 0xff}

// layoutSidebar paints the sidebar into size and returns where its parts are: the
// Spaces header with its search and + icons, the filter field while it is open, the
// pinned Settings row, the scrolling list of spaces and agents, and the workspaces
// section pinned to the bottom.
func (c *chrome) layoutSidebar(gtx layout.Context, m sideModel, st sideState, size image.Point) sideHits {
	ops, th := gtx.Ops, c.sideTheme()
	var h sideHits
	if !st.under {
		paint.FillShape(ops, th.Chrome, clip.Rect{Max: size}.Op())
	}
	x0, x1 := sideX(gtx, size.X, st.right)
	root := clip.Rect{Max: size}.Push(ops)
	defer root.Pop()

	pad, gap := gtx.Dp(sidePad), gtx.Dp(8)
	hitPad := gtx.Dp(4)
	y := 0

	c.spacesHeader(gtx, &h, st, x0, x1)
	y += gtx.Dp(sideHeadH)

	// The filter field, opened by the search icon.
	if st.filterOpen {
		fieldH := gtx.Dp(32)
		h.filter = image.Rect(x0, y, x1, y+fieldH)
		outlined(gtx, h.filter, gtx.Dp(sideRadius), c.surf.Sheet, mix(c.surf.Sheet, th.ActiveFG, 0.10))
		ftxt, fcol := "Filter spaces and agents…", th.Muted
		if st.filter != "" {
			ftxt, fcol = st.filter, th.ActiveFG
		}
		if st.ed == nil {
			fCall, fSize := c.fitSide(gtx, ftxt, 12.5, h.filter.Dx()-2*pad, fcol)
			place(ops, fCall, image.Pt(h.filter.Min.X+pad, h.filter.Min.Y+(fieldH-fSize.Y)/2))
		} else {
			c.lineEditor(gtx, st.ed, h.filter, ftxt, fcol, pad)
		}
		y += fieldH + gap
	}

	// The pinned Settings row.
	closeCall, closeSize := c.closeMark(gtx, th.Muted)
	if st.settings {
		rowH := gtx.Dp(34)
		r := image.Rect(x0, y, x1, y+rowH)
		fg := th.Muted
		if st.settingsOn {
			fg = th.ActiveFG
		}
		c.rowFill(gtx, r, st.settingsOn, false)
		call, sz := c.label(gtx, "Settings", 13, fg)
		place(ops, call, image.Pt(r.Min.X+pad, r.Min.Y+(rowH-sz.Y)/2))
		cx := r.Max.X - pad - closeSize.X
		place(ops, closeCall, image.Pt(cx, r.Min.Y+(rowH-closeSize.Y)/2))
		h.settings = r
		h.settingsClose = image.Rect(cx-hitPad, r.Min.Y, r.Max.X, r.Max.Y)
		y += rowH + gtx.Dp(4)
	}

	// The workspaces section takes at most half the sidebar, from the bottom.
	secTop := size.Y
	if len(m.Runs) > 0 {
		secH := gtx.Dp(sideRunHeadH)
		for _, run := range m.Runs {
			secH += gtx.Dp(sideRunH)
			if !st.runFolded[run.Run] {
				secH += len(run.Members) * gtx.Dp(sideMemberH)
			}
		}
		secH = min(secH+gtx.Dp(sideRunPad), max(size.Y/2, 0))
		secTop = size.Y - secH
	}
	h.list = image.Rect(0, min(y, secTop), size.X, secTop)

	c.sideList(gtx, &h, m, st, closeCall, closeSize)
	if len(m.Runs) > 0 {
		c.sideRuns(gtx, &h, m, st, secTop, size, closeCall, closeSize)
	}
	return h
}

// spacesHeader draws the Spaces heading with the search and + icon buttons at its right.
func (c *chrome) spacesHeader(gtx layout.Context, h *sideHits, st sideState, x0, x1 int) {
	ops, th := gtx.Ops, c.sideTheme()
	hdH, btn := gtx.Dp(sideHeadH), gtx.Dp(sideIconBtn)
	by, end := (hdH-btn)/2, x1-gtx.Dp(2)
	h.plus = image.Rect(end-btn, by, end, by+btn)
	h.search = image.Rect(h.plus.Min.X-btn, by, h.plus.Min.X, by+btn)
	call, sz := c.labelW(gtx, "Spaces", 12, th.Muted, font.Medium)
	place(ops, call, image.Pt(x0+gtx.Dp(sidePad), (hdH-sz.Y)/2))
	for _, b := range [...]struct {
		kind sideBtn
		r    image.Rectangle
		icon string
		on   bool
	}{{btnSearch, h.search, "search", st.filterOpen}, {btnPlus, h.plus, "plus", false}} {
		fg := th.Muted
		switch {
		case st.hoverBtn == b.kind:
			fg = th.ActiveFG
			paint.FillShape(ops, c.bars.iconHover, clip.UniformRRect(b.r, gtx.Dp(9)).Op(ops))
		case b.on:
			fg = th.Accent
		}
		ic := min(gtx.Dp(15), b.r.Dx(), b.r.Dy())
		cx, cy := (b.r.Min.X+b.r.Max.X)/2, (b.r.Min.Y+b.r.Max.Y)/2
		c.icon(gtx, b.icon, image.Rect(cx-ic/2, cy-ic/2, cx-ic/2+ic, cy-ic/2+ic), fg)
	}
}

// spaceSpan is a space line's height with its gap and its documents.
func spaceSpan(gtx layout.Context, s spaceEntry) int {
	return gtx.Dp(sideSpaceH) + gtx.Dp(sideSpaceGap) + len(s.Docs)*gtx.Dp(sideDocH)
}

// agentCounts is how many agent rows each group has.
func agentCounts(rows []agentRow) (n [3]int) {
	for _, r := range rows {
		if !r.Worker {
			n[r.State]++
		}
	}
	return n
}

// agentsSpan is the Agents section's height: its header, a label per group present
// and a row per agent; 0 for no agents.
func agentsSpan(gtx layout.Context, rows []agentRow) int {
	return agentsSpanState(gtx, rows, sideState{})
}
func agentsSpanState(gtx layout.Context, rows []agentRow, st sideState) int {
	if len(rows) == 0 {
		return 0
	}
	h := gtx.Dp(sideAgentHeadH) + gtx.Dp(sideAgentPad)
	v := shownAgents(rows, st)
	for _, r := range v.Rows {
		h += agentRowHeight(gtx, r) + agentChildrenHeight(gtx, r, st)
	}
	for g, n := range v.Counts {
		if n > 0 {
			h += agentLabelHeight(gtx, agentGroup(g))
		}
	}
	if v.Toggle {
		h += gtx.Dp(sideIdleRowH)
	}
	return h
}

// agentRowHeight is an agent's own row, without what hangs under it.
func agentRowHeight(gtx layout.Context, r agentRow) int {
	if r.quiet() {
		return gtx.Dp(sideIdleRowH)
	}
	h := gtx.Dp(sideAgentRowH)
	if workerAttention(r) {
		h += gtx.Dp(sideWaitH)
	}
	return h
}

// sideContent is the scrolled list's content: where the Agents section starts
// when it follows the spaces, and the whole height. Drawing and reveal share it.
func sideContent(gtx layout.Context, m sideModel, st sideState) (agentsAt, total int) {
	for _, s := range m.Spaces {
		agentsAt += spaceSpan(gtx, s)
	}
	agentsH := agentsSpanState(gtx, m.Agents, st)
	if agentsAt > 0 && agentsH > 0 {
		agentsAt += gtx.Dp(sideSectionGap)
	}
	return agentsAt, agentsAt + agentsH
}

// sideList draws the scrolled spaces and the Agents section, clipped to h.list, and
// records hits for the visible parts only. While everything fits, the Agents section
// sits at the bottom of the list; otherwise it follows the spaces and scrolls.
func (c *chrome) sideList(gtx layout.Context, h *sideHits, m sideModel, st sideState, closeCall op.CallOp, closeSize image.Point) {
	ops, th := gtx.Ops, c.sideTheme()

	agentsAt, total := sideContent(gtx, m, st)
	agentsH := agentsSpanState(gtx, m.Agents, st)
	h.scrollMax = max(0, total-h.list.Dy())
	if total == 0 && st.filter != "" && !h.list.Empty() {
		h.noMatches = true
		x0, _ := sideX(gtx, h.list.Dx(), st.right)
		call, sz := c.label(gtx, "No matches", 12.5, th.Muted)
		place(ops, call, image.Pt(x0+gtx.Dp(sidePad), h.list.Min.Y+gtx.Dp(16)-sz.Y/2))
	}
	scroll := min(max(st.scroll, 0), h.scrollMax)

	if h.list.Empty() {
		return
	}
	cl := clip.Rect(h.list).Push(ops)
	defer cl.Pop()
	y := h.list.Min.Y - scroll
	if st.drag != nil {
		c.dragSpaces(gtx, h, m.Spaces, st, y, closeCall, closeSize)
	} else {
		for _, s := range m.Spaces {
			c.spaceLine(gtx, h, s, st, y, closeCall, closeSize)
			y += spaceSpan(gtx, s)
		}
	}
	if agentsH > 0 {
		y = h.list.Min.Y - scroll + agentsAt
		if total <= h.list.Dy() {
			y = h.list.Max.Y - agentsH
		}
		c.agentsSection(gtx, h, m.Agents, st, y)
	}
}

// spaceDrag is where a drag paints the spaces.
type spaceDrag struct {
	r *reorder[string]
	m *motionGate
}

// dragSpaces draws the spaces away from their places, the held one last, on a
// raised card. Hits stay where the lines will be.
func (c *chrome) dragSpaces(gtx layout.Context, h *sideHits, spaces []spaceEntry, st sideState, y int, closeCall op.CallOp, closeSize image.Point) {
	st.hoverSpace, st.hoverDoc = "", 0
	line := func(s spaceEntry, y int, held bool) {
		dy := st.drag.r.shift(st.drag.m, s.Key)
		off := op.Offset(image.Pt(0, dy)).Push(gtx.Ops)
		defer off.Pop()
		if held {
			x0, x1 := sideX(gtx, h.list.Dx(), st.right)
			card := image.Rect(x0, y, x1, y+spaceSpan(gtx, s)-gtx.Dp(sideSpaceGap))
			c.softShadow(gtx, card, gtx.Dp(sideRadius))
			paint.FillShape(gtx.Ops, c.surf.Side, clip.UniformRRect(card, gtx.Dp(sideRadius)).Op(gtx.Ops))
		}
		c.spaceLine(gtx, h, s, st, y, closeCall, closeSize)
		if s.Key == st.space {
			h.selSpace.rect = h.selSpace.rect.Add(image.Pt(0, dy))
			if held {
				h.selSpace = sideSel{} // its card is its fill
			}
		}
	}
	heldY, held := 0, -1
	for i, s := range spaces {
		if s.Key == st.drag.r.held {
			heldY, held = y, i
		} else {
			line(s, y, false)
		}
		y += spaceSpan(gtx, s)
	}
	if held >= 0 {
		line(spaces[held], heldY, true)
	}
}

// spaceLine draws a space and the documents of sessions without an agent row.
func (c *chrome) spaceLine(gtx layout.Context, h *sideHits, s spaceEntry, st sideState, y int, closeCall op.CallOp, closeSize image.Point) {
	ops, th := gtx.Ops, c.sideTheme()
	x0, x1 := sideX(gtx, h.list.Dx(), st.right)
	gap := gtx.Dp(10)
	rect := image.Rect(x0, y, x1, y+gtx.Dp(sideSpaceH))
	bx := x0 + gtx.Dp(9)
	side := gtx.Dp(22)
	c.docLines(gtx, h, sideRow{Docs: s.Docs}, st, bx+side+gtx.Dp(2), x1, rect.Max.Y+gtx.Dp(sideSpaceGap), closeCall, closeSize)
	if !rect.Overlaps(h.list) && st.drag == nil { // a dragged list paints it elsewhere
		return
	}
	on := s.Key == st.space && !st.settingsOn && st.doc == 0
	fg := th.Folder
	if on {
		fg = th.ActiveFG
	}
	c.selFill(gtx, rect, on, st.hoverSpace == s.Key, st.under)
	if on {
		var key sigHash
		key.str(s.Key)
		h.selSpace = sideSel{uint64(key), rect}
	}
	mid := rect.Min.Y + rect.Dy()/2
	badge := image.Rect(bx, mid-side/2, bx+side, mid-side/2+side)
	paint.FillShape(ops, s.Color, clip.UniformRRect(badge, gtx.Dp(7)).Op(ops))
	bCall, bSize := c.labelW(gtx, string(s.Badge), 12, badgeInk, font.Bold)
	place(ops, bCall, image.Pt(badge.Min.X+(side-bSize.X)/2, mid-bSize.Y/2))

	count, ccol := strconv.Itoa(s.Count)+" tabs", th.Muted
	switch {
	case s.Waiting > 0:
		count, ccol = strconv.Itoa(s.Waiting)+" waiting", th.Needs
	case s.Count == 1:
		count = "1 tab"
	}
	cCall, cSize := c.label(gtx, count, 12, ccol)
	cx := rect.Max.X - gtx.Dp(sidePad) - cSize.X
	place(ops, cCall, image.Pt(cx, mid-cSize.Y/2))
	nx := badge.Max.X + gap
	nCall, nSize := c.fitSideWeight(gtx, s.Name, 13, cx-gap-nx, fg, font.SemiBold)
	place(ops, nCall, image.Pt(nx, mid-nSize.Y/2))
	h.spaces = append(h.spaces, sideKeyHit{key: s.Key, rect: rect.Intersect(h.list)})
}

// agentAge is the time since an agent's turn began or ended: "now", "5m", "2h" or "3d"; "" for none.
func agentAge(now, since time.Time) string {
	if since.IsZero() {
		return ""
	}
	switch d := now.Sub(since); {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	default:
		return strconv.Itoa(int(d/(24*time.Hour))) + "d"
	}
}

// agentAges folds the ages drawn, as they read, into one number, so the retained
// ops are rebuilt when a shown age changes and not otherwise.
func agentAges(now time.Time, rows []agentRow, st sideState) (key uint64) {
	all := idleAllDrawn(rows, st)
	nth := 0
	for i := 0; i < len(rows); {
		block := agentBlock(rows, i)
		i += len(block)
		if block[0].State == agentIdle {
			nth++
			if !all && hidesIdle(block, nth-1, st) {
				continue
			}
		}
		for _, r := range block {
			if !r.Since.IsZero() {
				key = key*1099511628211 + ageBucket(now.Sub(r.Since)) + 1
			}
		}
	}
	return key
}

// ageBucket numbers what agentAge writes for d.
func ageBucket(d time.Duration) uint64 {
	switch {
	case d < time.Minute:
		return 0
	case d < time.Hour:
		return uint64(d / time.Minute)
	case d < 48*time.Hour:
		return 60 + uint64(d/time.Hour)
	}
	return 120 + uint64(d/(24*time.Hour))
}

// agentsSection draws the Agents heading and its rows from y down, grouped Needs
// you, Working and Idle; a click on a row shows that session.
func (c *chrome) agentsSection(gtx layout.Context, h *sideHits, rows []agentRow, st sideState, y int) {
	ops, th := gtx.Ops, c.sideTheme()
	x0, x1 := sideX(gtx, h.list.Dx(), st.right)
	pad := gtx.Dp(sidePad)
	hdH, labelH := gtx.Dp(sideAgentHeadH), gtx.Dp(sideAgentLabelH)
	call, sz := c.labelW(gtx, "Agents", 12, th.Muted, font.Medium)
	place(ops, call, image.Pt(x0+pad, y+(hdH-sz.Y)/2))
	y += hdH
	v := shownAgents(rows, st)
	rows = v.Rows
	names := [2]string{"Needs you ", "Working "}
	last := agentGroup(-1)
	for i, r := range rows {
		if r.quiet() && last != agentIdle {
			last = agentIdle
			c.idleHeading(gtx, h, v, st, x0, x1, y)
			y += gtx.Dp(sideIdleHeadH)
		} else if !r.Worker && r.State != last {
			last = r.State
			lcol := th.Muted
			if r.State == agentNeeds {
				lcol = th.Needs
			}
			lCall, lSize := c.label(gtx, names[r.State]+strconv.Itoa(v.Counts[r.State]), 11.5, lcol)
			place(ops, lCall, image.Pt(x0+pad, y+(labelH-lSize.Y)/2))
			y += labelH
		}
		rect := image.Rect(x0, y, x1, y+agentRowHeight(gtx, r))
		y = rect.Max.Y
		childX := rect.Min.X + gtx.Dp(16)
		if r.Worker {
			childX += gtx.Dp(sideWorkerIndent)
		}
		trayY := y
		if !st.trayFolded[r.ID] {
			c.trayLines(gtx, h, sideRow{ID: r.ID, Agents: r.Agents, Hidden: r.Hidden}, image.Rect(childX-gtx.Dp(sideTrayIndent), rect.Min.Y, rect.Max.X, rect.Max.Y), trayY, st.openAgent, c.sideInk())
			trayY += agentTrayHeight(gtx, r)
		}
		closeCall, closeSize := c.closeMark(gtx, th.Muted)
		c.docLines(gtx, h, sideRow{Docs: r.Docs}, st, childX, rect.Max.X, trayY, closeCall, closeSize)
		y += agentChildrenHeight(gtx, r, st)
		if !rect.Overlaps(h.list) {
			continue
		}
		lastWorker := i+1 == len(rows) || !rows[i+1].Worker || rows[i+1].Parent != r.Parent
		if r.quiet() {
			c.idleLine(gtx, r, st, rect)
		} else {
			c.agentLine(gtx, r, st, rect, lastWorker)
		}
		if c.rowShown(r.ID, st) {
			h.selRow = sideSel{uint64(r.ID), rect}
		}
		if r.TrayTotal > 0 {
			fold := image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+gtx.Dp(8), rect.Max.Y)
			icon := "down"
			if st.trayFolded[r.ID] {
				icon = "plus"
			}
			box := image.Rect(fold.Min.X+gtx.Dp(1), rect.Min.Y+(rect.Dy()-gtx.Dp(8))/2, fold.Max.X+gtx.Dp(1), rect.Min.Y+(rect.Dy()+gtx.Dp(8))/2)
			c.icon(gtx, icon, box, th.Muted)
			h.folds = append(h.folds, sideRowHit{id: r.ID, rect: fold.Intersect(h.list)})
		}
		h.rows = append(h.rows, sideRowHit{id: r.ID, rect: rect.Intersect(h.list)})
	}
	if last != agentIdle && v.Counts[agentIdle] > 0 { // folded, with no row left to lead with the heading
		c.idleHeading(gtx, h, v, st, x0, x1, y)
		y += gtx.Dp(sideIdleHeadH)
	}
	if v.Toggle {
		c.idleMoreLine(gtx, h, v, st, x0, x1, y)
	}
}

// agentLine draws one agent row in rect: logo, space name, subtitle, age, state mark.
func (c *chrome) agentLine(gtx layout.Context, r agentRow, st sideState, rect image.Rectangle, lastWorker bool) {
	ops, th := gtx.Ops, c.sideTheme()
	on := c.rowShown(r.ID, st)
	under := c.selFill(gtx, rect, on, r.ID == st.hover, st.under)
	fg := th.Folder
	if on {
		fg = th.ActiveFG
	}
	mid := rect.Min.Y + gtx.Dp(sideAgentRowH)/2
	cols := sidebarAgentColumns(gtx, rect, r.Worker)
	x := cols.logo
	if r.Worker {
		bottom := rect.Max.Y
		if lastWorker {
			bottom = mid
		}
		c.workerBranch(gtx, rect.Min.X+gtx.Dp(16), rect.Min.Y, bottom, mid, rect.Min.X+gtx.Dp(23))
	}
	c.rowLogo(gtx, r.Name, x, mid, fg, 0)
	x = cols.name
	m := gtx.Dp(14)
	c.sideMark(gtx, image.Rect(cols.dot, mid-m/2, cols.dot+m, mid-m/2+m), r.Mark, r.Running, under)
	if age := agentAge(gtx.Now, r.Since); age != "" {
		call, sz := c.fitSide(gtx, age, 11.5, gtx.Dp(30), th.Muted)
		place(ops, call, image.Pt(cols.ageRight-sz.X, mid-sz.Y/2))
	}
	room := max(cols.right-x, 0)
	nameRoom := room
	if !r.Worker {
		nameRoom = min(room, gtx.Dp(110))
	}
	nCall, nSize := c.fitSideWeight(gtx, r.Space, 13, nameRoom, th.ActiveFG, font.SemiBold)
	place(ops, nCall, image.Pt(x, mid-nSize.Y/2))
	if r.Worker {
		if workerAttention(r) {
			call, sz := c.fitSide(gtx, "waiting for you in this tab", 11, max(rect.Max.X-gtx.Dp(8)-x, 0), th.Muted)
			place(ops, call, image.Pt(x, rect.Min.Y+gtx.Dp(35)-sz.Y/2))
		}
		return
	}
	x += nSize.X + gtx.Dp(8)
	if room := cols.right - x; room > 0 && r.Subtitle != "" {
		call, sz := c.fitSide(gtx, r.Subtitle, 12, room, th.Muted)
		place(ops, call, image.Pt(x, mid-sz.Y/2))
	}
}

// rowShown reports whether the agent row of tab id is the selected one.
func (c *chrome) rowShown(id tabs.TabID, st sideState) bool {
	return id == st.shown && !st.settingsOn && st.doc == 0
}

func workerAttention(r agentRow) bool { return r.Worker && r.Mark == markNeeds }

// sideWorkerIndent is how far a worker's row is set in from its parent's.
const sideWorkerIndent = 17

// sidebarAgentColumns reserves the same age and status columns for every row.
// dot is the left edge of the 14 dp state mark slot.
func sidebarAgentColumns(gtx layout.Context, rect image.Rectangle, worker bool) (c struct{ logo, name, right, ageRight, dot int }) {
	gap := gtx.Dp(9)
	c.logo = rect.Min.X + gtx.Dp(sidePad)
	if worker {
		c.logo += gtx.Dp(sideWorkerIndent)
	}
	c.name = c.logo + gtx.Dp(14) + gap
	c.dot = rect.Max.X - gtx.Dp(8) - gtx.Dp(14)
	c.ageRight = c.dot - gap
	c.right = c.ageRight - gtx.Dp(30) - gap
	return
}

func agentTrayHeight(gtx layout.Context, r agentRow) int {
	if len(r.Agents) == 0 && r.Hidden.Total() == 0 {
		return 0
	}
	n := gtx.Dp(sideTrayGap) + len(r.Agents)*gtx.Dp(sideAgentH) + gtx.Dp(sideTrayPad)
	if r.Hidden.Total() > 0 {
		n += gtx.Dp(sideChipH)
	}
	return n
}
func agentChildrenHeight(gtx layout.Context, r agentRow, st sideState) int {
	n := len(r.Docs) * gtx.Dp(sideDocH)
	if !st.trayFolded[r.ID] {
		n += agentTrayHeight(gtx, r)
	}
	return n
}

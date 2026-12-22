package ui

import (
	"image"
	"image/color"
	"strconv"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// The board's list pane (mockup .bhead, .seg, .search, .card, .chead, .meter,
// .brow, .donefold, .empty). Sizes in dp.
const (
	boardRowDp    = 44
	boardFoldDp   = 30
	boardFieldDp  = 30
	boardCardDp   = 14 // the cards' corners
	boardInsetDp  = 8  // the preview card from the sheet's edges
	boardRowPadDp = 6  // a row's fill from its card's sides
	// boardSearchMinDp is the search field's width that a token beside it leaves.
	boardSearchMinDp = 80
)

// boardSegments are the segment labels, by boardFilter.
var boardSegments = [4]string{"All", "Needs you", "Running", "Done"}

// boardRowHit is where a row was drawn; close is its × (a hovered or selected done row).
type boardRowHit struct {
	row         boardRow
	rect, close image.Rectangle
}

// boardCardHit is where a session card and its controls were drawn.
type boardCardHit struct {
	tab                            tabs.TabID
	rect, goTo, clear, fold, meter image.Rectangle
}

// fitSans is sans cut with a trailing "…" to fit room px.
func (c *chrome) fitSans(gtx layout.Context, s string, size unit.Sp, room int, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	call, sz := c.labelW(gtx, s, size, col, w)
	for i := 0; i < 6 && sz.X > room && s != ""; i++ {
		n := utf8.RuneCountInString(s)
		if keep := min(n*max(room, 0)/max(sz.X, 1), n-1); keep < 2 {
			s = ""
		} else {
			s = cutRunes(s, keep)
		}
		call, sz = c.labelW(gtx, s, size, col, w)
	}
	if sz.X > room {
		call, sz = c.labelW(gtx, "", size, col, w)
		sz.X = 0
	}
	return call, sz
}

// fillRound fills r with corners of rad pixels.
func fillRound(gtx layout.Context, r image.Rectangle, fill color.NRGBA, rad int) {
	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(r, rad).Op(gtx.Ops))
}

// drawBoardList draws the list pane in r: the header, the segments and search,
// then the Needs you card and the session cards, scrolled by b.scroll.
func (win *window) drawBoardList(gtx layout.Context, r image.Rectangle, v *boardView, ink boardInk) {
	b, c, ops, dp := &win.board, win.ui, gtx.Ops, gtx.Dp
	pg := ink.page
	rec := func(s string) { b.texts = append(b.texts, s) }
	cl := clip.Rect(r).Push(ops)
	defer cl.Pop()

	// Header: the title and summary, "Back to <session>" on the right.
	x0, x1 := r.Min.X+dp(22), r.Max.X-dp(22)
	y := r.Min.Y + dp(20)
	rec("Agents")
	tc, ts := c.labelW(gtx, "Agents", 22, pg.text, font.SemiBold)
	place(ops, tc, image.Pt(x0, y))
	right := x1
	if back, _ := win.sessionName(win.boardBack()); back != "" {
		label := "Back to " + back
		rec(label)
		bc, bs := c.fitSans(gtx, label, 12, max((x1-x0)/2, 0), pg.text, font.Medium)
		h := max(dp(boardFieldDp), bs.Y)
		b.back = image.Rect(x1-bs.X-2*dp(btnPadDp), y+(ts.Y-h)/2, x1, y+(ts.Y-h)/2+h)
		fillRound(gtx, b.back, ink.raised, dp(btnRadiusDp))
		place(ops, bc, image.Pt(b.back.Min.X+dp(btnPadDp), b.back.Min.Y+(h-bs.Y)/2))
		right = b.back.Min.X - dp(12)
	}
	if sum := boardSummary(v.agents, v.sessions); sum != "" {
		rec(sum)
		sx := x0 + ts.X + dp(12)
		sc, ss := c.fitSans(gtx, sum, 12.5, max(right-sx, 0), pg.muted, font.Normal)
		place(ops, sc, image.Pt(sx, y+ts.Y-ss.Y-dp(3)))
	}
	y += ts.Y + dp(14)

	// Tools and the hint are recorded: a short window scrolls them with the
	// list, under the title line, which stays.
	pinned := y
	tools := op.Record(ops)

	// Tools: the segments, the search field and the session token.
	fh := dp(boardFieldDp)
	sx := x0
	box := image.Rect(sx, y, sx, y+fh)
	type segDraw struct {
		lab, cnt     op.CallOp
		labSz, cntSz image.Point
	}
	var segs [4]segDraw
	text := 0 // the four names and counts, unpadded
	for i, name := range boardSegments {
		seg := c.inks.track
		lc := seg.muted
		if boardFilter(i) == b.filter {
			seg = c.inks.sel
			lc = seg.text
		}
		cc := seg.muted
		if boardFilter(i) == boardNeeds && v.counts[i] > 0 {
			cc = seg.needs
		}
		rec(name)
		s := &segs[i]
		s.lab, s.labSz = c.labelW(gtx, name, 12, lc, font.Medium)
		s.cnt, s.cntSz = c.label(gtx, strconv.Itoa(v.counts[i]), 11, cc)
		text += s.labSz.X + s.cntSz.X
	}
	// In a narrow sheet the cells' padding gives way, then the gap before each
	// count, then the header's own margins.
	pad, tie := dp(10), dp(6)
	width := func() int { return text + 4*(2*pad+tie) + 5*dp(2) }
	if over := width() - (x1 - x0); over > 0 {
		pad = max(dp(3), pad-(over+7)/8)
	}
	if width() > x1-x0 {
		tie = dp(3)
	}
	w := width()
	sx = max(r.Min.X+dp(4), min(x0, r.Max.X-dp(4)-w))
	box = image.Rect(sx, y, sx+w, y+fh)
	var on image.Rectangle
	x := box.Min.X + dp(2)
	for i := range segs {
		sw := segs[i].labSz.X + tie + segs[i].cntSz.X + 2*pad
		b.seg[i] = image.Rect(x, box.Min.Y+dp(2), x+sw, box.Max.Y-dp(2))
		if boardFilter(i) == b.filter {
			on = b.seg[i]
		}
		x += sw + dp(2)
	}
	win.segment(gtx, &b.fill, box, on, int(b.filter), b.seg[:]...)
	for i := range segs {
		s := &segs[i]
		sr := b.seg[i]
		mid := sr.Min.Y + sr.Dy()/2
		place(ops, s.lab, image.Pt(sr.Min.X+pad, mid-s.labSz.Y/2))
		place(ops, s.cnt, image.Pt(sr.Min.X+pad+s.labSz.X+tie, mid-s.cntSz.Y/2))
	}
	// The token sits at the right of the filters when it fits there, else at
	// the right of the search on the line under them.
	sy, end := y, x1
	if b.tab != 0 {
		if title, _ := win.sessionName(b.tab); title != "" {
			rec(title)
			cross, cs := c.closeMark(gtx, pg.muted)
			chrome := cs.X + dp(6) + 2*dp(10)
			tc, tsz := c.fitSans(gtx, title, 12, max((x1-x0)/3, 0), pg.text, font.Medium)
			ty := y
			if x1-tsz.X-chrome-dp(8) < box.Max.X {
				sy = y + fh + dp(8)
				ty = sy
				room := x1 - x0 - dp(boardSearchMinDp) - dp(8) - chrome
				tc, tsz = c.fitSans(gtx, title, 12, max(min((x1-x0)/3, room), 0), pg.text, font.Medium)
			}
			b.token = image.Rect(x1-tsz.X-chrome, ty+dp(2), x1, ty+fh-dp(2))
			fillRound(gtx, b.token, ink.raised, dp(btnRadiusDp))
			place(ops, tc, image.Pt(b.token.Min.X+dp(10), b.token.Min.Y+(b.token.Dy()-tsz.Y)/2))
			place(ops, cross, image.Pt(b.token.Max.X-dp(10)-cs.X, b.token.Min.Y+(b.token.Dy()-cs.Y)/2))
			end = b.token.Min.X - dp(8)
		}
	}
	switch {
	case sy != y: // under the filters, beside the token
		b.search = image.Rect(x0, sy, end, sy+fh)
	case end-(box.Max.X+dp(10)) < dp(120): // no room beside the segments: the search goes under them
		sy = y + fh + dp(8)
		b.search = image.Rect(x0, sy, x1, sy+fh)
	default:
		b.search = image.Rect(box.Max.X+dp(10), sy, end, sy+fh)
	}
	if b.searching { // an accent ring only while it has the keyboard
		outlined(gtx, b.search, dp(btnRadiusDp), ink.field, ink.priBG)
	} else {
		fillRound(gtx, b.search, ink.field, dp(btnRadiusDp))
	}
	field := b.search
	if !b.searching && b.ed.Len() == 0 {
		kc, ks := c.label(gtx, "/", 11, pg.muted)
		k := image.Rect(field.Max.X-dp(7)-ks.X-2*dp(5), field.Min.Y+dp(5), field.Max.X-dp(7), field.Max.Y-dp(5))
		fillRound(gtx, k, ink.raised, dp(6))
		place(ops, kc, image.Pt(k.Min.X+dp(5), k.Min.Y+(k.Dy()-ks.Y)/2))
		field.Max.X = k.Min.X - dp(4)
	}
	c.lineEditor(gtx, &b.ed, field, "Search agents", pg.muted, dp(10))
	y = sy + fh + dp(12)

	// The hooks hint.
	hintTop := y
	if b.missing {
		hint := "kaze needs three more Claude Code hooks to see subagents."
		rec(hint)
		hc, hs := c.fitSans(gtx, hint, 13, x1-x0, pg.needs, font.Medium)
		place(ops, hc, image.Pt(x0, y+dp(6)))
		rec("Set up in Settings")
		bc, bs := c.labelW(gtx, "Set up in Settings", 12, pg.text, font.Medium)
		bx, by := x0+hs.X+dp(12), y
		if bx+bs.X+2*dp(12) > x1 { // no room beside the words: under them
			bx, by = x0, y+hs.Y+dp(12)
		}
		b.setup = image.Rect(bx, by, bx+bs.X+2*dp(12), by+bs.Y+2*dp(6))
		fillRound(gtx, b.setup, ink.raised, dp(btnRadiusDp))
		place(ops, bc, image.Pt(bx+dp(12), by+dp(6)))
		y = b.setup.Max.Y + dp(12)
	}

	call := tools.Stop()

	// Where the first thing below the header ends: a row, or the empty
	// message. A window too short for it is short of that much, and there the
	// header scrolls with the list, resting with that much scrolled off.
	empty := len(v.needs) == 0 && len(v.cards) == 0
	var head, line string
	var hc, lc op.CallOp
	var hs, ls image.Point
	msg, firstEnd := dp(56), 0
	if empty {
		head, line = "No agents match", "Try another filter, or clear the search."
		if v.agents == 0 {
			head, line = "No subagents yet", "They show here when Claude Code or Codex starts helpers."
		}
		hc, hs = c.labelW(gtx, head, 14, pg.text, font.SemiBold)
		lc, ls = c.fitSans(gtx, line, 13, r.Dx()-2*dp(24), pg.muted, font.Normal)
		if y+msg+hs.Y+dp(4)+ls.Y > r.Max.Y {
			msg = dp(12)
		}
		firstEnd = y + msg + hs.Y
	} else {
		firstEnd = y + dp(2) + win.boardHeadH(gtx, len(v.needs) > 0) + dp(boardRowDp)
	}
	rest := max(firstEnd-r.Max.Y, 0)
	if rest > 0 {
		// It rests with no control cut through by the title line.
		for _, q := range [...]image.Rectangle{box, b.search, {Min: image.Pt(0, hintTop), Max: b.setup.Max}} {
			if at := pinned + rest; at > q.Min.Y && at < q.Max.Y {
				rest = q.Max.Y - pinned
			}
		}
	}
	show := b.showSearch || b.searching && !b.wasSearching
	b.showSearch, b.wasSearching = false, b.searching

	// off is how far the list is scrolled; b.scroll counts from the rest.
	off, headOff, view := b.scroll, 0, r
	if rest > 0 {
		off = max(rest+b.scroll, 0)
		if show { // the search field has just taken the keyboard, or changed
			off = min(off, max(b.search.Min.Y-dp(4)-pinned, 0))
			b.scroll = off - rest
		}
		headOff = off
		view = image.Rect(r.Min.X, min(pinned, r.Max.Y), r.Max.X, r.Max.Y)
	}
	hcl := clip.Rect(view).Push(ops)
	shift := op.Offset(image.Pt(0, -headOff)).Push(ops)
	call.Add(ops)
	shift.Pop()
	hcl.Pop()
	if rest > 0 { // the controls take clicks only where they show
		at := func(q image.Rectangle) image.Rectangle { return q.Sub(image.Pt(0, headOff)).Intersect(view) }
		b.search, b.token, b.setup = at(b.search), at(b.token), at(b.setup)
		for i := range b.seg {
			b.seg[i] = at(b.seg[i])
		}
	}

	// Body: the cards, scrolled. It is empty, never reversed, when the header
	// takes all the room.
	top := y - headOff
	if rest > 0 {
		top = max(top, pinned)
	}
	body := image.Rect(r.Min.X, min(top, r.Max.Y), r.Max.X, r.Max.Y)
	bcl := clip.Rect(body).Push(ops)
	defer bcl.Pop()
	// clamp keeps the scroll between the header's top and the content's end.
	clamp := func(end int) {
		before := b.scroll
		b.scroll = min(max(b.scroll, -rest), max(0, end-r.Max.Y-rest))
		if b.scroll != before {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if empty {
		rec(head)
		rec(line)
		cy := y + msg - off
		place(ops, hc, image.Pt(body.Min.X+(body.Dx()-hs.X)/2, cy))
		place(ops, lc, image.Pt(body.Min.X+(body.Dx()-ls.X)/2, cy+hs.Y+dp(4)))
		if rest == 0 {
			b.scroll = 0
		} else {
			clamp(y + msg + hs.Y + dp(4) + ls.Y + dp(12))
		}
		return
	}
	cx0, cx1 := r.Min.X+dp(16), r.Max.X-dp(16)
	cy := y + dp(2) - off
	b.selY = [2]int{}
	if len(v.needs) > 0 {
		cy = win.drawBoardCard(gtx, cx0, cx1, cy, body, nil, v.needs, ink) + dp(12)
	}
	for i := range v.cards {
		g := &v.cards[i]
		cy = win.drawBoardCard(gtx, cx0, cx1, cy, body, g, g.rows, ink) + dp(12)
	}
	if b.reveal {
		// The keys moved the selection: bring its row into view on the next frame.
		b.reveal = false
		if s := b.selY; s != [2]int{} {
			seen := body
			if rest > 0 {
				seen = view // the header scrolls away too
			}
			switch {
			case s[0] < seen.Min.Y:
				b.scroll -= seen.Min.Y - s[0]
				gtx.Execute(op.InvalidateCmd{})
			case s[1] > seen.Max.Y:
				b.scroll += s[1] - seen.Max.Y
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	clamp(cy - dp(12) + dp(24) + off)
}

// boardHeadH is a card's height above its first row: the head line and, on a
// session's card, the meter.
func (win *window) boardHeadH(gtx layout.Context, needs bool) int {
	_, lh := win.ui.labelW(gtx, "Ag", 12.5, win.ui.th.ActiveFG, font.SemiBold)
	h := gtx.Dp(10) + lh.Y + gtx.Dp(8)
	if !needs {
		h += gtx.Dp(3) + gtx.Dp(6)
	}
	return h
}

// drawBoardCard draws one card from y between x0 and x1: the Needs you card
// when g is nil, else g's session card. It returns the card's bottom.
func (win *window) drawBoardCard(gtx layout.Context, x0, x1, y int, body image.Rectangle, g *boardGroup, rows []boardRow, ink boardInk) int {
	b, c, ops, dp := &win.board, win.ui, gtx.Ops, gtx.Dp
	th := c.th
	needs := g == nil
	pal, fill, sel, hover := ink.onCard, ink.card, ink.raised, ink.rowHover
	if needs {
		pal, fill, sel, hover = ink.onNeeds, ink.needsBG, ink.needsRaised, ink.needsHover
	}
	_, lh := c.labelW(gtx, "Ag", 12.5, pal.text, font.SemiBold)
	headH, meterH := win.boardHeadH(gtx, true), 0
	if !needs {
		meterH = win.boardHeadH(gtx, false) - headH
	}
	foldH, unfolded := 0, false
	if !needs && b.filter != boardDone && g.done > 0 {
		foldH, unfolded = dp(boardFoldDp), !g.folded
	}
	total := headH + meterH + len(rows)*dp(boardRowDp) + foldH + dp(boardRowPadDp)
	rect := image.Rect(x0, y, x1, y+total)
	if b.reveal && b.sel != (subagents.Key{}) {
		for i, row := range rows {
			if !row.session && row.key == b.sel {
				top := y + headH + meterH + i*dp(boardRowDp)
				b.selY = [2]int{top, top + dp(boardRowDp)}
			}
		}
	}
	if !rect.Overlaps(body) {
		return rect.Max.Y // off screen: nothing drawn, nothing to hit
	}
	rad := dp(boardCardDp)
	fillRound(gtx, rect, fill, rad)
	inside := clip.UniformRRect(rect, rad).Push(ops)
	hit := boardCardHit{rect: rect.Intersect(body)}

	// Head.
	hx, hr := x0+dp(14), x1-dp(14)
	mid := y + dp(10) + lh.Y/2
	if needs {
		b.texts = append(b.texts, "Needs you")
		call, sz := c.labelW(gtx, "Needs you", 12, pal.needs, font.SemiBold)
		place(ops, call, image.Pt(hx, mid-sz.Y/2))
	} else {
		hit.tab = g.tab
		btn := func(label, icon string) image.Rectangle {
			b.texts = append(b.texts, label)
			call, sz := c.labelW(gtx, label, 11.5, pal.muted, font.Medium)
			iw := 0
			if icon != "" {
				iw = dp(10) + dp(3)
			}
			r := image.Rect(hr-sz.X-iw-2*dp(6), mid-sz.Y/2-dp(3), hr, mid+sz.Y/2+dp(3))
			place(ops, call, image.Pt(r.Min.X+dp(6), mid-sz.Y/2))
			if icon != "" {
				x := r.Min.X + dp(6) + sz.X + dp(3)
				c.icon(gtx, icon, image.Rect(x, mid-dp(5), x+dp(10), mid+dp(5)), pal.muted)
			}
			hr = r.Min.X - dp(4)
			return r.Intersect(body)
		}
		hit.goTo = btn("Go to session", "chevright")
		if g.meter.Done > 0 {
			hit.clear = btn("Clear", "")
		}
		logoPx := dp(12)
		if logo, img := agentLogo(g.agent, logoPx, agentLogoColor(g.agent, pal.text)); img != nil {
			off := op.Offset(image.Pt(hx, mid-logoPx/2)).Push(ops)
			logo.Add(ops)
			paint.PaintOp{}.Add(ops)
			off.Pop()
			hx += logoPx + dp(8)
		}
		b.texts = append(b.texts, g.title)
		tc, ts := c.fitSans(gtx, g.title, 12.5, max(hr-dp(8)-hx, 0), pal.text, font.SemiBold)
		place(ops, tc, image.Pt(hx, mid-ts.Y/2))
		hx += ts.X + dp(10)
		if g.meta != "" && hr-dp(8)-hx > 0 {
			b.texts = append(b.texts, g.meta)
			mc, ms := c.fitSide(gtx, g.meta, 11, hr-dp(8)-hx, pal.muted)
			place(ops, mc, image.Pt(hx, mid-ms.Y/2))
		}
		// The state meter: every agent of the session, needs, running and done.
		my := y + headH
		m := image.Rect(x0+dp(14), my, x1-dp(14), my+dp(3))
		n, run, done := meterSplit(g.meter, m.Dx(), dp(2))
		mx := m.Min.X
		for _, part := range [...]struct {
			w   int
			col color.NRGBA
		}{{n, th.Needs}, {run, th.Accent}, {done, ink.meterDone}} {
			if part.w > 0 {
				paint.FillShape(ops, part.col, clip.UniformRRect(image.Rect(mx, m.Min.Y, mx+part.w, m.Max.Y), dp(1)).Op(ops))
				mx += part.w + dp(2)
			}
		}
		hit.meter = m.Intersect(body)
	}

	// Rows.
	ry := y + headH + meterH
	for _, row := range rows {
		rr := image.Rect(x0+dp(boardRowPadDp), ry, x1-dp(boardRowPadDp), ry+dp(boardRowDp))
		ry = rr.Max.Y
		if !rr.Overlaps(body) {
			continue
		}
		x := win.drawBoardRow(gtx, rr, row, pal, sel, hover)
		h := boardRowHit{row: row, rect: rr.Intersect(body)}
		if !x.Empty() {
			h.close = x.Intersect(body)
		}
		b.rows = append(b.rows, h)
	}

	// The fold: "N finished" or "Hide finished", with a drawn check and caret.
	if foldH > 0 {
		fr := image.Rect(x0, ry, x1, ry+foldH)
		fx, mid, is := x0+dp(40), fr.Min.Y+fr.Dy()/2, dp(11)
		icon := func(name string, x int, col color.NRGBA) {
			c.icon(gtx, name, image.Rect(x, mid-is/2, x+is, mid-is/2+is), col)
		}
		label, caret := "Hide finished", "chevup"
		if !unfolded {
			label, caret = strconv.Itoa(g.done)+" finished", "chevright"
			icon("check", fx, pal.done)
			fx += is + dp(6)
		}
		b.texts = append(b.texts, label)
		call, sz := c.labelW(gtx, label, 11.5, pal.muted, font.Normal)
		place(ops, call, image.Pt(fx, mid-sz.Y/2))
		icon(caret, fx+sz.X+dp(4), pal.muted)
		hit.fold = fr.Intersect(body)
	}
	inside.Pop()
	if !needs {
		b.cardHits = append(b.cardHits, hit)
	}
	return rect.Max.Y
}

// drawBoardRow draws one agent row in rr and returns its × box, empty unless
// it is a done row that is hovered or selected.
func (win *window) drawBoardRow(gtx layout.Context, rr image.Rectangle, row boardRow, pal dockPalette, selFill, hoverFill color.NRGBA) (close image.Rectangle) {
	b, c, ops, dp := &win.board, win.ui, gtx.Ops, gtx.Dp
	is := func(k subagents.Key) bool { return !row.session && k != (subagents.Key{}) && k == row.key }
	sel, hov := is(b.sel), is(b.hover)
	switch band := image.Rect(rr.Min.X, rr.Min.Y+dp(1), rr.Max.X, rr.Max.Y-dp(1)); {
	case sel: // a fill marks the selection
		fillRound(gtx, band, selFill, dp(btnRadiusDp))
	case hov:
		fillRound(gtx, band, hoverFill, dp(btnRadiusDp))
	}
	x, right := rr.Min.X+dp(8), rr.Max.X-dp(8)
	taskCol := pal.text
	if row.state == subagents.Done {
		taskCol = pal.muted
	}
	tk := row.task
	if tk == "" {
		tk = row.typ
	}
	_, line1 := c.label(gtx, "Ag", 12.5, taskCol)
	ty := rr.Min.Y + dp(6)
	mid := ty + line1.Y/2

	mk := markNone
	switch row.state {
	case subagents.Waiting:
		mk = markNeeds
	case subagents.Done:
		mk = markDone
	}
	d := dp(7)
	dx := x + (dp(16)-d)/2
	c.stateDot(gtx, image.Rect(dx, mid-d/2, dx+d, mid-d/2+d), mk, row.state == subagents.Running, false)
	x += dp(16) + dp(10)

	b.texts = append(b.texts, row.typ)
	yc, ys := c.fitSide(gtx, row.typ, 12, dp(84), pal.kind)
	place(ops, yc, image.Pt(x, mid-ys.Y/2))
	x += dp(84) + dp(10)

	if row.state == subagents.Done && !row.session && (sel || is(b.hover)) {
		xc, xs := c.closeMark(gtx, pal.muted)
		place(ops, xc, image.Pt(right-xs.X, mid-xs.Y/2))
		close = image.Rect(right-xs.X-dp(8), rr.Min.Y, rr.Max.X, rr.Max.Y)
		right -= xs.X + dp(10)
	}
	if row.time != "" {
		b.texts = append(b.texts, row.time)
		ec, es := c.label(gtx, row.time, 11, pal.muted)
		place(ops, ec, image.Pt(right-es.X, mid-es.Y/2))
	}
	b.texts = append(b.texts, tk)
	kc, ks := c.fitSide(gtx, tk, 12.5, max(right-dp(54)-dp(10)-x, 0), taskCol)
	place(ops, kc, image.Pt(x, mid-ks.Y/2))
	if row.step != "" {
		b.texts = append(b.texts, row.step)
		sc, _ := c.fitSide(gtx, row.step, 11, max(right-x, 0), pal.muted)
		place(ops, sc, image.Pt(x, ty+line1.Y+dp(2)))
	}
	return close
}

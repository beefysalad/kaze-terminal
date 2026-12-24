package ui

import (
	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"strconv"
)

func (p *page) wsList(r image.Rectangle, y int, w *window) int {
	g := p.gtx
	if len(w.wsp.doc.Workspaces) <= 5 {
		w.wsp.query = ""
	}
	if len(w.wsp.doc.Workspaces) <= 1 {
		w.wsp.filter = wsAll
	}
	m := buildWSList(w, w.wsp.filter, w.wsp.query, w.wsp.open)
	if len(w.wsp.doc.Workspaces) > 1 {
		x, rowH := r.Min.X, 0
		for i, name := range []string{"All", "Open", "Closed"} {
			call, sz, from := p.ctrl(ctrl{kind: ctlButton, id: "ws.filter", arg: i, text: name + " (" + strconv.Itoa(m.Counts[i]) + ")", strong: int(w.wsp.filter) == i}, 0)
			if x > r.Min.X && x+sz.X > r.Max.X { // a narrow pane wraps them
				x, y, rowH = r.Min.X, y+rowH+g.Dp(8), 0
			}
			at := image.Pt(x, y)
			p.st.shift(from, len(p.st.controls), at)
			place(p.gtx.Ops, call, at)
			x += sz.X + g.Dp(8)
			rowH = max(rowH, sz.Y)
		}
		y += rowH + g.Dp(10)
	}
	if m.ShowSearch {
		scale := g.Metric.PxPerDp
		if scale == 0 {
			scale = 1
		}
		width := min(300, int(float32(r.Dx())/scale))
		call, sz, from := p.ctrl(ctrl{kind: ctlText, id: "ws.search", val: w.wsp.query, placeholder: "Search workspaces and tabs", width: width, set: func(s string) { w.wsp.query = s }}, 0)
		p.st.shift(from, len(p.st.controls), image.Pt(r.Min.X, y))
		place(p.gtx.Ops, call, image.Pt(r.Min.X, y))
		y += sz.Y + g.Dp(10)
	}
	if len(m.Rows) == 0 {
		return y
	}
	// One card of every workspace shown, a separator between two.
	top := y
	body := op.Record(p.gtx.Ops)
	for k, row := range m.Rows {
		idx := 0
		for i, v := range w.wsp.doc.Workspaces {
			if v.ID == row.ID {
				idx = i
				break
			}
		}
		if k > 0 {
			p.rule(r.Min.X+g.Dp(setCardPadDp), r.Max.X-g.Dp(setCardPadDp), y)
		}
		y = p.wsEntry(r, y, w, row, idx)
	}
	content := body.Stop()
	card := image.Rect(r.Min.X, top, r.Max.X, y)
	p.cardFill(card)
	content.Add(p.gtx.Ops)
	p.st.cards = append(p.st.cards, card)
	return y + g.Dp(8)
}

// wsEntry is one workspace in the card: a header that toggles it, and when open
// its tabs and the Edit and Delete actions.
func (p *page) wsEntry(r image.Rectangle, top int, w *window, row wsListRow, idx int) int {
	g, ops := p.gtx, p.gtx.Ops
	narrow := r.Dx() < g.Dp(480)
	head := g.Dp(rowDp)
	if narrow {
		head = g.Dp(rowDp + 44)
	}
	header := image.Rect(r.Min.X, top, r.Max.X, top+head)
	p.wsHeader(r, top, row, idx, narrow, header)
	y := header.Max.Y
	if row.Open {
		for _, t := range row.Tabs {
			y = p.wsTab(r, y, t)
		}
	}
	if row.Open || w.wsp.menu == row.ID {
		x := r.Min.X + g.Dp(setCardPadDp)
		y += g.Dp(4)
		ids := []ctrl{{kind: ctlButton, id: "ws.edit", text: "Edit", arg: idx, ghost: true}, {kind: ctlButton, id: "ws.delete", text: "Delete", arg: idx, ghost: true, danger: true}}
		if w.wsp.menu == row.ID {
			ids = append(ids, ctrl{kind: ctlButton, id: "ws.row.startup", text: "Run at startup", arg: idx, ghost: true})
		}
		rowH := 0
		for _, k := range ids {
			call, sz, from := p.ctrl(k, 0)
			if x+sz.X > r.Max.X-g.Dp(10) {
				x = r.Min.X + g.Dp(setCardPadDp)
				y += rowH + g.Dp(6)
			}
			at := image.Pt(x, y)
			p.st.shift(from, len(p.st.controls), at)
			place(ops, call, at)
			x += sz.X + g.Dp(8)
			rowH = max(rowH, sz.Y)
		}
		y += rowH + g.Dp(12)
	}
	return y
}

// wsHeader is the always-visible row: chevron, name and tab count, member dots,
// the state pill and the Run and menu buttons.
func (p *page) wsHeader(r image.Rectangle, top int, row wsListRow, idx int, narrow bool, bg image.Rectangle) {
	g, ops, col := p.gtx, p.gtx.Ops, p.col
	mid := top + g.Dp(rowDp)/2
	x := r.Min.X + g.Dp(setCardPadDp)
	chevron := "chevright"
	if row.Open {
		chevron = "down"
	}
	p.c.icon(g, chevron, image.Rect(x, mid-g.Dp(6), x+g.Dp(12), mid+g.Dp(6)), col.muted)
	x += g.Dp(22)
	right := r.Max.X - g.Dp(setCardPadDp)
	left := x
	button := func(k ctrl) {
		call, sz, from := p.ctrl(k, 0)
		at := image.Pt(right-sz.X, mid-sz.Y/2)
		if narrow {
			at = image.Pt(left, top+g.Dp(rowDp)+(g.Dp(44)-sz.Y)/2-g.Dp(4))
			left += sz.X + g.Dp(8)
		}
		p.st.shift(from, len(p.st.controls), at)
		place(ops, call, at)
		right = at.X - g.Dp(8)
	}
	menu := ctrl{kind: ctlButton, id: "ws.menu", arg: idx, text: "...", ghost: true}
	run := ctrl{kind: ctlButton, id: "ws.run", arg: idx, text: row.RunLabel, strong: row.State == "Closed"}
	if narrow {
		button(run)
		button(menu)
		right = r.Max.X - g.Dp(setCardPadDp)
	} else {
		button(menu)
		button(run)
		right -= g.Dp(8)
	}
	pc, ps := p.pill(row.State, row.Tone)
	py := mid - ps.Y/2
	if narrow {
		py = top + g.Dp(rowDp) + (g.Dp(44)-ps.Y)/2 - g.Dp(4)
	}
	place(ops, pc, image.Pt(right-ps.X, py))
	right -= ps.X + g.Dp(12)
	if narrow {
		right = r.Max.X - g.Dp(setCardPadDp)
	} else {
		for _, dot := range row.Dots {
			right -= g.Dp(9)
			fillDot(ops, right, mid-g.Dp(3), g.Dp(5), p.c.memberColor(dot))
		}
	}
	nc, ns := p.textW(p.fitSans(row.Name, 13.5, max(1, right-x), font.SemiBold), 13.5, col.title, font.SemiBold)
	sub := row.Sub
	if row.Titles != "" {
		sub += " · " + row.Titles
	}
	sc, ss := p.text(p.fitSans(sub, 12, max(1, right-x), font.Normal), 12, col.muted)
	place(ops, nc, image.Pt(x, mid-(ns.Y+ss.Y)/2))
	place(ops, sc, image.Pt(x, mid-(ns.Y+ss.Y)/2+ns.Y))
	p.hit(ctlButton, bg, "ws.toggle", idx, false)
}

// wsChipWidth is a command chip's width: its text's, or all of its room when the
// text was cut, so the chip ends in line with the row and not a letter short.
func wsChipWidth(text, pad, room int, cut bool) int {
	w := text + 2*pad
	if cut {
		w = max(w, room)
	}
	return w
}

// wsTab draws one tab on two lines: a color bar, the title and its wait tag on
// the first, the folder, command chip and "+N more" on the second. When the
// card is too narrow for the chip beside the folder it drops to a third line.
func (p *page) wsTab(r image.Rectangle, y int, t wsListTab) int {
	g, ops, col := p.gtx, p.gtx.Ops, p.col
	top := y + g.Dp(6)
	barX := r.Min.X + g.Dp(setCardPadDp+2)
	x := barX + g.Dp(13)
	room := max(r.Max.X-g.Dp(14)-x, 1)
	y = top

	tagC, tagS := p.text(t.Wait, 11, col.muted)
	title, ts := p.textW(p.fitSans(t.Title, 12, max(room-tagS.X-g.Dp(12), 1), font.SemiBold), 12, col.title, font.SemiBold)
	place(ops, title, image.Pt(x, y))
	place(ops, tagC, image.Pt(x+room-tagS.X, y+(ts.Y-tagS.Y)/2))
	y += ts.Y + g.Dp(3)

	var moreC op.CallOp
	var moreS image.Point
	if t.More != "" {
		moreC, moreS = p.text(t.More, 11, col.muted)
	}
	gap := g.Dp(10)
	chipPad := g.Dp(6)
	moreW := 0
	if t.More != "" {
		moreW = moreS.X + gap
	}
	cmd := p.fitEndMono(t.Cmd, 11, max(room-2*chipPad-moreW, 1))
	_, cs := p.mono(cmd, 11, p.k().code)
	chipW := wsChipWidth(cs.X, chipPad, room-moreW, cmd != t.Cmd)
	_, fs := p.mono("M", 11.5, col.muted)
	lineH := max(fs.Y, cs.Y+g.Dp(4))

	drawChip := func(cx, cy int) int {
		chip := image.Rect(cx, cy, cx+chipW, cy+lineH)
		paint.FillShape(ops, p.k().track, clip.UniformRRect(chip, g.Dp(6)).Op(ops))
		call, sz := p.mono(cmd, 11, p.k().code)
		place(ops, call, image.Pt(cx+chipPad, cy+(lineH-sz.Y)/2))
		cx += chipW + gap
		if t.More != "" {
			place(ops, moreC, image.Pt(cx, cy+(lineH-moreS.Y)/2))
			cx += moreS.X + gap
		}
		return cx
	}
	chipSpan := chipW + gap
	if t.More != "" {
		chipSpan += moreS.X + gap
	}
	folderRoom := room - chipSpan
	if folderRoom >= g.Dp(120) {
		fc, fsz := p.mono(p.fitStart(t.Folder, 11.5, min(g.Dp(210), folderRoom)), 11.5, col.muted)
		place(ops, fc, image.Pt(x, y+(lineH-fsz.Y)/2))
		drawChip(x+min(g.Dp(210), folderRoom)+gap, y)
		y += lineH
	} else {
		fc, fsz := p.mono(p.fitStart(t.Folder, 11.5, room), 11.5, col.muted)
		place(ops, fc, image.Pt(x, y))
		y += fsz.Y + g.Dp(3)
		drawChip(x, y)
		y += lineH
	}
	y += g.Dp(6)
	paint.FillShape(ops, p.c.memberColor(t.Color), clip.UniformRRect(image.Rect(barX, top, barX+g.Dp(3), y-g.Dp(6)), g.Dp(1)).Op(ops))
	return y
}

package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// wsDraw draws the Workspaces section: the list, or the open draft as two panes,
// the tab list on the left and the selected tab's details on the right. A page
// too narrow for both stacks the list above the details.
func wsDraw(p *page, r image.Rectangle, win *window) int {
	sec := workspacesSection()
	y := p.heading(r, sec.title, sec.hint)
	rows := wsRows(win) // also applies a folder picker's answer
	d := win.wsp.draft
	if d == nil {
		win.wsp.flagged = win.wsp.flagged[:0]
		if win.wsp.loadErr == "" && len(win.wsp.doc.Workspaces) > 0 {
			y = p.headerActions(r, []ctrl{wsNewButton()}, y)
		}
		if win.wsp.loadErr != "" || len(win.wsp.doc.Workspaces) == 0 {
			return p.rows(r, y, rows)
		}
		y = p.wsList(r, y, win)
		return p.rows(r, y, rows[len(rows)-4:])
	}
	gtx := p.gtx
	ed := win.editorParts(d)
	y = p.rows(r, y, ed.head) + gtx.Dp(16)

	listW, gap := gtx.Dp(200), gtx.Dp(20)
	two := r.Dx() >= gtx.Dp(560)
	// The panes start at y even when that is past the page's end, where
	// image.Rect would swap them.
	list := image.Rectangle{Min: image.Pt(r.Min.X, y), Max: r.Max}
	if two {
		list.Max.X = r.Min.X + listW
	}
	listEnd := p.wsTabList(list, d, ed.errs, win)
	top := y
	detail := image.Rectangle{Min: image.Pt(list.Max.X+gap, y), Max: r.Max}
	if !two {
		top = listEnd + gtx.Dp(12)
		detail = image.Rectangle{Min: image.Pt(r.Min.X, top), Max: r.Max}
	}
	detail.Min.Y = top
	// Fixed-width text editors share their row with Choose/remove buttons.
	// Keep their boxes inside the selected pane at every breakpoint.
	for i := range ed.tab {
		row := &ed.tab[i]
		texts, fixed := 0, 0
		for _, k := range row.ctrls {
			if k.kind == ctlText {
				texts++
				continue
			}
			switch {
			case k.kind == ctlButton && k.icon != "":
				fixed += gtx.Dp(btnHeightDp)
			case k.kind == ctlButton:
				_, sz := p.c.labelW(gtx, k.text, 12.5, p.col.fg, font.SemiBold)
				fixed += sz.X + 2*gtx.Dp(14)
			}
		}
		if texts == 0 {
			continue
		}
		room := max((detail.Dx()-fixed-max(len(row.ctrls)-1, 0)*gtx.Dp(8))/texts, 1)
		for j := range row.ctrls {
			if row.ctrls[j].kind == ctlText {
				scale := gtx.Metric.PxPerDp
				if scale == 0 {
					scale = 1
				}
				width := row.ctrls[j].width
				if width <= 0 {
					width = fieldWidth
				}
				row.ctrls[j].width = min(width, max(int(float32(room)/scale), 1))
			}
		}
	}
	end := p.rows(detail, top, ed.tab)
	_, t := d.selected()
	// The tab's colour: a short rounded mark inside its card, beside the title.
	mark := image.Rect(detail.Min.X+gtx.Dp(6), top+gtx.Dp(16), detail.Min.X+gtx.Dp(10), top+gtx.Dp(44))
	paint.FillShape(gtx.Ops, p.c.memberColor(t.color), clip.UniformRRect(mark, mark.Dx()/2).Op(gtx.Ops))
	return p.rows(r, max(end, listEnd)+gtx.Dp(16), ed.foot)
}

// wsTabList draws one item per draft tab and + Add tab under them, and returns
// where it ends. A click on an item selects that tab (ws.sel, arg = its key).
func (p *page) wsTabList(r image.Rectangle, d *wsDraft, errs wsErrors, win *window) int {
	gtx, ops, col := p.gtx, p.gtx.Ops, p.col
	y := r.Min.Y
	itemH, pad, dot := gtx.Dp(44), gtx.Dp(10), gtx.Dp(9)
	win.wsp.flagged = win.wsp.flagged[:0]
	for _, t := range d.tabs {
		item := image.Rect(r.Min.X, y, r.Max.X, y+itemH)
		sel := t.key == d.sel
		if sel {
			paint.FillShape(ops, col.raised, clip.UniformRRect(item, gtx.Dp(10)).Op(ops))
		}
		mid := item.Min.Y + itemH/2
		dx := item.Min.X + pad
		fillDot(ops, dx, mid-gtx.Dp(8)-dot/2, dot, p.c.memberColor(t.color))
		tx := dx + dot + gtx.Dp(8)
		right := item.Max.X - pad
		bad := len(errs.tab[t.key]) > 0 || errs.missing[t.key]
		if bad {
			win.wsp.flagged = append(win.wsp.flagged, t.key)
			right -= dot + gtx.Dp(6)
			fillDot(ops, right+gtx.Dp(6), mid-dot/2, dot, col.err)
		}
		name, fg := strings.TrimSpace(t.title), col.fg
		if name == "" {
			name, fg = "Untitled tab", col.dim
		}
		if sel {
			fg = col.title
		}
		cl := clip.Rect(image.Rect(tx, item.Min.Y, max(right, tx), item.Max.Y)).Push(ops)
		call, size := p.text(cleanText(name), 13, fg)
		place(ops, call, image.Pt(tx, mid-gtx.Dp(8)-size.Y/2))
		call, size = p.text(commandCount(t), 11, col.muted)
		place(ops, call, image.Pt(tx, mid+gtx.Dp(9)-size.Y/2))
		cl.Pop()
		p.hit(ctlButton, item, "ws.sel", t.key, false)
		y = item.Max.Y + gtx.Dp(2)
	}
	call, size, from := p.ctrl(addTabCtrl(d), 0)
	at := image.Pt(r.Min.X, y+gtx.Dp(8))
	p.st.shift(from, len(p.st.controls), at)
	place(ops, call, at)
	return at.Y + size.Y + gtx.Dp(8)
}

// fillDot fills a circle d pixels across with its top left at x, y. One size
// for both sides: halves of a Dp rounded apart make an oval.
func fillDot(ops *op.Ops, x, y, d int, col color.NRGBA) {
	paint.FillShape(ops, col, clip.Ellipse(image.Rect(x, y, x+d, y+d)).Op(ops))
}

// commandCount is a tab's commands in words, counting only the ones typed in.
func commandCount(t *wsDraftTab) string {
	n := 0
	for _, c := range t.cmds {
		if strings.TrimSpace(c.text) != "" {
			n++
		}
	}
	if n == 0 {
		return "No commands"
	}
	return plural(n, "command")
}

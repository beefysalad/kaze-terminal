package ui

import (
	"fmt"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"image"
	"sort"
)

func (win *window) drawDoc(gtx layout.Context, d *docView, r image.Rectangle) {
	ops := gtx.Ops
	paint.FillShape(ops, win.pal.BG, clip.Rect(r).Op())
	area := clip.Rect(r).Push(ops)
	defer area.Pop()
	event.Op(ops, &win.docs.tag)
	win.docs.texts = win.docs.texts[:0]
	win.docs.hits.links = win.docs.hits.links[:0]
	original := r
	if r.Dx() >= gtx.Dp(600) {
		r.Min.X += min(gtx.Dp(220), r.Dx()/3)
	}
	pad := min(gtx.Dp(36), max(0, (r.Dx()-1)/4))
	width := max(1, min(r.Dx()-2*pad, gtx.Dp(720)))
	x := r.Min.X + (r.Dx()-width)/2
	y := r.Min.Y + gtx.Dp(24)
	label := func(s string, size unit.Sp, notice bool) {
		col := win.docColor(roleMuted)
		if notice {
			col = win.ui.inks.sheet.needs
		}
		face := font.Typeface(chromeFace)
		if d.path != "" && s == tildeHome(d.path, win.home) {
			face = monoFace
		}
		call, sz := win.ui.faceText(gtx, s, size, font.Font{Typeface: face}, col)
		place(ops, call, image.Pt(x, y))
		win.docs.texts = append(win.docs.texts, s)
		y += sz.Y + gtx.Dp(8)
	}
	if d.path == "" {
		label("Agent report", 11, false)
	} else {
		label(tildeHome(d.path, win.home), 11, false)
		label("Loaded "+d.loadedAt.Format("3:04 PM"), 11, false)
	}
	if d.file.Cut {
		label(fmt.Sprintf("Showing the first 2 MB of %.1f MB.", float64(d.file.Total)/1e6), 11, true)
	}
	if d.removed {
		label("File removed. Showing the last loaded version.", 11, true)
	}
	y += gtx.Dp(8)
	l := win.layoutDoc(gtx, d, width)
	d.scroll = min(max(d.scroll, 0), max(0, l.height-(r.Max.Y-y)))
	view := image.Rect(x, min(y, r.Max.Y), x+width, r.Max.Y)
	win.docs.hits.view = view
	win.docs.hits.scrollMax = max(0, l.height-view.Dy())
	if d.anchor != "" {
		for i, h := range d.doc.Outline {
			if h.Slug == d.anchor {
				d.scroll = min(l.headY[i], win.docs.hits.scrollMax)
				break
			}
		}
		d.anchor = ""
	}
	win.drawDocOutline(gtx, d, original)
	if s := win.docs.sel; s.doc != d.id || s.key != l.key {
		win.clearDocSel()
	}
	pc := clip.Rect(view).Push(ops)
	pointer.CursorText.Add(ops)
	pc.Pop()
	win.drawMarkdown(gtx, l, view, image.Pt(x, y), d.scroll, &win.docs.hits.links, &win.docs.texts, &win.docs.sel)
}

// drawMarkdown draws layout l clipped to view, its top-left at origin scrolled
// up by scroll px, adding link hit areas to links and drawn text to texts.
func (win *window) drawMarkdown(gtx layout.Context, l *docLayout, view image.Rectangle, origin image.Point, scroll int, links *[]docLinkHit, texts *[]string, sel *docSel) {
	ops := gtx.Ops
	cl := clip.Rect(view).Push(ops)
	defer cl.Pop()
	offset := origin.Sub(image.Pt(0, scroll))
	// Boxes may overlap multiple lines, so retain any whose bottom is still visible.
	for _, b := range l.boxes {
		rr := b.r.Add(offset)
		if !rr.Overlaps(view) {
			continue
		}
		col := win.ui.surf.Lift // rules, quote bars and table lines
		switch b.kind {
		case boxCode:
			paint.FillShape(ops, win.ui.surf.Code, clip.UniformRRect(rr, gtx.Dp(unit.Dp(l.code))).Op(ops))
			continue
		case boxTableHead:
			paint.FillShape(ops, win.ui.surf.Code, clip.UniformRRect(rr, gtx.Dp(8)).Op(ops))
			continue
		case boxTaskOpen, boxTaskDone:
			if b.kind == boxTaskDone {
				paint.FillShape(ops, win.ui.th.Accent, clip.UniformRRect(rr, gtx.Dp(3)).Op(ops))
				win.ui.icon(gtx, "check", rr, win.pal.BG)
			} else {
				paint.FillShape(ops, win.ui.inks.docMuted, clip.Stroke{Path: clip.UniformRRect(rr, gtx.Dp(3)).Path(ops), Width: 1}.Op())
			}
			continue
		}
		paint.FillShape(ops, col, clip.Rect(rr).Op())
	}
	start := sort.Search(len(l.lines), func(i int) bool { return l.lines[i].y+l.lines[i].h > scroll })
	// Inline backgrounds, like block backgrounds, belong below the highlight.
	for _, line := range l.lines[start:] {
		if line.y+offset.Y >= view.Max.Y {
			break
		}
		for _, run := range line.runs {
			at := offset.Add(image.Pt(run.x, line.y))
			if run.code {
				paint.FillShape(ops, win.ui.surf.Code, clip.UniformRRect(image.Rect(at.X, at.Y, at.X+run.w, at.Y+line.h), gtx.Dp(4)).Op(ops))
			}
		}
	}
	if sel != nil {
		if from, to, ok := sel.span(); ok {
			win.paintDocSel(gtx, l, from, to, offset, view)
		}
	}
	for _, line := range l.lines[start:] {
		if line.y+offset.Y >= view.Max.Y {
			break
		}
		for _, run := range line.runs {
			if run.spacer {
				continue
			}
			at := offset.Add(image.Pt(run.x, line.y))
			if run.link >= 0 {
				hit := image.Rect(at.X, at.Y, at.X+run.w, at.Y+line.h).Intersect(view)
				if !hit.Empty() {
					*links = append(*links, docLinkHit{hit, run.link})
					a := clip.Rect(hit).Push(ops)
					pointer.CursorPointer.Add(ops)
					a.Pop()
				}
			}
			call, _ := win.ui.faceText(gtx, run.text, run.size, run.face, win.docColor(run.role))
			place(ops, call, at)
			if texts != nil {
				*texts = append(*texts, run.text)
			}
			if run.under {
				paint.FillShape(ops, win.docColor(run.role), clip.Rect(image.Rect(at.X, at.Y+gtx.Sp(run.size)+2, at.X+run.w, at.Y+gtx.Sp(run.size)+3)).Op())
			}
			if run.strike {
				paint.FillShape(ops, win.docColor(run.role), clip.Rect(image.Rect(at.X, at.Y+line.h/2, at.X+run.w, at.Y+line.h/2+1)).Op())
			}
		}
	}
}

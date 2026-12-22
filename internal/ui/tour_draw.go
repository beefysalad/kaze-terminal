package ui

import (
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"image"
	"image/color"
)

func (w *window) drawTour(g layout.Context) {
	if !w.tour.open {
		return
	}
	ops, c := g.Ops, w.ui
	k := &c.bars
	th := c.th
	bounds := image.Rectangle{Max: g.Constraints.Max}
	s := tourSteps()[w.tour.step]
	target := w.tour.targets[s.Target]
	if s.Target == tourStatusBar {
		target = image.Rect(0, w.stat.y, bounds.Max.X, bounds.Max.Y)
	}
	if s.Target == tourAgentsButton {
		target = w.bar.Agents
	}
	if s.Target == tourNone {
		target = image.Rectangle{}
	}
	c.spotlight(g, bounds, target.Intersect(bounds))
	measurePage := &page{gtx: g, c: c, st: &w.set}
	width := min(g.Dp(440), max(1, bounds.Dx()-g.Dp(32)))
	lines := measurePage.wrap(s.Body, 13, max(1, width-g.Dp(36)))
	_, lineSize := c.label(g, "Ag", 13, th.ToastFG)
	height := g.Dp(145) + len(lines)*(lineSize.Y+g.Dp(7))
	if s.Hooks {
		height += g.Dp(64)
	}
	r := tourCardRect(bounds, target, image.Pt(width, min(g.Dp(370), height)))
	w.tour.card = r
	c.floatSurface(g, r, g.Dp(popRadiusDp))
	cl := clip.Rect(r).Push(ops)
	x, y := r.Min.X+g.Dp(18), r.Min.Y+g.Dp(16)
	put := func(text string, z unit.Sp, col color.NRGBA) {
		call, sz := c.label(g, text, z, col)
		place(ops, call, image.Pt(x, y))
		y += sz.Y + g.Dp(7)
	}
	put(s.Label, 11, k.popMuted)
	for i := 0; i < 6; i++ {
		dot := k.line
		if i == w.tour.step {
			dot = th.Accent
		}
		dx := r.Max.X - g.Dp(unit.Dp(18+(5-i)*10))
		dy := r.Min.Y + g.Dp(22)
		paint.FillShape(ops, dot, clip.Ellipse(image.Rect(dx, dy, dx+g.Dp(4), dy+g.Dp(4))).Op(ops))
	}
	for _, title := range measurePage.wrap(s.Title, 16, max(1, r.Dx()-g.Dp(36))) {
		call, sz := c.labelW(g, title, 16, k.popFG, font.Bold)
		place(ops, call, image.Pt(x, y))
		y += sz.Y
	}
	y += g.Dp(12)
	// Reuse the settings word wrapper, including bounded splitting of long words.
	bodyRect := image.Rect(r.Min.X, y, r.Max.X, max(y, r.Max.Y-g.Dp(50)))
	bodyClip := clip.Rect(bodyRect).Push(ops)
	y -= w.tour.scroll
	p := &page{gtx: g, c: c, st: &w.set}
	for _, line := range p.wrap(s.Body, 13, max(r.Dx()-g.Dp(36), 1)) {
		put(line, 13, k.popFG)
	}
	w.tour.hits = w.tour.hits[:0]
	// fit is a button's label cut for room wide; button places the filled
	// button with its box's top left at at and takes it as the click target.
	type fitted struct {
		call       op.CallOp
		sz         image.Point
		pad, width int
	}
	fit := func(label string, ink pillInk, room int) (f fitted) {
		f.pad = min(g.Dp(btnPadDp), max(room/6, 2))
		f.call, f.sz = c.fitSide(g, label, 12, max(room-2*f.pad, 0), ink.text)
		f.width = min(f.sz.X+2*f.pad, max(room, 0))
		return f
	}
	button := func(f fitted, ink pillInk, action int, at image.Point) {
		box := image.Rectangle{Min: at, Max: at.Add(image.Pt(f.width, g.Dp(btnHDp)))}
		paint.FillShape(ops, ink.fill, clip.UniformRRect(box, g.Dp(btnRadiusDp)).Op(ops))
		place(ops, f.call, image.Pt(box.Min.X+f.pad, box.Min.Y+(box.Dy()-f.sz.Y)/2))
		hit := box.Intersect(r)
		if action > 0 {
			hit = hit.Intersect(bodyRect)
		}
		if !hit.Empty() {
			w.tour.hits = append(w.tour.hits, tourHit{hit, action})
		}
	}
	if s.Hooks {
		for i, h := range w.tour.hooks {
			status := "not found"
			if h.State == hookReady {
				status = "ready"
			}
			if h.State == hookNeedsFix {
				status = "needs setup"
			}
			put(h.Agent+": "+status, 12, k.popFG)
			if h.State == hookNeedsFix {
				button(fit("Fix", k.soft, g.Dp(48)), k.soft, i+1, image.Pt(r.Max.X-g.Dp(64), y-g.Dp(30)))
				y += g.Dp(8)
			}
		}
	}
	w.tour.scrollMax = max(0, y+w.tour.scroll-(r.Max.Y-g.Dp(50)))
	bodyClip.Pop()
	if w.tour.scrollMax > 0 {
		track := image.Rect(r.Max.X-g.Dp(8), r.Min.Y+g.Dp(85), r.Max.X-g.Dp(5), r.Max.Y-g.Dp(52))
		paint.FillShape(ops, k.raised, clip.UniformRRect(track, track.Dx()/2).Op(ops))
		thumb := track
		thumb.Min.Y += w.tour.scroll * max(0, track.Dy()-g.Dp(20)) / w.tour.scrollMax
		thumb.Max.Y = min(track.Max.Y, thumb.Min.Y+g.Dp(20))
		paint.FillShape(ops, k.popMuted, clip.UniformRRect(thumb, thumb.Dx()/2).Op(ops))
	}

	// The footer: Skip from the text's left edge, Back and Next together
	// against its right one.
	y = r.Max.Y - g.Dp(btnHDp) - g.Dp(10)
	left, right, gap := r.Min.X+g.Dp(18), r.Max.X-g.Dp(18), g.Dp(8)
	labels := []string{s.SkipLabel, s.NextLabel}
	actions := []int{-1, 0}
	if w.tour.step > 0 {
		labels = []string{s.SkipLabel, "Back", s.NextLabel}
		actions = []int{-1, -2, 0}
	}
	inks := [3]pillInk{k.soft, k.soft, k.soft}
	inks[len(labels)-1] = k.primary
	var fits [3]fitted
	room, total := max(right-left, 0), gap*(len(labels)-1)
	for i, label := range labels {
		fits[i] = fit(label, inks[i], room)
		total += fits[i].width
	}
	if total > room { // a narrow window: share the row, cutting long labels
		share := max((room-gap*(len(labels)-1))/len(labels), 1)
		for i, label := range labels {
			if fits[i].width > share {
				fits[i] = fit(label, inks[i], share)
			}
		}
	}
	x = right
	for i := len(labels) - 1; i >= 0; i-- {
		at := x - fits[i].width
		if i == 0 {
			at = left
		}
		button(fits[i], inks[i], actions[i], image.Pt(at, y))
		x = at - gap
	}
	cl.Pop()
	area := clip.Rect(bounds).Push(ops)
	event.Op(ops, &w.tour.tag)
	area.Pop()
}

// spotlight dims bounds except a rounded hole over target, ringed in the
// accent; an empty target dims it all.
func (c *chrome) spotlight(g layout.Context, bounds, target image.Rectangle) {
	ops, dim := g.Ops, c.scrim()
	if target.Empty() {
		paint.FillShape(ops, dim, clip.Rect(bounds).Op())
		return
	}
	for _, r := range [...]image.Rectangle{
		{Min: bounds.Min, Max: image.Pt(bounds.Max.X, target.Min.Y)},
		{Min: image.Pt(bounds.Min.X, target.Max.Y), Max: bounds.Max},
		{Min: image.Pt(bounds.Min.X, target.Min.Y), Max: image.Pt(target.Min.X, target.Max.Y)},
		{Min: image.Pt(target.Max.X, target.Min.Y), Max: image.Pt(bounds.Max.X, target.Max.Y)},
	} {
		if !r.Empty() {
			paint.FillShape(ops, dim, clip.Rect(r).Op())
		}
	}
	rad := max(min(g.Dp(sheetRadiusDp), target.Dx()/3, target.Dy()/3), 0)
	lo, hi := target.Min, target.Max
	fillCorner(ops, lo, 1, 1, rad, dim)
	fillCorner(ops, image.Pt(hi.X, lo.Y), -1, 1, rad, dim)
	fillCorner(ops, image.Pt(lo.X, hi.Y), 1, -1, rad, dim)
	fillCorner(ops, hi, -1, -1, rad, dim)
	// The ring sits just inside, so it shows at the window's edges too.
	w := float32(max(g.Dp(2), 1))
	paint.FillShape(ops, c.th.Accent, clip.Stroke{Path: clip.UniformRRect(target.Inset(max(g.Dp(1), 1)), rad).Path(ops), Width: w}.Op())
}

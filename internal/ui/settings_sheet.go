package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const setSheetRadiusDp = 20

// sheetRect uses window coordinates, including a nonzero content origin.
func sheetRect(window image.Rectangle, metrics unit.Metric) image.Rectangle {
	if window.Dx() < metrics.Dp(900) || window.Dy() < metrics.Dp(680) {
		return window
	}
	size := image.Pt(metrics.Dp(880), metrics.Dp(640))
	at := window.Min.Add(window.Size().Sub(size).Div(2))
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// drawSettingsSheet draws the sheet over its dimming layer, fading both in and
// out; frame calls it whether or not the sheet is shown. While shown the sheet
// is laid out into the fader and replayed from there. A sheet that is leaving is
// laid out once more, still: paint only, with no event area, cursor or field
// editor, so the terminal has all input.
func (win *window) drawSettingsSheet(gtx layout.Context, bounds image.Rectangle) {
	s, ops := &win.set, gtx.Ops
	a := win.motion.fade(&s.fade, s.shown)
	switch {
	case s.shown:
		win.recordSheet(s.fade.record(gtx), bounds)
		s.fade.keep()
		s.live = true
	case a <= 0 || !s.fade.kept:
		return
	case s.live:
		s.live, s.still = false, true
		win.recordSheet(s.fade.record(gtx.Disabled()), bounds)
		s.fade.keep()
		s.still = false
		s.controls, s.nav = s.controls[:0], s.nav[:0]
	}
	if a < 1 {
		defer paint.PushOpacity(ops, a).Pop()
	}
	paint.FillShape(ops, win.ui.scrim(), clip.Rect(bounds).Op())
	if s.shown {
		area := clip.Rect(bounds).Push(ops)
		event.Op(ops, &s.tag) // blocks every underlying pointer target
		area.Pop()
	}
	// Areas move with the picture, so a click lands on what is painted there.
	defer op.Offset(image.Pt(0, rise(gtx, a))).Push(ops).Pop()
	s.fade.call.Add(ops)
}

// recordSheet lays the sheet itself out: its shadow, the page and its outline.
func (win *window) recordSheet(gtx layout.Context, bounds image.Rectangle) {
	ops := gtx.Ops
	r := sheetRect(bounds, gtx.Metric)
	win.set.sheet = r
	radius := 0
	if r != bounds {
		radius = gtx.Dp(setSheetRadiusDp)
		win.ui.softShadow(gtx, r, radius)
	}
	cl := clip.UniformRRect(r, radius).Push(ops)
	win.drawSettings(gtx, r)
	cl.Pop()
	if radius > 0 {
		stroke(ops, r, radius, win.ui.setInk().col.line)
	}
}

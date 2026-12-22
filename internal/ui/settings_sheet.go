package ui

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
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
// is laid out into the fader and replayed from there, so a leaving sheet still
// has its last picture: that one is only paint, its hit areas pass everything
// through and it holds no keyboard focus.
func (win *window) drawSettingsSheet(gtx layout.Context, bounds image.Rectangle) {
	s, ops := &win.set, gtx.Ops
	a := win.motion.fade(&s.fade, s.shown)
	if s.shown {
		win.recordSheet(s.fade.record(gtx), bounds)
		s.fade.keep()
	} else if a <= 0 || !s.fade.kept {
		return
	}
	if a < 1 {
		defer paint.PushOpacity(ops, a).Pop()
	}
	alpha := uint8(140) // 55 percent on dark themes, 25 on light.
	if c := win.ui.pageColors().bg; int(c.R)+int(c.G)+int(c.B) > 3*128 {
		alpha = 64
	}
	paint.FillShape(ops, color.NRGBA{A: alpha}, clip.Rect(bounds).Op())
	if s.shown {
		area := clip.Rect(bounds).Push(ops)
		event.Op(ops, &s.tag) // blocks every underlying pointer target
		area.Pop()
	} else {
		defer pointer.PassOp{}.Push(ops).Pop()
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
		stroke(ops, r, radius, win.set.inkFor(win.ui).col.line)
	}
}

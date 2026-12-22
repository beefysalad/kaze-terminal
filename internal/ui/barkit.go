package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	popRadiusDp = 16           // status bar popovers
	popEdgeDp   = gutterDp + 8 // their gap to the window's sides, inside the sheet
)

// popSurface draws a popover's surface in box: a soft shadow, the Pop fill and
// a faint outline, all rounded.
func (c *chrome) popSurface(gtx layout.Context, box image.Rectangle) {
	rad := gtx.Dp(popRadiusDp)
	c.softShadow(gtx, box, rad)
	outlined(gtx, box, rad, c.th.ToastBG, c.bars.line)
}

// outlined fills a rounded box with its outline just inside the edge, so the
// line stays one crisp shade.
func outlined(gtx layout.Context, box image.Rectangle, rad int, fill, line color.NRGBA) {
	w := max(gtx.Dp(1), 1)
	paint.FillShape(gtx.Ops, line, clip.UniformRRect(box, rad).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(box.Inset(w), max(rad-w, 0)).Op(gtx.Ops))
}

// softShadow draws a drop shadow under a rounded box, as a few faint rounded
// rects growing outward; Gio has no blur.
func (c *chrome) softShadow(gtx layout.Context, box image.Rectangle, rad int) {
	a := uint8(0x0c)
	if isLight(c.surf.Sheet) {
		a = 0x06
	}
	down := image.Pt(0, gtx.Dp(5))
	for i := 6; i >= 1; i-- {
		g := gtx.Dp(unit.Dp(2 * i))
		paint.FillShape(gtx.Ops, color.NRGBA{A: a}, clip.UniformRRect(box.Inset(-g).Add(down), rad+g).Op(gtx.Ops))
	}
}

// keyCap records a key cap with its top left at the origin: mono text on a
// raised box with a faint outline.
func (c *chrome) keyCap(gtx layout.Context, key string) (op.CallOp, image.Point) {
	text, sz := c.labelMono(gtx, key, 11, c.bars.capText)
	box := image.Rectangle{Max: image.Pt(sz.X+2*gtx.Dp(6), sz.Y+2*gtx.Dp(1))}
	m := op.Record(gtx.Ops)
	outlined(gtx, box, gtx.Dp(6), c.bars.raised, c.bars.line)
	place(gtx.Ops, text, image.Pt(gtx.Dp(6), gtx.Dp(1)))
	return m.Stop(), box.Max
}

// pill records a tinted state pill with its top left at the origin.
func (c *chrome) pill(gtx layout.Context, s string, ink pillInk) (op.CallOp, image.Point) {
	text, sz := c.labelW(gtx, s, 11, ink.text, font.SemiBold)
	box := image.Rectangle{Max: image.Pt(sz.X+2*gtx.Dp(8), sz.Y+2*gtx.Dp(2))}
	m := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, ink.fill, clip.UniformRRect(box, box.Max.Y/2).Op(gtx.Ops))
	place(gtx.Ops, text, image.Pt(gtx.Dp(8), (box.Max.Y-sz.Y)/2))
	return m.Stop(), box.Max
}

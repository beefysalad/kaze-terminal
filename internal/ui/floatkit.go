package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// What the floating surfaces share: the palette, alert cards, find bar,
// banners and the tour (soft redesign spec).

const (
	floatRadiusDp = 14 // find bar and banners
	btnRadiusDp   = 10
	btnHDp        = 30
	btnPadDp      = 14
)

// floatSurface draws a floating surface in box: a soft shadow, the Pop fill
// and a faint outline, with corners of rad pixels.
func (c *chrome) floatSurface(gtx layout.Context, box image.Rectangle, rad int) {
	c.softShadow(gtx, box, rad)
	outlined(gtx, box, rad, c.th.ToastBG, c.bars.line)
}

// scrim dims what is under a floating surface as much as the mockup does in
// sRGB (55% black on a dark theme, 25% on a light one). Gio blends in linear
// light, so the alpha is higher than the mockup's.
func (c *chrome) scrim() color.NRGBA {
	if isLight(c.surf.Sheet) {
		return color.NRGBA{A: 0x78}
	}
	return color.NRGBA{A: 0xd3}
}

// softButton records a button with its top left at the origin: a filled,
// rounded box round its label. ink is c.bars.primary for the one main action
// and c.bars.soft for the others on a Pop surface.
func (c *chrome) softButton(gtx layout.Context, label string, ink pillInk) (op.CallOp, image.Point) {
	text, sz := c.labelW(gtx, label, 12, ink.text, font.SemiBold)
	box := image.Rectangle{Max: image.Pt(sz.X+2*gtx.Dp(btnPadDp), max(gtx.Dp(btnHDp), sz.Y))}
	m := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, ink.fill, clip.UniformRRect(box, gtx.Dp(btnRadiusDp)).Op(gtx.Ops))
	place(gtx.Ops, text, image.Pt(gtx.Dp(btnPadDp), (box.Max.Y-sz.Y)/2))
	return m.Stop(), box.Max
}

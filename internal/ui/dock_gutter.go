package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const dockCornerDp = 12 // the corners either side of the gutter

// dockGutter parts the panel from the terminal with a band of the shell in the
// handle's place, both sides rounded into it, so no line is needed. The
// corners above the panel fall in the terminal's side padding.
func (c *chrome) dockGutter(gtx layout.Context, handle image.Rectangle) {
	ops := gtx.Ops
	paint.FillShape(ops, c.surf.Shell, clip.Rect(handle).Op())
	rad := gtx.Dp(dockCornerDp)
	corner := func(x, y int, dx, dy float32) { fillCorner(ops, image.Pt(x, y), dx, dy, rad, c.surf.Shell) }
	corner(handle.Min.X, handle.Min.Y, 1, -1)
	corner(handle.Max.X, handle.Min.Y, -1, -1)
	corner(handle.Min.X, handle.Max.Y, 1, 1)
	corner(handle.Max.X, handle.Max.Y, -1, 1)
}

// fillCorner fills the square at a rect's corner less its quarter circle of rad
// pixels, which rounds what is under it; dx and dy point from the corner into
// the rect.
func fillCorner(ops *op.Ops, corner image.Point, dx, dy float32, rad int, col color.NRGBA) {
	const k = 0.4477 // 1 - the cubic quarter circle's control length
	at, r := f32.Pt(float32(corner.X), float32(corner.Y)), float32(rad)
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(at)
	p.LineTo(at.Add(f32.Pt(dx*r, 0)))
	p.CubeTo(at.Add(f32.Pt(dx*r*k, 0)), at.Add(f32.Pt(0, dy*r*k)), at.Add(f32.Pt(0, dy*r)))
	p.Close()
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
}

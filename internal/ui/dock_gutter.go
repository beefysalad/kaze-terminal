package ui

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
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
	rad := float32(gtx.Dp(dockCornerDp))
	const k = 0.4477 // 1 - the cubic quarter circle's control length
	// A corner is the square at (x, y) less its quarter circle; dx and dy
	// point from the corner into the sheet.
	corner := func(x, y int, dx, dy float32) {
		at := f32.Pt(float32(x), float32(y))
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(at)
		p.LineTo(at.Add(f32.Pt(dx*rad, 0)))
		p.CubeTo(at.Add(f32.Pt(dx*rad*k, 0)), at.Add(f32.Pt(0, dy*rad*k)), at.Add(f32.Pt(0, dy*rad)))
		p.Close()
		paint.FillShape(ops, c.surf.Shell, clip.Outline{Path: p.End()}.Op())
	}
	corner(handle.Min.X, handle.Min.Y, 1, -1)
	corner(handle.Max.X, handle.Min.Y, -1, -1)
	corner(handle.Min.X, handle.Max.Y, 1, 1)
	corner(handle.Max.X, handle.Max.Y, -1, 1)
}

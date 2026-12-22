package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const (
	segRadiusDp     = 11
	segCellRadiusDp = 8
)

// segmented fills a segmented control: the shell track and the selected cell
// on. The labels are the caller's: inks.sel on the selected cell, inks.track
// on the others.
func (c *chrome) segmented(gtx layout.Context, track, on image.Rectangle) {
	paint.FillShape(gtx.Ops, c.surf.Shell, clip.UniformRRect(track, gtx.Dp(segRadiusDp)).Op(gtx.Ops))
	if !on.Empty() {
		paint.FillShape(gtx.Ops, c.surf.Side, clip.UniformRRect(on, gtx.Dp(segCellRadiusDp)).Op(gtx.Ops))
	}
}

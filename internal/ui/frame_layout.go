package ui

import (
	"image"

	"gioui.org/unit"
)

// The window's frame (soft redesign spec, "Geometry"), in dp. Everything
// positioned from these rects takes its sizes from here.
const (
	barDp         = 48 // title bar
	statusDp      = 36 // status bar
	gutterDp      = 10 // shell left and right of the body
	sheetRadiusDp = 16
	termPadXDp    = 14               // sideways, so no cell reaches a rounded corner
	termPadYDp    = 4                // above and below the grid
	stripInsetDp  = 6 - stripGapDp/2 // the strip's sides: the first tab starts 6 inside the sheet
	lightsLeftDp  = 18               // the first macOS traffic light's left edge
)

// frameRects is where the frame puts the body, in window pixels. The body is
// the sidebar plus the sheet, between the title and status bars.
type frameRects struct {
	Side, Sheet   image.Rectangle
	BarH, StatusH int
}

// layoutFrame lays out a window of size with a sidebar sideW pixels wide (0
// while hidden). A tiny window gives empty rects, never inverted ones.
func layoutFrame(dp func(unit.Dp) int, size image.Point, sideW int, right bool) frameRects {
	f := frameRects{BarH: dp(barDp), StatusH: dp(statusDp)}
	bottom := max(size.Y-f.StatusH, f.BarH)
	g := min(dp(gutterDp), size.X/2)
	left, rgt := g, size.X-g
	sw := min(max(sideW, 0), rgt-left)
	cut := left + sw
	if right {
		cut = rgt - sw
	}
	span := func(x0, x1 int) image.Rectangle {
		return image.Rectangle{Min: image.Pt(x0, f.BarH), Max: image.Pt(x1, bottom)}
	}
	if right {
		f.Sheet, f.Side = span(left, cut), span(cut, rgt)
	} else {
		f.Side, f.Sheet = span(left, cut), span(cut, rgt)
	}
	return f
}

// shrink is r inset by x at the sides and y above and below; too small a rect
// becomes empty rather than turning inside out.
func shrink(r image.Rectangle, x, y int) image.Rectangle {
	lo := image.Pt(min(r.Min.X+x, (r.Min.X+r.Max.X)/2), min(r.Min.Y+y, (r.Min.Y+r.Max.Y)/2))
	return image.Rectangle{Min: lo, Max: image.Pt(max(r.Max.X-x, lo.X), max(r.Max.Y-y, lo.Y))}
}

// termGrid is where the terminal's cells go inside its area.
func termGrid(area image.Rectangle, dp func(unit.Dp) int) image.Rectangle {
	return shrink(area, dp(termPadXDp), dp(termPadYDp))
}

// stripBand is the tab strip's rect at the top of the sheet, h pixels tall.
func stripBand(sheet image.Rectangle, dp func(unit.Dp) int, h int) image.Rectangle {
	r := shrink(sheet, dp(stripInsetDp), 0)
	r.Max.Y = r.Min.Y + max(min(h, r.Dy()), 0)
	return r
}

// sheetRadius is the sheet's corner radius, smaller only when the sheet is.
func sheetRadius(sheet image.Rectangle, dp func(unit.Dp) int) int {
	return max(min(dp(sheetRadiusDp), sheet.Dx()/2, sheet.Dy()/2), 0)
}

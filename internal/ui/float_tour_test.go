package ui

import (
	"image"
	"testing"

	"gioui.org/io/input"
)

// Soft redesign: the tour card and its spotlight.
func TestSoftTour(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, _ := sideWindow(t, true)
		th := softTheme(t, key)
		win.applyTheme(th)
		openIn(t, win, "")
		var r input.Router
		size := image.Pt(1000, 700)
		before := shot(t, win, &r, size)
		win.openTour(true)
		win.tourMove(1) // the sidebar
		img := shot(t, win, &r, size)
		target := win.tour.targets[tourSidebar]
		inside := image.Pt(target.Min.X+target.Dx()/2, target.Min.Y+target.Dy()/2)
		if got, want := pixel(img, inside), pixel(before, inside); !closeColor(got, want) {
			t.Errorf("%s: the spotlit sidebar is dimmed: %v, was %v", key, got, want)
		}
		// The hole is rounded: its very corner is still dimmed.
		corner := target.Min.Add(image.Pt(1, 1))
		if got, was := pixel(img, corner), pixel(before, corner); closeColor(got, was) {
			t.Errorf("%s: the spotlight's corner is square: %v", key, got)
		}
		var next, skip image.Rectangle
		for _, h := range win.tour.hits {
			switch h.action {
			case 0:
				next = h.r
			case -1:
				skip = h.r
			}
		}
		if next.Dy() != 30 || skip.Dy() != 30 {
			t.Fatalf("%s: buttons %v %v, want 30 high", key, next, skip)
		}
		k := win.ui.bars
		for name, c := range map[string]struct {
			r    image.Rectangle
			fill pillInk
		}{"next": {next, k.primary}, "skip": {skip, k.soft}} {
			p := image.Pt(c.r.Min.X+5, c.r.Min.Y+c.r.Dy()/2)
			if !pxNear(img, p, c.fill.fill, 2) {
				t.Errorf("%s: %s button is %v, want %v", key, name, img.RGBAAt(p.X, p.Y), c.fill.fill)
			}
		}
	}
}

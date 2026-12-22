package ui

import (
	"image"
	"testing"
)

// The tour's buttons line up with its text: Skip starts at the left edge, Back
// and Next sit together against the right one, at every step and width.
func TestTourButtonsLineUp(t *testing.T) {
	for _, size := range []image.Point{{1100, 700}, {420, 600}, {320, 420}, {240, 420}} {
		win, _ := sideWindow(t, true)
		openIn(t, win, "")
		win.openTour(true)
		for step := range tourSteps() {
			win.tour.step, win.tour.scroll = step, 0
			win.drawTour(pageContext(size.X, size.Y))
			var skip, back, next image.Rectangle
			for _, h := range win.tour.hits {
				switch h.action {
				case -1:
					skip = h.r
				case -2:
					back = h.r
				case 0:
					next = h.r
				}
			}
			card := win.tour.card
			left, right := card.Min.X+18, card.Max.X-18
			if skip.Min.X != left || next.Max.X != right {
				t.Errorf("%v step %d: skip %v next %v, want them on the text's edges %d and %d", size, step, skip, next, left, right)
			}
			row := []image.Rectangle{skip, next}
			if step > 0 {
				row = []image.Rectangle{skip, back, next}
				if back.Max.X != next.Min.X-8 {
					t.Errorf("%v step %d: back %v and next %v, want them 8 apart", size, step, back, next)
				}
			} else if !back.Empty() {
				t.Errorf("%v step 0 has Back %v", size, back)
			}
			for i, r := range row {
				if r.Dx() < 20 || r.Dy() != 30 || r.Min.Y != next.Min.Y || i > 0 && r.Min.X < row[i-1].Max.X {
					t.Errorf("%v step %d: buttons %v, want one row of 30 high buttons apart", size, step, row)
					break
				}
			}
		}
	}
}

package ui

import (
	"fmt"
	"testing"
)

// The board's four filters stay inside the sheet as it narrows: their padding
// gives way first, then the header's margins.
func TestBoardFiltersStayInTheSheet(t *testing.T) {
	for _, mode := range []string{"full", "rail", "hidden"} {
		for _, side := range []string{"left", "right"} {
			t.Run(fmt.Sprintf("%s/%s", mode, side), func(t *testing.T) {
				win, _, r, a, _, _, _ := memberWindow(t)
				win.opt.Config.SidebarMode, win.opt.Config.SidebarSide = mode, side
				win.openBoard(a.ID)
				for w := 700; w >= 300; w -= 10 {
					sizedFrame(t, win, r, w, 700)
					sheet := win.strip.rect.Inset(-stripInsetDp)
					if sheet.Dx() < 240 {
						continue // narrower than the four names themselves
					}
					for i, c := range win.board.seg {
						if c.Min.X < sheet.Min.X || c.Max.X > sheet.Max.X {
							t.Fatalf("width %d (sheet %d): filter %d at %v leaves %d..%d", w, sheet.Dx(), i, c, sheet.Min.X, sheet.Max.X)
						}
					}
				}
			})
		}
	}
}

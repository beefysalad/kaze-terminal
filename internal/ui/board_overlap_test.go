package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/unit"
)

// namedRect is a control's name and where it takes a click.
type namedRect struct {
	name string
	r    image.Rectangle
}

// checkApart fails when a control is missing, leaves in, or shares a pixel
// with another.
func checkApart(t *testing.T, at string, in image.Rectangle, rs []namedRect) {
	t.Helper()
	for i, a := range rs {
		if a.r.Empty() || !a.r.In(in) {
			t.Fatalf("%s: %s %v is not inside %v", at, a.name, a.r, in)
		}
		for _, b := range rs[i+1:] {
			if a.r.Overlaps(b.r) {
				t.Fatalf("%s: %s %v and %s %v intersect", at, a.name, a.r, b.name, b.r)
			}
		}
	}
}

// boardTools are the board's header controls as drawn.
func boardTools(win *window) []namedRect {
	b := &win.board
	rs := []namedRect{{"search", b.search}, {"back", b.back}}
	for i, s := range b.seg {
		rs = append(rs, namedRect{boardSegments[i], s})
	}
	if b.tab != 0 {
		rs = append(rs, namedRect{"session token", b.token})
	}
	if b.missing {
		rs = append(rs, namedRect{"set up", b.setup})
	}
	return rs
}

func scaledFrame(t *testing.T, win *window, r *input.Router, w, h int, scale float32) {
	t.Helper()
	gtx := pageContext(int(float32(w)*scale), int(float32(h)*scale))
	gtx.Metric = unit.Metric{PxPerDp: scale, PxPerSp: scale}
	gtx.Source = r.Source()
	if err := win.frame(gtx); err != nil {
		t.Fatal(err)
	}
	r.Frame(gtx.Ops)
}

// The board opened from a long-named session: its filters, session token and
// search never share a pixel, each takes its own click, and the list starts
// under them.
func TestBoardToolsNeverIntersect(t *testing.T) {
	for _, mode := range []string{"full", "rail", "hidden"} {
		for _, side := range []string{"left", "right"} {
			t.Run(mode+"/"+side, func(t *testing.T) {
				win, _, r, _, _, _, _ := memberWindow(t)
				win.opt.Config.SidebarMode, win.opt.Config.SidebarSide = mode, side
				a := openIn(t, win, osPath("/code/alpha/Project terminal with a long name"))
				dockAgents(t, win, a.ID, 2, "look around the code")
				win.openBoard(a.ID)
				for _, scale := range []float32{1, 1.125, 1.5, 2} {
					step := 15
					if scale != 1 {
						step = 70
					}
					for w := 1000; w >= 300; w -= step {
						at := fmt.Sprintf("width %d at %v", w, scale)
						scaledFrame(t, win, r, w, 700, scale)
						sheet := win.strip.rect.Inset(-unit.Metric{PxPerDp: scale}.Dp(stripInsetDp))
						if sheet.Dx() < int(240*scale) {
							continue // narrower than the four filters themselves
						}
						tools := boardTools(win)
						checkApart(t, at, image.Rect(sheet.Min.X, sheet.Min.Y, sheet.Max.X, int(700*scale)), tools)
						for _, c := range win.board.cardHits {
							for _, x := range tools {
								if c.rect.Overlaps(x.r) {
									t.Fatalf("%s: the card %v is under %s %v", at, c.rect, x.name, x.r)
								}
							}
						}
					}
				}
				for _, w := range []int{560, 640, 675, 725, 800, 1000} {
					click := func(p image.Point) {
						scaledFrame(t, win, r, w, 700, 1)
						r.Queue(pressEv(p), releaseEv(p))
						scaledFrame(t, win, r, w, 700, 1)
						scaledFrame(t, win, r, w, 700, 1)
					}
					win.openBoard(a.ID)
					scaledFrame(t, win, r, w, 700, 1)
					for i := len(win.board.seg) - 1; i >= 0; i-- {
						click(centre(win.board.seg[i]))
						if int(win.board.filter) != i || win.board.tab != a.ID {
							t.Fatalf("width %d: a click on %s left filter %d, session %d", w, boardSegments[i], win.board.filter, win.board.tab)
						}
					}
					click(centre(win.board.search))
					if !win.board.searching || win.board.tab != a.ID {
						t.Fatalf("width %d: a click on the search: searching %v, session %d", w, win.board.searching, win.board.tab)
					}
					click(centre(win.board.token))
					if win.board.tab != 0 || win.board.filter != boardAll {
						t.Fatalf("width %d: a click on the token left session %d, filter %d", w, win.board.tab, win.board.filter)
					}
				}
			})
		}
	}
}

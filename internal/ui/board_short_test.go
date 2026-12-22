package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/unit"
)

// boardClipAt is the board's real clip in a frame hgt dp high at scale 1: the
// sheet under the strip and over the status bar.
func boardClipAt(win *window, hgt int) image.Rectangle {
	m := unit.Metric{PxPerDp: 1}
	return image.Rect(win.strip.rect.Min.X-m.Dp(stripInsetDp), win.strip.rect.Max.Y, win.strip.rect.Max.X+m.Dp(stripInsetDp), hgt-m.Dp(statusDp))
}

// wholeRows are the board's rows that show at their full height inside in.
func wholeRows(win *window, in image.Rectangle) (rs []boardRowHit) {
	for _, h := range win.board.rows {
		if h.rect.Dy() == boardRowDp && h.rect.In(in) {
			rs = append(rs, h)
		}
	}
	return rs
}

type shortBoard struct {
	t    *testing.T
	win  *window
	r    *input.Router
	w, h int
}

func (s shortBoard) draw() {
	sizedFrame(s.t, s.win, s.r, s.w, s.h)
	sizedFrame(s.t, s.win, s.r, s.w, s.h)
}

func (s shortBoard) scroll(dy int) {
	p := s.win.board.back.Min.Add(image.Pt(2, s.win.board.back.Dy()+40))
	s.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at(p), Scroll: f32.Pt(0, float32(dy))})
	s.draw()
}

func (s shortBoard) click(p image.Point) {
	s.r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(p)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(p)},
	)
	s.draw()
}

func (s shortBoard) press(name key.Name) {
	s.r.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
	s.draw()
}

// A short window never loses the board's list: a whole row shows as soon as the
// board opens and after scrolling to the end, takes a click, and the header's
// controls are all reachable.
func TestBoardShortWindowKeepsItsList(t *testing.T) {
	for _, mode := range []string{"full", "rail", "hidden"} {
		for _, token := range []bool{false, true} {
			for _, size := range []image.Point{{800, 320}, {800, 340}, {480, 320}} {
				t.Run(fmt.Sprintf("%s/token=%v/%v", mode, token, size), func(t *testing.T) {
					win, _, r, a, _, _, _ := memberWindow(t)
					win.opt.Config.SidebarMode, win.opt.Config.Motion = mode, "off"
					ks := dockAgents(t, win, a.ID, 4, "look around the code")
					tab := a.ID
					if !token {
						tab = 0
					}
					s := shortBoard{t, win, r, size.X, size.Y}
					open := func() {
						win.openBoard(tab)
						s.draw()
						if !win.board.missing {
							t.Fatal("the fixture has no hooks hint")
						}
					}
					row := func(when string, i int) boardRowHit {
						in := boardClipAt(win, size.Y)
						rs := wholeRows(win, in)
						if len(rs) == 0 {
							t.Fatalf("%s: no whole row inside %v; rows %v", when, in, win.board.rows)
						}
						return rs[(i+len(rs))%len(rs)]
					}
					// As opened, no header control is cut through by the title line.
					open()
					for _, c := range boardTools(win) {
						if c.name != "back" && !c.r.Empty() && c.r.Dy() < boardFieldDp-4 {
							t.Fatalf("as opened: %s %v is cut off", c.name, c.r)
						}
					}
					for _, end := range []bool{false, true} {
						open()
						when := "as opened"
						if end {
							when = "at the end"
							s.scroll(1 << 14)
							if got := row(when, -1).row.key; got != ks[len(ks)-1] {
								t.Fatalf("the last whole row at the end is %v", got)
							}
						}
						h := row(when, -1)
						s.click(center(h.rect).Round())
						if win.board.open || win.deckOf(a.ID).shown().view.agent != h.row.key {
							t.Fatalf("%s: a click on %v did not open it", when, h.row.key)
						}
					}

					// Down to the last row and back up, each selection wholly in view.
					open()
					for i := range 2 * len(ks) {
						name := key.NameDownArrow
						if i >= len(ks) {
							name = key.NameUpArrow
						}
						s.press(name)
						found := false
						for _, h := range wholeRows(win, boardClipAt(win, size.Y)) {
							found = found || h.row.key == win.board.sel
						}
						if !found {
							t.Fatalf("key %d: the selected %v is not wholly in view: %v", i, win.board.sel, win.board.rows)
						}
					}

					// Every header control shows whole at some scroll position.
					open()
					want := map[string]int{"search": boardFieldDp, "back": boardFieldDp, "set up": 29,
						"All": boardFieldDp - 4, "Needs you": boardFieldDp - 4, "Running": boardFieldDp - 4, "Done": boardFieldDp - 4}
					if token {
						want["session token"] = boardFieldDp - 4
					}
					s.scroll(-1 << 14)
					for range 40 {
						in := boardClipAt(win, size.Y)
						var shown []namedRect
						for _, c := range boardTools(win) {
							if c.r.Empty() {
								continue
							}
							shown = append(shown, c)
							if c.r.Dy() >= want[c.name]-2 {
								delete(want, c.name)
							}
						}
						for _, x := range win.board.rows {
							shown = append(shown, namedRect{"row", x.rect})
						}
						checkApart(t, "scrolled", in, shown)
						s.scroll(20)
					}
					if len(want) != 0 {
						t.Fatalf("never shown whole: %v", want)
					}

					// The search scrolls into view with the keyboard, and keeps it while typing.
					open()
					s.press("/")
					whole := func(when string) {
						if b := win.board.search; b.Dy() != boardFieldDp || !b.In(boardClipAt(win, size.Y)) {
							t.Fatalf("%s: search %v is not in view", when, b)
						}
					}
					whole("after /")
					s.r.Queue(key.EditEvent{Text: "look"}, key.SelectionEvent{Start: 4, End: 4})
					s.draw()
					if win.board.ed.Text() != "look" {
						t.Fatalf("typed %q", win.board.ed.Text())
					}
					whole("after typing")

					// Set up and the token answer a click once in view.
					for _, name := range []string{"set up", "session token"} {
						if name == "session token" && !token {
							continue
						}
						open()
						win.set.shown = false
						var hit image.Rectangle
						s.scroll(-1 << 14)
						for range 40 {
							hit = win.board.setup
							if name == "session token" {
								hit = win.board.token
							}
							if !hit.Empty() {
								break
							}
							s.scroll(20)
						}
						s.click(center(hit).Round())
						if name == "set up" && !win.set.shown || name != "set up" && win.board.tab != 0 {
							t.Fatalf("%s at %v did not answer", name, hit)
						}
						win.hideSettings()
					}
				})
			}
		}
	}
}

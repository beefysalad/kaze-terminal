package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/notify"
)

// A surface is one part of the window: its controls, which never share a pixel,
// and the rect they stay in. A nested pair (a close box on its row) is listed
// as inner, which only has to stay inside its owner.
type surface struct {
	name  string
	in    image.Rectangle
	rects []namedRect
	inner [][2]namedRect // control, owner
}

func (s *surface) add(name string, r image.Rectangle) {
	if !r.Empty() {
		s.rects = append(s.rects, namedRect{name, r})
	}
}

func (s *surface) nest(name string, r, owner image.Rectangle) {
	if !r.Empty() {
		s.inner = append(s.inner, [2]namedRect{{name, r}, {"its owner", owner}})
	}
}

func checkSurface(t *testing.T, at string, s surface) {
	t.Helper()
	for _, p := range s.inner {
		if !p[0].r.In(p[1].r) {
			t.Errorf("%s: %s: %s %v leaves %v", at, s.name, p[0].name, p[0].r, p[1].r)
		}
	}
	for i, a := range s.rects {
		if !a.r.In(s.in) {
			t.Errorf("%s: %s: %s %v leaves %v", at, s.name, a.name, a.r, s.in)
		}
		for _, b := range s.rects[i+1:] {
			if a.r.Overlaps(b.r) {
				t.Errorf("%s: %s: %s %v and %s %v intersect", at, s.name, a.name, a.r, b.name, b.r)
			}
		}
	}
}

// shownSurfaces are the last frame's parts, in window px, of a w x h frame.
func shownSurfaces(win *window, size image.Point, scale float32) []surface {
	m := unit.Metric{PxPerDp: scale}
	all := image.Rectangle{Max: size}
	var out []surface

	bar := surface{name: "title bar", in: image.Rect(0, 0, size.X, m.Dp(barDp))}
	b := win.bar
	for i, r := range []image.Rectangle{b.Toggle, b.Search, b.Agents, b.Gear, b.Buttons[0], b.Buttons[1], b.Buttons[2]} {
		bar.add([]string{"toggle", "search", "agents", "gear", "minimize", "maximize", "close"}[i], r)
	}
	for i, r := range b.Drag {
		bar.add(fmt.Sprintf("drag %d", i), r)
	}
	out = append(out, bar)

	st := surface{name: "session strip", in: win.strip.rect}
	view := image.Rect(0, 0, win.strip.lay.ViewW, win.strip.lay.Height).Add(win.strip.rect.Min)
	for i, x := range win.strip.lay.Tabs {
		r := x.Rect.Add(win.strip.rect.Min).Intersect(view)
		st.add(fmt.Sprintf("tab %d", i), r)
		if x.Rect.Add(win.strip.rect.Min).In(view) {
			st.nest("close", x.Close.Add(win.strip.rect.Min), r)
		}
	}
	if !win.strip.rect.Empty() {
		st.add("plus", win.strip.lay.Plus.Add(win.strip.rect.Min))
		out = append(out, st)
	}

	// The sidebar's list scrolls, so only its sides bound it.
	h := &win.side.hits
	if win.side.w > 0 {
		side := surface{name: "sidebar", in: image.Rect(win.side.at.X, -1<<20, win.side.at.X+win.side.w, 1<<20)}
		at := func(r image.Rectangle) image.Rectangle {
			if r.Empty() {
				return image.Rectangle{}
			}
			return r.Add(win.side.at)
		}
		for i, x := range h.rows {
			side.add(fmt.Sprintf("row %d", i), at(x.rect))
			side.nest("row close", at(x.close), at(x.rect))
		}
		for i, x := range h.members {
			side.add(fmt.Sprintf("member %d", i), at(x.rect))
		}
		for i, x := range h.runs {
			side.add(fmt.Sprintf("run %d", i), at(x.rect))
		}
		for i, x := range h.spaces {
			side.add(fmt.Sprintf("space %d", i), at(x.rect))
		}
		for i, x := range h.docs {
			side.add(fmt.Sprintf("doc %d", i), at(x.rect))
			side.nest("doc close", at(x.close), at(x.rect))
		}
		for i, x := range h.agents {
			side.add(fmt.Sprintf("agent %d", i), at(x.rect))
		}
		side.add("filter", at(h.filter))
		out = append(out, side)
	}

	d := &win.dock.hits
	if !d.panel.Empty() {
		row := surface{name: "dock tab row", in: d.row}
		for _, x := range d.tabs {
			row.add(fmt.Sprintf("tab %d", x.i), x.rect)
			row.nest("close", x.close, x.rect)
		}
		row.add("hide", d.hide)
		row.add("reader", d.reader)
		row.add("expand", d.expand)
		sub := surface{name: "dock sub-header", in: d.header}
		sub.add("activity", d.actTab)
		sub.add("report", d.repTab)
		sub.add("copy", d.copy)
		body := surface{name: "dock body", in: d.body}
		body.add("readable", d.modeRead)
		body.add("every step", d.modeEvery)
		out = append(out, row, sub, body)
	}

	if bd := &win.board; bd.open {
		sheet := image.Rect(win.strip.rect.Min.X-m.Dp(stripInsetDp), win.strip.rect.Min.Y, win.strip.rect.Max.X+m.Dp(stripInsetDp), size.Y-m.Dp(statusDp))
		tools := surface{name: "board header", in: sheet}
		for _, c := range boardTools(win) { // a short sheet scrolls some out of sight
			tools.add(c.name, c.r)
		}
		tools.add("open in session", bd.openIn)
		tools.add("copy report", bd.copy)
		tools.add("open in reader", bd.reader)
		list := surface{name: "board list", in: sheet}
		for i, c := range bd.cardHits {
			list.add(fmt.Sprintf("go to %d", i), c.goTo)
			list.add(fmt.Sprintf("clear %d", i), c.clear)
			list.add(fmt.Sprintf("fold %d", i), c.fold)
		}
		for i, x := range bd.rows {
			list.add(fmt.Sprintf("row %d", i), x.rect)
			list.nest("row close", x.close, x.rect)
		}
		if sheet.Dx() >= m.Dp(240) { // under that the four filters cannot fit
			out = append(out, tools)
		}
		out = append(out, list)
	}

	status := surface{name: "status bar", in: all}
	for g, r := range win.stat.l.Groups {
		status.add(fmt.Sprintf("group %d", g), r.Add(image.Pt(0, win.stat.y)))
	}
	out = append(out, status)

	banner := surface{name: "banner", in: all}
	for i, x := range win.wsr.hits {
		banner.add(fmt.Sprintf("button %d", i), x.rect)
	}
	toasts := surface{name: "alert cards", in: all}
	for i, x := range win.ui.toastHits {
		toasts.add(fmt.Sprintf("card %d", i), x.rect)
		toasts.nest("close", x.closeRect, x.rect)
	}
	return append(out, banner, toasts)
}

// Controls never share a pixel, whatever the window's size, the sidebar, the
// panel, the board and the scale.
func TestSurfacesNeverOverlap(t *testing.T) {
	long := "a session with a rather long name"
	widths := underRace([]int{1000, 880, 760, 675, 600, 560, 480, 400, 330, 300}, []int{1000, 675, 480, 300})
	for _, custom := range []bool{true, false} {
		for _, mode := range []string{"full", "rail", "hidden"} {
			for _, side := range []string{"left", "right"} {
				if !custom && side == "right" {
					continue // the traffic lights only change the title bar's left
				}
				t.Run(fmt.Sprintf("%v/%s/%s", custom, mode, side), func(t *testing.T) {
					win, _, r, a, b, m1, _ := memberWindow(t)
					win.custom = custom
					win.opt.Config.SidebarMode, win.opt.Config.SidebarSide = mode, side
					win.opt.Config.Motion = "off"
					c := openIn(t, win, osPath("/code/alpha/"+long))
					win.mgr.SetActive(a.ID)
					ks := dockAgents(t, win, a.ID, 4, strings.Repeat("look around the code ", 3))
					win.onNotify(notify.Msg{Tab: int(a.ID), Kind: notify.KindAgentStop, Session: "s", AgentID: ks[3].ID, Report: "done"})
					win.openReportDoc(a.ID, long, "# Report\n\nbody")
					win.hideDoc()
					win.onNotify(notify.Msg{Tab: int(b.ID), Kind: notify.KindNeeds, Reason: long})
					win.onNotify(notify.Msg{Tab: int(c.ID), Kind: notify.KindDone, Reason: long})
					check := func(state string, scale float32, w, hgt int) {
						at := fmt.Sprintf("%s %dx%d at %v", state, w, hgt, scale)
						scaledFrame(t, win, r, w, hgt, scale)
						size := image.Pt(int(float32(w)*scale), int(float32(hgt)*scale))
						for _, s := range shownSurfaces(win, size, scale) {
							checkSurface(t, at, s)
						}
						if t.Failed() {
							t.FailNow()
						}
					}
					all := func(state string) {
						for _, w := range widths {
							for _, h := range []int{700, 300} {
								check(state, 1, w, h)
							}
						}
						for _, scale := range underRace([]float32{1.125, 1.25, 1.5, 2}, []float32{1.5}) {
							for _, w := range []int{900, 400} {
								check(state, scale, w, 600)
							}
						}
					}
					// The traffic lights only move the title bar: the panel's states
					// add nothing to that run.
					if custom {
						win.openDock(a.ID, ks[3]) // a finished agent: Open in reader and Copy report
						all("dock on a finished agent")
						win.openDockMember(a.ID, m1.ID)
						all("dock on a member")
						win.showEntry(win.deckOf(a.ID), 0)
						all("dock on a running agent")
						win.closeDock(a.ID)
					}
					all("dock closed")
					win.openBoard(a.ID)
					all("board")
					win.openBoard(c.ID) // a long name in the session token and Back
					all("board of a long-named session")
				})
			}
		}
	}
}

// Every control that shows at rest has something painted in it. The window's
// drag gaps are empty by design, and close boxes show on hover.
func TestNoControlIsPaintedBlank(t *testing.T) {
	for _, mode := range []string{"full", "rail"} {
		win, _, r, a, b, m1, _ := memberWindow(t)
		win.opt.Config.SidebarMode, win.opt.Config.Motion = mode, "off"
		ks := dockAgents(t, win, a.ID, dockMaxTabs-1, "look around the code")
		win.onNotify(notify.Msg{Tab: int(a.ID), Kind: notify.KindAgentStop, Session: "s", AgentID: ks[0].ID, Report: "done"})
		win.onNotify(notify.Msg{Tab: int(b.ID), Kind: notify.KindNeeds})
		win.openDockMember(a.ID, m1.ID)
		for _, state := range []string{"member", "finished agent", "board"} {
			switch state {
			case "finished agent":
				win.showEntry(win.deckOf(a.ID), 0)
			case "board":
				win.openBoard(a.ID)
			}
			for _, w := range []int{1000, 675, 560, 440} {
				sizedFrame(t, win, r, w, 600)
				ops, size := rigFrame(t, win, r, w, 600)
				img := renderImage(t, ops, size)
				for _, s := range shownSurfaces(win, size, 1) {
					for _, c := range s.rects {
						q := c.r.Intersect(image.Rectangle{Max: size}).Intersect(s.in)
						if strings.HasPrefix(c.name, "drag") || q.Dy() < 4 {
							continue
						}
						n, _ := changedFrom(img, q, img.RGBAAt(q.Min.X+1, q.Min.Y+1))
						if n < 12 {
							t.Errorf("%s %s %d wide: %s: %s %v is painted blank", mode, state, w, s.name, c.name, q)
						}
					}
				}
			}
		}
	}
}

// changedFrom counts r's pixels that differ from fill.
func changedFrom(img *image.RGBA, r image.Rectangle, fill color.RGBA) (n int, last image.Point) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !samePixel(img.RGBAAt(x, y), fill) {
				n, last = n+1, image.Pt(x, y)
			}
		}
	}
	return n, last
}

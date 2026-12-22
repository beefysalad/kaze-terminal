package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/io/pointer"
)

// However narrow the panel, its selected tab is drawn, clear of the buttons,
// with a close button that closes it.
func TestDockSelectedTabStaysAtEveryWidth(t *testing.T) {
	for _, mode := range []string{"full", "rail", "hidden"} {
		for _, side := range []string{"left", "right"} {
			for _, sel := range []int{0, 2, 5} {
				t.Run(fmt.Sprintf("%s/%s/%d", mode, side, sel), func(t *testing.T) {
					win, _, r, a, _, _, _ := memberWindow(t)
					win.opt.Config.SidebarMode, win.opt.Config.SidebarSide = mode, side
					dockAgents(t, win, a.ID, dockMaxTabs, "look around the code")
					d := win.deckOf(a.ID)
					win.showEntry(d, sel)
					for w := 700; w >= 300; w -= 5 {
						sizedFrame(t, win, r, w, 700)
						h := win.dock.hits
						if h.row.Dx() < 140 {
							continue // no room beside the Hide button
						}
						var found *dockTabHit
						for i := range h.tabs {
							if h.tabs[i].i == sel {
								found = &h.tabs[i]
							}
						}
						if found == nil {
							t.Fatalf("width %d (row %d): the selected tab is not drawn among %d", w, h.row.Dx(), len(h.tabs))
						}
						if !found.close.In(found.rect) || found.rect.Min.X < h.row.Min.X || found.rect.Max.X > h.hide.Min.X {
							t.Fatalf("width %d: tab %v close %v, row %v, Hide %v", w, found.rect, found.close, h.row, h.hide)
						}
						// Every tab is there while each can have its least width.
						if room := h.hide.Min.X - 12 - h.row.Min.X; room >= dockTabOnMinDp+(dockMaxTabs-1)*(dockTabFloorDp+4) && len(h.tabs) != dockMaxTabs {
							t.Fatalf("width %d: %d tabs in %d px", w, len(h.tabs), room)
						}
					}
				})
			}
		}
	}
}

// The review's case: three agents, the third shown, at 560 to 570 wide.
func TestDockNarrowSelectedTabCloses(t *testing.T) {
	for _, w := range []int{560, 565, 570} {
		win, _, r, a, _, _, _ := memberWindow(t)
		dockAgents(t, win, a.ID, 3, "look around the code")
		sizedFrame(t, win, r, w, 700)
		sizedFrame(t, win, r, w, 700)
		var hit dockTabHit
		for _, h := range win.dock.hits.tabs {
			if h.i == 2 {
				hit = h
			}
		}
		if hit.rect.Empty() {
			t.Fatalf("width %d: the selected tab is not drawn", w)
		}
		r.Queue(pressEv(centre(hit.close)), releaseEv(centre(hit.close)))
		sizedFrame(t, win, r, w, 700)
		sizedFrame(t, win, r, w, 700)
		if n := len(win.deckOf(a.ID).entries); n != 2 {
			t.Fatalf("width %d: %d tabs after closing the selected one", w, n)
		}
	}
}

// A shrunk tab is mostly close button, so only the selected one has one: a
// click anywhere on another shows it, hovered or not.
func TestDockShrunkTabClickSelects(t *testing.T) {
	win, _, r, a, _, _, _ := memberWindow(t)
	dockAgents(t, win, a.ID, dockMaxTabs, "look around the code")
	const w = 700
	sizedFrame(t, win, r, w, 700)
	sizedFrame(t, win, r, w, 700)
	d := win.deckOf(a.ID)
	other := win.dock.hits.tabs[0]
	if other.i == d.on || other.rect.Dx() >= dockTabMinDp {
		t.Fatalf("fixture: tab %d %v, selected %d, want a shrunk tab that is not shown", other.i, other.rect, d.on)
	}
	p := image.Pt(other.rect.Max.X-10, other.rect.Min.Y+other.rect.Dy()/2)
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(p)})
	sizedFrame(t, win, r, w, 700)
	sizedFrame(t, win, r, w, 700)
	r.Queue(pressEv(p), releaseEv(p))
	sizedFrame(t, win, r, w, 700)
	sizedFrame(t, win, r, w, 700)
	if len(d.entries) != dockMaxTabs || d.on != other.i {
		t.Fatalf("%d tabs, shown %d: want all %d and tab %d shown", len(d.entries), d.on, dockMaxTabs, other.i)
	}
}

// The Activity / Report switch stays in a panel as narrow as the narrowest
// window makes it: the elapsed time gives way to it.
func TestDockSwitchStaysInANarrowPanel(t *testing.T) {
	for _, mode := range []string{"full", "rail", "hidden"} {
		for w := 340; w >= 300; w -= 5 {
			win, _, r, a, _, _, _ := memberWindow(t)
			win.opt.Config.SidebarMode = mode
			dockAgents(t, win, a.ID, 1, "look around")
			sizedFrame(t, win, r, w, 700)
			sizedFrame(t, win, r, w, 700)
			h := win.dock.hits
			if h.actTab.Empty() || h.repTab.Empty() || h.repTab.Max.X > h.header.Max.X {
				t.Errorf("%s width %d: switch %v %v in header %v", mode, w, h.actTab, h.repTab, h.header)
			}
		}
	}
}

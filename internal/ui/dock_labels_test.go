package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
)

// The least text a tab shows: two letters and the ellipsis.
const testTabTextDp = 16

// checkTabLabels fails on a drawn tab whose label is missing, too short to
// read, outside the tab or under its close button.
func checkTabLabels(t *testing.T, win *window, at string, scale float32) {
	t.Helper()
	d := win.deckOf(win.dockOwner())
	h := win.dock.hits
	least := unit.Metric{PxPerDp: scale}.Dp(testTabTextDp)
	for i, x := range h.tabs {
		if x.label.Dx() < least || !x.label.In(x.rect) || x.label.Overlaps(x.close) {
			t.Fatalf("%s: tab %d of %d %v (selected %d): label %v, close %v", at, x.i, len(d.entries), x.rect, d.on, x.label, x.close)
		}
		if x.i == d.on && x.close.Empty() {
			t.Fatalf("%s: the selected tab %v has no close button", at, x.rect)
		}
		if i > 0 && x.rect.Overlaps(h.tabs[i-1].rect) {
			t.Fatalf("%s: tabs %v and %v overlap", at, h.tabs[i-1].rect, x.rect)
		}
		for _, b := range []image.Rectangle{h.hide, h.reader, h.expand} {
			if x.rect.Overlaps(b) || !x.rect.In(h.row) {
				t.Fatalf("%s: tab %v, button %v, row %v", at, x.rect, b, h.row)
			}
		}
	}
}

// Every tab drawn in the panel's row shows who it is, at any width.
func TestDockEveryDrawnTabHasALabel(t *testing.T) {
	for _, mode := range []string{"full", "rail", "hidden"} {
		for _, side := range []string{"left", "right"} {
			t.Run(mode+"/"+side, func(t *testing.T) {
				win, _, r, a, _, m1, m2 := memberWindow(t)
				win.opt.Config.SidebarMode, win.opt.Config.SidebarSide = mode, side
				dockAgents(t, win, a.ID, 4, "look around the code")
				win.openDockMember(a.ID, m1.ID)
				win.openDockMember(a.ID, m2.ID)
				d := win.deckOf(a.ID)
				for _, sel := range []int{0, 3, 5} {
					win.showEntry(d, sel)
					for w := 1000; w >= 300; w -= 10 {
						sizedFrame(t, win, r, w, 500)
						if h := win.dock.hits; h.row.Dx() >= 200 {
							if len(h.tabs) == 0 {
								t.Fatalf("width %d: no tab drawn in %v", w, h.row)
							}
							checkTabLabels(t, win, fmt.Sprintf("width %d selected %d", w, sel), 1)
						}
					}
				}
			})
		}
	}
}

// The review's cases, by what is painted: every tab's label rect holds ink.
func TestDockShrunkTabsArePainted(t *testing.T) {
	for _, tc := range []struct{ w, agents int }{{560, 4}, {650, 6}} {
		win, _, r, a, _, _, _ := memberWindow(t)
		dockAgents(t, win, a.ID, tc.agents, "look around the code")
		sizedFrame(t, win, r, tc.w, 700)
		ops, size := rigFrame(t, win, r, tc.w, 700)
		img := renderImage(t, ops, size)
		for _, x := range win.dock.hits.tabs {
			fill := img.RGBAAt(x.rect.Min.X+4, x.rect.Min.Y+4)
			ink := 0
			for y := x.rect.Min.Y + 4; y < x.rect.Max.Y-4; y++ {
				for px := x.rect.Min.X + 6; px < x.rect.Max.X-6; px++ {
					if !samePixel(img.RGBAAt(px, y), fill) && !image.Pt(px, y).In(x.close) {
						ink++
					}
				}
			}
			if ink < 20 {
				t.Errorf("%d wide: tab %d %v is painted blank (%d px of ink)", tc.w, x.i, x.rect, ink)
			}
		}
	}
}

// A name or type the font cannot draw still leaves its tab with a word.
func TestDockTabWithAnUndrawableNameHasALabel(t *testing.T) {
	win, _, r, a, _, _, _ := memberWindow(t)
	win.liveMgr.Store(win.mgr)
	m := openMember(t, win, "\U000F0000\U000F0001")
	win.mgr.SetActive(a.ID)
	win.openDockMember(a.ID, m.ID)
	win.onNotify(notify.Msg{Tab: int(a.ID), Kind: notify.KindAgentStart, Session: "s", AgentID: "x", AgentType: "\U000F0000"})
	win.openDock(a.ID, subagents.Key{Session: "s", ID: "x"})
	sizedFrame(t, win, r, 1000, 700)
	sizedFrame(t, win, r, 1000, 700)
	if n := len(win.dock.hits.tabs); n != 2 {
		t.Fatalf("%d tabs", n)
	}
	checkTabLabels(t, win, "undrawable names", 1)
}

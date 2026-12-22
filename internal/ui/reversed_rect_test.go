package ui

import (
	"image"
	"strings"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
)

// image.Rect swaps its ends when they cross, so a pane with no room left turned
// into one hanging outside it. These draw each such pane with no room.

// A panel whose open prompt takes it all leaves the body below it empty: no
// mode switch is drawn past the panel's end.
func TestDockOpenPromptLeavesNoBodyPastThePanel(t *testing.T) {
	win, _, r, a, _, _, _ := memberWindow(t)
	win.opt.Config.Motion = "off"
	win.liveMgr.Store(win.mgr)
	long := strings.Repeat("a long line of the prompt\n\n", 40)
	win.onNotify(notify.Msg{Tab: int(a.ID), Kind: notify.KindTool, Session: "s", Tool: "Agent", AgentType: "Explore", Description: "d", TaskPrompt: long})
	win.onNotify(notify.Msg{Tab: int(a.ID), Kind: notify.KindAgentStart, Session: "s", AgentID: "x", AgentType: "Explore"})
	k := subagents.Key{Session: "s", ID: "x"}
	sizedFrame(t, win, r, 1000, 600)
	if x := win.subs.Get(k); x == nil || x.Prompt == "" {
		t.Fatal("the agent has no prompt")
	}
	win.openDock(a.ID, k)
	win.dockOf(a.ID).promptOpen = true
	sizedFrame(t, win, r, 1000, 600)
	h := win.dock.hits
	for _, c := range []image.Rectangle{h.mode, h.modeRead, h.modeEvery} {
		if !c.Empty() && !c.In(h.body) {
			t.Fatalf("%v is outside the body %v of the panel %v", c, h.body, h.panel)
		}
	}
}

// A body too short for the mode row leaves nothing under it, not a strip below.
func TestDockModeRowLeavesNothingBelowAShortBody(t *testing.T) {
	win, _, r, a, _, _, _ := memberWindow(t)
	ks := dockAgents(t, win, a.ID, 1, "look")
	sizedFrame(t, win, r, 1000, 600)
	s := win.dockOf(a.ID)
	var h dockHits
	var texts []string
	inner := image.Rect(0, 100, 600, 110)
	rest := win.drawActMode(pageContext(1000, 600), s, win.subs.Get(ks[0]), inner, s.inkFor(win.ui, win.pal.BG), &h, &texts)
	if rest.Dy() > 0 {
		t.Fatalf("left %v under a mode row in %v", rest, inner)
	}
}

// The workspace editor's tab list starts under its head rows even when those
// already reach the end of the pane.
func TestWorkspaceTabListStartsUnderTheHead(t *testing.T) {
	win := sheetWindow(t, "midnight")
	saveWorkspaces(t, win, "ws_a")
	for i, s := range win.sections() {
		if s.title == "Workspaces" {
			win.selectSection(i)
		}
	}
	win.activate("ws.edit", 0)
	tabAt := func(h int) int {
		win.set.scroll = 0
		g := pageContext(480, h)
		win.drawSettings(g, image.Rect(0, 0, 480, h))
		for _, c := range win.set.controls {
			if c.id == "ws.sel" {
				return c.rect.Min.Y
			}
		}
		t.Fatalf("%d high: no tab item in %v; draft %v", h, win.set.controls, win.wsp.draft != nil)
		return 0
	}
	if tall, short := tabAt(900), tabAt(120); short != tall {
		t.Fatalf("the tab list is at %d in a short page, %d in a tall one", short, tall)
	}
}

// A document whose header notes fill the page has an empty view, not one above
// the page's end.
func TestDocViewIsEmptyUnderATallHeader(t *testing.T) {
	win, _, r, a, _, _, _ := memberWindow(t)
	win.opt.Config.Motion = "off"
	win.openReportDoc(a.ID, "report", "# Report\n\nbody")
	sizedFrame(t, win, r, 1000, 600)
	page := image.Rect(0, 0, 600, 30)
	win.drawDoc(pageContext(1000, 600), win.shownDoc(), page)
	if v := win.docs.hits.view; !v.Empty() && !v.In(page) {
		t.Fatalf("view %v leaves the page %v", v, page)
	}
}

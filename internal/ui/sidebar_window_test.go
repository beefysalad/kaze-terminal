package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/beefysalad/kaze-terminal/internal/config"
	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/vt"
)

func centre(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

// sideWindow is a test window for whole headless frames with the sidebar on. A
// folder under code/<repo>/ belongs to that repo; cfgPath stays "" so nothing is saved.
func sideWindow(t *testing.T, custom bool) (*window, *recStarter) {
	t.Helper()
	st := &recStarter{}
	win := testWindow(t, st)
	win.ui = newChrome()
	win.focused = true
	win.termTag, win.capTag, win.toastTag = new(int), new(int), new(int)
	win.opt.Config = config.Default()
	win.custom = custom
	win.branchFn = func(string) string { return "" }
	win.repoFn = func(dir string) (string, string) {
		parts := strings.Split(filepath.ToSlash(dir), "/")
		for i, p := range parts {
			if p == "code" && i+1 < len(parts) {
				return "key-" + parts[i+1], parts[i+1]
			}
		}
		return "", ""
	}
	return win, st
}

// osPath turns a slash path into an absolute one for this OS: /code/X/a is
// C:\code\X\a on Windows and stays /code/X/a elsewhere, so fixtures split and
// shorten the way real folders do on the machine running the test.
func osPath(p string) string {
	if runtime.GOOS == "windows" {
		return `C:` + filepath.FromSlash(p)
	}
	return p
}

// openIn opens a session whose shell reports dir; "" leaves it without a folder.
func openIn(t *testing.T, win *window, dir string) *tabs.Tab {
	t.Helper()
	tab, err := win.mgr.New()
	if err != nil {
		t.Fatal(err)
	}
	if dir != "" {
		report(t, tab, dir)
	}
	return tab
}

// openMember opens a workspace run member in run 1.
func openMember(t *testing.T, win *window, title string) *tabs.Tab {
	t.Helper()
	if win.runs == nil {
		win.runs = map[uint64]*wsRun{}
	}
	run := win.runs[1]
	if run == nil {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		run = &wsRun{id: 1, workspace: "w1", name: "samurai", ctx: ctx, cancel: cancel}
		win.runs[1] = run
	}
	tab, err := win.mgr.NewOpts(tabs.StartOpts{Title: title, Color: "cyan",
		Group: &tabs.Group{Workspace: "w1", Name: "samurai", Run: 1, Member: len(run.members)}})
	if err != nil {
		t.Fatal(err)
	}
	run.members = append(run.members, &wsMember{tab: tab.ID, title: title})
	return tab
}

// sideFrame is one frame at the usual test size: 1000 x 600 plus the tab strip,
// so the terminal area is the one these tests were written against.
func sideFrame(t *testing.T, win *window, r *input.Router) {
	sizedFrame(t, win, r, 1000, 600+stripHeightDp)
}

// sidePt is a sidebar-local point in window pixels.
func sidePt(win *window, p image.Point) f32.Point {
	p = p.Add(win.side.at)
	return f32.Pt(float32(p.X), float32(p.Y))
}

func sideClick(win *window, r *input.Router, rect image.Rectangle, b pointer.Buttons) {
	at := sidePt(win, centre(rect))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
}

func rowHit(t *testing.T, win *window, id tabs.TabID) sideRowHit {
	t.Helper()
	for _, h := range win.side.hits.rows {
		if h.id == id {
			return h
		}
	}
	t.Fatalf("no sidebar row for tab %d in %+v", id, win.side.hits.rows)
	return sideRowHit{}
}

func hasRow(win *window, id tabs.TabID) bool {
	for _, h := range win.side.hits.rows {
		if h.id == id {
			return true
		}
	}
	return false
}

func hasSpace(win *window, key string) bool {
	for _, h := range win.side.hits.spaces {
		if h.key == key {
			return true
		}
	}
	return false
}

func TestClickingAnAgentRowShowsItsTab(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	b := openIn(t, win, "")
	markAgent(win, a.ID)
	markAgent(win, b.ID)
	win.mgr.SetActive(a.ID)
	var r input.Router
	sideFrame(t, win, &r)
	sideClick(win, &r, rowHit(t, win, b.ID).rect, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	if got := win.mgr.Active().ID; got != b.ID {
		t.Fatalf("active %d after clicking b's agent row, want %d", got, b.ID)
	}
}

func TestClosingTheShownSessionSkipsMembers(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	openMember(t, win, "api")
	b := openIn(t, win, "")
	win.mgr.SetActive(a.ID)
	win.runShortcut(layout.Context{}, actCloseTab)
	if win.mgr.Has(a.ID) {
		t.Fatal("close left a open")
	}
	if got := win.mgr.Active().ID; got != b.ID {
		t.Fatalf("shown %d after closing a, want the next session b (%d), not the member", got, b.ID)
	}

	// A middle click on an agent row closes through the same path.
	c := openIn(t, win, "")
	for _, id := range []tabs.TabID{b.ID, c.ID} {
		markAgent(win, id)
	}
	win.mgr.SetActive(b.ID)
	var r input.Router
	sideFrame(t, win, &r)
	sideClick(win, &r, rowHit(t, win, b.ID).rect, pointer.ButtonTertiary)
	sideFrame(t, win, &r)
	if win.mgr.Has(b.ID) || win.mgr.Active().ID != c.ID {
		t.Fatalf("middle click: b open %v, active %d, want c (%d)", win.mgr.Has(b.ID), win.mgr.Active().ID, c.ID)
	}
}

func TestClosingTheLastSessionShowsAMember(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	m := openMember(t, win, "api")
	win.mgr.SetActive(a.ID)
	win.closeTab(a.ID)
	if win.mgr.Has(a.ID) {
		t.Fatal("closeTab left a open")
	}
	if got := win.mgr.Active(); got == nil || got.ID != m.ID {
		t.Fatalf("shown %v after closing the last session, want member %d", got, m.ID)
	}
}

func TestNextPrevFollowSidebarOrder(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, osPath("/code/X/a"))
	b := openIn(t, win, "")
	openMember(t, win, "api")
	c := openIn(t, win, osPath("/code/X/c"))
	win.mgr.SetActive(a.ID)
	ctrlTab := key.Event{Name: key.NameTab, Modifiers: key.ModCtrl, State: key.Press}
	// The tab strip shows one space: a and c are space X, b is the Shell space.
	// Next and prev wrap inside the shown space; members are skipped.
	want := []tabs.TabID{c.ID, a.ID, c.ID}
	for i, w := range want {
		win.route(layout.Context{}, []event.Event{ctrlTab}, 8, 16)
		if got := win.mgr.Active().ID; got != w {
			t.Fatalf("Ctrl+Tab %d went to %d, want %d (a, c wrap inside space X; members skipped)", i+1, got, w)
		}
	}
	win.runShortcut(layout.Context{}, actPrevTab)
	if got := win.mgr.Active().ID; got != a.ID {
		t.Fatalf("prev from c went to %d, want a (%d)", got, a.ID)
	}
	_ = b

	// Settings sits at the start of the order while open, as before.
	win.openSettings()
	win.runShortcut(layout.Context{}, actNextTab)
	if win.set.shown || win.mgr.Active().ID != a.ID {
		t.Fatalf("next from settings: shown %v active %d, want a", win.set.shown, win.mgr.Active().ID)
	}
	win.runShortcut(layout.Context{}, actPrevTab)
	if !win.set.shown {
		t.Fatal("prev from the first session did not show settings")
	}
}

func TestNextFromAMemberGoesToTheFirstSession(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	m := openMember(t, win, "api")
	b := openIn(t, win, "")
	win.mgr.SetActive(m.ID)
	win.runShortcut(layout.Context{}, actNextTab)
	if got := win.mgr.Active().ID; got != a.ID {
		t.Fatalf("next from a member went to %d, want the first session %d", got, a.ID)
	}
	win.mgr.SetActive(m.ID)
	win.runShortcut(layout.Context{}, actPrevTab)
	if got := win.mgr.Active().ID; got != b.ID {
		t.Fatalf("prev from a member went to %d, want the last session %d", got, b.ID)
	}
}

func TestSpaceLineIsNotAFoldHeader(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, osPath("/code/X/a"))
	c := openIn(t, win, osPath("/code/X/c"))
	win.mgr.SetActive(a.ID)
	var r input.Router
	sideFrame(t, win, &r)
	if len(win.side.hits.spaces) != 1 {
		t.Fatalf("%d space lines, want 1", len(win.side.hits.spaces))
	}
	sideClick(win, &r, win.side.hits.spaces[0].rect, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	sideFrame(t, win, &r)
	if len(win.side.folded) != 0 || len(win.side.hits.spaces) != 1 || win.mgr.Active() == nil {
		t.Fatalf("a click on a space line folded something: folded %v", win.side.folded)
	}
	_ = c
}

func TestToggleSidebarCyclesAndSaves(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	win.cfgPath = filepath.Join(t.TempDir(), "config.toml")
	var r input.Router
	sideFrame(t, win, &r)
	if win.side.hidden || len(win.side.hits.spaces) != 1 {
		t.Fatalf("sidebar hidden %v with %d spaces at start", win.side.hidden, len(win.side.hits.spaces))
	}
	ctrlShiftB := key.Event{Name: "B", Modifiers: key.ModCtrl | key.ModShift, State: key.Press}
	win.route(layout.Context{}, []event.Event{ctrlShiftB}, 8, 16)
	sideFrame(t, win, &r)
	if win.side.hidden || win.side.mode != sideRail {
		t.Fatalf("after Ctrl+Shift+B: hidden %v, mode %v, want the rail", win.side.hidden, win.side.mode)
	}
	if win.gridMin.X != gutterDp+railW+termPadXDp {
		t.Fatalf("grid starts at x=%d with the rail, want %d", win.gridMin.X, gutterDp+railW+termPadXDp)
	}
	b, err := os.ReadFile(win.cfgPath)
	if err != nil || !strings.Contains(string(b), `sidebar_mode = "rail"`) {
		t.Fatalf("config file %q (%v), want sidebar_mode = \"rail\"", b, err)
	}
	win.route(layout.Context{}, []event.Event{ctrlShiftB}, 8, 16)
	sideFrame(t, win, &r)
	if !win.side.hidden || win.gridMin.X != gutterDp+termPadXDp {
		t.Fatalf("a second Ctrl+Shift+B: hidden %v, grid x %d", win.side.hidden, win.gridMin.X)
	}
	win.route(layout.Context{}, []event.Event{ctrlShiftB}, 8, 16)
	sideFrame(t, win, &r)
	if win.side.hidden || win.side.mode != sideFull || len(win.side.hits.spaces) != 1 {
		t.Fatal("a third Ctrl+Shift+B did not bring the full sidebar back")
	}
	if b, _ := os.ReadFile(win.cfgPath); !strings.Contains(string(b), `sidebar_mode = "full"`) {
		t.Fatalf("config file %q, want sidebar_mode = \"full\"", b)
	}
}

func TestNarrowWindowShowsTheRailWithoutSaving(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	win.cfgPath = filepath.Join(t.TempDir(), "config.toml")
	var r input.Router
	sizedFrame(t, win, &r, 500, 600)
	if win.side.hidden || win.side.mode != sideRail || len(win.side.hits.rows) != 1 || !win.side.hits.filter.Empty() || win.gridMin.X != gutterDp+railW+termPadXDp {
		t.Fatalf("500px wide: hidden %v, mode %v, %d rows, grid x %d", win.side.hidden, win.side.mode, len(win.side.hits.rows), win.gridMin.X)
	}
	if win.savedSideMode() != sideFull {
		t.Fatal("a narrow window changed the setting")
	}
	if _, err := os.Stat(win.cfgPath); !os.IsNotExist(err) {
		t.Fatalf("a narrow window wrote the config (%v)", err)
	}
	sizedFrame(t, win, &r, 1000, 600)
	if win.side.hidden || win.side.mode != sideFull || len(win.side.hits.spaces) != 1 {
		t.Fatal("widening the window did not bring the full sidebar back")
	}
}

func TestHoverInvalidatesOnlyOnChange(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	b := openIn(t, win, "")
	markAgent(win, a.ID)
	markAgent(win, b.ID)
	var r input.Router
	sideFrame(t, win, &r)
	ra, rb := rowHit(t, win, a.ID).rect, rowHit(t, win, b.ID).rect
	for i := range 5 {
		p := centre(ra).Add(image.Pt(i, 0))
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: sidePt(win, p)})
	}
	sideFrame(t, win, &r)
	if win.side.redraws != 1 || win.side.st.hover != a.ID {
		t.Fatalf("5 moves over one row: %d redraws, hover %d; want 1 and %d", win.side.redraws, win.side.st.hover, a.ID)
	}
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: sidePt(win, centre(rb))})
	sideFrame(t, win, &r)
	if win.side.redraws != 2 || win.side.st.hover != b.ID {
		t.Fatalf("move to the next row: %d redraws, hover %d; want 2 and %d", win.side.redraws, win.side.st.hover, b.ID)
	}
}

func TestKeyboardSelectionScrollsTheSpaceIntoView(t *testing.T) {
	win, _ := sideWindow(t, true)
	var ids []tabs.TabID
	for i := range 40 { // one tab in each of 40 spaces
		ids = append(ids, openIn(t, win, osPath("/code/r"+strconv.Itoa(i)+"/x")).ID)
	}
	win.mgr.SetActive(ids[0])
	var r input.Router
	sideFrame(t, win, &r)
	if len(win.side.hits.spaces) >= 40 {
		t.Fatal("all 40 spaces are visible unscrolled; the test needs more")
	}
	win.runShortcut(layout.Context{}, actPrevTab)
	sideFrame(t, win, &r)
	if win.mgr.Active().ID != ids[39] {
		t.Fatalf("prev from the first went to %d, want the last", win.mgr.Active().ID)
	}
	h := spaceRect(t, win, "key-r39")
	if !h.rect.In(win.side.hits.list) || h.rect.Dy() != sideSpaceH {
		t.Fatalf("space %v is not wholly inside the list %v", h.rect, win.side.hits.list)
	}
	win.runShortcut(layout.Context{}, actNextTab)
	sideFrame(t, win, &r)
	if h := spaceRect(t, win, "key-r0"); h.rect.Dy() != sideSpaceH {
		t.Fatalf("wrapping to the first space left it cut: %v", h.rect)
	}
}

// macOS draws Kaze's own title bar too (spec 5): the sidebar starts below it,
// and hiding the sidebar leaves nothing behind.
func TestMacHasTheSharedTitleBar(t *testing.T) {
	win, _ := sideWindow(t, false)
	openIn(t, win, "")
	var r input.Router
	sideFrame(t, win, &r)
	if win.bar.Toggle.Empty() || win.bar.Gear.Empty() || win.bar.Buttons[0] != (image.Rectangle{}) {
		t.Fatalf("mac bar %+v", win.bar)
	}
	if win.side.at != image.Pt(gutterDp, barDp) || win.gridMin.Y != barDp+stripHeightDp+termPadYDp {
		t.Fatalf("sidebar at %v, grid at %v", win.side.at, win.gridMin)
	}
	click(win, win.bar.Gear)
	if !win.set.shown {
		t.Fatal("the title bar gear did not open settings")
	}
	win.hideSettings()
	click(win, win.bar.Toggle)
	sideFrame(t, win, &r)
	if win.side.mode != sideRail || win.gridMin.X != gutterDp+railW+termPadXDp {
		t.Fatalf("one click: mode %v, grid x %d, want the rail", win.side.mode, win.gridMin.X)
	}
	click(win, win.bar.Toggle)
	sideFrame(t, win, &r)
	if !win.side.hidden || win.gridMin.X != gutterDp+termPadXDp {
		t.Fatalf("hidden: grid x %d, want 24 (nothing left behind)", win.gridMin.X)
	}
	click(win, win.bar.Toggle)
	sideFrame(t, win, &r)
	if win.side.hidden || win.side.mode != sideFull {
		t.Fatal("the toggle did not bring the sidebar back")
	}
}

// Windows: name and toggle at the left, gear before the caption buttons.
func TestWindowsBarHasTheToggleAndGear(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	var r input.Router
	sideFrame(t, win, &r)
	b := win.bar
	if b.Toggle.Empty() || b.Word.Empty() || b.Gear.Empty() || len(b.Drag) == 0 {
		t.Fatalf("bar %+v", b)
	}
	if !(b.Word.Max.X <= b.Toggle.Min.X && b.Toggle.Max.X <= b.Agents.Min.X && b.Gear.Max.X <= b.Buttons[0].Min.X) {
		t.Fatalf("bar out of order: %+v", b)
	}
	if win.side.at != image.Pt(gutterDp, barDp) || win.gridMin != image.Pt(gutterDp+sidebarW+termPadXDp, barDp+stripHeightDp+termPadYDp) {
		t.Fatalf("sidebar at %v, grid at %v", win.side.at, win.gridMin)
	}
}

func TestSettingsRowShowsAndCloses(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	b := openIn(t, win, "")
	markAgent(win, a.ID)
	markAgent(win, b.ID)
	win.mgr.SetActive(a.ID)
	var r input.Router
	sideFrame(t, win, &r)
	if !win.side.hits.settings.Empty() {
		t.Fatal("a Settings row with settings closed")
	}
	win.openSettings()
	sideFrame(t, win, &r)
	if win.side.hits.settings.Empty() {
		t.Fatal("no Settings row with settings open")
	}
	sideClick(win, &r, rowHit(t, win, b.ID).rect, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	if !win.set.open || !win.set.shown || win.mgr.Active().ID != a.ID {
		t.Fatalf("row click over settings: open %v shown %v active %d", win.set.open, win.set.shown, win.mgr.Active().ID)
	}
	win.hideSettings()
	sideFrame(t, win, &r)
	sideClick(win, &r, win.side.hits.settings, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	if !win.set.shown {
		t.Fatal("clicking the Settings row did not show settings")
	}
	win.hideSettings()
	sideFrame(t, win, &r)
	sideClick(win, &r, win.side.hits.settingsClose, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	sideFrame(t, win, &r)
	if win.set.open || !win.side.hits.settings.Empty() {
		t.Fatalf("the Settings row's ×: open %v row %v", win.set.open, win.side.hits.settings)
	}
}

func TestPlusOpensASessionAndMemberClickShowsIt(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	m := openMember(t, win, "api")
	win.mgr.SetActive(a.ID)
	var r input.Router
	sideFrame(t, win, &r)
	if len(win.side.hits.members) != 1 {
		t.Fatalf("%d member hits, want 1", len(win.side.hits.members))
	}
	sideClick(win, &r, win.side.hits.members[0].rect, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	if win.mgr.Active().ID != a.ID || win.memberDeck(m.ID) != a.ID {
		t.Fatalf("member click: active %d, docked in %d; want it docked in %d", win.mgr.Active().ID, win.memberDeck(m.ID), a.ID)
	}
	n := len(win.mgr.Tabs())
	clickAt(t, win, &r, stripPoint(win, win.strip.lay.Plus)) // the strip's +
	sideFrame(t, win, &r)
	if len(win.mgr.Tabs()) != n+1 {
		t.Fatalf("+ left %d tabs, want %d", len(win.mgr.Tabs()), n+1)
	}
	// A run header folds its members away.
	sideFrame(t, win, &r)
	if len(win.side.hits.runs) != 1 {
		t.Fatalf("%d run headers, want 1", len(win.side.hits.runs))
	}
	sideClick(win, &r, win.side.hits.runs[0].rect, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	sideFrame(t, win, &r)
	if !win.side.st.runFolded[1] || len(win.side.hits.members) != 0 {
		t.Fatalf("run header click: folded %v, %d members", win.side.st.runFolded, len(win.side.hits.members))
	}
}

func TestWheelScrollsTheList(t *testing.T) {
	win, _ := sideWindow(t, true)
	for i := range 30 {
		openIn(t, win, osPath("/code/r"+strconv.Itoa(i)+"/x"))
	}
	var r input.Router
	sideFrame(t, win, &r)
	at := sidePt(win, centre(win.side.hits.list))
	r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 120)})
	sideFrame(t, win, &r)
	if win.side.st.scroll != 120 {
		t.Fatalf("scroll %d after one wheel notch, want 120", win.side.st.scroll)
	}
	r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 1<<16)})
	sideFrame(t, win, &r)
	if win.side.st.scroll != win.side.hits.scrollMax {
		t.Fatalf("scroll %d past the end, want clamped to %d", win.side.st.scroll, win.side.hits.scrollMax)
	}
}

// An alert shows on the session's sidebar row and on a member's line.
func TestAlertMarksShowInTheSidebar(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	m := openMember(t, win, "api")
	win.alerts.marks = map[tabs.TabID]mark{a.ID: markNeeds, m.ID: markDone}
	sm := buildSide(win.sideIn())
	if len(sm.Loose) != 1 || sm.Loose[0].Mark != markNeeds {
		t.Fatalf("rows %+v, want a marked needs", sm.Loose)
	}
	runs := win.sideRuns()
	if len(runs) != 1 || runs[0].Members[0].Mark != markDone {
		t.Fatalf("runs %+v, want api marked done", runs)
	}
}

// Runes no font has are dropped before the title is shortened, so they never eat the budget.
func TestSidebarTitleDropsUnusableRunesFirst(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	s := a.Session
	s.Lock()
	vt.NewParser(s.Applier()).Feed([]byte("\x1b]0;" + strings.Repeat("\u200B", 40) + "short\x07"))
	s.Unlock()
	sm := buildSide(win.sideIn())
	if len(sm.Loose) != 1 || sm.Loose[0].Title != "short" {
		t.Fatalf("rows %+v, want the title short", sm.Loose)
	}
}

func TestMemberColorFollowsTheTheme(t *testing.T) {
	win, _ := sideWindow(t, true)
	win.applyTheme(mustTheme(t, "sumi"))
	if got := win.ui.memberColor("magenta"); got != win.pal.ANSI[5] {
		t.Fatalf("magenta member %v, want the theme's ANSI 5 %v", got, win.pal.ANSI[5])
	}
}

func TestShortFolderKeepsTheLastTwoParts(t *testing.T) {
	if got := shortFolder(filepath.Join(`C:\Users\john\Desktop`, "samurai_cart_v3", "backend")); got != filepath.Join("samurai_cart_v3", "backend") {
		t.Fatalf("short folder %q", got)
	}
	if got := shortFolder(""); got != "" {
		t.Fatalf("empty folder became %q", got)
	}
}

func memberHit(t *testing.T, win *window, id tabs.TabID) sideRowHit {
	t.Helper()
	for _, h := range win.side.hits.members {
		if h.id == id {
			return h
		}
	}
	t.Fatalf("no member line for tab %d in %+v", id, win.side.hits.members)
	return sideRowHit{}
}

func TestHoveredMemberShowsAnXAndMiddleClickCloses(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	m := openMember(t, win, "api")
	n := openMember(t, win, "web")
	win.runs[1].cancel = func() {} // closing members can settle or end the run
	win.mgr.SetActive(a.ID)
	var r input.Router
	sideFrame(t, win, &r)
	if !memberHit(t, win, m.ID).close.Empty() {
		t.Fatal("a member line shows a × without hover")
	}
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: sidePt(win, centre(memberHit(t, win, m.ID).rect))})
	sideFrame(t, win, &r)
	sideFrame(t, win, &r) // draws the × the hover asked for
	if win.side.st.hover != m.ID {
		t.Fatalf("hover %d over the member line, want %d", win.side.st.hover, m.ID)
	}
	x := memberHit(t, win, m.ID).close
	if x.Empty() {
		t.Fatal("a hovered member line shows no ×")
	}
	sideClick(win, &r, x, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	if win.mgr.Has(m.ID) || win.mgr.Active().ID != a.ID {
		t.Fatalf("× on a member: open %v, active %d, want closed and a (%d) shown", win.mgr.Has(m.ID), win.mgr.Active().ID, a.ID)
	}
	sideFrame(t, win, &r)
	sideClick(win, &r, memberHit(t, win, n.ID).rect, pointer.ButtonTertiary)
	sideFrame(t, win, &r)
	if win.mgr.Has(n.ID) {
		t.Fatal("a middle click on a member line did not close it")
	}
}

func TestMemberMarksShowOnTheirLinesAndAFoldedHeader(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, "")
	m := openMember(t, win, "api")
	n := openMember(t, win, "web")
	win.mgr.SetActive(a.ID)
	win.alerts.marks = map[tabs.TabID]mark{m.ID: markDone, n.ID: markNeeds}
	if got := win.sideRuns()[0].Mark; got != markNeeds {
		t.Fatalf("run mark %v, want needs over done", got)
	}
	var r input.Router
	sideFrame(t, win, &r)
	if got := memberHit(t, win, m.ID).mark; got != markDone {
		t.Fatalf("api line drew mark %v, want done", got)
	}
	if got := memberHit(t, win, n.ID).mark; got != markNeeds {
		t.Fatalf("web line drew mark %v, want needs", got)
	}
	if got := win.side.hits.runs[0].mark; got != markNone {
		t.Fatalf("an open run header drew mark %v; its lines show the marks", got)
	}
	sideClick(win, &r, win.side.hits.runs[0].rect, pointer.ButtonPrimary)
	sideFrame(t, win, &r)
	sideFrame(t, win, &r)
	if len(win.side.hits.runs) != 1 || win.side.hits.runs[0].mark != markNeeds {
		t.Fatalf("folded run header hits %+v, want it marked needs", win.side.hits.runs)
	}
}

func TestToggleInANarrowWindowCyclesTheSetting(t *testing.T) {
	for _, custom := range []bool{true, false} {
		win, _ := sideWindow(t, custom)
		openIn(t, win, "")
		win.cfgPath = filepath.Join(t.TempDir(), "config.toml")
		var r input.Router
		sizedFrame(t, win, &r, 500, 600)
		win.route(layout.Context{}, []event.Event{key.Event{Name: "B", Modifiers: key.ModCtrl | key.ModShift, State: key.Press}}, 8, 16)
		sizedFrame(t, win, &r, 500, 600)
		if win.savedSideMode() != sideRail || win.side.mode != sideRail {
			t.Fatalf("custom %v: Ctrl+Shift+B in a narrow window saved %v, shows %v", custom, win.savedSideMode(), win.side.mode)
		}
		click(win, win.bar.Toggle)
		sizedFrame(t, win, &r, 500, 600)
		if win.savedSideMode() != sideHidden || !win.side.hidden {
			t.Fatalf("custom %v: the toggle in a narrow window saved %v, hidden %v", custom, win.savedSideMode(), win.side.hidden)
		}
		if b, err := os.ReadFile(win.cfgPath); err != nil || !strings.Contains(string(b), `sidebar_mode = "hidden"`) {
			t.Fatalf("custom %v: config file %q (%v)", custom, b, err)
		}
		sizedFrame(t, win, &r, 1000, 600)
		if !win.side.hidden {
			t.Fatalf("custom %v: widening showed a sidebar saved hidden", custom)
		}
	}
}

// A Stop or Notification alert re-reads a background session's branch and repo.
func TestAlertRereadsABackgroundBranch(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, osPath("/code/X/a"))
	b := openIn(t, win, osPath("/code/X/b"))
	win.mgr.SetActive(a.ID)
	branch := "one"
	win.branchFn = func(string) string { return branch }
	var r input.Router
	sideFrame(t, win, &r)
	branch = "two"
	for _, k := range []notify.Kind{notify.KindDone, notify.KindNeeds} {
		deliverNow(win, notify.Msg{Tab: int(b.ID), Kind: k}, time.Unix(1000, 0))
		groups := buildSide(win.sideIn()).Groups
		if len(groups) != 1 {
			t.Fatalf("after a %s alert: %d groups, want a and b in one", k, len(groups))
		}
		var got string
		for _, row := range groups[0].Rows {
			if row.ID == b.ID {
				got = row.Branch
			}
		}
		if got != branch {
			t.Fatalf("after a %s alert b's row reads branch %q, want %q", k, got, branch)
		}
		branch = "three"
	}
}

func TestSideTabChangesGroupOnNewReport(t *testing.T) {
	win, _ := sideWindow(t, true)
	a := openIn(t, win, osPath("/code/X/a"))
	openIn(t, win, osPath("/code/X/b"))
	if g := buildSide(win.sideIn()).Groups; len(g) != 1 || g[0].Key != "key-X" || len(g[0].Rows) != 2 {
		t.Fatalf("groups %+v, want both in X", g)
	}
	report(t, a, osPath("/code/Y/a"))
	g := buildSide(win.sideIn()).Groups
	byKey := map[string][]sideRow{}
	for _, x := range g {
		byKey[x.Key] = x.Rows
	}
	if len(g) != 2 || len(byKey["key-Y"]) != 1 || byKey["key-Y"][0].ID != a.ID || len(byKey["key-X"]) != 1 {
		t.Fatalf("groups %+v, want a moved to Y", g)
	}
}

// needsWindow opens n sessions and marks the ones at needs as waiting on the owner.
func needsWindow(t *testing.T, n int, needs ...int) (*window, []tabs.TabID) {
	t.Helper()
	win, _ := sideWindow(t, true)
	var ids []tabs.TabID
	for range n {
		ids = append(ids, openIn(t, win, "").ID)
	}
	win.alerts.marks = map[tabs.TabID]mark{}
	for _, i := range needs {
		win.alerts.marks[ids[i]] = markNeeds
	}
	win.mgr.SetActive(ids[0])
	return win, ids
}

func TestNextWaitingCycles(t *testing.T) {
	win, ids := needsWindow(t, 4, 1, 3)
	for i, want := range []tabs.TabID{ids[1], ids[3], ids[1]} {
		win.nextWaiting()
		if got := win.mgr.Active().ID; got != want {
			t.Fatalf("press %d showed %d, want %d", i+1, got, want)
		}
	}
}

func TestNextWaitingNoneShowsNotice(t *testing.T) {
	win, ids := needsWindow(t, 3)
	win.mgr.SetActive(ids[1])
	win.nextWaiting()
	if win.notice != "Nothing is waiting on you." || !win.noticeUntil.After(time.Now()) {
		t.Fatalf("notice %q until %v", win.notice, win.noticeUntil)
	}
	if got := win.mgr.Active().ID; got != ids[1] {
		t.Fatalf("shown tab changed to %d", got)
	}
}

// The search field opens the palette on macOS too, with or without the sidebar.
func TestMacTitleSearchOpensPalette(t *testing.T) {
	win, _ := sideWindow(t, false)
	openIn(t, win, "")
	var r input.Router
	sideFrame(t, win, &r)
	if !win.bar.Search.Empty() {
		t.Fatalf("full sidebar: the bar keeps a search field %v", win.bar.Search)
	}
	for _, m := range []sideMode{sideRail, sideHidden} {
		win.setSideMode(m)
		sideFrame(t, win, &r)
		click(win, win.bar.Search)
		if !win.palette.open {
			t.Fatalf("mode %v: the search field did not open the palette", m)
		}
		win.closePalette()
	}
}

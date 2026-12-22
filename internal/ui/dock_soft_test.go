package ui

import (
	"image"
	"image/color"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Soft redesign, docked panel.

func softDock(t *testing.T, key, state string) (*window, *input.Router, *tabs.Tab) {
	t.Helper()
	win, _, r, a, _, _, _ := memberWindow(t)
	th, ok := theme.ByKey(key)
	if !ok {
		t.Fatal("no theme", key)
	}
	win.applyTheme(th)
	k := dockScene(t, win, int(a.ID), state)
	win.openDock(a.ID, k)
	twoFrames(t, win, r)
	return win, r, a
}

var softSize = image.Pt(1000, 648)

// A gutter parts the panel from the terminal; no line does.
func TestSoftDockSitsUnderAGutter(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r, _ := softDock(t, key, "running")
		img := shot(t, win, r, softSize)
		h, s := win.dock.hits, win.ui.surf
		x := h.panel.Min.X + 80 // clear of the corners and the grip
		for name, c := range map[string]struct {
			p    image.Point
			want color.NRGBA
		}{
			"gutter top":            {image.Pt(x, h.panel.Min.Y), s.Shell},
			"gutter middle":         {image.Pt(x, h.panel.Min.Y+3), s.Shell},
			"panel under gutter":    {image.Pt(x, h.handle.Max.Y), s.Sheet},
			"terminal's corner":     {image.Pt(h.panel.Min.X+1, h.panel.Min.Y-1), s.Shell},
			"panel's corner":        {image.Pt(h.panel.Max.X-2, h.handle.Max.Y), s.Shell},
			"no line under the row": {image.Pt(h.panel.Max.X-200, h.row.Max.Y-1), s.Sheet},
		} {
			if !nearColor(img, c.p, c.want) {
				t.Errorf("%s %s: %v is %v, want %v", key, name, c.p, img.RGBAAt(c.p.X, c.p.Y), c.want)
			}
		}
		if h.handle.Dy() != dockHandleDp || h.handle.Dx() != h.panel.Dx() {
			t.Errorf("%s: grab area %v changed", key, h.handle)
		}
	}
}

// Tabs are the strip's filled tabs: no accent line, a drawn close.
func TestSoftDockTabsAreFills(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r, a := softDock(t, key, "running")
		win.onNotify(notify.Msg{Tab: int(a.ID), Session: "s", Kind: notify.KindAgentStart, AgentID: "y", AgentType: "Plan"})
		k := win.dockOf(a.ID).agent
		k.ID = "y"
		win.openDock(a.ID, k)
		twoFrames(t, win, r)
		other := win.dock.hits.tabs[0].rect
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(centre(other))})
		sizedFrame(t, win, r, softSize.X, softSize.Y)
		img := shot(t, win, r, softSize)
		on, off, s := win.dock.hits.tabs[1].rect, win.dock.hits.tabs[0].rect, win.ui.surf
		for name, c := range map[string]struct {
			p    image.Point
			want color.NRGBA
		}{
			"active":           {image.Pt(on.Min.X+4, on.Min.Y+13), s.Lift},
			"active top":       {image.Pt(on.Min.X+30, on.Min.Y+1), s.Lift},
			"active corner":    {image.Pt(on.Min.X+1, on.Min.Y+1), s.Sheet},
			"hovered":          {image.Pt(off.Min.X+4, off.Min.Y+13), s.Hover},
			"gap between tabs": {image.Pt(off.Max.X+2, on.Min.Y+13), s.Sheet},
		} {
			if !nearColor(img, c.p, c.want) {
				t.Errorf("%s %s: %v is %v, want %v", key, name, c.p, img.RGBAAt(c.p.X, c.p.Y), c.want)
			}
		}
		if got := on.Min.X - off.Max.X; got != 4 {
			t.Errorf("%s: tab gap %d, want 4", key, got)
		}
		if slices.Contains(win.dock.texts, "×") {
			t.Errorf("%s: the close cross is still text", key)
		}
	}
}

// The segmented controls are a shell track with a filled selected cell.
func TestSoftDockSegmentedControls(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r, _ := softDock(t, key, "running")
		img := shot(t, win, r, softSize)
		h, s := win.dock.hits, win.ui.surf
		for name, c := range map[string]struct{ on, off image.Rectangle }{
			"view": {h.actTab, h.repTab}, "mode": {h.modeRead, h.modeEvery},
		} {
			if c.on.Empty() {
				t.Fatalf("%s: no %s control", key, name)
			}
			for what, w := range map[string]struct {
				p    image.Point
				want color.NRGBA
			}{
				"selected":      {image.Pt(c.on.Min.X+3, c.on.Min.Y+c.on.Dy()/2), s.Side},
				"track":         {image.Pt(c.off.Min.X+3, c.off.Min.Y+c.off.Dy()/2), s.Shell},
				"track padding": {image.Pt(c.on.Min.X+c.on.Dx()/2, c.on.Min.Y-1), s.Shell},
				"track corner":  {c.on.Min.Sub(image.Pt(1, 1)), s.Sheet},
			} {
				if !nearColor(img, w.p, w.want) {
					t.Errorf("%s %s %s: %v is %v, want %v", key, name, what, w.p, img.RGBAAt(w.p.X, w.p.Y), w.want)
				}
			}
		}
	}
}

// symbols are characters the panel may not use as icons.
const symbols = "⌄⌃›‹▸▾▴⏸✓✕×⑂→←↑↓"

func noSymbols(t *testing.T, texts []string) {
	t.Helper()
	for _, s := range texts {
		if strings.ContainsAny(s, symbols) {
			t.Errorf("drew a symbol: %q", s)
		}
	}
}

func TestSoftDockDrawsNoSymbols(t *testing.T) {
	for _, state := range []string{"running", "waiting", "report"} {
		win, r, a := softDock(t, "midnight", state)
		s := win.dockOf(a.ID)
		for _, open := range []bool{false, true} {
			for _, every := range []bool{false, true} {
				win.actEvery, s.tab, s.promptOpen = every, dockActivity, open
				for _, it := range s.readable(win.subs.Get(s.agent)) {
					if it.hasDetail() {
						if s.open == nil {
							s.open = map[string]bool{}
						}
						s.open[it.id] = open
					}
				}
				twoFrames(t, win, r)
				noSymbols(t, win.dock.texts)
				all := strings.Join(win.dock.texts, "|")
				if !strings.Contains(all, "|Activity|") || strings.Contains(all, "ACTIVITY") || !strings.Contains(all, "Hide") {
					t.Errorf("%s: headings in %q", state, all)
				}
				if !strings.Contains(all, "Prompt") {
					t.Errorf("%s: no prompt row in %q", state, all)
				}
			}
		}
	}
}

// The report's code blocks are cards rounded to 10.
func TestSoftDockCodeBlocksAreRounded(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, _, r, a, _, _, _ := memberWindow(t)
		th, _ := theme.ByKey(key)
		win.applyTheme(th)
		k := dockScene(t, win, int(a.ID), "running")
		win.onNotify(notify.Msg{Tab: int(a.ID), Session: "s", Kind: notify.KindAgentStop, AgentID: "x", Report: "```\nfunc split() {}\n```\n"})
		win.openDock(a.ID, k)
		win.dockOf(a.ID).tab = dockReport
		twoFrames(t, win, r)
		s := win.dockOf(a.ID)
		var box image.Rectangle
		for _, b := range s.cache.report.lay.boxes {
			if b.kind == boxCode {
				box = b.r
			}
		}
		if box.Empty() {
			t.Fatal("no code block")
		}
		img := shot(t, win, r, softSize)
		h := win.dock.hits
		at := image.Pt(h.body.Min.X+dockPadDp, h.body.Min.Y+6).Add(box.Min)
		if p := at.Add(image.Pt(2, 2)); !nearColor(img, p, win.pal.BG) {
			t.Errorf("%s: corner %v is %v, want the sheet", key, p, img.RGBAAt(p.X, p.Y))
		}
		if p := at.Add(image.Pt(12, 2)); nearColor(img, p, win.pal.BG) {
			t.Errorf("%s: no card at %v", key, p)
		}
	}
}

// The keyboard's pane is ringed in the accent, following its card's corners,
// in every theme, and clear of the terminal's cells.
func TestSoftDockFocusOutline(t *testing.T) {
	for _, th := range theme.All() {
		for _, member := range []bool{true, false} {
			win, r, a := softDock(t, th.Key, "running")
			m := openMember(t, win, "api")
			win.mgr.SetActive(a.ID)
			twoFrames(t, win, r)
			win.dockMember(m.ID, false)
			win.dockFocusMember(member)
			sizedFrame(t, win, r, softSize.X, softSize.Y)
			sizedFrame(t, win, r, softSize.X, softSize.Y)
			img := shot(t, win, r, softSize)
			f, sheet, ring := win.dock.focusCard, win.ui.surf.Sheet, win.ui.inks.focus
			if f.Empty() || win.dockMemberKeys() != member {
				t.Fatalf("%s %v: outline %v, keys %v", th.Key, member, f, win.dockMemberKeys())
			}
			if got := contrast(ring, sheet); got < 3 {
				t.Errorf("%s: outline %.2f:1 on the sheet", th.Key, got)
			}
			mid := f.Min.Y + f.Dy()/2
			for name, p := range map[string]image.Point{
				"left":   {f.Min.X, mid},
				"right":  {f.Max.X - 1, mid},
				"top":    {f.Min.X + f.Dx()/4, f.Min.Y},
				"bottom": {f.Min.X + f.Dx()/4, f.Max.Y - 1},
			} {
				if !pxNear(img, p, ring, 24) {
					t.Errorf("%s %v: no outline at the %s %v: %v, want %v", th.Key, member, name, p, img.RGBAAt(p.X, p.Y), ring)
				}
			}
			for _, p := range []image.Point{f.Min.Add(image.Pt(1, 1)), {f.Max.X - 2, f.Max.Y - 2}} {
				if pxNear(img, p, ring, 24) {
					t.Errorf("%s %v: square corner at %v", th.Key, member, p)
				}
			}
			grid := win.gridRect
			if member {
				grid = dockMemberGrid(win.dock.lastRect, pageContext(1, 1).Dp, pageContext(1, 1).Dp(8))
			}
			if !grid.In(f.Inset(2)) {
				t.Errorf("%s %v: the outline %v reaches the cells %v", th.Key, member, f, grid)
			}
		}
	}
}

// Changed lines in an open edit are one rounded block.
func TestSoftDockDiffBlockIsRounded(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r, a := softDock(t, key, "running")
		s := win.dockOf(a.ID)
		path := subagents.TranscriptPath(win.subs.Get(s.agent).Transcript, "x")
		writeLine(t, path, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"e1","name":"Edit","input":{"file_path":"a.go","old_string":"a\nb\nz","new_string":"a\nc\nz"}}]}}`)
		s.trAt = time.Time{}
		twoFrames(t, win, r)
		items := s.readable(win.subs.Get(s.agent))
		s.open = map[string]bool{}
		for _, it := range items {
			s.open[it.id] = true
		}
		s.follow, s.scroll = false, 0
		twoFrames(t, win, r)
		img := shot(t, win, r, image.Pt(1000, 900))
		var row image.Rectangle
		for _, x := range win.dock.hits.steps {
			row = x.rect
		}
		if row.Empty() {
			t.Fatalf("%s: no edit step in %v", key, win.dock.texts)
		}
		ink := s.inkFor(win.ui, win.pal.BG)
		// Under the row: a context line, then the removed and added lines.
		top := image.Pt(row.Min.X+diffIndentDp, row.Max.Y+2+readLineDp)
		for name, c := range map[string]struct {
			p    image.Point
			want color.NRGBA
		}{
			"first corner": {top.Add(image.Pt(1, 1)), win.pal.BG},
			"removed row":  {top.Add(image.Pt(1, 9)), ink.delBG},
			"between rows": {top.Add(image.Pt(1, readLineDp)), ink.addBG},
			"last corner":  {top.Add(image.Pt(1, 2*readLineDp-2)), win.pal.BG},
		} {
			if !nearColor(img, c.p, c.want) {
				t.Errorf("%s %s: %v is %v, want %v", key, name, c.p, img.RGBAAt(c.p.X, c.p.Y), c.want)
			}
		}
	}
}

func writeLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

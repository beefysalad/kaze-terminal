package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// barCtx is a title bar context at 1 px per dp and the bar's real height.
func barWindow(t *testing.T, mac bool, w int) *window {
	t.Helper()
	win, _ := sideWindow(t, !mac)
	tab := openIn(t, win, osPath("/code/todo-api/token-expiry"))
	win.mgr.SetActive(tab.ID)
	win.side.w = sidebarW
	win.drawBar(barContext(w), barDp)
	return win
}

func TestCrumbStartsAtTheSheetEdgeWithAFullSidebar(t *testing.T) {
	win := barWindow(t, false, 1400)
	if got, want := win.bar.Crumb.Min.X, gutterDp+sidebarW; got != want {
		t.Fatalf("crumb starts at %d, the sheet at %d", got, want)
	}
}

func TestTitleBarControlSizes(t *testing.T) {
	win := barWindow(t, false, 1400)
	win.side.mode = sideRail
	win.side.w = railW
	win.drawBar(barContext(1400), barDp)
	b := win.bar
	for name, r := range map[string]image.Rectangle{"toggle": b.Toggle, "agents": b.Agents, "gear": b.Gear} {
		if r.Size() != image.Pt(32, 32) || r.Min.Y != 8 {
			t.Errorf("%s %v, want 32x32 at y 8", name, r)
		}
	}
	if b.Search.Dy() != 32 || b.Search.Dx() != 380 || b.Search.Max.X != b.Agents.Min.X-10 {
		t.Errorf("search %v, want 380x32 ending 10 before agents %v", b.Search, b.Agents)
	}
	if b.Toggle.Min.X != 18 {
		t.Errorf("toggle %v, want 18 in from the left: the name gives way over a rail", b.Toggle)
	}
}

// In a narrow window a part that does not fit is dropped whole or shortened
// with an ellipsis; nothing is cut off by the crumb's edge.
func TestCrumbNeverCutsAPartOff(t *testing.T) {
	for _, mac := range []bool{false, true} {
		for _, state := range []string{"running", "needs", "done"} {
			win, _ := sideWindow(t, !mac)
			tab := openIn(t, win, osPath("/code/todo-api/token-expiry"))
			win.mgr.SetActive(tab.ID)
			switch state {
			case "running":
				win.agents = map[tabs.TabID]agentState{tab.ID: {agent: "claude", running: true, shellAt: shellSeq(tab)}}
			case "needs":
				win.alerts.marks = map[tabs.TabID]mark{tab.ID: markNeeds}
			case "done":
				win.alerts.marks = map[tabs.TabID]mark{tab.ID: markDone}
			}
			win.side.mode, win.side.w = sideRail, railW
			var pillW int
			win.drawBar(barContext(1400), barDp)
			if pillW = win.crumbGeom.Pill.Dx(); pillW == 0 {
				t.Fatalf("%s: no pill in a wide window", state)
			}
			for w := 240; w <= 900; w += 3 {
				win.drawBar(barContext(w), barDp)
				c, g := win.bar.Crumb, win.crumbGeom
				for name, r := range map[string]image.Rectangle{"dot": g.Dot, "title": g.Title, "cmd": g.Cmd, "pill": g.Pill} {
					if !r.Empty() && (r.Min.X < c.Min.X || r.Max.X > c.Max.X) {
						t.Fatalf("mac=%v %s %dpx: %s %v is cut by the crumb %v", mac, state, w, name, r, c)
					}
				}
				if !g.Pill.Empty() && g.Pill.Dx() != pillW {
					t.Fatalf("%dpx: pill %v is not whole", w, g.Pill)
				}
			}
		}
	}
}

func TestSearchFieldIsFilledWithNoOutline(t *testing.T) {
	win := barWindow(t, false, 1400)
	win.side.mode, win.side.w = sideRail, railW
	g := barContext(1400)
	g.Constraints.Max.Y, g.Constraints.Min.Y = barDp, barDp
	win.drawBar(g, barDp)
	s := win.bar.Search
	img := renderImage(t, g.Ops, image.Pt(1400, barDp))
	for _, p := range []image.Point{{s.Min.X, s.Min.Y + s.Dy()/2}, {s.Min.X + s.Dx()/2, s.Min.Y}} {
		if got := img.RGBAAt(p.X, p.Y); !nearRGBA(got, win.ui.surf.Sheet) {
			t.Fatalf("search edge at %v is %v, want the sheet %v", p, got, win.ui.surf.Sheet)
		}
	}
}

func nearRGBA(a color.RGBA, b color.NRGBA) bool {
	return nearSurface(color.NRGBA{a.R, a.G, a.B, a.A}, b)
}

// Every ink either bar or its popovers draws text in, on what it sits on.
func TestBarInksReadInEveryTheme(t *testing.T) {
	c := newChrome()
	for _, th := range theme.All() {
		c.setTheme(th)
		k, s := c.bars, c.surf
		check := func(name string, fg color.NRGBA, bgs ...color.NRGBA) {
			for _, bg := range bgs {
				if r := contrast(fg, bg); r < 4.5 {
					t.Errorf("%s: %s is %.2f:1 on %v", th.Key, name, r, bg)
				}
			}
		}
		for name, fg := range map[string]color.NRGBA{"muted": k.muted, "title": k.title, "value": k.value, "folder": k.folder,
			"branch": k.branch, "done": k.done, "high": k.high, "needs": k.needs, "go": k.goInk} {
			check(name, fg, s.Shell, s.Hover)
		}
		for name, p := range map[string]pillInk{"run": k.run, "needs": k.wait, "done": k.ok} {
			check(name+" pill", p.text, p.fill)
		}
		check("field", k.field, s.Sheet, s.Hover)
		check("cap", k.capText, k.raised)
		check("badge", k.badge, th.UI.Accent)
		check("badge needs", k.badgeNeeds, th.UI.Needs)
		for name, fg := range map[string]color.NRGBA{"pop": k.popFG, "popMuted": k.popMuted, "popNeeds": k.popNeeds, "popHigh": k.popHigh} {
			check(name, fg, th.UI.ToastBG)
		}
		check("stop", k.capText, k.raised)
	}
}

func TestStatusSpacingPerMockup(t *testing.T) {
	d := statusDimsFor(pageContext(1600, 600))
	if d.Pad+d.ItemPad != 20 || 2*d.ItemPad != 18 {
		t.Fatalf("pad %d item pad %d: want 20 from the edge and 18 between groups", d.Pad, d.ItemPad)
	}
	l := layoutStatusBar(busyModel(), 1800, seven, d)
	order := []statusGroup{grpUpdate, grpAgents, grpServers, grpMem, grpUsage, grpTabs}
	for i := 1; i < len(order); i++ {
		if a, b := l.Groups[order[i-1]], l.Groups[order[i]]; a.Max.X != b.Min.X {
			t.Errorf("groups %v and %v are not evenly spaced", a, b)
		}
	}
	if got := l.Groups[grpTabs].Max.X; got != 1800-d.Pad {
		t.Errorf("last group ends at %d", got)
	}
}

func TestStatusHoverAndMeterUseTheSurfaces(t *testing.T) {
	win := busyWindow(t)
	r := win.statusRect(grpUsage)
	win.stat.hover = grpUsage
	g := pageContext(1600, 600)
	win.drawStatus(g, 600-statusDp, t0)
	img := renderImage(t, g.Ops, image.Pt(1600, 600))
	if got := img.RGBAAt(r.Min.X+4, win.stat.y+statusDp/2); !nearRGBA(got, win.ui.surf.Hover) {
		t.Fatalf("hover fill %v, want %v", got, win.ui.surf.Hover)
	}
	g = pageContext(100, 40)
	win.ui.meter(g, 10, 20, 38, 0, win.ui.th.Accent)
	img = renderImage(t, g.Ops, image.Pt(100, 40))
	if got := img.RGBAAt(30, 20); !nearRGBA(got, win.ui.surf.Side) {
		t.Fatalf("meter track %v, want %v", got, win.ui.surf.Side)
	}
}

// The status bar's popovers keep clear of the window's and sheet's edges.
func TestStatusPopoversStayInsideTheSheet(t *testing.T) {
	win := busyWindow(t)
	const w, h, edge = 520, 700, gutterDp + 8
	var in input.Router
	sizedFrame(t, win, &in, w, h)
	inside := func(name string, box image.Rectangle) {
		t.Helper()
		if box.Empty() || box.Min.X < edge || box.Max.X > w-edge || box.Max.Y != h-statusDp-8 {
			t.Errorf("%s popover %v in a %dx%d window", name, box, w, h)
		}
	}
	over := func(g statusGroup) {
		r := win.statusRect(g)
		win.statusPointer(pointer.Event{Kind: pointer.Move, Position: at(r.Min.Add(r.Size().Div(2)))})
		sizedFrame(t, win, &in, w, h)
	}
	over(grpUsage)
	inside("usage", win.stat.usageBox)
	over(grpMem)
	inside("resource", win.stat.card.box)
}

func TestMacLightsSitAtTheMockupsInset(t *testing.T) {
	f := &barLights{}
	b := kazeBridge(f, func(fn func()) { fn() }, func() {})
	b.viewEvent(7)
	if f.barH != 48 || f.left != 18 {
		t.Fatalf("attached with bar %v left %v, want 48 and 18", f.barH, f.left)
	}
	f.barH, f.left = 0, 0
	b.reapply()
	if f.barH != 48 || f.left != 18 {
		t.Fatalf("placed with bar %v left %v", f.barH, f.left)
	}
}

type barLights struct{ barH, left float64 }

func (l *barLights) attach(_ uintptr, _ uint64, barH, left float64) { l.barH, l.left = barH, left }
func (l *barLights) place(_ uintptr, _ uint64, barH, left float64)  { l.barH, l.left = barH, left }
func (l *barLights) detach(uintptr, uint64)                         {}

// The mockup's outline is a faint line. Gio blends alpha in linear light,
// which draws it far brighter, so it has to be an opaque shade.
func TestPopSurfaceOutlineIsFaint(t *testing.T) {
	c := newChrome()
	for _, th := range theme.All() {
		c.setTheme(th)
		g := pageContext(100, 100)
		c.popSurface(g, image.Rect(20, 20, 80, 80))
		img := renderImage(t, g.Ops, image.Pt(100, 100))
		want := mix(th.UI.ToastBG, th.UI.ToastFG, 0.08)
		if isLight(th.UI.ToastBG) {
			want = mix(th.UI.ToastBG, th.UI.ToastFG, 0.12)
		}
		got := img.RGBAAt(20, 50)
		near := func(a, b uint8) bool { return int(a)-int(b) <= 8 && int(b)-int(a) <= 8 }
		if !near(got.R, want.R) || !near(got.G, want.G) || !near(got.B, want.B) {
			t.Errorf("%s: outline %v, want about %v", th.Key, got, want)
		}
	}
}

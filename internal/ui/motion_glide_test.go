package ui

import (
	"image"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/bench"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

const ms = time.Millisecond

// twoTabs is a settled window with tabs a and b in one space, a shown.
func twoTabs(t *testing.T) (*motionRig, *tabPair) {
	t.Helper()
	m := motionWindow(t, "midnight")
	a := openIn(t, m.win, osPath("/code/alpha/a"))
	b := openIn(t, m.win, osPath("/code/alpha/b"))
	m.win.mgr.SetActive(a.ID)
	m.settle(t)
	return m, &tabPair{a.ID, b.ID}
}

func TestStripFillGlides(t *testing.T) {
	m, p := twoTabs(t)
	from, to := m.tabRect(t, p.a), m.tabRect(t, p.b)
	lift, sheet := m.win.ui.surf.Lift, m.win.ui.surf.Sheet
	// just inside each body's left edge, clear of logo and title
	in := func(r image.Rectangle) image.Point { return image.Pt(r.Min.X+4, r.Min.Y+r.Dy()/2) }
	m.win.selectTab(p.b)
	m.frame(t, time.Second)
	img := m.shot(t)
	if !pxNear(img, in(from), lift, 2) || !pxNear(img, in(to), sheet, 2) || !m.asks() {
		t.Fatalf("start: a %v b %v asks %v, want the fill still on a", img.RGBAAt(in(from).X, in(from).Y), img.RGBAAt(in(to).X, in(to).Y), m.asks())
	}
	m.frame(t, 40*ms)
	img = m.shot(t)
	mid := image.Pt((from.Max.X+to.Min.X)/2, in(from).Y) // the gap between the bodies
	if !pxNear(img, mid, lift, 2) || !m.asks() {
		t.Fatalf("middle: gap is %v asks %v, want the fill passing", img.RGBAAt(mid.X, mid.Y), m.asks())
	}
	m.frame(t, 200*ms)
	if m.asks() {
		t.Error("the glide is over at 240 ms but another frame is asked for")
	}
	img = m.shot(t)
	// The end is the picture without motion, to the pixel.
	m.win.opt.Config.Motion = "off"
	m.win.strip.keyOK, m.win.side.cache.drawValid = false, false
	m.frame(t, time.Second)
	if n, at := samePixels(img, m.shot(t)); n != 0 {
		t.Errorf("end differs from the still picture in %d pixels, first at %v", n, at)
	}
}

func TestMotionOffUnfocusedAndBenchAreInstant(t *testing.T) {
	for name, set := range map[string]func(*window){
		"off":       func(w *window) { w.opt.Config.Motion = "off" },
		"unfocused": func(w *window) { w.focused = false },
		"bench":     func(w *window) { w.bench = new(bench.Recorder) },
	} {
		m, p := twoTabs(t)
		set(m.win)
		m.settle(t)
		to := m.tabRect(t, p.b)
		m.win.selectTab(p.b)
		m.frame(t, time.Second)
		at := image.Pt(to.Min.X+4, to.Min.Y+to.Dy()/2)
		if img := m.shot(t); !pxNear(img, at, m.win.ui.surf.Lift, 2) {
			t.Errorf("%s: fill not on the new tab at once: %v", name, img.RGBAAt(at.X, at.Y))
		}
		if m.asks() {
			t.Errorf("%s: asks for another frame", name)
		}
	}
}

func TestMotionTurnedOffMidGlideSnaps(t *testing.T) {
	m, p := twoTabs(t)
	to := m.tabRect(t, p.b)
	m.win.selectTab(p.b)
	m.frame(t, time.Second)
	m.win.setFocused(false)
	m.frame(t, 10*ms)
	at := image.Pt(to.Min.X+4, to.Min.Y+to.Dy()/2)
	if img := m.shot(t); !pxNear(img, at, m.win.ui.surf.Lift, 2) || m.asks() {
		t.Errorf("unfocused mid glide: %v asks %v", img.RGBAAt(at.X, at.Y), m.asks())
	}
}

// sideScene is a settled window with two spaces, each with a Claude agent, the
// first one shown.
func sideScene(t *testing.T) (*motionRig, *tabPair) {
	t.Helper()
	m := motionWindow(t, "midnight")
	a := openIn(t, m.win, osPath("/code/alpha/a"))
	b := openIn(t, m.win, osPath("/code/beta/b"))
	setAgent(m.win, a.ID, agentState{claude: true})
	setAgent(m.win, b.ID, agentState{claude: true})
	m.win.mgr.SetActive(a.ID)
	m.settle(t)
	return m, &tabPair{a.ID, b.ID}
}

// sideRects are the selected fills in window pixels: the space's and the
// agent row's (the rail's tile).
func (m *motionRig) sideRects() (space, row image.Rectangle) {
	s := &m.win.side
	return s.spaceFill.at.Add(s.at), s.rowFill.at.Add(s.at)
}

// fillProbe is a point of a sidebar row's fill that no content covers.
func fillProbe(r image.Rectangle) image.Point { return image.Pt(r.Min.X+4, r.Min.Y+r.Dy()/2) }

func testSideGlide(t *testing.T, mode sideMode) {
	t.Helper()
	m, p := sideScene(t)
	if mode != sideFull {
		m.win.setSideMode(mode)
		m.settle(t)
	}
	space0, row0 := m.sideRects()
	if row0.Empty() || space0.Empty() != (mode == sideRail) {
		t.Fatalf("fills %v %v", space0, row0)
	}
	m.win.selectTab(p.b)
	m.frame(t, time.Second)
	space, row := m.sideRects()
	if space != space0 || row != row0 || !m.asks() {
		t.Fatalf("start: %v %v, want %v %v and a frame asked for (%v)", space, row, space0, row0, m.asks())
	}
	side := m.win.ui.surf.Side
	img := m.shot(t)
	if !pxNear(img, fillProbe(row0), side, 2) {
		t.Errorf("start: the old row is %v, want still filled", img.RGBAAt(fillProbe(row0).X, fillProbe(row0).Y))
	}
	m.frame(t, 40*ms)
	_, mid := m.sideRects()
	if mid.Min.Y <= row0.Min.Y || mid.Min.Y >= row0.Min.Y+200 || mid == row0 {
		t.Errorf("middle: row fill %v from %v", mid, row0)
	}
	img = m.shot(t)
	if !pxNear(img, fillProbe(mid), side, 2) {
		t.Errorf("middle: %v is %v, want the fill", fillProbe(mid), img.RGBAAt(fillProbe(mid).X, fillProbe(mid).Y))
	}
	m.frame(t, 200*ms)
	space1, row1 := m.sideRects()
	if m.asks() || row1 == row0 || mode == sideFull && space1 == space0 || row1 != m.win.side.rowFill.to.Add(m.win.side.at) {
		t.Errorf("end: %v %v asks %v", space1, row1, m.asks())
	}
	img = m.shot(t)
	m.win.opt.Config.Motion = "off"
	m.win.strip.keyOK, m.win.side.cache.drawValid = false, false
	m.frame(t, time.Second)
	if n, at := samePixels(img, m.shot(t)); n != 0 {
		t.Errorf("end differs from the still picture in %d pixels, first at %v", n, at)
	}
}

func TestSidebarFillsGlide(t *testing.T) { testSideGlide(t, sideFull) }
func TestRailFillGlides(t *testing.T)    { testSideGlide(t, sideRail) }

func TestClickDuringAGlideHitsTheNewLayout(t *testing.T) {
	m, p := sideScene(t)
	m.win.selectTab(p.b)
	m.frame(t, time.Second)
	// The row the fill is leaving from is clickable as itself at once.
	var a sideRowHit
	for _, r := range m.win.side.hits.rows {
		if r.id == p.a {
			a = r
		}
	}
	at := fillProbe(a.rect.Add(m.win.side.at))
	m.r.Queue(pressEv(at), releaseEv(at))
	m.frame(t, 10*ms)
	if got := m.win.mgr.Active().ID; got != p.a {
		t.Fatalf("click during the glide shows %d, want %d", got, p.a)
	}
}

// snapped fails unless every selection fill is on its target with nothing moving.
func (m *motionRig) snapped(t *testing.T, when string) {
	t.Helper()
	for name, g := range map[string]*glider{"strip": &m.win.strip.fill, "space": &m.win.side.spaceFill, "row": &m.win.side.rowFill} {
		if !g.at.Empty() && g.at != g.to {
			t.Errorf("%s: the %s fill is at %v, gliding to %v", when, name, g.at, g.to)
		}
	}
	if m.win.motion.running {
		t.Errorf("%s: something is still moving", when)
	}
}

// Whatever else moves a selected line, its fill goes with it at once: whether
// the change comes with the new selection or lands in the middle of a glide.
func TestFillsSnapWhenTheListMoves(t *testing.T) {
	cases := map[string]func(t *testing.T, m *motionRig, p *tabPair){
		"window resize":  func(t *testing.T, m *motionRig, p *tabPair) { m.size.X -= 60; m.size.Y -= 40 },
		"sidebar side":   func(t *testing.T, m *motionRig, p *tabPair) { m.win.setSideRight(true) },
		"sidebar mode":   func(t *testing.T, m *motionRig, p *tabPair) { m.win.setSideMode(sideRail) },
		"sidebar scroll": func(t *testing.T, m *motionRig, p *tabPair) { m.win.side.st.scroll += 20 },
		"filter typing":  func(t *testing.T, m *motionRig, p *tabPair) { m.win.side.ed.SetText("a") },
		"DPI change":     func(t *testing.T, m *motionRig, p *tabPair) { m.scale = 1.25 },
		"theme change":   func(t *testing.T, m *motionRig, p *tabPair) { th, _ := theme.ByKey("washi"); m.win.applyTheme(th) },
	}
	for name, change := range cases {
		for _, midway := range []bool{false, true} {
			m := motionWindow(t, "midnight")
			m.size.Y = 420
			openIn(t, m.win, osPath("/code/alpha/first"))
			var p tabPair
			for i, dir := range []string{"/code/alpha/a", "/code/beta/b", "/code/alpha/c", "/code/gamma/d", "/code/delta/e", "/code/eta/f"} {
				tab := openIn(t, m.win, osPath(dir))
				setAgent(m.win, tab.ID, agentState{claude: true})
				switch i {
				case 0:
					p.a = tab.ID
				case 1:
					p.b = tab.ID
				}
			}
			m.win.mgr.SetActive(p.a)
			m.settle(t)
			m.win.selectTab(p.b)
			if midway {
				m.frame(t, time.Second)
				m.frame(t, 40*ms)
				if !m.asks() {
					t.Fatalf("%s: no glide to interrupt", name)
				}
			}
			change(t, m, &p)
			m.frame(t, 10*ms)
			when := name
			if midway {
				when += " midway"
			}
			m.snapped(t, when)
		}
	}
}

func TestFillsSnapOnTheFirstFrame(t *testing.T) {
	m := motionWindow(t, "midnight")
	a := openIn(t, m.win, osPath("/code/alpha/a"))
	setAgent(m.win, a.ID, agentState{claude: true})
	m.frame(t, 0)
	m.snapped(t, "first frame")
	if m.win.strip.fill.at.Empty() || m.win.side.spaceFill.at.Empty() || m.win.side.rowFill.at.Empty() {
		t.Error("a fill is missing")
	}
}

// Coming back from no selection, or from one scrolled out of view, is no glide.
func TestFillsSnapAfterAnAbsentSelection(t *testing.T) {
	m, p := sideScene(t)
	m.win.openSettings() // no space or agent row is selected behind the sheet
	m.settle(t)
	if !m.win.side.spaceFill.at.Empty() || !m.win.side.rowFill.at.Empty() {
		t.Error("a fill shows behind settings")
	}
	m.win.selectTab(p.b)
	m.win.set.fade = fader{} // the sheet fading out is not what moves here
	m.frame(t, 10*ms)
	m.snapped(t, "back from settings")

	// Enough tabs to scroll the strip; the shown one is scrolled away.
	m = motionWindow(t, "midnight")
	var first, last tabs.TabID
	for i := range 10 {
		tab := openIn(t, m.win, osPath("/code/alpha/a"))
		if i == 0 {
			first = tab.ID
		}
		last = tab.ID
	}
	m.win.mgr.SetActive(first)
	m.settle(t)
	if !m.win.strip.lay.Scrolls() {
		t.Fatal("the strip does not scroll")
	}
	m.win.strip.scroll = m.win.strip.lay.MaxScroll
	m.win.strip.layOK = true
	m.win.strip.layKey.scroll = -1
	m.frame(t, 10*ms)
	if !m.win.strip.fill.at.Empty() {
		t.Fatalf("fill %v for a tab scrolled out of view", m.win.strip.fill.at)
	}
	m.win.mgr.SetActive(last)
	m.frame(t, 10*ms)
	m.snapped(t, "back into view")
}

// A strip laid out again because tabs opened or closed does not glide into
// place, though the same frame changes the selection.
func TestStripFillSnapsWhenTabsOpenOrClose(t *testing.T) {
	for name, change := range map[string]func(*testing.T, *motionRig, tabs.TabID){
		"opening": func(t *testing.T, m *motionRig, _ tabs.TabID) {
			tab := openIn(t, m.win, osPath("/code/alpha/d"))
			m.win.mgr.SetActive(tab.ID)
		},
		"closing": func(t *testing.T, m *motionRig, last tabs.TabID) { m.win.closeTab(last) },
	} {
		for _, midway := range []bool{false, true} {
			m := motionWindow(t, "midnight")
			a := openIn(t, m.win, osPath("/code/alpha/a"))
			b := openIn(t, m.win, osPath("/code/alpha/b"))
			c := openIn(t, m.win, osPath("/code/alpha/c"))
			m.win.mgr.SetActive(a.ID)
			m.settle(t)
			m.win.selectTab(b.ID)
			if midway {
				m.frame(t, time.Second)
				m.frame(t, 40*ms)
			}
			change(t, m, c.ID)
			m.frame(t, 10*ms)
			if g := m.win.strip.fill; g.at != g.to || g.at.Empty() || m.win.motion.running {
				t.Errorf("%s midway %v: fill %v, target %v, moving %v", name, midway, g.at, g.to, m.win.motion.running)
			}
		}
	}
}

// Once a glide is over, an unchanged sidebar and strip allocate nothing.
func TestUnchangedFramesAfterAGlideAllocateNothing(t *testing.T) {
	m, p := sideScene(t)
	m.win.selectTab(p.b)
	m.frame(t, time.Second)
	m.frame(t, time.Second)
	g := pageContext(m.size.X, m.size.Y)
	g.Now = m.now
	side := image.Rectangle{Min: m.win.side.at, Max: m.win.side.at.Add(image.Pt(248, 600))}
	strip := m.win.strip.rect
	draw := func() {
		g.Ops.Reset()
		m.win.drawSide(g, side)
		m.win.drawStrip(g, strip)
	}
	for range 10 {
		draw()
	}
	if n := testing.AllocsPerRun(100, draw); n != 0 {
		t.Fatalf("%v allocations per unchanged frame", n)
	}
}

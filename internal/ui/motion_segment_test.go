package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// paletteRig is a settled window with the palette open over two sessions.
func paletteRig(t *testing.T) *motionRig {
	t.Helper()
	m := motionWindow(t, "midnight")
	a := openIn(t, m.win, osPath("/code/alpha/a"))
	openIn(t, m.win, osPath("/code/beta/b"))
	openIn(t, m.win, osPath("/code/gamma/bb"))
	openIn(t, m.win, osPath("/code/delta/bbb"))
	m.win.mgr.SetActive(a.ID)
	m.settle(t)
	m.win.openPalette()
	m.settle(t)
	return m
}

func (m *motionRig) key(t *testing.T, name key.Name) {
	t.Helper()
	m.r.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
	m.frame(t, 10*ms)
}

func TestPaletteHighlightGlidesOnKeys(t *testing.T) {
	m := paletteRig(t)
	p := &m.win.palette
	from := p.rowFill.at
	if from.Empty() || len(p.hits.rows) < 3 || from != p.hits.rows[0].rect {
		t.Fatalf("highlight %v, rows %v", from, p.hits.rows)
	}
	m.key(t, key.NameDownArrow)
	to := p.hits.rows[1].rect
	m.frame(t, 30*ms)
	mid := p.rowFill.at
	if mid.Min.Y <= from.Min.Y || mid.Min.Y >= to.Min.Y || !m.asks() {
		t.Fatalf("middle %v, from %v to %v, asks %v", mid, from, to, m.asks())
	}
	sel := m.win.ui.palInk().sel
	gap := image.Pt(mid.Min.X+4, mid.Min.Y+mid.Dy()/2)
	if img := m.shot(t); !pxNear(img, gap, sel, 2) {
		t.Errorf("middle: %v is %v, want the highlight %v", gap, img.RGBAAt(gap.X, gap.Y), sel)
	}
	m.frame(t, time.Second)
	if p.rowFill.at != to || m.win.motion.running {
		t.Errorf("end %v, want %v; moving %v", p.rowFill.at, to, m.win.motion.running)
	}
}

func TestPaletteHighlightSnaps(t *testing.T) {
	cases := map[string]func(t *testing.T, m *motionRig){
		"typing changes the results": func(t *testing.T, m *motionRig) {
			m.win.palette.ed.SetText("b")
			m.win.palette.sel = ""
			m.frame(t, 10*ms)
		},
		"hover": func(t *testing.T, m *motionRig) {
			r := m.win.palette.hits.rows[2].rect
			m.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(r.Min.X+20), float32(r.Min.Y+5))})
			m.frame(t, 10*ms)
		},
		"wheel": func(t *testing.T, m *motionRig) {
			r := m.win.palette.hits.list
			m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(float32(r.Min.X+20), float32(r.Min.Y+5)), Scroll: f32.Pt(0, 15)})
			m.frame(t, 10*ms)
			m.frame(t, 10*ms)
		},
		"resize": func(t *testing.T, m *motionRig) { m.size.X -= 40; m.frame(t, 10*ms) },
	}
	for name, change := range cases {
		m := paletteRig(t)
		m.size.Y = 300
		m.settle(t)
		m.key(t, key.NameDownArrow)
		m.frame(t, 30*ms)
		if !m.asks() {
			t.Fatalf("%s: no glide to interrupt", name)
		}
		change(t, m)
		g := &m.win.palette.rowFill
		if !g.at.Empty() && g.at != g.to || m.win.motion.running {
			t.Errorf("%s: highlight %v gliding to %v", name, g.at, g.to)
		}
	}
}

func TestSegmentedControlsGlide(t *testing.T) {
	check := func(t *testing.T, name string, m *motionRig, g *glider, change func()) {
		t.Helper()
		from := g.at
		if from.Empty() {
			t.Fatalf("%s: no selected cell", name)
		}
		change()
		m.frame(t, time.Second)
		if g.at != from || !m.asks() {
			t.Fatalf("%s: start %v, want %v, asks %v", name, g.at, from, m.asks())
		}
		m.frame(t, 30*ms)
		mid := g.at
		if mid == from || mid == g.to {
			t.Fatalf("%s: middle %v between %v and %v", name, mid, from, g.to)
		}
		if img := m.shot(t); !pxNear(img, image.Pt(mid.Min.X+mid.Dx()/2, mid.Min.Y+2), m.win.ui.surf.Side, 2) {
			t.Errorf("%s: the cell is not painted on its way: %v at %v, want %v", name, img.RGBAAt(mid.Min.X+mid.Dx()/2, mid.Min.Y+2), mid, m.win.ui.surf.Side)
		}
		m.frame(t, time.Second)
		if g.at != g.to || m.win.motion.running {
			t.Errorf("%s: end %v, want %v, moving %v", name, g.at, g.to, m.win.motion.running)
		}
	}

	m := paletteRig(t)
	check(t, "palette scope", m, &m.win.palette.scopeFill, func() { m.win.togglePaletteScope() })

	m = motionWindow(t, "midnight")
	openIn(t, m.win, "")
	m.size = image.Pt(1200, 760)
	m.settle(t)
	m.win.openBoard(0)
	m.settle(t)
	check(t, "board filter", m, &m.win.board.fill, func() { m.win.board.filter = boardRunning })

	for _, c := range []struct {
		name   string
		fill   func(*window) *glider
		change func(*window, *dockSession)
	}{
		{"dock view", func(w *window) *glider { return &w.dock.viewFill }, func(w *window, s *dockSession) { s.tab = dockReport }},
		{"dock mode", func(w *window) *glider { return &w.dock.modeFill }, func(w *window, s *dockSession) { w.actEvery = true }},
	} {
		win, r, a := softDock(t, "midnight", "running")
		win.opt.Config.CursorBlink, win.opt.Config.AnimateStatus = false, false
		m := &motionRig{win: win, r: r, size: softSize, now: motionT0}
		m.settle(t)
		check(t, c.name, m, c.fill(win), func() { c.change(win, win.dockOf(a.ID)) })
	}
}

// While a fill is on its way, a label can sit on it, or off it, for a few
// frames with the other state's ink. It stays readable in every theme.
func TestInksStayReadableDuringAGlide(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		s, k, p := c.surf, c.inks, c.palInk()
		for name, pair := range map[string][2]color.NRGBA{
			"unselected tab on the passing fill": {k.sheet.muted, s.Lift},
			"new tab before the fill arrives":    {k.lift.text, s.Sheet},
			"unselected cell on the passing one": {k.track.muted, s.Side},
			"chosen cell before the fill":        {k.sel.text, s.Shell},
			"palette title on the highlight":     {p.text, p.sel},
			"palette badge on the highlight":     {p.badge, p.sel},
			"palette hint before the highlight":  {p.faint, p.bg},
		} {
			if got := contrast(pair[0], pair[1]); got < 3 {
				t.Errorf("%s: %s has %.2f", th.Key, name, got)
			}
		}
	}
}

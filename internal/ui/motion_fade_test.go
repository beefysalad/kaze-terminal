package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/notify"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// between reports whether got is part way from a to b: neither of them, and
// no further from either than they are apart.
func between(got color.RGBA, a, b color.RGBA) bool {
	d := func(x, y color.RGBA) int {
		abs := func(v int) int { return max(v, -v) }
		return abs(int(x.R)-int(y.R)) + abs(int(x.G)-int(y.G)) + abs(int(x.B)-int(y.B))
	}
	return d(got, a) > 1 && d(got, b) > 1 && d(got, a) <= d(a, b)+2 && d(got, b) <= d(a, b)+2
}

// fadeRig has one shell that reports clicks, so a click that reaches the
// terminal shows in what it is sent.
func fadeRig(t *testing.T) (*motionRig, *tabs.Tab) {
	t.Helper()
	m := motionWindow(t, "midnight")
	a := openIn(t, m.win, "")
	m.win.wantFocus = true
	m.settle(t)
	emitTo(t, m.st, 0, a, "\x1b[?1000h\x1b[?1006h", func() bool { return modes(a.Session).MouseX10 || modes(a.Session).MouseButton })
	m.settle(t)
	return m, a
}

// reaches types a letter and clicks at p, and fails unless the shell gets both.
func (m *motionRig) reaches(t *testing.T, letter string, p image.Point) {
	t.Helper()
	pty := ptyOf(m.st, 0)
	before := pty.sent()
	m.r.Queue(key.EditEvent{Text: letter}, pressEv(p), releaseEv(p))
	m.frame(t, 5*ms)
	deadline := time.Now().Add(3 * time.Second)
	for got := ""; !strings.Contains(got, letter) || !strings.Contains(got, "\x1b[<0;"); got = pty.sent()[len(before):] {
		if time.Now().After(deadline) {
			t.Fatalf("the shell got %q, want the letter %q and a click", got, letter)
		}
		time.Sleep(time.Millisecond)
		m.frame(t, 0)
	}
}

func TestPaletteFades(t *testing.T) {
	m, _ := fadeRig(t)
	bare := m.shot(t)
	m.win.openPalette()
	m.frame(t, time.Second)
	if !m.win.motion.running {
		t.Fatal("opening does not fade")
	}
	first := m.shot(t)
	m.frame(t, 40*ms)
	mid := m.shot(t)
	m.frame(t, time.Second)
	m.frame(t, time.Second)
	full := m.shot(t)
	if m.win.motion.running {
		t.Error("still moving after the fade in")
	}
	box := m.win.palette.hits.box
	p, dimmed := image.Pt(box.Min.X+8, box.Max.Y-8), image.Pt(20, 600) // inside the box; beside it
	for name, at := range map[string]image.Point{"box": p, "scrim": dimmed} {
		if first.RGBAAt(at.X, at.Y) != bare.RGBAAt(at.X, at.Y) {
			t.Errorf("%s: shows before the fade begins", name)
		}
		if got := mid.RGBAAt(at.X, at.Y); !between(got, bare.RGBAAt(at.X, at.Y), full.RGBAAt(at.X, at.Y)) {
			t.Errorf("%s: %v part way, between %v and %v", name, got, bare.RGBAAt(at.X, at.Y), full.RGBAAt(at.X, at.Y))
		}
	}
	m.win.opt.Config.Motion = "off"
	m.frame(t, time.Second)
	if n, at := samePixels(full, m.shot(t)); n != 0 {
		t.Errorf("faded in differs from the still palette in %d pixels, first %v", n, at)
	}
	m.win.opt.Config.Motion = "full"
	m.frame(t, time.Second)

	// Out: the picture leaves over 110 ms while the terminal has the input.
	m.r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	m.frame(t, 10*ms)
	if m.win.palette.open || !m.win.motion.running || !m.win.palette.hits.box.Empty() {
		t.Fatalf("open %v running %v box %v", m.win.palette.open, m.win.motion.running, m.win.palette.hits.box)
	}
	m.frame(t, 30*ms)
	if got := m.shot(t).RGBAAt(p.X, p.Y); !between(got, bare.RGBAAt(p.X, p.Y), full.RGBAAt(p.X, p.Y)) {
		t.Errorf("leaving: %v, between %v and %v", got, bare.RGBAAt(p.X, p.Y), full.RGBAAt(p.X, p.Y))
	}
	m.reaches(t, "x", image.Pt(box.Min.X+box.Dx()/2, box.Min.Y+box.Dy()/2))
	m.frame(t, 200*ms)
	if m.win.motion.running {
		t.Error("still moving after the fade out")
	}
}

func TestPaletteReopensMidFade(t *testing.T) {
	m, _ := fadeRig(t)
	bare := m.shot(t)
	m.win.openPalette()
	m.settle(t)
	full := m.shot(t)
	box := m.win.palette.hits.box
	p := image.Pt(box.Min.X+8, box.Max.Y-8)
	m.win.closePalette()
	m.frame(t, 10*ms)
	m.frame(t, 20*ms)
	leaving := m.shot(t).RGBAAt(p.X, p.Y)
	m.win.openPalette()
	m.frame(t, ms)
	got := m.shot(t).RGBAAt(p.X, p.Y)
	if !between(got, bare.RGBAAt(p.X, p.Y), full.RGBAAt(p.X, p.Y)) || got == bare.RGBAAt(p.X, p.Y) {
		t.Errorf("reopened at %v after leaving at %v: it started again", got, leaving)
	}
}

func TestPaletteLeavesAtOnceWithoutMotion(t *testing.T) {
	m, _ := fadeRig(t)
	bare := m.shot(t)
	m.win.opt.Config.Motion = "off"
	m.win.openPalette()
	m.frame(t, time.Second)
	m.frame(t, time.Second)
	m.win.closePalette()
	m.frame(t, 10*ms)
	if n, at := samePixels(bare, m.shot(t)); n != 0 || m.win.motion.running {
		t.Errorf("%d pixels left at %v, moving %v", n, at, m.win.motion.running)
	}
}

// cardRig has a second tab whose alert card shows over the first.
func cardRig(t *testing.T) (*motionRig, *tabs.Tab) {
	t.Helper()
	m, _ := fadeRig(t)
	b := openIn(t, m.win, "")
	m.win.selectTab(m.win.mgr.Tabs()[0].ID)
	m.settle(t)
	return m, b
}

func (m *motionRig) alert(b *tabs.Tab) {
	m.win.alerts.apply(notify.Msg{Kind: notify.KindNeeds, Tab: int(b.ID)}, 0, false, func(tabs.TabID) bool { return true }, m.now)
}

func TestAlertCardsFadeInAndOut(t *testing.T) {
	m, b := cardRig(t)
	bare := m.shot(t)
	m.alert(b)
	m.frame(t, time.Second)
	if len(m.win.ui.toastHits) != 0 || !m.win.motion.running {
		t.Fatalf("hits %v running %v: an unpainted card takes no clicks, and fades", m.win.ui.toastHits, m.win.motion.running)
	}
	first := m.shot(t)
	m.frame(t, 40*ms)
	mid := m.shot(t)
	if len(m.win.ui.toastHits) != 1 {
		t.Fatalf("hits %v: a painted card takes clicks before it has arrived", m.win.ui.toastHits)
	}
	hit := m.win.ui.toastHits[0]
	p := image.Pt(hit.rect.Min.X+8, hit.rect.Max.Y-24)
	m.settle(t)
	full := m.shot(t)
	if first.RGBAAt(p.X, p.Y) != bare.RGBAAt(p.X, p.Y) || !between(mid.RGBAAt(p.X, p.Y), bare.RGBAAt(p.X, p.Y), full.RGBAAt(p.X, p.Y)) {
		t.Errorf("in: %v %v %v %v", bare.RGBAAt(p.X, p.Y), first.RGBAAt(p.X, p.Y), mid.RGBAAt(p.X, p.Y), full.RGBAAt(p.X, p.Y))
	}
	x := centre(hit.closeRect)
	m.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(x)}, releaseEv(x))
	m.frame(t, 10*ms)
	if len(m.win.alerts.toasts) != 0 {
		t.Fatal("the card was not dismissed")
	}
	m.frame(t, 30*ms)
	if got := m.shot(t).RGBAAt(p.X, p.Y); !between(got, bare.RGBAAt(p.X, p.Y), full.RGBAAt(p.X, p.Y)) {
		t.Errorf("out: %v between %v and %v", got, bare.RGBAAt(p.X, p.Y), full.RGBAAt(p.X, p.Y))
	}
	if len(m.win.ui.toastHits) != 0 {
		t.Error("a leaving card takes clicks")
	}
	m.reaches(t, "y", p)
	m.frame(t, 200*ms)
	if m.win.motion.running || len(m.win.alerts.fx) != 0 {
		t.Errorf("after the fade: moving %v, %d cards kept", m.win.motion.running, len(m.win.alerts.fx))
	}
}

func TestPopoversFadeOutAndTakeNoInput(t *testing.T) {
	for name, c := range map[string]struct {
		show, hide func(*motionRig)
		box        func(*window) image.Rectangle
	}{
		"usage": {
			func(m *motionRig) {
				m.win.acct.FiveHour = &notify.Window{Pct: 40}
				m.frame(t, time.Second)
				m.win.stat.hover = grpUsage
			},
			func(m *motionRig) { m.win.stat.hover = grpNone },
			func(w *window) image.Rectangle { return w.stat.usageBox },
		},
		"resources": {
			func(m *motionRig) { m.win.stat.hover = grpMem },
			func(m *motionRig) { m.win.stat.hover = grpNone },
			func(w *window) image.Rectangle { return w.stat.card.box },
		},
		"workers": {
			func(m *motionRig) {
				b := openIn(t, m.win, "")
				m.win.selectTab(m.win.mgr.Tabs()[0].ID)
				m.win.workers = map[tabs.TabID]*worker{b.ID: {parent: m.win.mgr.Tabs()[0].ID, agent: "codex", firstMessage: "delivered"}}
				m.frame(t, time.Second)
				m.win.stat.workers.open = true
			},
			func(m *motionRig) { m.win.stat.workers.open = false },
			func(w *window) image.Rectangle { return w.stat.workers.box },
		},
	} {
		m, _ := fadeRig(t)
		c.show(m)
		m.frame(t, time.Second)
		if !m.win.motion.running {
			t.Errorf("%s: does not fade in", name)
		}
		m.settle(t)
		box := c.box(m.win)
		if box.Empty() {
			t.Fatalf("%s: no popover", name)
		}
		p := image.Pt(box.Min.X+6, box.Min.Y+box.Dy()/2)
		full := m.shot(t).RGBAAt(p.X, p.Y)
		c.hide(m)
		m.frame(t, 10*ms)
		m.frame(t, 30*ms)
		mid := m.shot(t).RGBAAt(p.X, p.Y)
		if !m.win.motion.running {
			t.Errorf("%s: does not fade out", name)
		}
		m.reaches(t, "z", p)
		m.frame(t, 200*ms)
		gone := m.shot(t).RGBAAt(p.X, p.Y)
		if !between(mid, gone, full) || m.win.motion.running {
			t.Errorf("%s: full %v, leaving %v, gone %v, moving %v", name, full, mid, gone, m.win.motion.running)
		}
	}
}

// A card that times out fades like one that is closed.
func TestAnExpiredCardFadesOut(t *testing.T) {
	m, b := cardRig(t)
	m.win.alerts.apply(notify.Msg{Kind: notify.KindDone, Tab: int(b.ID)}, 0, false, func(tabs.TabID) bool { return true }, m.now)
	m.settle(t)
	if len(m.win.ui.toastHits) != 1 {
		t.Fatal("no card")
	}
	r := m.win.ui.toastHits[0].rect
	p := image.Pt(r.Min.X+8, r.Max.Y-24)
	full := m.shot(t).RGBAAt(p.X, p.Y)
	m.frame(t, time.Minute)
	m.frame(t, 30*ms)
	mid := m.shot(t).RGBAAt(p.X, p.Y)
	m.frame(t, time.Second)
	if gone := m.shot(t).RGBAAt(p.X, p.Y); !between(mid, gone, full) || m.win.motion.running {
		t.Errorf("full %v leaving %v gone %v moving %v", full, mid, gone, m.win.motion.running)
	}
}

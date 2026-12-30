package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/beefysalad/kaze-terminal/internal/bench"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// The sheet's fade. Its dim shows on the backdrop and its menu over the
// terminal, so both are sampled.

type sheetShades struct{ back, menu color.RGBA }

// same is whether both samples match, give or take render noise.
func (s sheetShades) same(o sheetShades) bool {
	return flatPixel(s.back, o.back) && flatPixel(s.menu, o.menu)
}

func (m *motionRig) shades(t *testing.T, sheet image.Rectangle) sheetShades {
	t.Helper()
	img := m.shot(t)
	return sheetShades{img.RGBAAt(5, 300), img.RGBAAt(sheet.Min.X+150, sheet.Max.Y-120)}
}

func openRig(t *testing.T, key string) (*motionRig, sheetShades, sheetShades, image.Rectangle) {
	t.Helper()
	m := motionWindow(t, key)
	openIn(t, m.win, "")
	m.size = image.Pt(1200, 800)
	m.win.wantFocus = true
	m.settle(t)
	sheet := sheetRect(image.Rectangle{Max: m.size}, pageContext(1, 1).Metric)
	closed := m.shades(t, sheet)
	m.win.openSettings()
	m.settle(t)
	open := m.shades(t, sheet)
	if flatPixel(open.back, closed.back) || flatPixel(open.menu, closed.menu) {
		t.Fatalf("the samples do not tell open %v from closed %v", open, closed)
	}
	return m, closed, open, sheet
}

func TestSettingsSheetFadesInAndOut(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		m, closed, open, sheet := openRig(t, key)
		if m.asks() {
			t.Fatal("an open sheet asks for frames")
		}
		m.win.closeSettings()
		m.frame(t, sms)
		m.frame(t, 30*sms)
		mid := m.shades(t, sheet)
		if !between(mid.back, closed.back, open.back) || !between(mid.menu, closed.menu, open.menu) || !m.asks() {
			t.Fatalf("%s leaving: %v between %v and %v, asks %v", key, mid, closed, open, m.asks())
		}
		m.settle(t)
		if got := m.shades(t, sheet); !got.same(closed) || m.asks() {
			t.Fatalf("%s left: %v, want %v, asks %v", key, got, closed, m.asks())
		}
		m.win.openSettings()
		m.frame(t, sms)
		if !m.asks() {
			t.Fatal("no frame asked for while arriving")
		}
		m.frame(t, 30*sms)
		mid = m.shades(t, sheet)
		if !between(mid.back, closed.back, open.back) || !between(mid.menu, closed.menu, open.menu) {
			t.Fatalf("%s arriving: %v between %v and %v", key, mid, closed, open)
		}
		m.settle(t)
		if got := m.shades(t, sheet); !got.same(open) || m.asks() {
			t.Fatalf("%s arrived: %v, want %v, asks %v", key, got, open, m.asks())
		}
	}
}

func TestSettingsSheetReopensMidFade(t *testing.T) {
	m, closed, open, sheet := openRig(t, "midnight")
	m.win.closeSettings()
	m.frame(t, sms)
	m.frame(t, 30*sms)
	leaving := m.shades(t, sheet)
	m.win.openSettings()
	m.frame(t, 0)
	if got := m.shades(t, sheet); !flatPixel(got.back, leaving.back) {
		t.Fatalf("reopening jumped from %v to %v (closed %v, open %v)", leaving, got, closed, open)
	}
	m.settle(t)
	if got := m.shades(t, sheet); !got.same(open) {
		t.Fatalf("%v, want %v", got, open)
	}
}

func TestSettingsSheetInstant(t *testing.T) {
	for name, setup := range map[string]func(*window){
		"motion off": func(w *window) { w.opt.Config.Motion = "off" },
		"unfocused":  func(w *window) { w.focused = false },
		"bench":      func(w *window) { w.bench = new(bench.Recorder) },
	} {
		t.Run(name, func(t *testing.T) {
			m := motionWindow(t, "midnight")
			openIn(t, m.win, "")
			// Keep the 1200 by 800 dp layout and sample at 2x. At 1x the
			// Windows renderer rounds edges in the footer version differently
			// across frames. Keep the same full-image comparison thresholds.
			m.scale = 2
			m.size = image.Pt(1200, 800).Mul(int(m.scale))
			checkOpacity := func(want float32) {
				t.Helper()
				if a, running := m.win.set.fade.p.Value(m.now); a != want || running {
					t.Fatalf("sheet opacity %v, running %v, want %v immediately", a, running, want)
				}
			}
			setup(m.win)
			m.settle(t)
			bare := m.shot(t)
			m.win.openSettings()
			m.frame(t, sms)
			checkOpacity(1)
			first := m.shot(t)
			m.frame(t, sms) // the focus change wakes one frame of its own
			if m.asks() {
				t.Fatal("asks for frames on opening")
			}
			m.frame(t, time.Second)
			if n, at := samePixels(first, m.shot(t)); n != 0 {
				t.Fatalf("not there at once: %d pixels, first %v", n, at)
			}
			m.win.closeSettings()
			m.frame(t, sms)
			checkOpacity(0)
			gone := m.shot(t)
			m.frame(t, sms)
			if n, at := samePixels(bare, gone); n != 0 || m.asks() {
				t.Fatalf("not gone at once: %d pixels, first %v, asks %v", n, at, m.asks())
			}
		})
	}
}

func TestSettingsSheetEndsLikeMotionOff(t *testing.T) {
	var shots []*image.RGBA
	for _, cfg := range []string{"full", "off"} {
		k := kitSheet(t, cfg)
		shots = append(shots, k.shot(t))
	}
	if n, at := samePixels(shots[0], shots[1]); n != 0 {
		t.Fatalf("%d pixels differ, first at %v", n, at)
	}
}

func TestSettingsSheetLeavingTakesNoInput(t *testing.T) {
	for name, prepare := range map[string]func(*motionRig){
		"from the page": func(*motionRig) {},
		"from a field":  func(m *motionRig) { m.win.editField("cmd_filter") },
		"from backdrop": func(*motionRig) {},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := fadeRig(t)
			m.size = image.Pt(1200, 800)
			m.settle(t)
			m.win.openSettings()
			m.win.selectSection(3) // Shortcuts, which has a search field
			m.settle(t)
			prepare(m)
			m.settle(t)
			sheet := m.win.set.sheet
			if name == "from backdrop" {
				m.r.Queue(pressEv(image.Pt(5, 300)), releaseEv(image.Pt(5, 300)))
			} else {
				m.r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
			}
			m.frame(t, sms)
			m.frame(t, 20*sms)
			if m.win.set.shown || !m.asks() {
				t.Fatalf("shown %v, asks %v: not mid fade", m.win.set.shown, m.asks())
			}
			if !m.r.Source().Focused(m.win.termTag) {
				t.Fatal("the terminal has not got the keyboard")
			}
			// Where the sheet's page still shows, over the terminal.
			m.reaches(t, "z", sheet.Min.Add(image.Pt(500, 300)))
			if m.win.set.shown {
				t.Fatal("input reopened the sheet")
			}
		})
	}
}

func TestSettingsSheetClickWhileArriving(t *testing.T) {
	m := motionWindow(t, "midnight")
	openIn(t, m.win, "")
	m.size = image.Pt(1200, 800)
	m.settle(t)
	m.win.openSettings()
	m.frame(t, sms)
	m.frame(t, sms) // part way in
	// The sheet only fades: a menu item is clicked where it is painted, to its foot.
	it := m.win.set.nav[2].rect
	p := image.Pt(it.Min.X+20, it.Max.Y-1)
	m.r.Queue(pressEv(p), releaseEv(p))
	m.frame(t, sms)
	if m.win.set.section != m.win.set.nav[2].section {
		t.Fatalf("a click on the painted item chose section %d", m.win.set.section)
	}
}

func TestSettingsSheetLeavingIsDroppedWhenStale(t *testing.T) {
	for name, change := range map[string]func(*motionRig){
		"resize": func(m *motionRig) { m.size.X -= 40 },
		"theme": func(m *motionRig) {
			th, _ := theme.ByKey("washi")
			m.win.applyTheme(th)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, _, _, _ := openRig(t, "midnight")
			m.win.closeSettings()
			m.frame(t, sms)
			change(m)
			m.frame(t, sms)
			if m.asks() {
				t.Fatal("a stale sheet is still fading")
			}
			got := m.shot(t)
			m.settle(t)
			if n, at := samePixels(got, m.shot(t)); n != 0 {
				t.Fatalf("%d pixels of the old sheet, first %v", n, at)
			}
		})
	}
}

func TestSettingsDialogDoesNotAnimate(t *testing.T) {
	m := motionWindow(t, "midnight")
	m.size = image.Pt(1200, 800)
	m.win.set.sections = []settingsSection{{title: "Kit", rows: func(*window) []settingRow { return nil },
		dialog: func(win *window) *dialogBox {
			if win.set.cmdFilter == "" {
				return nil
			}
			return &dialogBox{title: "Sure?"}
		}}}
	m.win.openSettings()
	m.settle(t)
	m.win.set.cmdFilter = "ask"
	m.frame(t, sms)
	first := m.shot(t)
	if m.asks() {
		t.Fatal("a dialog asks for frames")
	}
	m.frame(t, time.Second)
	if n, at := samePixels(first, m.shot(t)); n != 0 {
		t.Fatalf("%d pixels changed, first %v", n, at)
	}
}

// An open sheet that has arrived costs nothing over one with motion off.
func TestSettingsOpenSheetAddsNoAllocations(t *testing.T) {
	count := func(cfg string) float64 {
		k := kitSheet(t, cfg)
		k.frame(t, sms)
		return testing.AllocsPerRun(20, func() { k.frame(t, 16*sms) })
	}
	if full, off := count("full"), count("off"); full > off {
		t.Fatalf("%v allocations on an unchanged frame with motion, %v without", full, off)
	}
}

package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Motion tests drive the clock through gtx.Now; nothing sleeps.

var motionT0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

type tabPair struct{ a, b tabs.TabID }

type motionRig struct {
	win   *window
	st    *recStarter
	r     *input.Router
	size  image.Point
	now   time.Time
	scale float32 // px per dp, 1 when zero
	ops   *op.Ops // the last frame's
	wake  bool    // the last frame asked for another one soon
}

// motionWindow has motion on and nothing that wakes the window by itself.
func motionWindow(t *testing.T, key string) *motionRig {
	t.Helper()
	win, st := sideWindow(t, true)
	th, _ := theme.ByKey(key)
	win.applyTheme(th)
	win.opt.Config.CursorBlink, win.opt.Config.AnimateStatus = false, false
	return &motionRig{win: win, st: st, r: new(input.Router), size: image.Pt(1000, 700), now: motionT0}
}

// frame draws one frame d after the last one.
func (m *motionRig) frame(t *testing.T, d time.Duration) {
	t.Helper()
	m.now = m.now.Add(d)
	gtx := pageContext(m.size.X, m.size.Y)
	gtx.Source, gtx.Now = m.r.Source(), m.now
	if m.scale != 0 {
		gtx.Metric = unit.Metric{PxPerDp: m.scale, PxPerSp: m.scale}
	}
	if err := m.win.frame(gtx); err != nil {
		t.Fatal(err)
	}
	m.r.Frame(gtx.Ops)
	m.ops = gtx.Ops
	at, ok := m.r.WakeupTime() // reading it clears it
	m.wake = ok && at.Sub(m.now) < 500*time.Millisecond
}

// settle runs frames a second apart until every transition is over.
func (m *motionRig) settle(t *testing.T) {
	t.Helper()
	for range 4 {
		m.frame(t, time.Second)
	}
}

// asks reports whether the last frame asked for another one soon.
func (m *motionRig) asks() bool {
	return m.wake
}

func (m *motionRig) shot(t *testing.T) *image.RGBA { return renderImage(t, m.ops, m.size) }

// tabRect is tab id's filled body in window pixels.
func (m *motionRig) tabRect(t *testing.T, id tabs.TabID) image.Rectangle {
	t.Helper()
	for _, st := range m.win.strip.lay.Tabs {
		if st.ID == id {
			return stripBody(newStripMetrics(1), st.Rect).Add(m.win.strip.rect.Min)
		}
	}
	t.Fatal("tab not in the strip", id)
	return image.Rectangle{}
}

// renderNoise is how far a channel may differ between two renders of the same
// ops: the headless GPU antialiases text and curves up to 5 levels apart. A
// fade or glide left part way, or anything moved, is much further off.
const renderNoise = 6

// samePixels counts the pixels further apart than renderNoise above the status
// bar, whose readings change by themselves, and gives the first.
func samePixels(a, b *image.RGBA) (int, image.Point) {
	n, first := 0, image.Point{}
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y-statusDp; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			p, q := a.RGBAAt(x, y), b.RGBAAt(x, y)
			far := func(u, v uint8) bool { return max(int(u)-int(v), int(v)-int(u)) > renderNoise }
			if far(p.R, q.R) || far(p.G, q.G) || far(p.B, q.B) {
				if n == 0 {
					first = image.Pt(x, y)
				}
				n++
			}
		}
	}
	return n, first
}

func TestSamePixelsAllowsOnlyRenderNoise(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 4, statusDp+4))
	b := image.NewRGBA(a.Rect)
	b.Pix[b.PixOffset(1, 1)] = 5
	if n, _ := samePixels(a, b); n != 0 {
		t.Errorf("5 levels counted as a difference")
	}
	b.Pix[b.PixOffset(2, 2)] = 7
	if n, at := samePixels(a, b); n != 1 || at != image.Pt(2, 2) {
		t.Errorf("7 levels: %d pixels, first %v", n, at)
	}
}

func pressEv(p image.Point) pointer.Event {
	return pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(p)}
}

func releaseEv(p image.Point) pointer.Event {
	return pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(p)}
}

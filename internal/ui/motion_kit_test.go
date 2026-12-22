package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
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

// flatNoise is how far a channel of a flat fill may round apart between
// renders. Several fills here are only a few levels from their ground, so a
// probe of one must not allow all of renderNoise.
const flatNoise = 2

// A software renderer (Windows CI) can also round one antialiased pixel further
// apart than renderNoise. Up to maxStrays such pixels, none touching another
// and none more than strayNoise off, are noise too. Anything missing or moved
// changes pixels that touch.
const (
	strayNoise = 48
	maxStrays  = 3
)

// samePixel is whether two rendered pixels differ by no more than renderNoise:
// for text and curves.
func samePixel(p, q color.RGBA) bool { return nearPixel(p, q, renderNoise) }

// flatPixel is samePixel for a flat fill.
func flatPixel(p, q color.RGBA) bool { return nearPixel(p, q, flatNoise) }

func nearPixel(p, q color.RGBA, tol int) bool {
	near := func(u, v uint8) bool { return max(int(u)-int(v), int(v)-int(u)) <= tol }
	return near(p.R, q.R) && near(p.G, q.G) && near(p.B, q.B)
}

// pixelDiff is where two renders first differ, and what each had there.
type pixelDiff struct {
	image.Point
	a, b color.RGBA
}

func (d pixelDiff) String() string { return fmt.Sprintf("%v: %v against %v", d.Point, d.a, d.b) }

// changedPixels counts the pixels of r that differ between two renders, and
// gives the first: 0 when only noise sets them apart.
func changedPixels(a, b *image.RGBA, r image.Rectangle) (int, pixelDiff) {
	return diffPixels(a, b, r, func(image.Point) int { return renderNoise })
}

// diffPixels is changedPixels with the noise allowed at each pixel.
func diffPixels(a, b *image.RGBA, r image.Rectangle, noise func(image.Point) int) (int, pixelDiff) {
	var off []image.Point // the first few pixels beyond their noise
	n, far := 0, false
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := image.Pt(x, y)
			if nearPixel(a.RGBAAt(x, y), b.RGBAAt(x, y), noise(p)) {
				continue
			}
			n++
			far = far || !nearPixel(a.RGBAAt(x, y), b.RGBAAt(x, y), strayNoise)
			if len(off) <= maxStrays {
				off = append(off, p)
			}
		}
	}
	if n == 0 {
		return 0, pixelDiff{}
	}
	stray := !far && n <= maxStrays
	for i := 0; stray && i < len(off); i++ {
		for _, q := range off[i+1:] {
			d := q.Sub(off[i])
			stray = stray && (max(d.X, -d.X) > 1 || max(d.Y, -d.Y) > 1)
		}
	}
	if stray {
		return 0, pixelDiff{}
	}
	p := off[0]
	return n, pixelDiff{p, a.RGBAAt(p.X, p.Y), b.RGBAAt(p.X, p.Y)}
}

// samePixels is changedPixels above the status bar, whose readings change by
// themselves. A crop is compared with changedPixels, which keeps all of it.
func samePixels(a, b *image.RGBA) (int, pixelDiff) {
	r := a.Rect
	r.Max.Y -= statusDp
	return changedPixels(a, b, r)
}

func TestSamePixelsAllowsOnlyRenderNoise(t *testing.T) {
	const w, h = 40, 40
	ground, ink := color.RGBA{10, 10, 14, 255}, color.RGBA{230, 230, 236, 255}
	// scene has a flat ground, a label of blocky glyphs, a 1 px line and a
	// filled cell; the cases change a copy of it.
	scene := func(dx int, label, line bool, fill int) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, statusDp+h))
		draw.Draw(img, img.Rect, image.NewUniform(ground), image.Point{}, draw.Src)
		for x := 4; label && x < 28; x += 6 {
			draw.Draw(img, image.Rect(x+dx, 4, x+dx+3, 12), image.NewUniform(ink), image.Point{}, draw.Src)
		}
		if line {
			draw.Draw(img, image.Rect(2, 16, 38, 17), image.NewUniform(color.RGBA{40, 40, 48, 255}), image.Point{}, draw.Src)
		}
		draw.Draw(img, image.Rect(fill, 22, fill+12, 34), image.NewUniform(color.RGBA{34, 34, 42, 255}), image.Point{}, draw.Src)
		return img
	}
	base := scene(0, true, true, 4)
	// with is base with the pixels at pts off by by levels.
	with := func(by uint8, pts ...image.Point) *image.RGBA {
		img := scene(0, true, true, 4)
		for _, p := range pts {
			img.Pix[img.PixOffset(p.X, p.Y)] += by
		}
		return img
	}
	a, b, c := image.Pt(1, 1), image.Pt(20, 2), image.Pt(30, 30)
	for _, tc := range []struct {
		name string
		got  *image.RGBA
		want int // pixels counted as differing
	}{
		{"nothing", with(0), 0},
		{"noise everywhere", with(renderNoise, a, a.Add(image.Pt(1, 0)), b, c), 0},
		{"one stray", with(strayNoise, a), 0},
		{"a few strays apart", with(strayNoise, a, b, c), 0},
		{"a stray too far off", with(strayNoise+1, a), 1},
		{"too many strays", with(strayNoise, a, b, c, image.Pt(10, 36)), 4},
		{"two touching", with(20, a, a.Add(image.Pt(1, 0))), 2},
		{"two touching at a corner", with(20, a, a.Add(image.Pt(1, 1))), 2},
		{"a missing label", scene(0, false, true, 4), 96},
		{"a shifted label", scene(1, true, true, 4), 64},
		{"a missing 1 px line", scene(0, true, false, 4), 36},
		{"a moved fill", scene(0, true, true, 5), 24},
	} {
		n, at := samePixels(base, tc.got)
		if n != tc.want {
			t.Errorf("%s: %d pixels differ, want %d (first %v)", tc.name, n, tc.want, at)
		}
	}
	_, at := samePixels(base, with(200, a))
	if got, want := fmt.Sprint(at), "(1,1): {10 10 14 255} against {210 10 14 255}"; got != want {
		t.Errorf("the message is %q, want %q", got, want)
	}
}

func pressEv(p image.Point) pointer.Event {
	return pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(p)}
}

func releaseEv(p image.Point) pointer.Event {
	return pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(p)}
}

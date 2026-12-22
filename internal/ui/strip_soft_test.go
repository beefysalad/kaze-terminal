package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Soft redesign, tab strip. Sizes are dp at the test pages' 1x scale, from
// docs/design/soft-redesign-mockup.html.

func TestSoftStripGeometry(t *testing.T) {
	l := layoutTabStrip(m1, 1000, ids(2), 1, 0)
	a, b := stripBody(m1, l.Tabs[0].Rect), stripBody(m1, l.Tabs[1].Rect)
	if a.Dx() != 200 || a.Dy() != 36 {
		t.Errorf("tab body %v, want 200x36", a)
	}
	if gap := b.Min.X - a.Max.X; gap != 4 {
		t.Errorf("gap between tabs %d, want 4", gap)
	}
	if l.Tabs[1].Rect.Min.X != l.Tabs[0].Rect.Max.X {
		t.Errorf("hit rects %v %v leave a dead gap", l.Tabs[0].Rect, l.Tabs[1].Rect)
	}
	c := l.Tabs[0].Close
	if c.Dx() != 22 || c.Dy() != 22 || a.Max.X-c.Max.X != 7 {
		t.Errorf("close %v in body %v, want 22x22 and 7 from the edge", c, a)
	}
	if p := stripBody(m1, l.Plus); p.Dx() != 36 || p.Dy() != 36 {
		t.Errorf("plus body %v, want 36x36", p)
	}
}

// The strip's first body sits 6 dp inside the sheet.
func TestSoftStripStartsSixInsideTheSheet(t *testing.T) {
	sheet := image.Rect(268, 48, 990, 664)
	band := stripBand(sheet, dpAt(1), 48)
	l := layoutTabStrip(m1, band.Dx(), ids(1), 1, 0)
	if x := band.Min.X + stripBody(m1, l.Tabs[0].Rect).Min.X; x != sheet.Min.X+6 {
		t.Fatalf("first tab starts at %d, want %d", x, sheet.Min.X+6)
	}
}

// The rename field's text starts where the title it replaces started.
func TestSoftStripRenameFieldSitsOnTheTitle(t *testing.T) {
	g := pageContext(600, 48)
	l := layoutTabStrip(m1, 600, ids(1), 1, 0)
	r := renameRect(g, image.Pt(600, 48), l.Tabs[0], false)
	title := stripBody(m1, l.Tabs[0].Rect).Min.X + 12 + 14 + 8 // pad, logo, gap
	// The field starts clear of the logo, which ends 8 before the title.
	if r.Min.X+6 != title || r.Dy() != 26 || r.Min.Y != 11 {
		t.Fatalf("field %v, want text at %d, 26 high, centred", r, title)
	}
}

func TestSoftFillInksReadInEveryTheme(t *testing.T) {
	c := newChrome()
	for _, th := range theme.All() {
		c.setTheme(th)
		for name, f := range map[string]struct {
			ink dockPalette
			bg  color.NRGBA
		}{"sheet": {c.inks.sheet, c.surf.Sheet}, "lift": {c.inks.lift, c.surf.Lift}, "hover": {c.inks.hover, c.surf.Hover},
			"track": {c.inks.track, c.surf.Shell}, "selected": {c.inks.sel, c.surf.Side}} {
			p := f.ink
			for what, fg := range map[string]color.NRGBA{"text": p.text, "muted": p.muted, "accent": p.accent, "needs": p.needs, "done": p.done, "kind": p.kind} {
				if r := contrast(fg, f.bg); r < 4.5 {
					t.Errorf("%s: %s on %s is %.2f:1", th.Key, what, name, r)
				}
			}
		}
	}
}

// The selection and hover are rounded fills; the close button has its own.
func TestSoftStripFillsAndCloseHover(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, _ := sideWindow(t, true)
		th, _ := theme.ByKey(key)
		win.applyTheme(th)
		openIn(t, win, osPath("/code/alpha/a"))
		openIn(t, win, osPath("/code/alpha/b"))
		win.mgr.SetActive(win.mgr.Tabs()[0].ID)
		var r input.Router
		size := image.Pt(1000, 600)
		sizedFrame(t, win, &r, size.X, size.Y)
		s := win.ui.surf
		tab := win.strip.lay.Tabs[1]
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(win.strip.rect.Min.Add(centre(tab.Close)))})
		sizedFrame(t, win, &r, size.X, size.Y)
		img := shot(t, win, &r, size)
		at := func(p image.Point) color.RGBA { return img.RGBAAt(p.X, p.Y) }
		o := win.strip.rect.Min
		on := stripBody(m1, win.strip.lay.Tabs[0].Rect).Add(o)
		hov := stripBody(m1, tab.Rect).Add(o)
		for name, c := range map[string]struct {
			p    image.Point
			want color.NRGBA
		}{
			"active fill":            {image.Pt(on.Min.X+4, on.Min.Y+18), s.Lift},
			"active top, no line":    {image.Pt(on.Min.X+100, on.Min.Y+1), s.Lift},
			"rounded corner":         {image.Pt(on.Min.X+1, on.Min.Y+1), s.Sheet},
			"gap between tabs":       {image.Pt(on.Max.X+2, on.Min.Y+18), s.Sheet},
			"hovered tab":            {image.Pt(hov.Min.X+4, hov.Min.Y+18), s.Hover},
			"close corner is radius": {tab.Close.Min.Add(o).Add(image.Pt(1, 1)), s.Hover},
		} {
			if !nearColor(img, c.p, c.want) {
				t.Errorf("%s %s: %v is %v, want %v", key, name, c.p, at(c.p), c.want)
			}
		}
		x := tab.Close.Add(o)
		soft := mix(s.Hover, th.UI.ActiveFG, 0.10)
		if p := image.Pt(x.Min.X+2, x.Min.Y+11); !nearColor(img, p, soft) {
			t.Errorf("%s close hover: %v is %v, want %v", key, p, at(p), soft)
		}
	}
}

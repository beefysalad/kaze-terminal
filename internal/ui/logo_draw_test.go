package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/op"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// drawnLogo is what draw paints on a transparent w x h image.
func drawnLogo(t *testing.T, w, h int, draw func(*op.Ops)) *image.RGBA {
	t.Helper()
	ops := new(op.Ops)
	draw(ops)
	gpu, err := headless.NewWindow(w, h)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	if err = gpu.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err = gpu.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

// The real Gio draw gives each fold its shade and leaves the K's gaps open.
func TestMarkDrawsTheFoldedKInThreeShades(t *testing.T) {
	for _, ink := range []logoInk{aboutMarkDark, aboutMarkLight} {
		img := drawnLogo(t, 244, 244, func(ops *op.Ops) {
			lockupShapes().drawMark(ops, image.Rect(10, 10, 234, 234), 224, ink)
		})
		at := func(x, y int) color.RGBA { return img.RGBAAt(10+(x-6)*4, 10+(y-4)*4) } // in the SVG's coordinates
		for name, c := range map[string]struct {
			x, y int
			want color.NRGBA
		}{
			"stem": {12, 40, ink.Mid}, "leg": {52, 48, ink.Mid}, "stem fold": {18, 10, ink.Lo},
			"arm fold": {46, 29, ink.Lo}, "arm": {50, 16, ink.Hi},
		} {
			if got := at(c.x, c.y); got != (color.RGBA{R: c.want.R, G: c.want.G, B: c.want.B, A: 0xff}) {
				t.Errorf("%s is %v, want %v", name, got, c.want)
			}
		}
		for name, p := range map[string]image.Point{"above the arm": {30, 10}, "between the arms": {58, 32}, "under the leg": {30, 54}} {
			if c := at(p.X, p.Y); c.A != 0 {
				t.Errorf("the gap %s is filled: %v", name, c)
			}
		}
	}
}

// The holes in the a and the e stay open.
func TestWordmarkKeepsItsCounters(t *testing.T) {
	lk := lockupShapes()
	g := lk.place(image.Pt(0, 0), 900)
	img := drawnLogo(t, 900, 220, func(ops *op.Ops) { lk.draw(ops, g, aboutMarkDark, color.NRGBA{R: 0xff, A: 0xff}) })
	at := func(x, y float32) color.RGBA { // in the wordmark's own coordinates
		return img.RGBAAt(int((x+81-lk.bounds.Min.X)*g.scale), int((y-lk.bounds.Min.Y)*g.scale))
	}
	for name, p := range map[string][2]float32{"a": {56, 38}, "e": {140, 31}} {
		if c := at(p[0], p[1]); c.A != 0 {
			t.Errorf("the hole in %q is filled: %v", name, c)
		}
	}
	if c := at(71, 38); c.A < 250 {
		t.Errorf("the a's stem is missing: %v", c)
	}
}

// The mark stays readable on every page and navigation background where it
// appears: the body well clear of it, and the folds never lost in it.
func TestMarkContrastAcrossThemes(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		page := c.pageColors()
		for _, bg := range []color.NRGBA{page.bg, page.nav} {
			ink := logoInkOn(bg)
			for name, f := range map[string]struct {
				col  color.NRGBA
				want float64
			}{"body": {ink.Mid, 3}, "fold": {ink.Lo, 2}, "arm": {ink.Hi, 2}} {
				if ratio := contrast(f.col, bg); ratio < f.want {
					t.Errorf("%s logo %s contrast %.2f on %v, want %.0f", th.Key, name, ratio, bg, f.want)
				}
			}
		}
	}
}

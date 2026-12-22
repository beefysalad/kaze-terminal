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

// The real Gio draw fills the bird in one flat colour and leaves its eye open.
func TestMarkDrawsAFlatBirdWithAnOpenEye(t *testing.T) {
	for _, col := range []color.NRGBA{aboutMarkDark, aboutMarkLight} {
		img := drawnLogo(t, 310, 250, func(ops *op.Ops) {
			lockupShapes().drawMark(ops, image.Rect(10, 10, 298, 234), 224, col)
		})
		wing, body := img.RGBAAt(75, 37), img.RGBAAt(144, 165)
		if wing.A < 250 || wing != body {
			t.Errorf("not one flat colour: wing %v, body %v", wing, body)
		}
		if c := img.RGBAAt(231, 143); c.A != 0 {
			t.Errorf("the eye is filled: %v", c)
		}
		if c := img.RGBAAt(30, 74); c.A != 0 {
			t.Errorf("the gap under the wing is filled: %v", c)
		}
	}
}

// The holes in the a and the e stay open.
func TestWordmarkKeepsItsCounters(t *testing.T) {
	lk := lockupShapes()
	g := lk.place(image.Pt(0, 0), 900)
	img := drawnLogo(t, 900, 220, func(ops *op.Ops) { lk.draw(ops, g, aboutMarkDark, aboutMarkLight) })
	at := func(x, y float32) color.RGBA { // in the wordmark's own coordinates
		return img.RGBAAt(int((x+77-lk.bounds.Min.X)*g.scale), int((y+8-lk.bounds.Min.Y)*g.scale))
	}
	for name, p := range map[string][2]float32{"a": {56, 31}, "e": {132, 23}} {
		if c := at(p[0], p[1]); c.A != 0 {
			t.Errorf("the hole in %q is filled: %v", name, c)
		}
	}
	if c := at(70, 31); c.A < 250 {
		t.Errorf("the a's stem is missing: %v", c)
	}
}

// The mark stays readable on every page, navigation and title-bar background
// where it appears.
func TestMarkContrastAcrossThemes(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		page := c.pageColors()
		for _, bg := range []color.NRGBA{page.bg, page.nav, th.UI.Chrome, mix(th.UI.Chrome, th.Term.BG, 0.45)} {
			fg := aboutMarkDark
			if isLight(bg) {
				fg = aboutMarkLight
			}
			if ratio := contrast(fg, bg); ratio < 3 {
				t.Errorf("%s logo contrast %.2f for %v on %v", th.Key, ratio, fg, bg)
			}
		}
	}
}

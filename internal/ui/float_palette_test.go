package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/input"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Soft redesign, floating surfaces: the command palette.

var floatSize = image.Pt(1000, 700)

func softPalette(t *testing.T, key string) (*window, *input.Router) {
	t.Helper()
	th, ok := theme.ByKey(key)
	if !ok {
		t.Fatal("no theme", key)
	}
	return palRenderWindow(t, th)
}

// pxNear is nearColor with room for blending in linear light.
func pxNear(img *image.RGBA, p image.Point, c color.NRGBA, tol int) bool {
	got := img.RGBAAt(p.X, p.Y)
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return d(got.R, c.R) <= tol && d(got.G, c.G) <= tol && d(got.B, c.B) <= tol
}

func TestSoftPaletteGeometry(t *testing.T) {
	win, r := softPalette(t, "midnight")
	shot(t, win, r, floatSize)
	h := win.palette.hits
	if h.box.Min.Y != 60 || h.box.Dx() != 600 || h.box.Min.X != 200 {
		t.Errorf("box %v, want 600 wide, centred in the window, top 60", h.box)
	}
	if len(h.rows) == 0 || h.rows[0].rect.Dy() != 40 {
		t.Fatalf("rows %v, want 40 high", h.rows)
	}
	if h.list.Min.Y != h.field.Max.Y {
		t.Errorf("list %v leaves room for a line under the field %v", h.list, h.field)
	}
	if foot := h.box.Max.Y - h.list.Max.Y; foot != 40 {
		t.Errorf("footer %d high, want 40", foot)
	}
}

// A short window keeps the palette whole and below the title bar, where
// Windows would take its clicks for dragging the window.
func TestSoftPaletteStaysUnderTheBarWhenShort(t *testing.T) {
	win, r := softPalette(t, "midnight")
	size := image.Pt(520, 300)
	shot(t, win, r, size)
	h := win.palette.hits
	if h.box.Min.Y < barDp || h.box.Max.Y > size.Y || h.box.Min.X < 0 || h.box.Max.X > size.X {
		t.Errorf("box %v outside %v below the bar", h.box, size)
	}
}

func TestSoftPaletteSurfaceHasNoLines(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r := softPalette(t, key)
		img := shot(t, win, r, floatSize)
		h, k, pop := win.palette.hits, win.ui.palInk(), win.ui.th.ToastBG
		row := h.rows[0].rect
		for name, c := range map[string]struct {
			p    image.Point
			want color.NRGBA
		}{
			"under the field":    {image.Pt(h.box.Min.X+100, h.field.Max.Y-1), pop},
			"below the field":    {image.Pt(h.box.Min.X+100, h.list.Min.Y), pop},
			"footer's top":       {image.Pt(h.box.Min.X+300, h.list.Max.Y), k.foot},
			"selected row's end": {image.Pt(row.Min.X+2, row.Min.Y+row.Dy()/2), k.sel},
		} {
			if !pxNear(img, c.p, c.want, 2) {
				t.Errorf("%s %s: %v is %v, want %v", key, name, c.p, img.RGBAAt(c.p.X, c.p.Y), c.want)
			}
		}
		// Radius 18: the pixel 4 in from the corner is outside the curve.
		if pxNear(img, h.box.Min.Add(image.Pt(3, 3)), pop, 2) {
			t.Errorf("%s: the box's corner is not rounded at 18", key)
		}
	}
}

// The page dims as the mockup's scrim does in sRGB: 55% black over a dark
// theme, a quarter over a light one.
func TestSoftPaletteDimsTheWindow(t *testing.T) {
	for key, a := range map[string]float32{"midnight": 0.55, "washi": 0.25} {
		win, r := softPalette(t, key)
		img := shot(t, win, r, floatSize)
		want := mix(win.ui.surf.Shell, color.NRGBA{A: 0xff}, a)
		if p := image.Pt(4, floatSize.Y/2); !pxNear(img, p, want, 6) {
			t.Errorf("%s: dimmed shell is %v, want %v", key, img.RGBAAt(p.X, p.Y), want)
		}
	}
}

func TestSoftPaletteScopeIsSegmented(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r := softPalette(t, key)
		img := shot(t, win, r, floatSize)
		h, s := win.palette.hits, win.ui.surf
		on, off := h.switchSessions, h.switchSkills
		if p := image.Pt(on.Min.X+3, on.Min.Y+on.Dy()/2); !pxNear(img, p, s.Side, 2) {
			t.Errorf("%s: selected cell is %v, want %v", key, img.RGBAAt(p.X, p.Y), s.Side)
		}
		if p := image.Pt(off.Min.X+3, off.Min.Y+off.Dy()/2); !pxNear(img, p, s.Shell, 2) {
			t.Errorf("%s: track is %v, want %v", key, img.RGBAAt(p.X, p.Y), s.Shell)
		}
	}
}

func softTheme(t *testing.T, key string) theme.Theme {
	t.Helper()
	th, ok := theme.ByKey(key)
	if !ok {
		t.Fatal("no theme", key)
	}
	return th
}

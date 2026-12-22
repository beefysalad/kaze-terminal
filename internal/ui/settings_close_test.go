package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
)

var closeSizes = []image.Point{{X: 1200, Y: 800}, {X: 560, Y: 640}, {X: 1200, Y: 560}, {X: 420, Y: 400}}

// scrolledSheet lays section i out at size and scroll, settled.
func scrolledSheet(t *testing.T, win *window, r *input.Router, size image.Point, scroll int) {
	t.Helper()
	win.set.scroll = scroll
	sizedFrame(t, win, r, size.X, size.Y)
	sizedFrame(t, win, r, size.X, size.Y)
}

func TestSettingsCloseButtonStaysAtTheTopRight(t *testing.T) {
	for _, size := range closeSizes {
		for i, sec := range defaultSections() {
			win := sheetWindow(t, "midnight")
			win.opt.Config.Motion = "off"
			win.selectSection(i)
			r := &input.Router{}
			scrolledSheet(t, win, r, size, 0)
			home := win.set.closeBtn
			// At the right of the page's column, which a wide window caps and centres.
			right := min(win.set.sheet.Max.X, (win.set.sheet.Min.X+setMenuDp+win.set.sheet.Max.X+760)/2)
			if home.Dx() != 32 || home.Dy() != 32 || !home.In(win.set.sheet) || home.Max.X > right || home.Max.X < right-48 || home.Min.Y != win.set.sheet.Min.Y+22 {
				t.Fatalf("%v %s: close button %v in sheet %v", size, sec.title, home, win.set.sheet)
			}
			limit := win.set.scrollMax
			for s := 0; s <= limit; s += max(limit/40, 1) {
				scrolledSheet(t, win, r, size, s)
				if win.set.closeBtn != home {
					t.Fatalf("%v %s scrolled %d: button %v, want %v", size, sec.title, s, win.set.closeBtn, home)
				}
				for _, c := range win.set.controls {
					if c.rect.Intersect(win.set.pane).Overlaps(home) {
						t.Fatalf("%v %s scrolled %d: %s %v under the button %v", size, sec.title, s, c.id, c.rect, home)
					}
				}
			}
		}
	}
}

// Nothing of the page is painted behind or beside the button once the page has
// scrolled, and the button looks the same all the way.
func TestSettingsNoContentUnderTheCloseButton(t *testing.T) {
	for _, size := range closeSizes[:3] {
		for i, sec := range defaultSections() {
			win := sheetWindow(t, "washi")
			win.opt.Config.Motion = "off"
			win.selectSection(i)
			r := &input.Router{}
			scrolledSheet(t, win, r, size, 0)
			home := win.set.closeBtn
			first := frameShot(t, win, size, 1)
			limit := win.set.scrollMax
			for _, s := range []int{7, 20, 36, 60, 95, limit} {
				if s > limit {
					continue
				}
				win.set.scroll = s
				img := frameShot(t, win, size, 1)
				for y := home.Min.Y; y < home.Max.Y; y++ {
					for x := home.Min.X; x < home.Max.X; x++ {
						// The cross's edges antialias differently from frame to frame on
						// some renderers; everything else in the button is flat.
						tol := flatNoise
						if !flatPixel(first.RGBAAt(x, y), first.RGBAAt(home.Min.X+2, home.Min.Y+2)) {
							tol = renderNoise
						}
						if !nearPixel(img.RGBAAt(x, y), first.RGBAAt(x, y), tol) {
							t.Fatalf("%v %s scrolled %d: the button changed at %d,%d", size, sec.title, s, x, y)
						}
					}
				}
				if s < 36 {
					continue
				}
				bg := img.RGBAAt(home.Min.X-4, home.Min.Y+2)
				for y := home.Min.Y; y < home.Max.Y; y++ {
					for x := win.set.pane.Min.X; x < win.set.sheet.Max.X-2; x++ {
						if !image.Pt(x, y).In(home) && !flatPixel(img.RGBAAt(x, y), bg) && !onCorner(win, image.Pt(x, y)) {
							t.Fatalf("%v %s scrolled %d: page content at %d,%d beside the button %v", size, sec.title, s, x, y, home)
						}
					}
				}
			}
		}
	}
}

// onCorner is whether p is in the sheet's top right corner, where the backdrop shows.
func onCorner(win *window, p image.Point) bool {
	s := win.set.sheet
	return p.X >= s.Max.X-setSheetRadiusDp && p.Y < s.Min.Y+setSheetRadiusDp
}

func TestSettingsCloseButtonClosesWhenScrolled(t *testing.T) {
	win := sheetWindow(t, "midnight")
	r := &input.Router{}
	scrolledSheet(t, win, r, image.Pt(1200, 800), 200)
	b := win.set.closeBtn
	p := b.Min.Add(b.Size().Div(2))
	r.Queue(pressEv(p), releaseEv(p))
	sizedFrame(t, win, r, 1200, 800)
	if win.set.shown {
		t.Fatal("the pinned close button did not close the sheet")
	}
}

func TestSettingsWheelOverTheHeaderStillScrolls(t *testing.T) {
	win := sheetWindow(t, "midnight")
	r := &input.Router{}
	scrolledSheet(t, win, r, image.Pt(1200, 800), 100)
	b := win.set.closeBtn
	win.settingsPointer(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(float32(b.Min.X-100), float32(b.Min.Y+4)), Scroll: f32.Pt(0, 30)})
	if win.set.scroll != 130 {
		t.Fatalf("scroll %d, want 130", win.set.scroll)
	}
}

func TestSettingsKeyboardFocusStaysClearOfTheCloseButton(t *testing.T) {
	size := image.Pt(1200, 560)
	for i, sec := range defaultSections() {
		win := sheetWindow(t, "midnight")
		win.selectSection(i)
		r := &input.Router{}
		sizedFrame(t, win, r, size.X, size.Y)
		n := len(win.set.controls)
		for _, d := range []int{1, -1} {
			for range n + len(win.set.nav) + 1 {
				win.moveFocus(d)
				sizedFrame(t, win, r, size.X, size.Y)
				sizedFrame(t, win, r, size.X, size.Y)
				if f := win.set.focus; f >= 0 && f < len(win.set.controls) {
					if c := win.set.controls[f].rect; c.Min.Y < win.set.pane.Min.Y || c.Max.Y > win.set.pane.Max.Y {
						t.Fatalf("%s: focused %v outside %v", sec.title, c, win.set.pane)
					}
				}
			}
		}
	}
}

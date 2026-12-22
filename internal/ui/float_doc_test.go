package ui

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Soft redesign: documents and the empty view.

const softDocSrc = "# Plan\n\nSee [the notes](notes.md) and `panes.go`.\n\n## Steps\n\n```go\nfunc split() {}\n```\n\n| Key | Action |\n| --- | --- |\n| Cmd+D | split right |\n| Cmd+Shift+D | split down |\n\n> A quote.\n\n- [x] done\n- [ ] open\n\n## Later\n\nMore.\n"

func softDoc(t *testing.T, key string) (*window, *input.Router, *docView) {
	t.Helper()
	win, _ := sideWindow(t, true)
	win.applyTheme(softTheme(t, key))
	a := openIn(t, win, "")
	var r input.Router
	sizedFrame(t, win, &r, 1100, 700)
	d := win.openDoc(a.ID, writeDoc(t, t.TempDir(), "plan.md", softDocSrc))
	win.showDoc(d.id)
	sizedFrame(t, win, &r, 1100, 700)
	return win, &r, d
}

func TestSoftDocOutlineIsAShade(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r, _ := softDoc(t, key)
		img := shot(t, win, r, image.Pt(1100, 700))
		h, s := win.docs.hits, win.ui.surf
		out := h.outline
		if !pxNear(img, image.Pt(out.Min.X+out.Dx()/2, out.Max.Y-20), s.Hover, 2) {
			t.Errorf("%s: outline panel %v is not the hover shade", key, out)
		}
		if !pxNear(img, out.Min.Add(image.Pt(2, 2)), s.Sheet, 1) {
			t.Errorf("%s: outline panel %v is not rounded inside the sheet", key, out)
		}
		for x := out.Max.X; x < out.Max.X+20; x++ {
			if p := image.Pt(x, out.Min.Y+out.Dy()/2); !pxNear(img, p, s.Sheet, 2) {
				t.Errorf("%s: a divider at %v: %v", key, p, img.RGBAAt(p.X, p.Y))
				break
			}
		}
		sel := h.heads[0].rect
		if p := image.Pt(sel.Min.X+3, sel.Min.Y+sel.Dy()/2); !pxNear(img, p, s.Lift, 2) {
			t.Errorf("%s: current heading is %v, want %v", key, img.RGBAAt(p.X, p.Y), s.Lift)
		}
		if pxNear(img, sel.Min, s.Lift, 1) || !sel.In(out) {
			t.Errorf("%s: current heading %v has no rounded corner", key, sel)
		}
	}
}

// Tables keep a filled head and level separators; no grid.
func TestSoftDocTableHasNoGrid(t *testing.T) {
	_, _, d := softDoc(t, "midnight")
	rows := 0
	for _, b := range d.lay.boxes {
		if b.kind == boxTableLine {
			rows++
			if b.r.Dy() != 1 {
				t.Fatalf("an upright table line %v", b.r)
			}
		}
	}
	if rows != 3 || d.lay.code != 10 {
		t.Fatalf("%d row lines (want 3), code radius %d (want 10)", rows, d.lay.code)
	}
}

func TestSoftDocInksReadInEveryTheme(t *testing.T) {
	for _, th := range theme.All() {
		win, _ := sideWindow(t, false)
		win.applyTheme(th)
		code := mix(win.pal.BG, win.pal.FG, .07)
		for _, c := range []struct {
			name string
			role docRole
		}{{"muted", roleMuted}, {"link", roleLink}, {"body", roleBody}} {
			for _, bg := range []struct {
				name string
				col  bool
			}{{"sheet", false}, {"code", true}} {
				under := win.pal.BG
				if bg.col {
					under = code
				}
				if r := contrast(win.docColor(c.role), under); r < 4.5 {
					t.Errorf("%s: %s on %s %.2f:1", th.Key, c.name, bg.name, r)
				}
			}
		}
		k := win.ui.inks
		for name, r := range map[string]float64{
			"outline":         contrast(k.hover.muted, win.ui.surf.Hover),
			"current heading": contrast(k.lift.text, win.ui.surf.Lift),
		} {
			if r < 4.5 {
				t.Errorf("%s: %s %.2f:1", th.Key, name, r)
			}
		}
	}
}

func TestSoftEmptyViewButtonIsTheMainAction(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, _ := sideWindow(t, true)
		win.applyTheme(softTheme(t, key))
		var r input.Router
		size := image.Pt(1000, 700)
		img := shot(t, win, &r, size)
		b := win.empty.button
		if b.Empty() {
			t.Fatal("no button")
		}
		p := image.Pt(b.Min.X+5, b.Min.Y+b.Dy()/2)
		if !pxNear(img, p, win.ui.bars.primary.fill, 2) {
			t.Errorf("%s: New session is %v, want %v", key, img.RGBAAt(p.X, p.Y), win.ui.bars.primary.fill)
		}
		if pxNear(img, b.Min.Add(image.Pt(2, 2)), win.ui.bars.primary.fill, 60) {
			t.Errorf("%s: no rounded corner: %v", key, img.RGBAAt(b.Min.X+2, b.Min.Y+2))
		}
	}
}

// A dock tab's close button has the strip's hover fill.
func TestSoftDockCloseHover(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r, _ := softDock(t, key, "running")
		tab := win.dock.hits.tabs[0]
		move := func(p image.Point) {
			r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(p)})
			sizedFrame(t, win, r, softSize.X, softSize.Y)
		}
		p := image.Pt(tab.close.Min.X+2, tab.close.Min.Y+tab.close.Dy()/2)
		move(centre(tab.rect))
		off := shot(t, win, r, softSize).RGBAAt(p.X, p.Y)
		before := win.dock.redraws
		move(centre(tab.close))
		if win.dock.redraws != before+1 {
			t.Errorf("%s: %d redraws moving onto the close button", key, win.dock.redraws-before)
		}
		want := mix(win.ui.surf.Lift, win.ui.th.ActiveFG, 0.10) // the shown tab's fill, lifted
		img := shot(t, win, r, softSize)
		if !pxNear(img, p, want, 2) {
			t.Errorf("%s: close button %v, want %v (was %v)", key, img.RGBAAt(p.X, p.Y), want, off)
		}
	}
}

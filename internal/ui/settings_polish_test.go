package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

// editMagenta opens the editor with every tab of its draft magenta.
func editMagenta(win *window) {
	win.activate("ws.edit", 0)
	for _, t := range win.wsp.draft.tabs {
		t.color = "magenta"
	}
}

// frameShot draws one frame of win with no clock, so nothing animates, and
// renders it.
func frameShot(t *testing.T, win *window, size image.Point, scale float32) *image.RGBA {
	t.Helper()
	gtx := pageContext(size.X, size.Y)
	gtx.Metric = unit.Metric{PxPerDp: scale, PxPerSp: scale}
	if err := win.frame(gtx); err != nil {
		t.Fatal(err)
	}
	return renderImage(t, gtx.Ops, size)
}

// wsSheet is a settings sheet on the Workspaces page with a saved workspace
// whose first tab is magenta.
func wsSheet(t *testing.T, key string) *window {
	t.Helper()
	src := newWSPage(t).win
	saved, err := os.ReadFile(workspaces.Path(src.cfgPath))
	if err != nil {
		t.Fatal(err)
	}
	win := sheetWindow(t, key)
	win.selectSection(wsIndex(t))
	p := workspaces.Path(win.cfgPath)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, saved, 0o600); err != nil {
		t.Fatal(err)
	}
	win.loadWorkspaces()
	for i := range win.wsp.doc.Workspaces {
		for j := range win.wsp.doc.Workspaces[i].Tabs {
			win.wsp.doc.Workspaces[i].Tabs[j].Color = "magenta"
		}
	}
	return win
}

func inked(a color.RGBA, b color.NRGBA) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R)+d(a.G, b.G)+d(a.B, b.B) < 60
}

// blobs are the bounding boxes of the separate patches of col inside r.
func blobs(img *image.RGBA, r image.Rectangle, col color.NRGBA) []image.Rectangle {
	r = r.Intersect(img.Rect)
	seen := map[image.Point]bool{}
	var out []image.Rectangle
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			at := image.Pt(x, y)
			if seen[at] || !inked(img.RGBAAt(x, y), col) {
				continue
			}
			box := image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}
			todo := []image.Point{at}
			seen[at] = true
			for len(todo) > 0 {
				p := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				box = box.Union(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))})
				for _, d := range []image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
					if n := p.Add(d); n.In(r) && !seen[n] && inked(img.RGBAAt(n.X, n.Y), col) {
						seen[n] = true
						todo = append(todo, n)
					}
				}
			}
			out = append(out, box)
		}
	}
	return out
}

func TestSettingsDialogDimsThePageInsideTheSheet(t *testing.T) {
	for _, key := range []string{"washi", "midnight"} {
		win := wsSheet(t, key)
		size := image.Pt(1200, 800)
		before := frameShot(t, win, size, 1)
		win.activate("ws.delete", 0)
		if !win.dialogShown() {
			t.Fatal("no dialog")
		}
		after := frameShot(t, win, size, 1)
		sheet := win.set.sheet
		at := image.Pt(sheet.Max.X-40, sheet.Max.Y-12)
		lum := func(c color.RGBA) int { return int(c.R) + int(c.G) + int(c.B) }
		was, is := lum(before.RGBAAt(at.X, at.Y)), lum(after.RGBAAt(at.X, at.Y))
		if is*100 > was*85 {
			t.Errorf("%s: the page behind the dialog went from %d to %d, not dimmed", key, was, is)
		}
		// Nothing of the dim shows outside the sheet's rounded corners.
		for _, p := range []image.Point{
			sheet.Min.Add(image.Pt(2, 2)), {X: sheet.Max.X - 3, Y: sheet.Min.Y + 2},
			{X: sheet.Min.X + 2, Y: sheet.Max.Y - 3}, sheet.Max.Sub(image.Pt(3, 3)),
		} {
			if !flatPixel(before.RGBAAt(p.X, p.Y), after.RGBAAt(p.X, p.Y)) {
				t.Errorf("%s: the dim reaches the corner at %v", key, p)
			}
		}
	}
}

func TestSettingsEditorColourMarkBelongsToItsCard(t *testing.T) {
	for _, size := range []image.Point{{X: 1200, Y: 800}, {X: 560, Y: 640}} {
		win := wsSheet(t, "washi")
		editMagenta(win)
		img := frameShot(t, win, size, 1)
		items := controlsOf(win, "ws.sel")
		if len(items) == 0 {
			t.Fatal("no tab list")
		}
		// The tab's card: the first below the name card that is not the list.
		i := slices.IndexFunc(win.set.cards, func(c image.Rectangle) bool {
			return c.Min.Y >= items[0].rect.Min.Y-1
		})
		if i < 0 {
			t.Fatalf("no tab card in %v", win.set.cards)
		}
		card := win.set.cards[i]
		// Everything of the editor but the list and its dots.
		area := image.Rect(items[0].rect.Max.X, card.Min.Y, win.set.pane.Max.X, win.set.pane.Max.Y)
		if size.X < 900 {
			area = image.Rect(win.set.pane.Min.X, card.Min.Y, win.set.pane.Max.X, win.set.pane.Max.Y)
		}
		got := blobs(img, area, win.ui.memberColor("magenta"))
		if len(got) != 1 {
			t.Fatalf("%v: colour marks %v", size, got)
		}
		m := got[0]
		if !m.In(card) || m.Min.X < card.Min.X+4 || m.Dy() > 32 || m.Dy() < 16 || m.Dx() < 3 {
			t.Errorf("%v: mark %v in card %v", size, m, card)
		}
	}
}

func TestSettingsDotsAreCircles(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		for _, edit := range []bool{false, true} {
			win := wsSheet(t, "washi")
			size := image.Pt(1600, 1200)
			id := "ws.toggle"
			if edit {
				editMagenta(win)
				id = "ws.sel"
			}
			frameShot(t, win, size, scale)
			img := frameShot(t, win, size, scale)
			cs := controlsOf(win, id)
			if len(cs) == 0 {
				t.Fatal("no", id)
			}
			r := cs[0].rect
			if edit {
				r.Max.X = r.Min.X + int(24*scale) // the dot's column
			}
			dots := blobs(img, r, win.ui.memberColor("magenta"))
			if len(dots) == 0 {
				t.Fatalf("scale %v, editing %v: no dot", scale, edit)
			}
			for _, d := range dots {
				if d.Dx() != d.Dy() {
					t.Errorf("scale %v, editing %v: dot %v is %dx%d", scale, edit, d, d.Dx(), d.Dy())
				}
			}
		}
	}
}

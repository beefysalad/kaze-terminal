package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"
)

// Soft redesign: the agents board.

var boardSize = image.Pt(1400, 860)

func softBoard(t *testing.T, key, state string) (*window, *input.Router) {
	t.Helper()
	win, _, r, a, b, _, _ := memberWindow(t)
	win.applyTheme(softTheme(t, key))
	x := "running"
	if state == "report" {
		x = "report"
	}
	k := boardScene(t, win, a.ID, b.ID, x)
	twoFrames(t, win, r)
	win.openBoard(0)
	win.boardSelect(k)
	sizedFrame(t, win, r, boardSize.X, boardSize.Y)
	return win, r
}

func TestSoftBoard(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r := softBoard(t, key, "running")
		img := shot(t, win, r, boardSize)
		b, ink, sheet := &win.board, win.boardInk(), win.ui.surf.Sheet
		if ink.bg != sheet || ink.card != win.ui.surf.Hover {
			t.Errorf("%s: board %v card %v, want the sheet and hover shades", key, ink.bg, ink.card)
		}
		card := b.cardHits[0].rect
		if !pxNear(img, card.Min.Add(image.Pt(3, 3)), sheet, 1) {
			t.Errorf("%s: the group card's corner is not rounded at 14: %v", key, img.RGBAAt(card.Min.X+3, card.Min.Y+3))
		}
		var sel image.Rectangle
		for _, h := range b.rows {
			if h.row.key == b.sel && !h.row.session {
				sel = h.rect
			}
		}
		if sel.Empty() {
			t.Fatalf("%s: no selected row", key)
		}
		// A filled, rounded row inside its card; no bar at its edge.
		for name, p := range map[string]image.Point{
			"left end": {sel.Min.X + 2, sel.Min.Y + sel.Dy()/2},
			"top":      {sel.Min.X + sel.Dx()/2, sel.Min.Y + 2},
		} {
			if !pxNear(img, p, ink.raised, 2) {
				t.Errorf("%s: selected row's %s is %v, want %v", key, name, img.RGBAAt(p.X, p.Y), ink.raised)
			}
		}
		// The preview is a filled card, parted from the list by space.
		pr := b.preview
		if !pxNear(img, image.Pt(pr.Min.X+pr.Dx()/2, pr.Min.Y+4), ink.card, 2) || !pxNear(img, pr.Min.Add(image.Pt(3, 3)), sheet, 1) {
			t.Errorf("%s: preview %v is not a rounded card", key, pr)
		}
		for x := card.Max.X + 1; x < pr.Min.X; x++ {
			if p := image.Pt(x, pr.Min.Y+pr.Dy()/2); !pxNear(img, p, sheet, 2) {
				t.Errorf("%s: something between the list and the preview at %v: %v", key, p, img.RGBAAt(p.X, p.Y))
				break
			}
		}
		if p := image.Pt(b.openIn.Min.X+4, b.openIn.Min.Y+b.openIn.Dy()/2); !pxNear(img, p, ink.priBG, 2) || b.openIn.Dy() != 30 {
			t.Errorf("%s: Open in session %v is %v", key, b.openIn, img.RGBAAt(p.X, p.Y))
		}
	}
}

func TestSoftBoardDrawsNoSymbolsOrCapitals(t *testing.T) {
	for _, state := range []string{"running", "report"} {
		win, r := softBoard(t, "midnight", state)
		win.board.tab = win.mgr.Active().ID // the token
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(centre(win.board.rows[0].rect))})
		twoFrames(t, win, r)
		sizedFrame(t, win, r, boardSize.X, boardSize.Y)
		for _, s := range win.board.texts {
			for _, bad := range []string{"×", "✓", "›", "NEEDS YOU", "RUNNING", "DONE", "REPORT"} {
				if strings.Contains(s, bad) {
					t.Errorf("%s: %q holds %q", state, s, bad)
				}
			}
		}
	}
}

// In a narrow board the hooks hint's button goes under the words, not off the
// sheet where it cannot be pressed.
func TestSoftBoardHintButtonStaysInNarrowBoard(t *testing.T) {
	win, _ := boardWindow(t)
	win.openBoard(0)
	area := image.Rect(260, 48, 510, 600)
	win.drawBoard(pageContext(520, 600), area)
	if !win.board.missing {
		t.Skip("the fixture has the hooks")
	}
	if b := win.board.setup; b.Empty() || !b.In(area) {
		t.Fatalf("set up button %v outside the board %v", b, area)
	}
}

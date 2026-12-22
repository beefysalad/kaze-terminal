package ui

import (
	"image"
	"strings"
	"testing"
)

// Soft redesign: the alert cards.

func TestSoftAlertCard(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, r := cardScene(t, key, "stack")
		img := shot(t, win, r, image.Pt(1100, 800))
		if len(win.ui.toastHits) == 0 {
			t.Fatal("no card drawn")
		}
		card := win.ui.toastHits[0].rect // the newest
		if card.Dx() != 380 {
			t.Errorf("%s: card %d wide", key, card.Dx())
		}
		ink := win.cardInk()
		// Radius 16: 3 px in from the corner is outside the curve.
		if pxNear(img, card.Min.Add(image.Pt(3, 3)), ink.bg, 1) {
			t.Errorf("%s: the card's corner is not rounded at 16", key)
		}
		var open, status image.Rectangle
		for _, x := range win.alerts.texts {
			if !x.r.In(card) {
				continue
			}
			switch {
			case x.s == "Open session":
				open = x.r
			case strings.HasPrefix(x.s, "Run finished"):
				status = x.r
			}
		}
		if open.Empty() || status.Empty() {
			t.Fatalf("%s: texts %v", key, cardTexts(win))
		}
		// A raised button, 32 high, round the words; no line above it.
		mid := open.Min.Y + open.Dy()/2
		for name, p := range map[string]image.Point{
			"left of the words": {open.Min.X - 8, mid},
			"above the words":   {open.Min.X + 4, mid - 14},
		} {
			if !pxNear(img, p, ink.raised, 2) {
				t.Errorf("%s: %s is %v, want the button's %v", key, name, img.RGBAAt(p.X, p.Y), ink.raised)
			}
		}
		for y := status.Max.Y; y < mid-16; y++ {
			if p := image.Pt(card.Max.X-60, y); !pxNear(img, p, ink.bg, 2) {
				t.Errorf("%s: something parts the status from the button at %v: %v", key, p, img.RGBAAt(p.X, p.Y))
				break
			}
		}
		// The key caps sit on the button's row.
		for _, x := range win.alerts.texts {
			if x.s == "J" && (x.r.Min.Y+x.r.Dy()/2-mid < -2 || x.r.Min.Y+x.r.Dy()/2-mid > 2) {
				t.Errorf("%s: cap %v off the button's row %d", key, x.r, mid)
			}
		}
	}
}

func TestSoftAlertCardDrawsNoSymbols(t *testing.T) {
	win, r := cardScene(t, "midnight", "stack")
	shot(t, win, r, image.Pt(1100, 800))
	all := strings.Join(cardTexts(win), "\n")
	for _, bad := range []string{"×", "✓", "⎇"} {
		if strings.Contains(all, bad) {
			t.Errorf("symbol %q drawn as text: %q", bad, all)
		}
	}
	if !strings.Contains(all, "fix/md-links") {
		t.Errorf("no branch in %q", all)
	}
}

package ui

import (
	"image"
	"testing"
)

// The settings sidebar footer draws the approved folded K from the lockup's vector
// mark, 22dp tall, just before "kaze <version>".
func TestSettingsFooterDrawsTheVectorMark(t *testing.T) {
	win, _ := alertWindow(t, 1)
	win.openSettings()
	win.drawSettings(pageContext(800, 600), image.Rect(0, 38, 800, 576))
	m := win.set.footMark
	if m.Empty() || m.Dy() != 22 {
		t.Fatalf("footer mark %v, want a 22-tall box", m)
	}
	if m.Max.Y > 576 || m.Min.Y < 38+576/2 {
		t.Fatalf("footer mark %v is not at the bottom of the sidebar", m)
	}
}

// The lockup is the approved SVG's mark (a shape per shade, the middle one
// under the others) and wordmark (four letters), read once into the SVG's own coordinates.
func TestLockupShapesMatchTheSVG(t *testing.T) {
	lk := lockupShapes()
	if len(lk.mark) != 3 || len(lk.word) != 4 {
		t.Fatalf("mark %d shapes, word %d, want 3 and 4", len(lk.mark), len(lk.word))
	}
	if got := []markTone{lk.mark[0].tone, lk.mark[1].tone, lk.mark[2].tone}; got[0] != toneMid || got[1] != toneLo || got[2] != toneHi {
		t.Errorf("shades %v, want the middle one first, then dark and light", got)
	}
	mb, wb := lk.markBounds, lk.wordBounds
	if !nearF(mb.Min.X, 6) || !nearF(mb.Min.Y, 4) || !nearF(mb.Max.X, 62) || !nearF(mb.Max.Y, 60) {
		t.Errorf("mark bounds %v, want about (6,4)-(62,60)", mb)
	}
	if !nearF(wb.Min.X, 81) || !nearF(wb.Max.X, 239) {
		t.Errorf("word x %v..%v, want about 81..239", wb.Min.X, wb.Max.X)
	}
	if lockupShapes().mark[0].segs[0] != lk.mark[0].segs[0] {
		t.Error("parsed twice with different results")
	}
}

// At 20 px and under the K is the hand-tuned small drawing.
func TestSmallMarkUsesTheTunedDrawing(t *testing.T) {
	lk := lockupShapes()
	small, _ := lk.markFor(18)
	big, _ := lk.markFor(22)
	if len(small) != 3 || len(big) != 3 {
		t.Fatalf("shapes: small %d, big %d, want 3 and 3", len(small), len(big))
	}
	same := len(small[0].segs) == len(big[0].segs)
	for i := 0; same && i < len(small[0].segs); i++ {
		same = small[0].segs[i] == big[0].segs[i]
	}
	if same {
		t.Error("18 px and 22 px draw the same shape")
	}
}

func nearF(a, b float32) bool { return a-b < 1 && b-a < 1 }

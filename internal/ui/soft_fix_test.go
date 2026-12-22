package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Fixes from the soft redesign's review.

// Settings and the palette dim the window by the same amount.
func TestSettingsDimsAsMuchAsThePalette(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		m := motionWindow(t, key)
		openIn(t, m.win, "")
		m.size = image.Pt(1200, 800)
		m.win.wantFocus = true
		m.settle(t)
		m.win.openPalette()
		m.settle(t)
		pal := m.shot(t).RGBAAt(5, 300)
		m.win.closePalette()
		m.settle(t)
		m.win.openSettings()
		m.settle(t)
		if got := m.shot(t).RGBAAt(5, 300); got != pal {
			t.Errorf("%s: behind Settings %v, behind the palette %v", key, got, pal)
		}
	}
}

func TestMotionHasItsOwnSection(t *testing.T) {
	win := sheetWindow(t, "midnight")
	var under []string
	heading := ""
	for _, r := range appearanceRows(win) {
		if r.heading != "" {
			heading = r.heading
			under = append(under, "# "+heading)
			continue
		}
		if heading == "Sidebar" || heading == "Motion" {
			under = append(under, r.label)
		}
	}
	want := []string{"# Sidebar", "Animated status", "Side", "Width", "# Motion", "Motion"}
	got := under[max(0, slices.Index(under, "# Sidebar")):]
	if !slices.Equal(got, want) {
		t.Errorf("sections %v, want %v", got, want)
	}
}

func TestAnUnpaintedCardTakesNoClicks(t *testing.T) {
	m, b := cardRig(t)
	bare := m.shot(t)
	m.alert(b)
	m.frame(t, time.Second)
	corner := image.Rect(600, 400, 1000, 660) // where the card goes
	first := m.shot(t)
	if n, at := samePixels(bare.SubImage(corner).(*image.RGBA), first.SubImage(corner).(*image.RGBA)); n != 0 {
		t.Fatalf("the first frame already paints %d pixels of the card, first %v", n, at)
	}
	if n := len(m.win.ui.toastHits); n != 0 {
		t.Fatalf("an invisible card has %d hit areas", n)
	}
	if !m.asks() {
		t.Fatal("no frame asked for, so the card never takes clicks")
	}
	m.frame(t, 16*ms)
	if n := len(m.win.ui.toastHits); n != 1 {
		t.Fatalf("a painted card has %d hit areas, want 1", n)
	}
}

func TestACardWithoutMotionTakesClicksAtOnce(t *testing.T) {
	m, b := cardRig(t)
	m.win.opt.Config.Motion = "off"
	m.settle(t)
	m.alert(b)
	m.frame(t, time.Second)
	if n := len(m.win.ui.toastHits); n != 1 {
		t.Fatalf("%d hit areas on the first frame, want 1", n)
	}
}

// A leaving settings sheet is a picture: no cursor or event area of its fields
// stays behind.
func TestLeavingSettingsSheetHasNoCursorAreas(t *testing.T) {
	m := motionWindow(t, "midnight")
	m.size = image.Pt(1200, 800)
	m.settle(t)
	m.win.openSettings()
	m.win.selectSection(3) // Shortcuts, which has a search field
	m.settle(t)
	var field image.Rectangle
	for _, c := range m.win.set.controls {
		if c.kind == ctlText {
			field = c.rect
		}
	}
	if field.Empty() {
		t.Fatal("no search field")
	}
	p := centre(field)
	move := func() pointer.Cursor {
		m.r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(p)})
		m.frame(t, 0)
		return m.r.Cursor()
	}
	if got := move(); got != pointer.CursorText {
		t.Fatalf("over the open field the cursor is %v", got)
	}
	m.r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	m.frame(t, sms)
	m.frame(t, 20*sms)
	if m.win.set.shown || !m.asks() {
		t.Fatalf("shown %v, asks %v: not mid fade", m.win.set.shown, m.asks())
	}
	if got := move(); got == pointer.CursorText {
		t.Error("the leaving field still sets the text cursor")
	}
	if len(m.win.set.fields) != 0 || len(m.win.set.controls) != 0 || len(m.win.set.nav) != 0 {
		t.Errorf("the picture left %d fields, %d controls, %d menu items", len(m.win.set.fields), len(m.win.set.controls), len(m.win.set.nav))
	}
}

func TestPageColoursAreTheSheets(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		if got, want := c.pageColors(), settingsInkFor(c.th, c.surf).col; got != want {
			t.Errorf("%s: %+v, want %+v", th.Key, got, want)
		}
	}
}

func TestShortcutCapsLookLikeEveryOtherCap(t *testing.T) {
	win := sheetWindow(t, "midnight")
	g := pageContext(800, 600)
	p := &page{gtx: g, c: win.ui, st: &win.set, col: win.ui.pageColors()}
	for _, k := range []string{"K", "Shift", "+"} {
		_, want := win.ui.keyCap(g, k)
		if _, got := p.keyCap(k); got != want {
			t.Errorf("%q: the Shortcuts cap is %v, elsewhere %v", k, got, want)
		}
	}
}

// A cap's edge shows where caps are drawn: on a Settings card and on a popover.
// On a light theme its fill is all but the card's shade, so the edge carries it.
func TestKeyCapEdgeShowsOnCardsAndPopovers(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		for what, bg := range map[string]color.NRGBA{"card": c.surf.Hover, "popover": c.th.ToastBG} {
			if got := contrast(c.bars.capLine, bg); got < 1.1 {
				t.Errorf("%s: cap edge %.3f on a %s", th.Key, got, what)
			}
		}
	}
}

// A leaving sheet's field looks like the open one: same text in the same font.
func TestStillFieldLooksLikeTheLiveOne(t *testing.T) {
	win := sheetWindow(t, "midnight")
	win.selectSection(3) // Shortcuts, whose search field shows a placeholder
	shot := func(still bool) (*image.RGBA, image.Rectangle) {
		win.set.still = still
		defer func() { win.set.still = false }()
		g := pageContext(1100, 700)
		win.drawSettings(g, image.Rect(0, 0, 1100, 700))
		for _, c := range win.set.controls {
			if c.kind == ctlText {
				return renderImage(t, g.Ops, image.Pt(1100, 700)), c.rect
			}
		}
		if !still {
			t.Fatal("no search field")
		}
		return renderImage(t, g.Ops, image.Pt(1100, 700)), image.Rectangle{}
	}
	live, field := shot(false)
	still, _ := shot(true)
	// samePixels leaves the bottom statusDp rows out, so the crop goes further down.
	crop := field.Inset(3)
	crop.Max.Y += statusDp
	if n, at := samePixels(live.SubImage(crop).(*image.RGBA), still.SubImage(crop).(*image.RGBA)); n != 0 {
		t.Errorf("%d pixels differ in the field, first %v", n, at)
	}
}

package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"gioui.org/font"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Soft redesign, Settings. Sizes are dp at the test pages' 1x scale, from
// docs/design/soft-redesign-mockup.html.

func TestSoftSettingsInkReadsInEveryTheme(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		k := settingsInkFor(c.th, c.surf)
		s := c.surf
		check := func(what string, fg color.NRGBA, bgs ...color.NRGBA) {
			t.Helper()
			for _, bg := range bgs {
				if got := contrast(fg, bg); got < 4.5 || fg.A != 0xff {
					t.Errorf("%s: %s %v on %v is %.2f", th.Key, what, fg, bg, got)
				}
			}
		}
		text := []color.NRGBA{s.Shell, s.Sheet, s.Hover, c.th.ToastBG}
		check("title", k.col.title, append(text, s.Side, s.Lift)...)
		check("body", k.col.fg, text...)
		check("muted", k.muted, text...)
		check("page muted", k.col.muted, text...)
		check("dim", k.col.dim, text...)
		check("muted on lift", k.muted, s.Lift, s.Side)
		check("command", k.code, s.Hover)
		check("error", k.err, s.Sheet, s.Hover, c.th.ToastBG)
		check("segment", k.segOff, k.track)
		check("selected segment", k.segOn, k.sel)
		check("placeholder", k.placeholder, k.track)
		check("field", k.fieldInk, k.track)
		for name, ink := range map[string]pillInk{
			"plain button": k.plain, "primary button": k.primary, "danger button": k.danger,
			"disabled button": k.dead, "disabled primary": k.deadPrimary, "solid button": k.solid, "popover button": k.onPop, "confirm strip": k.strip, "command": {s.Shell, k.code},
			"ok pill": k.ok, "warn pill": k.warn, "run pill": k.run, "off pill": k.off, "bad pill": k.bad,
		} {
			check(name, ink.text, ink.fill)
		}
		if k.dead.text == k.plain.text {
			t.Errorf("%s: a disabled button's label looks like a live one", th.Key)
		}
		if k.col.bg != s.Sheet || k.col.nav != s.Shell || k.col.card != s.Hover || k.col.raised != s.Lift || k.sel != s.Side {
			t.Errorf("%s: surfaces not used", th.Key)
		}
	}
}

func TestSoftSettingsInkIsWorkedOutOncePerTheme(t *testing.T) {
	c := newChrome()
	st := &settingsState{}
	first := st.inkFor(c)
	if first.col.bg != c.surf.Sheet {
		t.Fatalf("pane %v, want the sheet %v", first.col.bg, c.surf.Sheet)
	}
	if n := testing.AllocsPerRun(10, func() { st.inkFor(c) }); n != 0 {
		t.Errorf("%v allocations for an unchanged theme", n)
	}
	th, _ := theme.ByKey("washi")
	c.setTheme(th)
	if got := st.inkFor(c).col.bg; got != c.surf.Sheet {
		t.Errorf("after a theme change: %v, want %v", got, c.surf.Sheet)
	}
}

// softSheet is a settings sheet showing section i, laid out at w by h.
func softSheet(t *testing.T, key string, i, w, h int) (*window, *input.Router) {
	t.Helper()
	win := sheetWindow(t, key)
	win.selectSection(i)
	r := &input.Router{}
	sizedFrame(t, win, r, w, h)
	sizedFrame(t, win, r, w, h)
	return win, r
}

func TestSoftSettingsMenu(t *testing.T) {
	win, _ := softSheet(t, "midnight", 0, 1200, 800)
	x := win.set.sheet.Min.X
	for i, n := range win.set.nav {
		if n.rect.Min.X != x+10 || n.rect.Dx() != 192 || n.rect.Dy() != 38 {
			t.Errorf("menu item %d is %v in sheet %v", i, n.rect, win.set.sheet)
		}
	}
	if win.set.pane.Min.X != x+212 {
		t.Errorf("pane starts at %d, want %d", win.set.pane.Min.X, x+212)
	}
}

func TestSoftSettingsControlSizes(t *testing.T) {
	win, _ := alertWindow(t, 1)
	win.set.sections = []settingsSection{{title: "Kit", rows: func(*window) []settingRow {
		return []settingRow{
			{label: "Switch", ctrls: []ctrl{{kind: ctlToggle, id: "t"}}},
			{label: "Button", ctrls: []ctrl{{kind: ctlButton, id: "b", text: "Test"}}},
			{label: "Segments", ctrls: []ctrl{{kind: ctlSegmented, id: "s", options: []string{"3s", "Until seen"}}}},
			{label: "Stepper", ctrls: []ctrl{{kind: ctlStepper, id: "n", min: 8, max: 32, value: 14}}},
			{label: "Field", ctrls: []ctrl{{kind: ctlText, id: "f", err: ""}}},
		}
	}}}
	win.openSettings()
	win.drawSettings(pageContext(1100, 700), pageRect)
	want := map[string]image.Point{"t": {40, 24}, "b": {0, 32}, "s": {0, 28}, "n": {34, 34}, "f": {240, 32}}
	for id, size := range want {
		cs := controlsOf(win, id)
		if len(cs) == 0 {
			t.Fatalf("no control %q", id)
		}
		for _, c := range cs {
			if size.X != 0 && c.rect.Dx() != size.X || c.rect.Dy() != size.Y {
				t.Errorf("%s is %v, want %v", id, c.rect.Size(), size)
			}
		}
	}
	if s := controlsOf(win, "s"); s[0].rect.Dx() != s[1].rect.Dx() {
		t.Errorf("segmented cells differ: %v %v", s[0].rect, s[1].rect)
	}
	// One card of five 60 dp rows, with a separator between rows only.
	if len(win.set.cards) != 1 || win.set.cards[0].Dy() != 5*60 {
		t.Errorf("cards %v, want one 300 high", win.set.cards)
	}
}

func TestSoftSettingsSwatchesFivePerRow(t *testing.T) {
	win, _ := softSheet(t, "midnight", 0, 1200, 800)
	cs := controlsOf(win, "theme")
	if len(cs) != len(theme.All()) {
		t.Fatalf("%d swatches", len(cs))
	}
	for i, c := range cs[:5] {
		if c.rect.Min.Y != cs[0].rect.Min.Y || c.rect.Dx() < 108 {
			t.Errorf("swatch %d %v, first %v", i, c.rect, cs[0].rect)
		}
	}
	if cs[5].rect.Min.Y <= cs[0].rect.Min.Y {
		t.Errorf("sixth swatch %v did not wrap", cs[5].rect)
	}
}

// softPages lays out every page and editor state and passes each one's texts on.
func softPages(t *testing.T, f func(name string, texts []string)) {
	t.Helper()
	win := sheetWindow(t, "midnight")
	for i, sec := range defaultSections() {
		win.selectSection(i)
		win.drawSettings(pageContext(1100, 3000), image.Rect(0, 0, 1100, 3000))
		f(sec.title, win.set.texts)
	}
	ws := newWSPage(t)
	ws.press("ws.toggle", 0)
	f("open workspace", ws.win.set.texts)
	ws.press("ws.edit", 0)
	f("editor", ws.win.set.texts)
}

func TestSoftSettingsLabelsAndSymbols(t *testing.T) {
	seen := map[string]bool{}
	softPages(t, func(name string, texts []string) {
		for _, s := range texts {
			seen[s] = true
			if strings.ContainsAny(s, "⌄⌃›‹▸▾▴⏸✓✕×⑂←↑↓−↺") {
				t.Errorf("%s drew a symbol: %q", name, s)
			}
		}
	})
	for _, want := range []string{"Theme", "Text", "Cursor", "Sidebar", "Kaze", "Alerts", "Status bar", "Sessions", "Command line"} {
		if !seen[want] {
			t.Errorf("no sentence-case label %q", want)
		}
		if up := strings.ToUpper(want); seen[up] {
			t.Errorf("still drawn in capitals: %q", up)
		}
	}
}

func TestSoftSettingsCloseButton(t *testing.T) {
	win, _ := softSheet(t, "midnight", 0, 1200, 800)
	b := win.set.closeBtn
	if b.Dx() != 32 || b.Dy() != 32 || !b.In(win.set.pane) || b.Max.X < win.set.pane.Max.X-40 {
		t.Fatalf("close button %v in pane %v", b, win.set.pane)
	}
	if slices.ContainsFunc(win.set.controls, func(c control) bool { return c.rect.Overlaps(b) }) {
		t.Fatalf("close button %v overlaps a control", b)
	}
	win.settingsPointer(pressAt(center(b)))
	if win.set.shown {
		t.Fatal("close button left the sheet shown")
	}
}

func TestSoftSettingsCloseButtonClearsHeadingActions(t *testing.T) {
	for i, sec := range defaultSections() {
		win, _ := softSheet(t, "midnight", i, 1200, 800)
		for _, c := range win.set.controls {
			if c.rect.Overlaps(win.set.closeBtn) {
				t.Errorf("%s: %s %v under the close button %v", sec.title, c.id, c.rect, win.set.closeBtn)
			}
		}
	}
}

// softShot renders one frame of win headlessly.
func softSettingsShot(t *testing.T, win *window, w, h int) *image.RGBA {
	t.Helper()
	g := pageContext(w, h)
	if err := win.frame(g); err != nil {
		t.Fatal(err)
	}
	gpu, err := headless.NewWindow(w, h)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	if err := gpu.Frame(g.Ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := gpu.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func TestSoftSettingsFillsAndNoOutlines(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		win, _ := softSheet(t, key, 0, 1200, 800)
		win.set.pointerFocus = true
		img := softSettingsShot(t, win, 1200, 800)
		s, sheet, nav := win.ui.surf, win.set.sheet, win.set.nav[0].rect
		card := win.set.cards[0].Sub(image.Pt(0, win.set.scroll))
		for what, p := range map[string]struct {
			at   image.Point
			want color.NRGBA
		}{
			"menu shell":         {image.Pt(sheet.Min.X+4, sheet.Min.Y+300), s.Shell},
			"selected item edge": {image.Pt(nav.Min.X, nav.Min.Y+19), s.Side},
			"selected item":      {image.Pt(nav.Max.X-20, nav.Min.Y+19), s.Side},
			"pane":               {image.Pt(win.set.pane.Min.X+4, sheet.Min.Y+300), s.Sheet},
			"card edge":          {image.Pt(card.Min.X, card.Min.Y+40), s.Hover},
			"card corner":        {card.Min.Add(image.Pt(2, 2)), s.Sheet},
		} {
			if !nearColor(img, p.at, p.want) {
				t.Errorf("%s %s: %v is %v, want %v", key, what, p.at, img.RGBAAt(p.at.X, p.at.Y), p.want)
			}
		}
		// Radius 20: 4 px in from the corner is still outside the sheet.
		if nearColor(img, sheet.Min.Add(image.Pt(4, 4)), s.Shell) {
			t.Errorf("%s: the sheet's corner is not rounded by 20 dp", key)
		}
	}
}

// Buttons that remove or discard something are drawn as danger buttons.
func TestSoftSettingsDangerButtons(t *testing.T) {
	f := newWSPage(t)
	danger := map[string]bool{}
	note := func(cs []ctrl) {
		for _, k := range cs {
			danger[k.id] = k.danger
		}
	}
	rows := func(rs []settingRow) {
		for _, r := range rs {
			note(r.ctrls)
		}
	}
	rows(wsRows(f.win))
	f.press("ws.toggle", 0)
	f.press("ws.menu", 0)
	f.press("ws.delete", 0)
	note(wsDialogBox(f.win).buttons)
	f.press("ws.del.cancel", 0)
	f.press("ws.edit", 0)
	ed := f.win.editorParts(f.win.wsp.draft)
	rows(ed.tab)
	for _, id := range []string{"ws.delete", "ws.del.ok", tabID(f.tabKey(0), "rm")} {
		if !danger[id] {
			t.Errorf("%s is not a danger button", id)
		}
	}
	for _, id := range []string{"ws.run", "ws.del.cancel"} {
		if danger[id] {
			t.Errorf("%s is a danger button", id)
		}
	}
}

func TestSoftSettingsReorderButtonsAreChevrons(t *testing.T) {
	f := newWSPage(t)
	f.press("ws.edit", 0)
	ctrls := f.win.editorParts(f.win.wsp.draft).tab[0].ctrls
	if ctrls[0].icon != "chevup" || ctrls[1].icon != "down" {
		t.Errorf("reorder icons %q and %q, want a pair of chevrons", ctrls[0].icon, ctrls[1].icon)
	}
}

func TestSoftSettingsSemiBoldCopyWrapsInItsRoom(t *testing.T) {
	win := sheetWindow(t, "midnight")
	g := pageContext(560, 640)
	p := &page{gtx: g, c: win.ui, win: win, st: &win.set, col: win.ui.pageColors()}
	const s = "Go to the next session that needs you"
	_, whole := win.ui.labelW(g, s, 13, p.col.fg, font.SemiBold)
	_, light := win.ui.labelW(g, s, 13, p.col.fg, font.Normal)
	for room := light.X - 1; room <= whole.X; room++ {
		for _, line := range p.wrapAt(s, 13, room, font.SemiBold) {
			if _, sz := win.ui.labelW(g, line, 13, p.col.fg, font.SemiBold); sz.X > room {
				t.Fatalf("line %q is %d wide in %d", line, sz.X, room)
			}
		}
	}
}

func TestSoftSettingsOffPillShowsOnACard(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		if got := contrast(settingsInkFor(c.th, c.surf).off.fill, c.surf.Hover); got < 1.08 {
			t.Errorf("%s: the off pill is %.3f against its card", th.Key, got)
		}
	}
}

// A narrow window's preview terminal stays inside its box.
func TestSoftSettingsPreviewIsClipped(t *testing.T) {
	win, r := softSheet(t, "midnight", 0, 560, 640)
	win.set.scroll = 520
	sizedFrame(t, win, r, 560, 640)
	img := softSettingsShot(t, win, 560, 640)
	card := win.set.cards[0].Sub(image.Pt(0, win.set.scroll))
	strip := image.Rect(card.Max.X-12, max(card.Min.Y, 0), card.Max.X-1, card.Max.Y-setCardRadiusDp).Intersect(win.set.pane)
	if strip.Dy() < 60 {
		t.Fatalf("the preview is not on screen: %v", card)
	}
	if p, ok := uniform(img, strip, win.ui.surf.Hover); !ok {
		t.Errorf("the preview spills into the card's padding at %v: %v", p, img.RGBAAt(p.X, p.Y))
	}
}

// A label on a solid accent fill is near-white or near-black, as on the rest of
// the window: a tinted one looks disabled.
func TestSoftSettingsAccentLabelsAreNeutral(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		want := onFill(c.th.Accent)
		if got := settingsInkFor(c.th, c.surf).primary.text; got != want {
			t.Errorf("%s: primary button label %v, want %v", th.Key, got, want)
		}
		if got := c.shortcutInk().strongText; got != want {
			t.Errorf("%s: strong strip button label %v, want %v", th.Key, got, want)
		}
	}
}

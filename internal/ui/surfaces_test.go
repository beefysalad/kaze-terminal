package ui

import (
	"image/color"
	"testing"

	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// The values the approved mockup draws (docs/design/soft-redesign-mockup.html),
// which follow the spec's table: Shell, Sheet, Lift, Side, Hover.
var mockupSurfaces = map[string][5]uint32{
	"midnight": {0x08090d, 0x0f1117, 0x212329, 0x212227, 0x181a20},
	"sumi":     {0x080808, 0x111111, 0x242423, 0x222221, 0x1a1a1a},
	"tide":     {0x060c15, 0x0b1626, 0x1d2838, 0x1e262f, 0x141f2f},
	"washi":    {0xe3ddd1, 0xf6f2ea, 0xe4e0da, 0xcdc8be, 0xede9e2},
	"sakura":   {0x0e0a0d, 0x1a1218, 0x2d242b, 0x292327, 0x241b21},
	"matcha":   {0x0a0c08, 0x12160f, 0x242820, 0x232620, 0x1b1f18},
	"koyo":     {0x0c0806, 0x17110d, 0x2a231e, 0x27211e, 0x201a16},
	"hai":      {0x161719, 0x26282b, 0x35373a, 0x2c2d30, 0x2e3033},
	"fuji":     {0x0b0a12, 0x15131f, 0x272531, 0x25232c, 0x1e1c28},
	"kiri":     {0xd4dae0, 0xe8edf1, 0xd6dce1, 0xbfc6cc, 0xdfe4e9},
}

func nearSurface(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= 1 && int(y)-int(x) <= 1 }
	return a.A == 0xff && d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

func TestSurfacesMatchTheMockupInEveryTheme(t *testing.T) {
	c := newChrome()
	for _, th := range theme.All() {
		want, ok := mockupSurfaces[th.Key]
		if !ok {
			t.Fatalf("no expected surfaces for %s", th.Key)
		}
		c.setTheme(th)
		s := c.surf
		for i, got := range []color.NRGBA{s.Shell, s.Sheet, s.Lift, s.Side, s.Hover} {
			if !nearSurface(got, rgb(want[i])) {
				t.Errorf("%s surface %d: %02x%02x%02x, want %06x", th.Key, i, got.R, got.G, got.B, want[i])
			}
		}
	}
}

func TestNewChromeHasTheDefaultSurfaces(t *testing.T) {
	if got, want := newChrome().surf.Shell, rgb(mockupSurfaces["midnight"][0]); !nearSurface(got, want) {
		t.Fatalf("shell %v, want %v", got, want)
	}
}

// Areas are told apart by shade, and the chrome's text reads on all of them.
func TestSurfacesAreDistinctAndTextReads(t *testing.T) {
	c := newChrome()
	for _, th := range theme.All() {
		c.setTheme(th)
		s := c.surf
		for name, p := range map[string][2]color.NRGBA{
			"shell/sheet": {s.Shell, s.Sheet}, "shell/side": {s.Shell, s.Side},
			"sheet/lift": {s.Sheet, s.Lift}, "sheet/hover": {s.Sheet, s.Hover}, "hover/lift": {s.Hover, s.Lift},
		} {
			if r := contrast(p[0], p[1]); r < 1.03 {
				t.Errorf("%s: %s are not told apart (%.3f)", th.Key, name, r)
			}
		}
		u := th.UI
		for name, bg := range map[string]color.NRGBA{"shell": s.Shell, "sheet": s.Sheet, "lift": s.Lift, "side": s.Side, "hover": s.Hover} {
			for i, fg := range []color.NRGBA{u.ActiveFG, u.Muted, u.StatusFG, u.Folder, u.Branch, u.Accent, u.Needs, u.Done, u.UsageHigh} {
				if r := contrast(render.Readable(fg, bg), bg); r < 4.5 {
					t.Errorf("%s: text %d on %s is %.2f:1", th.Key, i, name, r)
				}
			}
		}
	}
}

// A [colors] override changes the terminal's background, and the sheet is that
// background: otherwise the grid would sit on a differently shaded sheet.
func TestSurfacesFollowColorOverrides(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	win.opt.Config.Colors = map[string]string{"bg": "#203040"}
	win.applyTheme(theme.Default())
	if win.ui.surf.Sheet != win.pal.BG || win.pal.BG != rgb(0x203040) {
		t.Fatalf("sheet %v, terminal %v", win.ui.surf.Sheet, win.pal.BG)
	}
}

package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

func dpAt(scale float32) func(unit.Dp) int {
	return unit.Metric{PxPerDp: scale, PxPerSp: scale}.Dp
}

// Title bar 48, status bar 36, 10 dp gutters; the body is sidebar plus sheet.
func TestFrameLayoutGeometry(t *testing.T) {
	for _, c := range []struct {
		name        string
		scale       float32
		size        image.Point
		side        int
		right       bool
		sideR, main image.Rectangle
	}{
		{"left", 1, image.Pt(1440, 900), 258, false, image.Rect(10, 48, 268, 864), image.Rect(268, 48, 1430, 864)},
		{"right", 1, image.Pt(1440, 900), 258, true, image.Rect(1172, 48, 1430, 864), image.Rect(10, 48, 1172, 864)},
		{"hidden", 1, image.Pt(1440, 900), 0, false, image.Rect(10, 48, 10, 864), image.Rect(10, 48, 1430, 864)},
		{"retina rail", 2, image.Pt(2000, 1000), 104, false, image.Rect(20, 96, 124, 928), image.Rect(124, 96, 1980, 928)},
	} {
		got := layoutFrame(dpAt(c.scale), c.size, c.side, c.right)
		if got.Side != c.sideR || got.Sheet != c.main {
			t.Errorf("%s: side %v sheet %v, want %v %v", c.name, got.Side, got.Sheet, c.sideR, c.main)
		}
		if got.BarH != int(48*c.scale) || got.StatusH != int(36*c.scale) {
			t.Errorf("%s: bar %d status %d", c.name, got.BarH, got.StatusH)
		}
	}
}

func inverted(r image.Rectangle) bool { return r.Max.X < r.Min.X || r.Max.Y < r.Min.Y }

func TestFrameLayoutNeverInvertsInTinyWindows(t *testing.T) {
	dp := dpAt(1.5)
	for _, w := range []int{0, 1, 5, 14, 29, 30, 31, 80, 400} {
		for _, h := range []int{0, 1, 40, 72, 90, 126, 127, 300} {
			for _, sw := range []int{0, 78, 387, 1000} {
				for _, right := range []bool{false, true} {
					f := layoutFrame(dp, image.Pt(w, h), sw, right)
					grid := termGrid(f.Sheet, dp)
					strip := stripBand(f.Sheet, dp, 72)
					for _, r := range []image.Rectangle{f.Side, f.Sheet, grid, strip} {
						if inverted(r) || r.Min.X < 0 || r.Max.X > w {
							t.Fatalf("%dx%d side %d: rect %v", w, h, sw, r)
						}
					}
					if rad := sheetRadius(f.Sheet, dp); rad < 0 || 2*rad > max(f.Sheet.Dx(), 0) || 2*rad > max(f.Sheet.Dy(), 0) {
						t.Fatalf("%dx%d: radius %d for sheet %v", w, h, rad, f.Sheet)
					}
				}
			}
		}
	}
}

// What the frame positions from those rects: sidebar, strip and terminal.
func TestWindowPartsSitOnTheSheet(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	var r input.Router
	const w, h = 1000, 700
	check := func(name string, sideAt image.Point, sheet image.Rectangle) {
		t.Helper()
		sizedFrame(t, win, &r, w, h)
		if win.side.at != sideAt && !win.side.hidden {
			t.Errorf("%s: sidebar at %v, want %v", name, win.side.at, sideAt)
		}
		if want := image.Rect(sheet.Min.X+4, 48, sheet.Max.X-4, 96); win.strip.rect != want {
			t.Errorf("%s: strip %v, want %v", name, win.strip.rect, want)
		}
		if want := image.Rect(sheet.Min.X+14, 100, sheet.Max.X-14, h-36-4); win.gridRect != want || win.gridMin != want.Min {
			t.Errorf("%s: grid %v (min %v), want %v", name, win.gridRect, win.gridMin, want)
		}
		if win.stat.y != h-36 {
			t.Errorf("%s: status bar at %d, want %d", name, win.stat.y, h-36)
		}
		if g := win.bar.Gear; g.Min.Y+g.Dy()/2 != 24 {
			t.Errorf("%s: gear %v is not centred in a 48 bar", name, g)
		}
	}
	check("full", image.Pt(10, 48), image.Rect(268, 48, 990, 664))
	if win.bar.Lead.Max.X != 268 {
		t.Errorf("the title bar's lead ends at %d, want the sheet's edge 268", win.bar.Lead.Max.X)
	}
	win.opt.Config.SidebarSide = "right"
	check("right", image.Pt(732, 48), image.Rect(10, 48, 732, 664))
	if win.bar.Lead.Min.X != 732 {
		t.Errorf("the right lead starts at %d, want the sheet's edge 732", win.bar.Lead.Min.X)
	}
	win.opt.Config.SidebarSide, win.opt.Config.SidebarMode = "left", "rail"
	check("rail", image.Pt(10, 48), image.Rect(62, 48, 990, 664))
	win.opt.Config.SidebarMode = "hidden"
	check("hidden", image.Point{}, image.Rect(10, 48, 990, 664))
}

func TestTinyWindowsDrawWithoutInvertedRects(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	var r input.Router
	for _, s := range []image.Point{{1, 1}, {15, 200}, {30, 90}, {320, 60}, {40, 40}, {600, 130}, {1000, 700}} {
		sizedFrame(t, win, &r, s.X, s.Y)
		for _, rc := range []image.Rectangle{win.gridRect, win.strip.rect} {
			if inverted(rc) || rc.Dx() > s.X {
				t.Fatalf("%v: rect %v", s, rc)
			}
		}
	}
}

func pixel(img *image.RGBA, p image.Point) color.NRGBA {
	c := img.RGBAAt(p.X, p.Y)
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

func closeColor(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= 2 && int(y)-int(x) <= 2 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

// shot is the window's next frame as pixels.
func shot(t *testing.T, win *window, r *input.Router, size image.Point) *image.RGBA {
	t.Helper()
	sizedFrame(t, win, r, size.X, size.Y)
	gtx := pageContext(size.X, size.Y)
	gtx.Source = r.Source()
	if err := win.frame(gtx); err != nil {
		t.Fatal(err)
	}
	r.Frame(gtx.Ops)
	return renderImage(t, gtx.Ops, size)
}

// The window is shell, one rounded sheet sits in it, and no hairline crosses
// the gutters or the sheet's edge, whatever the sheet shows.
func TestSheetIsRoundedOnTheShell(t *testing.T) {
	size := image.Pt(900, 600)
	sheet := image.Rect(268, 48, 890, 564)
	for _, key := range []string{"midnight", "washi"} {
		th, _ := theme.ByKey(key)
		for _, view := range []string{"terminal", "board", "empty", "dock"} {
			win, _ := sideWindow(t, true)
			win.opt.Config.Theme = key
			win.applyTheme(th)
			a := openIn(t, win, "")
			var r input.Router
			switch view {
			case "board":
				win.board.open = true
			case "empty":
				sizedFrame(t, win, &r, size.X, size.Y)
				win.closeTab(a.ID)
			case "dock":
				win.openDock(a.ID, startAgent(win, a.ID, "s", "a"))
			}
			img := shot(t, win, &r, size)
			s := win.ui.surf
			for name, p := range map[string]image.Point{
				"top left": sheet.Min.Add(image.Pt(1, 1)), "top right": {sheet.Max.X - 2, sheet.Min.Y + 1},
				"bottom left": {sheet.Min.X + 1, sheet.Max.Y - 2}, "bottom right": sheet.Max.Sub(image.Pt(2, 2)),
				"left gutter": {4, 300}, "right gutter": {sheet.Max.X + 5, 300},
				"under the title bar": {700, 47}, "over the status bar": {450, 564},
				"sidebar's edge": {267, 500},
			} {
				if got := pixel(img, p); !closeColor(got, s.Shell) {
					t.Errorf("%s %s: %s at %v is %v, want the shell %v", key, view, name, p, got, s.Shell)
				}
			}
			// Inside the rounded corner the sheet is there.
			if got := pixel(img, image.Pt(sheet.Min.X+3, 300)); view == "terminal" && !closeColor(got, s.Sheet) {
				t.Errorf("%s: sheet is %v, want %v", key, got, s.Sheet)
			}
		}
	}
}

// The palette dims the whole window, so its scrim cannot square off a corner.
func TestPaletteScrimLeavesTheCornersRound(t *testing.T) {
	size := image.Pt(900, 600)
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	var r input.Router
	sizedFrame(t, win, &r, size.X, size.Y)
	win.openPalette()
	img := shot(t, win, &r, size)
	gutter := pixel(img, image.Pt(893, 561))
	for _, p := range []image.Point{{888, 562}, {269, 562}, {269, 49}, {888, 49}} {
		if got := pixel(img, p); !closeColor(got, gutter) {
			t.Errorf("corner %v is %v, the gutter is %v", p, got, gutter)
		}
	}
}

// The chrome's quiet text keeps its contrast on the shell it now sits on.
func TestSidebarSitsOnTheShell(t *testing.T) {
	c := newChrome()
	for _, th := range theme.All() {
		c.setTheme(th)
		got := c.sideTheme()
		if got.Chrome != c.surf.Shell {
			t.Errorf("%s: sidebar background %v, want the shell %v", th.Key, got.Chrome, c.surf.Shell)
		}
		for _, fg := range []color.NRGBA{got.Muted, got.Needs} {
			if r := contrast(fg, c.surf.Shell); r < 4.5 {
				t.Errorf("%s: sidebar text %.2f:1 on the shell", th.Key, r)
			}
		}
	}
}

// The strip is a 48 dp band with 36 dp tabs, 6 dp of padding round them.
func TestStripBandHoldsThirtySixDpTabs(t *testing.T) {
	m := newStripMetrics(1)
	if m.Height != 48 || m.Top != 6 {
		t.Fatalf("strip %+v", m)
	}
	l := layoutTabStrip(m, 600, ids(2), 1, 0)
	body := stripBody(m, l.Tabs[0].Rect)
	if body.Min.Y != 6 || body.Dy() != 36 {
		t.Fatalf("tab body %v", body)
	}
}

// The docked member's terminal keeps the same 14 dp sides, clear of the corners.
func TestMemberGridClearsTheCorners(t *testing.T) {
	panel := image.Rect(268, 300, 990, 664)
	got := dockMemberGrid(panel, dpAt(1), 8)
	if got.Min.X != panel.Min.X+14 || got.Max.X != panel.Max.X-14 || got.Max.Y != panel.Max.Y-4 {
		t.Fatalf("member grid %v", got)
	}
}

// The rail now sits a gutter in from the window's edge, so its tooltip's room
// ends at the window, not a gutter past it.
func TestRailTooltipStaysInsideTheWindow(t *testing.T) {
	for _, side := range []string{"left", "right"} {
		win, _ := sideWindow(t, true)
		win.opt.Config.SidebarMode, win.opt.Config.SidebarSide = "rail", side
		a := openIn(t, win, "")
		win.sessionName(a.ID)
		win.names = map[tabs.TabID]string{a.ID: strings.Repeat("W", 80)}
		var r input.Router
		const w = 300
		sizedFrame(t, win, &r, w, 400)
		sideMove(win, &r, pointer.Move, centre(rowHit(t, win, a.ID).rect))
		sizedFrame(t, win, &r, w, 400)
		sizedFrame(t, win, &r, w, 400)
		tip := win.side.hits.tip
		if tip.Empty() {
			t.Fatalf("%s: no tooltip", side)
		}
		at := tip.Add(win.side.at)
		want := w - (win.side.at.X + railW) // the window's room beside the rail
		if side == "right" {
			want = win.side.at.X
		}
		if win.side.st.tipRoom != want {
			t.Errorf("%s: tooltip room %d, want %d", side, win.side.st.tipRoom, want)
		}
		if at.Min.X < 0 || at.Max.X > w {
			t.Fatalf("%s: tooltip %v leaves a %d px window", side, at, w)
		}
	}
}

// The sheet's rounded clip is part of every frame and must cost no allocations.
func TestSheetClipDoesNotAllocate(t *testing.T) {
	ops := new(op.Ops)
	dp := dpAt(1)
	sheet := image.Rect(268, 48, 990, 664)
	draw := func() {
		ops.Reset()
		cl := clip.UniformRRect(sheet, sheetRadius(sheet, dp)).Push(ops)
		paint.FillShape(ops, color.NRGBA{A: 0xff}, clip.Rect(sheet).Op())
		cl.Pop()
	}
	draw()
	if n := testing.AllocsPerRun(50, draw); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

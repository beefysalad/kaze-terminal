package ui

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	"gioui.org/io/input"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// Soft redesign, sidebar and rail. Sizes are dp at the test pages' 1x scale,
// from docs/design/soft-redesign-mockup.html.

// softAgents is one space with an agent, a worker waiting and a second agent.
func softAgents() sideModel {
	return sideModel{Groups: []sideGroup{{Key: "a", Name: "alpha", Count: 3, Rows: []sideRow{
		{ID: 1, Title: "one", Agent: "claude"},
		{ID: 2, Parent: 1, Worker: true, Title: "docs", Agent: "codex", Mark: markNeeds},
		{ID: 3, Title: "two", Agent: "claude"},
	}}, {Key: "b", Name: "beta", Count: 1, Rows: sideRows(10, 1, "b")}}}
}

func TestSoftSidebarRowGeometry(t *testing.T) {
	for _, right := range []bool{false, true} {
		h, size := sideDraw(t, softAgents(), sideState{right: right}, 600)
		x0, x1 := 0, size.X-10 // a 10 dp gap on the sheet's side
		if right {
			x0, x1 = 10, size.X
		}
		if len(h.spaces) != 2 {
			t.Fatalf("%d spaces", len(h.spaces))
		}
		if want := image.Rect(x0, 36, x1, 76); h.spaces[0].rect != want {
			t.Fatalf("right %v: first space %v, want %v", right, h.spaces[0].rect, want)
		}
		if want := image.Rect(x0, 78, x1, 118); h.spaces[1].rect != want {
			t.Fatalf("right %v: second space %v, want %v", right, h.spaces[1].rect, want)
		}
		if want := image.Rect(x1-2-28, 4, x1-2, 32); h.plus != want {
			t.Fatalf("right %v: plus %v, want %v", right, h.plus, want)
		}
		if h.search != h.plus.Sub(image.Pt(28, 0)) {
			t.Fatalf("right %v: search %v beside plus %v", right, h.search, h.plus)
		}
		// Waiting first (the worker stays under its parent), 28 high for an idle agent, 48 for the waiting worker.
		var hs []int
		for _, r := range h.rows {
			hs = append(hs, r.rect.Dy())
			if r.rect.Min.X != x0 || r.rect.Max.X != x1 {
				t.Fatalf("right %v: agent row %v, want %d..%d", right, r.rect, x0, x1)
			}
		}
		if len(hs) != 3 || hs[0]+hs[1]+hs[2] != 28+48+28 {
			t.Fatalf("right %v: agent row heights %v", right, hs)
		}
		// The section ends 4 above the bottom: 32 header, 24 per group label.
		last := h.rows[len(h.rows)-1].rect
		if last.Max.Y != size.Y-4 {
			t.Fatalf("right %v: last row ends at %d in %d", right, last.Max.Y, size.Y)
		}
	}
}

func TestSoftSidebarFilterAndSettingsGeometry(t *testing.T) {
	h, size := sideDraw(t, twoGroupsOneLoose(), sideState{filterOpen: true, settings: true}, 600)
	if want := image.Rect(0, 36, size.X-10, 68); h.filter != want {
		t.Fatalf("filter %v, want %v", h.filter, want)
	}
	if want := image.Rect(0, 76, size.X-10, 110); h.settings != want {
		t.Fatalf("settings %v, want %v", h.settings, want)
	}
}

// softShot draws the sidebar with a theme whose fills are easy to tell apart.
func softShot(t *testing.T, key string, m sideModel, st sideState, h int) (*chrome, sideHits, *image.RGBA) {
	t.Helper()
	th, ok := theme.ByKey(key)
	if !ok {
		t.Fatal("no theme", key)
	}
	c := newChrome()
	c.setTheme(th)
	size := image.Pt(sidebarW, h)
	gtx := pageContext(size.X, size.Y)
	hits := c.layoutSidebar(gtx, withSpaces(m), st, size)
	return c, hits, renderImage(t, gtx.Ops, size)
}

// uniform reports whether every pixel of r is c.
func uniform(img *image.RGBA, r image.Rectangle, c color.NRGBA) (image.Point, bool) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !nearColor(img, image.Pt(x, y), c) {
				return image.Pt(x, y), false
			}
		}
	}
	return image.Point{}, true
}

func TestSoftSidebarSelectionAndHoverAreFills(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		for _, right := range []bool{false, true} {
			c, h, img := softShot(t, key, softAgents(), sideState{space: "a", hoverSpace: "b", shown: 1, hover: 3, right: right}, 600)
			sel, hov := h.spaces[0].rect, h.spaces[1].rect
			// Both edge strips of a row, clear of the badge, text and rounded corners.
			strips := func(r image.Rectangle) []image.Rectangle {
				return []image.Rectangle{
					image.Rect(r.Min.X, r.Min.Y+12, r.Min.X+4, r.Max.Y-12),
					image.Rect(r.Max.X-4, r.Min.Y+12, r.Max.X, r.Max.Y-12),
				}
			}
			check := func(name string, r image.Rectangle, want color.NRGBA) {
				for _, s := range strips(r) {
					if p, ok := uniform(img, s, want); !ok {
						t.Fatalf("%s right %v: %s row at %v is %v, want %v", key, right, name, p, img.RGBAAt(p.X, p.Y), want)
					}
				}
			}
			check("selected space", sel, c.surf.Side)
			check("hovered space", hov, c.surf.Hover)
			for _, r := range h.rows {
				switch r.id {
				case 1:
					check("shown agent", r.rect, c.surf.Side)
				case 3:
					check("hovered agent", r.rect, c.surf.Hover)
				}
			}
			// The corners are rounded: radius 10 leaves the very corner on the shell.
			if !nearColor(img, sel.Min, c.surf.Shell) {
				t.Fatalf("%s: selected row corner is %v", key, img.RGBAAt(sel.Min.X, sel.Min.Y))
			}
		}
	}
}

// No line anywhere: above Agents, above Workspaces, or at the sidebar's edges.
func TestSoftSidebarHasNoDividers(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		m := softAgents()
		m.Runs = []sideRun{fourMemberRun()}
		c, h, img := softShot(t, key, m, sideState{}, 700)
		col := image.Rect(sidebarW-60, 118, sidebarW-58, h.rows[0].rect.Min.Y) // right of the headings' text
		if p, ok := uniform(img, col, c.surf.Shell); !ok {
			t.Fatalf("%s: line above Agents at %v: %v", key, p, img.RGBAAt(p.X, p.Y))
		}
		gap := image.Rect(sidebarW-60, h.rows[len(h.rows)-1].rect.Max.Y, sidebarW-58, h.members[0].rect.Min.Y-30)
		if p, ok := uniform(img, gap, c.surf.Shell); !ok {
			t.Fatalf("%s: line above Workspaces at %v: %v", key, p, img.RGBAAt(p.X, p.Y))
		}
	}
}

func TestSoftSidebarInkReadsEverywhere(t *testing.T) {
	for _, th := range theme.All() {
		c := newChrome()
		c.setTheme(th)
		ui, k := c.sideTheme(), c.sideInk()
		for name, fg := range map[string]color.NRGBA{"title": ui.ActiveFG, "folder": ui.Folder, "muted": ui.Muted,
			"needs": ui.Needs, "done": ui.Done, "high": ui.UsageHigh, "kind": k.kind} {
			for on, bg := range map[string]color.NRGBA{"shell": c.surf.Shell, "side": c.surf.Side, "hover": c.surf.Hover, "field": c.surf.Sheet} {
				if r := contrast(fg, bg); r < 4.5 {
					t.Errorf("%s: %s on %s is %.2f:1", th.Key, name, on, r)
				}
			}
		}
	}
}

// Section labels are in sentence case, and no sidebar mark is a Unicode symbol.
func TestSoftSidebarLabelsAndIcons(t *testing.T) {
	for _, f := range []string{"sidebar.go", "sidebar_spaces.go", "sidebar_rail.go", "sidebar_agents.go", "sidebar_docs.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		for _, bad := range []string{`"SPACES"`, `"AGENTS"`, `"WORKSPACES"`, `"×"`, `"▾"`, `"›"`} {
			if strings.Contains(src, bad) {
				t.Errorf("%s draws %s", f, bad)
			}
		}
	}
}

// A [colors] override that moves only the surfaces redraws the cached sidebar.
func TestSoftSidebarRedrawsWhenSurfacesChange(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	win.side.mode = sideFull
	var ops op.Ops
	g := pageContext(1000, 600)
	g.Ops = &ops
	draw := func() { ops.Reset(); win.drawSide(g, image.Rect(0, 0, sidebarW, 600)) }
	draw()
	draw()
	before := win.side.cache.draws
	th := theme.Default()
	th.Term.FG = color.NRGBA{R: 0xff, A: 0xff}
	win.ui.setTheme(th)
	draw()
	if win.side.cache.draws == before {
		t.Fatal("the surfaces changed but the old sidebar is replayed")
	}
}

// A revealed document under an agent row is wholly inside the list, at the
// heights the rows are drawn with.
func TestSoftSidebarRevealMatchesDrawnDoc(t *testing.T) {
	m := softAgents()
	m.Groups[0].Rows[2].Docs = []sideDoc{{ID: 9, Name: "plan.md"}}
	for i := range 6 {
		k := string(rune('c' + i))
		m.Groups = append(m.Groups, sideGroup{Key: k, Name: k, Count: 1, Rows: sideRows(20+i, 1, k)})
	}
	m.Groups = append(m.Groups, sideGroup{Key: "z", Name: "z", Count: 1, Rows: []sideRow{{ID: 40, Agent: "claude"}, {ID: 41, Agent: "claude"}}})
	m = withSpaces(m)
	for _, height := range []int{200, 320, 460} {
		size := image.Pt(sidebarW, height)
		st := sideState{doc: 9}
		c := newChrome()
		h := c.layoutSidebar(pageContext(size.X, size.Y), m, st, size)
		sc, ok := revealScroll(pageContext(size.X, size.Y), m, st, h)
		if !ok {
			t.Fatal("not found")
		}
		st.scroll = sc
		h = c.layoutSidebar(pageContext(size.X, size.Y), m, st, size)
		if len(h.docs) != 1 || h.docs[0].rect.Dy() != sideDocH {
			t.Fatalf("height %d: scroll %d leaves the doc at %+v in %v", height, sc, h.docs, h.list)
		}
	}
}

func TestSoftRailTilesAndGroups(t *testing.T) {
	h, size := railDraw(t, twoGroupsOneLoose(), sideState{}, 600)
	var tops []int
	for _, r := range h.rows {
		if r.rect.Dx() != 36 || r.rect.Dy() != 36 || r.rect.Min.X != (size.X-36)/2 {
			t.Fatalf("tile %v", r.rect)
		}
		tops = append(tops, r.rect.Min.Y)
	}
	// 4 lead, then per group 6 + 14 label + 4; tiles 36 and 4 apart; the loose
	// tiles are parted from the last group by space alone.
	want := []int{28, 68, 132, 182}
	for i := range want {
		if tops[i] != want[i] {
			t.Fatalf("tile tops %v, want %v", tops, want)
		}
	}
}

func railShot(t *testing.T, key string, m sideModel, st sideState) (*chrome, sideHits, *image.RGBA) {
	t.Helper()
	th, _ := theme.ByKey(key)
	c := newChrome()
	c.setTheme(th)
	size := image.Pt(railW, 400)
	gtx := pageContext(size.X, size.Y)
	h := c.layoutRail(gtx, m, st, size)
	return c, h, renderImage(t, gtx.Ops, size)
}

func TestSoftRailSelectionHoverAndNoLines(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		for _, right := range []bool{false, true} {
			c, h, img := railShot(t, key, twoGroupsOneLoose(), sideState{shown: 1, hover: 2, right: right})
			for i, want := range []color.NRGBA{c.surf.Side, c.surf.Hover} {
				r := h.rows[i].rect
				strip := image.Rect(r.Min.X, r.Min.Y+12, r.Min.X+3, r.Max.Y-12)
				if p, ok := uniform(img, strip, want); !ok {
					t.Fatalf("%s: tile %d at %v is %v, want %v", key, i, p, img.RGBAAt(p.X, p.Y), want)
				}
			}
			// Nothing but shell outside the tiles and labels: no accent bar, no rule between groups.
			gap := image.Rect(0, h.rows[2].rect.Max.Y, railW, h.rows[3].rect.Min.Y)
			if p, ok := uniform(img, gap, c.surf.Shell); !ok {
				t.Fatalf("%s: line between groups at %v: %v", key, p, img.RGBAAt(p.X, p.Y))
			}
			edge := image.Rect(0, 0, 4, 400)
			if right {
				edge = image.Rect(railW-4, 0, railW, 400)
			}
			if p, ok := uniform(img, edge, c.surf.Shell); !ok {
				t.Fatalf("%s right %v: accent bar at %v: %v", key, right, p, img.RGBAAt(p.X, p.Y))
			}
		}
	}
}

func TestSoftRailStateMarkAtTileCorner(t *testing.T) {
	m := twoGroupsOneLoose()
	m.Groups[0].Rows[0].Mark = markDone
	m.Groups[0].Rows[1].Mark = markNeeds
	for _, key := range []string{"midnight", "washi"} {
		c, h, img := railShot(t, key, m, sideState{})
		ui := c.sideTheme()
		for i, want := range []color.NRGBA{ui.Done, ui.Needs} {
			r := h.rows[i].rect
			if p := image.Pt(r.Max.X-4, r.Min.Y+4); !nearColor(img, p, want) {
				t.Fatalf("%s: tile %d corner %v is %v, want %v", key, i, p, img.RGBAAt(p.X, p.Y), want)
			}
		}
	}
}

func TestSoftRailTooltipIsAPopSurface(t *testing.T) {
	for _, key := range []string{"midnight", "washi"} {
		th, _ := theme.ByKey(key)
		c := newChrome()
		c.setTheme(th)
		size := image.Pt(400, 300)
		gtx := pageContext(size.X, size.Y)
		paint.FillShape(gtx.Ops, c.surf.Sheet, clip.Rect{Max: size}.Op())
		box := c.railTip(gtx, railTipFor{title: "session", tile: image.Rect(8, 80, 44, 116)}, image.Pt(railW, 300), false, 300, c.sideInk())
		img := renderImage(t, gtx.Ops, size)
		if p := image.Pt(box.Min.X+box.Dx()/2, box.Min.Y+2); !nearColor(img, p, c.th.ToastBG) {
			t.Fatalf("%s: tooltip fill %v", key, img.RGBAAt(p.X, p.Y))
		}
		if p := image.Pt(box.Min.X+box.Dx()/2, box.Min.Y); !nearColor(img, p, c.bars.line) {
			t.Fatalf("%s: tooltip outline %v, want the faint pop line %v", key, img.RGBAAt(p.X, p.Y), c.bars.line)
		}
		if p := image.Pt(box.Min.X+box.Dx()/2, box.Max.Y+3); nearColor(img, p, c.surf.Sheet) && key == "washi" {
			t.Fatalf("%s: no shadow under the tooltip", key)
		}
	}
}

// A cached rail hit list stays in tile order after the separators became space.
func TestSoftRailRevealMatchesDrawnTile(t *testing.T) {
	m := manyGroups(20)
	size := image.Pt(railW, 300)
	gtx := pageContext(size.X, size.Y)
	c := newChrome()
	st := sideState{shown: tabs.TabID(20)}
	h := c.layoutRail(gtx, m, st, size)
	sc, ok := railReveal(gtx, m, st, h)
	if !ok {
		t.Fatal("not found")
	}
	st.scroll = sc
	h = c.layoutRail(pageContext(size.X, size.Y), m, st, size)
	last := h.rows[len(h.rows)-1]
	if last.id != 20 || last.rect.Dy() != 36 {
		t.Fatalf("scroll %d shows %d at %v in %v", sc, last.id, last.rect, h.list)
	}
}

// Documents, workspace members and the open subagent's line follow the same
// fills: Side when selected, Hover under the pointer, no accent bar.
func TestSoftSidebarDocsMembersAndTraysUseFills(t *testing.T) {
	key := subagents.Key{Session: "s", ID: "a"}
	m := sideModel{Loose: []sideRow{{ID: 1, Agent: "claude", TrayTotal: 1,
		Agents: []sideAgent{{Key: key, Type: "Explore", Task: "x"}},
		Docs:   []sideDoc{{ID: 8, Name: "a.md"}, {ID: 9, Name: "b.md"}}}}}
	m.Runs = []sideRun{fourMemberRun()}
	for _, name := range []string{"midnight", "washi"} {
		c, h, img := softShot(t, name, m, sideState{doc: 8, hoverDoc: 9, openAgent: key, shown: 100, hover: 101}, 600)
		check := func(what string, r image.Rectangle, want color.NRGBA) {
			strip := image.Rect(r.Max.X-4, r.Min.Y+9, r.Max.X-2, r.Max.Y-9)
			if p, ok := uniform(img, strip, want); !ok {
				t.Fatalf("%s: %s at %v is %v, want %v", name, what, p, img.RGBAAt(p.X, p.Y), want)
			}
		}
		if len(h.docs) != 2 || len(h.members) < 2 || len(h.agents) != 1 {
			t.Fatalf("docs %d members %d agents %d", len(h.docs), len(h.members), len(h.agents))
		}
		check("shown doc", h.docs[0].rect, c.surf.Side)
		check("hovered doc", h.docs[1].rect, c.surf.Hover)
		check("shown member", h.members[0].rect, c.surf.Side)
		check("hovered member", h.members[1].rect, c.surf.Hover)
		a := h.agents[0].rect
		if p := image.Pt(a.Max.X-2, a.Min.Y+a.Dy()/2); !nearColor(img, p, c.surf.Side) {
			t.Fatalf("%s: open subagent line %v", name, img.RGBAAt(p.X, p.Y))
		}
		if p := image.Pt(a.Min.X+1, a.Min.Y+3); nearColor(img, p, c.th.Accent) {
			t.Fatalf("%s: the open subagent line keeps an accent bar", name)
		}
	}
}

// The filter field that has the keyboard shows an accent ring on a sheet fill.
func TestSoftSidebarFocusedFilterHasARing(t *testing.T) {
	win, _ := sideWindow(t, true)
	openIn(t, win, "")
	var r input.Router
	sideFrame(t, win, &r)
	win.side.filtering = true
	sideFrame(t, win, &r)
	g := pageContext(sidebarW, 600)
	win.drawSide(g, image.Rect(0, 0, sidebarW, 600))
	img := renderImage(t, g.Ops, image.Pt(sidebarW, 600))
	f := win.side.hits.filter
	if p := image.Pt(f.Min.X+f.Dx()/2, f.Min.Y); !nearColor(img, p, win.ui.th.Accent) {
		t.Fatalf("field edge %v is %v, want the accent ring", p, img.RGBAAt(p.X, p.Y))
	}
	if p := image.Pt(f.Max.X-6, f.Min.Y+f.Dy()/2); !nearColor(img, p, win.ui.surf.Sheet) {
		t.Fatalf("field fill %v is %v, want the sheet", p, img.RGBAAt(p.X, p.Y))
	}
}

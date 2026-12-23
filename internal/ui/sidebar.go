package ui

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// sidebarW is the sidebar's width in dp at 100% scale.
const sidebarW = 258

// The sidebar's line heights in dp: a space, the Spaces header, the Agents
// header, an agent group's label and an agent row.
const sideSpaceH, sideHeadH, sideAgentHeadH, sideAgentLabelH, sideAgentRowH = 40, 36, 32, 24, 34

const (
	sideSpaceGap   = 2        // between space lines
	sideWaitH      = 14       // a waiting worker's second line
	sideAgentPad   = 4        // under the last agent row
	sideSectionGap = 12       // at least this much between the spaces and Agents
	sideRadius     = 10       // rows, tiles and fields
	sideInset      = gutterDp // a row's gap to the sheet
	sidePad        = 10       // text from a row's edge
	sideIconBtn    = 28       // a header icon button's side
	sideCloseIcon  = 14       // a row's close mark
)

// maxSideText bounds how much of one title is shaped; the rest never fits 260dp anyway.
const maxSideText = 160

// sideState is what the window knows that the model does not.
type sideState struct {
	trayFolded    map[tabs.TabID]bool
	openAgent     subagents.Key
	activeRepo    string // common repository of the selected main session
	doc, hoverDoc docID
	shown         tabs.TabID      // highlighted row or member
	space         string          // the key of the selected space ("" for none)
	hoverSpace    string          // the space line under the pointer
	hoverBtn      sideBtn         // the header icon under the pointer
	settings      bool            // the pinned "Settings" row is open
	settingsOn    bool            // and shown
	idleFolded    bool            // the idle agents are folded away
	idleAll       bool            // every idle agent shows, not the first few
	drag          *spaceDrag      // the spaces are painted out of their places
	hoverIdle     idleHit         // the idle group's line under the pointer
	hover         tabs.TabID      // agent row or rail tile under the pointer
	scroll        int             // px the list is scrolled
	filter        string          // as typed, for the placeholder/clear state
	filterOpen    bool            // the filter field is drawn: it has the keyboard or text
	ed            *widget.Editor  // the filter's editor; nil draws the text without a caret
	static        bool            // editors are drawn live over the retained chrome
	runFolded     map[uint64]bool // workspace runs whose header is folded
	docked        tabs.TabID      // the member tab the shown panel draws, highlighted like shown
	right         bool            // the sidebar sits at the window's right edge: its insets mirror
	tipRoom       int             // px of window beside the rail on the terminal's side, for its tooltip; 0 for no limit
	under         bool            // the background and the selected space's and row's fills are the caller's
}

// sideBtn is one of the Spaces header's icon buttons.
type sideBtn uint8

const (
	btnNone sideBtn = iota
	btnSearch
	btnPlus
)

// idleHit is one of the idle group's own lines.
type idleHit uint8

const (
	idleNone idleHit = iota
	idleHead
	idleMore
)

type sideRowHit struct {
	id          tabs.TabID
	rect, close image.Rectangle
	mark        mark // the alert dot a member line drew
	on          bool // a rail tile drawn highlighted
}

type sideKeyHit struct {
	key  string
	rect image.Rectangle
}

type sideRunHit struct {
	run  uint64
	rect image.Rectangle
	mark mark // the alert dot a folded header drew
}

// sideHits is where the last sidebar frame drew things, for clicks and the wheel.
type sideAgentHit struct {
	key  subagents.Key
	tab  tabs.TabID
	rect image.Rectangle
	more bool
}

type sideHits struct {
	agents []sideAgentHit
	folds  []sideRowHit

	docs                    []sideDocHit
	rows                    []sideRowHit // agent rows, or the rail's tiles
	spaces                  []sideKeyHit // space lines, by space key
	members                 []sideRowHit
	runs                    []sideRunHit
	settings, settingsClose image.Rectangle
	filter                  image.Rectangle // the filter field; empty while it is not drawn
	search, plus            image.Rectangle // the Spaces header's icon buttons
	list                    image.Rectangle // the scrollable area, for wheel events
	tip                     image.Rectangle // the rail's tile tooltip, empty when none shows
	tipCall                 op.CallOp       // the rail's tooltip, drawn over the terminal by drawSideTip
	idleHead, idleMore      image.Rectangle // the idle group's heading, and its "N more" line
	scrollMax               int
	noMatches               bool // the filter hides every session
	// The selected space line and agent row (or rail tile), whole, when they
	// show in the list: where their fills go.
	selSpace, selRow sideSel
}

// sideSel is a selected line: what it is and where.
type sideSel struct {
	key  uint64
	rect image.Rectangle
}

// fitSide draws s at size within room px, cut with a trailing "…" when it is longer.
func (c *chrome) fitSide(gtx layout.Context, s string, size unit.Sp, room int, col color.NRGBA) (op.CallOp, image.Point) {
	return c.fitSideWeight(gtx, s, size, room, col, font.Normal)
}

// fitSideWeight is fitSide in the chrome font at weight w.
func (c *chrome) fitSideWeight(gtx layout.Context, s string, size unit.Sp, room int, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	call, sz, _ := c.fitSideText(gtx, s, size, room, col, w)
	return call, sz
}

// fitSideText is fitSideWeight that also returns the text it drew.
func (c *chrome) fitSideText(gtx layout.Context, s string, size unit.Sp, room int, col color.NRGBA, w font.Weight) (op.CallOp, image.Point, string) {
	s = cutRunes(c.fit(s), maxSideText)
	call, sz := c.labelW(gtx, s, size, col, w)
	for i := 0; i < 6 && sz.X > room && s != ""; i++ {
		n := utf8.RuneCountInString(s)
		keep := min(n*max(room, 0)/max(sz.X, 1), n-1)
		if keep < 2 {
			s = ""
		} else {
			s = cutRunes(s, keep)
		}
		call, sz = c.labelW(gtx, s, size, col, w)
	}
	if sz.X > room {
		call, sz = c.labelW(gtx, "", size, col, w)
		sz.X, s = 0, ""
	}
	return call, sz, s
}

// sideX is the left and right edge of the rows in a list width px wide: a gap
// stays on the side that faces the sheet.
func sideX(gtx layout.Context, width int, right bool) (x0, x1 int) {
	if right {
		return gtx.Dp(sideInset), width
	}
	return 0, width - gtx.Dp(sideInset)
}

// rowFill fills a selected or hovered row and returns the colour now under it.
// Every selection in the sidebar and rail is this fill: there is no accent bar.
func (c *chrome) rowFill(gtx layout.Context, r image.Rectangle, selected, hovered bool) color.NRGBA {
	col := c.surf.Shell
	switch {
	case selected:
		col = c.surf.Side
	case hovered:
		col = c.surf.Hover
	default:
		return col
	}
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(r, gtx.Dp(sideRadius)).Op(gtx.Ops))
	return col
}

// selFill is rowFill for a space, agent row or tile; under leaves the selected
// one's paint to the caller, which glides it, and keeps hover off it.
func (c *chrome) selFill(gtx layout.Context, r image.Rectangle, selected, hovered, under bool) color.NRGBA {
	if selected && under {
		return c.surf.Side
	}
	return c.rowFill(gtx, r, selected, hovered)
}

// sideMark draws a row's state mark in the square slot: the running ring, an
// amber dot with a halo for needs you, a green one for done, muted otherwise.
// under is the fill behind it.
func (c *chrome) sideMark(gtx layout.Context, slot image.Rectangle, mk mark, running bool, under color.NRGBA) {
	if running && mk == markNone {
		c.runningMark(gtx, slot)
		return
	}
	th, s := c.sideTheme(), slot.Dx()
	col, d := th.Muted, s/2
	switch mk {
	case markNeeds:
		col, d = th.Needs, (s*8+7)/14
	case markDone:
		col = th.Done
	}
	at := slot.Min.Add(image.Pt((s-d)/2, (s-d)/2))
	dot := image.Rectangle{Min: at, Max: at.Add(image.Pt(d, d))}
	if mk == markNeeds {
		halo := mix(under, col, 0.25) // opaque: Gio blends alpha far brighter
		paint.FillShape(gtx.Ops, halo, clip.Ellipse(dot.Inset(-(s*3+7)/14)).Op(gtx.Ops))
	}
	paint.FillShape(gtx.Ops, col, clip.Ellipse(dot).Op(gtx.Ops))
}

// closeMark records the drawn close cross rows share.
func (c *chrome) closeMark(gtx layout.Context, col color.NRGBA) (op.CallOp, image.Point) {
	sz := image.Pt(gtx.Dp(sideCloseIcon), gtx.Dp(sideCloseIcon))
	m := op.Record(gtx.Ops)
	c.icon(gtx, "close", image.Rectangle{Max: sz}, col)
	return m.Stop(), sz
}

// sideDot draws a state mark: an amber dot with a soft halo for needs you, green for
// done, an accent ring for running, muted otherwise.
func (c *chrome) sideDot(gtx layout.Context, d image.Rectangle, mk mark, running bool) {
	c.stateDot(gtx, d, mk, running, true)
}

// stateDot is sideDot; glow false leaves out the halo of a session that needs you.
func (c *chrome) stateDot(gtx layout.Context, d image.Rectangle, mk mark, running, glow bool) {
	ops := gtx.Ops
	if running && mk == markNone {
		c.runningMark(gtx, centeredMarkBox(d, gtx.Dp(14)))
		return
	}
	col, ok := c.dotColor(false, mk)
	if !ok {
		col = c.th.Muted
	}
	if mk == markNeeds && glow {
		h := gtx.Dp(3)
		halo := col
		halo.A = 0x40
		paint.FillShape(ops, halo, clip.Ellipse(image.Rect(d.Min.X-h, d.Min.Y-h, d.Max.X+h, d.Max.Y+h)).Op(ops))
	}
	paint.FillShape(ops, col, clip.Ellipse(d).Op(ops))
}

// centeredMarkBox gives the running symbol a bounded slot around the existing
// idle-dot center, keeping neighboring text and all non-running dots in place.
func centeredMarkBox(dot image.Rectangle, size int) image.Rectangle {
	at := dot.Min.Sub(image.Pt((size-dot.Dx())/2, (size-dot.Dy())/2))
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}
}

// runningMark is the approved still closed ring with a bright core. At 14px,
// the ring radius is 5.6px, its stroke 1.3px and the core radius 2.6px. All
// geometry stays inside slot; painting the still mark never requests a frame.
func (c *chrome) runningMark(gtx layout.Context, slot image.Rectangle) {
	if slot.Empty() {
		return
	}
	ops := gtx.Ops
	size := float32(min(slot.Dx(), slot.Dy()))
	cx, cy := float32(slot.Min.X)+float32(slot.Dx())/2, float32(slot.Min.Y)+float32(slot.Dy())/2
	// Fractional paths retain the same proportions at 1x and 2x, including
	// the smaller mark in the agents pill.
	circle := func(radius float32) clip.PathSpec {
		var p clip.Path
		p.Begin(ops)
		const k = float32(0.5522847498)
		p.MoveTo(f32.Pt(cx+radius, cy))
		p.CubeTo(f32.Pt(cx+radius, cy+k*radius), f32.Pt(cx+k*radius, cy+radius), f32.Pt(cx, cy+radius))
		p.CubeTo(f32.Pt(cx-k*radius, cy+radius), f32.Pt(cx-radius, cy+k*radius), f32.Pt(cx-radius, cy))
		p.CubeTo(f32.Pt(cx-radius, cy-k*radius), f32.Pt(cx-k*radius, cy-radius), f32.Pt(cx, cy-radius))
		p.CubeTo(f32.Pt(cx+k*radius, cy-radius), f32.Pt(cx+radius, cy-k*radius), f32.Pt(cx+radius, cy))
		p.Close()
		return p.End()
	}
	ring := c.th.Accent
	ring.A = 140 // approximately 55%, as approved
	paint.FillShape(ops, ring, clip.Stroke{Path: circle(size * 5.6 / 14), Width: size * 1.3 / 14}.Op())
	core := c.th.ToastGo
	if core == c.th.Accent {
		core = mix(c.th.Accent, c.th.ActiveFG, 0.2)
	}
	if !c.animate {
		paint.FillShape(ops, core, clip.Outline{Path: circle(size * 2.6 / 14)}.Op())
		return
	}
	// Animated (Settings, Appearance, Animated status): a bright arc runs around the ring
	// and the core breathes, once per statusAnimPeriod. The window wakes for each phase.
	c.animDrawn = true
	phase := float64(gtx.Now.UnixNano()%int64(statusAnimPeriod)) / float64(statusAnimPeriod)
	radius := size * 5.6 / 14
	start := phase*2*math.Pi - math.Pi/2
	var arc clip.Path
	arc.Begin(ops)
	arc.MoveTo(f32.Pt(cx+radius*float32(math.Cos(start)), cy+radius*float32(math.Sin(start))))
	arc.ArcTo(f32.Pt(cx, cy), f32.Pt(cx, cy), 1.9)
	paint.FillShape(ops, c.th.Accent, clip.Stroke{Path: arc.End(), Width: size * 1.6 / 14}.Op())
	core.A = uint8(float64(core.A) * (0.65 + 0.35*(0.5+0.5*math.Sin(phase*2*math.Pi-math.Pi/2))))
	paint.FillShape(ops, core, clip.Outline{Path: circle(size * 2.6 / 14)}.Op())
}

// lineEditor draws a sidebar text field's editor in r, gap in from its left, and ph
// while it is empty.
func (c *chrome) lineEditor(gtx layout.Context, ed *widget.Editor, r image.Rectangle, ph string, phCol color.NRGBA, gap int) {
	c.lineEditorSize(gtx, ed, r, ph, phCol, gap, 12)
}

// lineEditorSize is lineEditor with the text size of what it stands in for.
func (c *chrome) lineEditorSize(gtx layout.Context, ed *widget.Editor, r image.Rectangle, ph string, phCol color.NRGBA, gap int, size unit.Sp) {
	ops, th := gtx.Ops, c.sideTheme()
	_, line := c.label(gtx, "Ag", size, th.ActiveFG)
	at := image.Pt(r.Min.X+gap, r.Min.Y+(r.Dy()-line.Y)/2)
	if ed.Len() == 0 && ph != "" {
		call, _ := c.fitSide(gtx, ph, size, r.Dx()-2*gap, phCol)
		place(ops, call, at)
	}
	rec := op.Record(ops)
	paint.ColorOp{Color: th.ActiveFG}.Add(ops)
	fg := rec.Stop()
	rec = op.Record(ops)
	paint.ColorOp{Color: tint(th.Accent, 0x55)}.Add(ops)
	sel := rec.Stop()
	eg := gtx
	eg.Constraints = layout.Exact(image.Pt(max(r.Dx()-2*gap, 1), line.Y))
	t := op.Offset(at).Push(ops)
	ed.Layout(eg, c.shaper, font.Font{Typeface: chromeFace}, size, fg, sel)
	t.Pop()
}

func fillGlyph(ops *op.Ops, col color.NRGBA, r image.Rectangle, glyph clip.Op) {
	cl := clip.Rect(r).Push(ops)
	paint.FillShape(ops, col, glyph)
	cl.Pop()
}

// The workspaces section's line heights in dp: its heading, a run's header, a
// member and the space under the last one.
const sideRunHeadH, sideRunH, sideMemberH, sideRunPad = 32, 30, 26, 4

// sideRuns draws the workspaces section from secTop to the bottom: a heading, then per
// run its name with all up / N ready / N down and one line per member, with its alert dot and,
// while hovered, its close mark.
func (c *chrome) sideRuns(gtx layout.Context, h *sideHits, m sideModel, st sideState, secTop int, size image.Point, closeCall op.CallOp, closeSize image.Point) {
	ops, th := gtx.Ops, c.sideTheme()
	x0, x1 := sideX(gtx, size.X, st.right)
	pad, gap, hitPad := gtx.Dp(sidePad), gtx.Dp(8), gtx.Dp(4)
	hdH, runH, memH := gtx.Dp(sideRunHeadH), gtx.Dp(sideRunH), gtx.Dp(sideMemberH)
	area := image.Rect(0, secTop, size.X, size.Y)
	paint.FillShape(ops, th.Chrome, clip.Rect(area).Op())
	cl := clip.Rect(area).Push(ops)
	defer cl.Pop()

	y := secTop
	call, sz := c.labelW(gtx, "Workspaces", 12, th.Muted, font.Medium)
	place(ops, call, image.Pt(x0+pad, y+(hdH-sz.Y)/2))
	y += hdH
	whole := func(r image.Rectangle) bool { return r.Max.Y <= size.Y }

	remaining := 0 // members still to place, so a capped section can say how many are left
	for _, run := range m.Runs {
		if !st.runFolded[run.Run] {
			remaining += len(run.Members)
		}
	}
	hidden, moreY := 0, 0
	for _, run := range m.Runs {
		folded := st.runFolded[run.Run]
		hd := image.Rect(x0, y, x1, y+runH)
		y += runH
		if whole(hd) {
			state, scol := runHeaderState(run, th)
			sCall, sSize := c.label(gtx, state, 11.5, scol)
			sx := hd.Max.X - pad - sSize.X
			place(ops, sCall, image.Pt(sx, hd.Min.Y+(runH-sSize.Y)/2))
			hit := sideRunHit{run: run.Run, rect: hd}
			if folded && run.Mark != markNone {
				// Folded, the members' lines are gone, so the header carries their strongest mark.
				sx = c.alertDot(gtx, sx, hd.Min.Y+runH/2, run.Mark)
				hit.mark = run.Mark
			}
			chev := "down"
			if folded {
				chev = "chevright"
			}
			side := gtx.Dp(10)
			at := image.Pt(hd.Min.X+pad, hd.Min.Y+(runH-side)/2)
			c.icon(gtx, chev, image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}, th.Muted)
			nx := at.X + side + gap
			nCall, nSize := c.fitSideWeight(gtx, run.Name, 13, sx-gap-nx, th.ActiveFG, font.SemiBold)
			place(ops, nCall, image.Pt(nx, hd.Min.Y+(runH-nSize.Y)/2))
			h.runs = append(h.runs, hit)
		}
		if folded {
			continue
		}
		for _, mem := range run.Members {
			r := image.Rect(x0, y, x1, y+memH)
			y += memH
			remaining--
			// Keep the last slot for "+N more" while members remain after this one.
			limit := size.Y
			if remaining > 0 {
				limit -= memH
			}
			if r.Max.Y > limit {
				if hidden == 0 {
					moreY = r.Min.Y
				}
				hidden++
				continue
			}
			on := mem.ID != 0 && (mem.ID == st.shown || mem.ID == st.docked) && !st.settingsOn
			c.rowFill(gtx, r, on, mem.ID != 0 && st.hover == mem.ID)
			bar := image.Rect(r.Min.X+pad, r.Min.Y+gtx.Dp(6), r.Min.X+pad+gtx.Dp(3), r.Max.Y-gtx.Dp(6))
			paint.FillShape(ops, c.memberColor(mem.Color), clip.UniformRRect(bar, gtx.Dp(1)).Op(ops))
			scol := th.Muted
			if mem.Down {
				scol = th.UsageHigh
			} else if mem.Mark == markNeeds {
				scol = th.Needs
			}
			hit := sideRowHit{id: mem.ID, rect: r}
			end, mid := r.Max.X-pad, r.Min.Y+memH/2
			if st.hover == mem.ID && mem.ID != 0 {
				cx := end - closeSize.X
				place(ops, closeCall, image.Pt(cx, mid-closeSize.Y/2))
				hit.close = image.Rect(cx-hitPad, r.Min.Y, r.Max.X, r.Max.Y)
				end = cx - gap
			}
			sCall, sSize := c.label(gtx, mem.Status, 11.5, scol)
			sx := end - sSize.X
			place(ops, sCall, image.Pt(sx, mid-sSize.Y/2))
			if mem.Mark != markNone {
				sx = c.alertDot(gtx, sx, mid, mem.Mark)
				hit.mark = mem.Mark
			}
			tx := bar.Max.X + gap
			fg := th.Folder
			if on {
				fg = th.ActiveFG
			}
			tCall, tSize := c.fitSide(gtx, mem.Title, 12.5, sx-gap-tx, fg)
			place(ops, tCall, image.Pt(tx, mid-tSize.Y/2))
			if mem.ID != 0 {
				h.members = append(h.members, hit)
			}
		}
	}
	if hidden > 0 {
		mCall, mSize := c.label(gtx, "+"+strconv.Itoa(hidden)+" more", 11.5, th.Muted)
		place(ops, mCall, image.Pt(x0+pad, moreY+(memH-mSize.Y)/2))
	}
}

const (
	// maxMemberLabel bounds the "› title" a folded group header adds for the shown session.
	maxMemberLabel = 16
	// maxStackDots bounds a group header's dots, so a big group cannot widen it.
	maxStackDots = 4
)

// cutRunes shortens s to n runes with a trailing "…"; short text is not copied.
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// shortFolder is the last two parts of a member's folder, enough to tell members apart.
func shortFolder(dir string) string {
	if dir == "" {
		return ""
	}
	dir = filepath.Clean(dir)
	parent := filepath.Dir(dir)
	if parent == dir || filepath.Base(parent) == parent || parent == filepath.VolumeName(parent)+string(filepath.Separator) {
		return filepath.Base(dir)
	}
	return filepath.Join(filepath.Base(parent), filepath.Base(dir))
}

// memberColor maps a recipe color through the theme's ANSI colors.
func (c *chrome) memberColor(name string) color.NRGBA {
	switch name {
	case "red":
		return c.ansi[1]
	case "green":
		return c.ansi[2]
	case "yellow":
		return c.ansi[3]
	case "blue":
		return c.ansi[4]
	case "magenta":
		return c.ansi[5]
	case "cyan":
		return c.ansi[6]
	}
	return c.th.Muted
}

// badgeColor is an alert mark's color: amber while it needs you, green when done.
func (c *chrome) badgeColor(m mark) color.NRGBA {
	switch m {
	case markNeeds:
		return c.th.Needs
	case markDone:
		return c.th.Done
	}
	return c.th.Muted
}

// alertDot draws a mark's dot centred on mid, ending a gap left of right, and
// returns its left edge.
func (c *chrome) alertDot(gtx layout.Context, right, mid int, mk mark) int {
	d, gap := gtx.Dp(6), gtx.Dp(6)
	x := right - gap - d
	paint.FillShape(gtx.Ops, c.badgeColor(mk), clip.Ellipse(image.Rect(x, mid-d/2, x+d, mid-d/2+d)).Op(gtx.Ops))
	return x
}

// sideInk is the sidebar's text colors, nudged just far enough to read at 4.5:1 on
// the shell, a selected or hovered row and the filter field in every theme, and on
// the tooltip (spec 5). line is the faint tree line.
type sideInk struct{ title, folder, muted, needs, done, high, kind, line, chipLead, chipBG, tipFG, tipBG color.NRGBA }

func (c *chrome) sideInk() sideInk {
	if c.inkFor == c.th && c.inkMag == c.ansi[5] && c.inkSurf == c.surf {
		return c.ink
	}
	th, s := c.th, c.surf
	read := func(fg color.NRGBA) color.NRGBA {
		for _, bg := range [...]color.NRGBA{s.Shell, s.Side, s.Hover, s.Sheet} {
			fg = render.Readable(fg, bg)
		}
		return fg
	}
	var k sideInk
	k.chipBG = mix(s.Shell, th.Accent, 0.08)
	// Muted and amber text also sit on the chip, a touch nearer the accent than the sidebar.
	k.muted = read(render.Readable(th.Muted, k.chipBG))
	k.needs = read(render.Readable(th.Needs, k.chipBG))
	k.title, k.folder = read(th.ActiveFG), read(th.Folder)
	k.done, k.high = read(th.Done), read(th.UsageHigh)
	k.kind = read(c.memberColor("magenta"))
	faint := float32(0.08)
	if isLight(s.Sheet) {
		faint = 0.12
	}
	k.line = mix(s.Shell, th.ActiveFG, faint)
	k.chipLead = render.Readable(mix(th.Accent, th.ActiveFG, 0.35), k.chipBG)
	k.tipBG = th.ToastBG
	k.tipFG = render.Readable(th.ToastFG, th.ToastBG)
	c.ink, c.inkFor, c.inkMag, c.inkSurf = k, c.th, c.ansi[5], c.surf
	return k
}

// sideTheme is the theme with the sidebar's text colors nudged by sideInk.
func (c *chrome) sideTheme() theme.Chrome {
	th, k := c.th, c.sideInk()
	th.ActiveFG, th.Folder, th.Muted = k.title, k.folder, k.muted
	th.Needs, th.Done, th.UsageHigh = k.needs, k.done, k.high
	th.Chrome = c.surf.Shell // the sidebar sits on the shell
	return th
}

// runHeaderState is a workspace header's state text and color: "N down" in red
// when any member is down, else "N ready" muted when any member's commands
// finished (no server may be running there, #118), else "all up".
func runHeaderState(run sideRun, th theme.Chrome) (string, color.NRGBA) {
	switch {
	case run.Down > 0:
		return strconv.Itoa(run.Down) + " down", th.UsageHigh
	case run.NotStarted > 0:
		return strconv.Itoa(run.NotStarted) + " not started", th.Muted
	case run.Ready > 0:
		return strconv.Itoa(run.Ready) + " ready", th.Muted
	}
	return "all up", th.Done
}

func (c *chrome) fitMonoText(gtx layout.Context, s string, size unit.Sp, room int, col color.NRGBA, w font.Weight) (op.CallOp, image.Point, string) {
	s = cutRunes(c.fit(s), maxSideText)
	call, sz := c.labelMonoW(gtx, s, size, col, w)
	for i := 0; i < 6 && sz.X > room && s != ""; i++ {
		n := utf8.RuneCountInString(s)
		keep := min(n*max(room, 0)/max(sz.X, 1), n-1)
		if keep < 2 {
			s = ""
		} else {
			s = cutRunes(s, keep)
		}
		call, sz = c.labelMonoW(gtx, s, size, col, w)
	}
	if sz.X > room {
		call, sz = c.labelMonoW(gtx, "", size, col, w)
		sz.X, s = 0, ""
	}
	return call, sz, s
}

func (c *chrome) fitMono(g layout.Context, s string, z unit.Sp, room int, col color.NRGBA) (op.CallOp, image.Point) {
	a, b, _ := c.fitMonoText(g, s, z, room, col, font.Normal)
	return a, b
}

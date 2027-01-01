package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// crumb is what the title bar says about the view in front (spec 5.1): the
// shown session by the sidebar's naming rule, or the page that covers it.
func (win *window) crumb() crumbParts {
	if d := win.shownDoc(); d != nil {
		repo := d.repo
		if repo == d.name {
			repo = ""
		}
		return crumbParts{Repo: repo, Title: d.name}
	}
	switch {
	case win.set.shown:
		return crumbParts{Title: "Settings"}
	case win.board.open:
		return crumbParts{Title: "Agents"}
	}
	t := win.mgr.Active()
	if t == nil {
		return crumbParts{}
	}
	title, repo := win.sessionName(t.ID)
	if repo == title {
		repo = ""
	}
	a := win.agentOf(t.ID)
	c := crumbParts{Repo: repo, Title: title, Cmd: crumbCommand(a.command)}
	switch {
	case win.alerts.markOf(t.ID) == markNeeds:
		c.State = "needs"
	case a.running:
		c.State = "running"
	case win.alerts.markOf(t.ID) == markDone:
		c.State = "done"
	}
	return c
}

// titleDimsFor is the bar's sizes at this scale.
func titleDimsFor(gtx layout.Context) titleDims {
	return titleDims{
		BarH: gtx.Dp(barDp), Btn: gtx.Dp(32), BtnH: gtx.Dp(32), CapW: gtx.Dp(46),
		Pad: gtx.Dp(18), LeadPad: gtx.Dp(12), Gap: gtx.Dp(8), LightsGap: gtx.Dp(14),
		SearchMin: gtx.Dp(190), SearchMax: gtx.Dp(380), SearchH: gtx.Dp(32), KeyPad: gtx.Dp(6),
	}
}

// titleWord is the app's name at the bar's left. The logo is left out there on
// purpose: the owner found it odd beside the window buttons.
const titleWord = "Kaze"

// drawBar lays out and draws the shared title bar (spec 5) and records its
// layout for input.
func (win *window) drawBar(gtx layout.Context, barH int) {
	ops, c, th := gtx.Ops, win.ui, win.ui.th
	size := image.Pt(gtx.Constraints.Max.X, barH)
	d := titleDimsFor(gtx)
	d.BarH = barH
	lights := 0
	if !win.custom {
		lights = int(win.lights.Inset()*float64(gtx.Metric.PxPerDp) + 0.5)
	}
	side := win.side.w
	if side > 0 {
		side += gtx.Dp(gutterDp) // the lead strip ends at the sheet's edge
	}
	key := win.keyText("palette")
	measure := func(s string, mono bool) int {
		face := font.Font{Typeface: chromeFace, Weight: font.SemiBold}
		size := unit.Sp(12.5)
		if mono {
			face, size = font.Font{Typeface: monoFace}, 11.5
		}
		return c.textWidth(gtx, s, size, face)
	}
	// Use the same font/locale invalidation as the status cache.
	if win.titleCache.locale != gtx.Locale {
		win.titleCache.valid = false
		win.titleCache.locale = gtx.Locale
	}
	word := titleWord
	profile, enabled := win.currentProfile()
	profileW := 0
	if enabled {
		profileW = min(gtx.Dp(164), measure(profile.Name, false)+gtx.Dp(49))
	}
	wordFace, wordSize := font.Font{Typeface: chromeFace, Weight: font.Bold}, unit.Sp(13)
	right := win.sideRight()
	b := win.titleCache.layout(titleIn{Size: size, Mac: !win.custom, LightsW: lights, SideW: side,
		Right: right, SideFull: win.side.mode == sideFull, Crumb: win.crumb(),
		Key: key, ProfileW: profileW, WordW: c.textWidth(gtx, word, wordSize, wordFace), Dims: d, Measure: measure}, gtx.Metric, c.shaper)
	win.titleCache.font = c.shaper
	win.bar = b
	win.lights.setDrag(b.Drag, gtx.Metric.PxPerDp)

	// The bar sits on the shell like the sidebar and status bar; no lines.
	bg := c.surf.Shell
	paint.FillShape(ops, bg, clip.Rect{Max: size}.Op())

	if w := b.Word; !w.Empty() {
		call, sz := c.labelW(gtx, word, wordSize, c.bars.title, font.Bold)
		place(ops, call, image.Pt(w.Min.X, w.Min.Y+(w.Dy()-sz.Y)/2))
	}
	win.profiles.anchor = b.Profile
	if enabled {
		win.profileButton(gtx, b.Profile, profile)
	}
	win.drawCrumb(gtx, b)
	c.drawSearchField(gtx, b, key, win.caption.hover == capSearch)

	icon := func(btn captionButton, r image.Rectangle, name string) {
		if r.Empty() {
			return
		}
		fg := c.bars.muted
		if _, ok := c.captionBG(btn, win.caption); ok {
			fill := c.bars.iconHover
			if win.caption.pressed == btn {
				fill = c.bars.iconPress
			}
			paint.FillShape(ops, fill, clip.UniformRRect(r, gtx.Dp(10)).Op(ops))
			fg = c.bars.title
		}
		c.toolIcon(gtx, name, r, fg)
	}
	toggle := "panel"
	if right {
		toggle = "panelRight"
	}
	icon(capToggle, b.Toggle, toggle)
	icon(capAgents, b.Agents, "agents")
	icon(capGear, b.Gear, "cog")
	win.drawAgentsBadge(gtx, b.Agents)
	for i, r := range b.Buttons {
		if r.Empty() {
			continue
		}
		btn := captionButton(i + 1)
		fg := th.CapGlyph
		if bgc, ok := c.captionBG(btn, win.caption); ok {
			paint.FillShape(ops, bgc, clip.Rect(r).Op())
			fg = th.ActiveFG
		}
		cl := clip.Rect(r).Push(ops)
		paint.FillShape(ops, fg, captionGlyph(gtx, btn, r, win.maximized))
		cl.Pop()
	}
}

// drawAgentsBadge is the Agents button's count: running and waiting
// subagents, amber when anything waits on the owner.
func (win *window) drawAgentsBadge(gtx layout.Context, r image.Rectangle) {
	n := win.subs.Active(0)
	if n == 0 || r.Empty() {
		return
	}
	ops, c, th := gtx.Ops, win.ui, win.ui.th
	_, waiting, _ := win.subs.Board()
	bcol, fg := th.Accent, c.bars.badge
	if len(waiting) > 0 || len(win.subs.SessionWaits()) > 0 {
		bcol, fg = th.Needs, c.bars.badgeNeeds
	}
	call, sz := c.labelW(gtx, strconv.Itoa(min(n, 99)), 9.5, fg, font.Bold)
	h := gtx.Dp(15)
	w := max(h, sz.X+gtx.Dp(8))
	box := image.Rect(r.Max.X-w+gtx.Dp(2), r.Min.Y-gtx.Dp(1), r.Max.X+gtx.Dp(2), r.Min.Y-gtx.Dp(1)+h)
	ring := box.Inset(-gtx.Dp(2))
	paint.FillShape(ops, c.surf.Shell, clip.UniformRRect(ring, ring.Dy()/2).Op(ops))
	paint.FillShape(ops, bcol, clip.UniformRRect(box, box.Dy()/2).Op(ops))
	place(ops, call, image.Pt(box.Min.X+(box.Dx()-sz.X)/2, box.Min.Y+(box.Dy()-sz.Y)/2))
}

// crumbDot is where the crumb's state mark goes, at its left edge. It sits in
// by 3dp so its centered 14dp running-mark slot stays inside the crumb clip.
func crumbDot(gtx layout.Context, r image.Rectangle) image.Rectangle {
	d, mid, x := gtx.Dp(9), r.Min.Y+r.Dy()/2, r.Min.X+gtx.Dp(3)
	return image.Rect(x, mid-d/2, x+d, mid-d/2+d)
}

// crumbGeom is where the crumb's parts were last drawn, empty when left out.
type crumbGeom struct{ Dot, Title, Cmd, Pill image.Rectangle }

// crumbFit decides what of the crumb fits in avail px, from each part's width
// with its gap. Parts go whole: the command, then the repo. The title is then
// shortened; the pill goes rather than leave it shorter than minTitle.
func crumbFit(avail, repo, title, minTitle, cmd, pill int) (showRepo, showCmd, showPill bool, titleRoom int) {
	if repo+title+cmd+pill > avail {
		cmd = 0
	}
	if repo+title+cmd+pill > avail {
		repo = 0
	}
	if repo+title+cmd+pill > avail && min(title, minTitle)+pill > avail {
		pill = 0
	}
	return repo > 0, cmd > 0, pill > 0, max(avail-repo-cmd-pill, 0)
}

// drawCrumb draws the session crumb: state mark, repo / title, command, state pill.
func (win *window) drawCrumb(gtx layout.Context, b titleLayout) {
	r := b.Crumb
	win.crumbGeom = crumbGeom{}
	if r.Empty() {
		return
	}
	ops, c := gtx.Ops, win.ui
	cp := b.CrumbShow
	gap := gtx.Dp(8)
	mid := r.Min.Y + r.Dy()/2
	cl := clip.Rect(r).Push(ops)
	defer cl.Pop()
	x := r.Min.X
	if cp.State != "" {
		if r.Dx() < gtx.Dp(15) {
			return // not even the mark fits
		}
		dot := crumbDot(gtx, r)
		mk := markNone
		switch cp.State {
		case "needs":
			mk = markNeeds
		case "done":
			mk = markDone
		}
		c.stateDot(gtx, dot, mk, cp.State == "running", true)
		win.crumbGeom.Dot = dot
		x = dot.Min.X + gtx.Dp(9) + gap
	}

	var repo, slash, cmd, pill op.CallOp
	var repoSz, slashSz, cmdSz, pillSz image.Point
	var repoW, titleW, minTitle, cmdW, pillW int
	if cp.Repo != "" {
		repo, repoSz = c.labelW(gtx, cp.Repo, 12.5, c.bars.muted, font.Medium)
		slash, slashSz = c.labelW(gtx, "/", 12.5, c.bars.muted, font.Medium)
		repoW = repoSz.X + gap + slashSz.X + gap
	}
	if cp.Title != "" {
		face := font.Font{Typeface: chromeFace, Weight: font.SemiBold}
		titleW = c.textWidth(gtx, cp.Title, 12.5, face)
		minTitle = c.textWidth(gtx, "abcdef…", 12.5, face)
	}
	if cp.Cmd != "" {
		cmd, cmdSz = c.labelMono(gtx, cp.Cmd, 11.5, c.bars.goInk)
		cmdW = gap + cmdSz.X
	}
	if s := statePill(cp.State); s != "" {
		ink := c.bars.run
		switch cp.State {
		case "needs":
			ink = c.bars.wait
		case "done":
			ink = c.bars.ok
		}
		pill, pillSz = c.pill(gtx, s, ink)
		pillW = gap + pillSz.X
	}
	showRepo, showCmd, showPill, room := crumbFit(r.Max.X-x, repoW, titleW, minTitle, cmdW, pillW)

	if showRepo {
		place(ops, repo, image.Pt(x, mid-repoSz.Y/2))
		x += repoSz.X + gap
		place(ops, slash, image.Pt(x, mid-slashSz.Y/2))
		x += slashSz.X + gap
	}
	if cp.Title != "" {
		call, sz := c.fitSideW(gtx, cp.Title, 12.5, room, c.bars.title, font.SemiBold)
		if sz.X > 0 {
			place(ops, call, image.Pt(x, mid-sz.Y/2))
			win.crumbGeom.Title = image.Rect(x, r.Min.Y, x+sz.X, r.Max.Y)
			x += sz.X
		}
	}
	if showCmd {
		x += gap
		place(ops, cmd, image.Pt(x, mid-cmdSz.Y/2))
		win.crumbGeom.Cmd = image.Rect(x, r.Min.Y, x+cmdSz.X, r.Max.Y)
		x += cmdSz.X
	}
	if showPill {
		x += gap
		at := image.Pt(x, mid-pillSz.Y/2)
		place(ops, pill, at)
		win.crumbGeom.Pill = image.Rectangle{Min: at, Max: at.Add(pillSz)}
	}
}

// searchKeyShown is whether the search field draws the palette's key cap:
// never when the palette has no shortcut.
func searchKeyShown(b titleLayout, key string) bool {
	return key != "" && (!b.SearchIconOnly || b.SearchKey)
}

// drawSearchField is the search field that opens the palette: a sheet
// coloured field with the search icon, the placeholder and the key cap.
func (c *chrome) drawSearchField(gtx layout.Context, b titleLayout, key string, hover bool) {
	r := b.Search
	if r.Empty() {
		return
	}
	ops := gtx.Ops
	fill := c.surf.Sheet
	if hover {
		fill = c.surf.Hover
	}
	paint.FillShape(ops, fill, clip.UniformRRect(r, gtx.Dp(10)).Op(ops))
	is, x := gtx.Dp(15), r.Min.X+gtx.Dp(11)
	if b.SearchIconOnly && !b.SearchKey {
		x = r.Min.X + (r.Dx()-is)/2
	}
	y := r.Min.Y + (r.Dy()-is)/2
	c.icon(gtx, "search", image.Rect(x, y, x+is, y+is), c.bars.field)
	right := r.Max.X - gtx.Dp(6)
	if searchKeyShown(b, key) {
		call, sz := c.keyCap(gtx, key)
		place(ops, call, image.Pt(right-sz.X, r.Min.Y+(r.Dy()-sz.Y)/2))
		right -= sz.X + gtx.Dp(9)
	}
	if !b.SearchIconOnly {
		tx := x + is + gtx.Dp(9)
		call, sz := c.fitSideW(gtx, "Search sessions, skills, commands", 13, max(right-tx, 0), c.bars.field, font.Normal)
		place(ops, call, image.Pt(tx, r.Min.Y+(r.Dy()-sz.Y)/2))
	}
}

// fitSideW is fitSide in the UI font at a weight: s cut with an ellipsis to room.
func (c *chrome) fitSideW(gtx layout.Context, s string, size unit.Sp, room int, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	call, sz := c.labelW(gtx, s, size, col, w)
	if sz.X <= room {
		return call, sz
	}
	r := []rune(s)
	lo, hi := 0, len(r)-1 // the longest prefix that fits with an ellipsis
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if _, m := c.labelW(gtx, string(r[:mid])+"…", size, col, w); m.X <= room {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo > 0 {
		return c.labelW(gtx, string(r[:lo])+"…", size, col, w)
	}
	return op.CallOp{}, image.Point{}
}

// crumbCommand is a command short enough for the title bar: a plugin's
// namespaced command shows only its own name, and anything longer than 24
// runes is cut with an ellipsis. The sidebar and palette keep the full name.
func crumbCommand(cmd string) string {
	if i := strings.LastIndexByte(cmd, ':'); i >= 0 && strings.HasPrefix(cmd, "/") {
		cmd = "/" + cmd[i+1:]
	}
	if r := []rune(cmd); len(r) > 24 {
		return string(r[:23]) + "…"
	}
	return cmd
}

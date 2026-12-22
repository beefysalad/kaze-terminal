package ui

import (
	"gioui.org/f32"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/mdoc"
	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// Panel sizes in dp (mockups docs/design/agent-pane-dock-mockup.html and
// docs/design/dock-tabs-mockup.html).
const (
	dockHandleDp = 6
	dockPromptDp = 24
	dockRowDp    = 20
	dockPadDp    = 12
	dockTabsDp   = 32 // the tab row
	dockSubDp    = 26 // an agent tab's sub-header
	dockTabMinDp = 72 // a tab's usual least width; names are cut below it
	// A crowded row goes under dockTabMinDp. A tab without a close button
	// stops at the floor, which still shows a dot and a few characters; the
	// selected one at dockTabOnMinDp, which also holds its close button.
	// dockTabBareDp is a lone tab's last resort.
	dockTabFloorDp = 56
	dockTabOnMinDp = 80
	dockTabBareDp  = 28
	dockTabTextDp  = 30  // the least name a close button may leave a tab
	dockTabMaxDp   = 200 // a tab's most width
)

// mdMarks drops inline markdown marks from a one-line preview.
var mdMarks = strings.NewReplacer("**", "", "__", "", "`", "")

// mdCache is one markdown text parsed and laid out, kept until the text,
// width, metric or shaper changes.
type mdCache struct {
	src    string
	width  int
	metric unit.Metric
	shaper *text.Shaper
	lay    docLayout
	ok     bool
}

// dockCache holds a panel's laid-out markdown. Notes are keyed by their text,
// since the transcript drops old messages off the front and indexes shift.
type dockCache struct {
	notes          map[string]*mdCache
	prompt, report mdCache
	parses         int // markdown parses so far; tests count them
}

// dockLink is a clickable link drawn in the panel.
type dockLink struct {
	r   image.Rectangle
	url string
}

// dockTabHit is one tab drawn in the tab row: its entry index, the tab, its ×
// and where its text was painted.
type dockTabHit struct {
	i                  int
	rect, close, label image.Rectangle
}

// dockHits is where the panel's parts were drawn last frame, in window px.
// header is an agent tab's sub-header.
type dockHits struct {
	panel, handle, row, header, actTab, repTab, copy, reader, expand, hide, prompt, finish, body image.Rectangle
	tabs                                                                                         []dockTabHit
	links                                                                                        []dockLink
	scrollMax                                                                                    int
	mode, modeRead, modeEvery                                                                    image.Rectangle // the Activity's mode row and its Readable / Every step buttons
	steps                                                                                        []readHit       // readable steps with a detail to open
}

// dockPalette is the panel's text colors on one background, each nudged to
// at least 4.5:1 so every theme stays readable.
type dockPalette struct{ text, muted, accent, needs, done, kind color.NRGBA }

func (c *chrome) dockColors(bg color.NRGBA) dockPalette {
	r := func(fg color.NRGBA) color.NRGBA { return render.Readable(fg, bg) }
	return dockPalette{text: r(c.th.ActiveFG), muted: r(c.th.Muted), accent: r(c.th.Accent), needs: r(c.th.Needs), done: r(c.th.Done), kind: r(c.memberColor("magenta"))}
}

// mdLayout is src laid out width px wide at the panel's scale, from c unless
// something it depends on changed.
func (win *window) mdLayout(gtx layout.Context, cache *dockCache, c *mdCache, src string, width int) *docLayout {
	if c.ok && c.src == src && c.width == width && c.metric == gtx.Metric && c.shaper == win.ui.shaper {
		return &c.lay
	}
	d := mdoc.Parse([]byte(src))
	cache.parses++
	win.fitDoc(d)
	c.lay = win.layoutMarkdown(gtx, d, width, panelStyle)
	c.src, c.width, c.metric, c.shaper, c.ok = src, width, gtx.Metric, win.ui.shaper, true
	return &c.lay
}

// dockReport is a's report for Copy and the Report tab: the panel's
// (or the board preview's) transcript chain when it has one, else the hook's
// (#85 fallback order).
func (win *window) dockReport(a *subagents.Agent) string {
	for _, d := range win.dock.by {
		for _, e := range d.entries {
			if s := e.view; s != nil && s.agent == a.Key && s.tr != nil && s.tr.Available {
				return s.tr.Report(a.Report)
			}
		}
	}
	if p := &win.board.prev; p.agent == a.Key && p.tr != nil && p.tr.Available {
		return p.tr.Report(a.Report) // the board's preview read it
	}
	return new(subagents.Transcript).Report(a.Report)
}

// dockTick reads s's transcript at most once per agentTranscriptPoll while
// the panel is drawn, and says when to look again: never once a finished
// agent's transcript has been read after it ended. Drawing calls it only.
func (win *window) dockTick(s *dockSession, a *subagents.Agent, now time.Time) (time.Time, bool) {
	path := win.agentTranscriptPath(a)
	if path == "" {
		s.dropTranscript()
		return time.Time{}, false
	}
	if s.tr == nil || s.trPath != path || s.trStarted != a.Started {
		s.tr, s.trPath, s.trStarted, s.trAt = &subagents.Transcript{}, path, a.Started, time.Time{}
	}
	if !now.Before(s.trAt.Add(agentTranscriptPoll)) {
		_ = s.tr.Read(path)
		s.trAt = now
	}
	if a.State == subagents.Done && s.trAt.After(a.Ended) && (s.tr.AtEnd() || !s.tr.Available) {
		return time.Time{}, false // read to the end (or found missing) after it finished: nothing more will come
	}
	return s.trAt.Add(agentTranscriptPoll), true
}

// drawDock draws session's panel d in r: the handle, the tab row and the
// shown tab, and takes their input areas.
func (win *window) drawDock(gtx layout.Context, session tabs.TabID, d *dockDeck, r image.Rectangle) {
	ops := gtx.Ops
	dp := gtx.Dp
	win.dock.texts = win.dock.texts[:0]
	h := dockHits{panel: r, tabs: win.dock.hits.tabs[:0], links: win.dock.hits.links[:0], steps: win.dock.hits.steps[:0]}
	paint.FillShape(ops, win.pal.BG, clip.Rect(r).Op())
	// The handle is a gutter of the shell with a soft grip. It is drawn before
	// the panel's clip: its upper corners round the terminal above.
	h.handle = image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+dp(dockHandleDp))
	win.ui.dockGutter(gtx, h.handle)
	grip := image.Rect(r.Min.X+r.Dx()/2-dp(18), h.handle.Min.Y+dp(1), r.Min.X+r.Dx()/2+dp(18), h.handle.Min.Y+dp(5))
	paint.FillShape(ops, mix(win.ui.surf.Shell, win.ui.th.ActiveFG, 0.22), clip.UniformRRect(grip, dp(2)).Op(ops))
	cl := clip.Rect(r).Push(ops)
	defer cl.Pop()

	win.drawDockTabs(gtx, d, r, &h)
	body := image.Rect(r.Min.X, min(h.row.Max.Y, r.Max.Y), r.Max.X, r.Max.Y)
	member := false
	if e := d.shown(); e != nil && e.view != nil {
		if a := win.subs.Get(e.view.agent); a != nil {
			win.drawDockAgent(gtx, e.view, a, body, &h)
		}
	} else if e != nil {
		member = true
		h.body = body
		win.drawDockMember(gtx, e.member, body)
	}
	win.dock.hits = h

	// Input areas: the body and prompt first, then the headers, then the handle on top.
	area := clip.Rect(h.body).Push(ops)
	if !member { // a member's body is its terminal's (drawDockMember)
		event.Op(ops, &win.dock.body)
	}
	area.Pop()
	for _, b := range []image.Rectangle{h.header, h.prompt} {
		if !b.Empty() {
			area = clip.Rect(b).Push(ops)
			event.Op(ops, &win.dock.head)
			area.Pop()
		}
	}
	area = clip.Rect(h.row).Push(ops)
	event.Op(ops, &win.dock.row)
	area.Pop()
	for _, b := range []image.Rectangle{h.actTab, h.repTab, h.copy, h.reader, h.expand, h.hide, h.prompt, h.finish} {
		if !b.Empty() {
			area = clip.Rect(b).Push(ops)
			pointer.CursorPointer.Add(ops)
			area.Pop()
		}
	}
	for _, t := range h.tabs {
		area = clip.Rect(t.rect).Push(ops)
		pointer.CursorPointer.Add(ops)
		area.Pop()
	}
	for _, l := range h.links {
		area = clip.Rect(l.r).Push(ops)
		pointer.CursorPointer.Add(ops)
		area.Pop()
	}
	area = clip.Rect(h.handle).Push(ops)
	pointer.CursorRowResize.Add(ops)
	event.Op(ops, &win.dock.handle)
	area.Pop()
}

// dockTabLabel is what a tab shows: an agent's type and task, or a member's
// state dot and name.
type dockTabLabel struct {
	kind, name string
	member     bool
	down       bool // a member that stopped, failed or exited
	mk         mark // a member's alert mark
}

func (win *window) dockTabLabel(e *dockEntry) dockTabLabel {
	if e.view == nil {
		return win.memberTabLabel(e.member)
	}
	l := dockTabLabel{kind: "agent", name: e.view.agent.ID}
	if a := win.subs.Get(e.view.agent); a != nil {
		l.kind, l.name = a.Type, a.Task
	}
	return l
}

// memberTabLabel is member m's tab label: its name and state as the
// sidebar's Workspaces section shows them.
func (win *window) memberTabLabel(m tabs.TabID) dockTabLabel {
	l := dockTabLabel{member: true}
	if t := win.mgr.Lookup(m); t != nil {
		l.name = t.Title
	}
	for _, r := range win.curRuns() {
		for _, mem := range r.Members {
			if mem.ID == m {
				l.name, l.down, l.mk = mem.Title, mem.Down, mem.Mark
				return l
			}
		}
	}
	return l
}

// memberDot is a member tab's state colour: down, needs you, else up. Down
// is UsageHigh, as the sidebar's member line draws a down status.
func (c *chrome) memberDot(l dockTabLabel) color.NRGBA {
	switch {
	case l.down:
		return c.th.UsageHigh
	case l.mk == markNeeds:
		return c.th.Needs
	}
	return c.th.Done
}

// drawDockTabs draws the tab row under the handle: the strip's filled tabs
// left to right, and Hide, Open in reader or Expand on the right.
func (win *window) drawDockTabs(gtx layout.Context, d *dockDeck, r image.Rectangle, h *dockHits) {
	ops, c := gtx.Ops, win.ui
	dp := gtx.Dp
	h.row = image.Rect(r.Min.X, h.handle.Max.Y, r.Max.X, min(h.handle.Max.Y+dp(dockTabsDp), r.Max.Y))
	rest := c.inks.sheet
	mid := h.row.Min.Y + h.row.Dy()/2

	// Buttons, right to left.
	right := h.row.Max.X - dp(6)
	button := func(label, icon string) image.Rectangle {
		call, sz := c.labelW(gtx, label, 11.5, rest.muted, font.Medium)
		iw := 0
		if icon != "" {
			iw = dp(12) + dp(4)
		}
		b := image.Rect(right-sz.X-iw-dp(16), mid-dp(11), right, mid+dp(11))
		place(ops, call, image.Pt(b.Min.X+dp(8), mid-sz.Y/2))
		if icon != "" {
			x := b.Min.X + dp(8) + sz.X + dp(4)
			c.icon(gtx, icon, image.Rect(x, mid-dp(6), x+dp(12), mid+dp(6)), rest.muted)
		}
		win.dock.texts = append(win.dock.texts, label)
		right = b.Min.X - dp(2)
		return b
	}
	h.hide = button("Hide", "down")
	if e := d.shown(); e != nil {
		if e.view == nil {
			h.expand = button("Expand", "")
		} else if a := win.subs.Get(e.view.agent); a != nil && a.State == subagents.Done {
			h.reader = button("Open in reader", "")
		}
	}

	// Widths: each tab's content clamped to [min, max]; when the row is too
	// short they all shrink alike, down to their floors, and names are cut.
	// Past that only the selected tab and the neighbours that fit are drawn.
	n := len(d.entries)
	if n == 0 {
		return
	}
	left, gap := h.row.Min.X+dp(6), dp(4)
	room := right - dp(6) - left
	pad := dp(10) + dp(7) + dp(18) + dp(5) // left pad, gap, close, right pad
	var labels [dockMaxTabs + 1]dockTabLabel
	var widths, texts [dockMaxTabs + 1]int // texts: each label's whole width
	n = min(n, len(labels))
	sum := gap * (n - 1)
	for i := range n {
		l := win.dockTabLabel(&d.entries[i])
		// A tab never goes unnamed: a text the font cannot draw gives way to
		// a plain word.
		if l.member && c.fit(l.name) == "" {
			l.name = "workspace"
		}
		if !l.member && c.fit(l.kind) == "" {
			l.kind = "agent"
		}
		labels[i] = l
		w := pad
		if l.member {
			_, sz := c.label(gtx, l.name, 12, rest.text)
			texts[i] = sz.X
			w += dp(7) + dp(7) + sz.X
		} else {
			_, ks := c.label(gtx, l.kind, 11, rest.kind)
			_, ns := c.label(gtx, l.name, 12, rest.text)
			texts[i] = ks.X
			w += ks.X + dp(7) + ns.X
		}
		widths[i] = min(max(w, dp(dockTabMinDp)), dp(dockTabMaxDp))
		sum += widths[i]
	}
	first, last := 0, n
	if sum > room {
		floor, onFloor := dp(dockTabFloorDp), dp(dockTabOnMinDp)
		fit := min(max(1+(room-onFloor)/(floor+gap), 1), n)
		// As many before the selected tab as fit with it, then those after.
		first = min(max(d.on-fit+1, 0), n-fit)
		last = first + fit
		share := (room - gap*(fit-1)) / fit
		onShare := share
		if share < onFloor && fit > 1 {
			onShare = onFloor
			share = (room - onFloor - gap*(fit-1)) / (fit - 1)
		}
		for i := range n {
			if i == d.on {
				widths[i] = min(widths[i], onShare)
			} else {
				widths[i] = min(widths[i], share)
			}
		}
	}
	x := left
	for i := first; i < last; i++ {
		w := widths[i]
		if w < dp(dockTabBareDp) || x+w > right-dp(6) {
			break // no room beside the buttons
		}
		tab := image.Rect(x, mid-dp(13), x+w, mid+dp(13))
		x += w + gap
		on, hover := i == d.on, win.dock.hovering && i == win.dock.hover
		col, fg := rest, rest.muted
		switch {
		case on: // a fill marks the selection
			col, fg = c.inks.lift, c.inks.lift.text
			paint.FillShape(ops, c.surf.Lift, clip.UniformRRect(tab, dp(9)).Op(ops))
		case hover:
			col, fg = c.inks.hover, c.inks.hover.text
			paint.FillShape(ops, c.surf.Hover, clip.UniformRRect(tab, dp(9)).Op(ops))
		}
		hit := dockTabHit{i: i, rect: tab}
		closeAt := image.Rect(tab.Max.X-dp(5)-dp(18), mid-dp(9), tab.Max.X-dp(5), mid+dp(9))
		l := labels[i]
		dot := 0
		if l.member {
			dot = dp(7) + dp(7)
		}
		// Only the selected tab keeps its close button at the cost of its
		// name: any other without room for both gives the name the space, so
		// a click anywhere on it shows it.
		closes := on || (w >= dp(dockTabMinDp) && w-pad-dot >= min(texts[i], dp(dockTabTextDp)))
		edge := tab.Max.X - dp(6) // where the text ends
		if closes {
			hit.close = closeAt
			edge = closeAt.Min.X - dp(7)
		}
		tx := tab.Min.X + dp(10)
		text := func(s string, size unit.Sp, col color.NRGBA) {
			call, sz := c.fitTab(gtx, s, size, max(edge-tx, 0), col)
			if sz.X == 0 {
				return
			}
			place(ops, call, image.Pt(tx, mid-sz.Y/2))
			hit.label = hit.label.Union(image.Rect(tx, mid-sz.Y/2, tx+sz.X, mid-sz.Y/2+sz.Y))
			tx += sz.X + dp(7)
		}
		if l.member {
			dd := dp(7)
			paint.FillShape(ops, c.memberDot(l), clip.Ellipse(image.Rect(tx, mid-dd/2, tx+dd, mid-dd/2+dd)).Op(ops))
			tx += dd + dp(7)
		} else {
			text(l.kind, 11, col.kind)
			win.dock.texts = append(win.dock.texts, l.kind)
		}
		text(l.name, 12, fg)
		win.dock.texts = append(win.dock.texts, l.name)
		if closes && (on || hover) {
			x := col.muted
			if hover && win.dock.hoverClose { // as the strip's close button
				under := c.surf.Hover
				if on {
					under = c.surf.Lift
				}
				paint.FillShape(ops, mix(under, c.th.ActiveFG, 0.10), clip.UniformRRect(hit.close, dp(7)).Op(ops))
				x = col.text
			}
			c.icon(gtx, "close", hit.close.Inset(dp(3)), x)
		}
		h.tabs = append(h.tabs, hit)
	}
}

// drawDockAgent draws the shown agent tab in r: its sub-header (state, type,
// task, elapsed, the Activity/Report switch and Copy report), the prompt row
// and the body.
func (win *window) drawDockAgent(gtx layout.Context, s *dockSession, a *subagents.Agent, r image.Rectangle, h *dockHits) {
	if at, ok := win.dockTick(s, a, gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	if a.State == subagents.Done && !s.wasDone && !s.picked {
		s.tab = dockReport // finishing shows the report, unless the user picked a tab
	}
	s.wasDone = a.State == subagents.Done
	ops, c := gtx.Ops, win.ui
	dp := gtx.Dp

	// Sub-header.
	h.header = image.Rect(r.Min.X, r.Min.Y, r.Max.X, min(r.Min.Y+dp(dockSubDp), r.Max.Y))
	hc := c.inks.sheet
	mid := h.header.Min.Y + h.header.Dy()/2
	text := func(call op.CallOp, sz image.Point, x int, s string) int {
		place(ops, call, image.Pt(x, mid-sz.Y/2))
		win.dock.texts = append(win.dock.texts, s)
		return x + sz.X
	}
	right := h.header.Max.X - dp(6)
	if a.State == subagents.Done {
		call, sz := c.labelW(gtx, "Copy report", 11, hc.muted, font.Medium)
		h.copy = image.Rect(right-sz.X-dp(16), h.header.Min.Y, right, h.header.Max.Y)
		text(call, sz, h.copy.Min.X+dp(8), "Copy report")
		right = h.copy.Min.X
	}
	x := h.header.Min.X + dp(dockPadDp)
	mk := markNone
	switch a.State {
	case subagents.Waiting:
		mk = markNeeds
	case subagents.Done:
		mk = markDone
	}
	dd := dp(8)
	c.stateDot(gtx, image.Rect(x, mid-dd/2, x+dd, mid-dd/2+dd), mk, a.State == subagents.Running, false)
	x += dd + dp(8)
	call, sz := c.label(gtx, a.Type, 11, hc.kind)
	x = text(call, sz, x, a.Type) + dp(8)
	// The switch sits after the elapsed time; measure it first so the task can be cut to fit.
	el, elCol := agentElapsed(a, time.Now()), hc.muted
	if a.State == subagents.Waiting {
		el, elCol = "waiting for you", hc.needs
	}
	eCall, eSize := c.labelW(gtx, el, 11, elCol, font.Normal)
	aCol, rCol := c.inks.sel.text, c.inks.track.muted
	if s.tab == dockReport {
		aCol, rCol = c.inks.track.muted, c.inks.sel.text
	}
	aCall, aSize := c.labelW(gtx, "Activity", 11, aCol, font.Medium)
	rCall, rSize := c.labelW(gtx, "Report", 11, rCol, font.Medium)
	segW := aSize.X + rSize.X + dp(40)
	model := ""
	if s.tr != nil {
		model = s.tr.Model
	}
	var mCall op.CallOp
	var mSize image.Point
	if model != "" {
		mCall, mSize = c.labelW(gtx, model, 11, hc.text, font.Normal)
	}
	if x+dp(8)+eSize.X+dp(12)+segW > right {
		el, eCall, eSize = "", op.CallOp{}, image.Point{} // the switch matters more
	}
	room := max(right-dp(12)-segW-dp(12)-eSize.X-dp(8)-x, 0)
	if model != "" {
		if room-mSize.X-dp(12) >= dp(dockTaskMinDp) {
			room -= mSize.X + dp(12)
		} else {
			model = "" // the task keeps a readable width in a narrow panel
		}
	}
	tCall, tSize := c.fitSide(gtx, a.Task, 11, room, hc.text)
	x = text(tCall, tSize, x, a.Task) + dp(8)
	if el != "" {
		x = text(eCall, eSize, x, el) + dp(12)
	}
	if model != "" {
		x = text(mCall, mSize, x, model) + dp(12)
	}
	seg := image.Rect(x, mid-dp(12), x+segW, mid+dp(12))
	if seg.Max.X <= right {
		h.actTab = image.Rect(seg.Min.X+dp(2), seg.Min.Y+dp(2), seg.Min.X+dp(2)+aSize.X+dp(18), seg.Max.Y-dp(2))
		h.repTab = image.Rect(h.actTab.Max.X, seg.Min.Y+dp(2), seg.Max.X-dp(2), seg.Max.Y-dp(2))
		on := h.actTab
		if s.tab == dockReport {
			on = h.repTab
		}
		win.segment(gtx, &win.dock.viewFill, seg, on, int(s.tab), h.actTab, h.repTab)
		text(aCall, aSize, h.actTab.Min.X+dp(9), "Activity")
		text(rCall, rSize, h.repTab.Min.X+dp(9), "Report")
	}

	// Prompt row, collapsed to one muted line.
	y := h.header.Max.Y
	bc := c.inks.sheet
	inner := image.Rect(r.Min.X+dp(dockPadDp), y, r.Max.X-dp(dockPadDp), r.Max.Y)
	prompt := trimBlock(a.Prompt)
	if prompt != "" {
		h.prompt = image.Rect(r.Min.X, y, r.Max.X, y+dp(dockPromptDp))
		first, _, _ := strings.Cut(strings.TrimSpace(prompt), "\n")
		first = mdMarks.Replace(first) // a one-line preview: no raw markdown marks
		label, icon := "Prompt: "+first, "chevright"
		if s.promptOpen {
			label, icon = "Prompt", "down"
		}
		pmid := h.prompt.Min.Y + h.prompt.Dy()/2
		c.icon(gtx, icon, image.Rect(inner.Min.X, pmid-dp(6), inner.Min.X+dp(12), pmid+dp(6)), bc.muted)
		pCall, pSize := c.fitSide(gtx, label, 11, inner.Dx()-dp(16), bc.muted)
		place(ops, pCall, image.Pt(inner.Min.X+dp(16), pmid-pSize.Y/2))
		win.dock.texts = append(win.dock.texts, label)
		y = h.prompt.Max.Y
		if s.promptOpen {
			l := win.mdLayout(gtx, &s.cache, &s.cache.prompt, prompt, inner.Dx()-dp(10))
			view := image.Rect(inner.Min.X+dp(10), min(y, r.Max.Y), inner.Max.X, min(y+l.height, r.Max.Y))
			paint.FillShape(ops, c.surf.Lift, clip.UniformRRect(image.Rect(inner.Min.X, y, inner.Min.X+dp(2), view.Max.Y), dp(1)).Op(ops))
			win.drawPanelMarkdown(gtx, l, view, view.Min, 0, h, &win.dock.texts)
			y = view.Max.Y + dp(6)
		}
	}

	// Body.
	h.body = image.Rect(r.Min.X, min(y, r.Max.Y), r.Max.X, r.Max.Y)
	// Negative when the body is under 12 dp: image.Rect would swap its ends
	// and draw outside the body.
	inner = image.Rectangle{Min: image.Pt(inner.Min.X, h.body.Min.Y+dp(6)), Max: image.Pt(inner.Max.X, h.body.Max.Y-dp(6))}
	if inner.Dx() > 0 && inner.Dy() > 0 {
		if s.tab == dockReport {
			win.drawDockReport(gtx, s, a, inner, bc, h, &win.dock.texts)
		} else {
			win.drawDockActivity(gtx, s, a, inner, bc, h, &win.dock.texts)
		}
	}
}

// drawPanelMarkdown draws l and keeps its links as panel hits.
func (win *window) drawPanelMarkdown(gtx layout.Context, l *docLayout, view image.Rectangle, origin image.Point, scroll int, h *dockHits, texts *[]string) {
	var hits []docLinkHit
	win.drawMarkdown(gtx, l, view, origin, scroll, &hits, texts, nil)
	for _, x := range hits {
		h.links = append(h.links, dockLink{r: x.rect, url: l.links[x.link]})
	}
}

// drawDockReport draws the Report tab.
func (win *window) drawDockReport(gtx layout.Context, s *dockSession, a *subagents.Agent, inner image.Rectangle, bc dockPalette, h *dockHits, texts *[]string) {
	if a.State != subagents.Done {
		call, sz := win.ui.labelW(gtx, "No report yet", 12, bc.muted, font.Normal)
		place(gtx.Ops, call, inner.Min)
		*texts = append(*texts, "No report yet")
		_ = sz
		return
	}
	l := win.mdLayout(gtx, &s.cache, &s.cache.report, win.dockReport(a), inner.Dx())
	h.scrollMax = max(l.height-inner.Dy(), 0)
	s.scroll = min(max(s.scroll, 0), h.scrollMax)
	win.drawPanelMarkdown(gtx, l, inner, inner.Min, s.scroll, h, texts)
}

// drawDockActivity draws the Activity tab: the mode row, then the readable
// list or, with "Every step" chosen, every step as before (Ruling 19).
func (win *window) drawDockActivity(gtx layout.Context, s *dockSession, a *subagents.Agent, inner image.Rectangle, bc dockPalette, h *dockHits, texts *[]string) {
	ink := s.inkFor(win.ui, win.pal.BG)
	inner = win.drawActMode(gtx, s, a, inner, ink, h, texts)
	if inner.Dy() <= 0 {
		return
	}
	if win.actEvery {
		win.drawEveryStep(gtx, s, a, inner, bc, h, texts)
		return
	}
	win.drawReadable(gtx, s, a, inner, ink, bc, h, texts)
}

// drawShownDock draws the shown session's panel in the rect dockFit laid out.
func (win *window) drawShownDock(gtx layout.Context, sheet image.Rectangle) {
	owner := win.dockOwner()
	win.dock.focusCard = image.Rectangle{}
	if !win.dockShown(owner) || win.dock.lastRect.Empty() {
		win.dock.hits = dockHits{tabs: win.dock.hits.tabs[:0], links: win.dock.hits.links[:0], steps: win.dock.hits.steps[:0]}
		return
	}
	win.drawDock(gtx, owner, win.deckOf(owner), win.dock.lastRect)
	if win.shownMember() == 0 {
		return
	}
	// Two terminals show: an accent outline rings the one with the keyboard,
	// inside its card's edge and short of the cells' padding.
	rad, inner := sheetRadius(sheet, gtx.Dp), gtx.Dp(dockCornerDp)
	handle := win.dock.hits.handle
	card := image.Rect(sheet.Min.X, sheet.Min.Y, sheet.Max.X, handle.Min.Y)
	top, bottom := rad, inner
	if win.dockMemberKeys() {
		card = image.Rect(sheet.Min.X, handle.Max.Y, sheet.Max.X, sheet.Max.Y)
		top, bottom = inner, rad
	}
	if card.Empty() {
		return
	}
	outlineCard(gtx, card, top, bottom, 1.5*gtx.Metric.PxPerDp, win.ui.inks.focus)
	win.dock.focusCard = card
}

// outlineCard strokes a line width pixels wide just inside card, whose top and
// bottom corners have radii top and bottom.
func outlineCard(gtx layout.Context, card image.Rectangle, top, bottom int, width float32, col color.NRGBA) {
	h := width / 2
	lo := f32.Pt(float32(card.Min.X)+h, float32(card.Min.Y)+h)
	hi := f32.Pt(float32(card.Max.X)-h, float32(card.Max.Y)-h)
	nw, sw := max(float32(top)-h, 0), max(float32(bottom)-h, 0)
	const k = 0.5523 // a quarter circle's control length
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(lo.X+nw, lo.Y))
	p.LineTo(f32.Pt(hi.X-nw, lo.Y))
	p.CubeTo(f32.Pt(hi.X-nw+nw*k, lo.Y), f32.Pt(hi.X, lo.Y+nw-nw*k), f32.Pt(hi.X, lo.Y+nw))
	p.LineTo(f32.Pt(hi.X, hi.Y-sw))
	p.CubeTo(f32.Pt(hi.X, hi.Y-sw+sw*k), f32.Pt(hi.X-sw+sw*k, hi.Y), f32.Pt(hi.X-sw, hi.Y))
	p.LineTo(f32.Pt(lo.X+sw, hi.Y))
	p.CubeTo(f32.Pt(lo.X+sw-sw*k, hi.Y), f32.Pt(lo.X, hi.Y-sw+sw*k), f32.Pt(lo.X, hi.Y-sw))
	p.LineTo(f32.Pt(lo.X, lo.Y+nw))
	p.CubeTo(f32.Pt(lo.X, lo.Y+nw-nw*k), f32.Pt(lo.X+nw-nw*k, lo.Y), f32.Pt(lo.X+nw, lo.Y))
	p.Close()
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: width}.Op())
}

// fitTab is fitSide for a tab's text, which must not vanish while room holds
// a letter and the ellipsis: fitSide's estimate gives up before that.
func (c *chrome) fitTab(gtx layout.Context, s string, size unit.Sp, room int, col color.NRGBA) (op.CallOp, image.Point) {
	call, sz := c.fitSide(gtx, s, size, room, col)
	if sz.X == 0 && s != "" {
		return c.fitSideW(gtx, cutRunes(c.fit(s), maxSideText), size, room, col, font.Normal)
	}
	return call, sz
}

// dockTaskMinDp is the task text's width below which an agent's model gives way.
const dockTaskMinDp = 80

package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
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

	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// stripLayKey is everything the strip's layout depends on; an equal key means
// the cached layout is still right.
type stripLayKey struct {
	builds uint64 // the sidebar model's generation: titles, marks and tab set
	space  string
	active tabs.TabID
	width  int
	scroll int
	px     float32
}

// stripDrawKey is everything the strip's ops depend on.
type stripDrawKey struct {
	lay       stripLayKey
	renaming  tabs.TabID // the tab whose title is an editor: its title is left out
	hover     stripHitKind
	hoverID   tabs.TabID
	theme     theme.Chrome
	surf      surfaces
	shaper    *text.Shaper
	metric    unit.Metric
	locale    string
	generated bool
}

// stripState is the tab strip: its rect, cached layout and ops, hover and the
// last used tab of each space. UI goroutine only.
type stripState struct {
	tag      bool
	rect     image.Rectangle // this frame's strip in window pixels (empty: none)
	lay      tabStripLayout  // as last drawn; the pointer reads it
	layKey   stripLayKey
	layOK    bool
	scroll   int
	hover    stripHitKind
	hoverID  tabs.TabID
	click    titleClick      // the last press on a tab, for a double click that renames it
	rename   image.Rectangle // the rename editor in strip-local pixels; empty when none
	spaceKey string          // the space the strip shows; kept while a workspace member is shown
	last     map[string]tabs.TabID
	ops      op.Ops
	call     op.CallOp
	key      stripDrawKey
	keyOK    bool
	draws    uint64
	fill     glider              // the active tab's fill
	drag     reorder[tabs.TabID] // the tabs being put in another order
}

// spaceIndex is the index in spaces of the space holding id, or -1.
func spaceIndex(spaces []spaceEntry, id tabs.TabID) int {
	for i, s := range spaces {
		if slices.Contains(s.Tabs, id) {
			return i
		}
	}
	return -1
}

// spaces is the current spaces, from the sidebar cache.
func (win *window) spaces() []spaceEntry {
	win.cachedSide(time.Now())
	return win.side.cache.spaces.Spaces
}

// spaceKeyOf is the key of the space holding id, "" for none.
func (win *window) spaceKeyOf(id tabs.TabID) string {
	sp := win.spaces()
	if i := spaceIndex(sp, id); i >= 0 {
		return sp[i].Key
	}
	return ""
}

// spaceTarget is the tab selecting sp shows: its last used one, else its first.
func (win *window) spaceTarget(sp spaceEntry) tabs.TabID {
	if id, ok := win.strip.last[sp.Key]; ok && slices.Contains(sp.Tabs, id) {
		return id
	}
	if len(sp.Tabs) > 0 {
		return sp.Tabs[0]
	}
	return 0
}

// selectSpace shows the last used tab of the space with this key.
func (win *window) selectSpace(key string) {
	for _, sp := range win.spaces() {
		if sp.Key == key {
			if id := win.spaceTarget(sp); id != 0 {
				win.selectSession(id)
			}
			return
		}
	}
}

// spaceFolder is where a new tab in sp starts: the repo's main checkout, else
// the folder of the space's last used tab; "" means the default start folder.
func (win *window) spaceFolder(sp spaceEntry) string {
	if sp.Key == shellSpaceKey {
		return ""
	}
	if filepath.Base(sp.Key) == ".git" {
		dir := filepath.Dir(sp.Key)
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
	}
	if t := win.mgr.Lookup(win.spaceTarget(sp)); t != nil {
		return win.locOf(t).cwd
	}
	return ""
}

// rowByID finds a session's row in a model built without a filter.
func rowByID(m sideModel, id tabs.TabID) (sideRow, bool) {
	for _, g := range m.Groups {
		for _, r := range g.Rows {
			if r.ID == id {
				return r, true
			}
		}
	}
	for _, r := range m.Loose {
		if r.ID == id {
			return r, true
		}
	}
	return sideRow{}, false
}

// stripEvents takes the strip's pointer input: hover, wheel and clicks.
func (win *window) stripEvents(gtx layout.Context) {
	rng := pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}
	kinds := pointer.Press | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave | pointer.Drag | pointer.Release | pointer.Cancel
	for {
		e, ok := dragEvent(win, gtx, &win.strip.drag, pointer.Filter{Target: &win.strip.tag, Kinds: kinds, ScrollX: rng, ScrollY: rng})
		if !ok {
			return
		}
		win.stripPointer(e)
	}
}

// titleClick is a press on a tab.
type titleClick struct {
	id tabs.TabID
	at time.Duration
}

func (win *window) stripPointer(e pointer.Event) {
	s := &win.strip
	p := e.Position.Round()
	switch e.Kind {
	case pointer.Move, pointer.Enter, pointer.Leave:
		h := stripHit{}
		if e.Kind != pointer.Leave {
			h = s.lay.Hit(p)
		}
		var id tabs.TabID
		if h.Kind == hitTab || h.Kind == hitClose {
			id = s.lay.Tabs[h.Index].ID
		}
		if h.Kind != s.hover || id != s.hoverID {
			s.hover, s.hoverID = h.Kind, id
			win.w.Invalidate()
		}
	case pointer.Scroll:
		if !s.lay.Scrolls() {
			return
		}
		d := int(e.Scroll.X + e.Scroll.Y)
		if sc := min(max(s.scroll+d, 0), s.lay.MaxScroll); sc != s.scroll {
			s.scroll = sc
			win.w.Invalidate()
		}
	case pointer.Drag:
		if s.drag.move(p.X, win.dp(dragSlopDp)) {
			s.click = titleClick{} // not the first half of a double click
			s.hover, s.hoverID = hitNone, 0
			win.w.Invalidate()
		}
	case pointer.Release:
		if s.drag.otherButton(e) || s.drag.move(p.X, win.dp(dragSlopDp)) {
			win.w.Invalidate()
		}
		if order, changed := s.drag.release(); changed {
			win.moveTabs(order)
		}
	case pointer.Cancel:
		if s.drag.dragging() { // Gio also sends one when nothing is held
			win.w.Invalidate()
		}
		s.drag.cancel()
	case pointer.Press:
		if s.drag.otherButton(e) {
			win.w.Invalidate()
			return
		}
		s.drag.cancel()
		primary, middle := e.Buttons.Contain(pointer.ButtonPrimary), e.Buttons.Contain(pointer.ButtonTertiary)
		if !primary && !middle {
			return
		}
		if win.side.renaming != 0 && p.In(s.rename) {
			return // a click inside the editor keeps renaming
		}
		win.endRename(true)
		last := s.click
		s.click = titleClick{}
		h := s.lay.Hit(p)
		switch {
		case h.Kind == hitPlus && primary:
			win.newTabInSpace()
		case h.Kind == hitClose && primary, h.Kind == hitTab && middle:
			win.closeTab(s.lay.Tabs[h.Index].ID)
		case h.Kind == hitTab && primary:
			id := s.lay.Tabs[h.Index].ID
			win.selectTab(id)
			if last.id == id && e.Time >= last.at && e.Time-last.at < doubleClick {
				win.startRename(id) // a double click renames the tab
			} else {
				s.click = titleClick{id, e.Time}
				win.armTab(id, p.X)
			}
		}
		win.w.Invalidate()
	}
}

// newTabInSpace opens a tab in the shown space's folder.
func (win *window) newTabInSpace() {
	dir := ""
	sp := win.spaces()
	key := win.strip.spaceKey
	if a := win.mgr.Active(); a != nil {
		key = win.selectedSpaceKey(a.ID)
	}
	for _, s := range sp {
		if s.Key == key {
			dir = win.spaceFolder(s)
			break
		}
	}
	if dir == "" {
		dir = win.plainStartDir()
	}
	win.newTabIn(dir)
}

// drawStrip lays out and draws the tab strip into r (window pixels) and takes
// its pointer input there. Ops and layout are cached: an unchanged frame
// replays them and allocates nothing.
func (win *window) drawStrip(gtx layout.Context, r image.Rectangle) {
	s := &win.strip
	s.rect = r
	if win.mgr != nil && win.side.renaming != 0 && win.mgr.Lookup(win.side.renaming) == nil {
		win.endRename(false) // its tab closed; an empty strip below would skip the check
	}
	if r.Empty() || win.mgr == nil {
		s.lay, s.layOK, s.keyOK = tabStripLayout{}, false, false
		s.hover, s.hoverID = hitNone, 0
		s.drag.phase = dragOff
		return
	}
	win.cachedSide(gtx.Now)
	c := &win.side.cache
	spaces := c.spaces.Spaces
	var active tabs.TabID
	if a := win.mgr.Active(); a != nil {
		active = a.ID
	}
	if i := spaceIndex(spaces, active); i >= 0 {
		s.spaceKey = spaces[i].Key
		if s.last == nil {
			s.last = map[string]tabs.TabID{}
		}
		s.last[s.spaceKey] = active
	}
	var ids []tabs.TabID
	for _, sp := range spaces {
		if sp.Key == s.spaceKey {
			ids = sp.Tabs
			break
		}
	}
	if s.drag.dragging() {
		s.scroll = s.drag.edge(&win.motion, 0, s.lay.ViewW, s.scroll, s.lay.MaxScroll, gtx.Metric.PxPerDp)
	}
	lk := stripLayKey{builds: c.builds, space: s.spaceKey, active: active, width: r.Dx(), scroll: s.scroll, px: gtx.Metric.PxPerDp}
	if !s.layOK || lk != s.layKey {
		// Scrolling away from the active tab sticks; only a new active tab or space scrolls it into view.
		reveal := active
		if s.layOK && lk.active == s.layKey.active && lk.space == s.layKey.space {
			reveal = 0
		}
		s.lay = layoutTabStrip(newStripMetrics(gtx.Metric.PxPerDp), r.Dx(), ids, reveal, s.scroll)
		s.scroll = s.lay.Scroll
		lk.scroll = s.scroll
		s.layKey, s.layOK = lk, true
	}
	s.rename = image.Rectangle{}
	if id := win.side.renaming; id != 0 {
		i := slices.IndexFunc(s.lay.Tabs, func(t stripTab) bool { return t.ID == id })
		switch {
		case win.mgr.Lookup(id) == nil:
			win.endRename(false) // its tab closed
		case i < 0:
			win.endRename(true) // its tab left the strip: another space, or scrolled away
		default:
			row, _ := rowByID(c.base, id)
			s.rename = renameRect(gtx, r.Size(), s.lay.Tabs[i], row.Worker)
		}
	}
	if s.hover == hitTab || s.hover == hitClose {
		if !slices.ContainsFunc(s.lay.Tabs, func(t stripTab) bool { return t.ID == s.hoverID }) {
			s.hover, s.hoverID = hitNone, 0 // the hovered tab is gone
		}
	}
	dragged := s.drag.moving() && s.drag.frame(&win.motion, win.stripSpans(), s.scroll)
	key := stripDrawKey{lay: s.layKey, renaming: win.side.renaming, hover: s.hover, hoverID: s.hoverID, theme: win.ui.th, surf: win.ui.surf,
		shaper: win.ui.shaper, metric: gtx.Metric, locale: gtx.Locale.Language, generated: true}
	if !dragged && (!s.keyOK || key != s.key) {
		s.ops.Reset()
		cg := gtx
		cg.Ops = &s.ops
		cg.Constraints = layout.Exact(r.Size())
		rec := op.Record(cg.Ops)
		win.ui.layoutStrip(cg, c.base, s.lay, active, s.hover, s.hoverID, win.side.renaming)
		s.call = rec.Stop()
		s.key, s.keyOK = key, true
		s.draws++
	}
	ops := gtx.Ops
	off := op.Offset(r.Min).Push(ops)
	// The sheet, then the active tab's fill on its way, then the retained tabs.
	paint.FillShape(ops, win.ui.surf.Sheet, clip.Rect{Max: r.Size()}.Op())
	if dragged {
		win.drawStripDrag(gtx, r.Size(), active)
	} else {
		win.stripFill(gtx, r, active)
		s.call.Add(ops)
	}
	if win.side.renaming != 0 && !s.rename.Empty() {
		// The editor is live over the retained strip, like the sidebar's filter field.
		in := s.rename.Inset(gtx.Dp(renameRingDp)).Intersect(image.Rect(0, 0, s.lay.ViewW, r.Dy()))
		cl := clip.Rect(in).Push(ops)
		win.ui.lineEditorSize(gtx, &win.side.ren, s.rename, "", win.ui.th.Muted, gtx.Dp(renameGapDp), stripTitleSp)
		cl.Pop()
	}
	area := clip.Rect{Max: r.Size()}.Push(ops)
	event.Op(ops, &s.tag)
	if s.drag.dragging() {
		pointer.CursorGrabbing.Add(ops)
	}
	area.Pop()
	off.Pop()
}

// drawStripDrag draws the tabs away from their places: the others first, then
// the held tab with its workers on a raised card.
func (win *window) drawStripDrag(gtx layout.Context, size image.Point, active tabs.TabID) {
	s, c, ops := &win.strip, win.ui, gtx.Ops
	gtx.Constraints = layout.Exact(size)
	metrics := newStripMetrics(gtx.Metric.PxPerDp)
	rest, held := s.lay, s.lay
	rest.Tabs, held.Tabs, held.Plus = nil, nil, image.Rectangle{}
	var lead tabs.TabID
	var card image.Rectangle
	dx := 0
	for _, t := range s.lay.Tabs {
		if row, _ := rowByID(win.side.cache.base, t.ID); !row.Worker || lead == 0 {
			lead = t.ID
			dx = s.drag.shift(&win.motion, lead)
		}
		t.Rect, t.Close = t.Rect.Add(image.Pt(dx, 0)), t.Close.Add(image.Pt(dx, 0))
		if lead == s.drag.held {
			held.Tabs = append(held.Tabs, t)
			card = card.Union(stripBody(metrics, t.Rect))
		} else {
			rest.Tabs = append(rest.Tabs, t)
		}
	}
	view, rad := image.Rect(0, 0, s.lay.ViewW, size.Y), gtx.Dp(stripRadiusDp)
	for _, l := range [2]tabStripLayout{rest, held} {
		cl := clip.Rect(view).Push(ops)
		if len(l.Tabs) > 0 && l.Plus.Empty() {
			c.softShadow(gtx, card, rad)
			paint.FillShape(ops, c.surf.Sheet, clip.UniformRRect(card, rad).Op(ops))
		}
		for _, t := range l.Tabs {
			if t.ID == active {
				paint.FillShape(ops, c.surf.Lift, clip.UniformRRect(stripBody(metrics, t.Rect), rad).Op(ops))
			}
		}
		cl.Pop()
		c.layoutStrip(gtx, win.side.cache.base, l, active, hitNone, 0, 0)
	}
}

const (
	stripTitleSp  = 12.5
	stripRadiusDp = 10
	stripLogoDp   = 14
	renameGapDp   = 6 // the field's edge to its text
	renameHighDp  = 26
	renameRingDp  = 2 // the focus ring
)

// stripSpacing is a tab's left padding and the space between its parts; a
// narrow tab closes both up to keep room for its title.
func stripSpacing(gtx layout.Context, body image.Rectangle) (pad, gap int) {
	if body.Dx() < gtx.Dp(150) {
		return gtx.Dp(10), gtx.Dp(6)
	}
	return gtx.Dp(12), gtx.Dp(8)
}

// stripTitleX is where a tab's title starts: after the logo and, on a worker,
// its mark.
func stripTitleX(gtx layout.Context, body image.Rectangle, worker bool) int {
	pad, gap := stripSpacing(gtx, body)
	x := body.Min.X + pad + gtx.Dp(stripLogoDp) + gap
	if worker {
		x += gtx.Dp(12) + gap
	}
	return x
}

// renameRect is the rename editor's place in tab t, in strip-local pixels: a
// field whose text starts where the title does, up to the close button.
func renameRect(gtx layout.Context, size image.Point, t stripTab, worker bool) image.Rectangle {
	body := stripBody(newStripMetrics(gtx.Metric.PxPerDp), t.Rect)
	x := stripTitleX(gtx, body, worker) - gtx.Dp(renameGapDp)
	right := t.Close.Min.X - gtx.Dp(4)
	h := gtx.Dp(renameHighDp)
	y := size.Y/2 - h/2
	return image.Rect(x, y, max(right, x), y+h)
}

// stripFill paints the active tab's fill, gliding between tabs that have not moved.
func (win *window) stripFill(gtx layout.Context, r image.Rectangle, active tabs.TabID) {
	s := &win.strip
	metrics := newStripMetrics(gtx.Metric.PxPerDp)
	view := image.Rect(0, 0, s.lay.ViewW, r.Dy())
	var to image.Rectangle
	var sig sigHash
	sig.rect(r)
	sig.rect(view)
	sig.str(s.spaceKey)
	for _, t := range s.lay.Tabs {
		sig.add(int(t.ID))
		sig.rect(t.Rect)
		if t.ID == active && t.Rect.Overlaps(view) {
			to = stripBody(metrics, t.Rect)
		}
	}
	at := win.motion.glide(&s.fill, to, uint64(active), sig)
	if at.Empty() {
		return
	}
	cl := clip.Rect(view).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, win.ui.surf.Lift, clip.UniformRRect(at, gtx.Dp(stripRadiusDp)).Op(gtx.Ops))
	cl.Pop()
}

// layoutStrip draws the strip's tabs and + in strip-local coordinates, on
// nothing: the sheet and the active tab's fill are the caller's.
func (c *chrome) layoutStrip(gtx layout.Context, m sideModel, lay tabStripLayout, active tabs.TabID, hover stripHitKind, hoverID tabs.TabID, renaming tabs.TabID) {
	ops, th := gtx.Ops, c.th
	size := gtx.Constraints.Max

	metrics := newStripMetrics(gtx.Metric.PxPerDp)
	rad := gtx.Dp(stripRadiusDp)
	logoPx, slot := gtx.Dp(stripLogoDp), gtx.Dp(14)
	cl := clip.Rect(image.Rect(0, 0, lay.ViewW, size.Y)).Push(ops)
	for _, t := range lay.Tabs {
		if t.Rect.Max.X <= 0 || t.Rect.Min.X >= lay.ViewW {
			continue
		}
		on := t.ID == active
		hot := t.ID == hoverID && (hover == hitTab || hover == hitClose)
		body := stripBody(metrics, t.Rect)
		under, ink := c.surf.Sheet, c.inks.sheet
		fg := ink.muted
		switch {
		case on: // a fill marks the selection
			under, ink = c.surf.Lift, c.inks.lift
			fg = ink.text
		case hot:
			under, ink = c.surf.Hover, c.inks.hover
			fg = ink.text
		}
		if hot && !on {
			paint.FillShape(ops, under, clip.UniformRRect(body, rad).Op(ops))
		}
		row, _ := rowByID(m, t.ID)
		mid := size.Y / 2
		pad, gap := stripSpacing(gtx, body)
		x := body.Min.X + pad
		if logo, img := agentLogo(row.Agent, logoPx, agentLogoColor(row.Agent, fg)); img != nil {
			o := op.Offset(image.Pt(x, mid-logoPx/2)).Push(ops)
			logo.Add(ops)
			paint.PaintOp{}.Add(ops)
			o.Pop()
		} else {
			c.icon(gtx, "terminal", image.Rect(x, mid-logoPx/2, x+logoPx, mid+logoPx/2), fg)
		}
		if row.Worker {
			w := x + logoPx + gap
			c.workerMark(gtx, image.Rect(w, mid-gtx.Dp(6), w+gtx.Dp(12), mid+gtx.Dp(6)), fg)
		}
		x = stripTitleX(gtx, body, row.Worker)
		right := t.Close.Min.X - gtx.Dp(4)
		if t.ID == renaming {
			// The field is here; its editor is drawn live over this frame.
			rr := renameRect(gtx, size, t, row.Worker)
			ring := gtx.Dp(renameRingDp)
			paint.FillShape(ops, th.Accent, clip.UniformRRect(rr, gtx.Dp(8)).Op(ops))
			paint.FillShape(ops, c.surf.Sheet, clip.UniformRRect(rr.Inset(ring), gtx.Dp(8)-ring).Op(ops))
			right = x
		} else if row.Mark != markNone || row.Running {
			d := image.Rect(right-slot, mid-slot/2, right, mid-slot/2+slot)
			c.sideMark(gtx, d, row.Mark, row.Running, under)
			right = d.Min.X - gap
		}
		if room := right - x; room > 0 {
			w := font.Medium
			if on {
				w = font.SemiBold
			}
			call, sz := c.fitSideWeight(gtx, row.Title, stripTitleSp, room, fg, w)
			place(ops, call, image.Pt(x, mid-sz.Y/2))
		}
		if hover == hitClose && hoverID == t.ID {
			paint.FillShape(ops, mix(under, th.ActiveFG, 0.10), clip.UniformRRect(t.Close, gtx.Dp(7)).Op(ops))
			c.icon(gtx, "close", t.Close.Inset(gtx.Dp(4)), ink.text)
		} else {
			c.icon(gtx, "close", t.Close.Inset(gtx.Dp(4)), ink.muted)
		}
	}
	cl.Pop()

	if lay.Plus.Empty() {
		return
	}
	pr := stripBody(metrics, lay.Plus)
	fg := c.inks.sheet.muted
	if hover == hitPlus {
		fg = c.inks.hover.text
		paint.FillShape(ops, c.surf.Hover, clip.UniformRRect(pr, rad).Op(ops))
	}
	pi := min(gtx.Dp(15), pr.Dx(), pr.Dy())
	cx, cy := (pr.Min.X+pr.Max.X)/2, size.Y/2 // level with the tab titles
	c.icon(gtx, "plus", image.Rect(cx-pi/2, cy-pi/2, cx-pi/2+pi, cy-pi/2+pi), fg)
}

package ui

import (
	"image"
	"slices"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/motion"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

const (
	dragSlopDp = 5   // how far a press moves before it is a drag
	dragEdgeDp = 28  // this near the edge of a list that scrolls, a drag scrolls it
	dragEdgeV  = 420 // dp per second it scrolls by
)

type dragPhase uint8

const (
	dragOff     dragPhase = iota
	dragArmed             // pressed, not moved far enough yet
	dragHeld              // following the pointer
	dragSettles           // let go: everything glides to its place
)

// dragSpan is one item of a draggable list, along the list: where it starts in
// the list's content and how long it is, its gap included.
type dragSpan[K comparable] struct {
	key         K
	start, size int
}

type dragItem[K comparable] struct {
	dragSpan[K]
	at motion.Rect // its painted start, as Min.X
}

// reorder is a drag that puts one list in another order: the tabs of the strip
// (along X) or the spaces of the sidebar (along Y). Events drive arm, move,
// release and cancel; the drawing calls frame and paints each item shift away
// from its place. Only paint moves: the list's own order changes on release. The
// zero value is ready. UI goroutine only.
type reorder[K comparable] struct {
	phase         dragPhase
	items         []dragItem[K] // in the list's order
	order         []int         // indices into items, as they would be let go now
	held          K
	pointer       pointer.ID // the mouse or finger that holds it
	press, scroll int        // where the pointer went down, and the list's scroll then
	p, now        int        // the pointer and the scroll now
	left          int        // the held item's painted start
	epoch         uint64
	tick          time.Time // the last frame that scrolled at an edge
}

// arm starts a possible drag of held at pointer position p.
func (r *reorder[K]) arm(m *motionGate, items []dragSpan[K], held K, p, scroll int) {
	*r = reorder[K]{items: r.items[:0], order: r.order[:0]}
	if len(items) < 2 || !slices.ContainsFunc(items, func(s dragSpan[K]) bool { return s.key == held }) {
		return
	}
	for _, s := range items {
		r.items = append(r.items, dragItem[K]{dragSpan: s})
	}
	r.phase, r.held, r.epoch = dragArmed, held, m.epoch
	r.press, r.p, r.scroll, r.now = p, p, scroll, scroll
	r.place()
}

// move follows the pointer; it reports whether a drag is on.
func (r *reorder[K]) move(p, slop int) bool {
	if r.phase == dragArmed && max(p-r.press, r.press-p) >= slop {
		r.phase = dragHeld
	}
	r.p = p
	return r.phase == dragHeld
}

func (r *reorder[K]) dragging() bool { return r.phase == dragHeld }

// active reports whether an item is pressed or held.
func (r *reorder[K]) active() bool { return r.phase == dragArmed || r.phase == dragHeld }

// moving reports whether the list is painted out of its place.
func (r *reorder[K]) moving() bool { return r.phase >= dragHeld }

// place works out where the held item is and the order it makes: it goes before
// the first other item whose middle is past its start.
func (r *reorder[K]) place() {
	h := slices.IndexFunc(r.items, func(it dragItem[K]) bool { return it.key == r.held })
	it, first, last := r.items[h], r.items[0], r.items[len(r.items)-1]
	r.left = it.start + r.p + r.now - r.press - r.scroll
	r.left = min(max(r.left, first.start), last.start+last.size-it.size)
	r.order = r.order[:0]
	at, put := first.start, false
	for i, o := range r.items {
		if i == h {
			continue
		}
		if !put && r.left < at+o.size/2 {
			r.order, put = append(r.order, h), true
		}
		r.order = append(r.order, i)
		at += o.size
	}
	if !put {
		r.order = append(r.order, h)
	}
}

// release lets go. order is the new order; changed is false when nothing moved.
func (r *reorder[K]) release() (order []K, changed bool) {
	if r.phase != dragHeld {
		if r.phase == dragArmed {
			r.phase = dragOff
		}
		return nil, false
	}
	r.place()
	for i, n := range r.order {
		order = append(order, r.items[n].key)
		changed = changed || i != n
	}
	r.phase = dragSettles
	return order, changed
}

// cancel lets go and leaves the order as it was.
func (r *reorder[K]) cancel() {
	switch r.phase {
	case dragArmed:
		r.phase = dragOff
	case dragHeld:
		r.phase = dragSettles
	}
}

// frame moves everything on for this frame. items is the list as laid out now,
// scroll its scroll. It reports whether the list is painted out of its place; a
// drag is dropped when the list, the theme or the window size changed under it.
func (r *reorder[K]) frame(m *motionGate, items []dragSpan[K], scroll int) bool {
	if !r.moving() {
		return false
	}
	if r.epoch != m.epoch || !r.follow(items) {
		r.phase = dragOff
		return false
	}
	r.now = scroll
	glide := func(it *dragItem[K], to int) bool {
		if v, _ := it.at.Value(m.now); v.Empty() {
			it.at.Snap(dragMark(it.start)) // its first frame: it starts from its place
		}
		it.at.Set(dragMark(to), m.now, m.dur(motion.Glide))
		_, running := it.at.Value(m.now)
		return running
	}
	running := false
	if r.phase == dragSettles {
		for i := range r.items {
			running = glide(&r.items[i], r.items[i].start) || running
		}
		if !running {
			r.phase = dragOff
		}
	} else {
		r.place()
		at := r.items[0].start
		for _, i := range r.order {
			it := &r.items[i]
			if it.key == r.held {
				it.at.Snap(dragMark(r.left))
			} else {
				running = glide(it, at) || running
			}
			at += it.size
		}
	}
	m.more(running)
	return r.moving()
}

// dragMark is a painted start as a rectangle, which is what glides.
func dragMark(at int) image.Rectangle { return image.Rect(at, 0, at+1, 1) }

// follow takes the list's new places, and its new order once let go. It is
// false when the list is another one.
func (r *reorder[K]) follow(items []dragSpan[K]) bool {
	if len(items) != len(r.items) {
		return false
	}
	for i, s := range items {
		j := slices.IndexFunc(r.items, func(it dragItem[K]) bool { return it.key == s.key })
		if j < 0 || j != i && r.phase == dragHeld {
			return false
		}
		r.items[i], r.items[j] = r.items[j], r.items[i]
		r.items[i].dragSpan = s
	}
	return true
}

// shift is how far from its place key is painted, as of the last frame.
func (r *reorder[K]) shift(m *motionGate, key K) int {
	for i := range r.items {
		if it := &r.items[i]; it.key == key {
			v, _ := it.at.Value(m.now)
			return v.Min.X - it.start
		}
	}
	return 0
}

// edge scrolls the list while the held item is near an end of its view, lo to
// hi, and returns the new scroll.
func (r *reorder[K]) edge(m *motionGate, lo, hi, scroll, maxScroll int, pxPerDp float32) int {
	zone := int(dragEdgeDp * pxPerDp)
	dir := 0
	if r.phase == dragHeld {
		switch {
		case r.p < lo+zone && scroll > 0:
			dir = -1
		case r.p > hi-zone && scroll < maxScroll:
			dir = 1
		}
	}
	if dir == 0 {
		r.tick = time.Time{}
		return scroll
	}
	if r.tick.IsZero() {
		r.tick = m.now
	}
	m.more(true)
	dt := min(m.now.Sub(r.tick), 100*time.Millisecond) // a late frame does not jump
	if by := int(float32(dragEdgeV) * pxPerDp * float32(dt.Seconds())); by > 0 {
		r.tick = m.now
		if scroll += dir * by; dir > 0 {
			scroll = min(scroll, maxScroll)
		}
		scroll = max(scroll, 0)
	}
	return scroll
}

// dp is n dp in pixels at this frame's scale.
func (win *window) dp(n unit.Dp) int { return win.metric.Dp(n) }

// dragEvent is the next event for a list's tag, in the order they came. While an
// item is pressed or held it takes Escape too, before the terminal does; ok is
// false when there is nothing left.
func dragEvent[K comparable](win *window, gtx layout.Context, r *reorder[K], f pointer.Filter) (e pointer.Event, ok bool) {
	for {
		var ev event.Event
		if r.active() {
			ev, ok = gtx.Event(f, key.Filter{Name: key.NameEscape})
		} else {
			ev, ok = gtx.Event(f)
		}
		if !ok {
			return e, false
		}
		if win.bench.IgnoreInput() {
			continue
		}
		switch ev := ev.(type) {
		case pointer.Event:
			return ev, true
		case key.Event:
			if ev.State == key.Press {
				r.cancel()
				win.w.Invalidate()
			}
		}
	}
}

// stray reports whether a press, drag or release is not the one button or finger
// that may hold an item, and so must do nothing. A second button or finger puts a
// held item back: Gio stops following the pointer at any button's release.
func (r *reorder[K]) stray(e pointer.Event) bool {
	other := r.active() && e.PointerID != r.pointer
	first := e.Buttons.Contain(pointer.ButtonPrimary)
	switch e.Kind {
	case pointer.Press:
		// The first button alone is a new press, even when the last release never came.
		if other || first && e.Buttons != pointer.ButtonPrimary {
			r.cancel()
			return true
		}
	case pointer.Release:
		if !other && first {
			r.cancel()
			return true
		}
		return other
	case pointer.Drag:
		return other
	}
	return false
}

// dropDrags forgets any drag at once, when its list goes away under it.
func (win *window) dropDrags() {
	if win.side.drag.moving() {
		win.side.cache.drawValid = false // its picture has the space out of its place
	}
	win.strip.drag.phase, win.side.drag.phase = dragOff, dragOff
}

// stripSpans is the strip's draggable items: a tab with its workers is one.
func (win *window) stripSpans() (out []dragSpan[tabs.TabID]) {
	s := &win.strip
	for _, t := range s.lay.Tabs {
		if row, _ := rowByID(win.side.cache.base, t.ID); row.Worker && len(out) > 0 {
			out[len(out)-1].size += t.Rect.Dx()
			continue
		}
		out = append(out, dragSpan[tabs.TabID]{t.ID, t.Rect.Min.X + s.lay.Scroll, t.Rect.Dx()})
	}
	return out
}

// armTab makes the tab just pressed draggable; a worker only moves with its agent.
func (win *window) armTab(id tabs.TabID, x int, by pointer.ID) {
	s := &win.strip
	s.drag.cancel()
	if row, _ := rowByID(win.side.cache.base, id); !row.Worker {
		s.drag.arm(&win.motion, win.stripSpans(), id, x, s.lay.Scroll)
		s.drag.pointer = by
	}
}

// moveTabs puts the shown space's tabs in order, workers after their agent.
func (win *window) moveTabs(order []tabs.TabID) {
	spans := win.stripSpans()
	ids := make([]tabs.TabID, 0, len(win.strip.lay.Tabs))
	for _, lead := range order {
		on := false
		for _, t := range win.strip.lay.Tabs {
			if slices.ContainsFunc(spans, func(s dragSpan[tabs.TabID]) bool { return s.key == t.ID }) {
				on = t.ID == lead
			}
			if on {
				ids = append(ids, t.ID)
			}
		}
	}
	win.mgr.Arrange(ids)
	win.publishControl()
	win.w.Invalidate()
}

// spaceSpans is the sidebar's draggable items: a space with its documents.
func spaceSpans(gtx layout.Context, m sideModel) (out []dragSpan[string]) {
	y := 0
	for _, s := range m.Spaces {
		h := spaceSpan(gtx, s)
		out = append(out, dragSpan[string]{s.Key, y, h})
		y += h
	}
	return out
}

// moveSpaces puts the spaces in order. Shell stays last on its own until it is
// put somewhere else, which is remembered.
func (win *window) moveSpaces(order []string) {
	var ids []tabs.TabID
	spaces := win.spaces()
	for _, k := range order {
		for _, sp := range spaces {
			if sp.Key == k {
				ids = append(ids, sp.Tabs...)
			}
		}
	}
	if i := slices.Index(order, shellSpaceKey); i >= 0 {
		win.shellPlaced = i < len(order)-1
		if win.restore != nil {
			win.restore.SetShellPlaced(win.shellPlaced)
		}
	}
	win.mgr.Arrange(ids)
	win.publishControl()
	win.w.Invalidate()
}

// restoreShellPlace takes Shell's saved place.
func (win *window) restoreShellPlace() { win.shellPlaced = win.restoreSaved.ShellPlaced }

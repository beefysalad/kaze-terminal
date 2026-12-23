package ui

import (
	"image"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

type workerPopover struct {
	open      bool
	tag       bool
	box, stop image.Rectangle
	rows      []workerPopoverRow
	tabs      []*tabs.Tab
	inputs    []workerPopoverInput
	key       workerPopoverKey
	valid     bool
	ops       op.Ops
	call      op.CallOp
	draws     uint64
	fade      fader
	// The rows scroll under a fixed Stop all workers when they do not fit.
	scroll, scrollMax int
}
type workerPopoverInput struct {
	id                 tabs.TabID
	name, agent, state string
}
type workerPopoverKey struct {
	size   image.Point
	anchor image.Rectangle
	count  int
	metric unit.Metric
	locale system.Locale
	theme  theme.Chrome
	shaper *text.Shaper
	// The highest the popover may start, and how far its rows are scrolled.
	top, scroll int
}

type workerPopoverRow struct {
	id   tabs.TabID
	rect image.Rectangle
	name string
}

func (win *window) drawWorkerPopover(gtx layout.Context) {
	s := &win.stat.workers
	if s.open && (win.workerCount() == 0 || win.set.shown || win.palette.open) {
		s.open = false
	}
	if !s.open {
		s.scroll = 0
		win.motion.paint(gtx, &s.fade, false) // the retained ops, leaving
		return
	}
	// Compare raw presentation values before formatting, fitting or shaping text.
	// Retain both the tab scratch and Gio ops, as the sidebar does.
	key := workerPopoverKey{gtx.Constraints.Max, win.statusRect(grpWorkers), win.workerCount(), gtx.Metric, gtx.Locale, win.ui.th, win.ui.shaper, win.popoverTop(gtx), s.scroll}
	dirty := !s.valid || s.key != key
	s.tabs = win.mgr.TabsInto(s.tabs)
	n := 0
	for _, t := range s.tabs {
		if t.Role != "worker" {
			continue
		}
		name := win.names[t.ID]
		if name == "" {
			name = t.Title
		}
		agent, first, needs := win.workerPresentation(t.ID)
		state := "idle"
		a := win.rowAgent(t.ID)
		switch {
		case t.Exited:
			state = "exited"
		case needs || first == "failed" || first == "unconfirmed":
			state = "needs you"
		case a.running:
			state = "working"
		case first == "pending":
			state = "starting"
		}
		in := workerPopoverInput{t.ID, name, agent, state}
		if n >= len(s.inputs) {
			s.inputs = append(s.inputs, in)
			dirty = true
		} else if s.inputs[n] != in {
			s.inputs[n] = in
			dirty = true
		}
		n++
	}
	if n != len(s.inputs) {
		clear(s.inputs[n:])
		s.inputs = s.inputs[:n]
		dirty = true
	}
	if dirty {
		s.ops.Reset()
		cached := gtx
		cached.Ops = &s.ops
		rec := op.Record(cached.Ops)
		win.buildWorkerPopover(cached)
		s.call = rec.Stop()
		// Fitting a new name can load a fallback font and replace the shaper.
		key.shaper = win.ui.shaper
		s.key, s.valid = key, true
		s.draws++
	}
	s.fade.call, s.fade.kept = s.call, true
	win.motion.paint(gtx, &s.fade, true)
	// Any press outside closes it, only while it is open.
	area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, &s.tag)
	area.Pop()
}

// The popover's sizes in dp: its width, edge padding, one worker's row and
// the Stop all workers button.
const (
	workerPopWDp    = 340
	workerPopPadDp  = 12
	workerPopRowDp  = 42
	workerPopStopDp = 32
)

// popoverSpan is the popover's left edge and width.
func (win *window) popoverSpan(gtx layout.Context) (x, w int) {
	edge := gtx.Dp(popEdgeDp)
	w = min(gtx.Dp(workerPopWDp), gtx.Constraints.Max.X-2*edge)
	return max(edge, min(win.statusRect(grpWorkers).Max.X-w, gtx.Constraints.Max.X-w-edge)), w
}

// popoverTop is the highest the popover may start: under a pending decision
// and the find bar while that leaves room for a row and Stop all workers,
// else the window's top, over them like any menu until a press outside.
func (win *window) popoverTop(gtx layout.Context) int {
	x, w := win.popoverSpan(gtx)
	top := gtx.Dp(8)
	for _, r := range [...]image.Rectangle{win.decision, win.findBar} {
		if !r.Empty() && r.Min.X < x+w && x < r.Max.X {
			top = max(top, r.Max.Y+gtx.Dp(8))
		}
	}
	bottom := win.statusRect(grpWorkers).Min.Y - gtx.Dp(8)
	if bottom-top < 2*gtx.Dp(workerPopPadDp)+gtx.Dp(workerPopRowDp)+gtx.Dp(workerPopStopDp) {
		return gtx.Dp(8)
	}
	return top
}

func (win *window) buildWorkerPopover(gtx layout.Context) {
	s := &win.stat.workers
	c, ops := win.ui, gtx.Ops
	k := &c.bars
	x, w := win.popoverSpan(gtx)
	pad, rowH, btnH := gtx.Dp(workerPopPadDp), gtx.Dp(workerPopRowDp), gtx.Dp(workerPopStopDp)
	bottom := win.statusRect(grpWorkers).Min.Y - gtx.Dp(8)
	all := win.workerCount() * rowH
	h := 2*pad + all + gtx.Dp(36) // with a little air under the button
	// A short window gives the air up first; then the rows scroll.
	if room := bottom - win.popoverTop(gtx); h > room {
		h = min(2*pad+all+btnH, room)
	}
	s.box = image.Rect(x, max(gtx.Dp(8), bottom-h), x+w, bottom)
	list := image.Rect(x+pad, s.box.Min.Y+pad, x+w-pad, s.box.Min.Y+pad)
	list.Max.Y += min(all, max(s.box.Dy()-2*pad-btnH, 0))
	s.scrollMax = max(len(s.inputs)*rowH-list.Dy(), 0)
	s.scroll = min(max(s.scroll, 0), s.scrollMax)
	c.popSurface(gtx, s.box)
	cl := clip.UniformRRect(s.box, gtx.Dp(popRadiusDp)).Push(ops)
	s.rows = s.rows[:0]
	rowClip := clip.Rect(list).Push(ops)
	for i, in := range s.inputs {
		y := list.Min.Y + i*rowH - s.scroll
		rect := image.Rect(list.Min.X, y, list.Max.X, y+rowH)
		seen := rect.Intersect(list)
		if seen.Empty() {
			continue
		}
		name := in.name
		if name == "" {
			name = "t" + strconv.Itoa(int(in.id))
		}
		agent, state := in.agent, in.state
		col := k.popFG
		if state == "needs you" {
			col = k.popNeeds
		}
		call, sz, shownName := c.fitWorkerName(gtx, name, 12, rect.Dx(), col)
		place(ops, call, rect.Min)
		call, _ = c.fitSide(gtx, agent+" · "+state, 11, rect.Dx(), k.popMuted)
		place(ops, call, image.Pt(rect.Min.X, y+sz.Y+gtx.Dp(3)))
		s.rows = append(s.rows, workerPopoverRow{in.id, seen, shownName})
	}
	rowClip.Pop()
	if s.scrollMax > 0 {
		thumbH := max(gtx.Dp(18), list.Dy()*list.Dy()/(list.Dy()+s.scrollMax))
		thumbY := list.Min.Y + (list.Dy()-thumbH)*s.scroll/s.scrollMax
		thumb := image.Rect(s.box.Max.X-gtx.Dp(7), thumbY, s.box.Max.X-gtx.Dp(4), thumbY+thumbH)
		paint.FillShape(ops, k.raised, clip.UniformRRect(thumb, gtx.Dp(2)).Op(ops))
	}
	s.stop = image.Rect(x+pad, list.Max.Y, x+w-pad, list.Max.Y+btnH)
	paint.FillShape(ops, k.raised, clip.UniformRRect(s.stop, gtx.Dp(10)).Op(ops))
	call, sz := c.fitSideWeight(gtx, "Stop all workers", 12, s.stop.Dx()-pad, k.capText, font.Bold)
	place(ops, call, image.Pt(s.stop.Min.X+pad/2, s.stop.Min.Y+(s.stop.Dy()-sz.Y)/2))
	cl.Pop()
}

func (win *window) workerPopoverEvents(gtx layout.Context) {
	s := &win.stat.workers
	if !s.open {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.tag, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}, key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		if win.bench.IgnoreInput() {
			continue
		}
		switch e := ev.(type) {
		case key.Event:
			if e.State == key.Press {
				s.open = false
				win.w.Invalidate()
			}
		case pointer.Event:
			if e.Kind == pointer.Scroll {
				if !s.fade.blank && e.Position.Round().In(s.box) {
					s.scroll = min(max(s.scroll+int(e.Scroll.Y), 0), s.scrollMax)
					if win.w != nil {
						win.w.Invalidate()
					}
				}
				continue
			}
			if s.fade.blank || !e.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			win.workerPopoverClick(e.Position.Round())
		}
	}
}
func (win *window) workerPopoverClick(p image.Point) {
	s := &win.stat.workers
	if p.In(s.stop) {
		win.stopWorkerTabs(0)
	} else {
		for _, r := range s.rows {
			if p.In(r.rect) {
				win.selectSession(r.id)
				break
			}
		}
		s.open = false
	}
	if win.w != nil {
		win.w.Invalidate()
	}
}

// workerCount includes exited workers until their tabs are closed.
func (win *window) workerCount() int {
	return len(win.workers)
}
func (win *window) hasWorkers(parent tabs.TabID) bool {
	for _, w := range win.workers {
		if w.parent == parent {
			return true
		}
	}
	return false
}

// stopWorkerTabs is called only by UI actions, sharing the normal close path.
func (win *window) stopWorkerTabs(parent tabs.TabID) {
	for _, t := range win.mgr.Tabs() {
		if t.Role == "worker" && (parent == 0 || t.Parent == parent) {
			win.closeTab(t.ID)
		}
	}
	win.stat.workers.open = false
}

func workerCounter(n int) string {
	if n == 0 {
		return ""
	}
	if n == 1 {
		return "1 worker"
	}
	return strconv.Itoa(n) + " workers"
}

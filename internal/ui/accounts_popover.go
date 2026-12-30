package ui

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// accountPopover is the list of Claude accounts over the status bar.
type accountPopover struct {
	open   bool
	tag    bool
	sel    int // the row the keyboard is on
	box    image.Rectangle
	rows   []image.Rectangle // as List, seen parts only
	manage image.Rectangle
	fade   fader
}

const (
	accountPopWDp   = 300
	accountPopRowDp = 46
)

// accountLabel is the status bar's word on t's account, and a shorter one for a
// narrow bar; "" with only one account.
func (win *window) accountLabel(t *tabs.Tab) (label, short string) {
	if !win.accts.several() {
		return "", ""
	}
	st := win.accts.store
	if t != nil {
		if sw := win.accts.switches[t.ID]; sw != nil && sw.closing {
			return "Changing to " + st.Name(sw.to), "to " + shortName(st.Name(sw.to))
		} else if sw != nil {
			return st.Name(sw.from) + ", then " + st.Name(sw.to), "then " + shortName(st.Name(sw.to))
		}
	}
	label = st.Name(win.shownAccount(t))
	return label, shortName(label)
}

// shortName keeps enough of a long account name to tell it apart.
func shortName(s string) string {
	const n = 10 // runes
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

// accountUsageText is account id's plan limits in one line, for information only.
func (win *window) accountUsageText(id string, now time.Time) string {
	var parts []string
	for _, d := range win.usageDetails(win.accountUsage(id), now) {
		parts = append(parts, d.Name+" "+strconv.Itoa(d.Pct)+"%")
	}
	if len(parts) == 0 {
		return "No usage seen yet"
	}
	text := strings.Join(parts, " · ")
	if win.opt.Config.UsageDisplay == "remaining" {
		return text + " left"
	}
	return text
}

func (win *window) toggleAccountPopover() {
	p := &win.accts.pop
	p.open = !p.open && win.accts.several()
	if p.open {
		win.stat.workers.open = false
		p.sel = 0
		now := win.shownAccount(win.mgr.Active())
		for i, a := range win.accts.store.List() {
			if a.ID == now {
				p.sel = i
			}
		}
	}
	win.redraw()
}

func (win *window) drawAccountPopover(gtx layout.Context) {
	p := &win.accts.pop
	if p.open && (!win.accts.several() || win.set.shown || win.palette.open) {
		p.open = false
	}
	if p.open {
		win.recordAccountPopover(p.fade.record(gtx))
		p.fade.keep()
	}
	win.motion.paint(gtx, &p.fade, p.open)
	if !p.open {
		return
	}
	// Any press outside closes it, only while it is open.
	area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, &p.tag)
	area.Pop()
}

func (win *window) recordAccountPopover(gtx layout.Context) {
	p, c, ops := &win.accts.pop, win.ui, gtx.Ops
	k := &c.bars
	list := win.accts.store.List()
	edge, pad, rowH, btnH := gtx.Dp(popEdgeDp), gtx.Dp(8), gtx.Dp(accountPopRowDp), gtx.Dp(32)
	size := gtx.Constraints.Max
	w := min(gtx.Dp(accountPopWDp), size.X-2*edge)
	anchor := win.statusRect(grpAccount) // empty when the bar is too narrow for it
	x := max(edge, min(anchor.Max.X-w, size.X-w-edge))
	bottom := win.stat.y - gtx.Dp(8)
	h := 3*pad + len(list)*rowH + btnH
	p.box = image.Rect(x, max(gtx.Dp(8), bottom-h), x+w, bottom)
	c.popSurface(gtx, p.box)
	cl := clip.UniformRRect(p.box, gtx.Dp(popRadiusDp)).Push(ops)
	defer cl.Pop()
	p.manage = image.Rect(x+pad, p.box.Max.Y-pad-btnH, x+w-pad, p.box.Max.Y-pad)
	area := image.Rect(x+pad, p.box.Min.Y+pad, x+w-pad, p.manage.Min.Y-pad)
	p.rows = p.rows[:0]
	// The list is short; in a window too low for it, the chosen row stays in sight.
	skip := max((p.sel+1)*rowH-area.Dy(), 0)
	rowsClip := clip.Rect(area).Push(ops)
	t := win.mgr.Active()
	now, picked := win.shownAccount(t), win.accts.store.Picked()
	for i, a := range list {
		r := image.Rect(area.Min.X, area.Min.Y+i*rowH-skip, area.Max.X, area.Min.Y+(i+1)*rowH-skip)
		p.rows = append(p.rows, r.Intersect(area))
		if i == p.sel {
			paint.FillShape(ops, k.raised, clip.UniformRRect(r, gtx.Dp(10)).Op(ops))
		}
		tx := r.Min.X + gtx.Dp(30)
		if a.ID == now {
			c.icon(gtx, "check", image.Rect(r.Min.X+gtx.Dp(9), r.Min.Y+rowH/2-gtx.Dp(6), r.Min.X+gtx.Dp(21), r.Min.Y+rowH/2+gtx.Dp(6)), k.popFG)
		}
		room := r.Max.X - gtx.Dp(8) - tx
		if a.ID == picked {
			call, sz := c.labelW(gtx, "New tabs", 10.5, k.popMuted, font.Medium)
			place(ops, call, image.Pt(r.Max.X-gtx.Dp(8)-sz.X, r.Min.Y+gtx.Dp(8)))
			room -= sz.X + gtx.Dp(8)
		}
		call, sz := c.fitSideWeight(gtx, a.Name, 12.5, room, k.popFG, font.SemiBold)
		place(ops, call, image.Pt(tx, r.Min.Y+gtx.Dp(6)))
		sub, _ := c.fitSide(gtx, win.accountUsageText(a.ID, gtx.Now), 11, r.Max.X-gtx.Dp(8)-tx, k.popMuted)
		place(ops, sub, image.Pt(tx, r.Min.Y+gtx.Dp(6)+sz.Y+gtx.Dp(2)))
	}
	rowsClip.Pop()
	paint.FillShape(ops, k.raised, clip.UniformRRect(p.manage, gtx.Dp(10)).Op(ops))
	call, sz := c.fitSideWeight(gtx, "Manage accounts", 12, p.manage.Dx()-pad, k.capText, font.Bold)
	place(ops, call, image.Pt(p.manage.Min.X+gtx.Dp(10), p.manage.Min.Y+(btnH-sz.Y)/2))
}

func (win *window) accountPopoverEvents(gtx layout.Context) {
	p := &win.accts.pop
	for p.open {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.tag, Kinds: pointer.Press | pointer.Move},
			key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter})
		if !ok {
			return
		}
		if win.bench.IgnoreInput() {
			continue
		}
		switch e := ev.(type) {
		case key.Event:
			if e.State == key.Press {
				win.accountPopoverKey(e.Name)
			}
		case pointer.Event:
			at := e.Position.Round()
			if p.fade.blank {
				continue
			}
			if e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonPrimary) {
				win.accountPopoverClick(at)
				continue
			}
			for i, r := range p.rows {
				if at.In(r) && i != p.sel {
					p.sel = i
					win.redraw()
				}
			}
		}
	}
}

func (win *window) accountPopoverKey(name key.Name) {
	p := &win.accts.pop
	list := win.accts.store.List()
	switch name {
	case key.NameUpArrow:
		p.sel = (p.sel + len(list) - 1) % len(list)
	case key.NameDownArrow:
		p.sel = (p.sel + 1) % len(list)
	case key.NameReturn, key.NameEnter:
		p.open = false
		win.pickAccount(list[min(p.sel, len(list)-1)].ID)
	case key.NameEscape:
		p.open = false
	}
	win.redraw()
}

func (win *window) accountPopoverClick(at image.Point) {
	p := &win.accts.pop
	p.open = at.In(p.box) // between the rows nothing happens
	list := win.accts.store.List()
	for i, r := range p.rows {
		if at.In(r) && i < len(list) {
			p.open = false
			win.pickAccount(list[i].ID)
			return
		}
	}
	if at.In(p.manage) {
		p.open = false
		win.openAgentSettings()
	}
	win.redraw()
}

// openAgentSettings shows Settings, Agents.
func (win *window) openAgentSettings() {
	win.openSettings()
	for i, s := range win.sections() {
		if s.title == "Agents" {
			win.selectSection(i)
		}
	}
}

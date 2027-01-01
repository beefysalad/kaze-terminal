package ui

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type profileClose struct {
	target *profileRuntime
	name   string
	rect   image.Rectangle
}

func (win *window) focusAfterProfileDialogChange(gtx layout.Context) {
	win.wantFocus = true
	// Register the new keyboard target before the frame sends its focus command.
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: win.focusTarget()}); !ok {
			break
		}
	}
}

func (win *window) drawProfileClose(gtx layout.Context) {
	u, c := &win.profiles, win.ui
	if u.pending == nil {
		return
	}
	if win.wantFocus {
		win.focusAfterProfileDialogChange(gtx)
	}
	screen := image.Rectangle{Max: gtx.Constraints.Max}
	paint.FillShape(gtx.Ops, c.scrim(), clip.Rect(screen).Op())
	box := image.Rectangle{Max: image.Pt(min(gtx.Dp(420), screen.Dx()-gtx.Dp(24)), gtx.Dp(192))}
	box = box.Add(screen.Max.Sub(box.Max).Div(2))
	c.floatSurface(gtx, box, gtx.Dp(floatRadiusDp))
	body := box.Inset(gtx.Dp(22))
	title, sz := c.fitSideWeight(gtx, "Close "+u.pending.name+"?", 17, body.Dx(), c.bars.popFG, font.SemiBold)
	place(gtx.Ops, title, body.Min)
	y := body.Min.Y + sz.Y + gtx.Dp(12)
	p := page{gtx: gtx, c: c}
	for _, line := range p.wrap("All terminals and agents in this profile will stop. Unsaved work may be lost. Your profile and settings will be kept.", 13, body.Dx()) {
		call, sz := c.labelW(gtx, line, 13, c.bars.popMuted, font.Normal)
		place(gtx.Ops, call, image.Pt(body.Min.X, y))
		y += sz.Y
	}
	x := body.Max.X
	button := func(label string, ink pillInk) image.Rectangle {
		call, sz := c.softButton(gtx, label, ink)
		r := image.Rectangle{Max: image.Pt(x, body.Max.Y)}
		r.Min = r.Max.Sub(sz)
		place(gtx.Ops, call, r.Min)
		x = r.Min.X - gtx.Dp(8)
		return r
	}
	u.confirm = button("Close profile", pillInk{c.bars.popHigh, onFill(c.bars.popHigh)})
	u.cancel = button("Cancel", c.bars.soft)
	area := clip.Rect(screen).Push(gtx.Ops)
	event.Op(gtx.Ops, &u.dialog)
	area.Pop()
}

func (win *window) closeProfileEvents(gtx layout.Context) {
	u := &win.profiles
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.dialog, Kinds: pointer.Press}, key.Filter{Name: key.NameEscape}, key.Filter{Focus: &u.dialog, Optional: allMods})
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.Event:
			if e.State != key.Press || e.Name != key.NameEscape {
				continue
			}
		case pointer.Event:
			if !e.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			pos := e.Position.Round()
			if pos.In(u.confirm) {
				if !win.opt.profile.closeOther(u.pending.target) {
					win.note("This profile is no longer available to close")
				}
			} else if !pos.In(u.cancel) {
				continue
			}
		default:
			continue
		}
		u.pending = nil
		win.focusAfterProfileDialogChange(gtx)
		win.redraw()
		return
	}
}

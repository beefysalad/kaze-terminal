package ui

import (
	"fmt"
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

type bannerKind int

const (
	bannerBody bannerKind = iota
	bannerShell
	bannerRun
)

type bannerHit struct {
	rect image.Rectangle
	kind bannerKind
}

type bannerButton struct {
	kind bannerKind
	text string
}

// bannerButtons are the banner's buttons, left to right. A failure only offers to
// hide the banner; Run commands shows once the owner is asked about the prompt.
func bannerButtons(r *workspaces.TabRun) []bannerButton {
	switch r.State {
	case workspaces.Failed:
		return []bannerButton{{bannerShell, "Dismiss"}}
	case workspaces.NeedsConfirmation:
		return []bannerButton{{bannerRun, "Run commands"}, {bannerShell, "Use shell"}}
	}
	return []bannerButton{{bannerShell, "Use shell"}}
}

// bannerText is what a waiting or failed member's banner says.
func bannerText(r *workspaces.TabRun) string {
	switch {
	case r.State == workspaces.Failed:
		return r.Err
	case r.State == workspaces.Waiting && !r.DepReady && r.Wait == workspaces.WaitPort:
		return fmt.Sprintf("Waiting for port %d…", r.Port)
	case r.State == workspaces.Waiting && !r.DepReady:
		return "Waiting for Docker…"
	}
	return "Waiting for shell prompt"
}

func bannerShown(m *wsMember) bool {
	if m == nil {
		return false
	}
	switch m.run.State {
	case workspaces.Waiting, workspaces.NeedsConfirmation:
		return true
	case workspaces.Failed:
		return !m.hideBanner
	}
	return false
}

// drawWsBanner draws the shown tab's launch banner over the top of the
// terminal area, never into the shell, and records its buttons.
func (win *window) drawWsBanner(gtx layout.Context, t *tabs.Tab, termRect image.Rectangle) {
	win.wsr.hits, win.wsr.rect = win.wsr.hits[:0], image.Rectangle{}
	m := win.bannerMember(t)
	if !bannerShown(m) {
		return
	}
	win.wsr.hitTab = t.ID
	c, ops := win.ui, gtx.Ops
	margin, padX, padY, gap := gtx.Dp(8), gtx.Dp(14), gtx.Dp(10), gtx.Dp(8)
	line := max(gtx.Dp(1), 1)

	btns := bannerButtons(&m.run)
	r := image.Rect(termRect.Min.X+margin, termRect.Min.Y+margin, termRect.Max.X-margin, termRect.Min.Y+margin)
	btnsW := 0
	type placed struct {
		kind bannerKind
		call op.CallOp
		size image.Point
	}
	var bs []placed
	for _, b := range btns {
		ink := c.bars.soft
		if b.kind == bannerRun {
			ink = c.bars.primary // the one main action
		}
		call, sz := c.softButton(gtx, b.text, ink)
		bs = append(bs, placed{b.kind, call, sz})
		btnsW += sz.X + gap
	}
	room := r.Dx() - 2*padX - btnsW
	headCol := c.bars.popFG
	if m.run.State == workspaces.Failed {
		headCol = c.bars.popNeeds
	}
	head, headSz := c.fitLabel(gtx, bannerText(&m.run), room, headCol)
	body, bodySz := c.fitLabel(gtx, m.run.Line, room, c.bars.popMuted)
	r.Max.Y = r.Min.Y + max(headSz.Y+bodySz.Y+2*padY+line, gtx.Dp(btnHDp)+2*gtx.Dp(8))
	if r.Dx() <= 0 {
		return
	}
	win.wsr.rect = r
	c.floatSurface(gtx, r, gtx.Dp(floatRadiusDp))
	ty := r.Min.Y + (r.Dy()-headSz.Y-bodySz.Y-line)/2
	text := clip.Rect(image.Rect(r.Min.X+padX, r.Min.Y, r.Min.X+padX+max(room, 0), r.Max.Y)).Push(ops)
	place(ops, head, image.Pt(r.Min.X+padX, ty))
	place(ops, body, image.Pt(r.Min.X+padX, ty+headSz.Y+line))
	text.Pop()
	win.wsr.hits = append(win.wsr.hits, bannerHit{rect: r, kind: bannerBody})

	x := r.Max.X - gtx.Dp(10)
	for i := len(bs) - 1; i >= 0; i-- {
		b := bs[i]
		y := r.Min.Y + (r.Dy()-b.size.Y)/2
		br := image.Rect(x-b.size.X, y, x, y+b.size.Y)
		place(ops, b.call, br.Min)
		win.wsr.hits = append(win.wsr.hits, bannerHit{rect: br, kind: b.kind})
		x -= b.size.X + gap
	}
	// Above the terminal's own area, so a click here never reaches the shell.
	area := clip.Rect(r).Push(ops)
	event.Op(ops, &win.wsr.tag)
	area.Pop()
}

func (win *window) bannerEvents(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &win.wsr.tag, Kinds: pointer.Press})
		if !ok {
			return
		}
		if e, ok := ev.(pointer.Event); ok {
			win.bannerPress(e)
		}
	}
}

// bannerPress handles a press on the banner: Use shell hands the tab to the
// owner (or hides a failure), Run commands confirms the prompt.
func (win *window) bannerPress(e pointer.Event) {
	if e.Kind != pointer.Press || !e.Buttons.Contain(pointer.ButtonPrimary) || win.bench.IgnoreInput() {
		return
	}
	t := win.mgr.Lookup(win.wsr.hitTab)
	m := win.bannerMember(t)
	if m == nil {
		return
	}
	p := e.Position.Round()
	for i := len(win.wsr.hits) - 1; i >= 0; i-- { // buttons were added after the body
		h := win.wsr.hits[i]
		if !p.In(h.rect) {
			continue
		}
		switch h.kind {
		case bannerShell:
			if m.run.State == workspaces.Failed {
				m.hideBanner = true
			} else {
				win.wsEvent(m, t, workspaces.UserInputEvent{})
				win.takeOver(t) // a waiting new session drops its claude line
			}
		case bannerRun:
			win.wsEvent(m, t, workspaces.RunCommandsEvent{})
		}
		win.wantFocus = true
		if win.w != nil {
			win.w.Invalidate()
		}
		return
	}
}

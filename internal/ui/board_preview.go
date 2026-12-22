package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/subagents"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
)

// boardPreviewAgent is the agent the preview shows, nil when none is selected
// or it is gone.
func (win *window) boardPreviewAgent() *subagents.Agent {
	if win.board.sel == (subagents.Key{}) {
		return nil
	}
	return win.subs.Get(win.board.sel)
}

// boardShortDp is the preview height under which its gaps close up.
const boardShortDp = 220

// drawBoardPreview draws the selected agent in r (mockup .ph, .acts, .pbody): its
// state, type and time, task, session, actions, then its Activity or Report
// with the docked panel's timeline and report layout. The transcript is read
// only here, with the panel's polling rules.
func (win *window) drawBoardPreview(gtx layout.Context, r image.Rectangle, ink boardInk) {
	b, c, ops, dp := &win.board, win.ui, gtx.Ops, gtx.Dp
	b.openIn, b.copy, b.reader = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	steps := b.prevHits.steps[:0]
	b.prevHits = dockHits{}
	pg := ink.page
	rec := func(s string) { b.texts = append(b.texts, s) }
	rad := dp(boardCardDp)
	fillRound(gtx, r, ink.card, rad)
	cl := clip.UniformRRect(r, rad).Push(ops)
	defer cl.Pop()
	pg = ink.onCard
	a := win.boardPreviewAgent()
	if a == nil {
		head, line := "Pick an agent", "Its steps, messages and report show here."
		rec(head)
		rec(line)
		hc, hs := c.labelW(gtx, head, 14, pg.text, font.SemiBold)
		lc, ls := c.fitSans(gtx, line, 13, r.Dx()-2*dp(24), pg.muted, font.Normal)
		y := r.Min.Y + dp(56)
		place(ops, hc, image.Pt(r.Min.X+(r.Dx()-hs.X)/2, y))
		place(ops, lc, image.Pt(r.Min.X+(r.Dx()-ls.X)/2, y+hs.Y+dp(4)))
		return
	}
	if b.prev.agent != a.Key {
		b.prev = dockSession{agent: a.Key, follow: true}
	}
	if at, ok := win.dockTick(&b.prev, a, gtx.Now); ok {
		gtx.Execute(op.InvalidateCmd{At: at})
	}

	x0, x1 := r.Min.X+dp(18), r.Max.X-dp(18)
	// A short card closes its gaps up, so the body under the buttons keeps a line.
	gap := func(roomy, short unit.Dp) int {
		if r.Dy() < dp(boardShortDp) {
			return dp(short)
		}
		return dp(roomy)
	}
	y := r.Min.Y + gap(16, 8)

	// Eyebrow: the state, the type in a pill, the elapsed time.
	state, stCol := "Running", pg.accent
	switch a.State {
	case subagents.Waiting:
		state, stCol = "Needs you", pg.needs
	case subagents.Done:
		state, stCol = "Done", pg.done
	}
	rec(state)
	// A tinted pill, its text readable on its own fill.
	tint := mix(ink.card, stCol, 0.16)
	sc, ssz := c.pill(gtx, state, pillInk{tint, render.Readable(stCol, tint)})
	pillH := ssz.Y
	mid := y + pillH/2
	place(ops, sc, image.Pt(x0, y))
	x := x0 + ssz.X + dp(8)
	rec(a.Type)
	tc, ts := c.fitSide(gtx, a.Type, 11, max((x1-x)/2, 0), pg.kind)
	pr := image.Rect(x, mid-pillH/2, x+ts.X+2*dp(8), mid-pillH/2+pillH)
	fillRound(gtx, pr, ink.raised, pillH/2)
	place(ops, tc, image.Pt(pr.Min.X+dp(8), mid-ts.Y/2))
	x = pr.Max.X + dp(8)
	el := agentElapsed(a, time.Now())
	rec(el)
	ec, es := c.label(gtx, el, 11, pg.muted)
	place(ops, ec, image.Pt(x, mid-es.Y/2))
	y += pillH + gap(10, 4)

	// The task as a title, then where it runs.
	task := a.Task
	if task == "" {
		task = a.Type
	}
	rec(task)
	kc, ks := c.fitSans(gtx, task, 17, x1-x0, pg.text, font.SemiBold)
	place(ops, kc, image.Pt(x0, y))
	y += ks.Y + dp(4)
	title, repo := win.sessionName(tabs.TabID(a.Tab))
	x, lineH := x0, 0
	for _, part := range [...]struct {
		s   string
		col color.NRGBA
		w   font.Weight
	}{{"In ", pg.muted, font.Normal}, {title, pg.text, font.Medium}, {" · " + repo, pg.muted, font.Normal}} {
		if part.s == "" || part.s == " · " || x >= x1 {
			continue
		}
		rec(part.s)
		call, sz := c.fitSans(gtx, part.s, 12, x1-x, part.col, part.w)
		place(ops, call, image.Pt(x, y))
		x += sz.X
		lineH = max(lineH, sz.Y)
	}
	y += lineH + gap(14, 6)

	// Actions.
	bx := x0
	button := func(label string, fill, fg color.NRGBA) image.Rectangle {
		rec(label)
		call, sz := c.labelW(gtx, label, 12, fg, font.Medium)
		br := image.Rect(bx, y, bx+sz.X+2*dp(btnPadDp), y+dp(btnHDp))
		if br.Max.X > x1 {
			return image.Rectangle{}
		}
		fillRound(gtx, br, fill, dp(btnRadiusDp))
		place(ops, call, image.Pt(br.Min.X+dp(btnPadDp), br.Min.Y+(br.Dy()-sz.Y)/2))
		bx = br.Max.X + dp(8)
		return br
	}
	b.openIn = button("Open in session", ink.priBG, ink.priFG)
	if a.State == subagents.Done {
		b.copy = button("Copy report", ink.raised, pg.text)
		b.reader = button("Open in reader", ink.raised, pg.text)
	}
	y += dp(btnHDp) + gap(14, 6)

	// Body on the terminal's background, as the docked panel draws it: an
	// inner card, so the sheet-coloured parts of the panel sit right on it.
	body := image.Rect(r.Min.X+dp(boardInsetDp), y, r.Max.X-dp(boardInsetDp), r.Max.Y-dp(boardInsetDp))
	if y >= r.Max.Y-dp(boardInsetDp) { // image.Rect would have swapped its ends
		b.prevHits = dockHits{}
		return
	}
	fillRound(gtx, body, win.pal.BG, dp(btnRadiusDp))
	bc := c.dockColors(win.pal.BG)
	// Activity's mode row carries its own label; the report gets one here.
	inner := image.Rect(x0, body.Min.Y+gap(12, 4), x1, body.Max.Y-gap(8, 4))
	if a.State == subagents.Done && r.Dy() >= dp(boardShortDp) {
		rec("Report")
		lc, ls := c.labelW(gtx, "Report", 12, bc.muted, font.SemiBold)
		place(ops, lc, image.Pt(x0, body.Min.Y+dp(16)))
		inner.Min.Y = body.Min.Y + dp(16) + ls.Y + dp(10)
	}
	h := dockHits{body: body, steps: steps}
	if inner.Dx() > 0 && inner.Dy() > 0 {
		if a.State == subagents.Done {
			win.drawDockReport(gtx, &b.prev, a, inner, bc, &h, &b.texts)
		} else {
			win.drawDockActivity(gtx, &b.prev, a, inner, bc, &h, &b.texts)
		}
	}
	b.prevHits = h
}

package ui

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

type consentDrawKey struct {
	consent *workerConsent
	rect    image.Rectangle
	metric  unit.Metric
	theme   theme.Chrome
	height  int  // the window's, which decides how tightly the banner packs
	finding bool // an open find bar needs room under the banner
}

// The banner shares workspace banner geometry, colors and hit kinds. Its
// stacked text and button row retain the complete decision at narrow widths.
// Cached drawing keeps an unchanged pending banner allocation free.
func (win *window) drawWorkerConsent(gtx layout.Context, t *tabs.Tab, termRect image.Rectangle) bool {
	s := &win.consent
	s.shown = 0
	if t == nil {
		return false
	}
	c := s.pending[t.ID]
	if c == nil {
		return false
	}
	s.shown = t.ID
	key := consentDrawKey{c, termRect, gtx.Metric, win.ui.th, gtx.Constraints.Max.Y, win.find.open}
	if key != s.cache {
		s.drawOps.Reset()
		cached := gtx
		cached.Ops = &s.drawOps
		rec := op.Record(cached.Ops)
		win.buildConsentBanner(cached, c, termRect)
		s.call = rec.Stop()
		s.cache = key
	}
	s.call.Add(gtx.Ops)
	return true
}
func (win *window) buildConsentBanner(gtx layout.Context, c *workerConsent, termRect image.Rectangle) {
	s := &win.consent
	chrome, ops := win.ui, gtx.Ops
	s.hits = s.hits[:0]
	margin, pad, gap := gtx.Dp(8), gtx.Dp(14), gtx.Dp(8)
	r := image.Rect(termRect.Min.X+margin, termRect.Min.Y+margin, termRect.Max.X-margin, termRect.Min.Y+margin)
	if r.Dx() <= 2*pad {
		return
	}
	room := r.Dx() - 2*pad
	// Wrap the explanatory title at words so narrow windows keep the actor and
	// requested folder visible, while the first task line remains bounded.
	titleLines := consentTitleLines(c.title, room, gtx, chrome)
	type textLine struct {
		call op.CallOp
		size image.Point
	}
	var lines []textLine
	for _, str := range titleLines {
		call, size := chrome.fitLabel(gtx, str, room, chrome.bars.popFG)
		lines = append(lines, textLine{call, size})
	}
	task, ts := chrome.fitLabel(gtx, c.task, room, chrome.bars.popMuted)
	lines = append(lines, textLine{task, ts})
	question, qs := chrome.fitLabel(gtx, c.question, room, chrome.bars.popFG)
	lines = append(lines, textLine{question, qs})
	allow, as := chrome.softButton(gtx, c.allow, chrome.bars.primary)
	deny, ds := chrome.softButton(gtx, "Deny", chrome.bars.soft)
	between := gtx.Dp(4)
	text := 0
	for _, l := range lines {
		text += l.size.Y
	}
	// A short window keeps room for a find bar under the banner: a long
	// title then packs tighter.
	floor := gtx.Constraints.Max.Y - gtx.Dp(statusDp)
	end := func() int { return r.Min.Y + 2*pad + text + len(lines)*between + gap + max(as.Y, ds.Y) }
	if end()+gtx.Dp(30) > floor {
		pad, between, gap = gtx.Dp(8), gtx.Dp(2), gtx.Dp(4)
	}
	// The buttons never leave the window: a title still too long loses lines,
	// down to one, the last kept one cut with "…".
	if win.find.open {
		floor -= gtx.Dp(30)
	}
	kept := len(titleLines)
	for kept > 1 && end() > floor {
		kept--
		text -= lines[kept].size.Y
		lines = slices.Delete(lines, kept, kept+1)
	}
	if kept < len(titleLines) {
		call, size := chrome.fitLabel(gtx, strings.Join(titleLines[kept-1:], " "), room, chrome.bars.popFG)
		text += size.Y - lines[kept-1].size.Y
		lines[kept-1] = textLine{call, size}
	}
	y := r.Min.Y + pad + text + len(lines)*between + gap
	r.Max.Y = y + max(as.Y, ds.Y) + pad
	// The margin around the banner is narrower than a line of text: left clear,
	// it shows slices of the terminal's first lines.
	paint.FillShape(ops, win.pal.BG, clip.Rect(image.Rectangle{Min: termRect.Min, Max: image.Pt(termRect.Max.X, min(r.Max.Y, termRect.Max.Y))}).Op())
	chrome.floatSurface(gtx, r, gtx.Dp(floatRadiusDp))
	textClip := clip.Rect(r.Inset(pad)).Push(ops)
	ty := r.Min.Y + pad
	for _, l := range lines {
		place(ops, l.call, image.Pt(r.Min.X+pad, ty))
		ty += l.size.Y + between
	}
	textClip.Pop()
	s.hits = append(s.hits, bannerHit{r, bannerBody})
	x := r.Min.X + pad
	for i, b := range []textLine{{allow, as}, {deny, ds}} {
		br := image.Rect(x, y, x+b.size.X, y+b.size.Y)
		place(ops, b.call, br.Min)
		kind := bannerRun
		if i == 1 {
			kind = bannerShell
		}
		s.hits = append(s.hits, bannerHit{br, kind})
		x = br.Max.X + gap
	}
	area := clip.Rect(r).Push(ops)
	event.Op(ops, &s.tag)
	area.Pop()
}

func consentTitleLines(text string, room int, gtx layout.Context, c *chrome) []string {
	// Titles are bounded on admission. At most six lines, even for long folder
	// names; fitLabel elides the remainder with the existing chrome convention.
	var lines []string
	for text != "" && len(lines) < 5 {
		_, sz := c.label(gtx, text, 12, c.th.ToastTitle)
		if sz.X <= room {
			break
		}
		cut := 0
		for i, ch := range text {
			if ch != ' ' {
				continue
			}
			_, sz := c.label(gtx, text[:i], 12, c.th.ToastTitle)
			if sz.X > room {
				break
			}
			cut = i
		}
		if cut == 0 {
			break
		}
		lines = append(lines, text[:cut])
		text = text[cut+1:]
	}
	if text != "" {
		lines = append(lines, text)
	}
	return lines
}
func (win *window) consentEvents(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &win.consent.tag, Kinds: pointer.Press})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok || !e.Buttons.Contain(pointer.ButtonPrimary) || win.bench.IgnoreInput() {
			continue
		}
		// Hidden overlays must not apply hits retained from a previous frame.
		t := win.mgr.Active()
		if t == nil || t.ID != win.consent.shown || win.set.shown || win.board.open || win.docs.shown != 0 {
			continue
		}
		for i := len(win.consent.hits) - 1; i >= 0; i-- {
			h := win.consent.hits[i]
			if !e.Position.Round().In(h.rect) {
				continue
			}
			if h.kind != bannerBody {
				win.answerWorkerConsent(t.ID, h.kind == bannerRun)
				win.wantFocus = true
				win.invalidate()
			}
			break
		}
	}
}

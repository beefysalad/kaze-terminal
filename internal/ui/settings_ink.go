package ui

import (
	"image/color"

	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// setInk is the Settings sheet's colours, derived from the theme's surfaces
// (docs/design/soft-redesign-mockup.html). Every text colour is nudged to 4.5:1
// on each fill it is drawn on, and every fill is an opaque shade: Gio blends
// alpha in linear light, far brighter than the mockup.
type setInk struct {
	col pageColors

	track, sel            color.NRGBA // segmented controls, steppers, fields: the trough and its selected cell
	segOff, segOn         color.NRGBA // their text
	placeholder, fieldInk color.NRGBA // a field's text on the trough
	toggleOff             color.NRGBA // a switch that is off
	err                   color.NRGBA // error lines on the sheet, a card or a popover
	muted                 color.NRGBA // quiet text on every surface
	code                  color.NRGBA // commands on the trough or a card

	plain, primary, danger, dead, deadPrimary, solid pillInk // buttons
	onPop, strip                                     pillInk // a plain button on a popover, the update question
	ok, warn, run, off, bad                          pillInk // status pills
}

func settingsInkFor(th theme.Chrome, s surfaces) setInk {
	pop := th.ToastBG
	on := func(fg color.NRGBA, bgs ...color.NRGBA) color.NRGBA { return readableOn(fg, bgs...) }
	all := func(fg color.NRGBA) color.NRGBA { return on(fg, s.Shell, s.Sheet, s.Hover, pop, s.Lift, s.Side) }
	faint := float32(0.08)
	if isLight(s.Sheet) {
		faint = 0.12
	}
	col := pageColors{
		bg: s.Sheet, nav: s.Shell, card: s.Hover, raised: s.Lift,
		line: mix(s.Hover, th.ToastFG, faint), line2: mix(s.Hover, th.ToastFG, 0.18),
		title: all(th.ActiveFG), fg: all(th.ToastFG), muted: all(th.Muted), dim: all(th.StatusFG),
		accent: th.Accent, err: all(th.UsageHigh), needs: all(th.Needs), done: all(th.Done),
	}
	k := setInk{
		col: col, track: s.Shell, sel: s.Side,
		segOff: col.muted, segOn: col.title, placeholder: col.muted, fieldInk: col.title,
		toggleOff: mix(s.Sheet, th.ActiveFG, 0.22),
		err:       col.err, muted: col.muted,
		code: on(th.Accent, s.Shell, s.Hover),
	}
	// button is text nudged onto its own fill.
	button := func(fill, text color.NRGBA) pillInk { return pillInk{fill, on(text, fill)} }
	k.plain = button(s.Lift, th.ActiveFG)
	k.onPop = button(mix(pop, th.ToastFG, 0.10), th.ActiveFG)
	k.primary = pillInk{th.Accent, onFill(th.Accent)}
	k.danger = button(mix(s.Hover, th.UsageHigh, 0.18), th.UsageHigh)
	k.dead = button(s.Code, th.Muted)
	k.deadPrimary = button(mix(s.Sheet, th.Accent, 0.28), th.Muted)
	k.solid = button(col.title, s.Sheet)
	k.strip = button(mix(s.Hover, th.Needs, 0.12), th.ActiveFG)
	tone := func(mark, text color.NRGBA) pillInk { return button(mix(pop, mark, 0.16), text) }
	k.ok, k.warn = tone(th.Done, th.Done), tone(th.Needs, th.Needs)
	k.run, k.bad = tone(th.Accent, th.ToastGo), tone(th.UsageHigh, th.UsageHigh)
	k.off = button(mix(s.Hover, th.ToastFG, 0.10), th.Muted)
	return k
}

// inkCache is the sheet's colours and the theme they were worked out for.
type inkCache struct {
	ink  setInk
	th   theme.Chrome
	surf surfaces
	ok   bool
}

// inkFor is the sheet's colours for c's theme, worked out once per theme.
func (st *settingsState) inkFor(c *chrome) *setInk {
	if k := &st.inks; !k.ok || k.th != c.th || k.surf != c.surf {
		*k = inkCache{ink: settingsInkFor(c.th, c.surf), th: c.th, surf: c.surf, ok: true}
	}
	return &st.inks.ink
}

// k is the page's colours; a page made without them works them out itself.
func (p *page) k() *setInk {
	if p.ink == nil {
		p.ink = p.st.inkFor(p.c)
	}
	return p.ink
}

package ui

import (
	"image/color"

	"github.com/beefysalad/kaze-terminal/internal/render"
	"github.com/beefysalad/kaze-terminal/internal/theme"
)

// barInks are the colours of the title bar, the status bar and their
// popovers, worked out once per theme. Every text colour is nudged to 4.5:1
// on what it is drawn on.
type barInks struct {
	// On the shell, hovered or not. muted is labels and icons, title the
	// app's name and the crumb's title, value the plain readouts.
	muted, title, value, folder, branch, done, high, needs, goInk color.NRGBA
	iconHover, iconPress                                          color.NRGBA // fills behind a title bar icon
	run, wait, ok                                                 pillInk     // accent, needs and done pills
	field                                                         color.NRGBA // the search field's placeholder
	badge, badgeNeeds                                             color.NRGBA // the agents count on its accent or amber
	// On a Pop surface (ToastBG).
	popFG, popMuted, popNeeds, popHigh color.NRGBA
	raised, capText                    color.NRGBA // key caps and buttons on Pop, and their text
	line, capLine                      color.NRGBA // the faint outline round popovers, the firmer one round caps
	primary, soft                      pillInk     // buttons on Pop: the main action and the others
}

// onFill is the ink for text on a solid accent or state fill: a near-white or
// near-black, whichever reads better. Anything tinted looks disabled there. A
// fill too middling for either gets the pure one, which always reaches 4.5:1.
func onFill(fill color.NRGBA) color.NRGBA {
	best := func(a, b color.NRGBA) color.NRGBA {
		if contrastRatio(a, fill) >= contrastRatio(b, fill) {
			return a
		}
		return b
	}
	ink := best(color.NRGBA{0xfc, 0xfc, 0xfd, 0xff}, color.NRGBA{0x0b, 0x0d, 0x12, 0xff})
	if contrastRatio(ink, fill) < 4.5 {
		ink = best(color.NRGBA{0xff, 0xff, 0xff, 0xff}, color.NRGBA{A: 0xff})
	}
	return ink
}

// pillInk is a tinted pill: its fill and the text on it.
type pillInk struct{ fill, text color.NRGBA }

func barInksFor(th theme.Chrome, s surfaces) barInks {
	read := render.Readable
	// The same ink is used hovered or not, so it must read on both.
	bar := func(fg color.NRGBA) color.NRGBA { return read(read(fg, s.Shell), s.Hover) }
	pop := th.ToastBG
	tone := func(col, text color.NRGBA) pillInk {
		fill := mix(pop, col, 0.16)
		return pillInk{fill, read(text, fill)}
	}
	raised := mix(pop, th.ToastFG, 0.08)
	// Opaque: Gio blends alpha in linear light, far brighter than the mockup.
	faint := float32(0.08)
	if isLight(pop) {
		faint = 0.12
	}
	return barInks{
		muted: bar(th.Muted), title: bar(th.ActiveFG), value: bar(th.Folder), folder: bar(th.Folder),
		branch: bar(th.Branch), done: bar(th.Done), high: bar(th.UsageHigh), needs: bar(th.Needs), goInk: bar(th.ToastGo),
		iconHover: mix(s.Shell, th.ActiveFG, 0.10), iconPress: mix(s.Shell, th.ActiveFG, 0.16),
		run: tone(th.Accent, th.ToastGo), wait: tone(th.Needs, th.Needs), ok: tone(th.Done, th.Done),
		field: read(read(th.Muted, s.Sheet), s.Hover),
		badge: onFill(th.Accent), badgeNeeds: onFill(th.Needs),
		popFG: read(th.ToastFG, pop), popMuted: read(mix(th.Muted, th.ToastFG, 0.2), pop),
		popNeeds: read(th.Needs, pop), popHigh: read(th.UsageHigh, pop),
		raised: raised, capText: read(th.ToastFG, raised), line: mix(pop, th.ToastFG, faint), capLine: mix(pop, th.ToastFG, 0.18),
		primary: pillInk{th.Accent, onFill(th.Accent)}, soft: pillInk{raised, read(th.ToastFG, raised)},
	}
}

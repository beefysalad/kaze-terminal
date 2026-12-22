package ui

import (
	"image/color"

	"github.com/beefysalad/kaze-terminal/internal/render"
)

// boardInk is the agents board's colours, all from the theme: the sheet,
// filled cards and rows on it, and text palettes nudged to 4.5:1 on each fill
// they are drawn on.
type boardInk struct {
	bg, card, field       color.NRGBA // the sheet, a card on it, the search field
	raised, rowHover      color.NRGBA // the selected row and buttons; a hovered row
	line                  color.NRGBA // the faint outline round the search field and chips
	needsBG, needsRaised  color.NRGBA // the Needs you card and its selected row
	needsHover            color.NRGBA
	meterDone, priBG      color.NRGBA
	priFG                 color.NRGBA
	page, onCard, onNeeds dockPalette
}

func (c *chrome) boardInk() boardInk {
	th, sf := c.th, c.surf
	k := boardInk{
		bg:        sf.Sheet,
		card:      sf.Hover,
		field:     sf.Hover,
		raised:    sf.Lift,
		rowHover:  mix(sf.Hover, sf.Lift, 0.5),
		line:      mix(sf.Lift, th.ActiveFG, 0.05),
		meterDone: mix(sf.Lift, th.Muted, 0.3),
		priBG:     th.Accent,
		priFG:     render.Readable(th.ActiveFG, th.Accent),
	}
	k.needsBG = mix(k.card, th.Needs, 0.08)
	k.needsRaised = mix(k.needsBG, th.Needs, 0.10)
	k.needsHover = mix(k.needsBG, th.Needs, 0.05)
	k.page = c.boardColors(k.bg, k.raised, k.field)
	k.onCard = c.boardColors(k.card, k.raised, k.rowHover)
	k.onNeeds = c.boardColors(k.needsBG, k.needsRaised, k.needsHover)
	return k
}

// boardColors is dockColors readable on every one of bgs: the surface a text sits
// on plus the hover, selection or field fills it can sit on too. Each nudge only
// moves away from the surfaces, so a second pass settles the earlier ones.
func (c *chrome) boardColors(bgs ...color.NRGBA) dockPalette {
	r := func(fg color.NRGBA) color.NRGBA {
		for range 2 {
			for _, bg := range bgs {
				fg = render.Readable(fg, bg)
			}
		}
		return fg
	}
	th := c.th
	return dockPalette{text: r(th.ActiveFG), muted: r(th.Muted), accent: r(th.Accent), needs: r(th.Needs), done: r(th.Done), kind: r(c.memberColor("magenta"))}
}

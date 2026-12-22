package ui

import "image/color"

// fillInks are the text colours of the tab strip, the dock and segmented
// controls on each fill they sit on, worked out once per theme.
type fillInks struct {
	sheet, lift, hover, track, sel dockPalette
	wait                           dockPalette // the waiting box, filled waitBG
	waitBG                         color.NRGBA
}

// fillInksFor works them out for the theme c holds.
func fillInksFor(c *chrome) fillInks {
	s := c.surf
	waitBG := mix(s.Sheet, c.th.Needs, 0.12) // opaque: Gio blends alpha far brighter
	return fillInks{sheet: c.dockColors(s.Sheet), lift: c.dockColors(s.Lift), hover: c.dockColors(s.Hover),
		track: c.dockColors(s.Shell), sel: c.dockColors(s.Side), wait: c.dockColors(waitBG), waitBG: waitBG}
}

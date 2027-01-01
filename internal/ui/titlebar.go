package ui

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/io/system"
)

// CustomTitleBar reports whether kaze draws its own title bar here; main then
// opens the window undecorated.
const CustomTitleBar = customTitleBar

type captionButton int

const (
	capNone captionButton = iota
	capMinimize
	capMaximize // shows "restore" when maximized
	capClose
	capGear   // opens settings; sits left of minimize, outside Buttons
	capToggle // shows or hides the sidebar; at the bar's left end
	capSearch // opens the palette; left of the agents button
	capAgents // opens or closes the agents board; left of the gear
)

// captionState tracks hover/press for the caption buttons across pointer events.
type captionState struct{ hover, pressed captionButton }

// pointer feeds one pointer event and returns the button to fire now. A click
// fires on release inside the button that was pressed.
func (s *captionState) pointer(kind pointer.Kind, p image.Point, b titleLayout) captionButton {
	switch kind {
	case pointer.Press:
		s.hover = b.at(p)
		s.pressed = s.hover
	case pointer.Release:
		fired := capNone
		if s.pressed != capNone && b.at(p) == s.pressed {
			fired = s.pressed
		}
		s.pressed = capNone
		s.hover = b.at(p)
		return fired
	case pointer.Move, pointer.Enter, pointer.Drag:
		s.hover = b.at(p)
	case pointer.Leave:
		s.hover = capNone
	case pointer.Cancel:
		s.hover, s.pressed = capNone, capNone
	}
	return capNone
}

// actionFor maps a fired button to the window action, given the real maximized state.
// It returns 0 (no action) for capNone, capGear, capToggle and capSearch, which the window handles itself.
func actionFor(c captionButton, maximized bool) system.Action {
	switch c {
	case capMinimize:
		return system.ActionMinimize
	case capMaximize:
		if maximized {
			return system.ActionUnmaximize
		}
		return system.ActionMaximize
	case capClose:
		return system.ActionClose
	}
	return 0
}

// titleDims are the shared title bar's fixed sizes, in px.
type titleDims struct {
	BarH, Btn, BtnH, CapW int // bar height, icon button width and height, caption button width
	Pad, LeadPad, Gap     int // outer padding, padding inside the lead strip, gap between parts
	SearchMin, SearchMax  int
	SearchH, KeyPad       int // search field height; padding around the key cap text
	LightsGap             int // between the traffic lights and the mark
}

// crumbParts are the session crumb's texts. State is "", "running", "needs" or "done".
type crumbParts struct{ Repo, Title, Cmd, State string }

// titleIn is what the shared title bar is laid out from (spec 5.1).
type titleIn struct {
	Size     image.Point // the bar, px
	Mac      bool
	LightsW  int  // px the native traffic lights take from the left; 0 off Mac or in full screen
	SideW    int  // the sidebar's width; 0 while hidden
	Right    bool // the sidebar sits on the right: its strip and buttons move there
	SideFull bool // the sidebar is full: its header holds the search and new-session buttons, so the bar has neither
	Crumb    crumbParts
	Key      string // the palette key cap text
	ProfileW int
	WordW    int // the width of the name "Kaze"; 0 leaves it out
	Dims     titleDims
	Measure  func(s string, mono bool) int
}

// titleLayout is where the shared title bar's parts go, in px.
type titleLayout struct {
	Lead           image.Rectangle // the strip over the sidebar
	Toggle         image.Rectangle
	Profile        image.Rectangle
	Word           image.Rectangle // the app's name; empty when it gives way
	Crumb          image.Rectangle
	CrumbShow      crumbParts // the parts that fit (spec 5.3); Title may still need shortening to Crumb
	Search         image.Rectangle
	SearchIconOnly bool // the compact search: an icon, and the key cap when SearchKey
	SearchKey      bool
	Agents         image.Rectangle
	Gear           image.Rectangle
	Buttons        [3]image.Rectangle // Windows only: minimize, maximize, close
	Drag           []image.Rectangle  // empty bar space, the crumb included
}

// statePill is the crumb's state word.
func statePill(state string) string {
	switch state {
	case "running":
		return "running"
	case "needs":
		return "needs you"
	case "done":
		return "done"
	}
	return ""
}

// crumbWidth is the width the crumb needs to show c in full.
func crumbWidth(c crumbParts, d titleDims, m func(string, bool) int) int {
	w := 0
	add := func(px int) {
		if w > 0 {
			w += d.Gap
		}
		w += px
	}
	if c.State != "" {
		add(12) // the state mark
	}
	if c.Repo != "" {
		add(m(c.Repo, false) + d.Gap + m("/", false))
	}
	if c.Title != "" {
		add(m(c.Title, false))
	}
	if c.Cmd != "" {
		add(m(c.Cmd, true))
	}
	if p := statePill(c.State); p != "" {
		add(m(p, false) + 2*d.KeyPad + 4) // a pill pads a little more than a key cap
	}
	return w
}

// layoutTitle lays out the shared title bar (spec 5.1 and 5.3). Buttons are
// placed first and never dropped; the search field, then the crumb, give way.
func layoutTitle(in titleIn) titleLayout {
	var l titleLayout
	d, h := in.Dims, in.Size.Y
	btn := func(x int) image.Rectangle {
		y := (h - d.BtnH) / 2
		return image.Rect(x, y, x+d.Btn, y+d.BtnH)
	}

	// Right: the window buttons, then gear and agents, right to left.
	r := in.Size.X
	if !in.Mac {
		for i := range l.Buttons {
			bx := in.Size.X - (3-i)*d.CapW
			l.Buttons[i] = image.Rect(bx, 0, bx+d.CapW, h)
		}
		r = l.Buttons[0].Min.X
	}
	r -= d.LeadPad
	if in.Right { // the toggle follows the sidebar to the right end
		l.Toggle = btn(r - d.Btn)
		r = l.Toggle.Min.X - 2
	}
	l.Gear = btn(r - d.Btn)
	l.Agents = btn(l.Gear.Min.X - 2 - d.Btn)
	hi := l.Agents.Min.X - d.Gap - 2
	if in.Right {
		// The lead strip over the right sidebar holds the buttons; it is never
		// narrower than they need (a rail is narrower than the caption buttons).
		// In full mode it is the sidebar's width, so the two edges line up.
		need := in.Size.X - l.Agents.Min.X + d.LeadPad
		lw := max(in.SideW, need)
		l.Lead = image.Rect(in.Size.X-lw, 0, in.Size.X, h)
		hi = l.Lead.Min.X - d.Pad
	}

	// Left: the lights (macOS), the name, the toggle, and the lead strip.
	x := d.Pad
	if in.Mac && in.LightsW > 0 {
		x = in.LightsW + max(d.LightsGap, d.Gap)
	}
	start := x
	if in.WordW > 0 {
		// The name fits in the sidebar column, or leaves the crumb and search
		// their room when the sidebar is hidden; otherwise it gives way first.
		tx := start + in.WordW + d.Gap*3/2
		need := tx + d.Btn + d.LeadPad
		if in.ProfileW > 0 {
			need += d.Gap + in.ProfileW
		}
		var fits bool
		if in.SideW > 0 && !in.Right {
			fits = need <= in.SideW
		} else {
			fits = hi-(need+d.Pad) >= 2*d.SearchMin
		}
		if fits {
			l.Word = image.Rect(start, 0, start+in.WordW, h)
			x = tx
		}
	}
	var lo int // where the middle starts
	switch {
	case in.Right: // nothing else on the left: the middle starts there, or after the name
		lo = start
		if !l.Word.Empty() {
			lo = l.Word.Max.X + d.Pad
		}
	default:
		l.Toggle = btn(x)
		l.Lead = image.Rect(0, 0, max(in.SideW, l.Toggle.Max.X+d.LeadPad), h)
	}
	if !in.Right { // at the sheet's left edge, or just past the buttons
		lo = max(l.Toggle.Max.X+d.Gap+2, in.SideW)
	}

	if in.ProfileW > 0 {
		left := start
		if !l.Toggle.Empty() && !in.Right {
			left = l.Toggle.Max.X + d.Gap
		} else if !l.Word.Empty() {
			left = l.Word.Max.X + d.Gap
		}
		width := min(in.ProfileW, max(d.Btn, l.Agents.Min.X-left-2*d.Gap-d.Btn))
		l.Profile = image.Rect(left, (h-d.BtnH)/2, left+width, (h+d.BtnH)/2)
		lo = max(lo, l.Profile.Max.X+d.Gap)
		if !in.Right {
			l.Lead.Max.X = max(l.Lead.Max.X, lo)
		}
	}
	// The middle: the crumb and the search field share what is left.
	avail := max(hi-lo, 0)
	keyW := 0 // no key cap when the palette has no shortcut
	if in.Key != "" {
		keyW = in.Measure(in.Key, true) + 2*d.KeyPad
	}
	iconKey := d.Btn + keyW
	c := in.Crumb
	sw := 0
	switch cw := crumbWidth(c, d, in.Measure); {
	case in.SideFull: // the sidebar header has the search: the crumb keeps the whole middle
		for _, drop := range []func(*crumbParts){func(p *crumbParts) { p.Cmd = "" }, func(p *crumbParts) { p.Repo = "" }} {
			if crumbWidth(c, d, in.Measure) <= avail {
				break
			}
			drop(&c)
		}
	case avail-cw-d.Gap >= d.SearchMin:
		sw = min(avail-cw-d.Gap, d.SearchMax)
	default:
		l.SearchIconOnly, l.SearchKey, sw = true, in.Key != "", iconKey
		if avail-sw-d.Gap < 0 {
			l.SearchKey, sw = false, d.Btn // even the key cap has no room
		}
		for _, drop := range []func(*crumbParts){func(p *crumbParts) { p.Cmd = "" }, func(p *crumbParts) { p.Repo = "" }} {
			if crumbWidth(c, d, in.Measure) <= avail-sw-d.Gap {
				break
			}
			drop(&c)
		}
	}
	l.CrumbShow = c
	room := max(avail-sw-d.Gap, 0)
	if in.SideFull {
		room = avail
	}
	cw := min(crumbWidth(c, d, in.Measure), room)
	l.Crumb = image.Rect(lo, 0, lo+cw, h)
	// The search field sits against the right buttons.
	sx := max(hi-sw, lo)
	sy := (h - d.SearchH) / 2
	if in.SideFull { // no search field in the bar; the palette key still works
		l.SearchIconOnly, l.SearchKey = false, false
	} else if sx+sw <= l.Agents.Min.X { // never over the right buttons; the palette key still works
		l.Search = image.Rect(sx, sy, sx+sw, sy+d.SearchH)
	} else {
		l.SearchIconOnly, l.SearchKey = true, false
	}

	// Drag: every full-height gap between the controls, minus the traffic lights.
	cols := []image.Rectangle{l.Profile, l.Toggle, l.Search, l.Agents, l.Gear, l.Buttons[0], l.Buttons[1], l.Buttons[2]}
	from := 0
	if in.Mac {
		from = in.LightsW
	}
	for gx := from; gx < in.Size.X; {
		next, end := in.Size.X, in.Size.X
		for _, b := range cols {
			if !b.Empty() && b.Max.X > gx && b.Min.X < next {
				next, end = max(b.Min.X, gx), b.Max.X
			}
		}
		if next > gx {
			l.Drag = append(l.Drag, image.Rect(gx, 0, next, h))
		}
		if next == in.Size.X {
			break
		}
		gx = end
	}
	return l
}

// at is the title bar button under p, capNone for drag space.
func (l titleLayout) at(p image.Point) captionButton {
	for _, b := range []struct {
		c captionButton
		r image.Rectangle
	}{
		{capToggle, l.Toggle}, {capSearch, l.Search},
		{capAgents, l.Agents}, {capGear, l.Gear},
		{capMinimize, l.Buttons[0]}, {capMaximize, l.Buttons[1]}, {capClose, l.Buttons[2]},
	} {
		if p.In(b.r) {
			return b.c
		}
	}
	return capNone
}

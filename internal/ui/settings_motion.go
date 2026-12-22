package ui

import "image"

// animKey names one control's glide, so it follows the control and not its place.
type animKey struct {
	id  string
	arg int
}

// glideFill is where to paint control k's knob or selected cell this frame, on
// its way to to inside track. It goes through the window's gate, and snaps
// across anything that lays the page out anew: another section, a scroll, typing
// in a filter or a different room for the controls (the gate itself watches the
// theme, DPI and window size, and a frame without the control).
func (p *page) glideFill(k ctrl, track, to image.Rectangle, choice int) image.Rectangle {
	s := p.st
	if p.win == nil {
		return to // a page laid out on its own has no clock
	}
	id := animKey{k.id, k.arg}
	g := s.fills[id]
	if g == nil {
		if s.fills == nil {
			s.fills = map[animKey]*glider{}
		}
		g = new(glider)
		s.fills[id] = g
	}
	var sig sigHash
	sig.add(s.section, s.scroll, p.room, len(k.options))
	sig.str(s.cmdFilter)
	sig.str(p.win.wsp.query)
	sig.rect(track)
	return p.win.motion.glide(g, to, uint64(choice), sig)
}

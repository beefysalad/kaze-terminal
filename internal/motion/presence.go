package motion

import "time"

// Presence fades a surface in and out. The zero value is hidden, so the first
// showing fades.
type Presence struct{ f number }

// Set shows or hides the surface, fading over in or out from the alpha it has
// at now. A duration of zero or less changes it at once.
func (p *Presence) Set(shown bool, now time.Time, in, out time.Duration) {
	if !p.f.set {
		p.f.Snap(0)
	}
	if shown {
		p.f.Set(1, now, in)
	} else {
		p.f.Set(0, now, out)
	}
}

// Snap shows or hides the surface at once.
func (p *Presence) Snap(shown bool) {
	if shown {
		p.f.Snap(1)
	} else {
		p.f.Snap(0)
	}
}

// Value is the alpha at now, 0 to 1, and whether another frame is needed. Draw
// the surface while the alpha is above zero or it is still running.
func (p *Presence) Value(now time.Time) (float32, bool) { return p.f.Value(now) }

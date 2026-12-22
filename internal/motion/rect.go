package motion

import (
	"image"
	"math"
	"time"
)

// Rect glides a rectangle towards its target. The zero value has no target yet.
type Rect struct {
	from, to image.Rectangle
	set      bool
	run      run
}

// Set aims at to, gliding over d from wherever the rectangle is at now. The first
// target and any d of zero or less snap; the current target again changes nothing.
func (r *Rect) Set(to image.Rectangle, now time.Time, d time.Duration) {
	if !r.set || d <= 0 {
		r.Snap(to)
		return
	}
	if to == r.to {
		return
	}
	cur, _ := r.Value(now)
	r.from, r.to = cur, to
	r.run = run{}
	if cur != to {
		r.run.start(now, d)
	}
}

// Snap puts the rectangle on to at once.
func (r *Rect) Snap(to image.Rectangle) {
	*r = Rect{from: to, to: to, set: true}
}

// Value is the rectangle at now, and whether another frame is needed.
func (r *Rect) Value(now time.Time) (image.Rectangle, bool) {
	p, running := r.run.at(now)
	if !running {
		return r.to, false
	}
	mix := func(a, b int) int { return int(math.Round(float64(a) + float64(b-a)*float64(p))) }
	return image.Rectangle{
		Min: image.Point{X: mix(r.from.Min.X, r.to.Min.X), Y: mix(r.from.Min.Y, r.to.Min.Y)},
		Max: image.Point{X: mix(r.from.Max.X, r.to.Max.X), Y: mix(r.from.Max.Y, r.to.Max.Y)},
	}, true
}

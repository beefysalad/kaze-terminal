package motion

import (
	"math"
	"time"
)

// run is how far one transition has got. Time only counts forwards, so a clock
// that goes backwards holds it rather than rewinding it.
type run struct {
	last          time.Time
	elapsed, span time.Duration
	moving        bool
}

func (r *run) start(now time.Time, d time.Duration) {
	*r = run{last: now, span: d, moving: true}
}

// at advances to now and returns the eased progress and whether it still moves.
func (r *run) at(now time.Time) (float32, bool) {
	if !r.moving {
		return 1, false
	}
	if step := now.Sub(r.last); step > 0 {
		if step >= r.span-r.elapsed {
			r.moving = false
			return 1, false
		}
		r.elapsed += step
	}
	r.last = now
	return Ease(float32(float64(r.elapsed) / float64(r.span))), true
}

// Float glides a number towards its target. The zero value has no target yet.
type Float struct {
	from, to float32
	set      bool
	run      run
}

// Set aims at v, gliding over d from wherever the value is at now. The first
// target and any d of zero or less snap; the current target again changes
// nothing; NaN and infinities are ignored.
func (f *Float) Set(v float32, now time.Time, d time.Duration) {
	if !finite(v) {
		return
	}
	if !f.set || d <= 0 {
		f.Snap(v)
		return
	}
	if v == f.to {
		return
	}
	cur, _ := f.Value(now)
	f.from, f.to = cur, v
	f.run = run{}
	if cur != v {
		f.run.start(now, d)
	}
}

// Snap puts the value on v at once.
func (f *Float) Snap(v float32) {
	if finite(v) {
		*f = Float{from: v, to: v, set: true}
	}
}

// Value is the number at now, and whether another frame is needed.
func (f *Float) Value(now time.Time) (float32, bool) {
	p, running := f.run.at(now)
	if !running {
		return f.to, false
	}
	// float64: the difference of two float32s can overflow float32.
	return float32(float64(f.from) + (float64(f.to)-float64(f.from))*float64(p)), true
}

func finite(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

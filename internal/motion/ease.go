// Package motion holds the few transitions the chrome uses: glides and fades.
// It reads no clock and starts nothing: the caller passes the frame's time and
// asks for another frame only while a transition reports that it is running.
// A duration of zero (motion off) makes every change immediate.
package motion

import "time"

// The soft redesign's durations.
const (
	Glide   = 240 * time.Millisecond // selection fills, knobs, segmented cells
	FadeIn  = 180 * time.Millisecond // a surface appearing
	FadeOut = 110 * time.Millisecond // a surface leaving
	Slide   = 200 * time.Millisecond // content sliding
)

// Ease is CSS cubic-bezier(.22,1,.36,1), clamped to 0..1.
func Ease(p float32) float32 {
	if !(p > 0) { // also NaN
		return 0
	}
	if p >= 1 {
		return 1
	}
	// x(t) rises with t, so bisect for the t where x(t) is p.
	const x1, x2 = .22, .36
	lo, hi := 0.0, 1.0
	for range 30 {
		t := (lo + hi) / 2
		if u := 1 - t; 3*u*u*t*x1+3*u*t*t*x2+t*t*t < float64(p) {
			lo = t
		} else {
			hi = t
		}
	}
	u := 1 - (lo+hi)/2
	return float32(1 - u*u*u) // y(t) with both y control points at 1
}

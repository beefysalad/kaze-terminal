package motion

import (
	"image"
	"math"
	"testing"
	"time"
)

func wantRect(t *testing.T, r *Rect, at time.Duration, v image.Rectangle, running bool) {
	t.Helper()
	if got, run := r.Value(t0.Add(at)); got != v || run != running {
		t.Fatalf("at %v: %v running %v, want %v %v", at, got, run, v, running)
	}
}

func between(a, b image.Rectangle, p float32) image.Rectangle {
	m := func(a, b int) int { return int(math.Round(float64(a) + float64(b-a)*float64(p))) }
	return image.Rectangle{
		Min: image.Pt(m(a.Min.X, b.Min.X), m(a.Min.Y, b.Min.Y)),
		Max: image.Pt(m(a.Max.X, b.Max.X), m(a.Max.Y, b.Max.Y)),
	}
}

func TestRectGlidesAndRetargets(t *testing.T) {
	a, b := image.Rect(10, 0, 110, 30), image.Rect(200, 40, 260, 70)
	var r Rect
	wantRect(t, &r, 0, image.Rectangle{}, false)
	r.Set(a, t0, Glide)
	wantRect(t, &r, 0, a, false)
	r.Set(b, t0, Glide)
	wantRect(t, &r, 0, a, true)
	r.Set(b, t0.Add(30*ms), Glide) // same target: no restart
	mid := between(a, b, Ease(.25))
	wantRect(t, &r, 60*ms, mid, true)
	r.Set(a, t0.Add(60*ms), Glide)
	wantRect(t, &r, 60*ms, mid, true)
	wantRect(t, &r, 120*ms, between(mid, a, Ease(.25)), true)
	wantRect(t, &r, time.Second, a, false)
}

func TestRectSnapAndOff(t *testing.T) {
	a, b := image.Rect(0, 0, 10, 10), image.Rect(50, 0, 60, 10)
	var r Rect
	r.Snap(a)
	r.Set(b, t0, Glide)
	wantRect(t, &r, 0, a, true)
	r.Set(b, t0, 0)
	wantRect(t, &r, 0, b, false)
	r.Set(a, t0, 0)
	wantRect(t, &r, 0, a, false)
}

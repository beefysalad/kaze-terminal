package motion

import (
	"math"
	"testing"
	"time"
)

func TestDurations(t *testing.T) {
	ms := time.Millisecond
	if Glide != 240*ms || FadeIn != 180*ms || FadeOut != 110*ms || Slide != 200*ms {
		t.Fatal(Glide, FadeIn, FadeOut, Slide)
	}
}

// The reference is the curve's own parametric form: CSS cubic-bezier(.22,1,.36,1).
func TestEaseMatchesCSSBezier(t *testing.T) {
	bez := func(u, p1, p2 float64) float64 {
		return 3*(1-u)*(1-u)*u*p1 + 3*(1-u)*u*u*p2 + u*u*u
	}
	for i := 0; i <= 1000; i++ {
		u := float64(i) / 1000
		x, y := bez(u, .22, .36), bez(u, 1, 1)
		if got := float64(Ease(float32(x))); math.Abs(got-y) > 1e-4 {
			t.Fatalf("Ease(%v) = %v, want %v", x, got, y)
		}
	}
}

func TestEaseEndsAndMonotonic(t *testing.T) {
	if Ease(0) != 0 || Ease(1) != 1 || Ease(-3) != 0 || Ease(7) != 1 || Ease(float32(math.NaN())) != 0 {
		t.Fatal("ends", Ease(0), Ease(1), Ease(-3), Ease(7), Ease(float32(math.NaN())))
	}
	prev := float32(0)
	for i := 0; i <= 100000; i++ {
		v := Ease(float32(i) / 100000)
		if v < prev || v > 1 {
			t.Fatalf("at %d: %v after %v", i, v, prev)
		}
		prev = v
	}
}

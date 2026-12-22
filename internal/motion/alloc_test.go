package motion

import (
	"image"
	"testing"
	"time"
)

func TestNoAllocations(t *testing.T) {
	var (
		f number
		r Rect
		p Presence
		i int
	)
	if n := testing.AllocsPerRun(200, func() {
		i++
		now := t0.Add(time.Duration(i) * 7 * ms)
		f.Set(float32(i/10%2), now, Glide)
		f.Value(now)
		r.Set(image.Rect(i/10%2, 0, 10, 10), now, Glide)
		r.Value(now)
		p.Set(i/10%2 == 0, now, FadeIn, FadeOut)
		p.Value(now)
	}); n != 0 {
		t.Fatalf("%v allocations per frame", n)
	}
}

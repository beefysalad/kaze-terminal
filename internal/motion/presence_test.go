package motion

import (
	"math"
	"testing"
	"time"
)

func wantAlpha(t *testing.T, p *Presence, at time.Duration, v float32, running bool) {
	t.Helper()
	got, r := p.Value(t0.Add(at))
	if math.Abs(float64(got-v)) > 1e-4 || r != running {
		t.Fatalf("at %v: %v running %v, want %v %v", at, got, r, v, running)
	}
}

func TestPresenceFadesInAndOut(t *testing.T) {
	var p Presence
	wantAlpha(t, &p, 0, 0, false)
	p.Set(false, t0, FadeIn, FadeOut)
	wantAlpha(t, &p, 0, 0, false)
	// Unlike a bare number, the first showing fades: the zero value is hidden.
	var q Presence
	q.Set(true, t0, FadeIn, FadeOut)
	wantAlpha(t, &q, 0, 0, true)
	wantAlpha(t, &q, FadeIn/2, Ease(.5), true)
	wantAlpha(t, &q, FadeIn, 1, false)
	q.Set(false, t0.Add(time.Second), FadeIn, FadeOut)
	wantAlpha(t, &q, time.Second+FadeOut/2, 1-Ease(.5), true)
	wantAlpha(t, &q, time.Second+FadeOut, 0, false)
}

func TestPresenceReversesMidFadeAndSnaps(t *testing.T) {
	var p Presence
	p.Set(true, t0, FadeIn, FadeOut)
	half := Ease(.5)
	p.Set(false, t0.Add(FadeIn/2), FadeIn, FadeOut)
	wantAlpha(t, &p, FadeIn/2, half, true)
	wantAlpha(t, &p, FadeIn/2+FadeOut/2, half*(1-Ease(.5)), true)
	p.Snap(true)
	wantAlpha(t, &p, 0, 1, false)
	p.Snap(false)
	wantAlpha(t, &p, 0, 0, false)
	p.Set(true, t0, 0, 0) // motion off
	wantAlpha(t, &p, 0, 1, false)
	p.Set(false, t0, 0, 0)
	wantAlpha(t, &p, 0, 0, false)
}

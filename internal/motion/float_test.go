package motion

import (
	"math"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

const ms = time.Millisecond

func want(t *testing.T, f *number, at time.Duration, v float32, running bool) {
	t.Helper()
	got, r := f.Value(t0.Add(at))
	if math.Abs(float64(got-v)) > 1e-4 || r != running {
		t.Fatalf("at %v: %v running %v, want %v %v", at, got, r, v, running)
	}
}

func TestFloatFirstTargetSnaps(t *testing.T) {
	var f number
	want(t, &f, 0, 0, false)
	f.Set(40, t0, Glide)
	want(t, &f, 0, 40, false)
}

func TestFloatGlides(t *testing.T) {
	var f number
	f.Set(0, t0, Glide)
	f.Set(100, t0, Glide)
	want(t, &f, 0, 0, true)
	want(t, &f, 60*ms, 100*Ease(.25), true)
	// The same target again must not restart it.
	f.Set(100, t0.Add(60*ms), Glide)
	want(t, &f, 120*ms, 100*Ease(.5), true)
	want(t, &f, Glide, 100, false)
	if v, _ := f.Value(t0.Add(Glide)); v != 100 {
		t.Fatal("end not exact", v)
	}
}

func TestFloatRetargetsFromWhereItIs(t *testing.T) {
	var f number
	f.Set(0, t0, Glide)
	f.Set(100, t0, Glide)
	mid := 100 * Ease(.25)
	f.Set(0, t0.Add(60*ms), Glide)
	want(t, &f, 60*ms, mid, true)
	want(t, &f, 120*ms, mid*(1-Ease(.25)), true)
	want(t, &f, 300*ms, 0, false)
}

func TestFloatSnapAndOff(t *testing.T) {
	var f number
	f.Snap(5)
	want(t, &f, 0, 5, false)
	f.Set(10, t0, Glide) // a snapped value has been set, so this glides
	want(t, &f, 0, 5, true)
	f.Snap(7)
	want(t, &f, 0, 7, false)
	f.Set(20, t0, 0)
	want(t, &f, 0, 20, false)
	f.Set(30, t0, Glide)
	f.Set(30, t0.Add(ms), 0) // motion turned off mid flight
	want(t, &f, ms, 30, false)
	f.Set(40, t0, -time.Second)
	want(t, &f, 0, 40, false)
}

func TestFloatOddClocks(t *testing.T) {
	var f number
	f.Set(0, t0, Glide)
	f.Set(100, t0, Glide)
	for range 1000 { // standing still
		want(t, &f, 0, 0, true)
	}
	want(t, &f, 60*ms, 100*Ease(.25), true)
	want(t, &f, -time.Hour, 100*Ease(.25), true)      // backwards holds
	want(t, &f, -time.Hour+60*ms, 100*Ease(.5), true) // and carries on from there
	want(t, &f, 100*365*24*time.Hour, 100, false)
	want(t, &f, 0, 100, false) // finished stays finished

	var far number
	far.Snap(0)
	far.Set(1, t0, Glide)
	far.Value(t0.Add(ms))
	if v, r := far.Value(time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)); v != 1 || r {
		t.Fatal("far jump", v, r)
	}
}

func TestFloatIgnoresNonFiniteAndNeverOvershoots(t *testing.T) {
	var f number
	f.Set(float32(math.NaN()), t0, Glide)
	f.Set(-math.MaxFloat32, t0, Glide) // still the first real target: snaps
	want(t, &f, 0, -math.MaxFloat32, false)
	f.Set(math.MaxFloat32, t0, Glide)
	f.Set(float32(math.Inf(1)), t0, Glide)
	f.Snap(float32(math.NaN()))
	prev := float32(-math.MaxFloat32)
	for at := time.Duration(0); at <= Glide; at += ms {
		v, _ := f.Value(t0.Add(at))
		if !(v >= prev && v <= math.MaxFloat32) {
			t.Fatalf("at %v: %v after %v", at, v, prev)
		}
		prev = v
	}
}

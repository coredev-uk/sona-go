package kit

import (
	"testing"
	"time"
)

// The drift is linear, out and back, on whole device pixels, and asks for
// its next paint when the pictures have moved a device pixel.
func TestPlateDriftIsLinearOutAndBack(t *testing.T) {
	d := &PlateDrift{Period: 40 * time.Second, Y: -40}
	at := func(s float64, scale float32) (float32, time.Duration) {
		_, dy, next := d.at(d.Start.Add(time.Duration(s*float64(time.Second))), scale)
		return dy, next
	}
	for _, c := range []struct {
		s    float64
		want float32
	}{{0, 0}, {10, -10}, {20, -20}, {40, -40}, {60, -20}, {80, 0}, {90, -10}} {
		if got, _ := at(c.s, 1); got != c.want {
			t.Errorf("at %vs: %v, want %v", c.s, got, c.want)
		}
	}
	// 40 DIPs in 40 s at 2x: a device pixel every half second.
	if _, next := at(5, 2); next != 500*time.Millisecond {
		t.Errorf("next paint in %v at 2x", next)
	}
	if got, _ := at(10.3, 2); got*2 != float32(int(got*2)) {
		t.Errorf("%v is not on a device pixel at 2x", got)
	}
	if dx, dy, next := (&PlateDrift{Period: time.Minute}).at(time.Now(), 1); dx != 0 || dy != 0 || next < time.Minute {
		t.Errorf("no drift: %v %v, next %v", dx, dy, next)
	}
}

// A layer fades in from In and out from Out, and is whole or gone outside
// the fades.
func TestPlateFadeInAndOut(t *testing.T) {
	t0 := time.Unix(1000, 0)
	linear := func(k float32) float32 { return k }
	for _, c := range []struct {
		name    string
		now     time.Time
		in, out time.Time
		want    float32
		moving  bool
	}{
		{"whole", t0, time.Time{}, time.Time{}, 1, false},
		{"half in", t0.Add(backdropFade / 2), t0, time.Time{}, 0.5, true},
		{"in", t0.Add(backdropFade), t0, time.Time{}, 1, false},
		{"half out", t0.Add(backdropFade / 2), time.Time{}, t0, 0.5, true},
		{"out", t0.Add(2 * backdropFade), time.Time{}, t0, 0, false},
		{"before it begins", t0.Add(-time.Second), t0, time.Time{}, 0, true},
	} {
		f, moving := plateFade(c.now, c.in, c.out, linear)
		if d := f - c.want; d > 0.01 || d < -0.01 || moving != c.moving {
			t.Errorf("%s: %v (moving %v), want %v (%v)", c.name, f, moving, c.want, c.moving)
		}
	}
}

// The scrim over fading plates keeps what is under it no further from the
// ground than the wash's scrim allows (1 − S of a white cover), with the
// plates and what lay under them both white, at every step of the fade, and
// is the wash's own once the layer is whole.
func TestPlateScrimKeepsTheWashContrastThroughTheFade(t *testing.T) {
	for _, s := range []float32{0.8, 0.86, 0.92} {
		limit := 1 - s
		for i := 0; i <= 100; i++ {
			f := float32(i) / 100
			sg := plateScrim(s, f)
			// Under: a wash at the limit; then the plates at f; then the scrim.
			got := (1 - sg) * (f + (1-f)*limit)
			if got > limit+1e-5 {
				t.Fatalf("scrim %v at fade %v: %v of the cover shows, over %v", s, f, got, limit)
			}
		}
		if got := plateScrim(s, 1); got < s-1e-5 || got > s+1e-5 {
			t.Errorf("scrim %v whole: %v", s, got)
		}
		if got := plateScrim(s, 0); got != 0 {
			t.Errorf("scrim %v before the fade: %v", s, got)
		}
	}
}

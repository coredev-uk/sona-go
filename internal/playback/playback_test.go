package playback

import (
	"math"
	"testing"
	"time"
)

func TestVolumeGainClamps(t *testing.T) {
	top := math.Pow(10, MaxBoostDB/20)
	for v, want := range map[float64]float64{
		math.NaN():   0,
		math.Inf(-1): 0,
		-0.5:         0,
		0:            0,
		UnitySlider:  1,
		1:            top,
		math.Inf(1):  top,
	} {
		if got := VolumeGain(v); math.Abs(got-want) > 1e-12 {
			t.Errorf("VolumeGain(%v) = %v, want %v", v, got, want)
		}
	}
}

// The curve in decibels: 0 dB at 80%, +6 dB at 100%, and below unity a
// straight line of SlopeDB per unit (−18 dB at half way, as before).
func TestVolumeCurveInDecibels(t *testing.T) {
	for v, want := range map[float64]float64{
		1:    6,
		0.9:  3,
		0.8:  0,
		0.75: -3,
		0.5:  -18,
		0.25: -33,
		0.1:  -42,
		0.05: -45,
	} {
		if got := VolumeDB(v); math.Abs(got-want) > 1e-9 {
			t.Errorf("VolumeDB(%v) = %.4f dB, want %v", v, got, want)
		}
	}
	// A volume the settings stored as 0.8000000000000001 is still unity.
	if g := VolumeGain(0.8000000000000001); g != 1 {
		t.Errorf("VolumeGain(0.8+ε) = %v, want exactly 1", g)
	}
}

// Every slider step is louder than the one below, with no jump: the fade
// to silence near 0 and the change of slope at unity are both continuous.
func TestVolumeGainIsMonotonicAndContinuous(t *testing.T) {
	prev := 0.0
	for i := 1; i <= 1000; i++ {
		v := float64(i) / 1000
		g := VolumeGain(v)
		if g <= prev {
			t.Fatalf("VolumeGain(%v) = %v does not rise above %v", v, g, prev)
		}
		// Above the fade to silence (the quietest 5%), one step (0.1% of
		// the slider) is at most 0.3 dB.
		if prev > 0 && v > fadeSlider && 20*math.Log10(g/prev) > 0.3 {
			t.Fatalf("VolumeGain steps %.2f dB at %v", 20*math.Log10(g/prev), v)
		}
		prev = g
	}
}

func TestPositionAt(t *testing.T) {
	t0 := time.Unix(1000, 0)
	for name, tc := range map[string]struct {
		s    Status
		now  time.Time
		want time.Duration
	}{
		"paused stays":        {Status{State: StatePaused, Position: 5 * time.Second, UpdatedAt: t0}, t0.Add(time.Minute), 5 * time.Second},
		"playing advances":    {Status{State: StatePlaying, Position: 5 * time.Second, Duration: time.Minute, UpdatedAt: t0}, t0.Add(2 * time.Second), 7 * time.Second},
		"clamped to duration": {Status{State: StatePlaying, Position: 5 * time.Second, Duration: 10 * time.Second, UpdatedAt: t0}, t0.Add(time.Minute), 10 * time.Second},
		"unknown duration":    {Status{State: StatePlaying, Position: 5 * time.Second, UpdatedAt: t0}, t0.Add(time.Minute), 65 * time.Second},
		"never negative":      {Status{State: StatePlaying, Position: time.Second, UpdatedAt: t0}, t0.Add(-time.Minute), 0},
	} {
		if got := tc.s.PositionAt(tc.now); got != tc.want {
			t.Errorf("%s: PositionAt = %v, want %v", name, got, tc.want)
		}
	}
}

func TestSendLatestKeepsNewest(t *testing.T) {
	ch := make(chan Event, 2)
	for i := range 5 {
		SendLatest(ch, Event{Kind: EventState, Status: Status{Position: time.Duration(i)}})
	}
	if len(ch) != 2 {
		t.Fatalf("%d queued, want 2", len(ch))
	}
	first, last := <-ch, <-ch
	if first.Status.Position != 3 || last.Status.Position != 4 {
		t.Errorf("kept positions %v and %v, want 3 and 4", first.Status.Position, last.Status.Position)
	}
}

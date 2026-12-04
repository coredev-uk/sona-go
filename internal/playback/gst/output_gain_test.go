//go:build linux || (cgo && (darwin || windows))

package gst

import (
	"math"
	"os"
	"sync"
	"testing"
	"time"
)

// What the limiter at the end of the tail guarantees, through the real
// pipelines (decoder, mixer, tail) to a fakesink, read where the sink would:
// with the volume's +6 dB, loud audio never passes the ceiling, and audio
// under it is only scaled.

const (
	ceilingLin = 0.8912509 // −1 dBFS
	boost      = 1.9952623 // playback.VolumeGain(1): +6 dB
	// hot is a volume far above the curve's: the test sine (peak 0.32) is
	// made louder than the ceiling by it.
	hot = 4.0
	// limiterLatency is the limiter's delay at 44.1 kHz: 5 ms.
	limiterLatency = 221
)

// capture collects what a tap sees.
type capture struct {
	mu     sync.Mutex
	frames int
	peak   float64
}

func (c *capture) tap(samples []float32, channels int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.frames += len(samples) / channels
	for _, v := range samples {
		c.peak = max(c.peak, math.Abs(float64(v)))
	}
}

func (c *capture) get() (frames int, peak float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.frames, c.peak
}

// playTracks plays the test tracks (two overlapping by fade when fade > 0)
// at the output volume vol and returns what the sink was given and how many
// frames the mixer wrote.
func playTracks(t *testing.T, vol float64, fade time.Duration) (c *capture, mixed int64) {
	t.Helper()
	p := newTest(t, 0)
	c = &capture{}
	p.tapOutput(c.tap)
	p.SetVolume(vol)
	tr := Track{Caps: testCaps, Priming: testPriming, Duration: trackDur}
	tr.Gen = 1
	p.Load(tr)
	tr.Gen = 2
	if err := p.Queue(tr, fade); err != nil {
		t.Fatal(err)
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	return c, playOut(t, p, 1, 2)
}

// The CDM lanes: the crossfade of two copies of the same sine (an
// equal-power sum of correlated audio reaches +3 dB) at a volume that takes
// it well over the ceiling is held at the ceiling.
func TestLimiterHoldsBoostedCrossfadeAtTheCeiling(t *testing.T) {
	c, mixed := playTracks(t, hot, 400*time.Millisecond)
	frames, peak := c.get()
	if peak > ceilingLin+1e-3 {
		t.Errorf("the sink was given a peak of %.4f (%.2f dBFS), want at most %.4f (−1 dBFS)", peak, 20*math.Log10(peak), ceilingLin)
	}
	if peak < 0.85 {
		t.Errorf("peak %.4f: the limiter over-attenuates (the sine is far above the ceiling)", peak)
	}
	// Nothing is lost at the end: the limiter's delay is drained at EOS.
	if want := int(mixed) + limiterLatency; frames != want {
		t.Errorf("the sink was given %d frames, want %d (the mixer's %d and the limiter's 5 ms)", frames, want, mixed)
	}
}

// Below the ceiling the output is the volume's scaling and nothing else,
// the +6 dB included.
func TestLimiterIsTransparentBelowTheCeiling(t *testing.T) {
	unity, _ := playTracks(t, 1, 0)
	_, p1 := unity.get()
	boosted, _ := playTracks(t, boost, 0)
	_, p2 := boosted.get()
	if p1 < 0.2 || p2 >= ceilingLin {
		t.Fatalf("the test sine peaks at %.4f (%.4f boosted); the check needs both under %.4f", p1, p2, ceilingLin)
	}
	if math.Abs(p2-p1*boost) > 1e-4 {
		t.Errorf("peak at +6 dB is %.5f, want %.5f (the unity peak %.5f × %.4f)", p2, p1*boost, p1, boost)
	}
}

// The upload lane (decodebin, no PCM in Go) goes through the same limiter.
func TestFileLaneIsLimited(t *testing.T) {
	if !Have("decodebin") {
		t.Skip("decodebin not installed")
	}
	data, err := os.ReadFile("testdata/sine2s.mp3")
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewFile(Options{Sink: "fakesink"}, int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	c := &capture{}
	p.tapOutput(c.tap)
	p.SetVolume(4) // far above what the sine allows
	if err := p.Feed(0, data); err != nil {
		t.Fatal(err)
	}
	p.Complete()
	if err := p.Pause(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "preroll", func() bool { _, ok := p.Duration(); return ok })
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(8 * time.Second)
	for eos := false; !eos; {
		select {
		case ev := <-p.Events():
			if ev.Kind == EventError {
				t.Fatal(ev.Err)
			}
			eos = ev.Kind == EventEOS
		case <-deadline:
			t.Fatal("no end of stream")
		}
	}
	frames, peak := c.get()
	if frames < 80000 {
		t.Fatalf("the sink was given %d frames of a 2 s file", frames)
	}
	if peak > ceilingLin+1e-3 || peak < 0.85 {
		t.Errorf("peak %.4f at volume 4, want the ceiling %.4f", peak, ceilingLin)
	}
}

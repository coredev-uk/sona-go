package levels

import (
	"math"
	"slices"
	"testing"
	"time"
)

// collect is a Meter's batches.
type collect struct{ got []Batch }

func (c *collect) emit(b Batch) { c.got = append(c.got, b) }

// windows returns every window of the batches, in order.
func (c *collect) windows() []Levels {
	var out []Levels
	for _, b := range c.got {
		for i := range b.Windows() {
			var l Levels
			for k := range NBands {
				l[k] = float32(b.Levels[i*NBands+k]) / 255
			}
			out = append(out, l)
		}
	}
	return out
}

// tone is secs of a stereo sine of hz at amplitude amp.
func tone(hz, amp float64, secs float64, rate int) []float32 {
	n := int(secs * float64(rate))
	out := make([]float32, n*2)
	for i := range n {
		v := float32(amp * math.Sin(2*math.Pi*hz*float64(i)/float64(rate)))
		out[2*i], out[2*i+1] = v, v
	}
	return out
}

// steady is where a band holding one loudness sits: half way along its
// range above the base, the range centred on it (minSpan).
const steady = base + (1-base)/2

// spread is how far a band's level ranges over ws, from its 5th to its 95th
// percentile.
func spread(ws []Levels, band int) float32 {
	v := make([]float32, len(ws))
	for i, w := range ws {
		v[i] = w[band]
	}
	slices.Sort(v)
	return v[len(v)*95/100] - v[len(v)*5/100]
}

// beat is secs of a kick drum over a bass line: 60 Hz at amp throughout, and
// at kick for 80 ms every half second.
func beat(amp, kick, secs float64, rate int) []float32 {
	n := int(secs * float64(rate))
	out := make([]float32, n*2)
	for i := range n {
		a := amp
		if t := float64(i) / float64(rate); math.Mod(t, 0.5) < 0.08 {
			a = kick
		}
		v := float32(a * math.Sin(2*math.Pi*60*float64(i)/float64(rate)))
		out[2*i], out[2*i+1] = v, v
	}
	return out
}

// A kick over a bass line moves the bass bar over most of its height, at
// any loudness: the bars read a band against its recent range, not against
// a fixed scale on which a mastered track's few decibels of swing would be
// a pixel or two.
func TestMeterBeatSwingsTheBar(t *testing.T) {
	for _, c := range []struct {
		name      string
		amp, kick float64
		want      float32 // the least share of the bar's height the bass ranges over
	}{
		// The fixed 50 dB scale this replaced moved these by 0.07, 0.22 and 0.38.
		{"loud master, 4 dB kick", 0.4, 0.63, 0.25},
		{"quiet track, 12 dB kick", 0.02, 0.08, 0.45},
		{"kick over a soft line", 0.05, 0.6, 0.45},
	} {
		var col collect
		m := NewMeter(col.emit)
		feed(m, 1, 0, beat(c.amp, c.kick, 4, 44100), 44100)
		m.Flush()
		ws := col.windows()[50:] // past the first second, as the range settles
		if s := spread(ws, Bass); s < c.want {
			t.Errorf("%s: the bass bar ranges over %.2f of its height, want at least %.2f", c.name, s, c.want)
		}
	}
}

// feed writes samples to m from position pos, 1024 frames at a time, as the
// mixer does.
func feed(m *Meter, track uint64, pos time.Duration, samples []float32, rate int) time.Duration {
	const chunk = 1024
	for len(samples) > 0 {
		n := min(chunk*2, len(samples))
		m.Write(track, pos, samples[:n], 2, rate)
		pos += framesDur(int64(n/2), rate)
		samples = samples[n:]
	}
	return pos
}

// A tone lights the band it lies in: 60 Hz the bass, 1 kHz the mids, 8 kHz
// the highs; the other bands stand clearly below. (The crossovers fall
// 24 dB an octave, so a tone one octave past one still leaks some into the
// next band.)
func TestMeterBandsFollowTheTone(t *testing.T) {
	for _, c := range []struct {
		hz   float64
		band int
	}{{60, Bass}, {1000, Mid}, {8000, High}} {
		var col collect
		m := NewMeter(col.emit)
		feed(m, 1, 0, tone(c.hz, 0.5, 1, 44100), 44100)
		m.Flush()
		ws := col.windows()
		last := ws[len(ws)-1]
		if math.Abs(float64(last[c.band])-steady) > 0.1 {
			t.Errorf("%v Hz: band %d at %.2f, want about %.2f (all %v)", c.hz, c.band, last[c.band], steady, last)
		}
		for b := range NBands {
			if b != c.band && last[b] > last[c.band]-0.3 {
				t.Errorf("%v Hz: band %d at %.2f is not clearly below band %d at %.2f", c.hz, b, last[b], c.band, last[c.band])
			}
		}
	}
}

// 60 Hz and 1 kHz stand well clear of the bands they are not in.
func TestMeterSeparatesBassFromMidsAndHighs(t *testing.T) {
	for _, hz := range []float64{60, 1000} {
		var col collect
		m := NewMeter(col.emit)
		feed(m, 1, 0, tone(hz, 0.5, 1, 44100), 44100)
		m.Flush()
		ws := col.windows()
		last := ws[len(ws)-1]
		for b := range NBands {
			other := (hz == 60 && b != Bass) || (hz == 1000 && b == High)
			if other && last[b] > 0.05 {
				t.Errorf("%v Hz: band %d at %.2f, want about 0", hz, b, last[b])
			}
		}
	}
}

func TestMeterSilenceIsZero(t *testing.T) {
	var col collect
	m := NewMeter(col.emit)
	feed(m, 1, 0, make([]float32, 2*44100), 44100)
	m.Flush()
	ws := col.windows()
	if len(ws) != 50 {
		t.Fatalf("%d windows in a second, want 50", len(ws))
	}
	for i, w := range ws {
		if w != (Levels{}) {
			t.Fatalf("window %d of silence: %v", i, w)
		}
	}
}

// A level rises at once and falls quickly: on the bar within a window, below
// half a tenth of a second later, and gone within a second of silence.
func TestMeterAttackAndReleaseAreQuick(t *testing.T) {
	var col collect
	m := NewMeter(col.emit)
	pos := feed(m, 1, 0, make([]float32, 2*4410), 44100) // 100 ms of silence
	pos = feed(m, 1, pos, tone(1000, 0.5, 0.5, 44100), 44100)
	feed(m, 1, pos, make([]float32, 2*44100), 44100)
	m.Flush()
	mid := make([]float32, 0, 100)
	for _, w := range col.windows() {
		mid = append(mid, w[Mid])
	}
	// Windows 0-4 silence, 5-29 tone, 30-79 silence.
	top := mid[29]
	if top < steady-0.1 {
		t.Fatalf("the tone reaches %.2f, want about %.2f", top, steady)
	}
	if mid[5] < 0.8*top {
		t.Errorf("first window of the tone at %.2f of %.2f: the attack is slow", mid[5], top)
	}
	if h := mid[34]; h > 0.5*top {
		t.Errorf("100 ms after the tone the level is %.2f of %.2f, want below half", h, top)
	}
	for i := 30; i < len(mid); i++ {
		if mid[i] > mid[i-1] {
			t.Errorf("window %d rises in silence: %.3f after %.3f", i, mid[i], mid[i-1])
		}
	}
	if mid[len(mid)-1] > 0.02 {
		t.Errorf("a second of silence leaves %.3f", mid[len(mid)-1])
	}
}

// Batches carry the windows' position on the track and are cut every
// batchWindows windows; audio that does not continue the last, or is of
// another track, starts a batch of its own.
func TestMeterStampsBatchesWithTheTrackPosition(t *testing.T) {
	var col collect
	m := NewMeter(col.emit)
	start := 5 * time.Second
	end := feed(m, 7, start, tone(1000, 0.5, 0.2, 44100), 44100)
	m.Flush()
	if len(col.got) != 5 {
		t.Fatalf("%d batches for ten windows, want 5", len(col.got))
	}
	for i, b := range col.got {
		if want := start + time.Duration(i*batchWindows)*Window; b.Track != 7 || b.Start != want || b.Step != Window || b.Windows() != batchWindows || !b.Valid() {
			t.Errorf("batch %d: %+v, want track 7, start %v, %d windows", i, b, want, batchWindows)
		}
	}

	// A seek: the window under way and what the new position cannot continue
	// are dropped, and the next batch starts at the new position.
	col.got = nil
	m.Write(7, end-5*time.Millisecond, tone(1000, 0.5, 0.005, 44100), 2, 44100) // half a window, then...
	feed(m, 7, 2*time.Second, tone(1000, 0.5, 0.1, 44100), 44100)
	m.Flush()
	if len(col.got) == 0 || col.got[0].Start != 2*time.Second {
		t.Errorf("batches after a seek start at %v, want 2s: %+v", col.got, col.got)
	}

	// Another track at the position the last ended.
	col.got = nil
	feed(m, 9, 2*time.Second+100*time.Millisecond, tone(1000, 0.5, 0.1, 44100), 44100)
	m.Flush()
	if len(col.got) == 0 || col.got[0].Track != 9 || col.got[0].Start != 2*time.Second+100*time.Millisecond {
		t.Errorf("batches of another track: %+v", col.got)
	}
}

// Audio at another rate is measured in the same 20 ms windows.
func TestMeterWindowsAreTwentyMillisecondsAtAnyRate(t *testing.T) {
	for _, rate := range []int{22050, 44100, 48000, 96000} {
		var col collect
		m := NewMeter(col.emit)
		feed(m, 1, 0, tone(1000, 0.5, 1, rate), rate)
		m.Flush()
		if n := len(col.windows()); n != 50 {
			t.Errorf("rate %d: %d windows in a second, want 50", rate, n)
		}
		ws := col.windows()
		if last := ws[len(ws)-1]; last[Mid] < steady-0.1 || last[Bass] > 0.05 {
			t.Errorf("rate %d: 1 kHz measured as %v", rate, last)
		}
	}
}

// Mono and surround audio are mixed down to one signal.
func TestMeterMixesChannelsDown(t *testing.T) {
	var col collect
	m := NewMeter(col.emit)
	mono := tone(60, 0.5, 1, 44100)
	one := make([]float32, len(mono)/2)
	for i := range one {
		one[i] = mono[2*i]
	}
	m.Write(1, 0, one, 1, 44100)
	m.Flush()
	ws := col.windows()
	if last := ws[len(ws)-1]; last[Bass] < steady-0.1 {
		t.Errorf("mono 60 Hz measured as %v", last)
	}
}

func TestBatchValid(t *testing.T) {
	ok := Batch{Track: 1, Start: time.Second, Step: Window, Levels: make([]byte, 6)}
	if !ok.Valid() {
		t.Fatal("a batch of two windows is not valid")
	}
	for name, mut := range map[string]func(*Batch){
		"empty":          func(b *Batch) { b.Levels = nil },
		"partial window": func(b *Batch) { b.Levels = make([]byte, 4) },
		"too long":       func(b *Batch) { b.Levels = make([]byte, (maxWindows+1)*NBands) },
		"no step":        func(b *Batch) { b.Step = 0 },
		"huge step":      func(b *Batch) { b.Step = time.Hour },
		"before 0":       func(b *Batch) { b.Start = -1 },
	} {
		b := ok
		mut(&b)
		if b.Valid() {
			t.Errorf("%s: valid", name)
		}
	}
}

package levels

import (
	"math"
	"sync"
	"time"
)

// bandRange is the span of a band's loudness, in dBFS of its RMS over a
// window, that maps to 0..1. A full-scale sine is -3 dBFS. Loud masters put
// their bass and mids around -14 to -9 dBFS in a window and a kick or a
// snare's body up to about -6, so the ceiling sits there and a loud track
// has its bars well up without standing at the top; the floor is 50 dB
// below (a quiet passage still moves). The highs hold far less of a mix's
// energy (hats and cymbals sit near -30 to -20), so their span is lower.
var bandRange = [NBands]struct{ floor, ceil float64 }{
	Bass: {-56, -6},
	Mid:  {-56, -6},
	High: {-60, -18},
}

// Smoothing: the time constants with which a band's level follows a rise
// and a fall, as a VU meter's needle.
const (
	attack  = 15 * time.Millisecond
	release = 160 * time.Millisecond
)

// batchWindows is how many windows a Meter gathers before it hands a batch
// on: 40 ms, so a window reaches the parent soon after it is measured. The
// output plays about 60 ms (its queue) or more behind what the mixer has
// produced, and the parent needs a window before it is heard, so a longer
// batch would have its first windows heard before they arrive.
const batchWindows = 2

// gap is how far a slice of audio may start from where the one before it
// ended and still continue it: more is a seek, a new track or a gap, and
// starts afresh.
const gap = Window / 2

// Level maps band's loudness db (dBFS of the RMS over a window) to 0..1.
func Level(band int, db float64) float64 {
	r := bandRange[band]
	return min(max((db-r.floor)/(r.ceil-r.floor), 0), 1)
}

// biquad is a second-order section (RBJ's cookbook), transposed direct
// form II in float64: the 250 Hz section at 44.1 kHz would be noisy in
// float32.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             float64
}

func (f *biquad) tick(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}

// butterworth returns the 2nd-order Butterworth low-pass (or high-pass) at
// hz for rate: two of them in a row are a Linkwitz–Riley crossover of 24 dB
// an octave, which sums flat and splits bands cleanly.
func butterworth(hz float64, rate int, high bool) biquad {
	w := 2 * math.Pi * hz / float64(rate)
	cos, alpha := math.Cos(w), math.Sin(w)/math.Sqrt2 // Q = 1/√2
	a0 := 1 + alpha
	f := biquad{a1: -2 * cos / a0, a2: (1 - alpha) / a0}
	if high {
		f.b0, f.b1, f.b2 = (1+cos)/2/a0, -(1+cos)/a0, (1+cos)/2/a0
	} else {
		f.b0, f.b1, f.b2 = (1-cos)/2/a0, (1-cos)/a0, (1-cos)/2/a0
	}
	return f
}

// Meter measures audio into batches of levels. Write it the audio that
// plays, with where on its track it is; it hands each batch to emit as soon
// as it holds batchWindows windows, and on Flush. A Meter is safe for
// concurrent use; emit runs with its lock held and must not block or call
// back into it.
type Meter struct {
	emit func(Batch)

	mu     sync.Mutex
	rate   int // the audio's rate; 0 until the first Write
	win    int // frames in a window at rate
	bass   [2]biquad
	midHP  [2]biquad
	midLP  [2]biquad
	high   [2]biquad
	atk    float64 // how far a window moves a band towards a rise and towards a fall
	rel    float64
	smooth [NBands]float64 // each band's level, before it is quantised

	active   bool
	track    uint64
	origin   time.Duration // the track position of the first frame since the last restart
	winStart int64         // frames from origin to the start of the window being measured
	end      time.Duration // the position the last frame written ended at
	n        int           // frames of the window so far
	sum      [NBands]float64
	batch    Batch
}

// NewMeter returns a Meter that hands its batches to emit.
func NewMeter(emit func(Batch)) *Meter { return &Meter{emit: emit} }

// setRate readies the filters and the window for audio of rate.
func (m *Meter) setRate(rate int) {
	m.rate = rate
	m.win = max(int(math.Round(float64(rate)*Window.Seconds())), 1)
	// Keep the highs' corner clear of Nyquist at low rates.
	high := min(HighHz, 0.45*float64(rate))
	for i := range 2 {
		m.bass[i] = butterworth(BassHz, rate, false)
		m.midHP[i] = butterworth(BassHz, rate, true)
		m.midLP[i] = butterworth(high, rate, false)
		m.high[i] = butterworth(high, rate, true)
	}
	m.atk = 1 - math.Exp(-Window.Seconds()/attack.Seconds())
	m.rel = 1 - math.Exp(-Window.Seconds()/release.Seconds())
}

func framesDur(f int64, rate int) time.Duration {
	return time.Duration(f * int64(time.Second) / int64(rate))
}

// Write measures samples, interleaved channels-channel audio at rate, the
// first frame of which is at position pos of track. Audio that does not
// continue the last (another track, or a position that is not where the
// last ended: a seek) starts afresh: the window under way is dropped, and
// the batch before it handed on.
func (m *Meter) Write(track uint64, pos time.Duration, samples []float32, channels, rate int) {
	if channels < 1 || rate < 8000 || len(samples) < channels {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if rate != m.rate {
		m.flushLocked()
		m.setRate(rate)
		m.active = false
	}
	if d := pos - m.end; !m.active || track != m.track || d > gap || d < -gap {
		m.flushLocked()
		m.active, m.track, m.origin, m.winStart, m.n, m.sum = true, track, pos, 0, 0, [NBands]float64{}
	}
	frames := len(samples) / channels
	inv := 1 / float64(channels)
	for i := range frames {
		var x float64
		for _, s := range samples[i*channels : (i+1)*channels] {
			x += float64(s)
		}
		x *= inv
		lo := m.bass[1].tick(m.bass[0].tick(x))
		mid := m.midLP[1].tick(m.midLP[0].tick(m.midHP[1].tick(m.midHP[0].tick(x))))
		hi := m.high[1].tick(m.high[0].tick(x))
		m.sum[Bass] += lo * lo
		m.sum[Mid] += mid * mid
		m.sum[High] += hi * hi
		if m.n++; m.n == m.win {
			m.windowLocked()
		}
	}
	m.end = pos + framesDur(int64(frames), rate)
}

// windowLocked finishes the window: its levels are smoothed and added to
// the batch.
func (m *Meter) windowLocked() {
	if len(m.batch.Levels) == 0 {
		m.batch = Batch{
			Track:  m.track,
			Start:  m.origin + framesDur(m.winStart, m.rate),
			Step:   Window,
			Levels: make([]byte, 0, NBands*batchWindows),
		}
	}
	for b := range NBands {
		db := -200.0
		if ms := m.sum[b] / float64(m.win); ms > 0 {
			db = 10 * math.Log10(ms)
		}
		u, s := Level(b, db), m.smooth[b]
		if u > s {
			s += (u - s) * m.atk
		} else {
			s += (u - s) * m.rel
		}
		m.smooth[b], m.sum[b] = s, 0
		m.batch.Levels = append(m.batch.Levels, byte(math.Round(s*255)))
	}
	m.winStart += int64(m.win)
	m.n = 0
	if m.batch.Windows() >= batchWindows {
		m.flushLocked()
	}
}

// Flush hands on the windows measured so far, which a batch has not yet
// carried (the audio went idle, or ended).
func (m *Meter) Flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flushLocked()
}

func (m *Meter) flushLocked() {
	if len(m.batch.Levels) == 0 {
		return
	}
	b := m.batch
	m.batch = Batch{}
	m.emit(b)
}

// Package limiter is the true-peak limiter at the end of Sona's output: the
// last gain stage, after Sound Check, the crossfade, the equaliser and the
// user's volume, so that whatever those add (the volume's boost above unity,
// an equaliser boost, a crossfade of correlated material) is limited rather
// than clipped by the sink's conversion to integers.
//
// It is a look-ahead limiter on interleaved float audio:
//
//   - Detection. Each frame's peak is the largest |sample| over all channels
//     and over the 4× oversampled waveform between it and its neighbours (a
//     12-tap windowed-sinc interpolator, as ITU-R BS.1770 prescribes for a
//     true-peak meter, though not its exact coefficients), so inter-sample
//     peaks count. One gain serves every channel, so the stereo image holds.
//   - Gain. The gain a frame needs is min(1, ceiling/peak). The gain applied
//     at a frame is the mean, over the last Lookahead's worth of frames, of
//     the minimum of the needed gains over a Lookahead-wide window: it is
//     therefore never above the gain any frame within Lookahead of it
//     needs, and it ramps down linearly over Lookahead to meet a peak
//     exactly as the peak arrives. The audio is delayed by Latency frames
//     to give it that look-ahead.
//   - Release. After a peak the gain returns to unity exponentially (Release
//     time constant), never faster than the above allows.
//
// Below the ceiling the gain is exactly 1 and the samples pass bit for bit
// (delayed by Latency frames).
package limiter

import (
	"math"
	"time"
)

const (
	// Ceiling is the highest true peak the limiter lets through, in dBTP.
	Ceiling = -1.0
	// Lookahead is how far ahead of the audio a peak is seen: the attack
	// ramp, and (with the interpolator's few frames) the latency.
	Lookahead = 5 * time.Millisecond
	// Release is the time constant of the gain's return to unity: it has
	// recovered 90% of its reduction after 2.3 of it (about 92 ms).
	Release = 40 * time.Millisecond
)

// Interpolator geometry: 4× oversampling, taps on each side of a segment.
const (
	phases   = 4
	tapsBack = 5 // samples before the segment's start
	tapsFwd  = 6 // samples after it (the segment's end included)
	taps     = tapsBack + tapsFwd + 1
	// detect is how many frames after a segment's start the detector has
	// to wait for the samples it reads.
	detect = tapsFwd
)

// releaseOvershoot is where the release heads (just above unity), so that
// the gain reaches exactly 1 in finite time and stays there.
const releaseOvershoot = 1.001

// kernel[p-1][i] weighs the sample at offset i-tapsBack from a segment's
// start for the point p/4 of the way to its end.
var kernel = func() (k [phases - 1][taps]float64) {
	const half = 6.0 // the window's half width, in samples
	for p := 1; p < phases; p++ {
		frac := float64(p) / phases
		sum := 0.0
		for i := range taps {
			d := float64(i-tapsBack) - frac
			x := math.Pi * d
			s := math.Sin(x) / x
			w := 0.5 * (1 + math.Cos(math.Pi*d/half)) // Hann
			k[p-1][i] = s * w
			sum += k[p-1][i]
		}
		for i := range taps {
			k[p-1][i] /= sum // unity gain at DC
		}
	}
	return k
}()

// Limiter limits one stream of interleaved audio. The zero value is not
// usable; make one with New. It is not safe for concurrent use.
type Limiter struct {
	ch      int
	latency int // frames the audio is delayed
	win     int // frames of the minimum and of the average

	ring []float32 // the last len(ring)/ch frames, interleaved
	mask int       // len(ring)/ch - 1 (a power of two minus one)
	n    int64     // frames processed

	prevQ float32 // the previous segment's inter-sample peak

	dq       []dqEntry // monotonic deque for the sliding minimum
	dqHead   int
	dqLen    int
	gains    int64     // gains pushed
	mRing    []float64 // the last win minima
	mPos     int
	mSum     float64
	state    float64 // applied gain, after release
	relCoeff float64
	ceiling  float32
}

type dqEntry struct {
	v   float32
	idx int64
}

// New returns a limiter for audio of rate Hz and channels channels.
func New(rate, channels int) *Limiter {
	channels = max(channels, 1)
	rate = max(rate, 8000)
	l := &Limiter{ch: channels, ceiling: float32(math.Pow(10, Ceiling/20))}
	l.latency = Latency(rate)
	l.win = l.latency - detect + 1
	size := 1
	for size <= l.latency {
		size <<= 1
	}
	l.ring = make([]float32, size*channels)
	l.mask = size - 1
	l.dq = make([]dqEntry, l.win+1)
	l.mRing = make([]float64, l.win)
	l.relCoeff = 1 - math.Exp(-1/(Release.Seconds()*float64(rate)))
	l.Reset()
	return l
}

// Latency is how many frames the limiter delays audio of rate Hz by.
func Latency(rate int) int {
	return max(int(math.Round(Lookahead.Seconds()*float64(max(rate, 8000)))), 2*taps)
}

// Latency is how many frames later the audio leaves than it entered.
func (l *Limiter) Latency() int { return l.latency }

// Channels is the channel count the limiter was made for.
func (l *Limiter) Channels() int { return l.ch }

// Reset forgets the audio and the gain, as after a flush: the next frames
// are not related to the last ones.
func (l *Limiter) Reset() {
	clear(l.ring)
	l.n, l.gains, l.prevQ = 0, 0, 0
	l.dqHead, l.dqLen = 0, 0
	for i := range l.mRing {
		l.mRing[i] = 1
	}
	l.mPos, l.mSum, l.state = 0, float64(l.win), 1
}

// Process limits buf (interleaved frames) in place. What leaves is the
// audio that entered Latency frames earlier (silence at the start): to get
// the last frames out, process Latency frames of silence.
func (l *Limiter) Process(buf []float32) {
	ch := l.ch
	for off := 0; off+ch <= len(buf); off += ch {
		frame := buf[off : off+ch]
		t := l.n
		slot := int(t) & l.mask
		old := int(t-int64(l.latency)) & l.mask
		copy(l.ring[slot*ch:], frame)
		l.n++

		// The audio leaving now sits in a slot the new frame did not use.
		g := l.gain(t)
		out := l.ring[old*ch : old*ch+ch]
		for c := range ch {
			v := out[c]
			if g != 1 {
				v *= g
			}
			frame[c] = v
		}
	}
}

// gain steps the detector with the frame t just written and returns the gain
// for the frame leaving.
func (l *Limiter) gain(t int64) float32 {
	// The segment starting detect frames back is complete.
	j := t - detect
	var q float32 // its inter-sample peak
	var peak float32
	if j >= 0 {
		peak = l.sampleMax(j)
		q = l.segmentPeak(j)
	}
	p := max(peak, l.prevQ, q)
	l.prevQ = q
	need := float32(1)
	if p > l.ceiling {
		need = l.ceiling / min(p, 1e6)
	}
	m := float64(l.minOver(need))
	// Mean of the minima over the last win frames.
	l.mSum += m - l.mRing[l.mPos]
	l.mRing[l.mPos] = m
	l.mPos++
	if l.mPos == len(l.mRing) {
		l.mPos = 0
	}
	target := l.mSum / float64(l.win)
	if target > 1-1e-9 {
		target = 1
	}
	rel := min(l.state+(releaseOvershoot-l.state)*l.relCoeff, 1)
	l.state = min(target, rel)
	return float32(l.state)
}

// sampleMax is the largest |sample| of frame j.
func (l *Limiter) sampleMax(j int64) float32 {
	f := l.ring[(int(j)&l.mask)*l.ch:]
	var m float32
	for c := range l.ch {
		m = max(m, abs32(f[c]))
	}
	return m
}

// segmentPeak is the largest |interpolated sample| between frames j and
// j+1, over all channels and the oversampling's phases.
func (l *Limiter) segmentPeak(j int64) float32 {
	var m float64
	for c := range l.ch {
		var x [taps]float64
		for i := range taps {
			x[i] = float64(l.ring[(int(j+int64(i-tapsBack))&l.mask)*l.ch+c])
		}
		for p := range kernel {
			var s float64
			for i, k := range kernel[p] {
				s += k * x[i]
			}
			m = max(m, math.Abs(s))
		}
	}
	return float32(m)
}

// minOver pushes the gain a frame needs and returns the least gain needed
// over the last win frames (frames before the first need nothing).
func (l *Limiter) minOver(v float32) float32 {
	n := len(l.dq)
	for l.dqLen > 0 && l.dq[(l.dqHead+l.dqLen-1)%n].v >= v {
		l.dqLen--
	}
	l.dq[(l.dqHead+l.dqLen)%n] = dqEntry{v, l.gains}
	l.dqLen++
	if l.dq[l.dqHead].idx <= l.gains-int64(l.win) {
		l.dqHead = (l.dqHead + 1) % n
		l.dqLen--
	}
	l.gains++
	return l.dq[l.dqHead].v
}

func abs32(x float32) float32 { return float32(math.Abs(float64(x))) }

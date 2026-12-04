package limiter

import (
	"math"
	"testing"
)

const rate = 44100

var ceilingLin = math.Pow(10, Ceiling/20)

func dB(x float64) float64 { return 20 * math.Log10(x) }

// sine returns n frames of a stereo sine of amplitude amp (linear) and
// frequency freq, starting at phase phase; the right channel is the same.
func sine(n int, amp, freq, phase float64) []float32 {
	b := make([]float32, n*2)
	for i := range n {
		v := float32(amp * math.Sin(2*math.Pi*freq*float64(i)/rate+phase))
		b[2*i], b[2*i+1] = v, v
	}
	return b
}

// run returns what the limiter outputs for in, flushed: len(in) frames,
// aligned with in (the latency removed).
func run(l *Limiter, in []float32, chunk int) []float32 {
	buf := append(append([]float32(nil), in...), make([]float32, l.Latency()*l.ch)...)
	for off := 0; off < len(buf); off += chunk * l.ch {
		l.Process(buf[off:min(off+chunk*l.ch, len(buf))])
	}
	return buf[l.Latency()*l.ch:]
}

// truePeak is the largest |sample| of x after 8× oversampling with a long
// windowed-sinc interpolator (a reference far more accurate than the
// limiter's own detector).
func truePeak(x []float32, ch int) float64 {
	const over, half = 8, 24
	var kern [over][2 * half]float64
	for p := 1; p < over; p++ {
		for m := -half + 1; m <= half; m++ {
			d := float64(m) - float64(p)/over
			kern[p][m+half-1] = math.Sin(math.Pi*d) / (math.Pi * d) * 0.5 * (1 + math.Cos(math.Pi*d/half))
		}
	}
	frames := len(x) / ch
	var peak float64
	for c := range ch {
		at := func(i int) float64 { return float64(x[i*ch+c]) }
		for i := range frames {
			peak = max(peak, math.Abs(at(i)))
			if i < half || i >= frames-half {
				continue // the edges lack the interpolator's support
			}
			// Interpolation cannot exceed 2× the local sample peak.
			if local := math.Max(math.Abs(at(i-1)), math.Max(math.Abs(at(i)), math.Max(math.Abs(at(i+1)), math.Abs(at(i+2))))); 2*local < peak {
				continue
			}
			for p := 1; p < over; p++ {
				var s float64
				for m := -half + 1; m <= half; m++ {
					s += at(i+m) * kern[p][m+half-1]
				}
				peak = max(peak, math.Abs(s))
			}
		}
	}
	return peak
}

func TestLatencyIsAboutFiveMilliseconds(t *testing.T) {
	l := New(rate, 2)
	if l.Latency() != Latency(rate) {
		t.Errorf("Latency() = %d, Latency(%d) = %d", l.Latency(), rate, Latency(rate))
	}
	if got := float64(l.Latency()) / rate * 1000; got < 4.9 || got > 5.1 {
		t.Errorf("latency %.2f ms, want 5", got)
	}
}

// Below the ceiling the limiter is a delay: every sample leaves unchanged,
// bit for bit.
func TestQuietSignalPassesUnchanged(t *testing.T) {
	for _, level := range []float64{-20, -6, -1.5} { // dBFS, all under the ceiling
		in := sine(rate, math.Pow(10, level/20), 997, 0.3)
		l := New(rate, 2)
		out := run(l, in, 441)
		for i := range in {
			if out[i] != in[i] {
				t.Fatalf("%v dBFS: sample %d is %v, was %v", level, i, out[i], in[i])
			}
		}
	}
}

// The start is silent (the delay line), and the last frames come out when
// silence is fed after them.
func TestDelayAndFlush(t *testing.T) {
	l := New(rate, 2)
	in := sine(1000, 0.5, 440, 0)
	buf := append(append([]float32(nil), in...), make([]float32, l.Latency()*2)...)
	l.Process(buf)
	for i := range l.Latency() * 2 {
		if buf[i] != 0 {
			t.Fatalf("output %d before the first frame arrives is %v", i, buf[i])
		}
	}
	for i, v := range in {
		if buf[l.Latency()*2+i] != v {
			t.Fatalf("flushed sample %d is %v, was %v", i, buf[l.Latency()*2+i], v)
		}
	}
}

// A full-scale sine with the volume's +6 dB on top: sample and true peaks
// stay at the ceiling.
func TestSineWithMakeupIsHeldAtTheCeiling(t *testing.T) {
	makeup := math.Pow(10, 6.0/20)
	for _, freq := range []float64{100, 997, 5000, 11025, 16000} {
		in := sine(rate, makeup, freq, 0.7)
		out := run(New(rate, 2), in, 512)
		if sp := dB(maxAbs(out)); sp > Ceiling+1e-3 {
			t.Errorf("%v Hz: sample peak %.3f dBFS, ceiling %v", freq, sp, Ceiling)
		}
		if tp := dB(truePeak(out, 2)); tp > Ceiling+0.1 {
			t.Errorf("%v Hz: true peak %.3f dBTP, ceiling %v", freq, tp, Ceiling)
		}
		// It limits, it does not mute: the steady state sits at the ceiling.
		if tail := dB(truePeak(out[len(out)/2:], 2)); tail < Ceiling-0.5 {
			t.Errorf("%v Hz: steady-state true peak %.2f dBTP, over-limited", freq, tail)
		}
	}
}

// A sine at a quarter of the sample rate with its peaks between the
// samples reads 3 dB low by sample peak: the limiter must see the true peak.
func TestInterSamplePeaksAreLimited(t *testing.T) {
	in := sine(rate, 1, rate/4, math.Pi/4) // samples ±0.707, true peak 1.0
	if sp := dB(maxAbs(in)); sp > -2.9 {
		t.Fatalf("test signal sample peak %.2f dBFS, want about −3", sp)
	}
	out := run(New(rate, 2), in, 441)
	if tp := dB(truePeak(out, 2)); tp > Ceiling+0.1 {
		t.Errorf("true peak %.3f dBTP, ceiling %v", tp, Ceiling)
	}
}

// Isolated full-scale clicks and a loud burst: never above the ceiling,
// including during the attack.
func TestTransientsNeverExceedTheCeiling(t *testing.T) {
	in := make([]float32, rate*2*2)
	for i := range 20 { // a click train of mixed polarity, 2× over
		in[(1000+i*3000)*2] = float32(2 - 4*(i%2))
		in[(1000+i*3000)*2+1] = float32(-2 + 4*(i%2))
	}
	for i := 30000; i < 31000; i++ { // a burst
		in[i*2] = float32(1.5 * math.Sin(float64(i)*0.9))
	}
	out := run(New(rate, 2), in, 333)
	if tp := dB(truePeak(out, 2)); tp > Ceiling+0.1 {
		t.Errorf("true peak %.3f dBTP, ceiling %v", tp, Ceiling)
	}
}

// One gain serves all channels: a loud left does not leave the right
// untouched (and shifted in balance), and more than two channels work.
func TestChannelsShareTheGain(t *testing.T) {
	const ch = 6
	l := New(rate, ch)
	n := rate / 2
	in := make([]float32, n*ch)
	for i := range n {
		for c := range ch {
			amp := 0.05
			if c == 0 {
				amp = 2
			}
			in[i*ch+c] = float32(amp * math.Sin(2*math.Pi*300*float64(i)/rate))
		}
	}
	out := run(l, in, 256)
	if tp := dB(truePeak(out, ch)); tp > Ceiling+0.1 {
		t.Errorf("true peak %.3f dBTP", tp)
	}
	for i := n / 2; i < n/2+200; i++ {
		if in[i*ch] == 0 || in[i*ch+3] == 0 {
			continue
		}
		g0 := float64(out[i*ch]) / float64(in[i*ch])
		g3 := float64(out[i*ch+3]) / float64(in[i*ch+3])
		if math.Abs(g0-g3) > 1e-4 {
			t.Fatalf("frame %d: channel gains %v and %v differ", i, g0, g3)
		}
	}
}

// gainTrace limits a constant-level quiet signal with a loud burst in the
// middle and returns the gain applied to each frame of the quiet signal.
func gainTrace(t *testing.T) (g []float64, burstStart, burstEnd int) {
	t.Helper()
	const quiet = 0.1
	n := rate * 2
	burstStart, burstEnd = rate/2, rate/2+rate/50 // 20 ms
	in := make([]float32, n*2)
	for i := range n {
		v := float32(quiet)
		if i >= burstStart && i < burstEnd {
			v = 2 // +6 dBFS: needs about 7 dB of reduction
		}
		in[2*i], in[2*i+1] = v, v
	}
	out := run(New(rate, 2), in, 441)
	g = make([]float64, n)
	for i := range n {
		g[i] = float64(out[2*i]) / float64(in[2*i])
	}
	return g, burstStart, burstEnd
}

func TestNoGainChangeBeforeTheLookahead(t *testing.T) {
	g, burstStart, _ := gainTrace(t)
	ahead := int(Lookahead.Seconds()*rate) + 2*taps
	for i := range burstStart - ahead {
		if g[i] != 1 {
			t.Fatalf("frame %d (%d before the burst): gain %v, want exactly 1", i, burstStart-i, g[i])
		}
	}
	// The attack is a ramp that has reached the needed gain by the peak.
	need := ceilingLin / 2
	if g[burstStart] > need*1.0001 {
		t.Errorf("gain %v at the first peak frame, want ≤ %v", g[burstStart], need)
	}
	if g[burstStart-ahead/2] >= 1 {
		t.Errorf("gain %v half way into the look-ahead: no attack ramp", g[burstStart-ahead/2])
	}
}

func TestReleaseRecoversInAboutAHundredMilliseconds(t *testing.T) {
	g, _, burstEnd := gainTrace(t)
	ms := func(d float64) int { return burstEnd + int(d*rate/1000) }
	floor := g[burstEnd-1]
	if floor > 0.5 {
		t.Fatalf("gain %v during the burst, want about %v", floor, ceilingLin/2)
	}
	// 90% of the reduction recovered between 50 and 150 ms after the burst.
	var at int
	for i := burstEnd; i < len(g); i++ {
		if g[i] >= 1-0.1*(1-floor) {
			at = i
			break
		}
	}
	if d := float64(at-burstEnd) / rate * 1000; d < 50 || d > 150 {
		t.Errorf("90%% recovery after %.0f ms, want 50–150", d)
	}
	// Fully back to unity, exactly, well before the end.
	if g[ms(600)] != 1 {
		t.Errorf("gain %v 600 ms after the burst, want exactly 1", g[ms(600)])
	}
	// And monotonic: the release never pumps.
	for i := burstEnd + 2*rate/1000; i < len(g)-1; i++ {
		if g[i+1] < g[i]-1e-9 {
			t.Fatalf("gain falls from %v to %v at %d ms after the burst", g[i], g[i+1], (i-burstEnd)*1000/rate)
		}
	}
}

// The chunking of the stream does not matter.
func TestChunkingDoesNotChangeTheOutput(t *testing.T) {
	in := sine(rate/2, 2, 523, 0)
	want := run(New(rate, 2), in, len(in)/2)
	for _, chunk := range []int{1, 7, 441, 5000} {
		got := run(New(rate, 2), in, chunk)
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("chunk %d: sample %d is %v, want %v", chunk, i, got[i], want[i])
			}
		}
	}
}

// Reset forgets the gain and the audio, as after a seek.
func TestResetForgets(t *testing.T) {
	l := New(rate, 2)
	run(l, sine(rate/4, 2, 300, 0), 441)
	l.Reset()
	in := sine(2000, 0.3, 300, 0)
	out := run(l, in, 441)
	for i := range in {
		if out[i] != in[i] {
			t.Fatalf("after Reset sample %d is %v, was %v", i, out[i], in[i])
		}
	}
}

func TestProcessAllocatesNothing(t *testing.T) {
	l := New(rate, 2)
	buf := sine(441, 2, 300, 0)
	if n := testing.AllocsPerRun(50, func() { l.Process(buf) }); n != 0 {
		t.Errorf("Process allocates %v times", n)
	}
}

func BenchmarkProcess(b *testing.B) {
	l := New(rate, 2)
	buf := sine(441, 2, 300, 0) // 10 ms
	b.ReportAllocs()
	for b.Loop() {
		l.Process(buf)
	}
}

func maxAbs(x []float32) float64 {
	var m float64
	for _, v := range x {
		m = max(m, math.Abs(float64(v)))
	}
	return m
}

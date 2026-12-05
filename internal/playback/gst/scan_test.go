//go:build linux || (cgo && (darwin || windows))

package gst

import (
	"math"
	"testing"
)

// part is a stretch of a synthetic track: a constant level, or a fade-out
// from it at dbPerSec when that is set.
type part struct {
	v        float32
	n        int
	dbPerSec float64
}

func steady(v float32, seconds float64) part { return part{v: v, n: int(seconds * Rate)} }

func quiet(seconds float64) part { return part{n: int(seconds * Rate)} }

func decay(v float32, dbPerSec, seconds float64) part {
	return part{v: v, n: int(seconds * Rate), dbPerSec: dbPerSec}
}

// song builds a lane from parts, both channels the same.
func song(parts ...part) *fakeLane {
	var d []float32
	for _, p := range parts {
		for i := range p.n {
			v := p.v
			if p.dbPerSec != 0 {
				v *= float32(math.Pow(10, -p.dbPerSec*float64(i)/Rate/20))
			}
			d = append(d, v, v)
		}
	}
	return &fakeLane{data: d, block: 700}
}

// lenOf is the frames in parts.
func lenOf(parts ...part) int64 {
	var n int
	for _, p := range parts {
		n += p.n
	}
	return int64(n)
}

// markOf returns the output frame and track position at which gen first plays.
func markOf(t *testing.T, m *mixer, gen uint64) (frame, pos int64) {
	t.Helper()
	for _, mk := range m.marks {
		if mk.gen == gen {
			return mk.frame, mk.pos
		}
	}
	t.Fatalf("track %d never played", gen)
	return 0, 0
}

func TestFadeGainsCurve(t *testing.T) {
	const steps = 1000
	if o, i := fadeGains(0); o != 1 || i != 0 {
		t.Errorf("start: out %v in %v, want 1 and 0", o, i)
	}
	if o, i := fadeGains(1); o != 0 || i != 1 {
		t.Errorf("end: out %v in %v, want 0 and 1", o, i)
	}
	po, pi := fadeGains(0)
	prevDrop := math.Inf(1)
	for k := 1; k <= steps; k++ {
		o, i := fadeGains(float64(k) / steps)
		if o > po || i < pi {
			t.Fatalf("x=%v: out %v (was %v), in %v (was %v): not monotonic", float64(k)/steps, o, po, i, pi)
		}
		if drop := po - o; drop > prevDrop+1e-12 {
			t.Fatalf("x=%v: the outgoing drop per step grew (%v after %v): it should slow down", float64(k)/steps, drop, prevDrop)
		} else {
			prevDrop = drop
		}
		if d := 10 * math.Log10(o*o+i*i); math.Abs(d) > 0.001 {
			t.Fatalf("x=%v: summed power %.4f dB, want constant", float64(k)/steps, d)
		}
		po, pi = o, i
	}
	for _, c := range []struct {
		x, maxDB float64 // the outgoing gain at x is at most maxDB
	}{{0.1, -1.7}, {0.3, -6}, {0.5, -11.9}, {0.9, -39.9}} {
		if o, _ := fadeGains(c.x); 20*math.Log10(o) > c.maxDB {
			t.Errorf("out at %v = %.1f dB, want at most %.1f: the outgoing song should drop into the background early", c.x, 20*math.Log10(o), c.maxDB)
		}
	}
}

// noise is uncorrelated noise of the given RMS in both channels.
func noise(seed uint64, rms float64, n int) *fakeLane {
	d := make([]float32, 2*n)
	for i := range d {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		d[i] = float32((float64(seed>>11)/float64(1<<53)*2 - 1) * rms * math.Sqrt(3))
	}
	return &fakeLane{data: d, block: 700}
}

func TestCrossfadePowerStaysConstant(t *testing.T) {
	const rms, secs, fade = 0.1, 4, 2 * Rate
	var m mixer
	m.load(&track{gen: 1, r: noise(1, rms, secs*Rate), length: secs * Rate})
	m.queue(&track{gen: 2, r: noise(2, rms, secs*Rate), length: secs * Rate}, fade)
	out := drain(t, &m, 1024)
	if got := len(out) / 2; got != 2*secs*Rate-fade {
		t.Fatalf("%d frames, want %d", got, 2*secs*Rate-fade)
	}
	start, _ := markOf(t, &m, 2)
	if start != secs*Rate-fade {
		t.Fatalf("the fade starts at %d, want %d", start, secs*Rate-fade)
	}
	const block = 4410 // 100 ms
	worst := 0.0
	for at := start; at+block <= start+fade; at += block {
		var sum float64
		for _, v := range out[2*at : 2*(at+block)] {
			sum += float64(v) * float64(v)
		}
		if d := 10 * math.Log10(sum/float64(2*block)/(rms*rms)); math.Abs(d) > math.Abs(worst) {
			worst = d
		}
	}
	if math.Abs(worst) > 1.5 {
		t.Fatalf("summed power strays %.2f dB from the steady level across the fade, want within 1.5 dB", worst)
	}
}

// crossfade runs song a into song b with the given fade and returns the
// mixer and what it wrote.
func crossfade(t *testing.T, a, b *fakeLane, fade int64) (*mixer, []float32) {
	t.Helper()
	m := new(mixer)
	m.load(&track{gen: 1, r: a, length: int64(len(a.data) / 2)})
	m.queue(&track{gen: 2, r: b, length: int64(len(b.data) / 2)}, fade)
	return m, drain(t, m, 1024)
}

func TestFadeLandsOnMusicNotOnSilence(t *testing.T) {
	// The first song's music ends at 3 s and 2 s of silence follow; the second
	// starts with 1 s of silence. A 1 s fade must overlap music with music.
	a := []part{steady(0.5, 3), quiet(2)}
	b := []part{quiet(1), steady(0.25, 3)}
	m, out := crossfade(t, song(a...), song(b...), Rate)
	frame, pos := markOf(t, m, 2)
	if frame != 2*Rate || pos != Rate {
		t.Fatalf("the second song plays from its frame %d at output frame %d, want its music (frame %d) at %d: the fade should end where the first song's music does", pos, frame, Rate, 2*Rate)
	}
	if got, want := int64(len(out)/2), int64(5*Rate); got != want {
		t.Errorf("%d frames, want %d (3 s of the first song, 2 s of the second after its silence)", got, want)
	}
	for i := int64(0); i < int64(len(out)/2); i++ {
		var want float64
		switch {
		case i < 2*Rate:
			want = 0.5
		case i < 3*Rate:
			o, in := fadeGains(float64(i-2*Rate) / Rate)
			want = 0.5*o + 0.25*in
		default:
			want = 0.25
		}
		if math.Abs(float64(out[2*i])-want) > 1e-4 {
			t.Fatalf("output frame %d = %v, want %v", i, out[2*i], want)
		}
	}
	if f := m.began; f == nil || !f.tail || !f.head || f.trimmed != 2*Rate || f.skipped != Rate || f.got != f.planned {
		t.Errorf("fade log = %+v, want an end trimmed by 2 s, a start skipped by 1 s, nothing shortened", f)
	}
}

func TestFadeLandsWhereTheFadeOutEnds(t *testing.T) {
	// 2 s of music, then a fade-out at 20 dB per second from 0.5 (-6 dBFS),
	// which is below -50 dBFS after 2.2 s, then silence. The fade ends there.
	a := []part{steady(0.5, 2), decay(0.5, 20, 2.5), quiet(1.5)}
	b := []part{steady(0.25, 3)}
	m, _ := crossfade(t, song(a...), song(b...), Rate)
	frame, _ := markOf(t, m, 2)
	want := int64((2 + 2.2 - 1) * Rate)
	if d := frame - want; d < -Rate/20 || d > Rate/20 {
		t.Errorf("the fade starts at output frame %d (%.2f s), want about %.2f s: one fade before the fade-out falls below -50 dBFS", frame, float64(frame)/Rate, float64(want)/Rate)
	}
	if nominal := lenOf(a...) - Rate; frame >= nominal-Rate {
		t.Errorf("the fade starts at %d, not earlier than the nominal %d", frame, nominal)
	}
}

func TestUnmeasuredEndKeepsNominalTiming(t *testing.T) {
	a, b := song(steady(0.5, 3), quiet(2)), song(quiet(1), steady(0.25, 3))
	a.nopoll, b.nopoll = true, true
	m, out := crossfade(t, a, b, Rate)
	frame, pos := markOf(t, m, 2)
	if frame != 4*Rate || pos != 0 {
		t.Errorf("the second song plays from %d at %d, want 0 at %d (nominal: one fade before the end)", pos, frame, 4*Rate)
	}
	if got, want := int64(len(out)/2), int64(8*Rate); got != want {
		t.Errorf("%d frames, want %d", got, want)
	}
	if f := m.began; f == nil || f.tail || f.head || f.trimmed != 0 || f.skipped != 0 {
		t.Errorf("fade log = %+v, want nothing measured", f)
	}
}

func TestFadeShortenedWhenQueuedLate(t *testing.T) {
	// The first song's music ends at 2 s, but the next is queued at 1.8 s:
	// the fade starts at once and is as long as what is left of the music.
	a, b := song(steady(0.5, 2), quiet(2)), song(steady(0.25, 3))
	var m mixer
	m.load(&track{gen: 1, r: a, length: lenOf(steady(0.5, 2), quiet(2))})
	buf := make([]float32, 2*1024)
	for m.out < 18*Rate/10 {
		n, _ := m.fill(buf)
		m.commit(n)
	}
	m.queue(&track{gen: 2, r: b, length: 3 * Rate}, Rate)
	drain(t, &m, 1024)
	f := m.began
	if f == nil || f.late <= 0 || f.got >= f.planned || f.got != f.planned-f.late {
		t.Fatalf("fade log = %+v, want a start past the planned one and a fade shortened by as much", f)
	}
	if end := m.marks[len(m.marks)-1]; end.gen != 2 {
		t.Fatalf("marks %+v: the second song never played", m.marks)
	}
}

func TestHeadSkipIsBoundedAndKeepsQuietIntros(t *testing.T) {
	for _, c := range []struct {
		name string
		head part
		skip int64 // frames of the second song skipped
	}{
		{"long silence", quiet(3), maxHeadSkip},
		{"silence", quiet(0.5), Rate / 2},
		{"below -60 dBFS", steady(0.0005, 0.5), Rate / 2},
		{"a quiet intro above -60 dBFS", steady(0.002, 0.5), 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, b := song(steady(0.5, 3)), song(c.head, steady(0.25, 3))
			m, _ := crossfade(t, a, b, Rate/2)
			if _, pos := markOf(t, m, 2); pos != c.skip {
				t.Errorf("the second song starts at its frame %d, want %d", pos, c.skip)
			}
		})
	}
}

func TestGaplessReadsNothingAhead(t *testing.T) {
	a, b := song(steady(0.5, 1), quiet(1)), song(quiet(1), steady(0.25, 1))
	m, out := crossfade(t, a, b, 0)
	if a.polls != 0 || b.polls != 0 {
		t.Errorf("a gapless join read ahead (%d and %d polls)", a.polls, b.polls)
	}
	if got, want := int64(len(out)/2), int64(4*Rate); got != want {
		t.Errorf("%d frames, want %d: both songs whole", got, want)
	}
	if frame, pos := markOf(t, m, 2); frame != 2*Rate || pos != 0 {
		t.Errorf("the second song plays from %d at %d, want 0 at %d", pos, frame, 2*Rate)
	}
}

func TestNothingIsReadAheadBeforeItIsDue(t *testing.T) {
	a, b := constant(0.5, 40*Rate), constant(0.25, 4*Rate)
	var m mixer
	m.load(&track{gen: 1, r: a, length: 40 * Rate})
	m.queue(&track{gen: 2, r: b, length: 4 * Rate}, Rate)
	m.fill(make([]float32, 2*1024))
	if a.polls != 0 {
		t.Errorf("the end of a 40 s song was read ahead at its start (%d polls)", a.polls)
	}
	if b.polls == 0 {
		t.Errorf("the start of the next song was not read ahead")
	}
}

func TestReadAheadPlaysBackUnchanged(t *testing.T) {
	const la, fade = 100000, 1000
	var m mixer
	m.load(&track{gen: 1, r: ramp(0, la), length: la})
	m.queue(&track{gen: 2, r: constant(1, 5000), length: 5000}, fade)
	out := drain(t, &m, 700)
	for i := range la - fade {
		if out[2*i] != float32(i) || out[2*i+1] != -float32(i) {
			t.Fatalf("frame %d = %v,%v: read-ahead changed the audio", i, out[2*i], out[2*i+1])
		}
	}
}

func TestTailScanCountsFramesPlayedBeforeItCouldStart(t *testing.T) {
	// The first read-ahead finds nothing (the decoder has not delivered) and
	// the mixer plays a block straight from the lane; the scan then goes on
	// from where the track is, and still ends the fade at 3 s.
	a, b := song(steady(0.5, 3), quiet(2)), song(steady(0.25, 3))
	a.nopoll = true
	var m mixer
	m.load(&track{gen: 1, r: a, length: 5 * Rate})
	m.queue(&track{gen: 2, r: b, length: 3 * Rate}, Rate)
	n, _ := m.fill(make([]float32, 2*1024))
	m.commit(n)
	a.nopoll = false
	drain(t, &m, 1024)
	// The windows start where the scan did, so the end is rounded up to one.
	if frame, _ := markOf(t, &m, 2); frame < 2*Rate || frame >= 2*Rate+scanWindow {
		t.Errorf("the fade starts at output frame %d, want %d to %d: the frames played before the scan count", frame, 2*Rate, 2*Rate+scanWindow)
	}
}

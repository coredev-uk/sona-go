//go:build linux || (cgo && (darwin || windows))

package gst

import (
	"math"
	"time"
)

// Read-ahead. A crossfade should overlap music, not the silence or the
// last, inaudible whisper of a fade-out that a song's end carries, and the
// next song should not start with seconds of nothing. Neither is in
// Apple's metadata (the catalog and the HLS playlists carry no timing but
// the duration), so the mixer reads it off the decoded audio: while a
// crossfade is due it pulls the end of the current track and the start of
// the next out of their lanes into a buffer of its own (a track's ahead),
// measures them in windows of scanWindow frames and plays from there. The
// lanes' decoded audio is what the child holds anyway; nothing leaves it.

const (
	// scanWindow is the measurement window: 20 ms, the length the band
	// meter uses.
	scanWindow = Rate / 50
	// tailFloor2 and headFloor2 are the mean power (full scale = 1) a
	// window must exceed to count as music: -50 dBFS at the end of a track,
	// where a fade-out's last whisper is not worth overlapping, and -60
	// dBFS at the start, where a quiet intro is.
	tailFloor2 = 1e-5
	headFloor2 = 1e-6
	// maxHeadSkip bounds the silence skipped at the start of a track that
	// is faded into; maxTailTrim how much of the end a track's silence may
	// cut from its crossfade window.
	maxHeadSkip = 2 * Rate
	maxTailTrim = 10 * Rate
	// scanMargin is read ahead of what a crossfade needs, so that the
	// measurement is done before the fade could start.
	scanMargin = 2 * Rate
	// A call of the mixer reads ahead at most scanBudget frames and for at
	// most scanTime, so the output's own fill is never starved.
	scanBudget = Rate
	scanTime   = 3 * time.Millisecond
)

// fifo is decoded frames (interleaved) read ahead of their playback.
type fifo struct {
	buf []float32
	off int
}

func (q *fifo) frames() int { return (len(q.buf) - q.off) / Channels }

// view returns the first n frames; valid until the next push.
func (q *fifo) view(n int) []float32 { return q.buf[q.off : q.off+n*Channels] }

func (q *fifo) push(f []float32) {
	if q.off > 0 && cap(q.buf)-len(q.buf) < len(f) {
		q.buf = q.buf[:copy(q.buf, q.buf[q.off:])]
		q.off = 0
	}
	q.buf = append(q.buf, f...)
}

func (q *fifo) drop(n int) {
	q.off += n * Channels
	if q.off >= len(q.buf) {
		q.buf, q.off = q.buf[:0], 0
	}
}

// powerWindow measures consecutive windows of scanWindow frames of a stream.
type powerWindow struct {
	sum float64 // sum of squares so far
	n   int     // frames in it so far
	pos int64   // frames fed in all
}

// add feeds f; each reports every window completed: its frames
// [start, end) and its mean power per sample.
func (w *powerWindow) add(f []float32, each func(start, end int64, power float64)) {
	for len(f) > 0 {
		k := min(len(f)/Channels, scanWindow-w.n)
		for _, s := range f[:k*Channels] {
			w.sum += float64(s) * float64(s)
		}
		w.n += k
		w.pos += int64(k)
		f = f[k*Channels:]
		if w.n == scanWindow {
			w.flush(each)
		}
	}
}

// seek moves the stream to frame pos, dropping the window so far: the
// frames between were not fed.
func (w *powerWindow) seek(pos int64) { w.sum, w.n, w.pos = 0, 0, pos }

// flush reports the window so far (a partial one at a track's end).
func (w *powerWindow) flush(each func(start, end int64, power float64)) {
	if w.n > 0 {
		each(w.pos-int64(w.n), w.pos, w.sum/float64(w.n*Channels))
	}
	w.sum, w.n = 0, 0
}

// tailScan is what the mixer knows of where a track's music ends.
type tailScan struct {
	started bool
	known   bool  // the lane ended: loud and total are final
	loud    int64 // end of the last window above tailFloor2 (frames from the track's start)
	total   int64 // frames the lane delivered, when known
	w       powerWindow
}

// headScan is what the mixer knows of how long a track's music takes to
// start.
type headScan struct {
	done bool
	skip int64 // frames of silence before the music (at most maxHeadSkip), when done
	w    powerWindow
}

// peek is pcmReader.peek, served from the read-ahead first.
func (t *track) peek(max int) ([]float32, bool) {
	if n := t.ahead.frames(); n > 0 {
		return t.ahead.view(min(max, n)), false
	}
	if t.aheadEOS {
		return nil, true
	}
	return t.r.peek(max)
}

// advance consumes n frames of the last peek.
func (t *track) advance(n int) {
	if t.ahead.frames() > 0 {
		t.ahead.drop(n)
		return
	}
	t.r.advance(n)
}

// take moves what the lane has decoded (up to budget frames, within the
// deadline) into the read-ahead and measures it with w; it reports whether
// the lane has ended (the last partial window is then measured too).
func (t *track) take(budget int, deadline time.Time, w *powerWindow, each func(start, end int64, power float64)) (ended bool) {
	for budget > 0 && time.Now().Before(deadline) {
		f, eos := t.r.poll(budget)
		if eos {
			w.flush(each)
			t.aheadEOS = true
			return true
		}
		if len(f) == 0 {
			return false
		}
		k := len(f) / Channels
		t.ahead.push(f)
		t.r.advance(k)
		w.add(f, each)
		budget -= k
	}
	return false
}

// scanTail reads the track's end ahead until the lane ends, to find where
// its music does. The frames before the first read count as music.
func (t *track) scanTail(budget int, deadline time.Time) {
	s := &t.tail
	if s.started && s.known {
		return
	}
	each := func(_, end int64, power float64) {
		if power > tailFloor2 {
			s.loud = end
		}
	}
	if !s.started {
		s.started = true
		s.loud = t.read
		s.w.pos = t.read
		if n := t.ahead.frames(); n > 0 { // what the head scan took
			s.w.add(t.ahead.view(n), each)
		}
	}
	if pos := t.read + int64(t.ahead.frames()); s.w.pos != pos {
		// The track played on from its lane while nothing could be read
		// ahead: those frames were not measured, and count as music.
		s.w.seek(pos)
		s.loud = pos
	}
	if t.aheadEOS { // the head scan reached the end
		s.w.flush(each)
		s.known, s.total = true, s.w.pos
		return
	}
	if t.take(budget, deadline, &s.w, each) {
		s.known, s.total = true, s.w.pos
	}
}

// scanHead reads the track's start ahead until the first window of music
// (or maxHeadSkip of silence, or the track's end).
func (t *track) scanHead(budget int, deadline time.Time) {
	s := &t.head
	if s.done {
		return
	}
	each := func(start, end int64, power float64) {
		switch {
		case s.done:
		case power > headFloor2:
			s.skip, s.done = start, true
		case end >= maxHeadSkip:
			s.skip, s.done = maxHeadSkip, true
		}
	}
	if pos := t.read + int64(t.ahead.frames()); s.w.pos != pos {
		s.w.seek(pos)
	}
	if t.take(budget, deadline, &s.w, each) && !s.done {
		s.done = true // silent to the end: nothing to skip to
	}
}

// end is the frame of the track (from its start, as read counts) where
// its music ends, for a crossfade of fade frames: the lane's last window
// above tailFloor2 once it is known, never more than maxTailTrim before
// the end and never before one fade has played; else the nominal length.
func (t *track) end(fade int64) int64 {
	if !t.tail.known {
		return t.length
	}
	e := max(t.tail.loud, t.tail.total-maxTailTrim, min(t.tail.total, fade))
	return min(e, t.tail.total)
}

// fadeGains returns the gain of the outgoing and the incoming track at
// position x (0..1) of a crossfade. The outgoing track falls as (1-x)²: it
// drops into the background at once (-1.8 dB at 10 %, -6.2 dB at 30 %,
// -12 dB at the middle) and slows as it goes, down to -40 dB at 90 % and
// lingering there until the cut. The incoming track takes the power the
// outgoing one leaves, sqrt(1 - out²), so for material that is not
// correlated the sum of powers is constant (in² + out² = 1) whatever the
// shape: the fade has no dip or bump.
func fadeGains(x float64) (out, in float64) {
	u := 1 - x
	out = u * u
	return out, math.Sqrt(max(1-out*out, 0))
}

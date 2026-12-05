//go:build cgo && darwin

package gst

import (
	_ "embed"
	"os"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// sine51 is 32 frames (0.7 s) of a 440 Hz sine in 5.1 as E-AC-3: a raw
// stream of syncframes, 448 kbit/s at 48 kHz (testdata, made with
// audiotestsrc ! avenc_eac3 ! ac3parse). It is synthetic.
//
//go:embed testdata/sine-5.1.ec3
var sine51 []byte

// eac3Frames splits a raw E-AC-3 stream into its syncframes (ETSI TS 102 366
// annex E: 0x0B77, strmtyp(2) substreamid(3) frmsiz(11), the frame being
// (frmsiz+1)*2 bytes), each of 1536 samples.
func eac3Frames(t *testing.T, b []byte) [][]byte {
	t.Helper()
	var out [][]byte
	for len(b) > 0 {
		if len(b) < 4 || b[0] != 0x0b || b[1] != 0x77 {
			t.Fatalf("no syncword at %d bytes from the end", len(b))
		}
		n := (int(b[2]&0x07)<<8 | int(b[3]) + 1) * 2
		if n > len(b) {
			t.Fatalf("a frame of %d bytes, %d left", n, len(b))
		}
		out = append(out, b[:n])
		b = b[n:]
	}
	return out
}

const eac3Frame = 1536 * time.Second / 48000 // 32 ms

func TestEAC3FixtureSplits(t *testing.T) {
	if fr := eac3Frames(t, sine51); len(fr) != 32 {
		t.Fatalf("%d frames, want 32", len(fr))
	}
}

// The meter decodes the E-AC-3 stream itself (the renderer's output is out
// of reach) and measures a mono fold of the 5.1 bed: windows of band loudness
// that start at the track's start, whole and valid, and that show the
// 440 Hz tone in the mids, not the highs.
func TestSurroundMeterDecodesTheBed(t *testing.T) {
	if err := Init(); err != nil {
		t.Skip(err)
	}
	if !Have("avdec_eac3") {
		t.Skip("no avdec_eac3 in this GStreamer")
	}
	m, ch := newMeter(true)
	id := registerMeter(m)
	defer meters.Delete(id)
	st := SurroundStream{Rate: 48000, Channels: 6}
	start := 10 * time.Second // a seek: positions are the track's, not the decoder's
	d, err := newMeterDecoder(id, st, start)
	if err != nil {
		t.Fatal(err)
	}
	defer d.free()
	for i, f := range eac3Frames(t, sine51) {
		d.push(f, start+time.Duration(i)*eac3Frame, eac3Frame)
	}
	d.end()
	d.run(true)

	var got []levels.Batch
	deadline := time.After(10 * time.Second)
	for windows := 0; windows < 20; {
		select {
		case b := <-ch:
			got = append(got, b)
			windows += b.Windows()
		case <-deadline:
			t.Fatalf("%d batches, %d windows in 10 s", len(got), windows)
		}
	}
	first := got[0]
	if !first.Valid() || first.Start < start-eac3Frame || first.Start > start+4*eac3Frame {
		t.Fatalf("first batch %+v: want a valid one starting about %v", first, start)
	}
	var mids, highs int
	for _, b := range got {
		if !b.Valid() {
			t.Fatalf("an invalid batch %+v", b)
		}
		for w := 0; w < b.Windows(); w++ {
			mids += int(b.Levels[w*levels.NBands+1])
			highs += int(b.Levels[w*levels.NBands+2])
		}
	}
	if mids == 0 {
		t.Errorf("the 440 Hz tone is silent in the mids: %v", got)
	}
}

// The renderer takes the stream: gated, because it builds an
// AVSampleBufferAudioRenderer on the system's audio. It plays nothing (the
// clock never runs: the tests never call Play) but is not the sort of thing a
// test machine without an audio device should be made to do.
func TestSurroundRendererAcceptsEAC3(t *testing.T) {
	if os.Getenv("SONA_TEST_AVRENDERER") != "1" {
		t.Skip("set SONA_TEST_AVRENDERER=1 to build an AVSampleBufferAudioRenderer (it stays paused: no sound)")
	}
	p, err := NewSurround(Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Load(1, SurroundStream{Rate: 48000, Channels: 6}, 0); err != nil {
		t.Fatal(err)
	}
	for i, f := range eac3Frames(t, sine51) {
		b := Alloc(len(f))
		copy(b.Data, f)
		if err := p.Push(1, b, len(f), time.Duration(i)*eac3Frame, eac3Frame); err != nil {
			t.Fatal(err)
		}
	}
	if q := p.Queued(1); q < 600*time.Millisecond {
		t.Errorf("queued %v, want about 700 ms", q)
	}
	if _, pos, ok := p.Position(); !ok || pos != 0 {
		t.Errorf("position %v, %v: the clock must be parked at the start", pos, ok)
	}
	select {
	case ev := <-p.Events():
		t.Fatalf("the renderer reported %+v", ev)
	case <-time.After(1500 * time.Millisecond):
	}
	// A new track flushes the old one: pushes for it are stale.
	if err := p.Load(2, SurroundStream{Rate: 48000, Channels: 6}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	b := Alloc(4)
	if err := p.Push(1, b, 4, 0, eac3Frame); err != ErrStale {
		t.Errorf("a push for the old track: %v, want ErrStale", err)
	}
}

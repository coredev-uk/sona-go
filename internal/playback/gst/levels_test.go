//go:build linux || (cgo && (darwin || windows))

package gst

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// gather collects the batches ch delivers until it closes.
type gather struct {
	mu   sync.Mutex
	got  []levels.Batch
	done chan struct{}
}

func collect(ch <-chan levels.Batch) *gather {
	g := &gather{done: make(chan struct{})}
	go func() {
		defer close(g.done)
		for b := range ch {
			g.mu.Lock()
			g.got = append(g.got, b)
			g.mu.Unlock()
		}
	}()
	return g
}

func (g *gather) batches() []levels.Batch {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]levels.Batch(nil), g.got...)
}

// ofTrack is the batches of one track generation, in order.
func ofTrack(bs []levels.Batch, gen uint64) (out []levels.Batch) {
	for _, b := range bs {
		if b.Track == gen {
			out = append(out, b)
		}
	}
	return out
}

// window i of the batches (counting from their first).
func window(bs []levels.Batch, i int) levels.Levels {
	for _, b := range bs {
		if i < b.Windows() {
			var l levels.Levels
			for k := range levels.NBands {
				l[k] = float32(b.Levels[i*levels.NBands+k]) / 255
			}
			return l
		}
		i -= b.Windows()
	}
	return levels.Levels{}
}

func count(bs []levels.Batch) (n int) {
	for _, b := range bs {
		n += b.Windows()
	}
	return n
}

// contiguous checks that each batch starts where the one before ended.
func contiguous(t *testing.T, bs []levels.Batch) {
	t.Helper()
	for i := 1; i < len(bs); i++ {
		if d := bs[i].Start - bs[i-1].End(); d < -time.Millisecond || d > time.Millisecond {
			t.Errorf("batch %d starts at %v, the one before ended at %v", i, bs[i].Start, bs[i-1].End())
			return
		}
	}
}

func newMetered(t *testing.T) *Pipeline {
	t.Helper()
	if !Have("avdec_aac") && !Have("fdkaacdec") && !Have("faad") {
		t.Skip("no AAC decoder installed")
	}
	p, err := New(Options{Sink: "fakesink", Levels: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// Without Options.Levels nothing is measured, and there is nothing to read.
func TestLevelsAreOffByDefault(t *testing.T) {
	p := newTest(t, 0)
	if p.Levels() != nil {
		t.Error("an output that was not asked to measure delivers levels")
	}
}

// Two tracks played gapless: the batches carry each track's own position
// (from 0) and generation, run on without a gap over the join, and measure the
// 440 Hz sine the tracks hold: the mids stand high, the highs at nothing.
func TestPipelineLevelsFollowEachTrackGapless(t *testing.T) {
	p := newMetered(t)
	g := collect(p.Levels())
	tr := Track{Caps: testCaps, Priming: testPriming, Duration: trackDur}
	tr.Gen = 1
	p.Load(tr)
	tr.Gen = 2
	if err := p.Queue(tr, 0); err != nil {
		t.Fatal(err)
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	playOut(t, p, 1, 2)
	time.Sleep(100 * time.Millisecond)
	bs := g.batches()
	for gen := uint64(1); gen <= 2; gen++ {
		tb := ofTrack(bs, gen)
		if len(tb) == 0 {
			t.Fatalf("no levels of track %d", gen)
		}
		if tb[0].Start != 0 || tb[0].Step != levels.Window {
			t.Errorf("track %d: first batch at %v step %v, want 0 and %v", gen, tb[0].Start, tb[0].Step, levels.Window)
		}
		contiguous(t, tb)
		if n := count(tb); n < 48 || n > 51 { // a second of 20 ms windows
			t.Errorf("track %d: %d windows, want about 50", gen, n)
		}
		// The sine lies in the mids: they stand half way up (a steady sound),
		// the bass, which the 250 Hz crossover lets some of through (it falls
		// 24 dB an octave), clearly below, the highs at nothing.
		if l := window(tb, 30); l[levels.Mid] < 0.45 || l[levels.Bass] > l[levels.Mid]-0.15 || l[levels.High] > 0.1 {
			t.Errorf("track %d: a 440 Hz sine measured as %v", gen, l)
		}
	}
}

// A crossfade is stamped with the track heard in it: the old track's windows
// stop where the fade begins, the new track's begin at 0 from there.
func TestPipelineLevelsSwitchTrackWhereTheCrossfadeBegins(t *testing.T) {
	p := newMetered(t)
	g := collect(p.Levels())
	tr := Track{Caps: testCaps, Priming: testPriming, Duration: trackDur}
	tr.Gen = 1
	p.Load(tr)
	tr.Gen = 2
	fade := 400 * time.Millisecond
	if err := p.Queue(tr, fade); err != nil {
		t.Fatal(err)
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	playOut(t, p, 1, 2)
	time.Sleep(100 * time.Millisecond)
	bs := g.batches()
	one, two := ofTrack(bs, 1), ofTrack(bs, 2)
	if len(one) == 0 || len(two) == 0 {
		t.Fatalf("batches of track 1 %d, of track 2 %d", len(one), len(two))
	}
	if end, want := one[len(one)-1].End(), trackDur-fade; end < want-2*levels.Window || end > want+2*levels.Window {
		t.Errorf("track 1 is measured up to %v, want about %v where the fade begins", end, want)
	}
	if two[0].Start != 0 {
		t.Errorf("track 2 starts at %v, want 0", two[0].Start)
	}
	if end := two[len(two)-1].End(); end < trackDur-2*levels.Window || end > trackDur+2*levels.Window {
		t.Errorf("track 2 is measured up to %v, want about %v", end, trackDur)
	}
}

// A seek (a new generation from a position) is measured from that position.
func TestPipelineLevelsStartAtASeek(t *testing.T) {
	p := newMetered(t)
	g := collect(p.Levels())
	frames := testFrames(t)
	target := 2 * time.Second
	p.Load(Track{Gen: 1, Caps: testCaps, Start: target})
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	if err := push(t, p, 1, frames, int(1500*time.Millisecond/frameDur), len(frames)); err != nil {
		t.Fatal(err)
	}
	if err := p.EndOfStream(1); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, p, EventEOS, 6*time.Second)
	time.Sleep(100 * time.Millisecond)
	tb := ofTrack(g.batches(), 1)
	if len(tb) == 0 {
		t.Fatal("no levels")
	}
	if d := tb[0].Start - target; d < 0 || d > 2*levels.Window {
		t.Errorf("measured from %v, want from the seek's %v", tb[0].Start, target)
	}
	contiguous(t, tb)
}

// Closing the pipeline ends the stream of levels.
func TestPipelineLevelsEndWithClose(t *testing.T) {
	p := newMetered(t)
	g := collect(p.Levels())
	p.Close()
	select {
	case <-g.done:
	case <-time.After(3 * time.Second):
		t.Fatal("the levels channel is still open after Close")
	}
}

// An upload plays through the file lane (decodebin, no PCM in Go): its
// buffers are measured as they pass, stamped with the position in the file,
// whatever format the decoder produced.
func TestFilePipelineLevels(t *testing.T) {
	for _, file := range []string{"sine2s.mp3", "sine2s.m4a", "sine2s-alac.m4a"} {
		t.Run(file, func(t *testing.T) {
			data, err := os.ReadFile("testdata/" + file)
			if err != nil {
				t.Fatal(err)
			}
			p, err := NewFile(Options{Sink: "fakesink", Levels: true}, int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			g := collect(p.Levels())
			if err := p.Feed(0, data); err != nil {
				t.Fatal(err)
			}
			p.Complete()
			if err := p.Pause(); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				if _, ok := p.Duration(); ok {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("never prerolled")
				}
			}
			if err := p.Play(); err != nil {
				t.Fatal(err)
			}
			deadline := time.After(6 * time.Second)
		wait:
			for {
				select {
				case ev := <-p.Events():
					if ev.Kind == EventError {
						t.Fatal(ev.Err)
					}
					if ev.Kind == EventEOS {
						break wait
					}
				case <-deadline:
					t.Fatal("no end of stream")
				}
			}
			p.Close()
			<-g.done
			bs := g.batches()
			if len(bs) == 0 {
				t.Fatal("no levels")
			}
			for _, b := range bs {
				if b.Track != 0 || !b.Valid() {
					t.Fatalf("batch %+v", b)
				}
			}
			contiguous(t, bs)
			if n := count(bs); n < 85 || n > 112 { // two seconds of 20 ms windows, give or take the codec's padding
				t.Errorf("%d windows, want about 100", n)
			}
			if bs[0].Start > 100*time.Millisecond {
				t.Errorf("starts at %v, want the start of the file", bs[0].Start)
			}
			// The file's sine lies in the mids (with some bass, below the 250 Hz
			// crossover's edge) and has no highs; a steady sound stands half way
			// up its bar (levels' minSpan).
			if l := window(bs, count(bs)/2); l[levels.Mid] < 0.4 || l[levels.Bass] >= l[levels.Mid] || l[levels.High] > 0.05 {
				t.Errorf("the file's sine measured as %v", l)
			}
		})
	}
}

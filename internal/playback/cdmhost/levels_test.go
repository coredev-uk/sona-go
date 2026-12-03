//go:build linux || (cgo && (darwin || windows))

package cdmhost

import (
	"bytes"
	"context"
	"encoding/gob"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/gst"
	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// A batch of levels is a frame of its own and survives the pipe's encoding;
// a request for them is a flag of opInit.
func TestLevelsFrameRoundTrip(t *testing.T) {
	in := frame{Levels: &levels.Batch{Track: 7, Start: 1500 * time.Millisecond, Step: levels.Window, Levels: []byte{1, 2, 3, 250, 251, 252}}}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(in); err != nil {
		t.Fatal(err)
	}
	var out frame
	if err := gob.NewDecoder(&buf).Decode(&out); err != nil {
		t.Fatal(err)
	}
	got := out.Levels
	if got == nil || out.Reply != nil || out.Event != nil || out.Video != nil ||
		got.Track != 7 || got.Start != 1500*time.Millisecond || got.Step != levels.Window || !bytes.Equal(got.Levels, in.Levels.Levels) || !got.Valid() {
		t.Fatalf("round trip: %+v", out)
	}

	buf.Reset()
	if err := gob.NewEncoder(&buf).Encode(request{ID: 1, Op: opInit, Levels: true}); err != nil {
		t.Fatal(err)
	}
	var req request
	if err := gob.NewDecoder(&buf).Decode(&req); err != nil || !req.Levels || req.Op != opInit {
		t.Fatalf("request round trip: %+v %v", req, err)
	}
}

// levelServer is the child's handler in-process, with the levels it sends
// delivered on a channel (it sends them only when on).
func levelServer(t *testing.T, on bool) (*server, <-chan Event, <-chan levels.Batch) {
	t.Helper()
	r, w := io.Pipe()
	s := &server{
		log:    slog.New(slog.DiscardHandler),
		enc:    gob.NewEncoder(w),
		volume: 1,
		sink:   "fakesink",
		levels: on,
		quit:   make(chan struct{}),
	}
	events := make(chan Event, 64)
	batches := make(chan levels.Batch, 1024)
	go func() {
		dec := gob.NewDecoder(r)
		for {
			var f frame
			if dec.Decode(&f) != nil {
				return
			}
			switch {
			case f.Event != nil:
				events <- *f.Event
			case f.Levels != nil:
				batches <- *f.Levels
			}
		}
	}()
	go s.monitor()
	t.Cleanup(func() {
		close(s.quit)
		s.shutdown()
		_ = w.Close()
	})
	return s, events, batches
}

// drain returns the batches received so far.
func drain(ch <-chan levels.Batch) (out []levels.Batch) {
	for {
		select {
		case b := <-ch:
			out = append(out, b)
		default:
			return out
		}
	}
}

func windowsOf(bs []levels.Batch) (n int) {
	for _, b := range bs {
		n += b.Windows()
	}
	return n
}

// at is window i of the batches, counting from their first.
func at(bs []levels.Batch, i int) (l levels.Levels) {
	for _, b := range bs {
		if i < b.Windows() {
			for k := range levels.NBands {
				l[k] = float32(b.Levels[i*levels.NBands+k]) / 255
			}
			return l
		}
		i -= b.Windows()
	}
	return l
}

func tracked(bs []levels.Batch, track uint64) (out []levels.Batch) {
	for _, b := range bs {
		if b.Track == track {
			out = append(out, b)
		}
	}
	return out
}

// An upload plays through the file lane: the child measures it as it
// decodes and sends batches of the track it is, from the file's own
// timeline; a seek (a new generation) carries on in the new one from where it
// lands.
func TestUploadLevelsAreSentForTheTrack(t *testing.T) {
	if !gst.Have("decodebin") {
		t.Skip("decodebin not installed")
	}
	data, err := os.ReadFile(filepath.Join("..", "gst", "testdata", "sine2s.m4a"))
	if err != nil {
		t.Fatal(err)
	}
	s, events, batches := levelServer(t, true)
	s.must(t, request{Op: opLoadFile, Track: 1, Size: int64(len(data))})
	s.must(t, request{Op: opFileData, Track: 1, Data: data})
	s.must(t, request{Op: opFileEnd, Track: 1})
	s.must(t, request{Op: opPlay})
	waitChildEvent(t, events, EventStarted, 1, 5*time.Second)
	time.Sleep(600 * time.Millisecond)
	first := drain(batches)
	if len(first) == 0 {
		t.Fatal("no levels from an upload that plays")
	}
	for _, b := range first {
		if b.Track != 1 || !b.Valid() {
			t.Fatalf("batch %+v, want track 1", b)
		}
	}
	if first[0].Start > 100*time.Millisecond {
		t.Errorf("levels begin at %v, want the start of the file", first[0].Start)
	}
	if l := at(first, windowsOf(first)/2); l[levels.Mid] < 0.9 || l[levels.High] > 0.05 {
		t.Errorf("the upload's sine measured as %v", l)
	}

	s.must(t, request{Op: opLoad, Track: 2, Start: time.Second})
	waitChildEvent(t, events, EventStarted, 2, 3*time.Second)
	waitChildEvent(t, events, EventEnded, 2, 3*time.Second)
	time.Sleep(100 * time.Millisecond)
	// Batches still on their way when the seek came belong to the same file,
	// at positions that are valid whatever generation they carry; the seek's
	// own begin at its target.
	two := tracked(drain(batches), 2)
	var seek bool
	for _, b := range two {
		if d := b.Start - time.Second; d > -50*time.Millisecond && d < 300*time.Millisecond {
			seek = true
		}
	}
	if !seek {
		t.Errorf("no levels begin at the seek's 1 s: %+v", two)
	}
}

// A clear track through the CDM pipeline's lane (the previews' path), as the
// output plays it: stamped with the generation and the track's position.
func TestPipelineLevelsAreSentForTheTrack(t *testing.T) {
	if !gst.Have("avdec_aac") && !gst.Have("fdkaacdec") && !gst.Have("faad") {
		t.Skip("no AAC decoder installed")
	}
	s, events, batches := levelServer(t, true)
	frames := sineFrames(t)[:130] // ~3 s
	s.must(t, request{Op: opLoad, Track: 1, Data: clearInit()})
	s.must(t, request{Op: opPlay})
	var scratch feedScratch
	for i := 0; i < len(frames); i += 43 {
		if err := s.feed(request{Op: opFeed, Track: 1, Data: fragment(uint64(i)*1024, frames[i:min(i+43, len(frames))])}, &scratch); err != nil {
			t.Fatal(err)
		}
	}
	s.must(t, request{Op: opEnd, Track: 1})
	waitChildEvent(t, events, EventEnded, 1, 6*time.Second)
	time.Sleep(100 * time.Millisecond)
	bs := drain(batches)
	if len(bs) == 0 {
		t.Fatal("no levels")
	}
	for i, b := range bs {
		if b.Track != 1 || !b.Valid() || (i > 0 && b.Start != bs[i-1].End()) {
			t.Fatalf("batch %d: %+v, want track 1 following the one before", i, b)
		}
	}
	if bs[0].Start != 0 {
		t.Errorf("levels begin at %v, want 0", bs[0].Start)
	}
	if n := windowsOf(bs); n < 140 || n > 152 { // ~3 s of 20 ms windows
		t.Errorf("%d windows, want about 150", n)
	}
	if l := at(bs, 75); l[levels.Mid] < 0.75 || l[levels.High] > 0.1 {
		t.Errorf("the track's 440 Hz sine measured as %v", l)
	}
}

// Without the parent's request the child measures nothing and sends nothing.
func TestNoLevelsUnlessAskedFor(t *testing.T) {
	if !gst.Have("decodebin") {
		t.Skip("decodebin not installed")
	}
	data, err := os.ReadFile(filepath.Join("..", "gst", "testdata", "sine2s.m4a"))
	if err != nil {
		t.Fatal(err)
	}
	s, events, batches := levelServer(t, false)
	s.must(t, request{Op: opLoadFile, Track: 1, Size: int64(len(data))})
	s.must(t, request{Op: opFileData, Track: 1, Data: data})
	s.must(t, request{Op: opFileEnd, Track: 1})
	s.must(t, request{Op: opPlay})
	waitChildEvent(t, events, EventEnded, 1, 6*time.Second)
	time.Sleep(100 * time.Millisecond)
	if bs := drain(batches); len(bs) != 0 {
		t.Errorf("%d batches of levels without a request", len(bs))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file != nil && s.file.Levels() != nil {
		t.Error("the file pipeline measures without a request")
	}
}

// Through the real child and its pipe: Options.OnLevels asks for the levels
// of a clear track and gets valid batches of it.
func TestHostDeliversLevels(t *testing.T) {
	if !gst.Have("avdec_aac") && !gst.Have("fdkaacdec") && !gst.Have("faad") {
		t.Skip("no AAC decoder installed")
	}
	var mu sync.Mutex
	var got []levels.Batch
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	h, err := Start(ctx, Options{Clear: true, Sink: "fakesink", OnLevels: func(b levels.Batch) {
		mu.Lock()
		got = append(got, b)
		mu.Unlock()
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	frames := sineFrames(t)[:86] // ~2 s
	if err := h.Load(ctx, 1, Media{Init: clearInit()}, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.Play(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(frames); i += 43 {
		if err := h.Feed(ctx, 1, fragment(uint64(i)*1024, frames[i:min(i+43, len(frames))])); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.EndOfTrack(ctx, 1); err != nil {
		t.Fatal(err)
	}
	waitHostEvent(t, h, EventEnded, 1, 6*time.Second)
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if n := windowsOf(got); n < 90 {
		t.Fatalf("%d windows reached the parent, want about 100", n)
	}
	for _, b := range got {
		if b.Track != 1 || !b.Valid() {
			t.Fatalf("batch %+v", b)
		}
	}
}

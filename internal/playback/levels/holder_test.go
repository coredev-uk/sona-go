package levels

import (
	"sync"
	"testing"
	"time"
)

// batch is n windows of step Window from start, window i holding v+i in
// every band.
func batch(track uint64, start time.Duration, n int, v byte) Batch {
	lv := make([]byte, 0, n*NBands)
	for i := range n {
		for range NBands {
			lv = append(lv, v+byte(i))
		}
	}
	return Batch{Track: track, Start: start, Step: Window, Levels: lv}
}

func want(t *testing.T, h *Holder, id string, pos time.Duration, level float32) {
	t.Helper()
	l, ok := h.At(id, pos)
	if !ok {
		t.Fatalf("At(%q, %v): no levels, want %.3f", id, pos, level)
	}
	if d := l[Bass] - level; d > 0.002 || d < -0.002 {
		t.Fatalf("At(%q, %v) = %v, want %.3f", id, pos, l, level)
	}
}

func none(t *testing.T, h *Holder, id string, pos time.Duration) {
	t.Helper()
	if l, ok := h.At(id, pos); ok {
		t.Fatalf("At(%q, %v) = %v, want none", id, pos, l)
	}
}

// The levels are picked by the position, window by window, blended towards
// the next.
func TestHolderPicksTheWindowOfThePosition(t *testing.T) {
	h := NewHolder()
	h.Name(1, "a")
	h.Put(batch(1, time.Second, 4, 100)) // 100, 101, 102, 103 at 1.00, 1.02, 1.04, 1.06 s
	want(t, h, "a", time.Second, 100.0/255)
	want(t, h, "a", time.Second+10*time.Millisecond, 100.5/255) // halfway to the next
	want(t, h, "a", time.Second+20*time.Millisecond, 101.0/255)
	want(t, h, "a", time.Second+79*time.Millisecond, 103.0/255) // the last window has no next
	none(t, h, "a", time.Second-time.Millisecond)               // before what was kept
}

// Levels are of their item: another item, or none known, gets none.
func TestHolderAnswersOnlyForTheItem(t *testing.T) {
	h := NewHolder()
	none(t, h, "a", 0) // nothing yet
	h.Put(batch(1, 0, 4, 100))
	none(t, h, "a", 0) // a track nobody named is dropped
	h.Name(1, "a")
	h.Put(batch(1, 0, 4, 100))
	want(t, h, "a", 0, 100.0/255)
	none(t, h, "b", 0)
	// A new track generation of the same item carries on; a new item has its own.
	h.Name(2, "b")
	h.Put(batch(2, 0, 4, 10))
	want(t, h, "b", 0, 10.0/255)
	want(t, h, "a", 0, 100.0/255) // the one queued after it did not take its levels
}

// Past the newest window the last one holds for a moment, then none: bars
// must not freeze on a stalled stream.
func TestHolderHoldsTheLastWindowBrieflyThenGoesStale(t *testing.T) {
	h := NewHolder()
	h.Name(1, "a")
	h.Put(batch(1, 0, 4, 100)) // ends at 80 ms
	want(t, h, "a", 80*time.Millisecond, 103.0/255)
	want(t, h, "a", 80*time.Millisecond+holdOver, 103.0/255)
	none(t, h, "a", 80*time.Millisecond+holdOver+time.Millisecond)
}

// Batches that follow one another make one run; a seek or a replay replaces
// it; what falls beyond the span kept is forgotten.
func TestHolderJoinsBatchesAndRestartsAtASeek(t *testing.T) {
	h := NewHolder()
	h.Name(1, "a")
	h.Put(batch(1, 0, 2, 10))
	h.Put(batch(1, 40*time.Millisecond, 2, 20))
	want(t, h, "a", 0, 10.0/255)
	want(t, h, "a", 40*time.Millisecond, 20.0/255)
	want(t, h, "a", 60*time.Millisecond, 21.0/255)

	// Seek back: not where the run ended.
	h.Put(batch(1, 10*time.Millisecond, 2, 50))
	want(t, h, "a", 10*time.Millisecond, 50.0/255)
	none(t, h, "a", 0)
	none(t, h, "a", 60*time.Millisecond+holdOver+Window)

	// A long run keeps about keep before its newest window.
	h = NewHolder()
	h.Name(1, "a")
	for at := time.Duration(0); at < 10*time.Second; at += 2 * Window {
		h.Put(batch(1, at, 2, 1))
	}
	none(t, h, "a", 0)
	none(t, h, "a", 10*time.Second-keep-2*Window)
	if _, ok := h.At("a", 10*time.Second-keep+Window); !ok {
		t.Errorf("the last %v are not kept", keep)
	}
	if n := h.cur.Load().rings[0].windows(); time.Duration(n)*Window > keep+2*Window {
		t.Errorf("%d windows kept", n)
	}
}

// The item queued to follow keeps the current one's levels, and no more than
// maxItems are kept.
func TestHolderKeepsTheNextItemBesideTheCurrent(t *testing.T) {
	h := NewHolder()
	for i, id := range []string{"a", "b", "c", "d"} {
		h.Name(uint64(i+1), id)
		h.Put(batch(uint64(i+1), 0, 2, byte(10*(i+1))))
	}
	none(t, h, "a", 0)
	want(t, h, "b", 0, 20.0/255)
	want(t, h, "c", 0, 30.0/255)
	want(t, h, "d", 0, 40.0/255)
	h.Reset()
	none(t, h, "d", 0)
}

func TestHolderIgnoresInvalidBatchesAndNilIsEmpty(t *testing.T) {
	h := NewHolder()
	h.Name(1, "a")
	h.Put(Batch{Track: 1, Step: Window, Levels: []byte{1, 2}})
	none(t, h, "a", 0)
	var nilHolder *Holder
	nilHolder.Name(1, "a")
	nilHolder.Put(batch(1, 0, 2, 1))
	nilHolder.Reset()
	none(t, nilHolder, "a", 0)
}

// A reader never waits for a writer, and never sees a torn run.
func TestHolderReadsWhileBatchesArrive(t *testing.T) {
	h := NewHolder()
	h.Name(1, "a")
	var wg sync.WaitGroup
	wg.Add(2)
	stop := make(chan struct{})
	go func() {
		defer wg.Done()
		for i := range 2000 {
			h.Put(batch(1, time.Duration(i)*2*Window, 2, 1))
		}
		close(stop)
	}()
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if l, ok := h.At("a", time.Second); ok && (l[Bass] != l[Mid] || l[Mid] != l[High]) {
				t.Errorf("torn levels %v", l)
				return
			}
		}
	}()
	wg.Wait()
}

func TestHolderAtDoesNotAllocate(t *testing.T) {
	h := NewHolder()
	h.Name(1, "a")
	h.Put(batch(1, 0, 4, 100))
	if n := testing.AllocsPerRun(100, func() { h.At("a", 30*time.Millisecond) }); n != 0 {
		t.Errorf("At allocates %v times", n)
	}
}

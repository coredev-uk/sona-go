package library

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// The loading rows of the Songs page while its find changes (the flicker the
// find had: each keystroke made a new query with nothing yet, so the table
// swapped to loading rows and back, per keystroke). The tests run on the
// tester's clock: a read of the find takes as long as the clock is moved
// before songsHeld lets it answer.

// songsHeld is a LibraryService whose reads wait, once hold is called, until
// the test lets them answer, and which notes every find it was asked. The
// reads before hold answer at once.
type songsHeld struct {
	libraryAPI
	mu    sync.Mutex
	gate  chan struct{} // nil: reads answer at once
	finds []string
	note  chan struct{} // a token when a find was asked since the last look
}

func (s *songsHeld) Songs(ctx context.Context, sort string, desc bool, find string, off, lim int) (services.SongPage, error) {
	s.mu.Lock()
	gate := s.gate
	if find != "" {
		s.finds = append(s.finds, find)
		select {
		case s.note <- struct{}{}:
		default:
		}
	}
	s.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return services.SongPage{}, ctx.Err()
		}
	}
	return s.libraryAPI.Songs(ctx, sort, desc, find, off, lim)
}

// hold makes the reads of a find wait for answer.
func (s *songsHeld) hold() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gate = make(chan struct{})
}

// answer lets the reads held so far answer, and every later one answer at once.
func (s *songsHeld) answer() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gate != nil {
		close(s.gate)
		s.gate = nil
	}
}

func (s *songsHeld) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.finds)
}

// await waits until n finds were asked and returns them. Each read runs on a
// goroutine of its own, which can reach Songs after the frame that started it
// on a busy runner, so the test waits for it instead of reading at once.
func (s *songsHeld) await(t *testing.T, n int) []string {
	t.Helper()
	hung := time.After(uitest.HangGuard)
	for {
		if got := s.asked(); len(got) >= n {
			return got
		}
		select {
		case <-s.note:
		case <-hung:
			t.Fatalf("asked %q, waited for %d finds", s.asked(), n)
		}
	}
}

// loadingWatch follows whether the page shows its loading rows (the "Loading"
// label of a skeleton row) and counts how often that changed.
type loadingWatch struct {
	r       *pageRig
	shown   bool
	changes int
}

// look reads the last frame.
func (w *loadingWatch) look() bool {
	now := w.r.tt.HasText("Loading")
	if now != w.shown {
		w.shown = now
		w.changes++
	}
	return now
}

// run moves the clock on by d in frames of step, looking after each. The
// Advance and the Drain each end with a frame of their own, which moves the
// clock on by 16 ms.
func (w *loadingWatch) run(d, step time.Duration) {
	const frames = 32 * time.Millisecond
	for left := d; left > frames; {
		adv := min(step, left-frames)
		w.r.tt.Advance(adv)
		w.r.tt.Drain()
		w.look()
		left -= adv + frames
	}
}

// findRig is the Songs page of the seven albums with its find field focused,
// over a songsHeld that holds the reads of a find.
func findRig(t *testing.T) (*pageRig, *songsHeld, *loadingWatch) {
	t.Helper()
	var held *songsHeld
	r := newSongsRig(t, songsPath, func(l *library) {
		held = &songsHeld{libraryAPI: l.lib, note: make(chan struct{}, 1)}
		l.lib = held
	})
	r.tt.Until("the songs", r.tt.Shows("14 songs", "Zebra Crossing song 2"))
	if err := r.tt.Click("Find in your songs"); err != nil {
		t.Fatal(err)
	}
	return r, held, &loadingWatch{r: r}
}

// keptRows reports whether the whole library's rows are still the table's.
func keptRows(r *pageRig) bool {
	return r.tt.HasText("14 songs") && r.tt.HasText("Zebra Crossing song 2") && !r.tt.HasText("Loading")
}

func TestSongsFindAFastAnswerNeverShowsLoading(t *testing.T) {
	r, held, w := findRig(t)
	held.hold()
	r.tt.Type("blue")
	r.tt.Advance(kit.TypingRest + time.Millisecond) // the words rest: the URL and the read follow
	if got := held.await(t, 1); !slices.Equal(got, []string{"blue"}) {
		t.Fatalf("asked %q, want one read of %q", got, "blue")
	}

	// The read takes half the delay: the last rows stay the whole time.
	w.run(kit.LoadingDelay/2, 10*time.Millisecond)
	if !keptRows(r) {
		t.Fatalf("the rows of the last find went while the next read was out; texts %q", r.tt.Texts())
	}
	held.answer()
	r.tt.Until("the matches", func() bool { w.look(); return r.tt.HasText("2 of 14 songs") })
	w.run(3*kit.LoadingDelay, 50*time.Millisecond)

	if w.changes != 0 {
		t.Errorf("the loading rows showed (%d changes) for an answer that came inside the delay", w.changes)
	}
	if got, want := songsOrder(r), []string{"Blue Hour song 1", "Blue Hour song 2"}; !slices.Equal(got, want) {
		t.Errorf("songs shown %q, want %q", got, want)
	}
}

func TestSongsFindASlowAnswerShowsLoadingAfterTheDelayAndKeepsItUntilItLands(t *testing.T) {
	r, held, w := findRig(t)
	held.hold()
	r.tt.Type("blue")
	r.tt.Advance(kit.TypingRest + time.Millisecond)

	// Up to the delay (the tester's frames move the clock on beyond each step): the last rows, no loading rows.
	w.run(kit.LoadingDelay-80*time.Millisecond, 10*time.Millisecond)
	if w.shown || !keptRows(r) {
		t.Fatalf("before the delay: loading rows %v, rows kept %v; texts %q", w.shown, keptRows(r), r.tt.Texts())
	}
	// Past it: the loading rows take the table's place, and stay.
	w.run(110*time.Millisecond, 10*time.Millisecond)
	if !w.shown {
		t.Fatalf("no loading rows %v after the read began; texts %q", kit.LoadingDelay, r.tt.Texts())
	}
	if r.tt.HasText("Zebra Crossing song 2") {
		t.Error("the last find's rows stayed beside the loading rows")
	}
	w.run(5*time.Second, 250*time.Millisecond)
	if !w.shown || w.changes != 1 {
		t.Fatalf("the loading rows came and went while the read was out: shown %v, %d changes", w.shown, w.changes)
	}

	held.answer()
	r.tt.Until("the matches", func() bool { w.look(); return r.tt.HasText("2 of 14 songs") })
	if w.look() {
		t.Error("the loading rows stayed after the answer")
	}
	if w.changes != 2 {
		t.Errorf("%d changes of the loading rows, want it shown once and gone once", w.changes)
	}
}

func TestSongsFindQuickTypingMakesOneReadAndNeverShowsLoading(t *testing.T) {
	r, held, w := findRig(t)
	for _, key := range []string{"b", "l", "u", "e"} {
		r.tt.Type(key)
		w.run(kit.TypingRest/3, 10*time.Millisecond) // each keystroke inside the rest
	}
	if got := held.asked(); len(got) != 0 {
		t.Fatalf("asked %q while the typing had not rested", got)
	}
	if got := r.router.Location(); strings.Contains(got, "q=") {
		t.Fatalf("typing wrote %q to the URL before it rested", got)
	}
	if !keptRows(r) {
		t.Fatalf("the rows changed while typing; texts %q", r.tt.Texts())
	}

	r.tt.Advance(kit.TypingRest + time.Millisecond)
	r.tt.Until("the matches", func() bool { w.look(); return r.tt.HasText("2 of 14 songs") })
	w.run(3*kit.LoadingDelay, 50*time.Millisecond)
	if got := held.asked(); !slices.Equal(got, []string{"blue"}) {
		t.Errorf("asked %q, want one read of %q", got, "blue")
	}
	if w.changes != 0 {
		t.Errorf("the loading rows showed (%d changes) while typing", w.changes)
	}
}

func TestSongsFindTypingOnWhileLoadingKeepsTheLoadingRowsSteady(t *testing.T) {
	r, held, w := findRig(t)
	held.hold()
	r.tt.Type("blu")
	r.tt.Advance(kit.TypingRest + time.Millisecond)
	if got := held.await(t, 1); !slices.Equal(got, []string{"blu"}) {
		t.Fatalf("asked %q, want one read of %q", got, "blu")
	}
	w.run(kit.LoadingDelay+50*time.Millisecond, 10*time.Millisecond)
	if !w.shown {
		t.Fatalf("no loading rows for a read past the delay; texts %q", r.tt.Texts())
	}

	// The first read starts on a goroutine: it has asked before the next
	// query is typed, however busy the machine is.
	r.tt.Until("the first read", func() bool { return len(held.asked()) >= 1 })

	// Another keystroke, and another query behind it: the state is neither
	// taken back for the delay nor shown again.
	r.tt.Type("e")
	w.run(kit.TypingRest+120*time.Millisecond, 10*time.Millisecond)
	if got := held.await(t, 2); !slices.Equal(got, []string{"blu", "blue"}) {
		t.Fatalf("asked %q, want %q then %q", got, "blu", "blue")
	}
	if !w.shown || w.changes != 1 {
		t.Fatalf("the loading rows changed with the second query: shown %v, %d changes", w.shown, w.changes)
	}

	held.answer()
	r.tt.Until("the matches", func() bool { w.look(); return r.tt.HasText("2 of 14 songs") })
	if w.look() || w.changes != 2 {
		t.Errorf("loading rows after the answer: shown %v, %d changes, want gone after 2", w.shown, w.changes)
	}
}

func TestSongsASortChangeKeepsTheRowsWhileItsReadIsOut(t *testing.T) {
	r, held, w := findRig(t)
	held.hold()
	if err := r.tt.Click("Sort"); err != nil {
		t.Fatal(err)
	}
	if err := r.tt.Click("Recently added"); err != nil {
		t.Fatal(err)
	}
	w.run(kit.LoadingDelay/2, 10*time.Millisecond)
	if !keptRows(r) {
		t.Fatalf("the rows went while the read of the new order was out; texts %q", r.tt.Texts())
	}
	w.run(kit.LoadingDelay, 10*time.Millisecond)
	if !w.shown {
		t.Fatalf("no loading rows for a read past the delay; texts %q", r.tt.Texts())
	}
	held.answer()
	r.tt.Until("newest first", func() bool {
		w.look()
		o := songsOrder(r)
		return len(o) == len(titleOrder) && !slices.Equal(o, titleOrder)
	})
	if w.look() {
		t.Error("the loading rows stayed after the answer")
	}
}

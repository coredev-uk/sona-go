package store

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/services"
)

// fakeLyrics is a LyricsSource answering every song with one fetch.
type fakeLyrics func(ctx context.Context) (services.Lyrics, error)

func (f fakeLyrics) Lyrics(ctx context.Context, _ string) (services.Lyrics, error) { return f(ctx) }

func useLyrics(cl *Client, id string, fetch func(ctx context.Context) (services.Lyrics, error)) Result[services.Lyrics] {
	return UseLyrics(cl, fakeLyrics(fetch), id)
}

// A song Apple has no lyrics for is an answer (no lines) cached as data, not a
// failure asked again.
func TestNoLyricsIsCachedAsAnAnswer(t *testing.T) {
	h := newHarness(t)
	var asks atomic.Int32
	fetch := func(context.Context) (services.Lyrics, error) {
		asks.Add(1)
		return services.Lyrics{}, fmt.Errorf("lyrics: %w", applemusic.ErrNotFound)
	}
	var r Result[services.Lyrics]
	h.mount(func() { r = useLyrics(h.cl, "1", fetch) })
	h.eventually("the answer", func() bool { return r.HasData })
	if len(r.Data.Lines) != 0 || r.Err != nil {
		t.Fatalf("no lyrics is %+v, want data without lines", r)
	}
	h.frames(5, time.Second)
	if n := asks.Load(); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

// A lyrics failure is an answer (v0.2.0's retry: false): a view drawing it for
// a minute never asks again, and Invalidate (Try again) does.
func TestALyricsFailureIsNotAskedAgainWhileShown(t *testing.T) {
	h := newHarness(t)
	var runs atomic.Int32
	fetch := func(context.Context) (services.Lyrics, error) {
		runs.Add(1)
		return services.Lyrics{}, errors.New("down")
	}
	var r Result[services.Lyrics]
	h.mount(func() { r = useLyrics(h.cl, "1", fetch) })
	h.eventually("the failure", func() bool { return r.Err != nil })
	h.frames(300, 200*time.Millisecond)
	if runs.Load() != 1 {
		t.Fatalf("the failed lyrics were asked %d times while on screen", runs.Load())
	}
	h.cl.Invalidate(KeyLyrics("1"))
	h.eventually("the retry", func() bool { return runs.Load() == 2 })
}

package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The two waits of a view that follows what is typed and what loads for it.
// Each asks for one frame, at the moment its wait ends (Context.After), and
// nothing in between: the view is not built on a timer, and is built only
// when something changes.

const (
	// TypingRest is how long typed text rests before a view acts on it: the
	// top bar's suggestions, the palette's library lookup and the Songs find.
	// A keystroke inside it moves the wait on, so a burst of typing is one
	// query.
	TypingRest = 150 * time.Millisecond
	// LoadingDelay is how long a load that replaces what a view shows must
	// last before the view says it is loading. Under about 100 ms an answer
	// reads as instant and under 200 ms a placeholder is a flash, not a
	// state; a local read (SQLite) and a warm network answer beat 200 ms, a
	// load that does not is slow enough to say so. It sits after TypingRest,
	// not with it: text that is still being typed has not asked yet.
	LoadingDelay = 200 * time.Millisecond
)

// Debounce follows text that is being typed and settles on it once it has
// rested for TypingRest. The zero value is ready; it keeps no timer, only the
// time the text last changed.
type Debounce struct {
	started bool
	settled string    // the text acted on
	pending string    // the text last seen
	due     time.Time // when pending has rested long enough
}

// Follow is called each frame the view is built with the text typed so far.
// It returns the text that has rested, and whether this call is the one that
// moved it: a view that writes the text somewhere (the URL) does so on that
// call, once, and not each frame it differs from what it wrote. The first
// call settles on the text it is given, and reports no change.
func (d *Debounce) Follow(c *ui.Context, typed string) (text string, moved bool) {
	if !d.started {
		d.started, d.settled, d.pending = true, typed, typed
		return typed, false
	}
	now := c.Now()
	if typed != d.pending {
		d.pending, d.due = typed, now.Add(TypingRest)
	}
	if d.settled == d.pending {
		return d.settled, false
	}
	if now.Before(d.due) {
		c.After(d.due.Sub(now))
		return d.settled, false
	}
	d.settled = d.pending
	return d.settled, true
}

// SlowLoad holds a view's loading state back. The view keeps showing what it
// has while a load replaces it, and draws the loading state only once the
// load has lasted LoadingDelay: an answer that beats it is never seen
// loading, and one that does not shows the state at once and keeps it until
// the load ends, however many keystrokes ask for another query meanwhile.
// The zero value is ready.
type SlowLoad struct {
	since time.Time // when the load now under way began; zero while there is none
}

// Show is called each frame the view is built with whether a load is under
// way, and reports whether the loading state shows. A load that goes on from
// one call to the next keeps its clock, so the query that replaces a pending
// one does not start the wait again, and a state that showed stays shown;
// the call that sees the load end (loading false) resets it, so the next
// load waits the delay again.
func (s *SlowLoad) Show(c *ui.Context, loading bool) bool {
	if !loading {
		s.since = time.Time{}
		return false
	}
	now := c.Now()
	if s.since.IsZero() {
		s.since = now
	}
	if left := LoadingDelay - now.Sub(s.since); left > 0 {
		c.After(left)
		return false
	}
	return true
}

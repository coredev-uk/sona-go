package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The two waits of a view that follows what is typed and what loads for it.
// Each runs one timer, ending at the moment its wait is over, and nothing in
// between: nothing is built on a clock, only what reads the result changes.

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
// rested for TypingRest. Make it where the text's view is made, with
// NewDebounce.
type Debounce struct {
	settled *ui.Signal[string]
	cancel  func()
}

// NewDebounce follows typed, a function reading the text typed so far, and
// settles on it once it has rested for TypingRest; a keystroke inside the
// wait starts it again, and typing back to what is settled is no move. It
// starts settled on the text it is given. moved, when not nil, runs once for
// each move (not for the first text): a view that writes the text somewhere
// (the URL) does so there, once, and not each time the text is read.
func NewDebounce(typed func() string, moved func(text string)) *Debounce {
	c := ui.Current()
	d := &Debounce{settled: ui.NewSignal(ui.Untrack(typed))}
	ui.Watch(typed, func(text, _ string) {
		if d.cancel != nil {
			d.cancel()
			d.cancel = nil
		}
		if text == d.settled.Peek() {
			return
		}
		d.cancel = c.After(TypingRest, func() {
			d.cancel = nil
			d.settled.Set(text)
			if moved != nil {
				moved(text)
			}
		})
	})
	ui.OnCleanup(func() {
		if d.cancel != nil {
			d.cancel()
		}
	})
	return d
}

// Text is the text that has rested, followed.
func (d *Debounce) Text() string { return d.settled.Get() }

// SlowLoad holds a view's loading state back. The view keeps showing what it
// has while a load replaces it, and shows the loading state only once the
// load has lasted LoadingDelay: an answer that beats it is never seen
// loading, and one that does not shows the state at once and keeps it until
// the load ends, however many keystrokes ask for another query meanwhile.
// Make it with NewSlowLoad.
type SlowLoad struct {
	shown  *ui.Signal[bool]
	cancel func()
}

// NewSlowLoad follows loading, a function telling whether a load is under
// way. A load that goes on keeps its clock, so the query that replaces a
// pending one does not start the wait again, and a state that showed stays
// shown; a load that ends takes the state with it, and the next waits the
// delay again.
func NewSlowLoad(loading func() bool) *SlowLoad {
	c := ui.Current()
	l := &SlowLoad{shown: ui.NewSignal(false)}
	ui.Watch(loading, func(on, _ bool) {
		if l.cancel != nil {
			l.cancel()
			l.cancel = nil
		}
		if !on {
			l.shown.Set(false)
			return
		}
		l.cancel = c.After(LoadingDelay, func() {
			l.cancel = nil
			l.shown.Set(true)
		})
	})
	ui.OnCleanup(func() {
		if l.cancel != nil {
			l.cancel()
		}
	})
	return l
}

// Showing reports whether the loading state shows, followed.
func (l *SlowLoad) Showing() bool { return l.shown.Get() }

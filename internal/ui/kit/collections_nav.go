package kit

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// GridNav is the keyboard navigation of a list or a grid of focusable items
// (v0.2.0's arrow handling in CoverGrid and TrackList, with useItemList's
// arrowTo): arrows move the focus to the neighbouring item (Left and Right ±1,
// Up and Down ± Columns), Page Up and Page Down a window, Home and End the
// ends; Shift extends the selection to the item reached, a plain arrow moves
// the selection's anchor. An item that is not made (a virtual row far away)
// is scrolled into view with ScrollTo and the focus follows when it is made.
//
// A list keeps one as a field, sets Count, Columns (1 for a list) and
// ScrollTo as its items change, and each item calls Claim as it is made and
// Keys on its focus target. Focus and Wanted are followed.
type GridNav struct {
	// Count is how many items there are; Columns how many per row (1 for
	// a list).
	Count, Columns int
	// Page is how far Page Up and Page Down move (0: the keys are not
	// handled); Ends enables Home and End.
	Page int
	Ends bool
	// ScrollTo brings item i's row into view so it gets made; nil when
	// every row is made.
	ScrollTo func(i int)

	ver   store.Version
	focus int // the item that last had the focus
	want  int // the item asked to take the focus + 1; 0 none
	ctx   *ui.Context
	seq   int
	// stop cancels the timer that drops a request no item took.
	stop func()
}

// navPatience is how long a requested focus waits for its item to be made:
// scrolling to a far row makes it within a few frames (v0.2.0 retried up to
// 10 animation frames).
const navPatience = 400 * time.Millisecond

// Focus is the item that had the focus last: a list's roving tab stop. It is
// followed.
func (n *GridNav) Focus() int {
	n.ver.Track()
	return n.focus
}

// SetFocus records the item that has the focus (an item took it by click or
// Tab).
func (n *GridNav) SetFocus(i int) {
	if n.focus != i {
		n.focus = i
		n.ver.Bump()
	}
}

// Want asks for the focus to move to item i: scrolled into view if it is
// not made, and taken by the item when it is. Call it from a handler.
func (n *GridNav) Want(i int) {
	if i < 0 || i >= n.Count {
		return
	}
	n.want = i + 1
	n.focus = i
	n.seq++
	n.ver.Bump()
	if n.stop != nil {
		n.stop()
		n.stop = nil
	}
	if n.ScrollTo != nil {
		n.ScrollTo(i)
	}
	if n.ctx != nil {
		seq := n.seq
		n.stop = n.ctx.After(navPatience, func() {
			if n.seq == seq && n.want != 0 {
				n.want = 0
				n.ver.Bump()
			}
		})
	}
}

// Wanted is the item asked to take the focus, if one waits. It is followed.
func (n *GridNav) Wanted() (int, bool) {
	n.ver.Track()
	return n.want - 1, n.want > 0
}

// Claim is called as the item whose index at returns makes its focus target
// el: el is the list's tab stop while it holds the focus's index, takes the
// focus when a move asked for it, and notes the item when the focus lands on
// it. at is read in bindings (it follows the item's index as items move).
func (n *GridNav) Claim(el ui.Element, at func() int) {
	el.Focusable()
	ui.Watch(func() bool {
		n.ver.Track()
		return n.focus == at()
	}, func(stop, _ bool) { el.TabStop(stop) })
	n.ClaimFocus(el, at)
}

// ClaimFocus is Claim for an element that is a stop of Tab by itself (a
// link or a button): it takes the focus when a move asked for it and notes
// the item when the focus lands on it.
func (n *GridNav) ClaimFocus(el ui.Element, at func() int) {
	n.ctx = ui.Current()
	ui.Watch(func() bool {
		n.ver.Track()
		return n.want == at()+1
	}, func(wanted, _ bool) {
		if !wanted {
			return
		}
		// Focus scrolls the item into view only when the focus moves to
		// it. A move can target the item that already holds the focus (an
		// item reordered or moved to this place keeps it), which Focus
		// leaves where it is, and a pointer button held scrolls nothing:
		// so the scroll stays explicit.
		if el.Focused() {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
		el.Focus()
		n.want = 0
		n.ver.Bump()
	})
	el.OnFocus(func(on bool) {
		if on {
			n.SetFocus(at())
		}
	})
}

// step is how a key moves the focus.
func (n *GridNav) step(ev ui.KeyEvent) (to int, shift, ok bool) {
	cols := max(1, n.Columns)
	switch ev.Mods {
	case 0:
	case ui.Shift:
		shift = true
	default:
		return 0, false, false
	}
	switch {
	case cols > 1 && ev.Key == ui.KeyLeft:
		return -1, shift, true
	case cols > 1 && ev.Key == ui.KeyRight:
		return 1, shift, true
	case ev.Key == ui.KeyUp:
		return -cols, shift, true
	case ev.Key == ui.KeyDown:
		return cols, shift, true
	case n.Page > 0 && ev.Key == ui.KeyPageUp:
		return -n.Page, shift, true
	case n.Page > 0 && ev.Key == ui.KeyPageDown:
		return n.Page, shift, true
	case n.Ends && ev.Key == ui.KeyHome:
		return -n.Count, shift, true
	case n.Ends && ev.Key == ui.KeyEnd:
		return n.Count, shift, true
	}
	return 0, false, false
}

// Keys handles the arrow keys on the item whose index at returns, whose
// focus target is el (it does nothing unless el itself has the focus, as
// v0.2.0 ignored keys from buttons, links and inputs inside a row). It moves
// the focus and applies the selection rule (sel may be nil). It returns el.
func (n *GridNav) Keys(el ui.Element, at func() int, sel *Selection) ui.Element {
	return el.OnKey(func(ev ui.KeyEvent) bool {
		if !el.Focused() || n.Count == 0 {
			return false
		}
		d, shift, ok := n.step(ev)
		if !ok {
			return false
		}
		from := at()
		to := min(max(from+d, 0), n.Count-1)
		// A step off the end of a grid does nothing; a page or Home/End
		// goes as far as it can.
		cols := max(1, n.Columns)
		if (d == -1 || d == 1 || d == -cols || d == cols) && from+d != to {
			return true
		}
		if to == from {
			return true
		}
		n.Want(to)
		if sel != nil {
			sel.ArrowTo(to, shift)
		}
		return true
	})
}

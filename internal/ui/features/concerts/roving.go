package concerts

import "github.com/egoist/mygo/ui"

// Roving focus for a long agenda (v0.2.0's roving.ts): every row holds one
// or two controls (the artist's link, then the tickets), and the whole list
// is one Tab stop. Up and Down move to the same control of the row above
// or below, Left and Right between a row's controls, Home and End to the
// first and last row (a ticket menu's button keeps Down for moving: its
// menu opens with Enter or Space). Tab leaves the list; coming back lands
// on the control focused last. MyGo's FocusGroup makes the controls one
// stop of Tab and remembers the one that had the focus; the arrows are the
// list's own (columns, clamped at the ends), claimed on the list's element
// so the group's round-the-list arrows never run.

// position is a control: its row of the agenda and its place in the row.
type position struct{ row, col int }

// rovingKey is a key that moves along the agenda.
type rovingKey int

const (
	keyOther rovingKey = iota
	keyDown
	keyUp
	keyRight
	keyLeft
	keyHome
	keyEnd
)

// moveFrom is where key moves from at among rows of counts[i] controls; false
// for other keys.
func moveFrom(key rovingKey, at position, counts []int) (position, bool) {
	last := len(counts) - 1
	clamp := func(row, col int) position {
		return position{row, min(col, max(counts[row]-1, 0))}
	}
	switch key {
	case keyDown:
		if at.row < last {
			return clamp(at.row+1, at.col), true
		}
		return at, true
	case keyUp:
		if at.row > 0 {
			return clamp(at.row-1, at.col), true
		}
		return at, true
	case keyRight:
		return position{at.row, min(at.col+1, max(counts[at.row]-1, 0))}, true
	case keyLeft:
		return position{at.row, max(at.col-1, 0)}, true
	case keyHome:
		return clamp(0, at.col), true
	case keyEnd:
		return clamp(last, at.col), true
	}
	return at, false
}

// roving is the agenda's focus state: the control that had the focus last,
// how many controls each row has and the controls themselves, as the
// agenda's last build made them.
type roving struct {
	cur    position
	counts []int
	els    map[position]ui.Element
}

// reset starts a build of the list.
func (r *roving) reset() {
	r.counts = r.counts[:0]
	clear(r.els)
}

// row adds a row to the list and returns its index.
func (r *roving) row() int {
	r.counts = append(r.counts, 0)
	return len(r.counts) - 1
}

// firstStop is the first control of the n rows from row on; false when none
// of them has one.
func (r *roving) firstStop(row, n int) (position, bool) {
	for i := row; i < row+n && i < len(r.counts); i++ {
		if r.counts[i] > 0 {
			return position{i, 0}, true
		}
	}
	return position{}, false
}

// stop is called as a row builds a control el: the control is kept for the
// arrows to move to, and notes when the focus lands on it.
func (r *roving) stop(el ui.Element, row int) {
	col := r.counts[row]
	r.counts[row]++
	at := position{row, col}
	if r.els == nil {
		r.els = map[position]ui.Element{}
	}
	r.els[at] = el
	el.OnFocus(func(on bool) {
		if on {
			r.cur = at
		}
	})
}

// focus gives the control at its place the focus (MyGo scrolls it into view as
// the focus moves to it).
func (r *roving) focus(at position) {
	if el, ok := r.els[at]; ok {
		el.Focus()
	}
}

// keys moves along the list on the arrows, Home and End, which reach list
// from the control that holds the focus.
func (r *roving) keys(list ui.Element) {
	list.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 || len(r.counts) == 0 {
			return false
		}
		move := keyOther
		switch ev.Key {
		case ui.KeyDown:
			move = keyDown
		case ui.KeyUp:
			move = keyUp
		case ui.KeyRight:
			move = keyRight
		case ui.KeyLeft:
			move = keyLeft
		case ui.KeyHome:
			move = keyHome
		case ui.KeyEnd:
			move = keyEnd
		}
		cur := r.cur
		cur.row = min(cur.row, len(r.counts)-1)
		cur.col = min(cur.col, max(r.counts[cur.row]-1, 0))
		to, ok := moveFrom(move, cur, r.counts)
		if ok {
			r.focus(to)
		}
		return ok
	})
}

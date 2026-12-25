package kit

import (
	"github.com/egoist/mygo/ui"
)

// Pane is the scroll container a long collection sits in, when the page
// scrolls as a whole: its scroll state (bound with TrackScroll) and its box in
// the window. A collection in a pane is as tall as all its rows and makes only
// those that show (ui.List's MadeWhileShown); the pane is how it scrolls the
// page to a row that is not made, as for a highlighted song or the focus
// moving far. A collection that scrolls itself in the room its parent leaves
// needs none.
type Pane struct {
	Pos    *ui.ScrollState
	Bounds func() ui.Rect
}

// reveal scrolls the pane as little as shows the span top…bottom, in DIPs from
// the top of its content, margin clear of its edges.
func (p *Pane) reveal(top, bottom, margin float32) {
	pane := p.Bounds()
	y := p.Pos.Y()
	switch {
	case top-margin < y:
		p.Pos.ScrollTo(0, max(0, top-margin))
	case pane.H > 0 && bottom+margin > y+pane.H:
		p.Pos.ScrollTo(0, bottom+margin-pane.H)
	}
}

// center scrolls the pane to put the span top…bottom in the middle of its view.
func (p *Pane) center(top, bottom float32) {
	if pane := p.Bounds(); pane.H > 0 {
		p.Pos.ScrollTo(0, max(0, (top+bottom)/2-pane.H/2))
	}
}

// top is where an element whose box is box starts in the pane's content, as
// of the last frame.
func (p *Pane) top(box ui.Rect) float32 {
	return box.Y - p.Bounds().Y + p.Pos.Y()
}

// builtRange keeps which rows of a virtual collection are made and tells a
// listener the first and last of them (inclusive) once the frame's rows are
// in.
type builtRange struct {
	rows     map[int]int // row → made count (a row made anew counts twice for a moment)
	reported [2]int
	pending  bool
	// ctx is the window's context, taken when a row is made: a row dropped
	// as its window's views are disposed has no current context to post with.
	ctx *ui.Context
}

// made notes row r made (on) or dropped (off), and schedules the report.
func (b *builtRange) made(r int, on bool, report func()) {
	if b.rows == nil {
		b.rows = map[int]int{}
	}
	if on {
		b.rows[r]++
		b.ctx = ui.Current()
	} else if b.rows[r]--; b.rows[r] <= 0 {
		delete(b.rows, r)
	}
	if b.pending {
		return
	}
	b.pending = true
	b.ctx.Post(func() {
		b.pending = false
		report()
	})
}

// span is the first and last row made, and whether any is. Rows skip says are
// left out: the row of a drag in progress, which MyGo keeps made wherever the
// list scrolls to.
func (b *builtRange) span(skip func(row int) bool) (first, last int, ok bool) {
	for r := range b.rows {
		if skip != nil && skip(r) {
			continue
		}
		if !ok || r < first {
			first = r
		}
		if !ok || r > last {
			last = r
		}
		ok = true
	}
	return first, last, ok
}

// changed reports whether the span differs from the one last told, and notes
// it as told.
func (b *builtRange) changed(first, last int) bool {
	if b.reported == [2]int{first + 1, last + 1} {
		return false
	}
	b.reported = [2]int{first + 1, last + 1}
	return true
}

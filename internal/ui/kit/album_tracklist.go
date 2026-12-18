package kit

import (
	"github.com/egoist/mygo/style"
)

// BlockTop is the offset, in its pane's content, of the block of song i: the
// disc and work headings before it, then the row (v0.2.0's album disc index
// measured the heading's wrapper). Headings are taken at their one-line
// height. It is where the last layout put the list; a long list in a pane has
// no headings, and a list without a pane gives the offset in the list.
func (st *TrackListState) BlockTop(i int) float32 {
	if st.list == nil || i < 0 || i >= len(st.blockY) {
		return 0
	}
	if st.pane != nil {
		return st.pane.top(st.list.Bounds()) + st.blockY[i]
	}
	return st.blockY[i]
}

// ScrollToBlock scrolls so the block of song i (its headings, then the row)
// starts margin DIPs below the top of the view, and gives the row the
// keyboard focus: choosing a disc in an album's index.
func (st *TrackListState) ScrollToBlock(i int, margin float32) {
	if st.list == nil || i < 0 || i >= len(st.blockY) {
		return
	}
	// The focus move reveals the row from where the view is; the scroll to
	// the block comes last, so it is the one that stays.
	st.nav.SetFocus(i)
	st.nav.Want(i)
	if p := st.pane; p != nil {
		p.Pos.ScrollTo(0, max(0, st.BlockTop(i)-margin))
	} else {
		// The block starts at the first of its headings.
		first := st.rowItem[i]
		for first > 0 && st.songOf[first-1] < 0 {
			first--
		}
		st.list.ScrollTo(first, style.Start)
	}
}

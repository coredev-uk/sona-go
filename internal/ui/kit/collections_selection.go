package kit

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// The multi-select model shared by track lists and cover grids (v0.2.0's
// shared/selection/model.ts): which rows are selected, by key so a
// selection survives re-sorting and paged loading, and the anchor that
// Shift ranges start from, a position in the list as shown. A row without a
// key (still loading, not selectable) is never selected. SelectionState's
// operations are pure; Selection keeps one per list.

// Rows are a list's rows as the selection sees them: how many, and each row's
// key in display order ("" for a row that cannot be selected: still loading,
// no target). A long list implements it over its own data so no frame
// builds a key slice.
type Rows interface {
	Len() int
	Key(i int) string
}

// RowKeys is Rows over a slice of keys.
type RowKeys []string

// Len is the number of rows.
func (k RowKeys) Len() int { return len(k) }

// Key is row i's key.
func (k RowKeys) Key(i int) string { return k[i] }

// SelectionState is the set of selected row keys and the anchor. The zero
// value is "nothing selected, no anchor" once Anchor is read through
// HasAnchor; methods return a new state and never change the receiver.
type SelectionState struct {
	keys   map[string]struct{}
	anchor int // position of the anchor + 1; 0 is none (so the zero value is empty)
}

// Len is how many rows are selected.
func (s SelectionState) Len() int { return len(s.keys) }

// Has reports whether key is selected.
func (s SelectionState) Has(key string) bool {
	if key == "" {
		return false
	}
	_, ok := s.keys[key]
	return ok
}

// Anchor is where Shift+click and Shift+arrow ranges start, and whether
// there is one (false before any choice).
func (s SelectionState) Anchor() (int, bool) { return s.anchor - 1, s.anchor > 0 }

// Keys are the selected keys, sorted (a stable order for tests; list order
// is SelectedIndices).
func (s SelectionState) Keys() []string {
	out := make([]string, 0, len(s.keys))
	for k := range s.keys {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func withKeys(anchor int, keys ...string) SelectionState {
	m := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		m[k] = struct{}{}
	}
	return SelectionState{keys: m, anchor: anchor + 1}
}

// ClickMods are the modifiers of a click on a row.
type ClickMods struct {
	// Range is Shift: select the range from the anchor.
	Range bool
	// Toggle is the command key (Ctrl, Cmd on macOS): toggle one row, or add a range to what is
	// selected.
	Toggle bool
}

// ModsOf reads a click's modifier keys: Shift is Range, the platform command
// key (ui.Cmd: Ctrl, Cmd on macOS) is Toggle.
func ModsOf(m ui.Modifiers) ClickMods {
	return ClickMods{Range: m&ui.Shift != 0, Toggle: m&ui.Cmd != 0}
}

// rangeKeys are the keys of rows a…b inclusive (either order), skipping
// keyless rows.
func rangeKeys(rows Rows, a, b int) []string {
	lo, hi := max(0, min(a, b)), min(rows.Len()-1, max(a, b))
	var out []string
	for i := lo; i <= hi; i++ {
		if k := rows.Key(i); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// Click is a click on row index: alone it selects just that row; Ctrl
// toggles it; Shift selects anchor…index (Ctrl+Shift adds that range to
// what is selected). The anchor moves to a clicked row except on Shift, so
// successive Shift-clicks pivot on it. A click on a keyless row returns the
// same selection.
func (s SelectionState) Click(keys Rows, index int, mods ClickMods) SelectionState {
	if index < 0 || index >= keys.Len() || keys.Key(index) == "" {
		return s
	}
	key := keys.Key(index)
	if mods.Range {
		anchor, ok := s.Anchor()
		if !ok {
			anchor = index
		}
		var base []string
		if mods.Toggle {
			base = s.Keys()
		}
		return withKeys(anchor, append(base, rangeKeys(keys, anchor, index)...)...)
	}
	if mods.Toggle {
		next := s.Keys()
		if i := slices.Index(next, key); i >= 0 {
			next = slices.Delete(next, i, i+1)
		} else {
			next = append(next, key)
		}
		return withKeys(index, next...)
	}
	return withKeys(index, key)
}

// ExtendTo is Shift+arrow onto row index: the selection becomes
// anchor…index, flipping to the other side of the anchor when the arrow
// goes back past it.
func (s SelectionState) ExtendTo(keys Rows, index int) SelectionState {
	anchor, ok := s.Anchor()
	if !ok {
		anchor = index
	}
	return withKeys(anchor, rangeKeys(keys, anchor, index)...)
}

// MoveAnchor is a plain arrow onto row index: the selection stays and the
// next range starts there.
func (s SelectionState) MoveAnchor(index int) SelectionState {
	if a, ok := s.Anchor(); ok && a == index {
		return s
	}
	return SelectionState{keys: s.keys, anchor: index + 1}
}

// SelectAll is Ctrl+A (Cmd+A on macOS): every selectable row, the anchor where it was.
func (s SelectionState) SelectAll(keys Rows) SelectionState {
	next := make([]string, 0, keys.Len())
	for i := range keys.Len() {
		if k := keys.Key(i); k != "" {
			next = append(next, k)
		}
	}
	out := withKeys(0, next...)
	out.anchor = s.anchor
	return out
}

// MenuOn is a right-click, or the menu key, on row index: outside the
// selection it selects just that row and moves the anchor; inside, it
// keeps the selection.
func (s SelectionState) MenuOn(keys Rows, index int) SelectionState {
	if index < 0 || index >= keys.Len() || keys.Key(index) == "" || s.Has(keys.Key(index)) {
		return s
	}
	return withKeys(index, keys.Key(index))
}

// Cleared is Escape: nothing selected, the anchor kept. An empty selection
// is returned as it is.
func (s SelectionState) Cleared() SelectionState {
	if len(s.keys) == 0 {
		return s
	}
	return SelectionState{anchor: s.anchor}
}

// SelectedIndices are the positions of the selected rows in the list as it
// is now, in list order: a selection follows its rows by key when the list
// sorts again.
func (s SelectionState) SelectedIndices(keys Rows) []int {
	if len(s.keys) == 0 {
		return nil
	}
	var out []int
	for i := range keys.Len() {
		if k := keys.Key(i); k != "" && s.Has(k) {
			out = append(out, i)
		}
	}
	return out
}

// Run is where a selected row sits in its run of selected neighbours, so a
// run is drawn as one block.
type Run uint8

// The positions in a run; RunNone is not selected (or keyless).
const (
	RunNone Run = iota
	RunSingle
	RunFirst
	RunMiddle
	RunLast
)

// RunAt is the Run of the row with key between prev and next ("" for a
// neighbour that does not exist or cannot be selected).
func (s SelectionState) RunAt(prev, key, next string) Run {
	if !s.Has(key) {
		return RunNone
	}
	return runOf(s.Has(prev), s.Has(next))
}

// runOf is the Run of a selected row whose neighbours before and after are
// selected or not.
func runOf(before, after bool) Run {
	switch {
	case before && after:
		return RunMiddle
	case before:
		return RunLast
	case after:
		return RunFirst
	}
	return RunSingle
}

// Selection is one list's selection: the keys selected, in a ui.Set the
// list's rows follow key by key (a click wakes the rows whose look changes,
// not the list), the anchor that Shift ranges start from, and the rows they
// are over as the list last made them (v0.2.0's SelectionScope). A list keeps
// one as a field of its state and points it at its rows (Rows) as they
// change; its rows ask it (Selected, Run); menus and drags ask GroupWith. The
// zero value is ready. Main thread only.
type Selection struct {
	set    *ui.Set[string]
	anchor int // SelectionState's anchor: the position + 1, 0 for none
	keys   Rows
	item   func(i int) (Item, bool)

	// Hold, when set and true, keeps a press outside the list from
	// clearing the selection: a menu or dialog is open (the press belongs
	// to it).
	Hold func() bool
}

// Set is the selected keys, as a ui.Set a list can be given (SelectMany):
// Has(key) follows one key, Len() and Keys() the whole selection.
func (s *Selection) Set() *ui.Set[string] {
	if s.set == nil {
		s.set = ui.NewSet[string]()
	}
	return s.set
}

// Rows points the selection at the list's rows as they are now: keys in
// display order ("" for a row that cannot be selected) and itemAt, which
// returns a row's item (false for none). A list calls it whenever its rows
// change; it is not followed.
func (s *Selection) Rows(keys Rows, itemAt func(i int) (Item, bool)) {
	s.keys, s.item = keys, itemAt
}

// State is the selection as a value.
func (s *Selection) State() SelectionState {
	return SelectionState{keys: keySet(s.Set().PeekKeys()), anchor: s.anchor}
}

func keySet(keys []string) map[string]struct{} {
	m := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		m[k] = struct{}{}
	}
	return m
}

func (s *Selection) apply(next SelectionState) {
	s.anchor = next.anchor
	s.Set().Replace(next.Keys()...)
}

func sameSelection(a, b SelectionState) bool {
	if a.anchor != b.anchor || len(a.keys) != len(b.keys) {
		return false
	}
	for k := range a.keys {
		if _, ok := b.keys[k]; !ok {
			return false
		}
	}
	return true
}

// Len is how many rows are selected; read in a binding it follows the whole
// selection.
func (s *Selection) Len() int { return s.Set().Len() }

// Selected reports whether the row with key is selected; read in a binding
// it follows that key alone.
func (s *Selection) Selected(key string) bool { return key != "" && s.Set().Has(key) }

// Run is where row index sits in its run of selected rows; read in a binding
// it follows the row and its two neighbours.
func (s *Selection) Run(index int) Run {
	if s.keys == nil || index < 0 || index >= s.keys.Len() {
		return RunNone
	}
	key := s.keys.Key(index)
	if !s.Selected(key) {
		return RunNone
	}
	var before, after bool
	if index > 0 {
		before = s.Selected(s.keys.Key(index - 1))
	}
	if index+1 < s.keys.Len() {
		after = s.Selected(s.keys.Key(index + 1))
	}
	return runOf(before, after)
}

// Click applies a click on row index.
func (s *Selection) Click(index int, mods ClickMods) {
	if s.keys != nil {
		s.apply(s.State().Click(s.keys, index, mods))
	}
}

// MenuOn applies a context menu opened on row index (nothing for a nil
// selection: an item outside a list).
func (s *Selection) MenuOn(index int) {
	if s != nil && s.keys != nil {
		s.apply(s.State().MenuOn(s.keys, index))
	}
}

// Clear is Escape.
func (s *Selection) Clear() { s.apply(s.State().Cleared()) }

// Reset forgets the selection and the anchor (the list changed).
func (s *Selection) Reset() { s.apply(SelectionState{}) }

// ArrowTo is what an arrow key that moved the focus to row index does to the
// selection: Shift extends it to index, a plain arrow moves the anchor.
func (s *Selection) ArrowTo(index int, shift bool) {
	if s.keys == nil {
		return
	}
	if shift {
		s.apply(s.State().ExtendTo(s.keys, index))
		return
	}
	s.apply(s.State().MoveAnchor(index))
}

// Indices are the selected rows' positions in list order.
func (s *Selection) Indices() []int {
	if s.keys == nil {
		return nil
	}
	return s.State().SelectedIndices(s.keys)
}

// Items are the selected rows' items in list order with their positions
// (rows without an item are left out).
func (s *Selection) Items() (items []Item, indices []int) {
	for _, i := range s.Indices() {
		if s.item == nil {
			break
		}
		if it, ok := s.item(i); ok {
			items = append(items, it)
			indices = append(indices, i)
		}
	}
	return items, indices
}

// GroupWith is the selection as menus and drags use it: the selected items
// when two or more rows are selected including key, else ok is false (the
// row acts alone). It makes Selection a SelectionScope.
func (s *Selection) GroupWith(key string) (items []Item, indices []int, ok bool) {
	set := s.Set()
	if set.PeekLen() < 2 || !set.PeekHas(key) {
		return nil, nil, false
	}
	items, indices = s.Items()
	return items, indices, true
}

// Keys handles the selection's keys on el, a row (or a list) that holds the
// focus: Escape (with a selection), Ctrl+A and Ctrl+Space, which toggles the
// row focus returns. Shift+F10 and the menu key belong to the menus
// (ActionMenus.Row). Keys that reach el from a control inside it, as a
// button in a row, are not its: el must have the focus itself.
func (s *Selection) Keys(el ui.Element, focus func() int) ui.Element {
	return el.OnKey(func(ev ui.KeyEvent) bool {
		if !el.Focused() {
			return false
		}
		switch {
		case ev.Mods == 0 && ev.Key == ui.KeyEscape && s.Set().PeekLen() > 0:
			s.Clear()
		case ev.Mods == ui.Cmd && ev.Key == ui.KeyA && s.keys != nil:
			s.apply(s.State().SelectAll(s.keys))
		case ev.Mods == ui.Cmd && ev.Key == ui.KeySpace:
			s.Click(focus(), ClickMods{Toggle: true})
		default:
			return false
		}
		return true
	})
}

// OutsidePress clears the selection when a press lands outside root, the
// list's box, unless Hold says a menu or dialog is open.
func (s *Selection) OutsidePress(root ui.Element) ui.Element {
	return root.OnPressOutside(func() {
		if s.Set().PeekLen() == 0 {
			return
		}
		if s.Hold != nil && s.Hold() {
			return
		}
		s.apply(SelectionState{})
	})
}

// KeysOf builds row keys from per-row keys where a repeated key gets "#n"
// (a playlist's second copy of a song), as TrackList does for songs.
func KeysOf(n int, key func(i int) string) RowKeys {
	out := make(RowKeys, n)
	seen := map[string]int{}
	for i := range out {
		k := key(i)
		if k == "" {
			continue
		}
		seen[k]++
		if seen[k] > 1 {
			k += "#" + strconv.Itoa(seen[k])
		}
		out[i] = k
	}
	return out
}

package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// CoverRowOpts are the options of CoverRow.
type CoverRowOpts struct {
	CoverOpts
	// Rows is how many rows of tiles to show (0: one); a negative number
	// shows every tile.
	Rows int
	// All, when set, shows every tile while it returns true (a shelf's
	// "Show all"); it is followed.
	All func() bool
	// OnColumns reports how many tiles fit in one row, when it changes.
	OnColumns func(cols int)
}

// rows is how many rows of tiles to show now: negative for every tile.
func (o *CoverRowOpts) rows() int {
	if o.All != nil && o.All() {
		return -1
	}
	if o.Rows == 0 {
		return 1
	}
	return o.Rows
}

// listOf reads a ui.ListValue (a slice, or a function, signal or memo of one)
// as a function.
func listOf[T any, V ui.ListValue[T]](v V) func() []T {
	switch x := any(v).(type) {
	case []T:
		return func() []T { return x }
	case func() []T:
		return x
	case *ui.Signal[[]T]:
		return x.Get
	case *ui.Memo[[]T]:
		return x.Get
	}
	return func() []T { return nil }
}

// CoverRow is a shelf's tiles (v0.2.0's CoverRow): as many cover tiles as fit
// in o.Rows rows at the grid's tile size, never scrolling sideways; the rest
// are left out, but the covers of the next row are decoded while the shelf is
// on screen. Pair it with a Shelf's "See all". Tiles select, open their menu
// and drag as CoverGrid's, and each says its place among the tiles shown (not
// among the ones left out). Its width is its parent's. items is a slice, or a
// function, signal or memo of one, which the row follows.
func CoverRow[V ui.ListValue[CoverItem]](st *CoverState, items V, o CoverRowOpts) {
	get := listOf[CoverItem](items)
	root := ui.Column().Style(s.Width(s.Fill), s.Gap(TileGapY)).Role(ui.RoleTable).Label(o.Label)
	width := st.width.Track(root)
	cols := ui.NewMemo(func() int {
		w := width()
		if w <= 0 {
			return 0
		}
		c, _ := CoverColumns(w, o.Min)
		return c
	})
	// The columns are recorded outside the memos that read them.
	ui.Watch(cols.Get, func(c, _ int) { st.setColumns(c) })
	shown := ui.NewMemo(func() int {
		n, c := len(get()), cols.Get()
		if rows := o.rows(); rows > 0 {
			n = min(n, c*rows)
		}
		return n
	})
	chunks := ui.NewMemoFunc(func() []coverChunk {
		list, c, n := get(), cols.Get(), shown.Get()
		at := func(i int) *CoverItem { return &list[i] }
		st.setRows(n, at, o.Menus, o.Hold)
		if c <= 0 {
			return nil
		}
		_, size := CoverColumns(width(), o.Min)
		var out []coverChunk
		// One row for assistive technology per row of tiles.
		for r := 0; r*c < n; r++ {
			ch := coverChunk{row: r, start: r * c, size: size, count: n}
			for i := r * c; i < min(n, (r+1)*c); i++ {
				ch.tiles = append(ch.tiles, at(i))
			}
			out = append(out, ch)
		}
		return out
	}, nil)
	ui.Watch(cols.Get, func(c, _ int) {
		if c > 0 && o.OnColumns != nil {
			o.OnColumns(c)
		}
	})
	nav := &st.nav
	nav.Page, nav.Ends, nav.ScrollTo = 0, false, nil
	root.Children(func() {
		keptFor(chunks, func(ch coverChunk) int { return ch.row }, func(ch coverChunk) {
			ui.Row().Style(s.Gap(TileGapX), s.Align(s.Start)).Role(ui.RoleRow).Children(func() {
				for j, it := range ch.tiles {
					st.tile(&o.CoverOpts, it, ch.start+j, ch.count, ch.size)
				}
			})
		})
		st.Sel.OutsidePress(root)
		if o.Menus != nil && !o.NoPopup {
			o.Menus.Popup()
		}
	})
	// The next row, which "Show all" opens, is decoded while the shelf is on
	// screen: a shelf further down the page waits its turn.
	inView := root.InView(ui.InViewOptions{})
	ui.Effect(func() {
		list, n, c := get(), shown.Get(), cols.Get()
		if !inView.Get() || o.rows() < 0 || len(list) <= n || c <= 0 {
			return
		}
		_, size := CoverColumns(width(), o.Min)
		for i := n; i < min(len(list), n+c); i++ {
			st.prefetch(&o.CoverOpts, &list[i], size)
		}
	})
}

// HoverRow gives a list row the hover background while the pointer or the
// keyboard focus is on it or inside it, fading the change in, and returns
// whether it is (a row shows its actions then): a reader, followed in a
// binding. It takes the row's OnHover.
func HoverRow(row ui.Element) func() bool {
	hov := hoverOf(row)
	row.Style(s.Hover(s.Background(theme.C("hover"))), theme.FadeStyle("feedback"))
	return func() bool { return hov() || row.FocusWithin() }
}

// The functions below keep the theme scopes open where a list or a branch is
// declared (an album page's accent): the rows and branches they make run after
// the declaring call returned, when the scope is closed. Outside a scope
// theme.Keep returns the function itself.

// keptShow is ui.Show with its branches kept in the scopes open now.
func keptShow[V ui.BoolValue](cond V, then func(), otherwise ...func()) {
	kept := make([]func(), len(otherwise))
	for i, f := range otherwise {
		kept[i] = theme.Keep(f)
	}
	ui.Show(cond, theme.Keep(then), kept...)
}

// keptDynamic is ui.Dynamic with fn kept in the scopes open now.
func keptDynamic(fn func()) { ui.Dynamic(theme.Keep(fn)) }

// keptDynamicOn is ui.DynamicOn with fn kept in the scopes open now.
func keptDynamicOn[K comparable](key func() K, fn func(K)) { ui.DynamicOn(key, kept1(fn)) }

// keptFor is ui.For with its row kept in the scopes open now.
func keptFor[T any, K comparable, V ui.ListValue[T]](items V, key func(T) K, row func(item T)) {
	ui.For(items, key, kept1(row))
}

// kept1 wraps a one-argument row function to run in the scopes open now.
func kept1[A any](f func(A)) func(A) {
	var a A
	keep := theme.Keep(func() { f(a) })
	return func(x A) { a = x; keep() }
}

// kept2 wraps a two-argument row function to run in the scopes open now.
func kept2[A, B any](f func(A, B)) func(A, B) {
	var a A
	var b B
	keep := theme.Keep(func() { f(a, b) })
	return func(x A, y B) { a, b = x, y; keep() }
}

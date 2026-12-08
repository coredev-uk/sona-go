package discover

import (
	"reflect"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// pageView is a page's scroll container: its scroll place and its size as
// last laid out, which the gutter and the layouts that depend on the width
// follow. The zero value is ready; it outlives the page's visits.
type pageView struct{ kit.PageFrame }

// body builds a page: one scroll container holding the padded column of the
// page's content. identity says what the page shows (the route and what the
// URL chooses), so another list starts from its top. build gets the container
// as a kit.Pane (for virtual lists).
func (pg *pageView) body(identity func() string, build func(pane *kit.Pane)) {
	pg.Scroll(identity, func(pane *kit.Pane, _ func() float32) { build(pane) })
}

// masthead is a page's nameplate: the title at the display size and, on its
// baseline, the issue line (when the page was fetched; line follows what it
// reads), with the page's controls at the row's end. While the data loads,
// holding is a placeholder bar that keeps the line's place, so nothing moves
// when it lands.
func (d *discover) masthead(title string, line func() string, holding bool, actions func()) {
	tk := theme.Current()
	ui.Row().Key("masthead").Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(24), s.Margin(0, 0, 28, 0), s.NoShrink(true)).Children(func() {
		ui.Row().Key("name").Style(s.MinWidth(0), s.Shrink(1), s.Wrap(true), s.Align(s.Baseline)).Children(func() {
			h := theme.Text(title, "display").Style(s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleHeading).Level(1)
			if title == "" {
				h.Role(ui.RoleNone) // a page still loading has no title to read
			}
			switch {
			case holding:
				ui.Row().Style(s.Height(tk.Type["secondary"].LineHeight), s.Margin(0, 0, 0, 16), s.Align(s.Center)).Children(func() { kit.Bar(112, 12) })
			case line != nil:
				ui.Show(func() bool { return line() != "" }, func() {
					theme.Text(line, "secondary").Style(s.TextColor(theme.C("ink-muted")), s.Margin(0, 0, 0, 16))
				})
			}
		})
		if actions != nil {
			ui.Row().Key("actions").Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(actions)
		}
	})
}

// skeletonGeo is how many tiles of what width a shelf skeleton's row holds.
type skeletonGeo struct {
	n    int
	tile float32
}

// shelvesSkeleton is flat placeholder bars at the real sizes of a page of
// shelves: three shelf bars of ten tiles (a row of as many as fit), and, with
// hero, the banner above (v0.2.0's ShelvesSkeleton).
func (d *discover) shelvesSkeleton(m *kit.WidthTracker, hero bool) {
	tk := theme.Current()
	root := ui.Column().Key("skeleton").Style(s.Width(s.Fill), s.Gap(40)).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	width := m.Track(root)
	geo := ui.NewMemo(func() skeletonGeo {
		w := width()
		if w <= 0 {
			return skeletonGeo{} // the first frame measures; the next one builds the tiles
		}
		cols, tile := kit.CoverColumns(w, tk.Metric["tile-min"])
		return skeletonGeo{n: min(cols, 10), tile: tile}
	})
	root.Children(func() {
		if hero {
			ui.Box().Key("hero").Style(s.Width(s.Fill), s.AspectRatio(4.8), s.Radius(tk.Radius["sm"]), s.Background(theme.C("hover"))).Role(ui.RoleNone)
		}
		ui.DynamicOn(geo.Get, func(g skeletonGeo) {
			if g.n == 0 {
				return
			}
			for row := range 3 {
				ui.Column().Key(row).Children(func() {
					kit.Bar(160, 16).Style(s.Margin(0, 0, 12, 0))
					ui.Row().Key("tiles").Style(s.Gap(tk.Metric["tile-gap-x"])).Children(func() {
						for i := range g.n {
							ui.Column().Key(i).Style(s.Width(g.tile), s.NoShrink(true)).Children(func() {
								kit.Bar(g.tile, g.tile)
								kit.Bar(g.tile*0.75, 14).Style(s.Margin(8, 0, 0, 0))
								kit.Bar(g.tile*0.5, 12).Style(s.Margin(6, 0, 0, 0))
							})
						}
					})
				})
			}
		})
	})
}

// emptyPage is the page with no sections: "Nothing here right now".
func (d *discover) emptyPage() {
	kit.EmptyState(i18n.T("Nothing here right now"),
		i18n.T("Apple Music has no music on this page at the moment."), kit.EmptyOpts{Frame: kit.FrameCovers})
}

// loadState is what a page shows of its query.
type loadState int

const (
	stateLoaded loadState = iota
	stateFailed
	stateLoading
)

// resultOf is a query's result as a memo (read in a view's body, the query is
// read once; in the memo, it is followed).
func resultOf[T any](get func() store.Result[T]) *ui.Memo[store.Result[T]] {
	return ui.NewMemoFunc(get, nil)
}

// stateOf is which of the three a result is in: data (even while it
// refetches or fails again), an error with none, or loading.
func stateOf[T any](q *ui.Memo[store.Result[T]]) *ui.Memo[loadState] {
	return ui.NewMemo(func() loadState {
		r := q.Get()
		switch {
		case r.HasData:
			return stateLoaded
		case r.Err != nil:
			return stateFailed
		}
		return stateLoading
	})
}

// remakeOn makes build's elements with what follow gives, and makes them anew
// when that changes (deeply): a page's content over data that is rebuilt only
// when the data really changed. build tracks nothing.
func remakeOn[T any](follow func() T, build func(T)) {
	m := ui.NewMemoFunc(follow, func(a, b T) bool { return reflect.DeepEqual(a, b) })
	ui.Dynamic(func() {
		v := m.Get()
		ui.Untrack(func() struct{} {
			build(v)
			return struct{}{}
		})
	})
}

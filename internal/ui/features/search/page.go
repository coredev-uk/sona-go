package search

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// libraryPerKind is how many library matches per kind are asked for.
const libraryPerKind = 25

// browseSkeleton is how many placeholder tiles stand for the browse
// categories while they load.
const browseSkeleton = 12

// skeletonRows is how many placeholders each row of a grid of cols columns
// holds to show total of them: full rows, then what is left.
func skeletonRows(total, cols int) []int {
	rows := make([]int, 0, (total+cols-1)/cols)
	for ; total > 0; total -= cols {
		rows = append(rows, min(cols, total))
	}
	return rows
}

// pages is the state of the feature's pages: what lasts across visits (the
// kit's list states, the scroll places, the results kept on screen).
type pages struct {
	search  searchView
	group   groupView
	profile profileView
}

// pageView is the view state every search page keeps: the scroll place and the
// frame's elements, and the field's request to focus the first result.
type pageView struct {
	// Pos is the scroll place, made by the first frame.
	Pos *ui.ScrollState
	// box is the scroll container, as of the page made last; width and
	// outerW are its width and the width the page has with its rail, as
	// laid out (0 before the first frame).
	box           ui.Element
	width, outerW *ui.Signal[float32]
	// anchors are the places in the content the rail jumps to, by id.
	anchors map[string]ui.Element
	// claims are the results that take the focus Down asks for, first in
	// the page first.
	claims []*claim
}

type claim struct{ focus func() }

// claim registers focus as how the page's result that could take the focus
// Down asks for does it; the first made is the one asked, and a result that
// goes takes its claim with it.
func (pv *pageView) claim(focus func()) {
	c := &claim{focus}
	pv.claims = append(pv.claims, c)
	ui.OnCleanup(func() {
		for i, o := range pv.claims {
			if o == c {
				pv.claims = append(pv.claims[:i], pv.claims[i+1:]...)
				return
			}
		}
	})
}

// followResults moves the focus into the page's first result as the field
// asks (Down with its list closed).
func (s *search) followResults(pv *pageView) {
	first := true
	ui.Watch(s.field.toResults.Get, func(_, _ int) {
		if first {
			first = false
			return
		}
		if len(pv.claims) > 0 {
			pv.claims[0].focus()
		}
	})
}

// railWidth is the result groups' rail, beside the results column from
// narrow up.
const railWidth = 200

// narrow reports whether the page is narrower than the wide layout (the
// gutters shrink, the rail becomes a row of chips). Followed.
func (pv *pageView) narrow() bool {
	w := pv.outerW.Get()
	return w > 0 && w < kit.PageNarrow
}

// Gutter is the page's side padding: it follows the width the page has with
// its rail. Followed.
func (pv *pageView) Gutter() float32 { return kit.PageGutter(pv.outerW.Get()) }

// Inner is the width of the page's content. Followed.
func (pv *pageView) Inner() float32 {
	return pv.width.Get() - 2*pv.Gutter() - theme.Current().Metric["scrollbar"]
}

// framePage builds a page's frame, as PageFrame.Scroll does (one scroll
// container holding the page's column, the header scrolling with the
// content): when rail is not nil and hasRail holds on a wide page, it builds
// into a column left of the scroll container, which does not scroll with the
// content. identity names what the page lists: a change starts from the top.
func (s *search) framePage(pv *pageView, identity func() string, rail func(), hasRail func() bool, body func(pane *kit.Pane)) {
	if pv.Pos == nil {
		pv.Pos = ui.NewScrollState()
	}
	pv.anchors = map[string]ui.Element{}
	pv.claims = nil
	pv.width, pv.outerW = ui.NewSignal(float32(0)), ui.NewSignal(float32(0))
	ui.Watch(identity, func(id, prev string) {
		if prev != "" && id != prev {
			pv.Pos.ScrollTo(0, 0)
			clear(pv.anchors)
		}
	})
	outer := ui.Row().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0), style.Align(style.Stretch))
	// Size makes a reader of its own on each call: ask once.
	outerSize := outer.Size()
	ui.Watch(func() float32 { return outerSize.Get().Width }, func(w, _ float32) { pv.outerW.Set(w) })
	outer.Children(func() {
		if rail != nil {
			ui.Show(func() bool { return hasRail() && !pv.narrow() }, func() {
				ui.Column().Key("rail-slot").Style(style.Width(func() float32 { return railWidth + pv.Gutter() }), style.NoShrink(true),
					style.Dynamic(func() style.Attr {
						return style.Padding(kit.PagePadTop, 0, kit.PagePadBottom, pv.Gutter())
					})).Children(rail)
			})
		}
		box := kit.PageScroll(pv.Pos, pv.Gutter, body)
		pv.box = box
		boxSize := box.Size()
		ui.Watch(func() float32 { return boxSize.Get().Width }, func(w, _ float32) { pv.width.Set(w) })
	})
}

// anchored marks e as a place the rail jumps to.
func (pv *pageView) anchored(e ui.Element, id string) ui.Element {
	pv.anchors[id] = e
	ui.OnCleanup(func() {
		if pv.anchors[id] == e {
			delete(pv.anchors, id)
		}
	})
	return e
}

// jump scrolls the anchor to the top of the page (the room of the title's
// line above it) and moves the focus to it: as a group named label, so that
// what the focus lands on is read, and not a Tab stop.
func (pv *pageView) jump(id, label string) {
	e, ok := pv.anchors[id]
	if !ok {
		return
	}
	e.TabStop(false)
	e.FocusRing(false)
	e.Role(ui.RoleGroup)
	e.Label(label)
	top := e.Bounds().Y - pv.box.Bounds().Y + pv.Pos.Y()
	pv.Pos.ScrollTo(0, max(0, top-kit.PagePadTop))
	e.Focus(ui.FocusOptions{PreventScroll: true})
}

// current is the anchor the view is at: the last whose place is within a
// header's height of the top, of ids in page order. Followed (it moves with
// the scroll).
func (pv *pageView) current(ids []string) string {
	y := pv.Pos.Y()
	cur := ""
	for _, id := range ids {
		if e, ok := pv.anchors[id]; ok {
			if b := e.Bounds(); b.H > 0 && b.Y-pv.box.Bounds().Y+y <= y+kit.PagePadTop+24 {
				cur = id
			}
		}
	}
	return cur
}

// gridRow is one row of a grid: the cells it holds, in cols columns.
type gridRow[T any] struct {
	at    int
	cols  int
	cells []T
}

// grid lays the items out in cols equal columns (auto-fill: the last row's
// empty cells keep the others' width). It is one list named label, whose
// items are the cells.
func grid[T any](key, label string, cols func() int, gapX, gapY float32, items func() []T, cell func(it T)) {
	rows := ui.NewMemoFunc(func() []gridRow[T] {
		all, n := items(), max(1, cols())
		out := make([]gridRow[T], 0, (len(all)+n-1)/n)
		for at := 0; at < len(all); at += n {
			out = append(out, gridRow[T]{at: at / n, cols: n, cells: all[at:min(at+n, len(all))]})
		}
		return out
	}, nil)
	ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(gapY)).Role(ui.RoleList).Label(label).Children(func() {
		ui.For(rows, func(r gridRow[T]) int { return r.at }, func(r gridRow[T]) {
			ui.Row().Style(style.Width(style.Fill), style.Gap(gapX), style.Align(style.Start)).Children(func() {
				for i := range r.cols {
					col := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
					if i < len(r.cells) {
						col.Role(ui.RoleListItem).Children(func() { cell(r.cells[i]) })
					}
				}
			})
		})
	})
}

// itemMenus is the item menu of a list over its selection, made once; nil
// when the shell has no action registry.
func (s *search) itemMenus(m **kit.ActionMenus, sel kit.SelectionScope) *kit.ActionMenus {
	if s.env.Actions == nil {
		return nil
	}
	return kit.MenusIn(m, s.env.Actions, sel)
}

// songList is the songs of a result as v0.2.0's TrackList: number, artwork,
// artist and album columns. pending adds loading rows after the songs. songs
// and pending are followed. The list is made again when album, whether the
// Album column shows, changes.
func (s *search) songList(pv *pageView, st *kit.TrackListState, menus **kit.ActionMenus, pane *kit.Pane,
	ctx kit.ItemsCtx, songs func() []services.Song, pending func() int, album func() bool, label string, onPlay func(i int), onRange ...func(start, end int),
) {
	at := func(i int) *services.Song {
		if all := songs(); i < len(all) {
			return &all[i]
		}
		return nil
	}
	ui.DynamicOn(album, func(album bool) {
		o := s.env.TrackOpts(s.itemMenus(menus, &st.Sel), ctx.Restricted)
		o.Label = label
		o.Columns = kit.TrackColumns{RowNumbers: true, Artwork: true, Artist: true, Album: album}
		o.OnPlay = onPlay
		o.Pane = pane
		if len(onRange) > 0 {
			o.OnRange = onRange[0]
		}
		kit.TrackList(st, func() int { return len(songs()) + pending() }, at, o)
		pv.claim(func() { st.Nav().Want(0) })
	})
}

// searchView is the search page's state.
type searchView struct {
	pageView
	// rowMenus is the Top results rows' menu; menus the shelves' base menu.
	rowMenus, menus *kit.ActionMenus
	songMenus       *kit.ActionMenus
	libMenus        *kit.ActionMenus
	libSongMenus    *kit.ActionMenus
	songs, libSongs kit.TrackListState
	browse          kit.ItemGridState
	allSongs        *ui.Signal[bool]

	// The last catalog and library results shown, kept on screen while the
	// next ones load (keepPreviousData).
	prev    services.SearchResults
	hasPrev bool
	prevLib services.LibrarySearch
	hasLib  bool
}

// outcome names what a search found: the term and scope searched, and
// whether anything came back. The zero outcome is none yet.
type outcome struct {
	scope, q string
	none     bool
}

// announce reads out what a search found, once, when its results arrive
// (the results are Busy until then). text makes the words only when they are
// said.
func announce(of func() outcome, text func(o outcome) string) {
	c := ui.Current()
	ui.Watch(of, func(o, prev outcome) {
		if o != (outcome{}) && o != prev {
			c.Announce(text(o))
		}
	})
}

// resultsFor is what is said when a search found something.
func resultsFor(q string) string { return i18n.T("Results for “{q}”", "q", q) }

// searching says the page's next results are loading while the last ones stay
// on screen: a status of no size, read as "Searching" (the results are Busy).
func searching() {
	ui.Box().Key("searching").Style(style.Width(0), style.Height(0)).Role(ui.RoleStatus).Label(i18n.T("Searching"))
}

// pageKey is what the results column is made for.
type pageKey struct{ q, scope string }

// railState is what the rail and the narrow row list: the groups found.
type railState struct {
	entries []railEntry
	loading bool
}

func (a railState) equal(b railState) bool {
	if a.loading != b.loading || len(a.entries) != len(b.entries) {
		return false
	}
	for i := range a.entries {
		if a.entries[i] != b.entries[i] {
			return false
		}
	}
	return true
}

// searchPage is v0.2.0's SearchPage: the term as the title with the scope
// switch, then the recent searches and browse categories, or the results
// with the rail of their groups beside them.
func (s *search) searchPage(r *ui.Route) {
	v := &s.pages.search
	// The kit's list states belong to one making of the page; what lasts across
	// visits is the scroll place, the results kept on screen and the toggle.
	*v = searchView{allSongs: v.allSongs, prev: v.prev, hasPrev: v.hasPrev, prevLib: v.prevLib, hasLib: v.hasLib, pageView: pageView{Pos: v.Pos}}
	q := ui.NewMemo(func() string { return cleanTerm(r.Query("q")) })
	scope := ui.NewMemo(func() string { return cleanScope(r.Query("scope")) })
	s.followResults(&v.pageView)

	// What the term found is read before the frame is made: the rail beside
	// the results lists its groups.
	cat := ui.NewMemoFunc(func() catalogState {
		if q.Get() == "" || scope.Get() == scopeLibrary {
			return catalogState{}
		}
		return s.catalogState(q.Get())
	}, nil)
	lib := ui.NewMemoFunc(func() libraryState {
		if q.Get() == "" || scope.Get() != scopeLibrary {
			return libraryState{}
		}
		return s.libraryState(q.Get())
	}, nil)
	rail := ui.NewMemoFunc(func() railState {
		switch {
		case q.Get() == "":
			return railState{}
		case scope.Get() == scopeLibrary:
			ls := lib.Get()
			return railState{ls.entries(), ls.loading()}
		}
		cs := cat.Get()
		return railState{cs.entries(), cs.loading()}
	}, railState.equal)
	entries := func() []railEntry { return rail.Get().entries }
	hasRail := func() bool { rs := rail.Get(); return rs.loading || len(rs.entries) > 1 }
	s.announceResults(q, scope, cat, lib)

	s.framePage(&v.pageView, func() string { return scope.Get() + "\x00" + q.Get() }, func() {
		ui.Show(func() bool { return rail.Get().loading }, func() { railSkeleton() }, func() { s.railList(&v.pageView, entries) })
	}, hasRail, func(pane *kit.Pane) {
		s.queryHeader(q, scope)
		ui.Show(func() bool { return len(entries()) > 1 && v.narrow() }, func() { s.chipRow(&v.pageView, entries) })
		ui.DynamicOn(func() pageKey { return pageKey{q.Get(), scope.Get()} }, func(k pageKey) {
			switch {
			case k.q == "":
				s.emptyBody(pane, k.scope)
			case k.scope == scopeLibrary:
				s.libraryResults(pane, k.q, lib)
			default:
				s.catalogResults(pane, k.q, cat)
			}
		})
	})
}

// announceResults reads out the outcome of the search shown, when it is known.
func (s *search) announceResults(q, scope *ui.Memo[string], cat *ui.Memo[catalogState], lib *ui.Memo[libraryState]) {
	announce(func() outcome {
		switch {
		case q.Get() == "":
		case scope.Get() == scopeLibrary:
			if ls := lib.Get(); ls.fetched && !ls.loading() && !ls.failed() {
				return outcome{scopeLibrary, q.Get(), ls.empty()}
			}
		default:
			if cs := cat.Get(); cs.res.HasData {
				return outcome{scopeCatalog, q.Get(), len(cs.data.Sections) == 0}
			}
		}
		return outcome{}
	}, func(o outcome) string {
		if !o.none {
			return resultsFor(o.q)
		}
		if o.scope == scopeLibrary {
			return i18n.T("Nothing in your library for “{q}”", "q", o.q)
		}
		return i18n.T("Nothing on Apple Music for “{q}”", "q", o.q)
	})
}

// emptyBody is the page with no term: the recent searches, then the browse
// categories (Apple Music) or what the library search is.
func (s *search) emptyBody(pane *kit.Pane, scope string) {
	v := &s.pages.search
	shown := ui.NewMemo(func() bool { return len(recentEntries(s.recent().Data, scope)) > 0 })
	s.recentShelf(&v.pageView, scope, shown)
	if scope == scopeLibrary {
		ui.Show(shown.Get, func() { ui.Box().Style(style.Height(40)) })
		kit.EmptyState(i18n.T("Search your library"),
			i18n.T("Songs, albums, artists and playlists synced to this computer, matched as you type each word."), kit.EmptyOpts{})
		return
	}
	known := ui.NewMemo(func() bool { _, known := s.authStatus(); return known })
	ui.Show(known.Get, func() {
		ui.Show(shown.Get, func() { s.browseShelf(pane, false) }, func() { s.browseShelf(pane, true) })
	})
}

// opened is what opening a result remembers: the search that found it and
// the result.
func (s *search) opened(q, scope string) func(services.Item) {
	return func(it services.Item) {
		s.rememberTerm(q, scope)
		s.rememberItem(it, itemSource(it))
	}
}

// browseShelf is v0.2.0's Browse: the categories of the empty search page.
func (s *search) browseShelf(pane *kit.Pane, first bool) {
	v := &s.pages.search
	title := i18n.T("Browse Categories")
	res := ui.NewMemoFunc(func() store.Result[[]services.Item] { return s.browse() }, nil)
	kit.Shelf(kit.ShelfOpts{Title: title, First: first}, func() {
		ui.DynamicOn(func() string {
			r := res.Get()
			switch {
			case r.Err != nil && !r.HasData:
				return "failed"
			case !r.HasData:
				return "loading"
			}
			return "grid"
		}, func(state string) {
			switch state {
			case "failed":
				kit.QueryError(s.env.Queries, i18n.T("Couldn't load the categories"), res.Get, keyBrowse)
			case "loading":
				s.browseSkeleton(v)
			default:
				ctx := s.env.ItemsCtx(nil)
				ctx.OnOpen = func(it services.Item) { s.rememberItem(it, itemSource(it)) }
				items := func() []services.Item { return res.Get().Data }
				kit.ItemGrid(&v.browse, func() int { return len(items()) }, func(i int) *services.Item {
					if all := items(); i < len(all) {
						return &all[i]
					}
					return nil
				}, ctx, kit.ItemGridOpts{Label: title, Pane: pane})
				v.claim(func() { v.browse.Nav().Want(0) })
			}
		})
	})
}

// browseSkeleton is the browse categories while they load.
func (s *search) browseSkeleton(v *searchView) {
	ui.DynamicOn(func() int { cols, _ := kit.CoverColumns(v.Inner(), 160); return cols }, func(cols int) {
		_, tile := kit.CoverColumns(v.Inner(), 160)
		ui.Column().Key("browse-loading").Style(style.Width(style.Fill), style.Gap(24)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
			for r, n := range skeletonRows(browseSkeleton, cols) {
				ui.Row().Key(r).Style(style.Gap(24)).Children(func() {
					for range n {
						kit.Skeleton(tile, tile)
					}
				})
			}
		})
	})
}

// catalogState is what the Apple Music search of a term has so far: the
// results of the last term stay while this one loads.
type catalogState struct {
	res  store.Result[services.SearchResults]
	data services.SearchResults
	show bool
}

// catalogState reads the store: call it in a memo.
func (s *search) catalogState(q string) catalogState {
	v := &s.pages.search
	res := s.catalog(q)
	if res.HasData {
		v.prev, v.hasPrev = res.Data, true
	}
	cs := catalogState{res: res, data: res.Data, show: res.HasData}
	if !cs.show && res.Err == nil && v.hasPrev {
		cs.data, cs.show = v.prev, true
	}
	return cs
}

// loading: nothing to show yet.
func (cs catalogState) loading() bool { return !cs.show && cs.res.Err == nil }

// entries are the groups found, for the rail; none before there are results.
func (cs catalogState) entries() []railEntry {
	if !cs.show || (cs.res.Err != nil && !cs.res.HasData) {
		return nil
	}
	out := make([]railEntry, len(cs.data.Sections))
	for i, sec := range cs.data.Sections {
		out[i] = railEntry{id: groupID(sec.Group), title: groupTitle(sec.Group), count: len(sec.Items)}
	}
	return out
}

// catalogKind is the state of the Apple Music results of q.
func (s *search) catalogKind(cat *ui.Memo[catalogState]) func() string {
	signedIn := ui.NewMemo(func() bool {
		state, _ := s.authStatus()
		return account.HasAccount(state)
	})
	return func() string {
		cs := cat.Get()
		res := cs.res
		switch {
		case cs.loading():
			return "loading"
		case res.Err != nil && !res.HasData:
			code := services.CodeOf(res.Err)
			if !signedIn.Get() && (code == services.CodeNotFound || code == services.CodeUnauthorized) {
				return "signin"
			}
			return "failed"
		case len(cs.data.Sections) == 0:
			return "none"
		}
		return "results"
	}
}

// catalogResults is v0.2.0's CatalogResults.
func (s *search) catalogResults(pane *kit.Pane, q string, cat *ui.Memo[catalogState]) {
	v := &s.pages.search
	ui.DynamicOn(s.catalogKind(cat), func(kind string) {
		switch kind {
		case "loading":
			s.resultsSkeleton()
		case "signin":
			var action *kit.EmptyAction
			if s.env.Surfaces != nil {
				action = &kit.EmptyAction{Label: i18n.T("Sign in"), Run: s.env.Surfaces.OpenAccount}
			}
			s.noResults(i18n.T("Sign in to search Apple Music"),
				i18n.T("Searching the catalogue needs your account's storefront. Your library on this computer can be searched either way."),
				action)
		case "failed":
			kit.QueryError(s.env.Queries, i18n.T("Couldn't search Apple Music"), func() store.Result[services.SearchResults] { return cat.Get().res }, keyCatalogSearch(q))
		case "none":
			ui.Show(func() bool { return !cat.Get().res.HasData }, searching)
			s.noResults(i18n.T("Nothing on Apple Music for “{q}”", "q", q),
				i18n.T("Check the spelling, try fewer words, or search your library instead."),
				&kit.EmptyAction{Label: i18n.T("Search your library"), Run: func() { s.env.Nav.Replace(searchLocation(q, scopeLibrary)) }})
		default:
			ui.Show(func() bool { return !cat.Get().res.HasData }, searching) // the last term's results stay on screen meanwhile
			ctx := s.env.ItemsCtx(s.itemMenus(&v.menus, nil))
			ctx.OnOpen = s.opened(q, scopeCatalog)
			sections := func() []services.SearchSection { return cat.Get().data.Sections }
			ui.Column().Key("results").Style(style.Width(style.Fill)).Busy(func() bool { return !cat.Get().res.HasData }).Children(func() {
				ui.For(sections, func(sec services.SearchSection) string { return sec.Group }, func(sec services.SearchSection) {
					first := func() bool { all := sections(); return len(all) > 0 && all[0].Group == sec.Group }
					s.catalogSection(pane, ctx, q, sec, first)
				})
			})
		}
	})
}

// catalogSection is v0.2.0's CatalogSection: the Top results as the best
// match and rows, Songs as a track list, every other group as an item shelf.
func (s *search) catalogSection(pane *kit.Pane, ctx kit.ItemsCtx, q string, sec services.SearchSection, first func() bool) {
	v := &s.pages.search
	title := groupTitle(sec.Group)
	more := ""
	if seeAllWanted(sec) {
		more = groupLocation(sec.Group, q)
	}
	switch sec.Group {
	case "top":
		items := sec.Items[:min(len(sec.Items), topRows)]
		s.groupBlock(&v.pageView, sec.Group, title, first, func() {
			kit.Shelf(kit.ShelfOpts{Title: title, First: true}, func() {
				if len(items) > 0 {
					s.topResults(ctx, q, items)
				}
			})
		})
	case "song":
		var songs []services.Song
		var from []services.Item
		for _, it := range sec.Items {
			if it.Song != nil && len(songs) < songRows {
				songs = append(songs, *it.Song)
				from = append(from, it)
			}
		}
		s.groupBlock(&v.pageView, sec.Group, title, first, func() {
			kit.Shelf(kit.ShelfOpts{Title: title, First: true, More: s.seeAll(more)}, func() {
				s.songList(&v.pageView, &v.songs, &v.songMenus, pane, ctx, func() []services.Song { return songs }, func() int { return 0 },
					func() bool { return v.Inner() >= songAlbumFrom }, i18n.T("Songs matching {q}", "q", q), func(i int) {
						s.opened(q, scopeCatalog)(from[i])
						s.env.Queue.PlaySongs(songs, i, searchFrom)
					})
			})
		})
	default:
		st := new(kit.CoverShelfState) // a shelf's state belongs to the shelf made
		s.itemBlock(&v.pageView, st, sec.Group, title, func() []services.Item { return sec.Items }, ctx, more, first)
	}
}

// seeAll is a shelf's "See all" action to a page, nil for none.
func (s *search) seeAll(path string) func() {
	if path == "" {
		return nil
	}
	return func() { s.env.Nav.Push(path) }
}

// libraryState is what the library search of a term has so far.
type libraryState struct {
	res services.LibrarySearch
	err error
	ok  bool
	// fetched: the answer is this term's, not the last one's.
	fetched, fetching bool
}

// libraryState reads the store: call it in a memo.
func (s *search) libraryState(q string) libraryState {
	v := &s.pages.search
	res := s.librarySearch(q, libraryPerKind)
	if res.HasData {
		v.prevLib, v.hasLib = res.Data, true
	}
	ls := libraryState{res: res.Data, err: res.Err, ok: res.HasData, fetched: res.HasData, fetching: res.Fetching}
	if res.Err != nil && !res.HasData {
		return ls
	}
	if !ls.ok && v.hasLib {
		ls.res, ls.ok = v.prevLib, true
	}
	return ls
}

func (ls libraryState) failed() bool  { return ls.err != nil && !ls.fetched }
func (ls libraryState) loading() bool { return !ls.failed() && !ls.ok }
func (ls libraryState) empty() bool {
	r := ls.res
	return len(r.Songs)+len(r.Albums)+len(r.Artists)+len(r.Playlists) == 0
}

// entries are the groups found, for the rail.
func (ls libraryState) entries() []railEntry {
	if ls.failed() || !ls.ok {
		return nil
	}
	var out []railEntry
	for _, g := range []struct {
		key string
		n   int
	}{{"song", len(ls.res.Songs)}, {"artist", len(ls.res.Artists)}, {"album", len(ls.res.Albums)}, {"playlist", len(ls.res.Playlists)}} {
		if g.n > 0 {
			out = append(out, railEntry{id: groupID("lib:" + g.key), title: groupTitle(g.key), count: g.n})
		}
	}
	return out
}

// libraryResults is v0.2.0's LibraryResults: songs, artists, albums and
// playlists synced to this computer.
func (s *search) libraryResults(pane *kit.Pane, q string, lib *ui.Memo[libraryState]) {
	v := &s.pages.search
	ui.DynamicOn(func() string {
		switch ls := lib.Get(); {
		case ls.failed():
			return "failed"
		case ls.loading():
			return "loading"
		case ls.empty():
			return "none"
		}
		return "results"
	}, func(kind string) {
		switch kind {
		case "failed":
			kit.QueryFailed(s.env.Queries, i18n.T("Couldn't search your library"), func() error { return lib.Get().err }, store.LibrarySearch(q, libraryPerKind))
		case "loading":
			s.resultsSkeleton()
		case "none":
			ui.Show(func() bool { return !lib.Get().fetched }, searching)
			s.noResults(i18n.T("Nothing in your library for “{q}”", "q", q),
				i18n.T("Only what is synced to this computer is searched. Try Apple Music for everything else."),
				&kit.EmptyAction{Label: i18n.T("Search Apple Music"), Run: func() { s.env.Nav.Replace(searchLocation(q, scopeCatalog)) }})
		default:
			ui.Show(func() bool { return !lib.Get().fetched }, searching) // the last term's results stay on screen meanwhile
			ctx := s.env.ItemsCtx(s.itemMenus(&v.libMenus, nil))
			ctx.OnOpen = s.opened(q, scopeLibrary)
			ui.Column().Key("results").Style(style.Width(style.Fill)).Busy(func() bool { return !lib.Get().fetched }).Children(func() {
				s.libraryShelves(pane, ctx, q, lib)
			})
		}
	})
}

// libraryShelves are the library results' shelves: songs, then the artists,
// albums and playlists that were found.
func (s *search) libraryShelves(pane *kit.Pane, ctx kit.ItemsCtx, q string, lib *ui.Memo[libraryState]) {
	v := &s.pages.search
	res := func() services.LibrarySearch { return lib.Get().res }
	cards := ui.NewMemoFunc(func() [3][]services.Item {
		artists, albums, playlists, _ := libraryCards(res())
		return [3][]services.Item{artists, albums, playlists}
	}, nil)
	ui.Show(func() bool { return len(res().Songs) > 0 }, func() {
		songs := func() []services.Song {
			all := res().Songs
			if !v.allSongs.Get() {
				return all[:min(len(all), songRows)]
			}
			return all
		}
		s.groupBlock(&v.pageView, "lib:song", groupTitle("song"), func() bool { return true }, func() {
			kit.Shelf(kit.ShelfOpts{Title: groupTitle("song"), First: true, Actions: func() {
				ui.Show(func() bool { return len(res().Songs) > songRows }, func() {
					kit.ShelfToggle(func() string {
						if v.allSongs.Get() {
							return i18n.T("Show fewer")
						}
						return i18n.T("Show all {songCount}", "songCount", len(res().Songs))
					}, v.allSongs.Get).OnClick(func() { v.allSongs.Set(!v.allSongs.Peek()) })
				})
			}}, func() {
				s.songList(&v.pageView, &v.libSongs, &v.libSongMenus, pane, ctx, songs, func() int { return 0 },
					func() bool { return v.Inner() >= songAlbumFrom }, i18n.T("Library songs matching {q}", "q", q), func(i int) {
						s.rememberTerm(q, scopeLibrary)
						s.env.Queue.PlaySongs(res().Songs, i, searchFrom)
					})
			})
		})
	})
	for i, key := range []string{"artist", "album", "playlist"} {
		items := func() []services.Item { return cards.Get()[i] }
		first := func() bool {
			if len(res().Songs) > 0 {
				return false
			}
			for j := range i {
				if len(cards.Get()[j]) > 0 {
					return false
				}
			}
			return true
		}
		ui.Show(func() bool { return len(items()) > 0 }, func() {
			st := new(kit.CoverShelfState)
			s.itemBlock(&v.pageView, st, "lib:"+key, groupTitle(key), items, ctx, "", first)
		})
	}
}

package album

import (
	"context"
	"fmt"
	"hash/fnv"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/devstate"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The page's geometry, from AppShell's main and AlbumPage (DIPs).
const (
	padTop    = 28 // the listing's top, under the pane's edge
	padBottom = 48 // the page's last line, above the pane's edge
	// sidebarGuess stands for the sidebar and its line before the page has
	// been measured, so the first frame is already at the right layout.
	sidebarGuess = 233
	// clockStep is how often the countdown is re-read: to the minute, never
	// a ticking counter.
	clockStep = time.Minute
)

// album is the module's state: the services and what is shared by every
// page of it. What belongs to one page (the scroll place, the track list, the
// shelves) is its pageState; page makes a copy of the album for each page it
// builds, so a page kept mounted behind another keeps its own.
type album struct {
	env   *module.Env
	lib   libraryAPI
	cat   catalogAPI
	radio radioAPI
	// signIn opens the account dialog (the "not signed in" error's button);
	// nil leaves the button out.
	signIn func()
	now    func() time.Time

	// menus are the item menus of the head and the shelves (no selection):
	// each page has its own.
	menus *kit.ActionMenus

	reloaded  string    // the album whose release this page reloaded it for,
	reloadAt  time.Time // and when it last asked
	announced string    // the album whose release the page has announced
	tries     int       // how many times it has asked again since
	// waiting is the album the page counted down to, and waitSongs the IDs of
	// its songs that weren't out then.
	waiting   string
	waitSongs map[string]bool
	// release is withCatalogueRelease's answer, kept until its input changes.
	release releaseMemo
	// win is the window the page is in.
	win *ui.Context
	// gl and gr are the page's left and right gutters (the right one holds
	// the scrollbar): the pane has no padding of its own, so the band can
	// run to its edges and each part sets its own. Set as the content is made.
	gl, gr float32

	// scrolls are the places of the pages shown, by history location.
	scrolls *kit.PageMemory[*ui.ScrollState]

	// pageState is the page being built: another album is another state, so
	// opening one from another starts at its top.
	*pageState
}

// pageState is the state of one album's page.
type pageState struct {
	// Pos is the scroll place; sc the scroll container.
	Pos  *ui.ScrollState
	size ui.Reader[ui.Size]
	// trackMenus are the songs' item menus, over their selection.
	trackMenus *kit.ActionMenus

	tracks  kit.TrackListState
	shelves [6]kit.CoverShelfState
	// The list as the content built it, for the disc index.
	list listView
	// dissolve is the band's gradient into the ground, built once per theme.
	dissolve dissolve
	pane     *kit.Pane // the scroll container
	// pal is the cover's colours, built once per cover, theme and layout.
	pal palCache
	// clock is the time the page counts down from: re-read every minute.
	clock *ui.Signal[time.Time]
	// geo is the page's layout and gutter at the pane's size.
	geo *ui.Memo[geometry]
	// view is what the page shows of the query, the account and the clock,
	// followed: what changes the page's structure is its key (pageKey), the
	// rest (the songs, the countdown) is read from it by bindings.
	view *ui.Memo[*pageView]
}

// geometry is what the content is made for: remade only when it changes.
type geometry struct {
	lay    layout
	gutter float32
}

// Width and Height are the scroll container's size, zero until a frame laid
// it out. Followed.
func (st *pageState) Width() float32 { return st.size.Get().Width }

// Height is the scroll container's height. Followed.
func (st *pageState) Height() float32 { return st.size.Get().Height }

// listView is what the disc index needs of the track list.
type listView struct {
	count int
	at    func(i int) *services.Song
}

// push opens a page.
func (a *album) push(path string) { a.env.Nav.Push(path) }

// startClock keeps the clock the page counts down from, re-read every minute.
func (a *album) startClock() {
	c := ui.Current()
	st := a.pageState
	st.clock = ui.NewSignal(a.now())
	stopped := false
	var tick func()
	tick = func() {
		if stopped {
			return
		}
		st.clock.Set(a.now())
		c.After(clockStep, tick)
	}
	c.After(clockStep, tick)
	// The timer is let run out, not stopped: the page can be cleaned up
	// from outside whatever made the timer (a test's bubble).
	ui.OnCleanup(func() { stopped = true })
}

// forever: v0.2.0's queries are never stale (staleTime Infinity) until an
// event or Retry invalidates them.
var forever = store.Options{Stale: store.Forever}

// load is one album query, whatever its kind.
type load struct {
	detail   services.AlbumDetail
	page     *services.CatalogAlbum // Apple's page, when there is one
	cat      bool                   // detail is the catalogue page itself
	hasData  bool
	err      error
	fetching bool
	key      store.Key
}

// query is AlbumPage's data: a library id loads LibraryService.Album, a
// catalogue id CatalogService.Album, and a library album Apple Music also has
// loads its catalogue page for the sections.
func (a *album) query(id string) load {
	q := a.env.Queries
	if !isLibraryID(id) {
		key := store.CatalogAlbum(id)
		r := store.Use(q, key, func(ctx context.Context) (services.CatalogAlbum, error) { return a.cat.Album(ctx, id) }, forever)
		l := load{hasData: r.HasData, err: r.Err, fetching: r.Fetching, key: key, cat: true}
		if r.HasData {
			l.detail, l.page = r.Data.AlbumDetail, &r.Data
		}
		return l
	}
	key := store.LibraryAlbum(id)
	r := store.Use(q, key, func(ctx context.Context) (services.AlbumDetail, error) { return a.lib.Album(ctx, id) }, forever)
	l := load{hasData: r.HasData, err: r.Err, fetching: r.Fetching, key: key}
	if !r.HasData {
		return l
	}
	l.detail = r.Data
	if cid := r.Data.Album.CatalogID; cid != "" {
		linked := store.Use(q, store.CatalogAlbum(cid), func(ctx context.Context) (services.CatalogAlbum, error) { return a.cat.Album(ctx, cid) }, forever)
		if linked.HasData {
			l.page = &linked.Data
		}
	}
	return l
}

// page is AlbumPage: one scroll container holding the layout of the
// content's width.
func (a *album) page(r *ui.Route) {
	c := ui.Current()
	id := r.Param("id")
	// One state per album page: another album is another page, and a page
	// kept behind this one keeps its own.
	p := *a
	p.win = c
	st := &pageState{Pos: a.scrolls.At(a.env.Nav.Location(), ui.NewScrollState)}
	a.pageState, p.pageState = st, st
	p.menus = kit.NewActionMenus(a.env.Actions, nil)
	p.reloaded, p.reloadAt, p.announced, p.tries = "", time.Time{}, "", 0
	p.waiting, p.waitSongs, p.release = "", nil, releaseMemo{}
	kit.MenusIn(&st.trackMenus, p.env.Actions, &st.tracks.Sel)
	p.startClock()
	scrollbar := theme.Current().Metric["scrollbar"]
	st.geo = ui.NewMemo(func() geometry {
		width := st.Width()
		gutter := kit.PageGutter(width)
		if width == 0 {
			// Not measured yet: the window less the sidebar, so the first
			// frame is already at the right layout.
			width = c.Size().Get().Width - sidebarGuess
		}
		return geometry{albumLayout(width-2*gutter-scrollbar, st.Height()), gutter}
	})
	root := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0))
	root.Children(func() { p.scroll(id, func() string { return r.Query("song") }) })
	p.menus.Popup()
}

// scroll is the page's scroll container. The shared page frame pads its
// column, which the band (cut by the pane's edges) cannot sit inside, so the
// pane has no padding and each part sets its own; the page tracks the pane's
// place and size itself.
func (a *album) scroll(id string, highlight func() string) {
	st := a.pageState
	devstate.Scroll(st.Pos) // dev builds: the offset survives a restart
	sc := ui.ScrollView().TrackScroll(st.Pos).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0))
	st.size = sc.Size()
	st.pane = &kit.Pane{Pos: st.Pos, Bounds: sc.Bounds}
	scrollbar := theme.Current().Metric["scrollbar"]
	st.view = ui.NewMemoFunc(func() *pageView { return a.resolve(id) }, nil)
	// The page is made again only when its structure changes: the key is
	// what the structure is made of, so a refresh that brings the same
	// album, or the clock moving on, leaves the focus, the carets and the
	// scroll alone.
	key := ui.NewMemo(func() pageKey {
		g, v := st.geo.Get(), st.view.Get()
		k := pageKey{kind: v.kind, lay: g.lay, gutter: g.gutter, highlight: highlight()}
		switch v.kind {
		case viewError:
			k.sig = hashOf(fmt.Sprint(v.l.err), v.l.fetching)
		case viewLeft:
			k.sig = hashOf(v.l.detail.Album.CatalogID)
		case viewAlbum:
			k.sig = v.sig
		}
		return k
	})
	sc.Children(func() {
		ui.Column().Children(func() {
			ui.DynamicOn(key.Get, func(k pageKey) {
				a.gl, a.gr = k.gutter, k.gutter+scrollbar
				a.content(id, k)
			})
		})
	})
}

// viewKind is which page the query's state shows.
type viewKind uint8

const (
	viewSkeleton viewKind = iota
	viewError
	viewLeft
	viewAlbum
)

// pageView is the page's state of the world as of the last query, account and
// clock: the album's model when there is one.
type pageView struct {
	kind viewKind
	l    load
	m    *model
	auth services.AuthStatus
	// now is the clock's minute; sig the hash of what the album's structure
	// is made of.
	now time.Time
	sig uint64
}

// pageKey is what the page's structure depends on.
type pageKey struct {
	kind      viewKind
	lay       layout
	gutter    float32
	highlight string
	sig       uint64
}

func hashOf(parts ...any) uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprint(h, parts...)
	return h.Sum64()
}

// signature is a hash of what the album's page is made of apart from its
// songs (which the list follows) and the countdown (which its text follows):
// the album's own data, Apple's page, the account and, for an album not out
// yet, the day (tiles and headings say "Out 19 Nov").
func (m *model) signature(auth services.AuthStatus, now time.Time, video bool) uint64 {
	c := *m
	c.list, c.popular, c.page, c.share = nil, nil, nil, nil
	var page any
	if m.page != nil {
		page = *m.page
	}
	var sh any
	if m.share != nil {
		sh = *m.share
	}
	day := 0
	if m.upcoming || m.justOut {
		day = now.Year()*1000 + now.YearDay()
	}
	// The songs' flags that decide headings and rows' sublines.
	flags := make([]bool, 0, 2*len(m.list))
	for _, s := range m.list {
		flags = append(flags, s.Playable, s.Explicit)
	}
	return hashOf(fmt.Sprintf("%#v|%#v|%#v|%v|%v|%v|%v|%v", c, page, sh, auth.State, auth.Restricted, day, video, flags))
}

// resolve reads the query, the account and the clock into a view. It is
// followed (a memo): the clock is read only for an album that counts down or
// waits for its songs.
func (a *album) resolve(id string) *pageView {
	c := a.win
	l := a.query(id)
	now := a.clock.Peek()
	switch {
	case l.err != nil && !l.hasData:
		return &pageView{kind: viewError, l: l}
	case !l.hasData:
		return &pageView{kind: viewSkeleton, l: l}
	case l.err != nil && !l.cat && services.CodeOf(l.err) == services.CodeNotFound:
		// The library album left the library under the open page (its last
		// song was deleted): not an empty track list.
		return &pageView{kind: viewLeft, l: l}
	}
	if l.detail.Album.Prerelease || (l.page != nil && l.page.Album.Prerelease) || kit.IsUpcoming(l.detail.Album, now) || a.waiting == id {
		// An album not out yet counts down to the minute.
		now = a.clock.Get()
	}
	if !l.cat {
		l.detail = a.release.of(l.detail, l.page, now)
	}
	a.waitForSongs(&l.detail, id, now)
	// An album not out yet counts down to the minute; at its release the
	// page says so, announces it, and reloads the album so its songs become
	// playable, asking again every minute (at most maxWaitTries times) until
	// Apple's data catches up.
	if al := l.detail.Album; al.Prerelease && !kit.IsUpcoming(al, now) {
		if a.announced != id {
			a.announced = id
			c.Post(func() { c.Announce(i18n.T("{name} is out now", "name", al.Name)) })
		}
		switch {
		case a.reloaded != id:
			a.reloaded, a.reloadAt, a.tries = id, now, 1
			c.Post(func() { a.env.Queries.Invalidate(l.key) })
		case now.Sub(a.reloadAt) >= clockStep && a.tries < maxWaitTries:
			a.reloadAt, a.tries = now, a.tries+1
			c.Post(func() { a.env.Queries.Invalidate(l.key) })
		}
	} else if a.reloaded == id {
		a.reloaded, a.announced, a.tries = "", "", 0
	}
	auth := store.UseAuth(a.env.Queries, a.env.Core)
	m := newModel(l.detail, l.page, l.cat, now)
	return &pageView{kind: viewAlbum, l: l, m: &m, auth: auth.Data, now: now, sig: m.signature(auth.Data, now, a.env.Players.CanPlayVideo())}
}

// content makes the page for its structure: its skeleton, the error, or the
// album. What it reads of the view at once is what k was made from.
func (a *album) content(id string, k pageKey) {
	v := a.view.Peek()
	switch v.kind {
	case viewError:
		ui.Column().Style(style.Padding(padTop, a.gr, padBottom, a.gl)).Children(func() { a.errorBlock(v.l) })
	case viewSkeleton:
		a.skeleton(k.lay)
	case viewLeft:
		ui.Column().Style(style.Padding(padTop, a.gr, padBottom, a.gl)).Children(func() { a.leftLibrary(v.l) })
	default:
		a.body(v.m, k.lay, k.highlight, v.now, v.auth)
	}
}

// current is the album's model as the last query gave it, followed: for the
// songs and the countdown, which change without the page's structure.
func (a *album) current(was *model) func() *model {
	last := was
	return func() *model {
		if v := a.view.Get(); v.m != nil {
			last = v.m
		}
		return last
	}
}

// nowOf is the clock's minute as the last view saw it, followed.
func (a *album) nowOf() time.Time { return a.view.Get().now }

// maxWaitTries is how many times a page asks again, a minute apart, for the
// songs of an album that has come out.
const maxWaitTries = 30

// waitForSongs keeps an album that has come out on a page that counted down
// to it "just out" while the songs that were waiting are still unplayable.
// The service derives "not a prerelease" from the date alone, so once the
// release time has passed it says the album is out whether or not Apple has
// published the songs (they have no play parameters until it does): such an
// album is marked a prerelease again for the page, which then asks again
// (maxWaitTries times) instead of showing every song "Unavailable". An album
// the page didn't see upcoming is shown as it is.
func (a *album) waitForSongs(d *services.AlbumDetail, id string, now time.Time) {
	switch {
	case kit.IsUpcoming(d.Album, now):
		if a.waiting != id {
			a.waiting, a.waitSongs = id, map[string]bool{}
			for _, s := range d.Tracks {
				if !s.Playable {
					a.waitSongs[s.ID] = true
				}
			}
		}
	case a.waiting != id || d.Album.Prerelease:
	case a.tries < maxWaitTries && slices.ContainsFunc(d.Tracks, func(s services.Song) bool { return !s.Playable && a.waitSongs[s.ID] }):
		d.Album.Prerelease = true
	default:
		a.waiting, a.waitSongs = "", nil
	}
}

// errorBlock is DetailError: not found, signed out, or the failure with
// Retry; the way back is the library's Albums.
func (a *album) errorBlock(l load) {
	res := store.Result[struct{}]{Err: l.err, Fetching: l.fetching}
	back := kit.BackAction(i18n.T("Go to Albums"), "/library/albums", true, a.push)
	kit.DetailQueryError(kit.NounAlbum, a.env.Queries, func() store.Result[struct{}] { return res }, back, a.signIn, l.key)
}

// leftLibrary is the page of a library album that is no longer in the
// library: it says so, and offers the album's Apple Music page when it has
// one, else the way back to Albums.
func (a *album) leftLibrary(l load) {
	action := kit.BackAction(i18n.T("Go to Albums"), "/library/albums", true, a.push)
	if cid := l.detail.Album.CatalogID; cid != "" {
		action = kit.BackAction(i18n.T("Open on Apple Music"), "/album/"+cid, true, a.push)
	}
	kit.EmptyState(i18n.T("This album is no longer in your library"),
		i18n.T("Its last song was deleted from your library."), kit.EmptyOpts{Action: &action}).Style(style.Margin(8, 0, 0, 0))
}

// skeleton is the band, head and rows at their real sizes while the album
// loads: the same band and dissolve, the band a flat placeholder tone.
func (a *album) skeleton(lay layout) {
	hover := theme.C("hover")
	tone := theme.C("active")
	tk := theme.Current()
	cover := func() {
		ui.Box().Style(style.Width(lay.cover), style.Height(lay.cover), style.Radius(tk.Radius["sm"]), style.Background(tone), style.NoShrink(true))
	}
	head := func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Box().Style(style.Height(32), style.Width(style.Percent(60)), style.Radius(tk.Radius["sm"]), style.Background(tone))
			ui.Box().Style(style.Height(16), style.Width(style.Percent(45)), style.Radius(tk.Radius["sm"]), style.Background(tone), style.Margin(12, 0, 0, 0))
			ui.Box().Style(style.Height(12), style.Width(style.Percent(60)), style.Radius(tk.Radius["sm"]), style.Background(tone), style.Margin(8, 0, 0, 0))
			ui.Row().Style(style.Gap(8), style.Margin(24, 0, 0, 0)).Children(func() {
				ui.Box().Style(style.Width(40), style.Height(40), style.Radius(tk.Radius["full"]), style.Background(tone))
				ui.Box().Style(style.Width(96), style.Height(32), style.Radius(tk.Radius["md"]), style.Background(tone), style.NoShrink(true))
			})
		})
	}
	rows := func() {
		for i := range 8 {
			ui.Row().Key(i).Style(style.Width(style.Fill), style.Height(44), style.Padding(0, 8, 0, 8), style.Gap(16), style.Align(style.Center)).Children(func() {
				kit.Bar(20, 12)
				ui.Box().Style(style.Height(14), style.Width(style.Percent(float32(30+(i*17)%30))), style.Radius(tk.Radius["sm"]), style.Background(hover))
			})
		}
	}
	fade := lay.fade
	if theme.ReduceEffects() {
		fade = 0
	}
	root := ui.Column().Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	root.Children(func() {
		ui.Box().Key("band").Style(style.Width(style.Fill), style.Background(hover)).Children(func() {
			gap := float32(20)
			if lay.wide {
				gap = 40
			}
			ui.Row().Style(style.Width(style.Fill), style.Padding(padTop, a.gr, 0, a.gl), style.Gap(gap), style.Align(style.Start)).Children(func() {
				cover()
				head()
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(16+fade))
			if fade > 0 {
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(fade), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: a.dissolve.build()})).PassThrough(true)
			}
		})
		ui.Column().Style(style.Width(style.Fill), style.Padding(0, a.gr, 0, a.gl)).Children(rows)
	})
}

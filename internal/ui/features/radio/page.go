package radio

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// radioPage is the Radio page's state: its scroll container, the one item
// menu its lists share, and what each list keeps (selection, "show all").
type radioPage struct {
	kit.PageFrame
	menus *kit.ActionMenus
	board board
	// loading is the width the loading frames' columns follow.
	loadingBoard, loadingStations, loadingTiles kit.WidthTracker

	live kit.EditorialState
	// stations is the state of each local broadcasters list, by section.
	stations map[string]*kit.StationListState
	bands    map[string]*kit.EditorialState
	yours    kit.CoverShelfState
	// yoursMenus is the menu of "Your stations": its own selection.
	yoursMenus *kit.ActionMenus
}

// bandState is the state of a band's sections.
func (pg *radioPage) bandState(id bandID) *kit.EditorialState {
	return kit.Entry(&pg.bands, string(id))
}

// stationCover is a station as a cover tile (v0.2.0's RadioPage stationCover):
// its page and a play control, or, for a station with no page (a local
// broadcaster), the tile itself plays; its menu either way.
func (r *radio) stationCover(s services.Station) kit.CoverItem {
	item := kit.StationItem(s)
	sub := s.Tagline
	if sub == "" {
		sub = s.ShowName
	}
	if sub == "" {
		sub = s.Provider
	}
	tile := kit.CoverItem{Key: s.ID, Title: s.Name, Subtitle: sub, Art: s.Art.Medium, Motion: s.Motion, Item: &item}
	play := func() { r.playStation(s.ID, nil) }
	switch {
	case s.HasPage:
		tile.Open = func() { r.env.Nav.Push(stationURL(s.ID)) }
		// The tile names its play control "Play {label}".
		if s.Playable {
			tile.Play = &kit.CoverPlay{Label: s.Name, Run: play}
		}
	case s.Playable:
		tile.Open, tile.PlaysOnOpen = play, true
	}
	return tile
}

// allLive is true for a section Apple fills with its live stations, which the
// board above already lists.
func allLive(s services.Section) bool {
	if len(s.Items) == 0 {
		return false
	}
	for _, it := range s.Items {
		if it.Station == nil || it.Station.Kind != services.StationLive {
			return false
		}
	}
	return true
}

// failed is a query that has nothing to show and an error (TanStack's
// isError); pending one with neither.
func failed[T any](res store.Result[T]) bool  { return res.Err != nil && !res.HasData }
func pending[T any](res store.Result[T]) bool { return res.Err == nil && !res.HasData }

// placed is Apple's radio sections as the page places them: the live ones and
// the bands. It is worked out from sections (the page's, less the live
// stations the board already lists), told by src and board.
type placed struct {
	src   listKey[services.Section]
	board bool
	live  []services.Section
	bands []band
}

func samePlaced(a, b placed) bool { return a.src == b.src && a.board == b.board }

// radioData is what the Radio page follows: the sign-in state, the live
// stations, Apple's page, the user's own stations and where Apple's sections
// go.
type radioData struct {
	state    *ui.Memo[string]
	signedIn *ui.Memo[bool]
	live     *ui.Memo[store.Result[[]services.Station]]
	grouping *ui.Memo[store.Result[services.EditorialPage]]
	recent   *ui.Memo[store.Result[[]services.Station]]
	placed   *ui.Memo[placed]
}

func (r *radio) radioData() *radioData {
	d := &radioData{}
	d.state = ui.NewMemo(r.accountState)
	d.signedIn = ui.NewMemo(func() bool { return account.HasAccount(d.state.Get()) })
	d.live = ui.NewMemoFunc(r.live, nil)
	d.grouping = ui.NewMemoFunc(r.grouping, nil)
	// The user's stations are asked only when signed in.
	d.recent = ui.NewMemoFunc(func() store.Result[[]services.Station] {
		if !d.signedIn.Get() {
			return store.Result[[]services.Station]{}
		}
		return r.recent()
	}, nil)
	d.placed = ui.NewMemoFunc(func() placed {
		// Apple's page repeats the live stations (a featured row and a shelf);
		// the board already shows them, unless Sona couldn't list them.
		l := d.live.Get()
		board := l.HasData && len(l.Data) > 0
		all := d.grouping.Get().Data.Sections
		var sections []services.Section
		for _, s := range all {
			if !board || !allLive(s) {
				sections = append(sections, s)
			}
		}
		live, bands := placeSections(sections)
		return placed{src: keyOf(all), board: board, live: live, bands: bands}
	}, samePlaced)
	return d
}

// radioView is RadioPage: what's on air now first (Apple's live stations as a
// now-and-next board, then the local broadcasters), then Apple's radio page in
// bands: stations to tune to (the user's own first), shows and episodes, and
// the ways to browse further.
func (r *radio) radioView(_ *ui.Route) {
	pg := &r.radioPg
	d := r.radioData()
	kit.MenusIn(&pg.menus, r.env.Actions, nil)
	kit.MenusIn(&pg.yoursMenus, r.env.Actions, &pg.yours.Row.Sel)
	// The page's lists share one menu, whose popup is drawn once, last.
	ctx := r.env.ItemsCtx(pg.menus)
	ctx.NoPopup = true
	bothFailed := ui.NewMemo(func() bool { return failed(d.live.Get()) && failed(d.grouping.Get()) })
	retry := func() { r.env.Queries.Invalidate(keyLive, keyGrouping) }

	pg.Scroll(kit.Const("radio"), func(*kit.Pane, func() float32) {
		kit.PageHeader(i18n.T("Radio"), "", nil)
		ui.DynamicOn(bothFailed.Get, func(both bool) {
			if both {
				// Nothing on the page loaded: one block says so, not one per part.
				kit.ErrorBlock(i18n.T("Couldn't load Apple Music's radio"), func() error { return d.grouping.Get().Err }, kit.ErrorBlockOpts{
					OnRetry: retry, Retrying: func() bool { return d.live.Get().Fetching || d.grouping.Get().Fetching },
				})
				return
			}
			r.liveNow(d, ctx)
			r.bands(d, ctx)
			pg.menus.Popup()
		})
	})
}

// groupKind is how Apple's page has fared.
type groupKind int

const (
	groupPending groupKind = iota
	groupFailed
	groupLoaded
)

// bandsKey is what the bands below the board are made of.
type bandsKey struct {
	group    groupKind
	placed   listKey[services.Section]
	board    bool
	signedIn bool
	// out: known to be signed out, which "Your stations" says with the way in.
	out    bool
	recent listKey[services.Station]
}

// bands is Apple's radio page in bands, or its loading frame or its error.
func (r *radio) bands(d *radioData, ctx kit.ItemsCtx) {
	key := ui.NewMemo(func() bandsKey {
		g, pl, rc := d.grouping.Get(), d.placed.Get(), d.recent.Get()
		k := bandsKey{placed: pl.src, board: pl.board, signedIn: d.signedIn.Get(), out: isSignedOut(d.state.Get()), recent: keyOf(rc.Data)}
		switch {
		case pending(g):
			k.group = groupPending
		case failed(g):
			k.group = groupFailed
		default:
			k.group = groupLoaded
		}
		return k
	})
	ui.DynamicOn(key.Get, func(k bandsKey) {
		// "Your stations": the user's own, else the way to see them.
		recent := d.recent.Peek()
		hasYours := (k.signedIn && recent.HasData && len(recent.Data) > 0) || k.out
		yours := func() { r.yours(k.signedIn, recent.Data) }
		switch k.group {
		case groupPending:
			r.bandsSkeleton()
		case groupFailed:
			ui.Column().Key("grouping-error").Style(s.Margin(bandGap, 0, 0, 0)).Children(func() {
				if hasYours {
					ui.Column().Key("yours").Style(s.Margin(0, 0, 40, 0)).Children(yours)
				}
				kit.QueryError(r.env.Queries, i18n.T("Couldn't load Apple Music's radio page"), d.grouping.Get, keyGrouping)
			})
		default:
			for _, b := range d.placed.Peek().bands {
				lead := b.id == bandStations && hasYours
				if !lead && len(b.sections) == 0 {
					continue
				}
				r.band(b, lead, yours, ctx)
			}
		}
	})
}

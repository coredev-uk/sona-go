package kit

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The interaction-consistency review (#311) pins what each shared component
// does today for each gesture and each kind. The rule being reviewed: choosing
// a result opens it; Play plays; a track list's row plays (double-click or
// Enter); a modifier never does something a visible cue does not hint at.
// Where today's behaviour departs from it, the assertion carries a
// "DEPARTS:" comment, to be found (and flipped) when the behaviour is fixed.

// clickAtWith presses and releases the primary button at p with mods held.
func clickAtWith(tt *ui.Tester, mods ui.Modifiers, p ui.Point) {
	tt.Press(p, mods)
	tt.Release(p)
}

// iaRec is the recorder of the real app's players: what discover registers
// (songs, albums, playlists, music videos, a song list) and radio (stations).
// Artists and curators have no player, so they have no Play control; the
// recorder of the other items tests registers every kind.
func iaRec() *itemsRec {
	r := newItemsRec()
	p := &ItemPlayers{
		Capabilities: func() *services.Capabilities {
			return &services.Capabilities{Playback: services.PlaybackCapabilities{Video: r.hasVideo}}
		},
		Now: func() time.Time { return r.clock },
	}
	for _, kind := range []string{services.ItemSong, services.ItemAlbum, services.ItemPlaylist, services.ItemStation} {
		p.Register(kind, func(it services.Item) { r.played = append(r.played, it.Kind+":"+it.ID) })
	}
	p.RegisterSongs(func(songs []services.Song, start int, label string) {
		names := make([]string, len(songs))
		for i, s := range songs {
			names[i] = s.Name
		}
		r.songs = append(r.songs, label+"@"+songs[start].Name+"/"+names[0]+".."+names[len(names)-1])
	})
	p.RegisterVideo(func(v services.MusicVideo, _ ui.Element) { r.videos = append(r.videos, v.ID) })
	r.players = p
	return r
}

// iaFx is what the gestures since iaReset asked of the app, in one line:
// "nothing" when none did.
func iaFx(r *itemsRec) string {
	var out []string
	add := func(name string, v []string) {
		if len(v) > 0 {
			out = append(out, name+"="+strings.Join(v, ","))
		}
	}
	add("nav", r.nav)
	add("opened", r.opened)
	add("played", r.played)
	add("songs", r.songs)
	add("videos", r.videos)
	add("urls", r.urls)
	if r.toggles > 0 {
		out = append(out, fmt.Sprintf("toggles=%d", r.toggles))
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, " ")
}

func iaReset(r *itemsRec) {
	r.nav, r.urls, r.opened, r.played, r.songs, r.videos, r.toggles = nil, nil, nil, nil, nil, nil, 0
}

// iaMenus is an item menu for every kind that has one: the tests only ask
// whether a right-click opens it ("Do something").
func iaMenus() *ActionMenus {
	var defs []ActionDef
	for _, k := range itemKinds {
		defs = append(defs, ActionDef{
			ID: "test." + string(k), Target: k, Group: GroupItem,
			Label: func(*ActionContext) string { return "Do something" },
			Run:   func(*ActionContext) {},
		})
	}
	return NewActionMenus(NewActionRegistry(defs...), nil)
}

// iaTab presses Tab until the control called label has the focus, and reports
// whether it got it.
func iaTab(tt *ui.Tester, label string) bool {
	for range 40 {
		if tt.Focused(label) {
			return true
		}
		tt.Key(0, ui.KeyTab)
	}
	return false
}

// iaRole names what the control called label is on the accessibility tree:
// "link", "button", "group", "list item", "row" or "" when none of those has
// the name.
func iaRole(tt *ui.Tester, label string) string {
	for _, r := range []struct {
		role ui.AccessRole
		name string
	}{{ui.RoleLink, "link"}, {ui.RoleButton, "button"}, {ui.RoleGroup, "group"}, {ui.RoleListItem, "list item"}, {ui.RoleRow, "row"}} {
		if _, ok := tt.AccessByRole(r.role, label); ok {
			return r.name
		}
	}
	return ""
}

// iaDone is iaFx with the number of selected tiles or rows, when some are.
func iaDone(r *itemsRec, selected int) string {
	s := iaFx(r)
	switch {
	case selected == 0:
	case s == "nothing":
		s = fmt.Sprintf("sel=%d", selected)
	default:
		s += fmt.Sprintf(" sel=%d", selected)
	}
	return s
}

// iaRow is what each gesture did to one item of a shared component, and what
// the item looked like: the review's table, one row per surface and kind.
type iaRow struct {
	// role is what the item's opener is on the accessibility tree (link,
	// button, group); play is "disc" when it has a Play control of its own;
	// more is "button" when it has a "More for" button; menu is "opens" when
	// a right-click opens its menu.
	role, play, more, menu string
	// What the gestures asked of the app ("nothing" for none), with the number
	// of selected items when any.
	click, double, enter, shiftEnter, space string
	shiftClick, ctrlClick, playDisc         string
}

// iaSurface is a component built over one item, for iaDrive to drive.
type iaSurface struct {
	w, h int
	// mk builds a fresh page: what it builds in the context, and how many
	// items are selected (nil: the surface does not select).
	mk func() (build func(ctx ItemsCtx), selected func() int)
	// name is what the item is called; opener the name of its opener, a stop
	// of Tab; play the name of its Play control ("" for none to look for).
	name, opener, play string
	// at is where a pointer goes to choose the item.
	at func(tt *ui.Tester) (x, y float32)
	// tweak changes the page's context (what is playing, a route that is not
	// there).
	tweak func(*ItemsCtx)
}

// iaDrive drives the surface with each gesture, each on a fresh page, and
// reports what they did.
func iaDrive(t *testing.T, s iaSurface) iaRow {
	t.Helper()
	fresh := func() (*itemsApp, *ui.Tester, func() int) {
		build, selected := s.mk()
		a, tt := newItemsAppWith(t, s.w, s.h, nil, build, func(a *itemsApp) { a.rec, a.tweak, a.menus = iaRec(), s.tweak, iaMenus() })
		a.load(t, tt, 0)
		if selected == nil {
			selected = func() int { return 0 }
		}
		return a, tt, selected
	}
	gesture := func(do func(tt *ui.Tester)) string {
		a, tt, selected := fresh()
		do(tt)
		return iaDone(a.rec, selected())
	}
	key := func(mods ui.Modifiers, k ui.Key) string {
		a, tt, selected := fresh()
		if !iaTab(tt, s.opener) {
			return "not focusable"
		}
		tt.Key(mods, k)
		return iaDone(a.rec, selected())
	}
	click := func(mods ui.Modifiers, times int) string {
		return gesture(func(tt *ui.Tester) {
			x, y := s.at(tt)
			for i := range times {
				if i == 0 {
					clickAtWith(tt, mods, ui.Point{X: x, Y: y})
				} else {
					tt.ClickCount(ui.Point{X: x, Y: y}, i+1)
				}
			}
		})
	}
	var got iaRow
	_, tt, _ := fresh()
	got.role = iaRole(tt, s.opener)
	got.play = "none"
	if _, ok := tt.Find(s.play); ok && s.play != "" {
		got.play = "disc"
	}
	got.more = "none"
	if _, ok := tt.Find("More for " + s.name); ok {
		got.more = "button"
	}
	got.menu = "none"
	{
		_, tt, _ := fresh()
		x, y := s.at(tt)
		tt.RightClickAt(ui.Point{X: x, Y: y})
		tt.Frame()
		if tt.HasText("Do something") {
			got.menu = "opens"
		}
	}
	// A More button and the menus agree: wherever the surface has the button,
	// a right-click opens the menu, and so do Shift+F10 and the Menu key on
	// the opener when it is a stop of Tab (the buttons are not stops).
	if got.more == "button" {
		if got.menu != "opens" {
			t.Errorf("%s has a More button but a right-click opens no menu", s.name)
		}
		for _, k := range []struct {
			what string
			mods ui.Modifiers
			key  ui.Key
		}{{"Shift+F10", ui.Shift, ui.KeyF10}, {"the Menu key", 0, ui.KeyContextMenu}} {
			_, tt, _ := fresh()
			if !iaTab(tt, s.opener) {
				continue
			}
			tt.Key(k.mods, k.key)
			tt.Frame()
			if !tt.HasText("Do something") {
				t.Errorf("%s has a More button but %s on its opener opens no menu", s.name, k.what)
			}
		}
	}
	got.click = click(0, 1)
	got.double = click(0, 2)
	got.enter = key(0, ui.KeyEnter)
	got.shiftEnter = key(ui.Shift, ui.KeyEnter)
	got.space = key(0, ui.KeySpace)
	got.shiftClick = click(ui.Shift, 1)
	got.ctrlClick = click(ui.Cmd, 1)
	got.playDisc = "no control"
	if got.play == "disc" {
		got.playDisc = gesture(func(tt *ui.Tester) {
			if err := tt.Click(s.play); err != nil {
				t.Fatal(err)
			}
		})
	}
	return got
}

// iaDiff reports each gesture of got that is not what was pinned.
func iaDiff(t *testing.T, name string, got, want iaRow) {
	t.Helper()
	check := func(what, g, w string) {
		if g != w {
			t.Errorf("%s: %s: got %q, want %q", name, what, g, w)
		}
	}
	check("role", got.role, want.role)
	check("play", got.play, want.play)
	check("more", got.more, want.more)
	check("menu", got.menu, want.menu)
	check("click", got.click, want.click)
	check("double-click", got.double, want.double)
	check("Enter", got.enter, want.enter)
	check("Shift+Enter", got.shiftEnter, want.shiftEnter)
	check("Space", got.space, want.space)
	check("Shift+click", got.shiftClick, want.shiftClick)
	check("Ctrl+click", got.ctrlClick, want.ctrlClick)
	check("Play", got.playDisc, want.playDisc)
}

// iaUnderTitle is the point on a tile's title row, under the cover and clear
// of its play control: the tile's opener (every tile of the tests has the
// subtitle "sub").
func iaUnderTitle(tt *ui.Tester) (float32, float32) {
	r, ok := tt.Find("sub")
	if !ok {
		panic(fmt.Sprintf("no subtitle: %q", tt.Texts()))
	}
	return r.X + 20, r.Y - 10
}

// iaCoverShelf is an ItemShelf of just it.
func iaCoverShelf(it services.Item, opener, play string, tweak func(*ItemsCtx)) iaSurface {
	return iaSurface{
		w: 400, h: 400, name: it.Name, opener: opener, play: play, at: iaUnderTitle, tweak: tweak,
		mk: func() (func(ctx ItemsCtx), func() int) {
			st := &CoverShelfState{}
			return func(ctx ItemsCtx) {
				ItemShelf(st, "Shelf", []services.Item{it}, ctx, ItemShelfOpts{First: true})
			}, func() int { return st.Row.Sel.Len() }
		},
	}
}

// iaWideRow is a WideRow of just it (the card has the subtitle "sub").
func iaWideRow(it services.Item, opener, play string, tweak func(*ItemsCtx)) iaSurface {
	return iaSurface{
		w: 600, h: 400, name: it.Name, opener: opener, play: play, at: iaUnderTitle, tweak: tweak,
		mk: func() (func(ctx ItemsCtx), func() int) {
			st := &WideRowState{}
			return func(ctx ItemsCtx) {
				WideRow(st, []services.Item{it}, ctx, WideRowOpts{Title: "Hero", First: true, Min: 240, Ratio: 2})
			}, nil
		},
	}
}

// iaCenter is the middle of the control called label.
func iaCenter(label string) func(tt *ui.Tester) (float32, float32) {
	return func(tt *ui.Tester) (float32, float32) {
		r, ok := tt.Find(label)
		if !ok {
			panic(fmt.Sprintf("no %q: %q", label, tt.Texts()))
		}
		return r.X + r.W/2, r.Y + r.H/2
	}
}

// iaLinkList is a LinkList of just it.
func iaLinkList(it services.Item, opener string, tweak func(*ItemsCtx)) iaSurface {
	return iaSurface{
		w: 600, h: 300, name: it.Name, opener: opener, at: iaCenter(it.Name), tweak: tweak,
		mk: func() (func(ctx ItemsCtx), func() int) {
			st := &LinkListState{}
			return func(ctx ItemsCtx) {
				LinkList(st, []services.Item{it}, ctx, LinkListOpts{Title: "Explore", First: true})
			}, nil
		},
	}
}

// iaStationList is a StationList of just s; its player is the page's.
func iaStationList(s services.Station, opener, play string, tweak func(*ItemsCtx)) iaSurface {
	return iaSurface{
		w: 600, h: 300, name: s.Name, opener: opener, play: play, at: iaCenter(opener), tweak: tweak,
		mk: func() (func(ctx ItemsCtx), func() int) {
			st := &StationListState{}
			return func(ctx ItemsCtx) {
				StationList(st, []services.Station{s}, ctx, StationListOpts{
					Label: "Stations",
					OnPlay: func(s services.Station) {
						ctx.Players.PlayItem(services.Item{Kind: services.ItemStation, ID: s.ID, Station: &s})
					},
				})
			}, nil
		},
	}
}

// iaTrackShelf is a TrackShelf of three songs, the first of them driven.
func iaTrackShelf(tweak func(*ItemsCtx)) iaSurface {
	return iaSurface{
		w: 640, h: 500, name: "Song 1", opener: "Song 1", play: "Play Song 1", tweak: tweak,
		at: func(tt *ui.Tester) (float32, float32) {
			r, _ := tt.Find("Song 1")
			return r.X + 60, r.Y + 6
		},
		mk: func() (func(ctx ItemsCtx), func() int) {
			st := &TrackShelfState{}
			return func(ctx ItemsCtx) {
				TrackShelf(st, trackItems(3), ctx, TrackShelfOpts{Title: "Top Songs", First: true})
			}, func() int { return st.Sel.State().Len() }
		},
	}
}

// iaTrackRow is what each gesture did to a row of a TrackList, and to the
// artist and album cells of the row.
type iaTrackRow struct {
	click, double, enter, shiftEnter, space, ctrlSpace string
	shiftClick, ctrlClick, playButton, menu            string
	artist, artistDouble, artistShift, album           string
	albumShift                                         string
}

// iaTrackList drives a six-row TrackList (artist and album columns, the
// artist and the album open pages): the pointer gestures on row 2, the keys on
// row 0, the focused one.
func iaTrackList(t *testing.T) iaTrackRow {
	t.Helper()
	var albums []string
	fresh := func() (*collTrackApp, *ui.Tester) {
		albums = nil
		return newCollTrackApp(t, 6, 1000, 500, func(a *collTrackApp) {
			a.opts.OpenAlbum = func(id string) { albums = append(albums, id) }
			a.opts.Menus = iaMenus()
		})
	}
	fx := func(a *collTrackApp) string {
		var out []string
		if len(a.played) > 0 {
			out = append(out, fmt.Sprintf("played=%v", a.played))
		}
		if len(a.artists) > 0 {
			out = append(out, fmt.Sprintf("artists=%v", a.artists))
		}
		if len(albums) > 0 {
			out = append(out, fmt.Sprintf("albums=%v", albums))
		}
		if n := a.st.Sel.Len(); n > 0 {
			out = append(out, fmt.Sprintf("sel=%d", n))
		}
		if len(out) == 0 {
			return "nothing"
		}
		return strings.Join(out, " ")
	}
	gesture := func(do func(a *collTrackApp, tt *ui.Tester)) string {
		a, tt := fresh()
		tt.Frame()
		do(a, tt)
		return fx(a)
	}
	row := func(times int, mods ui.Modifiers, label string) string {
		return gesture(func(_ *collTrackApp, tt *ui.Tester) {
			x, y := collRowPos(t, tt, label)
			for i := range times {
				if i == 0 {
					clickAtWith(tt, mods, ui.Point{X: x, Y: y})
				} else {
					tt.ClickCount(ui.Point{X: x, Y: y}, i+1)
				}
			}
		})
	}
	cell := func(times int, mods ui.Modifiers, label string) string {
		return gesture(func(_ *collTrackApp, tt *ui.Tester) {
			x, y := collPos(t, tt, label)
			for i := range times {
				if i == 0 {
					clickAtWith(tt, mods, ui.Point{X: x, Y: y})
				} else {
					tt.ClickCount(ui.Point{X: x, Y: y}, i+1)
				}
			}
		})
	}
	key := func(mods ui.Modifiers, k ui.Key) string {
		return gesture(func(_ *collTrackApp, tt *ui.Tester) {
			if !iaTab(tt, "Song 0") {
				t.Fatal("Tab never reached the first row")
			}
			tt.Key(mods, k)
		})
	}
	var got iaTrackRow
	got.click = row(1, 0, "Song 2")
	got.double = row(2, 0, "Song 2")
	got.enter = key(0, ui.KeyEnter)
	got.shiftEnter = key(ui.Shift, ui.KeyEnter)
	got.space = key(0, ui.KeySpace)
	got.ctrlSpace = key(ui.Cmd, ui.KeySpace)
	got.shiftClick = row(1, ui.Shift, "Song 2")
	got.ctrlClick = row(1, ui.Cmd, "Song 2")
	got.playButton = gesture(func(_ *collTrackApp, tt *ui.Tester) {
		x, y := collRowPos(t, tt, "Song 2")
		tt.MoveTo(ui.Point{X: x, Y: y})
		tt.Frame()
		if err := tt.Click("Play Song 2"); err != nil {
			t.Fatal(err)
		}
	})
	got.menu = "none"
	{
		_, tt := fresh()
		tt.Frame()
		x, y := collRowPos(t, tt, "Song 2")
		tt.RightClickAt(ui.Point{X: x, Y: y})
		tt.Frame()
		if tt.HasText("Do something") {
			got.menu = "opens"
		}
	}
	got.artist = cell(1, 0, "Artist 2")
	got.artistDouble = cell(2, 0, "Artist 2")
	got.artistShift = cell(1, ui.Shift, "Artist 2")
	got.album = cell(1, 0, "Album 2")
	got.albumShift = cell(1, ui.Shift, "Album 2")
	return got
}

// iaUnderlined moves the pointer onto the item of the surface and reports
// whether its title is underlined: its row of pixels (under the cover, left of
// the more button) differs from the same row with the pointer away.
func iaUnderlined(t *testing.T, s iaSurface) bool {
	t.Helper()
	build, _ := s.mk()
	a, tt := newItemsAppWith(t, s.w, s.h, nil, build, func(a *itemsApp) { a.rec, a.tweak, a.menus = iaRec(), s.tweak, iaMenus() })
	a.load(t, tt, 0)
	sub, ok := tt.Find("sub")
	if !ok {
		t.Fatalf("no subtitle: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 1, Y: 1})
	tt.Frame()
	title := func() []color.RGBA {
		var px []color.RGBA
		img := tt.Image()
		for y := int(sub.Y) - 20; y < int(sub.Y); y++ {
			for x := int(sub.X); x < int(sub.X)+50; x++ {
				px = append(px, img.RGBAAt(x, y))
			}
		}
		return px
	}
	rest := title()
	x, y := s.at(tt)
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	return !slices.Equal(rest, title())
}

// iaKind is an item of one kind, and what its opener is called on each surface
// (the subtitle of the cover and card is "sub").
type iaKind struct {
	name string
	item services.Item
	// cover is the opener of its cover tile; link the opener of its link tile.
	cover, link string
}

func iaKinds() []iaKind {
	sub := func(it services.Item) services.Item { it.Subtitle = "sub"; return it }
	album := sub(albumItem(1))
	album.Name = "Album One"
	upcoming := services.Album{ID: "up1", Name: "Upcoming One", Prerelease: true, ReleaseAt: time.Date(2026, 11, 19, 0, 0, 0, 0, time.Local).UnixMilli()}
	return []iaKind{
		{"song", sub(songItem("1", "Song One", "Artist", false)), "Song One", "Song One"},
		{"album", album, "Album One", "Album One"},
		{"playlist", sub(services.Item{Kind: services.ItemPlaylist, ID: "pl1", Name: "Playlist One", Playlist: &services.Playlist{ID: "pl1", Name: "Playlist One"}}), "Playlist One", "Playlist One"},
		{"artist", sub(services.Item{Kind: services.ItemArtist, ID: "ar1", Name: "Artist One", Artist: &services.Artist{ID: "ar1", Name: "Artist One"}}), "Artist One", "Artist One"},
		{"station", sub(stationItem(true, true)), "Local FM", "Local FM"},
		{"station without a page", sub(stationItem(false, true)), "Local FM Play", "Local FM Play"},
		{"unplayable station without a page", sub(stationItem(false, false)), "Local FM Opens in your browser", "Local FM Opens in your browser"},
		{"music video", sub(services.Item{Kind: services.ItemMusicVideo, ID: "v1", Name: "Video One", MusicVideo: &services.MusicVideo{ID: "v1", Name: "Video One"}}), "Video One", "Video One"},
		{"curator", sub(services.Item{Kind: services.ItemCurator, ID: "cu1", Name: "Curator One"}), "Curator One", "Curator One"},
		{"upcoming album", sub(services.Item{Kind: services.ItemAlbum, ID: "up1", Name: "Upcoming One", Album: &upcoming}), "Upcoming One, Out Nov 19", "Upcoming One"},
		{"web link", sub(services.Item{Kind: services.ItemLink, Name: "Web One", URL: "https://example.com/c"}), "Web One Opens in your browser", "Web One Opens in your browser"},
		{"room", sub(services.Item{Kind: services.ItemRoom, ID: "r1", Name: "Room One"}), "Room One", "Room One"},
	}
}

// iaNoRoute is a page whose router has no pages: nothing it links to is routed.
func iaNoRoute(ctx *ItemsCtx) { ctx.HasRoute = func(string) bool { return false } }

// iaSteps runs a sequence of gestures on one page, each step saying what the
// page's recorder and selection hold after it.
type iaStep struct {
	what string
	do   func()
	want string
}

func iaRun(t *testing.T, r func() *itemsRec, sel func() SelectionState, steps []iaStep) {
	t.Helper()
	for _, s := range steps {
		iaReset(r())
		s.do()
		got := iaFx(r())
		if keys := sel().Keys(); len(keys) > 0 {
			got += " keys=" + strings.Join(keys, ",")
		}
		if got != s.want {
			t.Errorf("%s: got %q, want %q", s.what, got, s.want)
		}
	}
}

func TestInteractionCoverTilesSelectOnlyWithModifiersAndKeys(t *testing.T) {
	st := &CoverShelfState{}
	a, tt := newItemsAppWith(t, 3*160+2*24+48, 500, nil, func(ctx ItemsCtx) {
		ItemShelf(st, "Albums", albumItems(3), ctx, ItemShelfOpts{First: true})
	}, func(a *itemsApp) { a.rec, a.menus = iaRec(), iaMenus() })
	a.load(t, tt, 0)
	at := func(sub string) (float32, float32) {
		r, _ := tt.Find(sub)
		return r.X + 20, r.Y - 10
	}
	x1, y1 := at("Artist 1")
	x2, y2 := at("Artist 2")
	x3, y3 := at("Artist 3")
	iaRun(t, func() *itemsRec { return a.rec }, st.Row.Sel.State, []iaStep{
		// DEPARTS: nothing shows before a modifier-click that a tile can be selected (no checkbox, no hint); a plain click opens it.
		{"Ctrl+click tile 2", func() { clickAtWith(tt, ui.Cmd, ui.Point{X: x2, Y: y2}) }, "nothing keys=1:album:2"},
		{"Shift+click tile 3 (the range from the anchor)", func() { clickAtWith(tt, ui.Shift, ui.Point{X: x3, Y: y3}) }, "nothing keys=1:album:2,2:album:3"},
		{"click tile 1 (opens it, the selection stays)", func() { tt.ClickAt(ui.Point{X: x1, Y: y1}) }, "nav=/album/1 opened=album:1 keys=1:album:2,2:album:3"},
		{"Tab to tile 1", func() { iaTab(tt, "Album 1") }, "nothing keys=1:album:2,2:album:3"},
		{"Enter opens the focused tile, not the selection", func() { tt.Key(0, ui.KeyEnter) }, "nav=/album/1 opened=album:1 keys=1:album:2,2:album:3"},
		{"Ctrl+A", func() { tt.Key(ui.Cmd, ui.KeyA) }, "nothing keys=0:album:1,1:album:2,2:album:3"},
		{"Play disc of tile 2 plays that tile alone", func() { _ = tt.Click("Play Album 2") }, "opened=album:2 played=album:2 keys=0:album:1,1:album:2,2:album:3"},
		{"click tile 1 with all three selected", func() { tt.ClickAt(ui.Point{X: x1, Y: y1}) }, "nav=/album/1 opened=album:1 keys=0:album:1,1:album:2,2:album:3"},
		{"Escape", func() { tt.Key(0, ui.KeyEscape) }, "nothing"},
		{"Tab to tile 2", func() { iaTab(tt, "Album 2") }, "nothing"},
		{"Ctrl+Space toggles the focused tile", func() { tt.Key(ui.Cmd, ui.KeySpace) }, "nothing keys=1:album:2"},
		{"Space does nothing on a link tile", func() { tt.Key(0, ui.KeySpace) }, "nothing keys=1:album:2"},
		{"Shift+Right extends the selection", func() { tt.Key(ui.Shift, ui.KeyRight) }, "nothing keys=1:album:2,2:album:3"},
		{"Shift+Enter does nothing", func() { tt.Key(ui.Shift, ui.KeyEnter) }, "nothing keys=1:album:2,2:album:3"},
		{"a press outside the list clears it", func() { tt.ClickAt(ui.Point{X: 5, Y: 450}) }, "nothing"},
	})
}

// A tile's title underlines under the pointer when the tile opens, and not
// when its page is not routed.
func TestInteractionCoverTitlesUnderlineUnderThePointerOnlyWhenTheTileOpens(t *testing.T) {
	kinds := iaKinds()
	for _, k := range kinds {
		if !iaUnderlined(t, iaCoverShelf(k.item, k.cover, "", nil)) {
			t.Errorf("%s: a tile's title is not underlined under the pointer", k.name)
		}
	}
	song := kinds[0]
	// A tile whose page is not routed has no Open and is a plain group: its
	// title does not promise a link.
	if iaUnderlined(t, iaCoverShelf(song.item, song.cover, "", iaNoRoute)) {
		t.Errorf("a tile with no route is underlined under the pointer")
	}
}

// ItemGrid builds the tiles of ItemShelf: the same gestures do the same.
func TestInteractionItemGridTilesDoWhatShelfTilesDo(t *testing.T) {
	items := []services.Item{albumItem(1), iaKinds()[5].item}
	items[1].Subtitle = "sub2"
	var st ItemGridState
	a, tt := newItemsAppWith(t, 500, 500, nil, func(ctx ItemsCtx) {
		ItemGrid(&st, func() int { return len(items) }, func(i int) *services.Item { return &items[i] }, ctx, ItemGridOpts{Label: "Grid"})
	}, func(a *itemsApp) { a.rec, a.menus = iaRec(), iaMenus() })
	a.load(t, tt, 0)
	r1, _ := tt.Find("Artist 1")
	r2, _ := tt.Find("sub2")
	iaRun(t, func() *itemsRec { return a.rec }, st.Sel.State, []iaStep{
		{"click an album", func() { tt.ClickAt(ui.Point{X: r1.X + 20, Y: r1.Y - 10}) }, "nav=/album/1 opened=album:1"},
		{"Ctrl+click an album", func() { clickAtWith(tt, ui.Cmd, ui.Point{X: r1.X + 20, Y: r1.Y - 10}) }, "nothing keys=0:album:1"},
		{"its Play disc", func() { _ = tt.Click("Play Album 1") }, "opened=album:1 played=album:1 keys=0:album:1"},
		{"click a station without a page", func() { tt.ClickAt(ui.Point{X: r2.X + 20, Y: r2.Y - 10}) }, "opened=station:ra.1 played=station:ra.1 keys=0:album:1"},
		{"Enter on it", func() { iaTab(tt, "Local FM Play"); tt.Key(0, ui.KeyEnter) }, "opened=station:ra.1 played=station:ra.1 keys=0:album:1"},
	})
}

// CoverShelf is the tile without the item behind it: what a tile does follows
// from its Open, Play and PlaysOnOpen, and what the opener is on the
// accessibility tree from the same.
func TestInteractionCoverShelfTilesFollowTheirOpenPlayAndPlaysOnOpen(t *testing.T) {
	var opened, played []string
	st := &CoverShelfState{}
	album := AlbumItem(services.Album{ID: "1"})
	tiles := []CoverItem{
		{
			Key: "a", Title: "Openable", Subtitle: "s1", Item: &album, Open: func() { opened = append(opened, "a") },
			Play: &CoverPlay{Label: "Openable", Run: func() { played = append(played, "a") }},
		},
		{Key: "b", Title: "Closed", Subtitle: "s2", Item: &album},
		{Key: "c", Title: "Plays", Subtitle: "s3", PlaysOnOpen: true, Open: func() { played = append(played, "c") }},
		{Key: "d", Title: "No item", Subtitle: "s4", Open: func() { opened = append(opened, "d") }},
	}
	mt := newMainThread()
	art := newArtLoader(&fakeArt{}, mt.post, 2)
	t.Cleanup(art.Close)
	tt := ui.NewTester(func() {
		theme.Apply()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24)).Children(func() {
			CoverShelf(st, "Shelf", tiles, CoverShelfOpts{CoverOpts: CoverOpts{Label: "Shelf", Art: art, Menus: iaMenus()}, First: true})
		})
	}, 900, 400)
	tt.Frame()
	for _, c := range []struct{ opener, role string }{
		{"Openable", "link"}, {"Closed", "group"}, {"Plays Play", "button"}, {"No item", "link"},
	} {
		if got := iaRole(tt, c.opener); got != c.role {
			t.Errorf("%s: role %q, want %q", c.opener, got, c.role)
		}
	}
	got := func() string {
		s := fmt.Sprintf("opened=%v played=%v sel=%d", opened, played, st.Row.Sel.Len())
		opened, played = nil, nil
		return s
	}
	click := func(sub string, mods ui.Modifiers) string {
		r, _ := tt.Find(sub)
		clickAtWith(tt, mods, ui.Point{X: r.X + 20, Y: r.Y - 10})
		return got()
	}
	key := func(opener string, k ui.Key) string {
		if !iaTab(tt, opener) {
			return "not focusable"
		}
		tt.Key(0, k)
		return got()
	}
	for _, c := range []struct{ what, got, want string }{
		{"click a tile with Open", click("s1", 0), "opened=[a] played=[] sel=0"},
		{"Enter on it", key("Openable", ui.KeyEnter), "opened=[a] played=[] sel=0"},
		{"its Play control", func() string { _ = tt.Click("Play Openable"); return got() }(), "opened=[] played=[a] sel=0"},
		// DEPARTS: a tile with an item but no Open takes the focus and underlines on hover like a link, and does nothing on click or Enter.
		{"click a tile without Open", click("s2", 0), "opened=[] played=[] sel=0"},
		{"Enter on it", key("Closed", ui.KeyEnter), "opened=[] played=[] sel=0"},
		{"Ctrl+click it", click("s2", ui.Cmd), "opened=[] played=[] sel=1"},
		{"click a tile that plays on open", click("s3", 0), "opened=[] played=[c] sel=1"},
		{"Enter on it", key("Plays Play", ui.KeyEnter), "opened=[] played=[c] sel=1"},
		// A tile without an item cannot be selected: a modified click opens it.
		{"Ctrl+click a tile without an item", func() string { st.Row.Sel.Reset(); return click("s4", ui.Cmd) }(), "opened=[d] played=[] sel=0"},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.what, c.got, c.want)
		}
	}
}

// A song in a TrackShelf: its artist is a link, that opens the artist and
// does not play the song.
func TestInteractionTrackShelfArtistLinkOpensTheArtistAndTheRowStaysQuiet(t *testing.T) {
	a, tt := newItemsAppWith(t, 640, 500, nil, func(ctx ItemsCtx) {
		TrackShelf(&TrackShelfState{}, trackItems(3), ctx, TrackShelfOpts{Title: "Top Songs", First: true})
	}, func(a *itemsApp) { a.rec, a.menus = iaRec(), iaMenus() })
	a.load(t, tt, 0)
	r, _ := tt.Find("Artist 1")
	x, y := r.X+r.W/2, r.Y+r.H/2
	for _, c := range []struct {
		what string
		do   func()
		want string
	}{
		{"click the artist", func() { tt.ClickAt(ui.Point{X: x, Y: y}) }, "nav=/artist/ar1 opened=artist:ar1"},
		{"double-click the artist", func() { tt.ClickAt(ui.Point{X: x, Y: y}); tt.ClickCount(ui.Point{X: x, Y: y}, 2) }, "nav=/artist/ar1 opened=artist:ar1"},
		// The shelf selects its rows, so a modified click on the artist selects the row and opens nothing.
		{"Shift+click the artist", func() { clickAtWith(tt, ui.Shift, ui.Point{X: x, Y: y}) }, "nothing"},
	} {
		iaReset(a.rec)
		c.do()
		if got := iaFx(a.rec); got != c.want {
			t.Errorf("%s: got %q, want %q", c.what, got, c.want)
		}
	}
	// A right-click on the link is the row's: it opens the row's menu, and
	// goes nowhere.
	iaReset(a.rec)
	tt.RightClickAt(ui.Point{X: x, Y: y})
	tt.Frame()
	if !tt.HasText("Do something") {
		t.Errorf("a right-click on the artist link opened no menu; texts %q", tt.Texts())
	}
	if got := iaFx(a.rec); got != "nothing" {
		t.Errorf("a right-click on the artist link did %q", got)
	}
}

// iaCoverWant is every kind as a cover tile of an ItemShelf (the real app's players).
var iaCoverWant = map[string]iaRow{
	"song": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/song/1 opened=song:1",
		double:     "nav=/song/1 opened=song:1",
		enter:      "nav=/song/1 opened=song:1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "opened=song:1 played=song:1",
	},
	"album": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/album/1 opened=album:1",
		double:     "nav=/album/1 opened=album:1",
		enter:      "nav=/album/1 opened=album:1",
		shiftEnter: "nothing",
		space:      "nothing",
		// DEPARTS: a Shift/Ctrl+click selects the tile with no visible cue before it (no checkbox, no hint); the app-wide selection model, but nothing on the tile promises it.
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "opened=album:1 played=album:1",
	},
	"playlist": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/playlist/pl1 opened=playlist:pl1",
		double:     "nav=/playlist/pl1 opened=playlist:pl1",
		enter:      "nav=/playlist/pl1 opened=playlist:pl1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "opened=playlist:pl1 played=playlist:pl1",
	},
	"artist": {
		role: "link",
		// Artists and curators open only: no player is registered for them, so no tile, card or row draws a Play control (design.md, "Artists and curators open only").
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "nav=/artist/ar1 opened=artist:ar1",
		double:     "nav=/artist/ar1 opened=artist:ar1",
		enter:      "nav=/artist/ar1 opened=artist:ar1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "no control",
	},
	"station": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/station/ra.1 opened=station:ra.1",
		double:     "nav=/station/ra.1 opened=station:ra.1",
		enter:      "nav=/station/ra.1 opened=station:ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "opened=station:ra.1 played=station:ra.1",
	},
	"station without a page": {
		role:       "button",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 played=station:ra.1",
		double:     "opened=station:ra.1 played=station:ra.1",
		enter:      "opened=station:ra.1 played=station:ra.1",
		shiftEnter: "nothing",
		space:      "opened=station:ra.1 played=station:ra.1",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "no control",
	},
	"unplayable station without a page": {
		role:       "link",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		double:     "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		enter:      "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "no control",
	},
	"music video": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/music-video/v1 opened=music-video:v1",
		double:     "nav=/music-video/v1 opened=music-video:v1",
		enter:      "nav=/music-video/v1 opened=music-video:v1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "opened=music-video:v1 videos=v1",
	},
	"curator": {
		role: "link",
		// Artists and curators open only: no player is registered for them, so no tile, card or row draws a Play control (design.md, "Artists and curators open only").
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/curator/cu1 opened=curator:cu1",
		double:     "nav=/curator/cu1 opened=curator:cu1",
		enter:      "nav=/curator/cu1 opened=curator:cu1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/curator/cu1 opened=curator:cu1",
		ctrlClick:  "nav=/curator/cu1 opened=curator:cu1",
		playDisc:   "no control",
	},
	"upcoming album": {
		role:       "link",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "nav=/album/up1 opened=album:up1",
		double:     "nav=/album/up1 opened=album:up1",
		enter:      "nav=/album/up1 opened=album:up1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "no control",
	},
	"web link": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "opened=link: urls=https://example.com/c",
		double:     "opened=link: urls=https://example.com/c",
		enter:      "opened=link: urls=https://example.com/c",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "opened=link: urls=https://example.com/c",
		ctrlClick:  "opened=link: urls=https://example.com/c",
		playDisc:   "no control",
	},
	"room": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/room/r1 opened=room:r1",
		double:     "nav=/room/r1 opened=room:r1",
		enter:      "nav=/room/r1 opened=room:r1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/room/r1 opened=room:r1",
		ctrlClick:  "nav=/room/r1 opened=room:r1",
		playDisc:   "no control",
	},
	"song without a route": {
		role:       "group",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nothing",
		double:     "nothing",
		enter:      "nothing",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "opened=song:1 played=song:1",
	},
}

// iaWideWant is every kind as a WideRow card.
var iaWideWant = map[string]iaRow{
	"song": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/song/1 opened=song:1",
		double:     "nav=/song/1 opened=song:1",
		enter:      "nav=/song/1 opened=song:1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/song/1 opened=song:1",
		ctrlClick:  "nav=/song/1 opened=song:1",
		playDisc:   "played=song:1",
	},
	"album": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/album/1 opened=album:1",
		double:     "nav=/album/1 opened=album:1",
		enter:      "nav=/album/1 opened=album:1",
		shiftEnter: "nothing",
		space:      "nothing",
		// A card (tile) that cannot be selected opens on a modified click as on a plain one.
		shiftClick: "nav=/album/1 opened=album:1",
		ctrlClick:  "nav=/album/1 opened=album:1",
		playDisc:   "played=album:1",
	},
	"playlist": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/playlist/pl1 opened=playlist:pl1",
		double:     "nav=/playlist/pl1 opened=playlist:pl1",
		enter:      "nav=/playlist/pl1 opened=playlist:pl1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/playlist/pl1 opened=playlist:pl1",
		ctrlClick:  "nav=/playlist/pl1 opened=playlist:pl1",
		playDisc:   "played=playlist:pl1",
	},
	"artist": {
		role: "link",
		// Artists and curators open only: no player is registered for them, so no tile, card or row draws a Play control (design.md, "Artists and curators open only").
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "nav=/artist/ar1 opened=artist:ar1",
		double:     "nav=/artist/ar1 opened=artist:ar1",
		enter:      "nav=/artist/ar1 opened=artist:ar1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/artist/ar1 opened=artist:ar1",
		ctrlClick:  "nav=/artist/ar1 opened=artist:ar1",
		playDisc:   "no control",
	},
	"station": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/station/ra.1 opened=station:ra.1",
		double:     "nav=/station/ra.1 opened=station:ra.1",
		enter:      "nav=/station/ra.1 opened=station:ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/station/ra.1 opened=station:ra.1",
		ctrlClick:  "nav=/station/ra.1 opened=station:ra.1",
		playDisc:   "played=station:ra.1",
	},
	"station without a page": {
		role:       "button",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 played=station:ra.1",
		double:     "opened=station:ra.1 played=station:ra.1",
		enter:      "opened=station:ra.1 played=station:ra.1",
		shiftEnter: "nothing",
		space:      "opened=station:ra.1 played=station:ra.1",
		shiftClick: "opened=station:ra.1 played=station:ra.1",
		ctrlClick:  "opened=station:ra.1 played=station:ra.1",
		playDisc:   "no control",
	},
	"unplayable station without a page": {
		role:       "link",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		double:     "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		enter:      "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		ctrlClick:  "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		playDisc:   "no control",
	},
	"music video": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/music-video/v1 opened=music-video:v1",
		double:     "nav=/music-video/v1 opened=music-video:v1",
		enter:      "nav=/music-video/v1 opened=music-video:v1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/music-video/v1 opened=music-video:v1",
		ctrlClick:  "nav=/music-video/v1 opened=music-video:v1",
		playDisc:   "videos=v1",
	},
	"curator": {
		role: "link",
		// Artists and curators open only: no player is registered for them, so no tile, card or row draws a Play control (design.md, "Artists and curators open only").
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/curator/cu1 opened=curator:cu1",
		double:     "nav=/curator/cu1 opened=curator:cu1",
		enter:      "nav=/curator/cu1 opened=curator:cu1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/curator/cu1 opened=curator:cu1",
		ctrlClick:  "nav=/curator/cu1 opened=curator:cu1",
		playDisc:   "no control",
	},
	"upcoming album": {
		role:       "link",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "nav=/album/up1 opened=album:up1",
		double:     "nav=/album/up1 opened=album:up1",
		enter:      "nav=/album/up1 opened=album:up1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/album/up1 opened=album:up1",
		ctrlClick:  "nav=/album/up1 opened=album:up1",
		playDisc:   "no control",
	},
	"web link": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "opened=link: urls=https://example.com/c",
		double:     "opened=link: urls=https://example.com/c",
		enter:      "opened=link: urls=https://example.com/c",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "opened=link: urls=https://example.com/c",
		ctrlClick:  "opened=link: urls=https://example.com/c",
		playDisc:   "no control",
	},
	"room": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/room/r1 opened=room:r1",
		double:     "nav=/room/r1 opened=room:r1",
		enter:      "nav=/room/r1 opened=room:r1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/room/r1 opened=room:r1",
		ctrlClick:  "nav=/room/r1 opened=room:r1",
		playDisc:   "no control",
	},
	"song without a route": {
		role:       "group",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nothing",
		double:     "nothing",
		enter:      "not focusable",
		shiftEnter: "not focusable",
		space:      "not focusable",
		shiftClick: "nothing",
		ctrlClick:  "nothing",
		playDisc:   "played=song:1",
	},
}

// iaLinkWant is every kind as a LinkList tile.
var iaLinkWant = map[string]iaRow{
	"song": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/song/1 opened=song:1",
		double:     "nav=/song/1 opened=song:1",
		enter:      "nav=/song/1 opened=song:1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/song/1 opened=song:1",
		ctrlClick:  "nav=/song/1 opened=song:1",
		playDisc:   "no control",
	},
	"album": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/album/1 opened=album:1",
		double:     "nav=/album/1 opened=album:1",
		enter:      "nav=/album/1 opened=album:1",
		shiftEnter: "nothing",
		space:      "nothing",
		// A card (tile) that cannot be selected opens on a modified click as on a plain one.
		shiftClick: "nav=/album/1 opened=album:1",
		ctrlClick:  "nav=/album/1 opened=album:1",
		playDisc:   "no control",
	},
	"playlist": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/playlist/pl1 opened=playlist:pl1",
		double:     "nav=/playlist/pl1 opened=playlist:pl1",
		enter:      "nav=/playlist/pl1 opened=playlist:pl1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/playlist/pl1 opened=playlist:pl1",
		ctrlClick:  "nav=/playlist/pl1 opened=playlist:pl1",
		playDisc:   "no control",
	},
	"artist": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/artist/ar1 opened=artist:ar1",
		double:     "nav=/artist/ar1 opened=artist:ar1",
		enter:      "nav=/artist/ar1 opened=artist:ar1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/artist/ar1 opened=artist:ar1",
		ctrlClick:  "nav=/artist/ar1 opened=artist:ar1",
		playDisc:   "no control",
	},
	"station": {
		role: "link",
		// DEPARTS: a station with a page has no Play control in LinkList while its cover tile, WideRow card and StationList row have one.
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/station/ra.1 opened=station:ra.1",
		double:     "nav=/station/ra.1 opened=station:ra.1",
		enter:      "nav=/station/ra.1 opened=station:ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/station/ra.1 opened=station:ra.1",
		ctrlClick:  "nav=/station/ra.1 opened=station:ra.1",
		playDisc:   "no control",
	},
	"station without a page": {
		role:       "button",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "opened=station:ra.1 played=station:ra.1",
		double:     "opened=station:ra.1 played=station:ra.1",
		enter:      "opened=station:ra.1 played=station:ra.1",
		shiftEnter: "nothing",
		space:      "opened=station:ra.1 played=station:ra.1",
		shiftClick: "opened=station:ra.1 played=station:ra.1",
		ctrlClick:  "opened=station:ra.1 played=station:ra.1",
		playDisc:   "no control",
	},
	"unplayable station without a page": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		double:     "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		enter:      "not focusable",
		shiftEnter: "not focusable",
		space:      "not focusable",
		shiftClick: "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		ctrlClick:  "opened=station:ra.1 urls=https://music.apple.com/gb/station/local-fm/ra.1",
		playDisc:   "no control",
	},
	"music video": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/music-video/v1 opened=music-video:v1",
		double:     "nav=/music-video/v1 opened=music-video:v1",
		enter:      "nav=/music-video/v1 opened=music-video:v1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/music-video/v1 opened=music-video:v1",
		ctrlClick:  "nav=/music-video/v1 opened=music-video:v1",
		playDisc:   "no control",
	},
	"curator": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/curator/cu1 opened=curator:cu1",
		double:     "nav=/curator/cu1 opened=curator:cu1",
		enter:      "nav=/curator/cu1 opened=curator:cu1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/curator/cu1 opened=curator:cu1",
		ctrlClick:  "nav=/curator/cu1 opened=curator:cu1",
		playDisc:   "no control",
	},
	"upcoming album": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/album/up1 opened=album:up1",
		double:     "nav=/album/up1 opened=album:up1",
		enter:      "nav=/album/up1 opened=album:up1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/album/up1 opened=album:up1",
		ctrlClick:  "nav=/album/up1 opened=album:up1",
		playDisc:   "no control",
	},
	"web link": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "opened=link: urls=https://example.com/c",
		double:     "opened=link: urls=https://example.com/c",
		enter:      "not focusable",
		shiftEnter: "not focusable",
		space:      "not focusable",
		shiftClick: "opened=link: urls=https://example.com/c",
		ctrlClick:  "opened=link: urls=https://example.com/c",
		playDisc:   "no control",
	},
	"room": {
		role:       "link",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nav=/room/r1 opened=room:r1",
		double:     "nav=/room/r1 opened=room:r1",
		enter:      "nav=/room/r1 opened=room:r1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/room/r1 opened=room:r1",
		ctrlClick:  "nav=/room/r1 opened=room:r1",
		playDisc:   "no control",
	},
	"room without a route": {
		role:       "list item",
		play:       "none",
		more:       "none",
		menu:       "none",
		click:      "nothing",
		double:     "nothing",
		enter:      "not focusable",
		shiftEnter: "not focusable",
		space:      "not focusable",
		shiftClick: "nothing",
		ctrlClick:  "nothing",
		playDisc:   "no control",
	},
}

// iaStationWant is a station as a StationList row.
var iaStationWant = map[string]iaRow{
	"with a page": {
		role: "link",
		play: "disc",
		more: "button",
		menu: "opens",
		// DEPARTS: OnOpen does not run (search does not remember the station); cover tiles and WideRow cards run it (collections_items_stations.go:164 ctx.nav only).
		click:      "nav=/station/ra.1 opened=station:ra.1",
		double:     "nav=/station/ra.1 opened=station:ra.1",
		enter:      "nav=/station/ra.1 opened=station:ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/station/ra.1 opened=station:ra.1",
		ctrlClick:  "nav=/station/ra.1 opened=station:ra.1",
		playDisc:   "opened=station:ra.1 played=station:ra.1",
	},
	"without a page": {
		role:       "button",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 played=station:ra.1",
		double:     "opened=station:ra.1 played=station:ra.1",
		enter:      "opened=station:ra.1 played=station:ra.1",
		shiftEnter: "nothing",
		space:      "opened=station:ra.1 played=station:ra.1",
		shiftClick: "opened=station:ra.1 played=station:ra.1",
		ctrlClick:  "opened=station:ra.1 played=station:ra.1",
		playDisc:   "no control",
	},
	"without a page, playing": {
		role:       "button",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 toggles=1",
		double:     "opened=station:ra.1 toggles=1",
		enter:      "opened=station:ra.1 toggles=1",
		shiftEnter: "nothing",
		space:      "opened=station:ra.1 toggles=1",
		shiftClick: "opened=station:ra.1 toggles=1",
		ctrlClick:  "opened=station:ra.1 toggles=1",
		playDisc:   "no control",
	},
	"without a page, paused": {
		role:       "button",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 toggles=1",
		double:     "opened=station:ra.1 toggles=1",
		enter:      "opened=station:ra.1 toggles=1",
		shiftEnter: "nothing",
		space:      "opened=station:ra.1 toggles=1",
		shiftClick: "opened=station:ra.1 toggles=1",
		ctrlClick:  "opened=station:ra.1 toggles=1",
		playDisc:   "no control",
	},
	"with a page, playing": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/station/ra.1 opened=station:ra.1",
		double:     "nav=/station/ra.1 opened=station:ra.1",
		enter:      "nav=/station/ra.1 opened=station:ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/station/ra.1 opened=station:ra.1",
		ctrlClick:  "nav=/station/ra.1 opened=station:ra.1",
		playDisc:   "toggles=1",
	},
	"with a page, paused": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/station/ra.1 opened=station:ra.1",
		double:     "nav=/station/ra.1 opened=station:ra.1",
		enter:      "nav=/station/ra.1 opened=station:ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/station/ra.1 opened=station:ra.1",
		ctrlClick:  "nav=/station/ra.1 opened=station:ra.1",
		playDisc:   "toggles=1",
	},
	"unplayable with a page": {
		role:       "link",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "nav=/station/ra.1 opened=station:ra.1",
		double:     "nav=/station/ra.1 opened=station:ra.1",
		enter:      "nav=/station/ra.1 opened=station:ra.1",
		shiftEnter: "nothing",
		space:      "nothing",
		shiftClick: "nav=/station/ra.1 opened=station:ra.1",
		ctrlClick:  "nav=/station/ra.1 opened=station:ra.1",
		playDisc:   "nothing",
	},
	"unplayable without a page": {
		role:       "button",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "nothing",
		double:     "nothing",
		enter:      "not focusable",
		shiftEnter: "not focusable",
		space:      "not focusable",
		shiftClick: "nothing",
		ctrlClick:  "nothing",
		playDisc:   "no control",
	},
}

// iaTrackShelfWant is a song as a TrackShelf row.
var iaTrackShelfWant = map[string]iaRow{
	"song": {
		role:       "list item",
		play:       "disc",
		more:       "button",
		menu:       "opens",
		click:      "sel=1",
		double:     "songs=Top Songs@Song 1/Song 1..Song 3 sel=1",
		enter:      "songs=Top Songs@Song 1/Song 1..Song 3",
		shiftEnter: "nothing",
		space:      "sel=1",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "songs=Top Songs@Song 1/Song 1..Song 3",
	},
}

// iaCoverPlayingWant is the tile of the station that plays.
var iaCoverPlayingWant = map[string]iaRow{
	"station without a page, playing": {
		role:       "button",
		play:       "none",
		more:       "button",
		menu:       "opens",
		click:      "opened=station:ra.1 toggles=1",
		double:     "opened=station:ra.1 toggles=1",
		enter:      "opened=station:ra.1 toggles=1",
		shiftEnter: "nothing",
		space:      "opened=station:ra.1 toggles=1",
		shiftClick: "sel=1",
		ctrlClick:  "sel=1",
		playDisc:   "no control",
	},
}

// iaTrackListWant is a row of a TrackList (the kit's, as the album, playlist,
// library and search pages use it) and its artist and album cells.
var iaTrackListWant = iaTrackRow{
	click:      "sel=1",
	double:     "played=[2] sel=1",
	enter:      "played=[0]",
	shiftEnter: "nothing",
	// DEPARTS: Space selects the row (a keyboard click, collections_tracklist.go:862 src.Clicked) while Enter plays it and Ctrl+Space is the documented toggle; nothing hints at either.
	space:      "sel=1",
	ctrlSpace:  "sel=1",
	shiftClick: "sel=1",
	ctrlClick:  "sel=1",
	playButton: "played=[2]",
	menu:       "opens",
	artist:     "artists=[ar2]",
	// A double-click on the artist link opens the artist once and does not play the row.
	artistDouble: "artists=[ar2]",
	artistShift:  "sel=1",
	album:        "albums=[al2]",
	albumShift:   "sel=1",
}

func TestInteractionCoverTiles(t *testing.T) {
	for _, k := range iaKinds() {
		t.Run(k.name, func(t *testing.T) {
			iaDiff(t, k.name, iaDrive(t, iaCoverShelf(k.item, k.cover, "Play "+k.item.Name, nil)), iaCoverWant[k.name])
		})
	}
	song := iaKinds()[0]
	t.Run("song without a route", func(t *testing.T) {
		iaDiff(t, "song without a route", iaDrive(t, iaCoverShelf(song.item, song.cover, "Play "+song.item.Name, iaNoRoute)), iaCoverWant["song without a route"])
	})
}

func TestInteractionCoverTileOfThePlayingStation(t *testing.T) {
	k := iaKinds()[5]
	playing := func(ctx *ItemsCtx) {
		ctx.Current, ctx.Playing = func() *services.QueueItem { return &services.QueueItem{ID: "ra.1"} }, func() bool { return true }
	}
	iaDiff(t, "playing", iaDrive(t, iaCoverShelf(k.item, k.item.Name+" Pause", "Play "+k.item.Name, playing)), iaCoverPlayingWant["station without a page, playing"])
}

// iaWidePlayingWant is the wide card of the station that plays: its one
// control reads "Pause" and every press pauses it.
var iaWidePlayingWant = iaRow{
	role:       "button",
	play:       "none",
	more:       "button",
	menu:       "opens",
	click:      "opened=station:ra.1 toggles=1",
	double:     "opened=station:ra.1 toggles=1",
	enter:      "opened=station:ra.1 toggles=1",
	shiftEnter: "nothing",
	space:      "opened=station:ra.1 toggles=1",
	shiftClick: "opened=station:ra.1 toggles=1",
	ctrlClick:  "opened=station:ra.1 toggles=1",
	playDisc:   "no control",
}

// iaLinkPlayingWant is the link tile of the station that plays.
var iaLinkPlayingWant = iaRow{
	role:       "button",
	play:       "none",
	more:       "none",
	menu:       "none",
	click:      "opened=station:ra.1 toggles=1",
	double:     "opened=station:ra.1 toggles=1",
	enter:      "opened=station:ra.1 toggles=1",
	shiftEnter: "nothing",
	space:      "opened=station:ra.1 toggles=1",
	shiftClick: "opened=station:ra.1 toggles=1",
	ctrlClick:  "opened=station:ra.1 toggles=1",
	playDisc:   "no control",
}

func TestInteractionWideRowAndLinkTileOfThePlayingStation(t *testing.T) {
	k := iaKinds()[5]
	playing := func(ctx *ItemsCtx) {
		ctx.Current, ctx.Playing = func() *services.QueueItem { return &services.QueueItem{ID: "ra.1"} }, func() bool { return true }
	}
	iaDiff(t, "wide card", iaDrive(t, iaWideRow(k.item, k.item.Name+" Pause", "Play "+k.item.Name, playing)), iaWidePlayingWant)
	iaDiff(t, "link tile", iaDrive(t, iaLinkList(k.item, k.item.Name+" Pause", playing)), iaLinkPlayingWant)
}

// A station that is on but paused offers Play again, and pressing it resumes.
func TestStationControlReadsPlayWhilePaused(t *testing.T) {
	k := iaKinds()[5]
	paused := func(ctx *ItemsCtx) {
		ctx.Current, ctx.Playing = func() *services.QueueItem { return &services.QueueItem{ID: "ra.1"} }, func() bool { return false }
	}
	iaDiff(t, "paused link tile", iaDrive(t, iaLinkList(k.item, k.item.Name+" Play", paused)), iaLinkPlayingWant)
}

func TestInteractionWideRowCards(t *testing.T) {
	for _, k := range iaKinds() {
		t.Run(k.name, func(t *testing.T) {
			opener := k.item.Name
			if strings.HasSuffix(k.link, "Opens in your browser") || k.name == "station without a page" {
				opener = k.link // a web-only or page-less card is named as its link tile is
			}
			iaDiff(t, k.name, iaDrive(t, iaWideRow(k.item, opener, "Play "+k.item.Name, nil)), iaWideWant[k.name])
		})
	}
	song := iaKinds()[0]
	t.Run("song without a route", func(t *testing.T) {
		iaDiff(t, "song without a route", iaDrive(t, iaWideRow(song.item, song.item.Name, "Play "+song.item.Name, iaNoRoute)), iaWideWant["song without a route"])
	})
}

func TestInteractionLinkListTiles(t *testing.T) {
	for _, k := range iaKinds() {
		t.Run(k.name, func(t *testing.T) {
			iaDiff(t, k.name, iaDrive(t, iaLinkList(k.item, k.link, nil)), iaLinkWant[k.name])
		})
	}
	room := iaKinds()[11]
	t.Run("room without a route", func(t *testing.T) {
		iaDiff(t, "room without a route", iaDrive(t, iaLinkList(room.item, room.link, iaNoRoute)), iaLinkWant["room without a route"])
	})
}

func TestInteractionStationListRows(t *testing.T) {
	station := func(page, playable bool) services.Station {
		return services.Station{
			ID: "ra.1", Name: "Local FM", Provider: "TuneIn", Kind: services.StationBroadcast, HasPage: page, Playable: playable,
			Art: services.Art{Small: "/art/kra.1/96x96.jpg"},
		}
	}
	current := func(playing bool) func(*ItemsCtx) {
		return func(ctx *ItemsCtx) {
			ctx.Current, ctx.Playing = func() *services.QueueItem { return &services.QueueItem{ID: "ra.1"} }, func() bool { return playing }
		}
	}
	for _, c := range []struct {
		name         string
		s            services.Station
		opener, play string
		tweak        func(*ItemsCtx)
	}{
		{"with a page", station(true, true), "Local FM", "Play Local FM", nil},
		{"without a page", station(false, true), "Local FM Play", "Play Local FM", nil},
		{"without a page, playing", station(false, true), "Local FM Pause", "Play Local FM", current(true)},
		{"without a page, paused", station(false, true), "Local FM Play", "Play Local FM", current(false)},
		{"with a page, playing", station(true, true), "Local FM", "Pause Local FM", current(true)},
		{"with a page, paused", station(true, true), "Local FM", "Play Local FM", current(false)},
		{"unplayable with a page", station(true, false), "Local FM", "Play Local FM", nil},
		{"unplayable without a page", station(false, false), "Local FM Play", "Play Local FM", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			iaDiff(t, c.name, iaDrive(t, iaStationList(c.s, c.opener, c.play, c.tweak)), iaStationWant[c.name])
		})
	}
}

func TestInteractionTrackShelfRows(t *testing.T) {
	iaDiff(t, "song", iaDrive(t, iaTrackShelf(nil)), iaTrackShelfWant["song"])
}

func TestInteractionTrackListRows(t *testing.T) {
	got, want := iaTrackList(t), iaTrackListWant
	for _, c := range []struct{ what, got, want string }{
		{"click", got.click, want.click},
		{"double-click", got.double, want.double},
		{"Enter", got.enter, want.enter},
		{"Shift+Enter", got.shiftEnter, want.shiftEnter},
		{"Space", got.space, want.space},
		{"Ctrl+Space", got.ctrlSpace, want.ctrlSpace},
		{"Shift+click", got.shiftClick, want.shiftClick},
		{"Ctrl+click", got.ctrlClick, want.ctrlClick},
		{"number-column Play button", got.playButton, want.playButton},
		{"right-click menu", got.menu, want.menu},
		{"click the artist", got.artist, want.artist},
		{"double-click the artist", got.artistDouble, want.artistDouble},
		{"Shift+click the artist", got.artistShift, want.artistShift},
		{"click the album", got.album, want.album},
		{"Shift+click the album", got.albumShift, want.albumShift},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.what, c.got, c.want)
		}
	}
}

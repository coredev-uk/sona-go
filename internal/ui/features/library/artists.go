package library

import (
	"context"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The Artists page's geometry, from ArtistsPage.tsx in DIPs.
const (
	// artistsNarrowWidth: under this width of page the list and the detail
	// take turns instead of sitting side by side.
	artistsNarrowWidth = 880
	// artistsListWidth is the master list's width beside the detail.
	artistsListWidth = 320
	// artistsLargeWidth is the page width from which the detail's portrait
	// takes its large class.
	artistsLargeWidth = 1500
	// artistsPageStep is how many artists a page-step key moves by.
	artistsPageStep = 10
	// artistsOverscan is how many rows beyond the viewport are built.
	artistsOverscan = 8
	// artistsFocusTries is how many frames a focus asked of the detail waits,
	// once its read has answered, for its first list to be made.
	artistsFocusTries = 30
	// artistsReadWait is how long a focus asked of the detail waits for its
	// read: far longer than any read takes, so only a read that never answers
	// gives up on the focus.
	artistsReadWait = 30 * time.Second
)

// artistPortrait is the detail's portrait for the page's width: 144, and 192
// from artistsLargeWidth, so the header of a wide window is not a small
// picture. Fixed classes, so Go serves the exact box.
func artistPortrait(width float32) float32 {
	if width >= artistsLargeWidth {
		return 192
	}
	return 144
}

var keyArtistIndex = store.Key{"library", "artists", "index"}

func keyArtistAlbums(id string) store.Key { return append(store.LibraryArtist(id), "albums") }

// artistsPage is the Artists page's state that lasts between visits.
type artistsPage struct {
	// gate is the scroll place of the gated page (header and gate).
	gate kit.PageFrame

	// query is the filter's text, cursor the artist the narrow list's keys
	// walk to.
	query, cursor *ui.Signal[string]

	// fromList: the open artist was opened from the list in this window, so
	// Back returns to it.
	fromList bool

	// shown is the artist the detail's states belong to.
	shown string
	// answered is the artist whose detail read has answered, and answeredAny
	// whether it lists anything the focus can go to.
	answered                           string
	answeredAny                        bool
	albums, singles                    kit.CoverState
	songs                              kit.TrackListState
	menus                              *kit.ActionMenus
	albumMenus, singleMenus, songMenus *kit.ActionMenus
}

// artistsIndex is the library's artists as the page lists them: indexed (by
// name, with the letter each files under), and where each ID is.
type artistsIndex struct {
	source []services.ArtistEntry
	index  []indexedArtist
	byID   map[string]int
}

// artistsResults are the artists the filter leaves: their rows (a heading
// before each letter when unfiltered), the rail's jumps, and the places of
// the rows.
type artistsResults struct {
	matches []indexedArtist
	rows    []artistRow
	// jumps are the rows of the letter headings, for the rail.
	jumps    letterJumps
	position map[string]int // artist ID → place in matches
	rowOf    []int          // place in matches → row
}

// resultsOf are the matches of query over the index, their rows and the rows'
// places.
func resultsOf(index []indexedArtist, query string) *artistsResults {
	r := &artistsResults{matches: filterArtists(index, query)}
	if r.matches == nil {
		r.matches = []indexedArtist{}
	}
	r.rows = listRows(r.matches, strings.TrimSpace(query) == "")
	r.jumps = noLetters()
	for i, row := range r.rows {
		if row.artist == nil {
			r.jumps[slotOf(lower(row.letter))] = i
		}
	}
	r.position = make(map[string]int, len(r.matches))
	r.rowOf = make([]int, len(r.matches))
	for i, row := range r.rows {
		if row.artist != nil {
			r.position[row.artist.entry.ID] = row.position
			r.rowOf[row.position] = i
		}
	}
	return r
}

// artistsView is the page as one visit makes it: what it follows, and the
// elements its handlers move the focus to.
type artistsView struct {
	l  *library
	pg *artistsPage
	r  *ui.Route

	res     *ui.Memo[*artistsResults]
	idx     *ui.Memo[*artistsIndex]
	loading func() bool

	// narrow: the page is under artistsNarrowWidth, so the list and the
	// detail take turns.
	narrow *ui.Memo[bool]
	width  func() float32
	// urlID is the URL's artist when the library holds it; openID the artist
	// the detail shows (beside the list, the first match stands in for none);
	// highlightID the row the list marks.
	urlID, openID, highlightID *ui.Memo[string]
	// inDetail: a narrow window shows the artist alone.
	inDetail *ui.Memo[bool]

	filter *ui.TextInputElement
	list   *ui.ListElement[artistRow, string]
	back   ui.Element
	// focusDetail is an artist whose detail takes the focus once it shows.
	focusDetail *ui.Signal[string]
}

// artistsPage is LibraryArtistsPage: the header and the gate while the
// library has no artists to list, else the overview of master and detail.
func (l *library) artistsPage(r *ui.Route) {
	pg := &l.artists
	res := store.Query(l.env.Queries, keyArtistIndex, l.lib.ArtistIndex, store.Options{Stale: store.Forever})
	pending := func() bool { r := res.Get(); return !r.HasData && r.Err == nil }
	failure := func() error {
		if r := res.Get(); !r.HasData {
			return r.Err
		}
		return nil
	}
	var last *artistsIndex
	idx := ui.NewMemo(func() *artistsIndex {
		data := res.Get().Data
		if last != nil && len(data) == len(last.source) && (len(data) == 0 || &data[0] == &last.source[0]) {
			return last
		}
		a := &artistsIndex{source: data, index: indexArtists(data)}
		a.byID = make(map[string]int, len(a.index))
		for i, e := range a.index {
			a.byID[e.entry.ID] = i
		}
		last = a
		return a
	})
	opts := gateOpts{
		total:   func() int { return len(idx.Get().index) },
		pending: pending, err: failure,
		retry:    func() { l.env.Queries.Invalidate(keyArtistIndex) },
		retrying: func() bool { r := res.Get(); return r.Fetching && r.Err != nil },
		kind:     kindArtists, frame: kit.FrameBox,
		empty: i18n.T("Every artist with a song or album in your library is listed here, A to Z."),
	}
	ui.Show(func() bool { return l.gated(opts) }, func() {
		pg.gate.Scroll(func() string { return "artists" }, func(*kit.Pane, func() float32) {
			l.pageHead(headOpts{title: i18n.T("Artists")})
			l.gateBody(opts)
		})
	}, func() {
		l.artistsOverview(r, idx, pending)
	})
}

// artistsOverview is ArtistsOverview: the artists on the left, filtered as
// you type, the open artist's library albums on the right. The open artist
// is the URL's ?artist=, so Back, Forward and reload keep it; a window too
// narrow for both shows the list, then the artist with a way back. loading:
// the library's artists are still being read.
func (l *library) artistsOverview(r *ui.Route, idx *ui.Memo[*artistsIndex], loading func() bool) {
	pg := &l.artists
	v := &artistsView{l: l, pg: pg, r: r, idx: idx, loading: loading, focusDetail: ui.NewSignal("")}
	v.res = ui.NewMemo(func() *artistsResults { return resultsOf(idx.Get().index, pg.query.Get()) })

	root := ui.Row().Key("artists").Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0), s.MinWidth(0), s.Align(s.Stretch))
	size := root.Size()
	v.width = func() float32 { return size.Get().Width }
	v.narrow = ui.NewMemo(func() bool { w := v.width(); return w > 0 && w < artistsNarrowWidth })

	v.urlID = ui.NewMemo(func() string {
		if id := r.Query("artist"); id != "" {
			if _, ok := idx.Get().byID[id]; ok {
				return id
			}
		}
		return ""
	})
	urlShown := func() bool { _, ok := v.res.Get().position[v.urlID.Get()]; return ok }
	v.openID = ui.NewMemo(func() string {
		switch res := v.res.Get(); {
		case v.narrow.Get():
			return v.urlID.Get()
		case v.urlID.Get() != "" && urlShown():
			return v.urlID.Get()
		case len(res.matches) > 0:
			return res.matches[0].entry.ID
		}
		return ""
	})
	v.highlightID = ui.NewMemo(func() string {
		if !v.narrow.Get() {
			return v.openID.Get()
		}
		cursor, res := pg.cursor.Get(), v.res.Get()
		if _, ok := res.position[cursor]; ok && cursor != "" {
			return cursor
		}
		if urlShown() {
			return v.urlID.Get()
		}
		return ""
	})
	v.inDetail = ui.NewMemo(func() bool { return v.narrow.Get() && v.urlID.Get() != "" })

	// A narrow window changes view: focus follows to the detail's way back,
	// and returns to the filter.
	seen := false
	ui.Watch(v.inDetail.Get, func(in, prev bool) {
		if seen && in != prev {
			if in {
				v.focusBack()
			} else {
				v.focusFilter()
			}
		}
		seen = true
	})
	v.announce()

	root.Children(func() {
		v.listColumn()
		// The detail: the open artist's, made again when the artist (or what
		// is made of it as it is) or the window's turn changes. What the
		// library holds of them is followed (countsOf): a sync that changes a
		// count must not make the detail again, which would take the focus
		// from a song of its list.
		type shown struct {
			id, catalogID, name, art string
			narrow                   bool
		}
		ui.DynamicOn(func() shown {
			id := v.openID.Get()
			if id == "" || (v.narrow.Get() && v.urlID.Get() == "") {
				return shown{}
			}
			e := idx.Get().entry(id)
			return shown{e.ID, e.CatalogID, e.Name, e.Art, v.narrow.Get()}
		}, func(d shown) {
			if d.id != "" {
				v.detail(services.ArtistEntry{ID: d.id, CatalogID: d.catalogID, Name: d.name, Art: d.art}, d.narrow)
			}
		})
	})
}

// entry is the library's entry of the artist id.
func (a *artistsIndex) entry(id string) services.ArtistEntry { return a.index[a.byID[id]].entry }

// countsOf is what the library holds of the artist id, as the index has it
// now: followed, and zero for an artist it no longer lists.
func (v *artistsView) countsOf(id string) (albums, songs int) {
	idx := v.idx.Get()
	if _, ok := idx.byID[id]; !ok {
		return 0, 0
	}
	e := idx.entry(id)
	return e.Albums, e.Songs
}

// focusFilter gives the filter the focus once the frame that shows it is in.
func (v *artistsView) focusFilter() {
	ui.Current().Post(func() { v.filter.Focus() })
}

// focusBack gives the focus to the detail's way back, once it is made.
func (v *artistsView) focusBack() {
	ui.Current().Post(func() {
		if v.back.Valid() {
			v.back.Focus()
		}
	})
}

// open puts the artist in the URL: a new history entry when the user chose
// it, the same one when a key walks the list.
func (v *artistsView) open(id string, replace bool) {
	v.pg.fromList = !replace
	loc := artistsPath + "?artist=" + url.QueryEscape(id)
	if replace {
		v.l.env.Nav.Replace(loc)
	} else {
		v.l.env.Nav.Push(loc)
	}
}

func (v *artistsView) pick(id string) {
	v.pg.cursor.Set(id)
	v.open(id, false)
	if !v.narrow.Peek() { // keep the keys on the list after a click
		v.list.Focus()
	}
}

// step moves the highlight by n artists (stopping at the ends).
func (v *artistsView) step(by int) {
	res := v.res.Peek()
	n := len(res.matches)
	if n == 0 {
		return
	}
	highlight := v.highlightID.Peek()
	at, ok := res.position[highlight]
	to := min(max(at+by, 0), n-1)
	if highlight == "" || !ok {
		to = 0
		if by < 0 {
			to = n - 1
		}
	}
	v.moveTo(res.matches[to].entry.ID)
}

func (v *artistsView) ends(last bool) {
	res := v.res.Peek()
	n := len(res.matches)
	if n == 0 {
		return
	}
	to := 0
	if last {
		to = n - 1
	}
	v.moveTo(res.matches[to].entry.ID)
}

// moveTo: beside the detail the walk replaces the URL's artist, alone the
// list only moves its cursor.
func (v *artistsView) moveTo(id string) {
	if v.narrow.Peek() {
		v.pg.cursor.Set(id)
		return
	}
	v.open(id, true)
}

// enter goes into the detail: opens the cursor's artist alone, or puts the
// open one in the URL and takes the focus to it beside the list.
func (v *artistsView) enter() {
	narrow := v.narrow.Peek()
	id := v.openID.Peek()
	if narrow {
		id = v.highlightID.Peek()
		if res := v.res.Peek(); id == "" && len(res.matches) > 0 {
			id = res.matches[0].entry.ID
		}
	}
	if id == "" {
		return
	}
	if narrow {
		v.open(id, false)
		return
	}
	if id != v.urlID.Peek() {
		v.open(id, true)
	}
	v.takeFocus(id)
}

// takeFocus asks the detail of artist id for the focus. It goes there once the
// detail's read has answered, however long that takes: to its first list's
// first item, or nowhere when it lists nothing. While the read is out the
// skeleton has nothing to focus.
func (v *artistsView) takeFocus(id string) {
	c := ui.Current()
	v.focusDetail.Set(id)
	tries := 0
	since := time.Now()
	var try func()
	try = func() {
		if v.focusDetail.Peek() != id {
			return
		}
		pg := v.pg
		if pg.shown != id || pg.answered != id {
			if time.Since(since) > artistsReadWait {
				v.focusDetail.Set("")
				return
			}
			c.After(16*time.Millisecond, try)
			return
		}
		nav := pg.albums.Nav()
		if nav.Count == 0 {
			nav = pg.singles.Nav()
		}
		if nav.Count == 0 {
			nav = pg.songs.Nav()
		}
		switch {
		case nav.Count > 0:
			nav.Want(0)
		case pg.answeredAny && tries < artistsFocusTries:
			tries++ // the answer's list is not made yet
			c.After(16*time.Millisecond, try)
			return
		}
		v.focusDetail.Set("")
	}
	c.Post(try)
}

// answer records that the detail of artist id has its read's answer, and
// whether it lists anything.
func (v *artistsView) answer(id string, lists bool) {
	v.pg.answered, v.pg.answeredAny = id, lists
}

func (v *artistsView) goBack() {
	if v.pg.fromList {
		v.l.env.Nav.Back()
		return
	}
	v.l.env.Nav.Replace(artistsPath)
}

// key is the keyboard the filter and the list share. atEnd reports the
// caret at the end of the filter's text (the field's → goes into the detail
// only from there); it is nil on the list.
func (v *artistsView) key(k ui.Key, mods ui.Modifiers, field bool, atEnd func() bool) bool {
	if mods&^ui.Shift != 0 {
		return false
	}
	switch k {
	case ui.KeyDown:
		v.step(1)
	case ui.KeyUp:
		v.step(-1)
	case ui.KeyPageDown:
		v.step(artistsPageStep)
	case ui.KeyPageUp:
		v.step(-artistsPageStep)
	case ui.KeyHome, ui.KeyEnd:
		if field { // the field keeps Home and End for its caret
			return false
		}
		v.ends(k == ui.KeyEnd)
	case ui.KeyEnter:
		v.enter()
	case ui.KeyRight:
		if field && !atEnd() {
			return false
		}
		v.enter()
	case ui.KeyEscape:
		if v.pg.query.Peek() == "" {
			return false
		}
		v.pg.query.Set("")
		v.focusFilter()
	default:
		return false
	}
	return true
}

// listColumn is ArtistList: a title, the filter, then the artists A to Z
// under their letters, virtualised in its own scroll box.
func (v *artistsView) listColumn() {
	pg := v.pg
	notNarrow := func() bool { return !v.narrow.Get() }
	ui.Column().Key("list").Hidden(v.inDetail.Get).Style(
		s.When(v.narrow.Get, s.Grow(1), s.MinWidth(0)),
		s.When(notNarrow, s.Width(artistsListWidth), s.NoShrink(true), s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.C("line"))),
	).Children(func() {
		ui.Column().Key("head").Style(s.Padding(28, 24, 12), s.NoShrink(true)).Children(func() {
			// The title and the count share a baseline, as every library page's.
			ui.Row().Key("title").Style(s.Align(s.Baseline), s.Gap(12), s.MinWidth(0)).Children(func() {
				theme.Text(i18n.T("Artists"), "page").Style(s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleHeading).Level(1)
				ui.Show(func() bool { return v.countLine() != "" }, func() {
					theme.FiguresOf(v.countLine, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
				})
			})
			ui.Column().Key("filter").Style(s.Margin(16, 0, 0, 0)).Role(ui.RoleSearch).Label(i18n.T("Find artists")).Children(func() {
				label := i18n.T("Filter artists")
				v.filter = kit.SearchField(pg.query, kit.SearchFieldOpts{Placeholder: label, A11yLabel: label})
			})
			in := v.filter
			in.Role(ui.RoleComboBox)
			// The list shows beside the filter while there are artists in it.
			in.Expanded(func() bool { return !v.loading() && len(v.res.Get().matches) > 0 })
			in.OnTextKey(func(k ui.TextKey) bool {
				return v.key(k.Key, k.Mods, true, func() bool {
					start, end := in.TextSelection()
					n := utf8.RuneCountInString(k.Text())
					return start == n && end == n
				})
			})
		})
		ui.Show(v.loading, v.skeleton, func() {
			ui.Show(func() bool { return len(v.res.Get().matches) == 0 }, func() {
				theme.Text(func() string { return i18n.T("No artist matches “{query}”.", "query", pg.query.Get()) }, "sub").
					Style(s.TextColor(theme.C("ink-muted")), s.Padding(16, 24))
			}, v.rowsView)
		})
	})
}

// countLine is the line under the title: how many artists the library
// holds, or how many of them match.
func (v *artistsView) countLine() string {
	total := len(v.idx.Get().index)
	if total == 0 {
		return ""
	}
	everyone := i18n.T("{total, plural, one {# artist} other {# artists}}", "total", total)
	if strings.TrimSpace(v.pg.query.Get()) == "" {
		return everyone
	}
	return i18n.T("{found} of {everyone}", "found", i18n.FormatNumber(float64(len(v.res.Get().matches))), "everyone", everyone)
}

// announce reads out the filter's result when it changes (a filter's result
// is not otherwise announced).
func (v *artistsView) announce() {
	c := ui.Current()
	type found struct{ key, text string }
	ui.Watch(func() found {
		query := v.pg.query.Get()
		text := ""
		if query != "" {
			if n := len(v.res.Get().matches); n > 0 {
				text = i18n.T("{matches, plural, one {# artist matches} other {# artists match}}", "matches", n)
			} else {
				text = i18n.T("No artist matches “{query}”", "query", query)
			}
		}
		return found{query + "\x00" + text, text}
	}, func(f, _ found) {
		if f.text != "" {
			c.Announce(f.text)
		}
	})
}

// skeleton is rows where an artist will be, while the library is read.
func (v *artistsView) skeleton() {
	ui.Column().Key("skeleton").Style(s.Padding(0, 12)).Children(func() {
		for i := range 14 {
			ui.Row().Key(i).Style(s.Height(48), s.Padding(0, 12), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Box().Key("a").Style(s.Width(32), s.Height(32), s.Radius(16), s.Background(theme.C("hover")), s.NoShrink(true))
				ui.Column().Key("t").Style(s.Gap(6)).Children(func() {
					ui.Box().Key("n").Style(s.Width(128), s.Height(14), s.Radius(2), s.Background(theme.C("hover")))
					ui.Box().Key("l").Style(s.Width(80), s.Height(12), s.Radius(2), s.Background(theme.C("hover")))
				})
			})
		}
	})
}

// artistTyper takes what is typed on the list: a letter goes to the filter.
type artistTyper struct{ v *artistsView }

func (t artistTyper) InsertText(text string, _ bool, _, _ int) {
	if text == "" || strings.ContainsFunc(text[:1], func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return
	}
	v := t.v
	query := v.pg.query.Peek() + text
	v.pg.query.Set(query)
	ui.Flush()
	v.filter.Focus()
	n := utf8.RuneCountInString(query)
	v.filter.SetTextSelection(n, n)
}
func (artistTyper) Compose(string, int, bool, int, int) {}
func (artistTyper) EndComposition()                     {}
func (artistTyper) TextInputState() ui.TextInputState   { return ui.TextInputState{} }

// rowsView is the listbox: the rows in view and a few beyond, in a list that
// scrolls by itself, and the letter rail beside it while the list is
// unfiltered.
func (v *artistsView) rowsView() {
	pg := v.pg
	railed := func() bool { return strings.TrimSpace(pg.query.Get()) == "" }
	ui.Row().Key("rows-rail").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
		v.rowsList(railed)
		ui.Show(railed, func() {
			ui.Column().Key("rail-slot").Style(s.NoShrink(true), s.Padding(4, 4, 0, 0)).Children(func() {
				v.l.letterRail(func() railLetters { return railLetters{jumps: v.res.Get().jumps, ready: true} }, func(slot int) {
					v.list.ScrollTo(v.res.Peek().jumps[slot], s.Start)
				})
			})
		})
	})
}

// rowsList is the listbox's list and the rows in it.
func (v *artistsView) rowsList(railed func() bool) {
	tk := theme.Current()
	list := ui.List(func() []artistRow { return v.res.Get().rows }, func(row artistRow) string {
		if row.artist == nil {
			return "letter:" + row.letter
		}
		return row.artist.entry.ID
	}, func(row artistRow, r ui.ListRow) {
		r.Element().Role(ui.RoleNone)
		if row.artist == nil {
			v.letterRow(row.letter)
			return
		}
		v.artistRow(row.artist.entry)
	}).EstimatedRowHeight(artistRowHeight).Overscan(artistsOverscan)
	v.list = list
	bars := ui.NewScrollState()
	list.TrackScroll(bars)
	room := kit.BarRoomWidth(bars)
	list.Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.MinWidth(0), s.Radius(tk.Radius["md"]),
		s.Dynamic(func() s.Attr {
			right := float32(12)
			if railed() {
				right = 0 // the rail takes the list's right edge
			}
			// A scroll bar shown at rest takes the rows' end too.
			return s.Padding(0, right+room(), 24, 12)
		}),
		s.BorderWidth(2), s.BorderColor(s.Transparent), s.FocusVisible(s.BorderColor(theme.C("ring"))))
	list.Role(ui.RoleListBox).Label(i18n.T("Artists in your library"))
	list.Focusable()
	// Typing here takes text: it goes to the filter.
	list.TextClient(artistTyper{v})
	list.OnKey(func(ev ui.KeyEvent) bool { return v.key(ev.Key, ev.Mods, false, nil) })

	// Reveal the highlighted row (scrollToIndex align "auto") as it changes.
	type mark struct {
		id  string
		row int
	}
	ui.Watch(func() mark {
		m := mark{v.highlightID.Get(), -1}
		res := v.res.Get()
		if p, ok := res.position[m.id]; ok {
			m.row = res.rowOf[p]
		}
		return m
	}, func(m, _ mark) {
		if m.row >= 0 {
			list.ScrollTo(m.row, 0)
		}
	})
}

func (v *artistsView) letterRow(letter string) {
	ui.Row().Key("letter:"+letter).Style(s.Height(letterRowHeight), s.Width(s.Fill), s.Gap(10), s.Align(s.End), s.NoShrink(true), s.Padding(0, 12, 4)).
		Role(ui.RoleNone).Children(func() {
		theme.Text(letter, "sub").Style(s.FontWeight(600), s.TextColor(theme.C("ink"))).Role(ui.RoleNone)
		ui.Box().Key("rule").Style(s.Grow(1), s.Height(1), s.Margin(0, 0, 8, 0), s.Background(theme.C("line")))
	})
}

// artistRow is ArtistOption: round portrait, name, and what the library
// holds of the artist.
func (v *artistsView) artistRow(a services.ArtistEntry) {
	line := libraryLine(a.Albums, a.Songs)
	label := a.Name
	if line != "" {
		label += ", " + line
	}
	selected := func() bool { return v.highlightID.Get() == a.ID }
	hot := ui.NewSignal(false)
	active, hover := theme.C("active"), theme.C("hover")
	el := ui.Row().Key(a.ID).Style(s.Height(artistRowHeight), s.Width(s.Fill), s.Padding(0, 12), s.Gap(12), s.Align(s.Center), s.NoShrink(true),
		s.Radius(theme.Current().Radius["md"]), s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			switch {
			case selected():
				return active
			case hot.Get():
				return hover
			}
			return s.Transparent
		})).Role(ui.RoleOption).Label(label).AccessSelected(selected)
	el.OnHover(func(in bool) { hot.Set(in) })
	el.Children(func() {
		kit.PersonAvatar(v.l.env.Art, a.Name, a.Art, 36).Style(s.Shrink(0))
		ui.Column().Key("text").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			theme.Text(a.Name, "ui").Style(s.FontWeight(500), s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleNone)
			if line != "" {
				theme.Text(line, "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true)).Role(ui.RoleNone)
			}
		})
	})
	el.OnClick(func() { v.pick(a.ID) })
	// The highlighted option is the active descendant of the filter and the list.
	ui.Watch(selected, func(on, _ bool) {
		if on {
			v.filter.ActiveDescendant(el)
			v.list.ActiveDescendant(el)
		}
	})
}

// detail is ArtistDetail: portrait, name, what the library holds, play and
// shuffle, the way to the full page, then the albums in the library as a
// grid of covers, newest release first, singles and EPs under their own
// heading. Only what Sona holds on this computer. e is the artist as it is
// made from (ID, name, art, catalogue ID), without counts: countsOf follows
// those.
func (v *artistsView) detail(e services.ArtistEntry, narrow bool) {
	pg, l := v.pg, v.l
	if pg.shown != e.ID {
		pg.shown = e.ID
		pg.answered = ""
		pg.albums, pg.singles, pg.songs = kit.CoverState{}, kit.CoverState{}, kit.TrackListState{}
		pg.albumMenus, pg.singleMenus, pg.songMenus = nil, nil, nil
	}
	tk := theme.Current()
	pos := ui.NewScrollState()
	albums := store.Query(l.env.Queries, keyArtistAlbums(e.ID), func(ctx context.Context) (services.ArtistAlbums, error) {
		return l.lib.ArtistAlbums(ctx, e.ID)
	}, store.Options{Stale: store.Forever})

	group := 3 // the group headings' level: h2 under an h1 artist
	nameLevel := 2
	if narrow {
		group, nameLevel = 2, 1
	}

	sc := ui.ScrollView().Key("detail:"+e.ID).TrackScroll(pos).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
	pane := &kit.Pane{Pos: pos, Bounds: sc.Bounds}
	sc.OnShortcut(0, ui.KeyEscape, func() {
		if narrow {
			v.focusBack()
		} else {
			v.focusFilter()
		}
	})
	sc.Children(func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			gutter := kit.PageGutter(v.width())
			return s.Padding(28, gutter+tk.Metric["scrollbar"], 48, gutter)
		})).Children(func() {
			if narrow {
				kit.Button(i18n.T("Artists"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "chevron-left"}).
					Key("back").Style(s.Margin(0, 0, 16, -12)).Ref(&v.back).OnClick(v.goBack)
			}
			head := ui.Row().Key("header").Style(s.Width(s.Fill), s.Gap(28), s.Align(s.End))
			head.Children(func() {
				ui.DynamicOn(func() float32 { return artistPortrait(v.width()) }, func(size float32) {
					kit.PersonAvatar(l.env.Art, e.Name, e.Art, size).Style(s.Shrink(0))
				})
				ui.Column().Key("who").Style(s.Grow(1), s.MinWidth(0), s.Padding(0, 0, 2)).Children(func() {
					theme.Text(e.Name, "display").Style(s.TextColor(theme.C("ink")), s.MaxLines(2)).Role(ui.RoleHeading).Level(nameLevel)
					theme.Text(func() string {
						albums, songs := v.countsOf(e.ID)
						return i18n.Meta(i18n.T("Artist"), libraryLine(albums, songs))
					}, "meta").Style(s.TextColor(theme.C("ink-muted")), s.Margin(4, 0, 0, 0))
					ui.Row().Key("actions").Style(s.Wrap(true), s.Gap(8), s.Align(s.Center), s.Margin(20, 0, 0, 0)).Children(func() {
						kit.PlayButtons(kit.PlayButtonsOpts{
							Label: e.Name, Shuffle: true, Disabled: func() bool { _, songs := v.countsOf(e.ID); return songs == 0 },
							OnPlay:    func() { v.play(e, false) },
							OnShuffle: func() { v.play(e, true) },
						})
						if l.env.Routed("/artist/x") {
							id := e.CatalogID
							if id == "" {
								id = e.ID
							}
							// It goes to another page: a link, as v0.2.0's was.
							kit.Button(i18n.T("Full artist page"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Key("page").Role(ui.RoleLink).
								OnClick(func() { l.env.Nav.Push("/artist/" + id) })
						}
						if menus := l.itemMenus(&pg.menus, nil); menus != nil {
							ui.Show(func() bool { return albums.Get().HasData }, func() {
								menus.Trigger(head, kit.ActionTarget{Item: kit.ArtistItem(albums.Peek().Data.Artist), Name: e.Name}, kit.TriggerOpts{Header: true})
							})
							menus.Popup() // the menu a right-click opens (the button draws its own)
						}
					})
				})
			})
			ui.Box().Key("rule").Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C("line")), s.Margin(28, 0, 0, 0))
			ui.Column().Key("body").Style(s.Width(s.Fill), s.Gap(40), s.Margin(28, 0, 0, 0)).Children(func() {
				v.body(e, albums, group, pane)
			})
		})
	})
}

// from is what the artist's queue is played from.
func artistsFrom(id string) services.PlayFrom { return services.PlayFrom{Kind: "artist", ID: id} }

// play plays every song of the artist in the library, read only when asked.
func (v *artistsView) play(e services.ArtistEntry, shuffle bool) {
	l := v.l
	from := artistsFrom(e.ID)
	go func() {
		d, err := l.lib.Artist(context.Background(), e.ID)
		if err != nil {
			kit.ToastFailure(i18n.T("Couldn't load this artist"), err)
			return
		}
		l.env.Post(func() {
			if shuffle {
				l.env.Queue.ShuffleSongs(d.Songs, from)
			} else {
				l.env.Queue.PlaySongs(d.Songs, 0, from)
			}
		})
	}()
}

// body is what the detail lists: the albums, or the songs of an artist with
// no album, or why neither shows.
func (v *artistsView) body(e services.ArtistEntry, res *ui.Memo[store.Result[services.ArtistAlbums]], group int, pane *kit.Pane) {
	pg, l := v.pg, v.l
	// releases are the albums, then the singles and EPs (Go decides what is
	// a single or EP).
	var full, releases *ui.Memo[[]services.Album]
	split := func(single bool) *ui.Memo[[]services.Album] {
		return ui.NewMemoFunc(func() []services.Album {
			var out []services.Album
			for _, a := range res.Get().Data.Albums {
				if a.Single == single {
					out = append(out, a)
				}
			}
			return out
		}, nil)
	}
	full, releases = split(false), split(true)
	choose(
		branch{func() bool { r := res.Get(); return !r.HasData && r.Err != nil }, func() {
			v.answer(e.ID, false)
			kit.QueryError(l.env.Queries, i18n.T("Couldn't read this artist's albums from this computer"), res.Get, keyArtistAlbums(e.ID))
		}},
		branch{func() bool { return !res.Get().HasData }, func() { v.tilesSkeleton(pane) }},
		branch{func() bool { return len(res.Get().Data.Albums) == 0 }, func() { v.songsOnly(e, group, pane) }},
		branch{nil, func() {
			v.answer(e.ID, true)
			ui.Show(func() bool { return len(full.Get()) > 0 }, func() {
				v.section("albums", i18n.T("Albums"), i18n.T("Albums by {name} in your library", "name", e.Name), full, &pg.albums, &pg.albumMenus, group, pane)
			})
			ui.Show(func() bool { return len(releases.Get()) > 0 }, func() {
				v.section("singles", i18n.T("Singles and EPs"), i18n.T("Singles and EPs by {name} in your library", "name", e.Name), releases, &pg.singles, &pg.singleMenus, group, pane)
			})
		}},
	)
}

// section is a heading over a grid of release tiles.
func (v *artistsView) section(key, title, label string, albums *ui.Memo[[]services.Album], st *kit.CoverState, menus **kit.ActionMenus, group int, pane *kit.Pane) {
	l := v.l
	tile := l.albumTile()
	ui.Column().Key(key).Style(s.Width(s.Fill)).Role(ui.RoleGroup).Label(title).Children(func() {
		ui.Row().Key("heading").Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Margin(0, 0, 16, 0)).Children(func() {
			theme.Text(title, "heading").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(group)
			theme.FiguresOf(func() string { return i18n.FormatNumber(float64(len(albums.Get()))) }, "sub").Style(s.TextColor(theme.C("ink-muted"))).Role(ui.RoleNone)
			ui.Box().Key("rule").Style(s.Grow(1), s.Height(1), s.Background(theme.C("line")))
		})
		l.restrictedList(func(restricted bool) {
			kit.CoverGrid(st, func() int { return len(albums.Get()) }, func(i int) *kit.CoverItem {
				as := albums.Get()
				if i >= len(as) {
					return nil
				}
				t := artistsReleaseTile(tile(&as[i]), as[i])
				return &t
			}, kit.CoverGridOpts{CoverOpts: kit.CoverOpts{
				Label: label, Art: l.env.Art, Motion: l.env.Motion, Restricted: restricted,
				Menus: l.itemMenus(menus, &st.Sel),
			}, Pane: pane})
		})
	})
}

// tilesSkeleton is the grid where an artist's albums will be.
func (v *artistsView) tilesSkeleton(pane *kit.Pane) {
	l := v.l
	kit.CoverGrid(&v.pg.albums, func() int { return 6 }, func(int) *kit.CoverItem { return nil }, kit.CoverGridOpts{
		CoverOpts: kit.CoverOpts{Label: i18n.T("Albums in your library"), Art: l.env.Art, Motion: l.env.Motion},
		Pane:      pane,
	})
}

// songsOnly is SongsOnly: an artist whose library holds songs but no album
// shows their songs where the albums would be.
func (v *artistsView) songsOnly(e services.ArtistEntry, group int, pane *kit.Pane) {
	hasSongs := func() bool { _, songs := v.countsOf(e.ID); return songs > 0 }
	ui.Show(hasSongs, func() { v.songList(e, group, pane) }, func() {
		v.answer(e.ID, false)
		theme.Text(i18n.T("Add music by {name} to collect it here.", "name", e.Name), "ui").
			Style(s.TextColor(theme.C("ink-muted")), s.MaxWidth(480))
	})
}

// songList is the songs of an artist with no album, read when there are any.
func (v *artistsView) songList(e services.ArtistEntry, group int, pane *kit.Pane) {
	pg, l := v.pg, v.l
	res := store.Query(l.env.Queries, store.LibraryArtist(e.ID), func(ctx context.Context) (services.ArtistDetail, error) {
		return l.lib.Artist(ctx, e.ID)
	}, store.Options{Stale: store.Forever})
	choose(
		branch{func() bool { r := res.Get(); return !r.HasData && r.Err != nil }, func() {
			v.answer(e.ID, false)
			kit.QueryError(l.env.Queries, i18n.T("Couldn't read this artist's songs from this computer"), res.Get, store.LibraryArtist(e.ID))
		}},
		branch{func() bool { return !res.Get().HasData }, func() { v.tilesSkeleton(pane) }},
		branch{nil, func() {
			v.answer(e.ID, true)
			songs := func() []services.Song { return res.Get().Data.Songs }
			from := artistsFrom(e.ID)
			ui.Column().Key("songs").Style(s.Width(s.Fill)).Role(ui.RoleGroup).Label(i18n.T("Songs in Your Library")).Children(func() {
				theme.Text(i18n.T("Songs in Your Library"), "heading").Style(s.TextColor(theme.C("ink")), s.Margin(0, 0, 16, 0)).
					Role(ui.RoleHeading).Level(group)
				l.restrictedList(func(restricted bool) {
					opts := l.env.TrackOpts(l.itemMenus(&pg.songMenus, &pg.songs.Sel), restricted)
					opts.Label = i18n.T("Songs by {name} in your library", "name", e.Name)
					opts.Columns = kit.TrackColumns{RowNumbers: true, Artwork: true, Album: true}
					opts.OnPlay = func(i int) { l.env.Queue.PlaySongs(songs(), i, from) }
					opts.Pane = pane
					kit.TrackList(&pg.songs, func() int { return len(songs()) }, func(i int) *services.Song {
						if ss := songs(); i < len(ss) {
							return &ss[i]
						}
						return nil
					}, opts)
				})
			})
		}},
	)
}

// artistsReleaseTile is an album's tile in the artist's detail (v0.2.0's
// releaseTile): the title without a single's or EP's suffix, the year and
// the kind under it.
func artistsReleaseTile(t kit.CoverItem, a services.Album) kit.CoverItem {
	title, kind := kit.ReleaseTitle(a.Name)
	year := i18n.YearOf(a.ReleaseDate)
	t.Subtitle = year
	// As v0.2.0's albumTile: the album's motion artwork, and the release date
	// of an album not out yet. The grid makes the tile again at the release
	// (albumTile's clock), which reads the time anew here.
	t.Motion = a.Motion
	t.Badge = kit.ReleaseBadge(a, time.Now())
	label := ""
	switch {
	case kind == "ep":
		label = i18n.T("EP")
	case kind == "single" || a.Single:
		label = i18n.T("Single")
	}
	if label == "" {
		return t
	}
	t.Title = title
	t.Subtitle = i18n.Meta(year, label)
	return t
}

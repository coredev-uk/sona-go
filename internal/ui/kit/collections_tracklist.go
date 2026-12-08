package kit

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of a track table (v0.2.0's TrackList), in DIPs.
const (
	// TrackRowHeight is a row's height (docs/design.md).
	TrackRowHeight = 44
	// trackHeaderHeight is the header row's.
	trackHeaderHeight = 32
	trackPadX         = 8
	trackGap          = 16
	trackNumberW      = 40
	trackDurationW    = 56
	trackActionsW     = 32
	// trackOverscan is how many rows beyond the ones showing are made.
	trackOverscan = 12
	// trackHeadingsMax is how long a list in a pane may be to show its disc
	// and work headings: a longer one is all rows.
	trackHeadingsMax = 200
)

// TrackRankWidth is the width of the leading column of a ranked list.
const TrackRankWidth = 56

// TrackSort keys of the sortable columns.
const (
	SortTitle    = "title"
	SortArtist   = "artist"
	SortAlbum    = "album"
	SortDuration = "duration"
	SortAddedBy  = "addedBy"
)

// TrackColumns says which columns a list shows.
type TrackColumns struct {
	// RowNumbers numbers the rows 1…n (a playlist); else the album's track
	// numbers, falling back to the position.
	RowNumbers bool
	Artwork    bool
	Artist     bool
	Album      bool
}

// TrackRank turns the leading "#" column into big rank numerals (a chart's
// positions): the title type style (24), in tabular figures, aligned right.
// The play button still replaces the numeral on a hovered row.
type TrackRank struct {
	// Of is the rank of row i. nil: i+1, the position in the list as given.
	// A host that sorts the rows itself passes the song's chart position here
	// so the numerals travel with the songs; with nil they follow the shown
	// order, so a re-sorted list is numbered afresh.
	Of func(i int) int
}

// TrackSortState is the list's order, for the sortable headers (Title,
// Artist, Album, and Duration when Duration is set): Key is the active
// column ("" none: the list's own order) and OnSort is called with the key of
// a clicked header.
type TrackSortState struct {
	Key  string
	Desc bool
	ver  store.Version
	// Duration makes the duration header a sort button too (a list that
	// sorts in the UI; one sorted by its service may not sort by length).
	Duration bool
	OnSort   func(key string)
}

// Toggle is what a click on key's header does to a list that sorts itself:
// a column not sorted by sorts ascending, a second click reverses it, and a
// third drops the sort, back to the list's own order (Key "").
func (s *TrackSortState) Toggle(key string) {
	switch {
	case s.Key != key:
		s.Key, s.Desc = key, false
	case !s.Desc:
		s.Desc = true
	default:
		s.Key, s.Desc = "", false
	}
	s.ver.Bump()
}

// Set makes key the column sorted by, descending or not ("" for the list's
// own order); call it from a handler.
func (s *TrackSortState) Set(key string, desc bool) {
	s.Key, s.Desc = key, desc
	s.ver.Bump()
}

// Active is the key of the column sorted by ("" for none). It is followed.
func (s *TrackSortState) Active() string {
	s.ver.Track()
	return s.Key
}

// Descending reports whether the sort is descending. It is followed.
func (s *TrackSortState) Descending() bool {
	s.ver.Track()
	return s.Desc
}

// SongIsCurrent is v0.2.0's isCurrent: the queue's current item (nil: none)
// is the song by ID, or by catalogue ID.
func SongIsCurrent(s *services.Song, cur *services.QueueItem) bool {
	if s == nil || cur == nil || (cur.ID == "" && cur.CatalogID == "") {
		return false
	}
	return cur.ID == s.ID || (s.CatalogID != "" && cur.CatalogID == s.CatalogID)
}

// TrackListOpts are the options of TrackList.
type TrackListOpts struct {
	// Label names the table: "Songs in OK Computer".
	Label   string
	Columns TrackColumns
	// Rank gives the leading column's numbers the rank style (nil: the
	// small row or track numbers). RowNumbers is ignored when it is set.
	Rank *TrackRank
	// Hold keeps a press outside the list from clearing the selection (a
	// feature's own dialog); open menus and a pending confirmation always do.
	Hold func() bool
	// OnPlay plays from row index with the whole list as the queue.
	OnPlay func(index int)
	// Sort makes Title, Artist and Album headers sortable.
	Sort *TrackSortState
	// Discs groups album tracks under "Disc n" when there is more than one.
	Discs bool
	// HideUploadMark leaves the "Uploaded" badge off the rows of uploaded
	// songs: for a list that holds only uploads, where it would mark every
	// row and tell none apart.
	HideUploadMark bool
	// Highlight is a song (ID or catalogue ID) to mark and scroll to
	// (from a shared link).
	Highlight string
	// Popular gives the catalogue IDs marked "Popular" after the title; it
	// is followed. Nil: none.
	Popular func() map[string]bool
	// OnRange reports the rows made (the whole list when it is short), first
	// to last inclusive, when they change.
	OnRange func(start, end int)
	// Container is the collection the songs belong to, for row actions.
	Container *ActionContainer
	// AddedBy makes the "Added by" column of a collaborative playlist: who
	// added row i (nil when Apple doesn't say). It is asked as a row is made.
	AddedBy func(i int) *services.SocialProfile
	// Subline is the line under a row's title, in place of the default (the
	// artist, for a list numbered by row without an artist column); "" keeps
	// the row on one line.
	Subline func(s *services.Song) string
	// Title is the title shown in place of the song's name (a classical
	// movement under its work's heading); the name stays the row's label.
	Title func(s *services.Song) string
	// Heading is a heading before a row, below any disc heading: a
	// classical album's works. A long list in a Pane shows none.
	Heading func(s *services.Song, prev *services.Song) string
	// Current is the queue's current item (nil: none): its song's row is
	// marked (SongIsCurrent), and Playing says whether it plays (else it is
	// paused). Both are followed; nil Current marks none, nil Playing
	// is paused.
	Current func() *services.QueueItem
	Playing func() bool
	// Restricted: the account may not play explicit songs.
	Restricted bool
	// BlankDuration leaves the duration cell empty for a song with no length,
	// instead of a dash (an album not out yet: its songs have none to give).
	BlankDuration bool

	Art    *ArtLoader
	Menus  *ActionMenus
	Motion *MotionPolicy
	// NoPopup: the page draws Menus.Popup itself.
	NoPopup bool
	// Pane is the scroll container the list sits in when the page scrolls as
	// a whole: the list is as tall as its rows and makes only those that
	// show, and the pane is how it scrolls to a row that is not made (the
	// highlighted song, the focus moving far, ScrollToBlock). A page that
	// scrolls as a whole makes at most 4,096 rows of a list.
	Pane *Pane
	// Scroll makes the list scroll itself in the room its parent leaves
	// (give the page a parent that bounds it): the header stays above it.
	// For a list of any length, with no Pane.
	Scroll bool

	// OpenArtist, OpenAlbum and OpenProfile open the page of a row's artist,
	// album or "added by" profile (the cells are links).
	OpenArtist  func(id string)
	OpenAlbum   func(id string)
	OpenProfile func(id string)
	// Artists gives a row's artists beyond its first (Song.Artists; for a
	// library song the catalogue copy's, looked up as its row is made): a
	// song with several shows its artist cell as a chooser (ArtistLinks).
	// Nil: the rows' own.
	Artists *SongArtists
}

func (o *TrackListOpts) current() *services.QueueItem {
	if o.Current == nil {
		return nil
	}
	return o.Current()
}

func (o *TrackListOpts) playing() func() bool {
	if o.Playing == nil {
		return func() bool { return false }
	}
	return o.Playing
}

// trackKind is what an item of the list of rows is.
type trackKind uint8

const (
	trackSong trackKind = iota
	trackLoading
	trackDisc
	trackWork
)

// trackItem is an item of the list: a song, a row for one whose page is still
// loading, or a heading. It is what the list tells changed: a row is kept
// while its item is the same.
type trackItem struct {
	// The item is not comparable, so the list tells an unchanged one by its
	// value (reflect.DeepEqual): a refetch makes new song pointers with the
	// same data, and the rows of the songs that did not change stay.
	_    [0]func()
	key  string
	kind trackKind
	song *services.Song
	// text, top and level are a heading's words, space above and level.
	text  string
	top   float32
	level int
	// pos is the song's place in the list, where a row's action needs it
	// (a container's index): it remakes the row as it moves.
	pos int
}

// TrackListState is the state of one track list: selection, keyboard
// navigation, and what the list made.
type TrackListState struct {
	// Sel is the selection of the rows (selection keys are song IDs so
	// they survive re-sorting; a repeated song gets "#n").
	Sel Selection
	nav GridNav

	rows trackRows
	// songOf is the song of each item of the list (-1 for a heading), rowItem
	// the item of each song, rowY and blockY the offset in the list of each
	// song's row and of its block (the headings before it), as last made.
	songOf       []int
	rowItem      []int
	rowY, blockY []float32
	list         *ui.ListElement[trackItem, string]
	pane         *Pane
	built        builtRange
	ver          store.Version
	hlFor        string
	hlIndex      int
	hlScrolled   bool
	hlFrames     int
	// refocus is the key of the row that held the focus as it was made anew
	// (its song changed): the new row takes the focus.
	refocus        string
	holds          string // the row that has the focus
	headingsInList bool
}

// Nav is the keyboard navigation.
func (st *TrackListState) Nav() *GridNav { return &st.nav }

// trackRows is Rows over the list's songs: a song's key is its ID, "#n" for
// its nth copy.
type trackRows struct {
	keys  []string
	songs []*services.Song
}

func (r *trackRows) Len() int { return len(r.keys) }
func (r *trackRows) Key(i int) string {
	if i < 0 || i >= len(r.keys) {
		return ""
	}
	return r.keys[i]
}

func (r *trackRows) item(i int) (Item, bool) {
	if i < 0 || i >= len(r.songs) || r.songs[i] == nil {
		return Item{}, false
	}
	return SongItem(*r.songs[i]), true
}

// songIndex is the song of the list's item i.
func (st *TrackListState) songIndex(item int) int {
	if item < 0 || item >= len(st.songOf) {
		return item
	}
	if i := st.songOf[item]; i >= 0 {
		return i
	}
	return item
}

// build makes the items of the list of the n songs at gives: the songs with
// their keys, the headings before them, and the offsets of each.
func (st *TrackListState) build(o *TrackListOpts, n int, at func(i int) *services.Song) []trackItem {
	tk := theme.Current()
	songs := make([]*services.Song, n)
	keys := make([]string, n)
	seen := map[string]int{}
	for i := range n {
		s := at(i)
		songs[i] = s
		if s == nil || s.ID == "" {
			continue
		}
		seen[s.ID]++
		keys[i] = s.ID
		if c := seen[s.ID]; c > 1 {
			keys[i] += "#" + strconv.Itoa(c)
		}
	}
	st.rows = trackRows{keys: keys, songs: songs}
	st.nav.Count, st.nav.Columns = n, 1
	headings := o.Pane == nil || n <= trackHeadingsMax
	multiDisc := headings && o.Discs && multiDiscOf(songs)
	st.headingsInList = headings && (multiDisc || o.Heading != nil)

	items := make([]trackItem, 0, n)
	st.songOf, st.rowItem = st.songOf[:0], make([]int, n)
	st.rowY, st.blockY = make([]float32, n), make([]float32, n)
	var y float32
	for i, s := range songs {
		st.blockY[i] = y
		if s != nil && headings {
			var prev *services.Song
			if i > 0 {
				prev = songs[i-1]
			}
			disc := startsDisc(multiDisc, prev, s)
			if disc {
				top := float32(20)
				if i == 0 {
					top = 8
				}
				items = append(items, trackItem{key: "disc-" + strconv.Itoa(i), kind: trackDisc, text: i18n.T("Disc {disc}", "disc", s.DiscNumber), top: top, level: 3})
				st.songOf = append(st.songOf, -1)
				y += top + tk.Type["sub"].LineHeight + 8
			}
			if o.Heading != nil {
				if h := o.Heading(s, prev); h != "" {
					top, level := float32(20), 3
					if i == 0 || disc {
						top = 8
					}
					if multiDisc {
						level = 4
					}
					items = append(items, trackItem{key: "work-" + strconv.Itoa(i), kind: trackWork, text: h, top: top, level: level})
					st.songOf = append(st.songOf, -1)
					y += top + tk.Type["ui"].LineHeight + 6
				}
			}
		}
		st.rowY[i] = y
		it := trackItem{key: keys[i], kind: trackSong, song: s}
		switch {
		case s == nil:
			it = trackItem{key: "loading-" + strconv.Itoa(i), kind: trackLoading}
		case s.ID == "":
			it.key = "row-" + strconv.Itoa(i)
		}
		if o.Container != nil {
			it.pos = i
		}
		st.rowItem[i] = len(items)
		items = append(items, it)
		st.songOf = append(st.songOf, i)
		y += TrackRowHeight
	}
	return items
}

// TrackList is a track table (v0.2.0's TrackList): a header row and fixed 44
// DIP rows with no dividers, the playing track marked in place. Double-click
// or Enter plays from that row with the list as the queue. Click, Ctrl+click
// and Shift+click (or Shift+arrows, Ctrl+A) select rows; right-click or
// Shift+F10 opens the row's menu, which acts on the whole selection when the
// row is in it; rows drag onto playlists and the queue. The list is one Tab
// stop: the focused row, with the arrows, Page Up and Down, Home and End
// moving it.
//
// count is how many songs there are and at returns song i, nil for a row
// whose page is still loading; both are read in bindings and followed. The
// rows are a ui.List: only those showing, and twelve beyond, are made, whether
// the list scrolls itself (Scroll) or the page does (Pane); a long list in a
// Pane shows no disc or work headings.
func TrackList(st *TrackListState, count func() int, at func(i int) *services.Song, o TrackListOpts) {
	c := ui.Current()
	tk := theme.Current()
	st.Sel.Hold = collectionsHold(o.Menus, o.Hold)
	st.pane = o.Pane
	st.nav.Ends = true
	if st.hlIndex == 0 && st.hlFor == "" {
		st.hlIndex = -1
	}
	items := ui.NewMemoFunc(func() []trackItem {
		list := st.build(&o, count(), at)
		st.Sel.Rows(&st.rows, st.rows.item)
		return list
	}, nil)
	// A list that got shorter (filtered, rows removed) must keep a row that
	// is a Tab stop: the focused index never points past the last row.
	ui.WatchFunc(items.Get, func(now, was []trackItem) {
		if n := st.nav.Count; n > 0 && st.nav.Focus() >= n {
			st.nav.SetFocus(n - 1)
		}
		// A list in a page is as tall as its rows and never scrolls itself,
		// but its anchor row, the first, follows its key when the items are
		// reordered (a sort), and MyGo then makes every row between the
		// anchor's new place and the top. Back to the top, only when the
		// first row is another: rows added, removed or updated elsewhere
		// leave it, and the page's scroll, where they are.
		if !o.Scroll && st.list != nil && len(was) > 0 && len(now) > 0 && was[0].key != now[0].key {
			st.list.ScrollTo(0, style.Start)
		}
	}, nil)
	// Page Up and Page Down move a window of rows.
	viewSize := c.Size()
	ui.Watch(func() float32 { return viewSize.Get().Height }, func(h, _ float32) {
		st.nav.Page = max(1, int(h/TrackRowHeight)-2)
	})

	// A table that chooses several rows, and says how many it has whether
	// or not they are made: the header row counts, so row i is row i+2 of
	// count+1 (a virtualised list of 2,000 still reads "row 412 of 2,001").
	root := ui.Column().Style(style.Width(style.Fill)).Role(ui.RoleTable).Label(o.Label).
		Multiselectable(true).ColumnCount(o.columnCount())
	if o.Scroll {
		root.Style(style.Grow(1), style.MinHeight(0))
	}
	ui.Watch(count, func(n, _ int) { root.RowCount(n + 1) })
	root.Children(func() {
		st.header(&o, tk)
		fixed := o.Heading == nil && !o.Discs
		list := ui.List(items, func(it trackItem) string { return it.key }, kept2(func(it trackItem, r ui.ListRow) {
			switch it.kind {
			case trackDisc, trackWork:
				st.headingRow(&o, tk, it, r)
			case trackLoading:
				st.skeletonRow(&o, tk, r)
			default:
				st.songRow(&o, tk, it, r)
			}
		})).MadeWhileShown(func(trackItem) bool { return true }).Overscan(trackOverscan).
			Style(style.Width(style.Fill), style.Margin(4, 0, 0, 0)).
			Role(ui.RoleNone) // the table holds the rows, as the header row sits beside them
		if fixed {
			list.RowHeight(TrackRowHeight)
		} else {
			list.EstimatedRowHeight(TrackRowHeight)
		}
		if o.Scroll {
			list.Style(style.Grow(1), style.MinHeight(0))
		}
		st.list = list
		st.nav.ScrollTo = func(i int) { st.scrollTo(i, false) }
		if o.Highlight != "" {
			st.watchHighlight(&o, items)
		} else {
			st.hlFor, st.hlIndex, st.hlScrolled = "", -1, false
		}
		st.Sel.OutsidePress(root)
		if o.Menus != nil && !o.NoPopup {
			o.Menus.Popup()
		}
	})
}

// scrollTo scrolls so that song i's row shows: as little as shows it, or in
// the middle of the view.
func (st *TrackListState) scrollTo(i int, center bool) {
	if st.list == nil || i < 0 || i >= len(st.rowY) {
		return
	}
	if p := st.pane; p != nil {
		top := p.top(st.list.Bounds()) + st.rowY[i]
		if center {
			p.center(top, top+TrackRowHeight)
		} else {
			p.reveal(top, top+TrackRowHeight, 0)
		}
		return
	}
	align := style.Alignment(0)
	if center {
		align = style.Center
	}
	st.list.ScrollTo(st.rowItem[i], align)
}

// highlightFrames is how many frames the scroll to the highlighted song waits
// for the list to be laid out.
const highlightFrames = 120

// watchHighlight finds the highlighted song once it has loaded, gives it the
// initial focus and scrolls it to the centre once the list is laid out.
func (st *TrackListState) watchHighlight(o *TrackListOpts, items *ui.Memo[[]trackItem]) {
	if st.hlFor != o.Highlight {
		st.hlFor, st.hlIndex, st.hlScrolled = o.Highlight, -1, false
	}
	var loop *ui.FrameLoop
	ui.WatchFunc(items.Get, func(list, _ []trackItem) {
		if st.hlIndex >= 0 {
			return
		}
		for item, it := range list {
			if it.kind != trackSong || it.song == nil || it.song.ID != o.Highlight && it.song.CatalogID != o.Highlight {
				continue
			}
			st.hlIndex = st.songIndex(item)
			st.nav.SetFocus(st.hlIndex)
			st.ver.Bump()
			if !st.hlScrolled && loop != nil {
				st.hlFrames = 0
				loop.Start()
			}
			return
		}
	}, nil)
	loop = ui.OnFrame(func(ui.Frame) bool {
		if st.hlIndex < 0 || st.hlScrolled {
			return false
		}
		// The list is laid out: its offset is known. A page that never gets
		// a height (hidden) is given up on.
		if st.list.Bounds().H <= 0 || o.Pane != nil && o.Pane.Bounds().H <= 0 {
			st.hlFrames++
			return st.hlFrames < highlightFrames
		}
		st.hlScrolled = true
		st.scrollTo(st.hlIndex, true)
		return false
	})
}

// multiDiscOf: the songs sit on more than one disc. A song with no disc number
// (an upload; DiscNumber 0) is on none.
func multiDiscOf(songs []*services.Song) bool {
	first := 0
	for _, s := range songs {
		switch {
		case s == nil || s.DiscNumber <= 0:
		case first == 0:
			first = s.DiscNumber
		case s.DiscNumber != first:
			return true
		}
	}
	return false
}

// startsDisc: row s, after prev, opens a disc that gets a heading. A song
// with no disc number never does.
func startsDisc(multiDisc bool, prev, s *services.Song) bool {
	return multiDisc && s.DiscNumber > 0 && (prev == nil || prev.DiscNumber != s.DiscNumber)
}

// reportRange notes song row i made or dropped and tells OnRange the rows
// made, once the frame's rows are in.
func (st *TrackListState) reportRange(o *TrackListOpts, i int, on bool) {
	st.built.made(i, on, func() {
		first, last, ok := st.built.span(func(r int) bool {
			d := drag.owner.Peek()
			return d.scope == st && d.key != nil && d.key == st.rows.Key(r)
		})
		if ok && o.OnRange != nil && st.built.changed(first, last) {
			o.OnRange(first, last)
		}
	})
}

// headingRow is a "Disc n" or work heading.
func (st *TrackListState) headingRow(o *TrackListOpts, tk *theme.Tokens, it trackItem, r ui.ListRow) {
	if it.kind == trackDisc {
		ui.Text(it.text).Style(theme.Type("sub"), style.FontWeight(600), style.TextColor(theme.C("ink-muted")),
			style.Padding(it.top, trackPadX, 8)).Role(ui.RoleHeading).Level(it.level)
		return
	}
	// A work heading may wrap.
	ui.Text(it.text).Style(theme.Type("ui"), style.FontWeight(500), style.TextColor(theme.C("ink")),
		style.Padding(it.top, trackPadX, 6)).Role(ui.RoleHeading).Level(it.level)
}

// cell lays a row's or the header's cells out: the widths of gridTemplate
// (# 40, or 56 for a ranked list, title 2fr, artist 1fr, album 1fr, added by
// 0.8fr, duration 56, actions 32), 16 apart.
func (o *TrackListOpts) cell(e ui.Element, kind int) ui.Element {
	e.ColumnIndex(o.columnIndex(kind))
	switch kind {
	case cellNumber:
		if o.Rank != nil {
			return e.Style(style.Width(TrackRankWidth), style.NoShrink(true))
		}
		return e.Style(style.Width(trackNumberW), style.NoShrink(true))
	case cellTitle:
		return e.Style(style.Grow(2), style.Basis(0), style.MinWidth(0))
	case cellArtist, cellAlbum:
		return e.Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
	case cellAddedBy:
		return e.Style(style.Grow(0.8), style.Basis(0), style.MinWidth(0))
	case cellDuration:
		return e.Style(style.Width(trackDurationW), style.NoShrink(true))
	}
	return e.Style(style.Width(trackActionsW), style.NoShrink(true)) // cellActions
}

// hasColumn reports whether the list shows the column of kind.
func (o *TrackListOpts) hasColumn(kind int) bool {
	switch kind {
	case cellArtist:
		return o.Columns.Artist
	case cellAlbum:
		return o.Columns.Album
	case cellAddedBy:
		return o.AddedBy != nil
	}
	return true
}

// columnIndex is the place of the column of kind among the columns shown,
// from 1 (aria-colindex): the artist, album and added-by columns come and
// go, so a cell after one left out would not say its column otherwise.
func (o *TrackListOpts) columnIndex(kind int) int {
	n := 0
	for k := cellNumber; k <= kind; k++ {
		if o.hasColumn(k) {
			n++
		}
	}
	return n
}

// columnCount is how many columns the list shows.
func (o *TrackListOpts) columnCount() int { return o.columnIndex(cellActions) }

const (
	cellNumber = iota
	cellTitle
	cellArtist
	cellAlbum
	cellAddedBy
	cellDuration
	cellActions
)

// header makes the column headers: Title, Artist and Album (and Duration,
// when the list sorts by it) are sort buttons when the list sorts.
func (st *TrackListState) header(o *TrackListOpts, tk *theme.Tokens) {
	row := ui.Row().Style(style.Height(trackHeaderHeight), style.Padding(0, trackPadX, 0, trackPadX), style.Gap(trackGap), style.Align(style.Center), style.NoShrink(true)).
		Role(ui.RoleRow).RowIndex(1)
	line := theme.C("line")
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, line, 0)
	})
	label := func(e ui.Element) ui.Element {
		return e.Style(theme.Type("meta"), style.TextColor(theme.C("ink-faint")), style.SingleLine(true))
	}
	row.Children(func() {
		o.cell(ui.Row().Role(ui.RoleColumnHeader).Style(style.Justify(style.End)), cellNumber).Children(func() { label(ui.Text("#")) })
		st.headerCell(o, cellTitle, i18n.T("Title"), SortTitle)
		if o.Columns.Artist {
			st.headerCell(o, cellArtist, i18n.T("Artist"), SortArtist)
		}
		if o.Columns.Album {
			st.headerCell(o, cellAlbum, i18n.T("Album"), SortAlbum)
		}
		if o.AddedBy != nil {
			st.headerCell(o, cellAddedBy, i18n.T("Added By"), SortAddedBy)
		}
		st.durationHeader(o)
		o.cell(ui.Box().Role(ui.RoleColumnHeader).Label(i18n.T("Actions")), cellActions).Style(style.Height(1))
	})
}

// sortDirection follows the sort a header says.
func sortDirection(cell ui.Element, sort *TrackSortState, key string) {
	ui.Watch(func() ui.SortDirection { return sort.direction(key) }, func(d, _ ui.SortDirection) { cell.Sort(d) })
}

// headerCell is one column header: when the list sorts by key it holds a sort
// button, and says the direction the rows are sorted in if it is the column.
func (st *TrackListState) headerCell(o *TrackListOpts, kind int, text, key string) {
	meta := theme.Type("meta")
	sortable := key != "" && o.Sort != nil
	cell := o.cell(ui.Row().Style(style.Align(style.Center)).Role(ui.RoleColumnHeader), kind)
	if sortable {
		sortDirection(cell, o.Sort, key)
	}
	cell.Children(func() {
		if !sortable {
			ui.Text(text).Style(meta, style.TextColor(theme.C("ink-faint")), style.SingleLine(true))
			return
		}
		sortButton(o, key, text, func() {
			ui.Text(text).Style(meta, style.SingleLine(true))
		})
	})
}

// durationHeader is the duration column's header: a clock, and a sort button
// when the list sorts by length.
func (st *TrackListState) durationHeader(o *TrackListOpts) {
	sortable := o.Sort != nil && o.Sort.Duration
	cell := o.cell(ui.Row().Role(ui.RoleColumnHeader).Style(style.Justify(style.End)), cellDuration)
	if sortable {
		sortDirection(cell, o.Sort, SortDuration)
	}
	cell.Children(func() {
		clock := func() ui.Element { return ui.Icon(theme.Icon("clock-3")).Style(style.FontSize(14)) }
		if !sortable {
			clock().Style(style.TextColor(theme.C("ink-faint"))).Label(i18n.T("Duration"))
			return
		}
		sortButton(o, SortDuration, i18n.T("Duration"), func() { clock() })
	})
}

// direction is the sort direction a header of key says. It is followed.
func (s *TrackSortState) direction(key string) ui.SortDirection {
	switch {
	case s.Active() != key:
		return ui.SortNone
	case s.Descending():
		return ui.SortDescending
	}
	return ui.SortAscending
}

// sortButton is the button a sortable header holds: name is what it is called
// and content what it shows, followed by an arrow when its column is the one
// sorted by. The header is named by this button, which stays on the tree: a
// column header keeps what it holds.
func sortButton(o *TrackListOpts, key, name string, content func()) {
	active := func() bool { return o.Sort.Active() == key }
	btn := ui.ButtonBase().Style(style.Height(24), style.Gap(4), style.Margin(0, -4, 0, -4), style.Padding(0, 4, 0, 4),
		style.Radius(theme.Current().Radius["sm"]), style.TextColor(theme.C("ink-faint")),
		style.Hover(style.TextColor(theme.C("ink"))),
		style.Dynamic(func() style.Attr {
			if active() {
				return style.TextColor(theme.C("ink"))
			}
			return style.Attr{}
		}))
	btn.Label(name)
	btn.Children(func() {
		content()
		keptShow(active, func() {
			keptShow(o.Sort.Descending, func() {
				ui.Icon(theme.Icon("arrow-down")).Style(style.FontSize(12))
			}, func() {
				ui.Icon(theme.Icon("arrow-up")).Style(style.FontSize(12))
			})
		})
	})
	btn.OnClick(func() {
		if o.Sort.OnSort != nil {
			o.Sort.OnSort(key)
		}
	})
}

// fillRun paints a selected row's tint: rounded alone, and a run of adjacent
// rows as one block with only its outer corners rounded (one path, so the
// translucent tint never doubles where rows meet).
func fillRun(p *ui.Painter, r ui.Rect, run Run, col style.Color, radius float32) {
	if run == RunNone {
		return
	}
	top, bottom := radius, radius
	switch run {
	case RunFirst:
		bottom = 0
	case RunLast:
		top = 0
	case RunMiddle:
		top, bottom = 0, 0
	}
	if top == 0 && bottom == 0 {
		p.Fill(r, col, 0)
		return
	}
	const k = 0.5523 // a quarter circle as a cubic curve
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	var path ui.Path
	path.MoveTo(x0+top, y0).LineTo(x1-top, y0)
	path.CubeTo(x1-top+top*k, y0, x1, y0+top-top*k, x1, y0+top)
	path.LineTo(x1, y1-bottom)
	path.CubeTo(x1, y1-bottom+bottom*k, x1-bottom+bottom*k, y1, x1-bottom, y1)
	path.LineTo(x0+bottom, y1)
	path.CubeTo(x0+bottom-bottom*k, y1, x0, y1-bottom+bottom*k, x0, y1-bottom)
	path.LineTo(x0, y0+top)
	path.CubeTo(x0, y0+top-top*k, x0+top-top*k, y0, x0+top, y0).Close()
	p.FillPath(&path, col)
}

// songRow makes the row of a song: the list's row is the element that takes
// the clicks, the keys, the focus and the drag.
func (st *TrackListState) songRow(o *TrackListOpts, tk *theme.Tokens, it trackItem, r ui.ListRow) {
	c := ui.Current()
	song := it.song
	el := r.Element()
	idx := func() int { return st.songIndex(r.Index()) }
	i0 := ui.Untrack(idx)
	st.reportRange(o, i0, true)
	ui.OnCleanup(func() { st.reportRange(o, i0, false) })

	cols := o.Columns
	withheld := o.Restricted && song.Explicit
	disabled := !song.Playable || withheld
	current := ui.NewMemo(func() bool { return SongIsCurrent(song, o.current()) })
	key := it.key
	hover := theme.C("hover")

	sub := ""
	switch {
	case o.Subline != nil:
		sub = o.Subline(song)
	case !cols.Artist && cols.RowNumbers:
		sub = song.Artist
	}
	title := song.Name
	if o.Title != nil {
		title = o.Title(song)
	}
	// An upload among catalogue songs says so, in the row and in its name.
	uploaded := song.IsUpload() && !o.HideUploadMark
	rowName := song.Name
	if uploaded {
		rowName = UploadedLabel(rowName)
	}
	target := ActionTarget{Item: SongItem(*song), Name: song.Name, Key: key}
	if o.Container != nil {
		cont := *o.Container
		cont.Index = cont.place(i0)
		target.Container = &cont
	}
	ink, muted, faint := theme.C("ink"), theme.C("ink-muted"), theme.C("ink-faint")
	if disabled {
		ink, muted = faint, faint
	}
	highlighted := func() bool { st.ver.Track(); return o.Highlight != "" && idx() == st.hlIndex }

	el.Style(style.Height(TrackRowHeight), style.NoShrink(true), style.Direction(style.Horizontal), style.Align(style.Center),
		style.Padding(0, trackPadX), style.Gap(trackGap), style.Radius(tk.Radius["md"]),
		style.Hover(style.Background(hover)), theme.FadeStyle("feedback"),
		style.Dynamic(func() style.Attr {
			if highlighted() {
				return style.Background(theme.C("active"))
			}
			return style.Attr{}
		}))
	el.Role(ui.RoleRow).Label(rowName).Checked(func() bool { return st.Sel.Selected(key) })
	if withheld {
		// Unavailable but still focusable, with the reason as its description.
		// The tooltip is also the row's description.
		el.AccessDisabled(true).Tooltip(i18n.T("Explicit content is restricted on this account"))
	}
	hov := hoverOf(el)
	hot := func() bool { return hov() || el.FocusWithin() }
	// Assistive technology reads the row's true place, which moves as rows do.
	ui.Watch(func() int { return idx() + 2 }, func(i, _ int) { el.RowIndex(i) })

	// The selection's tint: a run of selected rows is one block.
	sel := theme.C("ink").Alpha(0.12)
	radius := tk.Radius["md"]
	el.Draw(func(p *ui.Painter, rc ui.Rect) {
		run := ui.Untrack(func() Run { return st.Sel.Run(idx()) })
		fillRun(p, rc, run, sel, radius)
	})
	ui.Effect(func() {
		st.Sel.Run(idx())
		el.Repaint()
	})

	DragFrom(el, DragOpts{
		Key:   key,
		Scope: st,
		Art:   o.Art,
		Payload: func() *DragPayload {
			if key == "" || withheld {
				return nil
			}
			items, _, group := st.Sel.GroupWith(key)
			label := song.Name
			if group {
				label = DescribeItems(items)
			} else {
				items = []Item{SongItem(*song)}
			}
			return &DragPayload{Items: items, Label: label, Art: song.Art.Small}
		},
	})

	// A Cmd/Shift+click on a link selects the row, as anywhere on it.
	selectRow := func(m ClickMods) {
		i := idx()
		st.nav.SetFocus(i)
		st.nav.Want(i)
		st.Sel.Click(i, m)
	}
	el.OnClick(func() {
		i := idx()
		st.nav.SetFocus(i)
		if !el.Focused() {
			st.nav.Want(i)
		}
		st.Sel.Click(i, ModsOf(c.Modifiers()))
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && !disabled && o.OnPlay != nil {
			o.OnPlay(idx())
		}
	})
	el.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key != ui.KeyEnter || ev.Mods != 0 || !el.Focused() {
			return false
		}
		if song.Playable && !withheld && o.OnPlay != nil {
			o.OnPlay(idx())
		}
		return true
	})
	st.nav.Claim(el, idx)
	st.nav.Keys(el, idx, &st.Sel)
	if st.refocus == key {
		st.refocus = ""
		c.Post(func() { el.Focus() })
	}
	// Focus leaving a row that is still there clears this; a row that goes
	// holding it (its song changed, so the list makes it anew) hands it on.
	el.OnFocus(func(on bool) {
		if on {
			st.holds = key
		} else if st.holds == key && el.Valid() {
			st.holds = ""
		}
	})
	ui.OnCleanup(func() {
		if st.holds == key {
			st.refocus, st.holds = key, ""
		}
	})
	st.Sel.Keys(el, idx)

	var links []ui.Element
	el.Children(func() {
		o.cell(ui.Row().Role(ui.RoleCell).Style(style.Justify(style.End), style.Align(style.Center), style.Height(style.Fill)), cellNumber).Children(func() {
			keptShow(current, func() { EqualiserBars(o.playing(), o.Motion) }, func() {
				// The play button is made at rest too, over the number and
				// invisible, so that assistive technology finds and presses it
				// (the pointer and Tab ignore it until the row is hovered).
				shown := func() bool { return hov() && !disabled }
				if !disabled {
					play := ui.ButtonBase().Style(style.Position(style.Absolute), style.Width(24), style.Right(0), style.Top(0), style.Bottom(0),
						style.Opacity(func() float32 {
							if shown() {
								return 1
							}
							return 0
						})).Label(i18n.T("Play {name}", "name", rowName)).IgnoreInput(func() bool { return !shown() })
					play.Children(func() { PlayGlyph(14, theme.GlyphOpts{Color: ink}) })
					play.OnClick(func() {
						if o.OnPlay != nil {
							o.OnPlay(idx())
						}
					})
				}
				number := func() string {
					i := idx()
					n := i + 1
					switch {
					case o.Rank != nil:
						if o.Rank.Of != nil {
							n = o.Rank.Of(i)
						}
					case !cols.RowNumbers && song.TrackNumber > 0:
						n = song.TrackNumber
					}
					return strconv.Itoa(n)
				}
				keptShow(func() bool { return !shown() }, func() {
					if o.Rank != nil {
						theme.Text(number, "title").Style(style.FontFeatures("tnum"), style.TextColor(ink), style.SingleLine(true))
						return
					}
					theme.Text(number, "sub").Style(style.FontFeatures("tnum"), style.TextColor(faint))
				})
			})
		})
		o.cell(ui.Row().Role(ui.RoleCell).Style(style.Gap(12), style.Align(style.Center)), cellTitle).Children(func() {
			if cols.Artwork {
				Artwork(o.Art, song.Art.Small, tk.Metric["track-art"], ArtOpts{})
			}
			ui.Column().Style(style.MinWidth(0), style.Grow(1), style.Justify(style.Center)).Children(func() {
				ui.Row().Style(style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(title).Style(theme.Type("ui"), style.TextColor(ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
						style.Dynamic(func() style.Attr {
							if current.Get() {
								return style.Of(style.FontWeight(500), style.TextColor(theme.C("play-ink")))
							}
							return style.Attr{}
						}))
					if song.Explicit {
						ExplicitMark()
					}
					if uploaded {
						UploadedBadge()
					}
					if song.CatalogID != "" && o.Popular != nil {
						keptShow(func() bool { return o.Popular()[song.CatalogID] }, func() {
							ui.Text(i18n.T("Popular")).Style(theme.Type("meta"), style.TextColor(faint), style.SingleLine(true), style.NoShrink(true))
						})
					}
				})
				if sub != "" {
					ui.Text(sub).Style(theme.Type("sub"), style.TextColor(muted), style.SingleLine(true))
				}
			})
		})
		// The links inside the row take the pointer, so they pass a right-click
		// on to the row's menu (Trigger's also).
		if cols.Artist {
			o.cell(ui.Row().Role(ui.RoleCell).Style(style.Align(style.Center)), cellArtist).Children(func() {
				ArtistLinks(func() []services.Artist { return o.Artists.OfSong(*song) }, song.Artist, muted, ArtistLinksOpts{
					Open: o.OpenArtist, Static: true, Hover: theme.C("ink"),
					Style: func(e ui.Element) { e.Style(theme.Type("sub"), style.SingleLine(true), style.MinWidth(0)) },
					// The element that takes the pointer (the link, or the chooser's
					// button: not the text inside it, which would take the press
					// from the button once Trigger makes it answer a right-click).
					Wire: func(e ui.Element) { links = append(links, e) },
					Click: func(m ClickMods) bool {
						if m.Range || m.Toggle {
							selectRow(m)
							return true
						}
						return false
					},
				})
			})
		}
		if cols.Album {
			o.cell(ui.Row().Role(ui.RoleCell).Style(style.Align(style.Center)), cellAlbum).Children(func() {
				links = trackLink(c, song.Album, song.AlbumID, muted, o.OpenAlbum, selectRow, links)
			})
		}
		if o.AddedBy != nil {
			o.cell(ui.Row().Role(ui.RoleCell).Style(style.Gap(8), style.Align(style.Center)), cellAddedBy).Children(func() {
				if p := o.AddedBy(i0); p != nil {
					name := p.Name
					if name == "" {
						name = "@" + p.Handle
					}
					Artwork(o.Art, p.Art.Small, 20, ArtOpts{Round: true})
					links = trackLink(c, name, p.ID, muted, o.OpenProfile, selectRow, links)
				}
			})
		}
		dur := "—"
		switch {
		case song.DurationMs > 0:
			dur = i18n.FormatDuration(time.Duration(song.DurationMs) * time.Millisecond)
		case o.BlankDuration:
			dur = ""
		}
		o.cell(ui.Row().Role(ui.RoleCell).Style(style.Justify(style.End), style.Align(style.Center)), cellDuration).Children(func() {
			if dur == "" {
				return
			}
			theme.Tabular(dur, tk.Type["sub"].Size).Style(theme.Type("sub"), style.TextColor(faint), style.SingleLine(true))
		})
		o.cell(ui.Row().Role(ui.RoleCell).Style(style.Justify(style.End), style.Align(style.Center)), cellActions).Children(func() {
			if o.Menus != nil {
				o.Menus.Trigger(el, target, TriggerOpts{Visible: hot, Select: &st.Sel, Index: idx}, links...)
			}
		})
	})
}

// trackLink is an artist or album cell: a link to the page when the song
// names one (underlined while hovered; a click opens it without selecting
// the row), plain text otherwise. A link is added to links, so that its
// right-click reaches the row's menu.
func trackLink(c *ui.Context, text, id string, col style.Color, open func(id string), selectRow func(ClickMods), links []ui.Element) []ui.Element {
	t := ui.Text(text).Style(theme.Type("sub"), style.TextColor(col), style.SingleLine(true), style.MinWidth(0))
	if id == "" || open == nil {
		return links
	}
	t.Role(ui.RoleLink).Style(style.Hover(style.Underline(true), style.TextColor(theme.C("ink")), style.Cursor(style.CursorPointer)))
	t.OnClick(func() {
		if m := ModsOf(c.Modifiers()); m.Range || m.Toggle {
			selectRow(m)
			return
		}
		open(id)
	})
	return append(links, t)
}

// skeletonRow is a row whose page is still loading: flat bars where the
// text goes, busy for assistive technology.
func (st *TrackListState) skeletonRow(o *TrackListOpts, tk *theme.Tokens, r ui.ListRow) {
	hover := theme.C("hover")
	rad := tk.Radius["sm"]
	// The list's own row element stays a layout box; the placeholder inside
	// it is the row on the tree and takes no focus.
	r.Element().Style(style.Height(TrackRowHeight), style.NoShrink(true)).Role(ui.RoleNone)
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, trackPadX, 0, trackPadX), style.Gap(trackGap), style.Align(style.Center)).
		Role(ui.RoleRow).Label(i18n.T("Loading")).Children(func() {
		o.cell(ui.Box(), cellNumber).Style(style.Height(1))
		o.cell(ui.Row().Style(style.Gap(12), style.Align(style.Center)), cellTitle).Children(func() {
			if o.Columns.Artwork {
				ui.Box().Style(style.Width(tk.Metric["track-art"]), style.Height(tk.Metric["track-art"]), style.NoShrink(true), style.Radius(rad), style.Background(hover))
			}
			ui.Box().Style(style.Width(style.Percent(40)), style.Height(14), style.Radius(rad), style.Background(hover))
		})
		bar := func(kind int) {
			o.cell(ui.Row(), kind).Children(func() {
				ui.Box().Style(style.Width(style.Percent(50)), style.Height(12), style.Radius(rad), style.Background(hover))
			})
		}
		if o.Columns.Artist {
			bar(cellArtist)
		}
		if o.Columns.Album {
			bar(cellAlbum)
		}
		if o.AddedBy != nil {
			bar(cellAddedBy)
		}
		o.cell(ui.Box(), cellDuration).Style(style.Height(1))
		o.cell(ui.Box(), cellActions).Style(style.Height(1))
	})
}

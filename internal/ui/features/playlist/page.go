package playlist

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// page is the view state of one visit to the playlist page: the router makes
// the page once for each entry of its history, so everything here belongs to
// the playlist shown.
type page struct {
	id  string
	pos *ui.ScrollState
	// list is the track list's selection and navigation; menus the item
	// menus of the page's lists and header.
	list  kit.TrackListState
	menus *kit.ActionMenus

	// q is the playlist as the query holds it, d what it holds, collab the
	// collaboration of a shared playlist, by who added each song (nil unless
	// the playlist is collaborative and Apple names an adder), shown the
	// songs as the sort and the filter list them.
	// tree is the library's tree, which a library playlist waits for.
	tree    *ui.Memo[store.Result[services.PlaylistTree]]
	waiting *ui.Memo[bool]
	q       *ui.Memo[store.Result[services.PlaylistDetail]]
	d       *ui.Memo[services.PlaylistDetail]
	pl      *ui.Memo[services.Playlist]
	collab  *ui.Memo[collabInfo]
	by      *ui.Memo[[]*services.SocialProfile]
	shown   *ui.Memo[shown]
	// editable: the user may edit it; inEdit: the edit mode shows; finding:
	// the song finder shows.
	editable, inEdit, finding *ui.Memo[bool]
	// ledgerCells are the facts of the strip under the cover.
	ledgerCells *ui.Memo[[]ledgerCell]

	// editing is the edit mode; focusToggle moves the focus to the button
	// that replaced the pressed Edit or Done.
	editing     *ui.Signal[bool]
	focusToggle bool
	editor      *editor
	collabOpen  *ui.Signal[bool]
	suggest     *suggestState
	featured    kit.CoverState
	more        kit.CoverState
	// tick is moved by the timer that asks the ledger's dates to be worded
	// again.
	tick *ui.Signal[int]
	// added caches addedByRows for the tracks and attributions it was made
	// from (the rows are rebuilt only when either is another list).
	added addedCache
	// sort and query are how the songs are sorted and narrowed (no key: the
	// playlist's own order); shownCache is what they make of the tracks.
	sort       kit.TrackSortState
	query      *ui.Signal[string]
	shownCache viewCache
}

// collabInfo is the playlist's collaboration when it has one.
type collabInfo struct {
	c  services.PlaylistCollaboration
	ok bool
}

// addedCache is addedByRows' last answer and what it came from.
type addedCache struct {
	tracks *services.Song
	nT     int
	by     *services.TrackAddedBy
	nBy    int
	rows   []*services.SocialProfile
	some   bool
}

// addedBy is addedByRows, kept while neither the tracks nor Apple's
// attributions change.
func (pg *page) addedBy(tracks []services.Song, c services.PlaylistCollaboration) ([]*services.SocialProfile, bool) {
	a := &pg.added
	var t *services.Song
	if len(tracks) > 0 {
		t = &tracks[0]
	}
	var by *services.TrackAddedBy
	if len(c.AddedBy) > 0 {
		by = &c.AddedBy[0]
	}
	if a.rows == nil || a.tracks != t || a.nT != len(tracks) || a.by != by || a.nBy != len(c.AddedBy) {
		rows := addedByRows(tracks, c)
		a.tracks, a.nT, a.by, a.nBy, a.rows, a.some = t, len(tracks), by, len(c.AddedBy), rows, false
		for _, r := range rows {
			if r != nil {
				a.some = true
				break
			}
		}
		if a.rows == nil {
			a.rows = []*services.SocialProfile{}
		}
	}
	return a.rows, a.some
}

// itemMenus are the page's action menus, once the shell has its actions.
func (p *playlists) itemMenus(pg *page) *kit.ActionMenus {
	if p.env.Actions == nil {
		return pg.menus
	}
	return kit.MenusIn(&pg.menus, p.env.Actions, &pg.list.Sel)
}

// keptPage is what a page of a playlist keeps while it is out of sight.
type keptPage struct {
	location string
	pos      *ui.ScrollState
	sortKey  string
	sortDesc bool
	query    string
}

// pagePhase is what the page shows of the playlist it asked for.
type pagePhase int

const (
	// phaseSkeleton: the playlist is on its way (or the tree, which a library
	// playlist waits for).
	phaseSkeleton pagePhase = iota
	phaseError
	phaseBody
)

// playlistPage is PlaylistPage: a catalogue or library playlist by the
// route's id. The whole page scrolls in one container, header included.
func (p *playlists) playlistPage(r *ui.Route) {
	c := ui.Current()
	id := r.Param("id")
	pg := p.newPage(r.Path(), id)
	lib := isLibraryID(id)
	waiting := pg.waiting
	if lib {
		ui.Watch(func() bool { t := pg.tree.Get(); return t.HasData && favourited(t.Data, id) }, func(fav, _ bool) {
			if fav {
				p.env.Nav.Replace(favouritesPath)
			}
		})
	}
	phase := ui.NewMemo(func() pagePhase {
		if waiting.Get() {
			return phaseSkeleton
		}
		switch q := pg.q.Get(); {
		case !q.HasData && q.Err != nil:
			return phaseError
		case !q.HasData:
			return phaseSkeleton
		}
		return phaseBody
	})
	if lib {
		// Shown from SQLite first; a change elsewhere swaps in.
		has := ui.NewMemo(func() bool { return pg.q.Get().HasData })
		ui.Effect(func() {
			if has.Get() {
				p.remote(id)
			}
		})
	}

	win := c.Size()
	gutter := func() float32 { return kit.PageGutter(win.Get().Width) }
	kit.PageScroll(pg.pos, gutter, func(pane *kit.Pane) {
		ui.DynamicOn(phase.Get, func(ph pagePhase) {
			switch ph {
			case phaseSkeleton:
				p.pageSkeleton()
			case phaseError:
				p.loadError(pg)
			default:
				p.playlistBody(pg, pane)
			}
		})
	})
}

// newPage makes the state of the page at location (a history location of
// playlist id) and what is made of the playlist: the memos the page reads.
// Call it as the page is made. The scroll, the sort and the find text are
// those the page had when it was last made at location (the shell makes a
// page again as Back shows it).
func (p *playlists) newPage(location, id string) *page {
	c := ui.Current()
	kept := p.kept.At(location, func() *keptPage { return &keptPage{location: location, pos: ui.NewScrollState()} })
	pg := &page{
		id: id, pos: kept.pos, editor: newEditor(),
		editing: ui.NewSignal(false), collabOpen: ui.NewSignal(false), tick: ui.NewSignal(0),
		query: ui.NewSignal(kept.query), suggest: newSuggestState(),
	}
	pg.sort.Duration = true
	pg.sort.Key, pg.sort.Desc = kept.sortKey, kept.sortDesc
	ui.Watch(pg.query.Get, func(q, _ string) { kept.query = q })
	ui.Watch(func() [2]any { return [2]any{pg.sort.Active(), pg.sort.Descending()} }, func(v, _ [2]any) {
		kept.sortKey, kept.sortDesc = v[0].(string), v[1].(bool)
	})
	// A library playlist waits for the tree: it may be the Favourite Songs
	// playlist, whose page is never drawn, and the sidebar loads the tree at
	// start, so the wait is short. Its detail is not asked for meanwhile.
	pg.waiting = ui.NewMemo(func() bool { return false })
	if isLibraryID(id) {
		pg.tree = ui.NewMemoFunc(func() store.Result[services.PlaylistTree] { return p.tree() }, nil)
		pg.waiting = ui.NewMemo(func() bool {
			t := pg.tree.Get()
			return !t.HasData && t.Err == nil || t.HasData && favourited(t.Data, id)
		})
	}
	pg.q = ui.NewMemoFunc(func() store.Result[services.PlaylistDetail] {
		if pg.waiting.Get() {
			return store.Result[services.PlaylistDetail]{}
		}
		return p.detail(id)
	}, nil)
	pg.d = ui.NewMemoFunc(func() services.PlaylistDetail { return pg.q.Get().Data }, func(a, b services.PlaylistDetail) bool { return reflect.DeepEqual(a, b) })
	pg.pl = ui.NewMemo(func() services.Playlist { return pg.d.Get().Playlist })
	pg.collab = ui.NewMemoFunc(func() collabInfo {
		// Nothing is asked until the playlist is known.
		if !pg.q.Get().HasData {
			return collabInfo{}
		}
		if collab := p.collabOf(id, pg.pl.Get()); collab != nil {
			return collabInfo{*collab, true}
		}
		return collabInfo{}
	}, func(a, b collabInfo) bool { return a.ok == b.ok && (!a.ok || reflect.DeepEqual(a.c, b.c)) })
	pg.by = ui.NewMemoFunc(func() []*services.SocialProfile {
		ci := pg.collab.Get()
		if !ci.ok {
			return nil
		}
		if rows, some := pg.addedBy(pg.d.Get().Tracks, ci.c); some {
			return rows
		}
		return nil
	}, sameSlice[*services.SocialProfile])
	pg.shown = ui.NewMemoFunc(func() shown { return pg.view(pg.d.Get().Tracks, pg.by.Get()) },
		func(a, b shown) bool { return sameSlice(a.songs, b.songs) && sameSlice(a.order, b.order) })
	pg.editable = ui.NewMemo(func() bool { d := pg.d.Get(); return d.Kind == "library" && d.Playlist.CanEdit })
	pg.inEdit = ui.NewMemo(func() bool { return pg.editable.Get() && pg.editing.Get() })
	pg.finding = ui.NewMemo(func() bool { return !pg.inEdit.Get() && len(pg.d.Get().Tracks) > 0 })
	// A playlist that stops being editable leaves the edit mode.
	ui.Watch(pg.editable.Get, func(editable, _ bool) {
		if !editable && pg.editing.Peek() {
			pg.editing.Set(false)
		}
	})

	// The dates of the ledger are worded again when the words would change.
	stampsOf := ui.NewMemoFunc(func() stampInfo {
		pg.tick.Get()
		now := c.Now()
		if p.now != nil {
			now = p.now()
		}
		ci := pg.collab.Get()
		var collab *services.PlaylistCollaboration
		if ci.ok {
			collab = &ci.c
		}
		return stampsOf(pg.pl.Get(), collab, now)
	}, func(a, b stampInfo) bool { return a.wake == b.wake && slices.Equal(a.cells, b.cells) })
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(func() [2]int64 { return [2]int64{int64(stampsOf.Get().wake), int64(pg.tick.Get())} }, func(v [2]int64, _ [2]int64) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if wake := time.Duration(v[0]); wake > 0 {
			cancel = c.After(max(time.Millisecond, wake), func() {
				cancel = nil
				pg.tick.Update(func(n int) int { return n + 1 })
			})
		}
	})
	pg.ledgerCells = ui.NewMemoFunc(func() []ledgerCell {
		ci := pg.collab.Get()
		var collab *services.PlaylistCollaboration
		if ci.ok {
			collab = &ci.c
		}
		return p.ledger(pg.d.Get(), collab, stampsOf.Get().cells...)
	}, slices.Equal)
	return pg
}

// favourited reports whether id is Apple's Favourite Songs playlist in tree.
func favourited(tree services.PlaylistTree, id string) bool {
	return slices.ContainsFunc(tree.Playlists, func(it services.TreePlaylist) bool {
		return it.Favorited && it.Playlist.ID == id
	})
}

// loadError is the page when the playlist could not be had: not found with
// a way back to the library's playlists, otherwise Try again.
func (p *playlists) loadError(pg *page) {
	back := kit.BackAction(i18n.T("Go to Playlists"), playlistsPath, p.env.Routed(playlistsPath), func(path string) { p.env.Nav.Push(path) })
	kit.DetailQueryError(kit.NounPlaylist, p.env.Queries, pg.q.Get, back, nil, keyDetail(pg.id))
}

// collabOf is the playlist's collaboration when it has one: only user
// playlists shared to Apple Music (pl.u-…) are asked. It is followed.
func (p *playlists) collabOf(id string, pl services.Playlist) *services.PlaylistCollaboration {
	cid := pl.CatalogID
	if cid == "" {
		cid = id
	}
	if !strings.HasPrefix(cid, "pl.u-") {
		return nil
	}
	if res := p.collaboration(id); res.HasData && res.Data.Collaborative {
		return &res.Data
	}
	return nil
}

// playList plays songs, the playlist as the page lists them (sorted, and
// narrowed by the filter), from song start, or shuffled. Main thread.
func (p *playlists) playList(id string, songs []services.Song, start int, shuffle bool) {
	from := services.PlayFrom{Kind: "playlist", ID: id}
	p.playSongs(songs, start, from, shuffle)
}

// setEditing enters or leaves the edit mode; the focus moves to the button
// that replaces the pressed one.
func (pg *page) setEditing(on bool) {
	pg.focusToggle = true
	pg.editor = newEditor()
	// The editor arranges the playlist itself, in its own order and whole.
	pg.clearView()
	pg.editing.Set(on)
}

// listMode is what the page lists of the playlist's songs.
type listMode int

const (
	listTracks listMode = iota
	listEmpty
	listEditor
	listEditorEmpty
)

// listKey is what decides how the songs are listed: the list is made again
// when it changes.
type listKey struct {
	mode listMode
	name string
	// editable and hasBy are the list's columns and actions, fixed as it is
	// made.
	editable, hasBy bool
}

// playlistBody is the loaded page: the header, the songs (or the editor, or
// an empty state) and the shelves.
func (p *playlists) playlistBody(pg *page, pane *kit.Pane) {
	menus := p.itemMenus(pg)
	p.header(pg, menus)
	p.collaboratorsDialog(pg)
	ui.DynamicOn(func() listKey {
		d := pg.d.Get()
		k := listKey{name: d.Playlist.Name, editable: pg.editable.Get(), hasBy: pg.by.Get() != nil}
		switch n := len(d.Tracks); {
		case pg.inEdit.Get() && n > 0:
			k.mode = listEditor
		case pg.inEdit.Get():
			k.mode = listEditorEmpty
		case n > 0:
			k.mode = listTracks
		default:
			k.mode = listEmpty
		}
		return k
	}, func(k listKey) {
		switch k.mode {
		case listEditor:
			p.editorList(pg, pane)
		case listEditorEmpty:
			emptyBlock(i18n.T("Nothing left to arrange"),
				i18n.T("Add songs with “Add to playlist” in any song, album or playlist menu."))
		case listTracks:
			p.trackList(pg, k, menus, pane)
		default:
			text := i18n.T("Songs added to it in Apple Music on any device appear here after the next sync.")
			if k.editable {
				text = i18n.T("Add songs with “Add to playlist” in any song, album or playlist menu, or pick from the suggestions below.")
			}
			emptyBlock(i18n.T("This playlist is empty"), text)
		}
	})
	ui.Show(func() bool { return pg.editable.Get() && !pg.inEdit.Get() }, func() { p.suggestionsShelf(pg) })
	p.featuredShelf(pg, menus)
	p.moreShelf(pg, menus)
	if menus != nil {
		menus.Popup()
	}
}

// curatorName is who made the playlist, "" when nobody is named.
func curatorName(d services.PlaylistDetail) string {
	if d.Curator.Name != "" {
		return d.Curator.Name
	}
	return d.Playlist.Curator
}

// bylineKind is whose name the header's byline shows.
type bylineKind int

const (
	bylineNone bylineKind = iota
	bylineCollaborators
	bylineCurator
)

// bylineKey is what the byline shows: it is made again when it changes.
type bylineKey struct {
	kind bylineKind
	// label and faces word a collaborative playlist's byline; name and path
	// a curator's.
	label, faces string
	name, path   string
}

// bylineRow is who made the playlist: the collaborators of a shared
// playlist, else a link to the curator's or profile's page when Sona has
// one, or plain text.
func (p *playlists) bylineRow(pg *page) {
	key := func() bylineKey {
		d := pg.d.Get()
		if ci := pg.collab.Get(); ci.ok {
			var faces []string
			for _, pr := range ci.c.Collaborators[:min(stackFaces, len(ci.c.Collaborators))] {
				faces = append(faces, pr.ID+"|"+personName(pr)+"|"+pr.Art.Small)
			}
			return bylineKey{kind: bylineCollaborators, label: collaboratorsLabel(ci.c), faces: strings.Join(faces, "\n")}
		}
		if name := curatorName(d); name != "" {
			return bylineKey{kind: bylineCurator, name: name, path: curatorPath(d)}
		}
		return bylineKey{}
	}
	ui.Show(func() bool { return key().kind != bylineNone }, func() {
		ui.Row().Key("byline").Style(style.Margin(6, 0, 0, 0), style.MinWidth(0), style.TextColor(theme.C("ink")),
			style.FontSize(theme.Current().Type["heading"].Size), style.FontWeight(500)).Children(func() {
			ui.DynamicOn(key, func(k bylineKey) {
				switch k.kind {
				case bylineCollaborators:
					p.collaboratorsByline(pg)
				case bylineCurator:
					p.byline(k.name, k.path)
				}
			})
		})
	})
}

// curatorPath is the page of the playlist's curator or profile, "" when it
// has none.
func curatorPath(d services.PlaylistDetail) string {
	cur := d.Curator
	switch {
	case cur.ID != "" && (cur.Kind == "apple-curator" || cur.Kind == "curator"):
		return "/curator/" + cur.ID
	case cur.ID != "" && cur.Kind == "profile":
		return "/profile/" + cur.ID
	}
	return ""
}

// byline is who made the playlist: a link to the curator's or profile's page
// when Sona has one, else plain text.
func (p *playlists) byline(name, path string) {
	if path != "" && p.env.Routed(path) {
		ui.Link(name, path).Key("curator").Style(style.TextColor(theme.C("ink")), style.SingleLine(true))
		return
	}
	ui.Text(name).Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
}

// stampKind is how the ledger words the date beside "Updated …".
type stampKind int

const (
	// stampNone: no such date is shown. A personal mix is Apple's, and the
	// day it was added says nothing; only "Updated" does.
	stampNone stampKind = iota
	// stampCreated: the user made the playlist, so `dateAdded` is its
	// creation date.
	stampCreated
	// stampAdded: somebody else made it and the user added or joined it, so
	// `dateAdded` is when it came to their library.
	stampAdded
)

// stampKindOf is what a library playlist's `dateAdded` means. A personal mix
// is Apple's and has no such date shown. A collaborative playlist is the
// user's own when they host it (they are its owner); any other playlist is
// when they can edit it: one added from Apple Music or a curator, or joined,
// is not theirs to edit.
func stampKindOf(pl services.Playlist, collab *services.PlaylistCollaboration) stampKind {
	switch {
	case isPersonalMix(pl):
		return stampNone
	case collab != nil:
		if collab.Viewer == services.RoleOwner {
			return stampCreated
		}
		return stampAdded
	case pl.CanEdit:
		return stampCreated
	}
	return stampAdded
}

// stampInfo is the ledger's dated cells and how long they stay right.
type stampInfo struct {
	cells []ledgerCell
	// wake is when the words would change (0: they never do).
	wake time.Duration
}

// stampsOf are the ledger's dated cells: the date the library holds the
// playlist ("Created" for the user's own, "Added" for one somebody else
// made; Apple gives no creation date for those, see
// docs/apple-music-reference.md) and when it last changed, each with the
// exact date and time behind it. An update on the same day as the date, or
// before it, is left out: one cell, and never "Updated" earlier than the
// date beside it. A personal mix shows only "Updated". Unknown dates leave
// their cell out. The page is asked back when the words would change: at the
// next local midnight, and every minute while the update was today.
func stampsOf(pl services.Playlist, collab *services.PlaylistCollaboration, now time.Time) stampInfo {
	kind := stampKindOf(pl, collab)
	var dated, updated *time.Time
	if pl.DateAdded > 0 && kind != stampNone {
		t := time.UnixMilli(pl.DateAdded).In(time.Local)
		dated = &t
	}
	if pl.LastModified > 0 {
		t := time.UnixMilli(pl.LastModified).In(time.Local)
		updated = &t
	}
	if dated == nil && updated == nil {
		return stampInfo{}
	}
	wake := i18n.NextMidnight(now, time.Local).Sub(now)
	if updated != nil && i18n.CalendarDays(*updated, now, time.Local) <= 0 {
		wake = min(wake, time.Minute)
	}
	return stampInfo{cells: stampCells(dated, kind, updated, now), wake: max(time.Millisecond, wake)}
}

// stampCells words the date and the update against now; see stampsOf.
func stampCells(dated *time.Time, kind stampKind, updated *time.Time, now time.Time) []ledgerCell {
	var cells []ledgerCell
	if dated != nil {
		cells = append(cells, ledgerCell{text: datedText(kind, *dated, now), detail: i18n.FormatDateTime(*dated)})
	}
	if updated != nil && (dated == nil || i18n.CalendarDays(*dated, *updated, time.Local) > 0) {
		cells = append(cells, ledgerCell{
			text:   i18n.T("Updated {when}", "when", i18n.RelativeDay(*updated, now, time.Local)),
			detail: i18n.FormatDateTime(*updated),
		})
	}
	return cells
}

// datedText is "Created today", "Created yesterday" or, from two days back,
// "Created 3 March 2024", and the same with "Added": the day a playlist came
// about rarely matters to the minute.
func datedText(kind stampKind, t, now time.Time) string {
	days := i18n.CalendarDays(t, now, time.Local)
	if kind == stampAdded {
		switch {
		case days <= 0:
			return i18n.T("Added today")
		case days == 1:
			return i18n.T("Added yesterday")
		}
		return i18n.T("Added {date}", "date", i18n.FormatDate(t, i18n.DateLong))
	}
	switch {
	case days <= 0:
		return i18n.T("Created today")
	case days == 1:
		return i18n.T("Created yesterday")
	}
	return i18n.T("Created {date}", "date", i18n.FormatDate(t, i18n.DateLong))
}

// playKey is what the Play and Shuffle buttons are named for.
type playKey struct{ name, play, shuffle string }

// headerActions are the header's controls: Play and Shuffle, the library
// button of a catalogue playlist, the ratings, Edit and the item menu; in edit
// mode Done and "Name and description" replace them.
func (p *playlists) headerActions(pg *page, head ui.Element, menus *kit.ActionMenus) {
	id := pg.id
	ui.Show(pg.inEdit, func() {
		done := keepfocus.Mark(kit.Button(i18n.T("Done"), kit.ButtonOpts{Size: kit.SizeSM, Icon: "check"}).Key("done"), "playlist.done")
		if pg.focusToggle {
			pg.focusToggle = false
			done.AutoFocus()
		}
		done.OnClick(func() { pg.setEditing(false) })
		kit.Button(i18n.T("Name and description"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Key("details").HasPopup(ui.PopupDialog).OnClick(func() {
			d := pg.d.Peek()
			p.dialogs.show(dialogState{kind: dialogDetails, id: id, name: d.Playlist.Name, description: d.Playlist.Description, isPublic: d.IsPublic})
		})
		kit.Button(i18n.T("Cover"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "image"}).Key("cover").HasPopup(ui.PopupDialog).OnClick(func() {
			p.changeCover(id, pg.pl.Peek().Name)
		})
	}, func() {
		// Play and Shuffle take the songs as the page lists them.
		playable := ui.NewMemo(func() bool {
			return slices.ContainsFunc(pg.shown.Get().songs, func(s services.Song) bool { return s.Playable })
		})
		ui.DynamicOn(func() playKey {
			k := playKey{name: pg.pl.Get().Name}
			if trimmed(pg.query.Get()) {
				// Name the controls for what they queue: the songs found.
				n := len(pg.shown.Get().songs)
				k.play = i18n.T("{found, plural, one {Play the # song found} other {Play the # songs found}}", "found", n)
				k.shuffle = i18n.T("{found, plural, one {Shuffle the # song found} other {Shuffle the # songs found}}", "found", n)
			}
			return k
		}, func(k playKey) {
			kit.PlayButtons(kit.PlayButtonsOpts{
				Label: k.name, PlayLabel: k.play, ShuffleLabel: k.shuffle, Shuffle: true,
				Disabled: func() bool { return !playable.Get() },
				OnPlay:   func() { p.playList(id, pg.shown.Peek().songs, 0, false) },
				OnShuffle: func() {
					p.playList(id, pg.shown.Peek().songs, 0, true)
				},
			})
		})
		ui.DynamicOn(pg.pl.Get, func(pl services.Playlist) {
			if st := p.env.ItemStates; st != nil {
				item := kit.StateOfPlaylist(pl)
				if pl.Source == services.SourceCatalog {
					st.LibraryButton(kit.StatePlaylists, item, pl.Name, "")
				}
				st.RatingButtons(kit.StatePlaylists, item, pl.Name)
			}
		})
		ui.Show(pg.editable, func() {
			edit := keepfocus.Mark(kit.Button(i18n.T("Edit"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "pencil"}).Key("edit"), "playlist.edit")
			if pg.focusToggle {
				pg.focusToggle = false
				edit.AutoFocus()
			}
			edit.OnClick(func() { pg.setEditing(true) })
		})
		if menus != nil {
			ui.DynamicOn(pg.pl.Get, func(pl services.Playlist) {
				menus.Trigger(head, kit.ActionTarget{Item: kit.PlaylistItem(pl), Name: pl.Name}, kit.TriggerOpts{Header: true})
			})
		}
	})
}

// trackList is the playlist's songs: number, artwork, artist and album
// columns, and for a collaborative playlist who added each, under a field to
// find a song in it. The headers sort the songs and the field narrows them;
// both are only how the page lists them, so Play, Remove and the "Added by"
// column go through the songs' places in the playlist. An editable playlist
// gives its rows the playlist as their container, so their menus offer
// Remove from playlist.
func (p *playlists) trackList(pg *page, k listKey, menus *kit.ActionMenus, pane *kit.Pane) {
	c := ui.Current()
	id := pg.id
	songs := func() []services.Song { return pg.shown.Get().songs }
	ui.Show(func() bool { return len(songs()) == 0 }, func() {
		theme.Text(func() string {
			return i18n.T("No song in this playlist matches “{query}”.", "query", pg.query.Get())
		}, "sub").Style(style.TextColor(theme.C("ink-muted")), style.Padding(16, 8))
	}, func() {
		pg.sort.Duration = true
		pg.sort.OnSort = func(key string) {
			pg.sort.Toggle(key)
			c.Announce(sortAnnouncement(pg.sort))
		}
		o := p.env.TrackOpts(menus, false)
		o.Label = i18n.T("Songs in {playlistName}", "playlistName", k.name)
		o.Columns = kit.TrackColumns{RowNumbers: true, Artwork: true, Artist: true, Album: true}
		o.OnPlay = func(i int) { p.playList(id, pg.shown.Peek().songs, i, false) }
		o.Sort = &pg.sort
		o.NoPopup = true
		o.Pane = pane
		if k.editable {
			// Row i is the song at place Order[i] of the playlist while the
			// page sorts or filters.
			container := &kit.ActionContainer{Kind: "playlist", ID: id, Editable: true}
			ui.WatchFunc(func() []int { return pg.shown.Get().order }, func(order, _ []int) { container.Order = order }, nil)
			o.Container = container
		}
		if k.hasBy {
			o.AddedBy = func(i int) *services.SocialProfile {
				by := pg.by.Peek()
				place := pg.shown.Peek().place(i)
				if place < 0 || place >= len(by) {
					return nil
				}
				return by[place]
			}
		}
		kit.TrackList(&pg.list, func() int { return len(songs()) }, func(i int) *services.Song { return &songs()[i] }, o)
	})
}

// songFinder is the field at the right end of the header's strip, "Find in
// playlist", and, while it holds a query, how many of the playlist's songs
// match it. Escape in the field clears it. A collaborative playlist's field
// also matches who added a song (by), and its placeholder says so.
func (p *playlists) songFinder(pg *page) {
	// A reversed row: the field sits at the row's right end, the count to its
	// left.
	ui.Row().Key("find").Style(style.Reverse(true), style.Gap(12), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		ui.Column().Key("field").Style(style.NoShrink(true)).Role(ui.RoleSearch).Label(i18n.T("Find songs in this playlist")).Children(func() {
			label := i18n.T("Find in playlist")
			ui.DynamicOn(func() bool { return pg.by.Get() != nil }, func(collaborative bool) {
				keepfocus.Mark(kit.SearchField(pg.query, kit.SearchFieldOpts{Placeholder: findPlaceholder(collaborative), A11yLabel: label, Width: 240}).Element, "playlist.find")
			})
		})
		ui.Show(func() bool { return trimmed(pg.query.Get()) }, func() {
			theme.FiguresOf(func() string {
				return i18n.T("{found} of {total, plural, one {# song} other {# songs}}",
					"found", i18n.FormatNumber(float64(len(pg.shown.Get().songs))), "total", len(pg.d.Get().Tracks))
			}, "sub").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
		})
		p.announceFound(pg)
	})
}

// findPlaceholder is what the find field shows while empty: it says the
// adder is found too only on a collaborative playlist.
func findPlaceholder(collaborative bool) string {
	if collaborative {
		return i18n.T("Find in playlist or by who added")
	}
	return i18n.T("Find in playlist")
}

// foundSaid is the filter's result as it is read out.
type foundSaid struct {
	query string
	found int
}

// announceFound reads out the filter's result when it changes (a filter's
// result is not otherwise announced).
func (p *playlists) announceFound(pg *page) {
	c := ui.Current()
	ui.Watch(func() foundSaid {
		if !trimmed(pg.query.Get()) {
			return foundSaid{}
		}
		return foundSaid{pg.query.Get(), len(pg.shown.Get().songs)}
	}, func(v, _ foundSaid) {
		switch {
		case v.query == "":
		case v.found > 0:
			c.Announce(i18n.T("{matches, plural, one {# song matches} other {# songs match}}", "matches", v.found))
		default:
			c.Announce(i18n.T("No song matches “{query}”", "query", v.query))
		}
	})
}

// sortAnnouncement says the order the songs are in now, as a click on a
// header changed it.
func sortAnnouncement(s kit.TrackSortState) string {
	var by string
	switch s.Key {
	case kit.SortTitle:
		by = i18n.T("Title")
	case kit.SortArtist:
		by = i18n.T("Artist")
	case kit.SortAlbum:
		by = i18n.T("Album")
	case kit.SortDuration:
		by = i18n.T("Duration")
	case kit.SortAddedBy:
		by = i18n.T("Added By")
	default:
		return i18n.T("Songs in playlist order")
	}
	if s.Desc {
		return i18n.T("Songs sorted by {column}, descending", "column", by)
	}
	return i18n.T("Songs sorted by {column}, ascending", "column", by)
}

// featuredShelf is the playlist's featured artists as round tiles linking to
// their pages.
func (p *playlists) featuredShelf(pg *page, menus *kit.ActionMenus) {
	has := ui.NewMemo(func() bool { return len(pg.d.Get().FeaturedArtists) > 0 })
	items := ui.NewMemoFunc(func() []kit.CoverItem {
		linked := p.env.Routed("/artist/x")
		d := pg.d.Get()
		items := make([]kit.CoverItem, len(d.FeaturedArtists))
		for i, a := range d.FeaturedArtists {
			it := kit.ArtistItem(a)
			items[i] = kit.CoverItem{Key: a.ID, Title: a.Name, Art: a.Art.Medium, Round: true, Motion: a.Motion, Item: &it}
			if linked {
				id := a.ID
				items[i].Open = func() { p.env.Nav.Push("/artist/" + id) }
			}
		}
		return items
	}, nil)
	ui.Show(has, func() {
		title := i18n.T("Featured Artists")
		p.shelf(&pg.featured, title, title, featuredTile, items, menus)
	})
}

// moreShelf is the curator's other playlists ("More like this" when nobody
// is named) linking to their pages.
func (p *playlists) moreShelf(pg *page, menus *kit.ActionMenus) {
	has := ui.NewMemo(func() bool { return len(pg.d.Get().MoreByCurator) > 0 })
	items := ui.NewMemoFunc(func() []kit.CoverItem {
		linked := p.env.Routed(playlistPath)
		d := pg.d.Get()
		items := make([]kit.CoverItem, len(d.MoreByCurator))
		for i, m := range d.MoreByCurator {
			it := kit.PlaylistItem(m)
			items[i] = kit.CoverItem{Key: m.ID, Title: m.Name, Subtitle: m.Curator, Art: m.Art.Medium, Motion: m.Motion, Item: &it}
			if linked {
				id := m.ID
				items[i].Open = func() { p.openPlaylist(id) }
			}
		}
		return items
	}, nil)
	ui.Show(has, func() {
		ui.DynamicOn(func() string { return pg.d.Get().Curator.Name }, func(name string) {
			title := i18n.T("More Like This")
			if name != "" {
				title = i18n.T("More from {curatorName}", "curatorName", name)
			}
			p.shelf(&pg.more, title, i18n.T("More playlists from this curator"), moreTile, items, menus)
		})
	})
}

// The shelves' smallest tiles: the featured artists are a row of small
// portraits, the curator's playlists are covers.
const (
	featuredTile = 100
	moreTile     = 144
)

// shelf is a titled single row of cover tiles, minTile wide at least.
func (p *playlists) shelf(st *kit.CoverState, title, label string, minTile float32, items *ui.Memo[[]kit.CoverItem], menus *kit.ActionMenus) {
	kit.Shelf(kit.ShelfOpts{Title: title}, func() {
		kit.CoverRow(st, items, kit.CoverRowOpts{CoverOpts: kit.CoverOpts{
			Min: minTile, Label: label, Art: p.env.Art, Motion: p.env.Motion, Menus: menus, NoPopup: true,
		}})
	})
}

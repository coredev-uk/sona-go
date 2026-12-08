package main

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// collections is the state of the Collections sections.
var collections = struct {
	size     *ui.Signal[int] // index into collectionSizes
	video    *ui.Signal[bool]
	grid     kit.CoverState
	gridPos  *ui.ScrollState
	shelf    kit.CoverShelfState
	shelfN   *ui.Signal[int] // index into shelfSizes
	tracks   kit.TrackListState
	trackPos *ui.ScrollState
	cols     *ui.Signal[int] // 0 numbers by track, 1 by row
	artist   *ui.Signal[bool]
	album    *ui.Signal[bool]
	current  *ui.Signal[int]
	sort     *kit.TrackSortState
	dropped  *ui.Signal[string]
	dragGrid kit.CoverState
}{
	size: ui.NewSignal(0), video: ui.NewSignal(false), gridPos: ui.NewScrollState(), shelfN: ui.NewSignal(3),
	trackPos: ui.NewScrollState(), cols: ui.NewSignal(0), artist: ui.NewSignal(true), album: ui.NewSignal(true),
	current: ui.NewSignal(2), sort: &kit.TrackSortState{Key: kit.SortTitle}, dropped: ui.NewSignal(""),
}

var (
	collectionSizes = []int{12, 240, 5000}
	shelfSizes      = []int{0, 4, 8, 12, 24}
)

func init() {
	register(section{name: "Collections / CoverGrid", build: collectionsGrid})
	register(section{name: "Collections / CoverShelf", build: collectionsShelf})
	register(section{name: "Collections / TrackList", build: collectionsTracks})
	register(section{name: "Collections / Drag", build: collectionsDrag})
}

// galleryAlbum is tile i: every seventh is explicit, an artist's round
// tile, an unreleased album; the rest play.
func galleryAlbum(i int, g *gallery) *kit.CoverItem {
	id := strconv.Itoa(i)
	it := kit.AlbumItem(services.Album{ID: id, Name: "Album " + id, Artist: "Artist " + id})
	ci := &kit.CoverItem{
		Key: "a" + id, Title: "Album " + id, Subtitle: "Artist " + id, Art: "/art/k" + id + "/x.jpg", Item: &it,
		Open: func() {}, Play: &kit.CoverPlay{Label: "Album " + id, Run: func() {}},
	}
	switch i % 7 {
	case 1:
		ci.Round, ci.Play = true, nil
	case 3:
		ci.Explicit = true
	case 5:
		ci.Play, ci.Badge = nil, "Out 19 Nov"
	}
	return ci
}

func collectionsGrid(g *gallery) {
	k := &collections
	note("kit.CoverGrid: tiles at least 160 wide, 24 across and 28 down, exact-size art; Ctrl/Shift+click and Shift+arrows select, arrows move, drag a tile. Above 200 tiles only the rows in view are built.")
	panel(func() {
		knob("Tiles", func() {
			ui.Segmented(k.size, "12", "240", "5000").Label("Tiles")
		})
		knob("Aspect", func() {
			ui.Checkbox(k.video, "16:9 covers")
		})
	})
	sc := ui.ScrollView().TrackScroll(k.gridPos).Style(s.Height(560), s.Width(s.Fill), s.Padding(28, 32, 24, 32))
	sc.Children(func() {
		// The covers' shape is fixed as the grid is made: the knob makes it anew.
		ui.Dynamic(func() {
			kit.CoverGrid(&k.grid, func() int { return collectionSizes[k.size.Get()] }, func(i int) *kit.CoverItem { return galleryAlbum(i, g) }, kit.CoverGridOpts{
				CoverOpts: kit.CoverOpts{Label: "Albums", Art: g.art, Video: k.video.Get()},
				Pane:      &kit.Pane{Pos: k.gridPos, Bounds: func() ui.Rect { return sc.Bounds() }},
			})
		})
	})
}

func collectionsShelf(g *gallery) {
	k := &collections
	note("kit.CoverShelf: one row that fits the width, \"See all\" to the section's page, else \"Show all\" in place; nothing for an empty list.")
	panel(func() {
		knob("Items", func() {
			ui.Segmented(k.shelfN, "0", "4", "8", "12", "24").Label("Items")
		})
	})
	// Tiles of the same count are the same tiles: a memo that says so does
	// not wake the shelves for a knob that changed nothing.
	items := ui.NewMemoFunc(func() []kit.CoverItem {
		items := make([]kit.CoverItem, shelfSizes[k.shelfN.Get()])
		for i := range items {
			items[i] = *galleryAlbum(i, g)
		}
		return items
	}, func(a, b []kit.CoverItem) bool { return len(a) == len(b) })
	more := ui.NewMemoFunc(func() []kit.CoverItem { return items.Get()[:min(len(items.Get()), 8)] },
		func(a, b []kit.CoverItem) bool { return len(a) == len(b) })
	ui.Column().Style(s.Padding(24, 32)).Children(func() {
		kit.CoverShelf(&k.shelf, "Recently Added", items, kit.CoverShelfOpts{
			CoverOpts: kit.CoverOpts{Art: g.art}, First: true,
		})
		kit.CoverShelf(&collectionsMore, "Made for you", more, kit.CoverShelfOpts{
			CoverOpts: kit.CoverOpts{Art: g.art}, More: func() {},
		})
	})
}

var collectionsMore kit.CoverShelfState

func collectionsTracks(g *gallery) {
	k := &collections
	note("kit.TrackList: 44 DIP rows, sortable headers, Ctrl/Shift+click and arrows select, double-click or Enter plays, right-click for the row's menu. Above 200 rows only the rows in view are built.")
	panel(func() {
		knob("Rows", func() {
			ui.Segmented(k.size, "12", "240", "5000").Label("Rows")
		})
		knob("Numbers", func() {
			ui.Segmented(k.cols, "Album track", "Row").Label("Numbers")
		})
		knob("Columns", func() {
			ui.Checkbox(k.artist, "Artist")
			ui.Checkbox(k.album, "Album")
		})
	})
	song := func(i int) *services.Song {
		id := strconv.Itoa(i)
		return &services.Song{
			ID: "s" + id, Name: "Song " + id, Artist: "Artist " + id, Album: "Album " + id, ArtistID: "a", AlbumID: "b",
			DurationMs: 195000 + int64(i)*1000, Playable: i%11 != 4, Explicit: i%5 == 2, TrackNumber: i + 1, DiscNumber: 1,
			Art: services.Art{Small: "/art/k" + id + "/s.jpg"},
		}
	}
	k.sort.OnSort = func(key string) { k.sort.Set(key, k.sort.Active() == key && !k.sort.Descending()) }
	sc := ui.ScrollView().TrackScroll(k.trackPos).Style(s.Height(520), s.Width(s.Fill), s.Padding(12, 32, 24, 32))
	sc.Children(func() {
		// The columns are fixed as the list is made: a knob makes it anew.
		ui.Dynamic(func() {
			kit.TrackList(&k.tracks, func() int { return collectionSizes[k.size.Get()] }, song, kit.TrackListOpts{
				Label:   "Songs",
				Columns: kit.TrackColumns{RowNumbers: k.cols.Get() == 1, Artwork: true, Artist: k.artist.Get(), Album: k.album.Get()},
				Sort:    k.sort,
				OnPlay:  func(i int) { k.current.Set(i) },
				Current: func() *services.QueueItem { return &services.QueueItem{ID: "s" + strconv.Itoa(k.current.Get())} },
				Playing: func() bool { return true },
				Art:     g.art,
				Pane:    &kit.Pane{Pos: k.trackPos, Bounds: func() ui.Rect { return sc.Bounds() }},
			})
		})
	})
}

func collectionsDrag(g *gallery) {
	k := &collections
	note("The drag engine: a press that travels 4 DIPs starts a drag; the ghost card says what a drop does; the innermost target that accepts takes it, and a target that declines lets the one around it have it.")
	theme.Text(func() string { return "Last drop: " + k.dropped.Get() }, "secondary").Style(s.TextColor(theme.C("ink-muted")))
	ui.Row().Style(s.Gap(24), s.Padding(16, 0), s.Align(s.Start)).Children(func() {
		ui.Box().Style(s.Width(520)).Children(func() {
			kit.CoverGrid(&k.dragGrid, func() int { return 6 }, func(i int) *kit.CoverItem { return galleryAlbum(i, g) }, kit.CoverGridOpts{
				CoverOpts: kit.CoverOpts{Label: "Albums", Art: g.art, Min: 140},
			})
		})
		outer := ui.Column().Key("queue").Style(s.Width(260), s.Height(260), s.Padding(24), s.Gap(16), s.Radius(theme.Current().Radius["lg"]), s.Background(theme.C("surface")))
		over := kit.DropOn(outer, "queue", kit.DropTarget{
			Describe: func(p *kit.DragPayload) string { return "Add to the queue" },
			Drop:     func(p *kit.DragPayload, at kit.DragPoint) { k.dropped.Set("queue: " + p.Label) },
		})
		outer.Style(s.BorderWidth(func() float32 { return border(over()) }), s.BorderColor(theme.C("ink")))
		outer.Children(func() {
			text("Queue", "heading").Style(s.TextColor(theme.C("ink")))
			road := ui.Column().Key("road").Style(s.Padding(16), s.Radius(theme.Current().Radius["md"]), s.Background(theme.C("raised")))
			overRoad := kit.DropOn(road, "road", kit.DropTarget{
				Describe: func(p *kit.DragPayload) string { return "Add to “Road trip”" },
				Drop:     func(p *kit.DragPayload, at kit.DragPoint) { k.dropped.Set("Road trip: " + p.Label) },
			})
			road.Style(s.BorderWidth(func() float32 { return border(overRoad()) }), s.BorderColor(theme.C("amber-ink")))
			road.Children(func() { text("Road trip", "body").Style(s.TextColor(theme.C("ink"))) })
			locked := ui.Column().Key("locked").Style(s.Padding(16), s.Radius(theme.Current().Radius["md"]), s.Background(theme.C("raised")))
			kit.DropOn(locked, "locked", kit.DropTarget{Accepts: func(*kit.DragPayload) bool { return false }})
			locked.Children(func() { text("Declines: the queue takes it", "body").Style(s.TextColor(theme.C("ink-muted"))) })
		})
	})
}

// border is the width of a drop target's outline: 2 while a drag is over it.
func border(over bool) float32 {
	if over {
		return 2
	}
	return 0
}

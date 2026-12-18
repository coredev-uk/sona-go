package discover

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// listState is the state of a room's or a chart's list: its further pages, the
// songs of a track list and the lists' own state.
type listState struct {
	pager  pager
	tracks kit.TrackListState
	grid   kit.ItemGridState
	// songs are the songs of the items loaded as last made.
	songs []services.Song
}

// listSongs is the songs the loaded items hold, in order.
func (st *listState) listSongs(pages *ui.Memo[itemPages]) *ui.Memo[[]services.Song] {
	return ui.NewMemoFunc(func() []services.Song {
		p := pages.Get()
		var out []services.Song
		for i := range p.count {
			if it := p.at(i); it != nil && it.Song != nil {
				out = append(out, *it.Song)
			}
		}
		st.songs = out
		return out
	}, nil)
}

// roomPage is the state of the room page.
type roomPage struct {
	pg    pageView
	menus *kit.ActionMenus
	list  listState
	skel  kit.WidthTracker
}

// sortLabels are the room's orders in Sona's words; another order is shown as
// Apple names it.
func sortLabel(sort string) string {
	switch sort {
	case "featured":
		return i18n.T("Editors' order")
	case "alphabet":
		return i18n.T("A to Z")
	case "releaseDate":
		return i18n.T("Newest first")
	}
	return sort
}

// roomPage is an editorial section in full ("See all"), in pages of 100.
func (d *discover) roomPage(r *ui.Route) {
	st := &d.room
	id := r.Param("id")
	sort := func() string { return roomSearch(r) }
	q := resultOf(func() store.Result[services.RoomPage] { return d.roomFirst(id, sort()) })
	st.list.pager.start()
	st.pg.body(func() string { return "room/" + id + "|" + sort() }, func(pane *kit.Pane) {
		// Another order starts over from the first page.
		ui.Watch(sort, func(_, prev string) {
			if prev != "" {
				st.list.pager.want.Set(0)
			}
		})
		ui.DynamicOn(stateOf(q).Get, func(k loadState) {
			switch k {
			case stateLoaded:
				remakeOn(func() services.RoomPage { return q.Get().Data }, func(room services.RoomPage) {
					d.roomContent(r, st, pane, id, sort, room)
				})
			case stateFailed:
				kit.QueryError(d.env.Queries, i18n.T("Couldn't load this list"), q.Get, keyRoom(id, sort()))
			default:
				d.masthead("", nil, true, nil)
				d.shelvesSkeleton(&st.skel, false)
			}
		})
	})
}

// roomContent is a loaded room: its title and Order, and its items as a track
// list or a grid.
func (d *discover) roomContent(r *ui.Route, st *roomPage, pane *kit.Pane, id string, sort func() string, room services.RoomPage) {
	r.Title(room.Title)
	ctx := d.env.ItemsCtx(st.menus)
	pages := ui.NewMemoFunc(func() itemPages {
		// The sort is read here, followed: the fetch runs on a goroutine, where a signal may not be read.
		so := sort()
		return d.morePages(&st.list.pager, keyRoom(id, so), room.Items, room.Next, func(ctx context.Context, offset int) (services.ItemPage, error) {
			return d.api.RoomItems(ctx, id, so, offset)
		})
	}, nil)
	order := func() {
		if len(room.Sorts) < 2 {
			return
		}
		items := make([]kit.SelectItem, len(room.Sorts))
		for i, so := range room.Sorts {
			items[i] = kit.SelectOption(sortToken(so), sortLabel(so))
		}
		value := ui.NewSignal(sortToken(room.Sort))
		kit.Select(value, items, kit.SelectOpts{Small: true, A11yLabel: i18n.T("Order"), Width: 176}).Key("order")
		ui.Watch(value.Get, func(v, _ string) {
			if v != sortToken(room.Sort) {
				d.env.Nav.Replace(roomURL(id, sortFromToken(v)))
			}
		})
	}
	isSongs := room.Kind == services.SectionTracks
	var songs *ui.Memo[[]services.Song]
	if isSongs {
		songs = st.list.listSongs(pages)
		d.masthead(room.Title, nil, false, func() {
			d.playButtons(room.Title, songs)
			order()
		})
	} else {
		d.masthead(room.Title, nil, false, order)
	}
	d.itemList(&st.list, pane, pages, songs, ctx, listOpts{title: room.Title, songs: isSongs, placeholders: 12, near: 24, min: 160, menus: st.menus})
}

// sortToken maps Apple's default order ("") to a value a select can hold.
func sortToken(sort string) string {
	if sort == "" {
		return "_"
	}
	return sort
}

func sortFromToken(v string) string {
	if v == "_" {
		return ""
	}
	return v
}

// playButtons are Play and Shuffle for a list of songs: disabled when none is
// playable; Play plays them from the first, Shuffle from a random one, with the
// title as the queue's source.
func (d *discover) playButtons(title string, songs *ui.Memo[[]services.Song]) {
	kit.PlayButtons(kit.PlayButtonsOpts{
		Label: title, Shuffle: true,
		Disabled: func() bool {
			for _, sg := range songs.Get() {
				if sg.Playable {
					return false
				}
			}
			return true
		},
		OnPlay:    func() { d.env.Queue.PlaySongs(songs.Peek(), 0, services.PlayFrom{ID: title}) },
		OnShuffle: func() { d.env.Queue.ShuffleSongs(songs.Peek(), services.PlayFrom{ID: title}) },
	})
}

// listOpts are what a list of items needs of the page that shows it.
type listOpts struct {
	title string
	// songs: the items are songs, listed as a track table.
	songs bool
	// placeholders are the loading tiles a grid shows while more remain, and
	// near how close to the loaded end the list asks for the next page.
	placeholders, near int
	min                float32
	menus              *kit.ActionMenus
	// ranked numbers the songs as chart positions (the big rank numerals).
	ranked bool
}

// itemList is a room's or a chart's items: a track list with the row numbers,
// artwork, artist and album for songs, else the item grid; a placeholder row
// or tiles while more pages are to come, and the next page asked for as the
// list scrolls near its end. songs is the songs of the items (nil unless
// o.songs).
func (d *discover) itemList(st *listState, pane *kit.Pane, pages *ui.Memo[itemPages], songs *ui.Memo[[]services.Song], ctx kit.ItemsCtx, o listOpts) {
	onRange := func(_, end int) {
		p := pages.Peek()
		st.pager.ask(&p, end, o.near)
	}
	if !o.songs {
		count := func() int {
			p := pages.Get()
			if p.hasMore {
				return p.count + o.placeholders
			}
			return p.count
		}
		kit.ItemGrid(&st.grid, count, func(i int) *services.Item {
			p := pages.Get()
			return p.at(i)
		}, ctx, kit.ItemGridOpts{Label: o.title, Min: o.min, Pane: pane, OnRange: onRange})
		return
	}
	count := func() int {
		n := len(songs.Get())
		if pages.Get().hasMore {
			n++
		}
		return n
	}
	// The ranges are in rows of songs; the pages ask in items.
	songRange := func(_, end int) { onRange(0, end+pages.Peek().count-len(songs.Peek())) }
	opts := d.env.TrackOpts(o.menus, ctx.Restricted)
	opts.Label = o.title
	opts.Columns = kit.TrackColumns{Artwork: true, Artist: true, Album: true}
	if o.ranked {
		opts.Rank = &kit.TrackRank{}
	} else {
		opts.Columns.RowNumbers = true
	}
	opts.OnPlay = func(i int) { d.env.Queue.PlaySongs(songs.Peek(), i, services.PlayFrom{ID: o.title}) }
	opts.OnRange = songRange
	opts.Pane = pane
	kit.TrackList(&st.tracks, count, func(i int) *services.Song {
		list := songs.Get()
		if i < len(list) {
			return &list[i]
		}
		return nil
	}, opts)
}

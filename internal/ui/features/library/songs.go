package library

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// songList is the state of a paged list shown as a track table.
type songList struct {
	st    kit.TrackListState
	menus *kit.ActionMenus
	pager
}

// songsPage is the Songs page's state that lasts between visits.
type songsPage struct {
	railFrame
	list songList
}

// songsList is the songs of the query q gives in pages of 200 (key
// `["library", "songs", sort, desc, page, find?]`); rng is the pages the rows
// built live in.
func (l *library) songsList(q func() listQuery, rng func() [2]int) *listView[services.Song] {
	return usePaged(l, q, rng, func(q listQuery, n int) store.Key {
		key := store.Key{"library", "songs", q.sort, q.desc, n}
		if q.find != "" {
			key = append(key, q.find)
		}
		return key
	}, func(ctx context.Context, q listQuery, off, lim int) (listPage[services.Song], error) {
		p, err := l.lib.Songs(ctx, q.sort, q.desc, q.find, off, lim)
		return listPage[services.Song]{p.Items, p.Total}, err
	})
}

// songsRows is the rows the table shows and the query they are of. They are
// cur's, the URL's, as soon as cur's first page is in. While that page is out
// (each find that settled, a changed sort) the rows of the last query that had
// them stay, so the table never empties between two answers, and the loading
// rows show only if the page takes longer than kit.LoadingDelay, and then
// until it arrives: an answer that comes at once is never seen loading, and a
// slow one is not taken back by the next keystroke. A page's first read has no
// rows to keep and shows the loading rows at once.
type songsRows struct {
	// q is the query whose rows list holds.
	q    *ui.Memo[listQuery]
	list *listView[services.Song]
}

// songsReached is a query and whether its first page is in.
type songsReached struct {
	q  listQuery
	in bool
}

func (l *library) songsRows(cur *ui.Memo[listQuery]) songsRows {
	pages := l.songs.list.pages
	shown, hasShown := ui.NewSignal(listQuery{}), ui.NewSignal(false)
	// Until cur's first page is in, the pager still holds the scroll
	// position of the rows shown for an earlier query: cur is read from its
	// top, not from there.
	fresh := l.songsList(cur.Get, func() [2]int {
		rng := pages()
		if hasShown.Get() && cur.Get() != shown.Get() {
			return [2]int{}
		}
		return rng
	})
	kept := l.songsList(shown.Get, pages)
	ui.Watch(func() songsReached { return songsReached{cur.Get(), fresh.HasFirst()} }, func(v, _ songsReached) {
		if v.in {
			shown.Set(v.q)
			hasShown.Set(true)
		}
	})
	slow := kit.NewSlowLoad(fresh.Pending)
	keep := ui.NewMemo(func() bool {
		return fresh.Pending() && hasShown.Get() && !slow.Showing() && kept.HasFirst()
	})
	rows := songsRows{list: &listView[services.Song]{retry: fresh.retry}}
	rows.list.snap = ui.NewMemo(func() *listSnap[services.Song] {
		if keep.Get() {
			return kept.snap.Get()
		}
		return fresh.snap.Get()
	})
	rows.q = ui.NewMemo(func() listQuery {
		if keep.Get() {
			return shown.Get()
		}
		return cur.Get()
	})
	return rows
}

// songsHeadHeight is the table's header row and the space under it, which
// the rows start after (kit's trackHeaderHeight and the body's 4px).
const songsHeadHeight = 36

// songsPage is LibrarySongsPage. cur is what the URL asks for; the rows it
// shows are songsRows's, which are cur's once they have arrived.
func (l *library) songsPage(r *ui.Route) {
	cur := ui.NewMemo(func() listQuery { return songsSpec.parse(r) })
	// What the page remembers of its rows and its find lasts while it is on
	// screen: a page opened again starts from its own read, not from the last
	// visit's.
	find := l.newSongFind(r, cur)
	rows := l.songsRows(cur)
	root := ui.Column().Key("songs").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0))
	root.Children(func() { l.songsBody(cur, rows, find) })
}

// songsBody is the page: the header (title, count, sort and play controls)
// and the song table inside one scroll container. Everything that describes
// or plays the rows (the count, Play, the letter rail, the sort arrow) is
// of rows.q, the query whose rows list holds; the controls that change the
// page start from cur, the URL's, so a change made while the rows of an
// earlier query are still on screen does not undo another.
func (l *library) songsBody(cur *ui.Memo[listQuery], rows songsRows, find *songFind) {
	pg := &l.songs
	list, q := rows.list, rows.q
	counts := store.Query(l.env.Queries, store.KeyLibraryCounts, l.lib.Counts)

	// While the words find nothing the library is not empty: the gate must
	// not say so.
	filtering := func() bool { return q.Get().filtering() }
	total := func() int {
		if filtering() {
			return max(list.Total(), counts.Get().Data.Songs, 1)
		}
		return list.Total()
	}
	filteredNone := func() bool { return filtering() && !list.Pending() && list.Total() == 0 }
	subline := func() string {
		switch {
		case list.Total() == 0:
			return ""
		case filtering() && counts.Get().HasData:
			return i18n.T("{found} of {total, plural, one {# song} other {# songs}}",
				"found", i18n.FormatNumber(float64(list.Total())), "total", counts.Get().Data.Songs)
		}
		return i18n.SongCount(list.Total())
	}
	l.announceFound(q, list)
	railOn := func() bool { return !filtering() && railShown(q.Get().sort, q.Get().desc, list.Total()) }
	letters := l.songLetters(q, list)
	rail := func() {
		ui.Show(railOn, func() {
			l.letterRail(letters.Get, func(slot int) {
				// The body starts under the table's header row.
				top, _ := pg.gridAt()
				pg.Pos.ScrollTo(0, max(0, top+songsHeadHeight+float32(letters.Peek().jumps[slot])*kit.TrackRowHeight))
			})
		})
	}
	l.scrollRail(&pg.railFrame, func() string { return q.Get().key() }, rail, func(pane *kit.Pane) {
		l.pageHead(headOpts{title: i18n.T("Songs"), count: subline, actions: func() {
			l.songFinder(find)
			l.sortSelect(songsSpec, cur)
			// Name the controls for what they queue: the songs found.
			ui.DynamicOn(func() [2]string {
				if !filtering() {
					return [2]string{i18n.T("Play your songs"), ""}
				}
				n := list.Total()
				return [2]string{
					i18n.T("{found, plural, one {Play the # song found} other {Play the # songs found}}", "found", n),
					i18n.T("{found, plural, one {Shuffle the # song found} other {Shuffle the # songs found}}", "found", n),
				}
			}, func(labels [2]string) {
				kit.PlayButtons(kit.PlayButtonsOpts{
					PlayLabel: labels[0], ShuffleLabel: labels[1], Shuffle: true, Disabled: func() bool { return list.Total() == 0 },
					OnPlay:    func() { l.playSongsFrom(q.Peek(), 0, false) },
					OnShuffle: func() { l.playSongsFrom(q.Peek(), randomPlayable(list.Loaded()), true) },
				})
			})
		}})
		l.gate(gateOpts{
			total: total, pending: list.Pending, err: list.Err, retry: list.Retry, retrying: list.Retrying,
			kind: kindSongs, frame: kit.FrameBox,
			empty: i18n.T("Songs you add in Apple Music on any device appear here after the next sync."),
		}, func() {
			ui.Show(filteredNone, func() {
				kit.EmptyState(func() string { return i18n.T("No songs match “{query}”", "query", strings.TrimSpace(q.Get().find)) },
					i18n.T("Check the spelling, or try fewer words. Find looks at a song's title, artist and album."),
					kit.EmptyOpts{Frame: kit.FrameBox, Action: &kit.EmptyAction{
						Label: i18n.T("Clear search"),
						Run: func() {
							next := cur.Peek()
							next.find = ""
							l.env.Nav.Replace(songsSpec.location(next))
						},
					}})
			}, func() {
				sortKey := func(q listQuery) string {
					switch q.sort {
					case kit.SortTitle, kit.SortArtist, kit.SortAlbum:
						return q.sort
					}
					return ""
				}
				sortState := &kit.TrackSortState{Key: sortKey(q.Peek()), Desc: q.Peek().desc, OnSort: func(key string) {
					next := cur.Peek()
					if key == next.sort {
						next.desc = !next.desc
					} else {
						next.sort, next.desc = key, startsDesc(key)
					}
					l.env.Nav.Replace(songsSpec.location(next))
				}}
				ui.Watch(q.Get, func(q, _ listQuery) { sortState.Set(sortKey(q), q.desc) })
				ui.Show(railOn, func() { pg.gridAnchor(pane) })
				l.songTable(&pg.list, pane, list, songTableOpts{
					label:  i18n.T("Songs in your library"),
					sort:   sortState,
					onPlay: func(i int) { l.playSongsFrom(q.Peek(), i, false) },
				})
			})
		})
	})
}

// songFind is the Songs page's find field: its text, and the words that have
// rested, which reach the URL.
type songFind struct {
	typed *ui.Signal[string]
}

// newSongFind makes the find field's state over the URL's query. The words
// reach the URL's ?q= once they have rested (kit.TypingRest), so a burst of
// typing is one query, not one per keystroke; the write replaces the history
// entry (one entry whatever the keystrokes). When the URL is what changed
// (back, forward, a restore, a link, Clear search), the field rests on the
// URL's words, which are then not written back.
func (l *library) newSongFind(r *ui.Route, cur *ui.Memo[listQuery]) *songFind {
	typed := ui.NewSignal(cur.Peek().find)
	// The router keeps the pages behind the current one mounted, hidden: the
	// words that rest on one of those must not write the URL of the page in
	// front.
	inView := r.Page().InView(ui.InViewOptions{})
	ui.Watch(func() string { return cur.Get().find }, func(words, _ string) {
		if words != typed.Peek() {
			typed.Set(words)
		}
	})
	rest := kit.NewDebounce(typed.Get, nil)
	ui.Watch(rest.Text, func(words, _ string) {
		if next := cur.Peek(); words != next.find && inView.Get() {
			next.find = words
			l.env.Nav.Replace(songsSpec.location(next))
		}
	})
	return &songFind{typed: typed}
}

// songFinder is the find field of the header, "Find in your songs", in a
// search landmark. Escape in the field and its clear button empty it.
func (l *library) songFinder(find *songFind) {
	ui.Column().Key("find").Style(style.NoShrink(true)).Role(ui.RoleSearch).Label(i18n.T("Find songs in your library")).Children(func() {
		label := i18n.T("Find in your songs")
		kit.SearchField(find.typed, kit.SearchFieldOpts{Placeholder: label, A11yLabel: label, Width: 220})
	})
}

// announceFound reads out the find's result when it changes (a list's result
// is not otherwise announced).
func (l *library) announceFound(q *ui.Memo[listQuery], list *listView[services.Song]) {
	c := ui.Current()
	type found struct{ key, text string }
	ui.Watch(func() found {
		q := q.Get()
		text := ""
		if q.filtering() && !list.Pending() {
			if n := list.Total(); n > 0 {
				text = i18n.T("{matches, plural, one {# song matches} other {# songs match}}", "matches", n)
			} else {
				text = i18n.T("No song matches “{query}”", "query", strings.TrimSpace(q.find))
			}
		}
		return found{q.find + "\x00" + text, text}
	}, func(f, _ found) {
		if f.text != "" {
			c.Announce(f.text)
		}
	})
}

// playSongsFrom replaces the queue with the library in q's order (the songs
// found, while q finds), starting at index start; shuffle turns shuffle on
// first.
func (l *library) playSongsFrom(q listQuery, start int, shuffle bool) {
	l.env.Queue.Replace(i18n.T("Couldn't start playback"), func(ctx context.Context) error {
		if shuffle {
			l.play.SetShuffle(true)
		}
		return l.play.PlayLibrary(ctx, q.sort, q.desc, q.find, start)
	}, nil)
}

// songTableOpts are what a page's song table adds to the shared setup.
type songTableOpts struct {
	label  string
	sort   *kit.TrackSortState
	onPlay func(i int)
}

// songTable builds a paged list of songs as a kit.TrackList in pane; a list
// still reading its first page shows loading rows. The rows built decide
// the pages fetched.
func (l *library) songTable(g *songList, pane *kit.Pane, list *listView[services.Song], o songTableOpts) {
	count := func() int {
		if list.Pending() {
			return skeletonRows
		}
		return list.Total()
	}
	at := func(i int) *services.Song {
		if list.Pending() {
			return nil
		}
		return list.At(i)
	}
	l.restrictedList(func(restricted bool) {
		opts := l.env.TrackOpts(l.itemMenus(&g.menus, &g.st.Sel), restricted)
		opts.Label = o.label
		opts.Columns = kit.TrackColumns{RowNumbers: true, Artwork: true, Artist: true, Album: true}
		opts.OnPlay = o.onPlay
		opts.Sort = o.sort
		opts.OnRange = g.onRange()
		opts.Pane = pane
		kit.TrackList(&g.st, count, at, opts)
	})
}

// songLetters is the rail of songs ordered by title, artist or album.
func (l *library) songLetters(q *ui.Memo[listQuery], list *listView[services.Song]) *ui.Memo[railLetters] {
	name := func(sort string, s *services.Song) string {
		switch sort {
		case "artist":
			return s.Artist
		case "album":
			return s.Album
		}
		return s.Name
	}
	held := func(i int) string {
		if s := list.At(i); s != nil {
			return name(q.Get().sort, s)
		}
		return ""
	}
	return jumpsOf(l, list.Total, list.HasFirst, held, func() (store.Key, func(ctx context.Context, i int) (string, error)) {
		sort := q.Get().sort
		return store.Key{"library", "songs", "letters", sort, list.Total()}, func(ctx context.Context, i int) (string, error) {
			p, err := l.lib.Songs(ctx, sort, false, "", i, 1)
			if err != nil || len(p.Items) == 0 {
				return "", err
			}
			return name(sort, &p.Items[0]), nil
		}
	})
}

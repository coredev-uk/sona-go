package playlist

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The suggestions' geometry, in DIPs: rows of the track list's height and
// padding, so the B-side lines up under the songs above it.
const (
	suggestionRow   = kit.TrackRowHeight
	suggestionArt   = 32
	suggestionLoadN = 6
	suggestionPadX  = 8
	suggestionGap   = 16
	suggestionTimeW = 56
	// suggestionNumW and suggestionActW are the track list's number and
	// actions columns, left empty so the columns line up with it.
	suggestionNumW = 40
	suggestionActW = 32
)

// suggestState is the shelf's state, for as long as the page shows one
// playlist.
type suggestState struct {
	// open is the disclosure: the shelf starts closed and asks Apple for
	// nothing until it is opened. It is not remembered beyond the page.
	open *ui.Signal[bool]
	// ver is moved by every change of what follows: the songs hidden, seen
	// and the refresh.
	ver store.Version
	// hidden are the songs added from the shelf: they leave the list at
	// once, and come back only if their add fails.
	hidden map[string]bool
	// seen are the songs a Refresh replaced; a later set leaves them out.
	seen map[string]bool
	// refreshing is a Refresh waiting for Apple's answer; fresh are the songs
	// it put in seen, to take back if the fetch fails.
	refreshing bool
	fresh      []string
	// focus is the song whose play button takes the focus as its row is made
	// (the row after an added one); refresh is the Refresh button, which takes
	// it when the list is empty.
	focus   string
	refresh ui.Element
}

func newSuggestState() *suggestState {
	return &suggestState{open: ui.NewSignal(false)}
}

// suggestionsShelf is Suggested songs: the songs Apple suggests for a
// library playlist, listed under the playlist as its next side, each
// playing on click and leaving the list when its add button puts it in the
// playlist. The shelf starts closed and fetches only when opened; Refresh
// asks Apple for another set (every call to the suggestions endpoint draws
// a new one). The playlist's songs never come back as suggestions.
func (p *playlists) suggestionsShelf(pg *page) {
	st := pg.suggest
	id := pg.id
	title := i18n.T("Suggested Songs")
	var res *ui.Memo[store.Result[[]services.Song]]
	kit.Shelf(kit.ShelfOpts{Title: title, Actions: func() {
		ui.Show(st.open, func() {
			st.refresh = kit.Button(i18n.T("Refresh"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "refresh-cw", Muted: true}).Key("refresh")
			st.refresh.OnClick(func() {
				if !st.refreshing {
					p.refreshSuggestions(st, id, res.Peek())
				}
			})
		})
		kit.ShelfDisclosure(func() string {
			if st.open.Get() {
				return i18n.T("Hide suggestions")
			}
			return i18n.T("Show suggestions")
		}, st.open).OnClick(func() { st.open.Update(func(on bool) bool { return !on }) })
	}}, func() {
		ui.Show(st.open, func() {
			res = ui.NewMemoFunc(func() store.Result[[]services.Song] { return p.suggestions(id) }, nil)
			ui.WatchFunc(res.Get, func(r, _ store.Result[[]services.Song]) { p.finishRefresh(st, r) }, nil)
			type view struct {
				loading, hasData bool
				songs            []services.Song
			}
			v := ui.NewMemoFunc(func() view {
				st.ver.Track()
				r := res.Get()
				loading := (!r.HasData && r.Err == nil) || (st.refreshing && r.Fetching)
				var songs []services.Song
				if !loading {
					songs = p.visibleSuggestions(st, r.Data, pg.d.Get().Tracks)
				}
				return view{loading, r.HasData, songs}
			}, nil)
			ui.Dynamic(func() {
				cur := v.Get()
				playlist := pg.pl.Peek().Name
				switch {
				case cur.loading:
					ui.Column().Key("suggestions").Style(style.Width(style.Fill)).Role(ui.RoleList).Label(title).Children(func() {
						for i := range suggestionLoadN {
							p.suggestionSkeleton(i)
						}
					})
				case len(cur.songs) == 0:
					heading, text := i18n.T("No suggestions right now"), i18n.T("Refresh for another set.")
					if !cur.hasData {
						heading, text = i18n.T("Couldn't load suggestions"), i18n.T("Refresh to try again.")
					}
					emptyBlock(heading, text)
				default:
					ui.Column().Key("suggestions").Style(style.Width(style.Fill)).Role(ui.RoleList).Label(title).Children(func() {
						for i, s := range cur.songs {
							// The focus goes to the row after the added one, or the
							// one before it.
							next := ""
							switch {
							case i+1 < len(cur.songs):
								next = cur.songs[i+1].ID
							case i > 0:
								next = cur.songs[i-1].ID
							}
							p.suggestionRow(st, id, playlist, s, next)
						}
					})
				}
			})
		})
	})
}

// visibleSuggestions are the songs of the set that may show: not added from
// the shelf, not in an earlier set, not already in the playlist.
func (p *playlists) visibleSuggestions(st *suggestState, set, tracks []services.Song) []services.Song {
	if len(set) == 0 {
		return nil
	}
	have := make(map[string]bool, 2*len(tracks))
	for i := range tracks {
		have[tracks[i].ID] = true
		if tracks[i].CatalogID != "" {
			have[tracks[i].CatalogID] = true
		}
	}
	out := make([]services.Song, 0, len(set))
	for _, s := range set {
		if st.hidden[s.ID] || st.seen[s.ID] || have[s.ID] || (s.CatalogID != "" && have[s.CatalogID]) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// refreshSuggestions asks Apple for another set: the songs of this one are
// not shown again, and the list is skeleton rows until the answer.
func (p *playlists) refreshSuggestions(st *suggestState, id string, res store.Result[[]services.Song]) {
	if st.seen == nil {
		st.seen = map[string]bool{}
	}
	st.fresh = st.fresh[:0]
	for _, s := range res.Data {
		if !st.seen[s.ID] {
			st.seen[s.ID] = true
			st.fresh = append(st.fresh, s.ID)
		}
	}
	st.refreshing = true
	st.ver.Bump()
	p.env.Queries.Invalidate(keySuggestions(id))
}

// finishRefresh ends a Refresh once its fetch has settled: the new set is
// announced, or a failure toasts and the old set comes back.
func (p *playlists) finishRefresh(st *suggestState, res store.Result[[]services.Song]) {
	if !st.refreshing || res.Fetching {
		return
	}
	st.refreshing = false
	st.ver.Bump()
	if res.Err != nil {
		for _, id := range st.fresh {
			delete(st.seen, id)
		}
		kit.ToastFailure(i18n.T("Couldn't refresh the suggestions"), res.Err)
		return
	}
	ui.Current().Announce(i18n.T("Suggestions refreshed"))
}

// suggestionSkeleton is a loading row: flat bars at the real sizes.
func (p *playlists) suggestionSkeleton(i int) {
	ui.Row().Key("loading-"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Height(suggestionRow), style.Align(style.Center), style.Gap(suggestionGap), style.Padding(0, suggestionPadX, 0, suggestionPadX)).Role(ui.RoleNone).Children(func() {
		ui.Box().Style(style.Width(suggestionNumW), style.NoShrink(true)).Role(ui.RoleNone)
		kit.Bar(suggestionArt, suggestionArt)
		kit.Bar(0, 14).Style(style.Width(style.Percent(24)))
	})
}

// suggestionRow is one suggested song: the art plays it, the add button puts
// it in the playlist. Title, artist, length and the button sit in the
// columns of the track list.
func (p *playlists) suggestionRow(st *suggestState, id, playlist string, s services.Song, next string) {
	c := ui.Current()
	tk := theme.Current()
	row := ui.Row().Key(s.ID).Style(style.Width(style.Fill), style.Height(suggestionRow), style.Align(style.Center), style.Gap(suggestionGap), style.Padding(0, suggestionPadX, 0, suggestionPadX),
		style.Radius(tk.Radius["md"]), style.Hover(style.Background(theme.C("hover")))).Role(ui.RoleListItem)
	row.Children(func() {
		ui.Box().Key("num").Style(style.Width(suggestionNumW), style.NoShrink(true)).Role(ui.RoleNone)
		ui.Row().Key("song").Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.Align(style.Center), style.Gap(12)).Children(func() {
			play := ui.ButtonBase().Key("play").Style(style.NoShrink(true), style.Radius(tk.Radius["sm"])).Label(i18n.T("Play {songName}", "songName", s.Name))
			play.Children(func() {
				kit.Artwork(p.env.Art, s.Art.Small, suggestionArt, kit.ArtOpts{})
			})
			play.OnClick(func() { p.playSongs([]services.Song{s}, 0, services.PlayFrom{ID: id}, false) })
			if st.focus == s.ID {
				st.focus = ""
				play.AutoFocus()
			}
			ui.Text(s.Name).Style(theme.Type("ui"), style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
		ui.Row().Key("artist").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			ui.Text(s.Artist).Style(theme.Type("sub"), style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
		})
		ui.Row().Key("add-cell").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.Start)).Children(func() {
			add := kit.Button(i18n.T("Add"), kit.ButtonOpts{
				Variant: kit.Ghost, Size: kit.SizeSM, Icon: "plus", Muted: true,
				A11yLabel: i18n.T("Add {songName} to {playlistName}", "songName", s.Name, "playlistName", playlist),
			}).Key("add")
			add.OnClick(func() {
				// The row leaves the list: say so, and move the focus to the
				// next row's play button, or Refresh when none is left.
				if next != "" {
					st.focus = next
				}
				p.addSuggestion(st, id, playlist, s)
				c.Announce(i18n.T("Added {label} to “{name}”", "label", "“"+s.Name+"”", "name", playlist))
				if next == "" && st.refresh.Valid() {
					ui.Flush()
					st.refresh.Focus()
				}
			})
		})
		dur := ""
		if s.DurationMs > 0 {
			dur = i18n.FormatDuration(time.Duration(s.DurationMs) * time.Millisecond)
		}
		ui.Row().Key("dur").Style(style.Width(suggestionTimeW), style.NoShrink(true), style.Justify(style.End)).Children(func() {
			theme.Tabular(dur, tk.Type["sub"].Size).Style(theme.Type("sub"), style.TextColor(theme.C("ink-faint")), style.SingleLine(true))
		})

		ui.Box().Key("act").Style(style.Width(suggestionActW), style.NoShrink(true)).Role(ui.RoleNone)
	})
}

// addSuggestion puts a suggested song in the playlist: the row leaves the
// list at once, the add is queued with the playlist's other edits, and a
// failure puts the row back in its place with a toast.
func (p *playlists) addSuggestion(st *suggestState, id, playlist string, s services.Song) {
	if st.hidden == nil {
		st.hidden = map[string]bool{}
	}
	hidden := st.hidden
	hidden[s.ID] = true
	st.ver.Bump()
	items := []services.PlaylistItem{{Kind: "song", ID: s.ID, Source: s.Source}}
	p.edits.serial(id, func() (services.PlaylistDetail, error) {
		return p.api.Add(context.Background(), id, items)
	}, func(d services.PlaylistDetail, err error, _ bool) {
		p.env.Post(func() {
			if err != nil {
				delete(hidden, s.ID)
				st.ver.Bump()
				kit.ToastFailure(i18n.T("Couldn't add “{songName}” to “{playlistName}”", "songName", s.Name, "playlistName", playlist), err)
				// An earlier add that did succeed was never shown in the
				// list: SQLite has it.
				if !p.edits.editing(id) {
					p.env.Queries.Invalidate(keyDetail(id))
				}
				return
			}
			// Later edits are still on their way: their optimistic state
			// stays, and their answer holds this song too.
			if !p.edits.editing(id) {
				store.Set(p.env.Queries, keyDetail(id), d)
			}
		})
	})
}

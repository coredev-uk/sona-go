package kit

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of the track shelf (v0.2.0's TrackShelf), in DIPs.
const (
	trackMin  = 280
	trackGapX = 24
	trackRowH = 56
	trackArt  = 40
)

// TrackShelfState is the state of a TrackShelf: the width its columns follow.
type TrackShelfState struct {
	width WidthTracker
	// Sel is the selected rows: a click or Space selects, as a TrackList row
	// does (Shift+click and Ctrl+click too, Ctrl+Space toggles).
	Sel Selection
}

// TrackShelfOpts are the options of TrackShelf.
type TrackShelfOpts struct {
	// Title heads the shelf, names its list and labels the queue the songs
	// play as.
	Title string
	// First leaves out the 40 DIPs above: the first shelf of a page.
	First bool
	// More is the section's "See all" page, as a route path; "" for none.
	More string
	// Rows is the rows per column (default 4).
	Rows int
}

// TrackShelf is songs as a compact block of rows that fills the width in
// columns of Rows songs, reading down each column (v0.2.0's TrackShelf). A click
// or Space selects the row, as in a TrackList. Double
// click, Enter or the cover's play button plays from that song with the shelf's
// songs as the queue, labelled by the title. A song that cannot play (or is
// withheld from a restricted account) is dimmed and does nothing. The song
// playing (ctx.Current) shows the equaliser over its cover. items is a slice,
// or a function, signal or memo of one, which the shelf follows.
func TrackShelf[V ui.ListValue[services.Item]](st *TrackShelfState, items V, ctx ItemsCtx, o TrackShelfOpts) {
	get := listOf[services.Item](items)
	rows := o.Rows
	if rows <= 0 {
		rows = 4
	}
	so := ShelfOpts{Title: o.Title, First: o.First}
	if o.More != "" {
		so.More = func() { ctx.nav(o.More) }
	}
	Shelf(so, func() {
		grid := ui.Box().Style(style.GapX(trackGapX)).Role(ui.RoleList).Label(o.Title)
		width := st.width.Track(grid)
		cols := ui.NewMemo(func() int {
			if w := width(); w > 0 {
				c, _ := CoverColumns(w, trackMin)
				return c
			}
			return 1
		})
		// The songs the shelf plays, and those it shows: as many as its columns hold.
		songs := ui.NewMemoFunc(func() []*services.Song {
			list := get()
			out := make([]*services.Song, 0, len(list))
			for i := range list {
				if list[i].Song != nil {
					out = append(out, list[i].Song)
				}
			}
			return out
		}, nil)
		shown := ui.NewMemoFunc(func() []trackShelfSong {
			all := songs.Get()
			n := min(len(all), cols.Get()*rows)
			out := make([]trackShelfSong, n)
			for i := range n {
				out[i] = trackShelfSong{i, all[i]}
			}
			st.Sel.Hold = collectionsHold(ctx.Menus, nil)
			st.Sel.Rows(KeysOf(n, func(i int) string { return all[i].ID }), nil)
			return out
		}, nil)
		down := ui.NewMemo(func() int { return max(1, min(rows, len(shown.Get()))) })
		grid.Style(style.Columns(func() style.TrackList { return style.Repeat(cols.Get(), style.Fr(1)) }))
		grid.Children(func() {
			// The first frame measures; the next makes the rows.
			keptShow(func() bool { return width() > 0 }, func() {
				keptFor(shown, func(x trackShelfSong) string { return strconv.Itoa(x.i) + ":" + x.song.ID }, func(x trackShelfSong) {
					// Filled down each column, so Tab follows the eye.
					play := func() {
						all := songs.Peek()
						list := make([]services.Song, len(all))
						for j, s := range all {
							list[j] = *s
						}
						ctx.Players.PlaySongList(list, x.i, o.Title)
					}
					trackRow(&st.Sel, *x.song, x.i, play, ctx,
						func() int { return x.i/down.Get() + 1 }, func() int { return x.i%down.Get() + 1 })
				})
				if ctx.Menus != nil && !ctx.NoPopup {
					ctx.Menus.Popup()
				}
			})
		})
		st.Sel.OutsidePress(grid)
	})
}

// trackShelfSong is a song shown and its place among those.
type trackShelfSong struct {
	i    int
	song *services.Song
}

// trackRow is one song: a 40 DIP cover, the title with its explicit mark, the
// artist and the song's menu. play starts the queue from it; col and rowAt say
// its column and row of the grid, from 1.
func trackRow(sel *Selection, song services.Song, i int, play func(), ctx ItemsCtx, col, rowAt func() int) {
	c := ui.Current()
	tk := theme.Current()
	current := ui.NewMemo(func() bool { return SongIsCurrent(&song, ctx.current()) })
	withheld := ctx.Restricted && song.Explicit
	disabled := !song.Playable || withheld

	name := song.Name
	if song.IsUpload() {
		name = UploadedLabel(name)
	}
	row := ui.Row().Style(style.Height(trackRowH), style.MinWidth(0), style.Gap(12), style.Padding(0, 8, 0, 8), style.Radius(tk.Radius["md"]),
		style.ColumnStart(col), style.RowStart(rowAt)).Focusable().Role(ui.RoleListItem).Label(name)
	hot := HoverRow(row)
	key := song.ID
	row.Checked(func() bool { return sel.Selected(key) })
	plate := theme.C("ink").Alpha(0.12)
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if sel.Set().PeekHas(key) {
			p.Fill(r, plate, tk.Radius["md"])
		}
	})
	ui.Effect(func() {
		sel.Selected(key)
		row.Repaint()
	})
	if disabled {
		row.Style(style.Opacity(0.5))
	}
	if withheld {
		row.Tooltip(i18n.T("Explicit content is restricted on this account")) // also its description
	}
	// Only the row itself takes the keys: the cover's play button and the
	// artist link are not tab stops.
	row.OnClick(func() { sel.Click(i, ModsOf(c.Modifiers())) })
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && !disabled {
			play()
		}
	})
	row.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEnter && ev.Mods == 0 && row.Focused() {
			if !disabled {
				play()
			}
			return true
		}
		return false
	})
	sel.Keys(row, func() int { return i })

	var links []ui.Element
	row.Children(func() {
		ui.Box().Style(style.Width(trackArt), style.Height(trackArt), style.NoShrink(true)).Children(func() {
			itemsArtwork(ctx.Art, song.Art.Small, trackArt, ArtOpts{Edge: true})
			wash := ArtworkWash(false)
			keptShow(current, func() {
				ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(trackArt), style.Height(trackArt),
					style.Align(style.Center), style.Justify(style.Center), style.Radius(tk.Radius["sm"]), style.Background(wash)).
					IgnoreInput(true).Children(func() { EqualiserBars(ctx.playingFn(), ctx.Motion) })
			}, func() {
				if disabled {
					return
				}
				btn := ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(trackArt), style.Height(trackArt),
					style.Align(style.Center), style.Justify(style.Center), style.Radius(tk.Radius["sm"]), style.Background(wash),
					style.TextColor(theme.C("ink")), style.Cursor(style.CursorPointer)).
					Role(ui.RoleButton).Label(i18n.T("Play {name}", "name", name))
				// Hover or keyboard focus shows it, over the press duration:
				// the button stays in the tree at rest.
				Fade(btn, hot)
				btn.Children(func() { PlayGlyph(16, theme.GlyphOpts{Color: theme.C("ink"), Inherit: true}) })
				btn.OnClick(play)
			})
		})

		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ink := theme.C("ink")
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				theme.StyleText(ui.Text(song.Name), "label").
					Style(style.TextColor(ink), style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
						style.Dynamic(theme.Within(func() style.Attr {
							if current.Get() {
								return style.TextColor(theme.C("play-ink"))
							}
							return style.Attr{}
						})))
				if song.Explicit {
					ExplicitMark()
				}
				if song.IsUpload() {
					UploadedBadge()
				}
			})
			var open func(id string)
			if ctx.HasRoute == nil || ctx.HasRoute("/artist/x") {
				open = func(id string) {
					name := song.Artist
					for _, a := range ctx.Artists.OfSong(song) {
						if a.ID == id {
							name = a.Name
						}
					}
					ctx.opened(services.Item{Kind: services.ItemArtist, ID: id, Name: name})
					ctx.nav(itemsPage("/artist/", id))
				}
			}
			ArtistLinks(func() []services.Artist { return ctx.Artists.OfSong(song) }, song.Artist, theme.C("ink-muted"), ArtistLinksOpts{
				Open: open, Static: true, Hover: theme.C("ink"),
				// A link takes the pointer, so the row's menu is wired to it too.
				Wire: func(e ui.Element) { links = append(links, e) },
				// The shelf selects, so a modified click on the artist selects the row.
				Click: func(m ClickMods) bool {
					if m.Range || m.Toggle {
						sel.Click(i, m)
						return true
					}
					return false
				},
				Style: func(e ui.Element) {
					e.Style(theme.Type("sub"), style.SingleLine(true), style.TextAlign(style.Start))
				},
			})
		})

		if ctx.Menus != nil {
			ctx.Menus.Trigger(row, ActionTarget{Item: SongItem(song), Name: song.Name}, TriggerOpts{Visible: hot}, links...)
		}
	})
}

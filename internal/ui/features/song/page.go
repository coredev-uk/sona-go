package song

import (
	"cmp"
	"context"
	"strconv"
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

// The page's geometry from the reference (AppShell's main and SongPage), in
// DIPs. The breakpoints are those of the page's own width (the scroll
// container: the window less the sidebar), as the other pages' are.
const (
	wideFrom    = 860 // the cover, title and actions are a column beside the body from here
	avatar      = 40  // a credited person's picture
	coverNarrow = 136 // the cover in the band
	spineTop    = 32  // above the cover, from the top of the page
	spineGap    = 28  // the wash's padding after the cover
	splitGap    = 40  // between the wash and the body
	bodyMax     = 760 // the body's widest with up to three people to a row
	bodyWide    = 960 // the body's widest with four people to a row
	ledgerMax   = 760 // the facts' measure
	nameColumn  = 112 // a fact's name
	personMin   = 210 // the least width of a credited person
	colGap      = 24  // between people
	maxCols     = 4   // the most people to a row

	lyricsMeasure = 540 // max-w-[60ch]

	// The cover beside the body has one of three sizes by the page's width,
	// so the artwork is served at a few exact boxes, not at every width.
	coverWide   = 240 // under coverLargeFrom
	coverLarge  = 280 // from coverLargeFrom
	coverLarger = 320 // from coverLargerFrom

	coverLargeFrom  = 1300
	coverLargerFrom = 1600

	// sidebarGuess stands for the sidebar and its line before the page has
	// been measured, so the first frame is already at the right layout.
	sidebarGuess = 233
)

// pageState is the view state of the page being shown; another song is
// another page.
type pageState struct {
	kit.PageFrame
	id string
	// full shows the whole lyrics instead of Apple's excerpt.
	full *ui.Signal[bool]
	// failed is the full lyrics' last answer being an error: opening them
	// again asks again. Read in handlers.
	failed bool
	// retrying is Try again's ask in flight: the failure stays up, saying so.
	// Opening the lyrics again asks too, but shows them loading.
	retrying *ui.Signal[bool]

	// opens is where each credited name opened when it was last looked up
	// (an artist's page or the search for the name), kept while the song
	// shows so a name is asked about once. asking is the lookups in flight,
	// by name, and when each began; ver wakes whoever shows them. want is the
	// name clicked last: only its answer opens a page.
	opens  map[string]string
	asking map[string]time.Time
	want   string
	ver    store.Version

	videos, albums kit.CoverShelfState
	// shape is the composition at the page's width.
	shape *ui.Memo[shape]
	// win is the window the page is in; laid says the scroll container has
	// been made, so its size can be read.
	win  *ui.Context
	laid *ui.Signal[bool]
}

// songPage is SongPage: the header, the lyrics and credits, the music videos
// and more by the artist, in one scroll container.
func (s *song) songPage(r *ui.Route) {
	id := r.Param("id")
	pg := &pageState{id: id, full: ui.NewSignal(false), retrying: ui.NewSignal(false), win: ui.Current(), laid: ui.NewSignal(false)}
	s.page = pg
	pg.Pos = s.scrolls.At(s.env.Nav.Location(), ui.NewScrollState)
	scrollbar := theme.Current().Metric["scrollbar"]
	pg.shape = ui.NewMemo(func() shape { return shapeOf(pg.width(), scrollbar) })
	q := store.Query(s.env.Queries, keySongPage(id), func(ctx context.Context) (services.CatalogSong, error) {
		return s.catalog.SongPage(ctx, id)
	}, store.Options{Stale: store.Forever})

	pg.Scroll(func() string { return id }, func(*kit.Pane, func() float32) {
		ui.Dynamic(func() {
			res, sh := q.Get(), pg.shape.Get()
			switch {
			case res.HasData:
				s.content(res.Data, sh)
			case res.Err != nil:
				s.failed(id, res)
			default:
				s.skeleton(sh)
			}
		})
	})
	pg.win.Post(func() { pg.laid.Set(true) })
	if s.menus != nil {
		s.menus.Popup()
	}
}

// failed is DetailError: the song could not be loaded.
func (s *song) failed(id string, q store.Result[services.CatalogSong]) {
	back := kit.BackAction(i18n.T("Go to Songs"), "/library/songs", s.env.Routed("/library/songs"), func(path string) { s.env.Nav.Push(path) })
	kit.DetailQueryError(kit.NounSong, s.env.Queries, func() store.Result[services.CatalogSong] { return q }, back, s.signIn(), keySongPage(id))
}

// content is a loaded song page.
func (s *song) content(page services.CatalogSong, sh shape) {
	pg := s.page
	sg := page.Song

	wash := kit.BackdropOpts{Src: page.Header.Backdrop, Tone: kit.ToneGround}
	if len(page.Header.Colors) > 0 {
		wash.Color = page.Header.Colors[0]
	}
	s.frame(sh, wash, func(size float32) {
		kit.Artwork(s.env.Art, sg.Art.Large, size, kit.ArtOpts{Edge: true})
	}, func(head ui.Element) { s.lead(head, page, sh) }, func() { s.body(page, sh) })

	ictx := s.env.ItemsCtx(s.menus)
	if len(page.Videos) > 0 && s.env.Routed("/music-video/x") {
		items := make([]services.Item, len(page.Videos))
		for i, v := range page.Videos {
			items[i] = services.Item{
				Kind: services.ItemMusicVideo, ID: cmp.Or(v.CatalogID, v.ID), Name: v.Name,
				Subtitle: i18n.YearOf(v.ReleaseDate), Art: v.Art, Explicit: v.Explicit, MusicVideo: &v,
			}
		}
		kit.ItemShelf(&pg.videos, i18n.T("Music Videos"), items, ictx, kit.ItemShelfOpts{})
	}
	if len(page.MoreByArtist) > 0 && s.env.Routed("/album/x") {
		items := make([]services.Item, len(page.MoreByArtist))
		for i, a := range page.MoreByArtist {
			items[i] = services.Item{
				Kind: services.ItemAlbum, ID: a.ID, Name: a.Name, Subtitle: i18n.YearOf(a.ReleaseDate), Art: a.Art, Album: &a,
			}
		}
		o := kit.ItemShelfOpts{}
		if more := "/artist/" + sg.ArtistID + "/view/full-albums"; sg.ArtistID != "" && s.env.Routed(more) {
			o.More = more
		}
		artist := sg.Artist
		kit.ItemShelf(&pg.albums, i18n.T("More by {artistName}", "artistName", artist), items, ictx, o)
	}
}

// shape is the composition the page has at its width.
type shape struct {
	// wide puts the cover, title and actions in a column of their own beside
	// the facts, credits and lyrics; otherwise they head the page as a band.
	wide   bool
	gutter float32
	// cover is the cover's size beside the body (wide only).
	cover float32
	// cols is the people to a row of a credit group; bodyMax is the body
	// column's widest.
	cols    int
	bodyMax float32
}

// width is the page's width: the scroll container's as last laid out, and
// before the first layout the window's less the sidebar. Followed.
func (pg *pageState) width() float32 {
	if pg.laid.Get() {
		if w := pg.Width(); w > 0 {
			return w
		}
	}
	return pg.win.Size().Get().Width - sidebarGuess
}

// shapeOf is the composition at a page width, the scroll bar's room being
// scrollbar.
func shapeOf(width, scrollbar float32) shape {
	sh := shape{wide: width >= wideFrom, gutter: kit.PageGutter(width), cover: coverWide}
	room := width - 2*sh.gutter - scrollbar
	if sh.wide {
		sh.cover = coverSize(width)
		room = width - (sh.gutter + sh.cover + spineGap) - splitGap - sh.gutter - scrollbar
	}
	sh.cols, sh.bodyMax = bodyFor(room)
	return sh
}

// coverSize is the cover beside the body at a page width: one of three sizes,
// so the picture is asked for at a few exact boxes whatever the width.
func coverSize(width float32) float32 {
	switch {
	case width >= coverLargerFrom:
		return coverLarger
	case width >= coverLargeFrom:
		return coverLarge
	}
	return coverWide
}

// bodyFor is the people to a row of the credits and the body column's widest
// where the column has room: up to three to a row in the reading width of
// bodyMax, and four in bodyWide once they fit at their least width.
func bodyFor(room float32) (cols int, widest float32) {
	if room >= maxCols*personMin+(maxCols-1)*colGap {
		return maxCols, bodyWide
	}
	room = min(room, bodyMax)
	return max(1, int((room+colGap)/(personMin+colGap))), bodyMax
}

// frame is the page's top: from wideFrom the cover, title and actions are
// a spine of the cover's wash that bleeds off the top and left of the
// column, with the body beside it; narrower they are a full-width band over
// the same wash with the body under it. The loading skeleton is built by it
// too, so nothing moves when the song arrives.
func (s *song) frame(sh shape, wash kit.BackdropOpts, cover func(size float32), lead func(head ui.Element), body func()) {
	if sh.wide {
		ui.Row().Key("liner").Style(style.Width(style.Fill), style.Align(style.Start)).Children(func() {
			kit.Backdrop(s.env.Art, wash, func() {
				head := ui.Column().Style(style.Width(style.Fill), style.Padding(spineTop, spineGap, 28, sh.gutter))
				head.Children(func() {
					cover(sh.cover)
					ui.Column().Key("lead").Style(style.Width(style.Fill), style.Margin(20, 0, 0, 0)).Children(func() { lead(head) })
				})
			}).Style(style.Width(sh.gutter+sh.cover+spineGap), style.Shrink(0), style.Margin(-kit.PagePadTop, 0, 0, -sh.gutter))
			ui.Column().Key("body").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MaxWidth(sh.bodyMax), style.Margin(1, 0, 0, splitGap)).Children(body)
		})
		return
	}
	kit.Backdrop(s.env.Art, wash, func() {
		head := ui.Column().Style(style.Width(style.Fill), style.Padding(spineTop, sh.gutter, 28, sh.gutter))
		head.Children(func() {
			ui.Row().Key("row").Style(style.Width(style.Fill), style.Align(style.End), style.Gap(24)).Children(func() {
				cover(coverNarrow)
				ui.Column().Key("lead").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { lead(head) })
			})
		})
	}).Style(style.AlignSelf(style.Stretch), style.Shrink(0), style.Margin(-kit.PagePadTop, -sh.gutter, 28, -sh.gutter))
	ui.Column().Key("body").Style(style.Width(style.Fill)).Children(body)
}

// lead is the title, the artists, the album, the badges and the actions of
// the song.
func (s *song) lead(head ui.Element, page services.CatalogSong, sh shape) {
	sg := page.Song
	tk := theme.Current().Type
	d := tk["display"]
	lines := 2
	if sh.wide {
		lines = 3
	}
	ui.Text(sg.Name).Style(style.FontSize(d.Size), style.FixedLineHeight(d.LineHeight), style.FontWeight(style.Weight(int(d.Weight))), style.LetterSpacing(d.Tracking), style.TextColor(theme.C("ink")), style.MaxLines(lines)).Role(ui.RoleHeading).Level(1)
	ui.Column().Key("byline").Style(style.Width(style.Fill), style.Margin(8, 0, 0, 0), style.TextColor(theme.C("ink")), style.FontSize(tk["heading"].Size), style.FontWeight(500)).Children(func() { s.byline(page) })
	if sg.Explicit || len(kit.TraitLabels(sg.Traits)) > 0 {
		ui.Row().Key("badges").Style(style.Margin(12, 0, 0, 0)).Children(func() {
			kit.Badges(kit.BadgesOpts{Explicit: sg.Explicit, Traits: sg.Traits})
		})
	}
	ui.Row().Key("actions").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center), style.Margin(20, 0, 0, 0)).Children(func() {
		keepfocus.Mark(kit.PlayButtons(kit.PlayButtonsOpts{
			Label: sg.Name, Disabled: !sg.Playable,
			OnPlay: func() { s.env.Queue.PlaySongs([]services.Song{sg}, 0, services.PlayFrom{ID: sg.ID}) },
		}), "song.play")
		s.env.ItemStates.LibraryButton(kit.StateSongs, kit.StateOfSong(sg), sg.Name, "")
		s.env.ItemStates.RatingButtons(kit.StateSongs, kit.StateOfSong(sg), sg.Name)
		if s.menus != nil {
			s.menus.Trigger(head, kit.ActionTarget{Item: kit.SongItem(sg), Name: sg.Name}, kit.TriggerOpts{Header: true})
		}
	})
}

// byline is the artist (a link, or a chooser of every credited artist; the
// credit as plain text when Apple names none), and under it the album, linking
// to it with this song marked.
func (s *song) byline(page services.CatalogSong) {
	kit.ArtistLinks(page.Artists, page.Song.Artist, style.Color{}, kit.ArtistLinksOpts{Open: s.env.ArtistOpener()}).
		Style(style.AlignSelf(style.Start))
	al := page.Album
	if al == nil {
		return
	}
	sub := theme.Current().Type["secondary"]
	muted := theme.C("ink-muted")
	if path := "/album/" + al.ID; s.env.Routed(path) {
		ui.Link(al.Name, path+"?song="+page.Song.ID).Key("album").Style(style.TextColor(muted), style.FontSize(sub.Size), style.FontWeight(400), style.AlignSelf(style.Start), style.Margin(2, 0, 0, 0))
	} else {
		ui.Text(al.Name).Key("album").Style(style.TextColor(muted), style.FontSize(sub.Size), style.FontWeight(400), style.Margin(2, 0, 0, 0))
	}
}

// body is the facts, the credits and the lyrics, in that order: what the
// song is, who made it, what it says.
func (s *song) body(page services.CatalogSong, sh shape) {
	first := !s.ledger(page)
	hasLyrics, hasCredits := page.LyricsExcerpt != "", len(page.Credits) > 0
	if hasCredits {
		s.creditsShelf(page, sh.cols, first)
		first = false
	}
	if hasLyrics {
		s.lyricsShelf(page, first)
	}
	if !hasLyrics && !hasCredits {
		sub := theme.Current().Type["secondary"]
		ui.Text(i18n.T("Apple Music has no credits or lyrics for this song.")).
			Style(style.FontSize(sub.Size), style.FixedLineHeight(sub.LineHeight), style.TextColor(theme.C("ink-muted")), style.Margin(32, 0, 0, 0))
	}
}

// skeleton is the page loading: the real frame with flat bars where the
// text will be, a labelled "Loading" status for assistive technology.
func (s *song) skeleton(sh shape) {
	hover := theme.C("hover")
	bar := func(w, h float32) ui.Element {
		return ui.Box().Style(style.Width(w), style.Height(h), style.Radius(6), style.Background(hover), style.NoShrink(true))
	}
	ui.Column().Key("loading").Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		s.frame(sh, kit.BackdropOpts{}, func(size float32) {
			ui.Box().Style(style.Width(size), style.Height(size), style.Radius(4), style.Background(hover), style.NoShrink(true))
		}, func(ui.Element) {
			ui.Box().Style(style.Height(36), style.Width(style.Percent(60)), style.Radius(6), style.Background(hover))
			ui.Box().Style(style.Height(16), style.Width(style.Percent(45)), style.Radius(6), style.Background(hover), style.Margin(14, 0, 0, 0))
			ui.Box().Style(style.Height(13), style.Width(style.Percent(35)), style.Radius(6), style.Background(hover), style.Margin(8, 0, 0, 0))
			ui.Row().Key("actions").Style(style.Gap(8), style.Margin(20, 0, 0, 0)).Children(func() {
				ui.Box().Style(style.Width(40), style.Height(40), style.Radius(20), style.Background(hover))
				ui.Box().Style(style.Width(72), style.Height(32), style.Radius(6), style.Background(hover))
			})
		}, func() {
			bar(72, 16).Style(style.Margin(6, 0, 6, 0))
			ui.Box().Key("ledger-rule").Style(style.Width(style.Fill), style.Height(1), style.Background(theme.C("line")), style.Margin(0, 0, 12, 0))
			for i := range 5 {
				ui.Row().Key(i).Style(style.Width(style.Fill), style.Height(18), style.Align(style.Center), style.Gap(16), style.Margin(0, 0, 6, 0)).Children(func() {
					bar(nameColumn, 14)
					ui.Box().Style(style.Height(14), style.Width(style.Percent(float32(25+(i*19)%35))), style.Radius(6), style.Background(hover))
				})
			}
			bar(64, 16).Style(style.Margin(40, 0, 18, 0))
			ui.Box().Key("rule").Style(style.Width(style.Fill), style.Height(1), style.Background(theme.C("line")))
			bar(88, 14).Style(style.Margin(12, 0, 12, 0))
			for from := 0; from < 2*sh.cols; from += sh.cols {
				ui.Row().Key("people"+strconv.Itoa(from)).Style(style.Width(style.Fill), style.Gap(colGap), style.Margin(0, 0, 14, 0)).Children(func() {
					for range sh.cols {
						ui.Row().Style(style.Grow(1), style.Basis(0), style.Gap(12)).Children(func() {
							ui.Box().Style(style.Width(avatar), style.Height(avatar), style.Radius(avatar/2), style.Background(hover), style.NoShrink(true))
							ui.Column().Style(style.Gap(6), style.Margin(6, 0, 0, 0)).Children(func() {
								bar(110, 14)
								bar(80, 12)
							})
						})
					}
				})
			}
		})
	})
}

// lyricsState is what the page reads of the full lyrics' answer.
type lyricsState struct{ failed, fetching bool }

// lyricsShelf is LyricsBlock: the excerpt Apple sends, and the whole lyrics
// on request.
func (s *song) lyricsShelf(page services.CatalogSong, first bool) {
	pg := s.page
	id := cmp.Or(page.Song.CatalogID, page.Song.ID)
	// The full lyrics are asked for while they are open. The query keeps a
	// failure until Try again (NoRetry).
	full := ui.NewMemoFunc(func() store.Result[services.Lyrics] {
		if !pg.full.Get() {
			return store.Result[services.Lyrics]{}
		}
		return store.UseLyrics(s.env.Queries, s.lyrics, id)
	}, nil)
	ui.Watch(func() lyricsState {
		f := full.Get()
		return lyricsState{failed: f.Err != nil && !f.HasData, fetching: f.Fetching}
	}, func(v, _ lyricsState) {
		if pg.full.Peek() {
			pg.failed = v.failed
		}
		if !v.fetching {
			pg.retrying.Set(false)
		}
	})
	// Try again's ask is in flight while the answer is being fetched.
	retrying := func() bool { return pg.retrying.Get() && full.Get().Fetching }
	toggle := func() string {
		if pg.full.Get() {
			return i18n.T("Show less")
		}
		return i18n.T("View full lyrics")
	}
	kit.Shelf(kit.ShelfOpts{Title: i18n.T("Lyrics"), First: first, Actions: func() {
		kit.ShelfToggle(toggle, pg.full).OnClick(func() {
			on := !pg.full.Peek()
			pg.full.Set(on)
			if on && pg.failed {
				pg.failed = false
				s.env.Queries.Invalidate(store.KeyLyrics(id))
			}
		})
	}}, func() {
		tk := theme.Current().Type["heading"]
		sub := theme.Current().Type["secondary"]
		ui.Column().Key("lines").Style(style.MaxWidth(lyricsMeasure)).Children(func() {
			// The lines are the excerpt, or the whole lyrics once they have
			// come.
			ui.Dynamic(func() {
				f, open := full.Get(), pg.full.Get()
				lines := strings.Split(page.LyricsExcerpt, "\n")
				if open && f.HasData && len(f.Data.Lines) > 0 {
					lines = lines[:0]
					for _, l := range f.Data.Lines {
						lines = append(lines, l.Text)
					}
				}
				for i, l := range lines {
					if l == "" {
						ui.Box().Key(i).Style(style.Height(16)) // a blank line is a verse break
						continue
					}
					ui.Text(l).Key(i).Style(style.FontSize(tk.Size), style.FixedLineHeight(28), style.FontWeight(500), style.TextColor(theme.C("ink")))
				}
				if !open {
					ui.Text("…").Key("more").Style(style.FontSize(tk.Size), style.FixedLineHeight(28), style.FontWeight(500), style.TextColor(theme.C("ink-faint")))
				}
			})
		})
		ui.Show(func() bool {
			f := full.Get()
			return pg.full.Get() && f.Err != nil && !f.HasData && (!f.Fetching || pg.retrying.Get())
		}, func() {
			kit.ErrorBlock(i18n.T("Couldn't load the lyrics"), func() error { return full.Get().Err }, kit.ErrorBlockOpts{
				OnRetry: func() {
					pg.retrying.Set(true)
					s.env.Queries.Invalidate(store.KeyLyrics(id))
				},
				Retrying: retrying,
			}).Style(style.Margin(12, 0, 0, 0))
		})
		// A status, announced once as it appears: the focus stays on the
		// toggle that asked.
		ui.Show(func() bool {
			f := full.Get()
			return pg.full.Get() && !f.HasData && (f.Err == nil || f.Fetching && !pg.retrying.Get())
		}, func() {
			msg := i18n.T("Loading the lyrics…")
			ui.Text(msg).Style(style.FontSize(sub.Size), style.FixedLineHeight(sub.LineHeight), style.TextColor(theme.C("ink-muted")), style.Margin(8, 0, 0, 0)).Role(ui.RoleStatus)
			kit.AnnounceMounted(msg)
		})
		writers := func() string { return strings.Join(full.Get().Data.Songwriters, ", ") }
		ui.Show(func() bool { return pg.full.Get() && full.Get().HasData && writers() != "" }, func() {
			ui.Text(func() string { return i18n.T("Written by {songwriters}", "songwriters", writers()) }).
				Style(style.FontSize(sub.Size), style.FixedLineHeight(sub.LineHeight), style.TextColor(theme.C("ink-muted")), style.Margin(16, 0, 0, 0))
		})
	})
}

// creditsShelf is Credits: one labelled section per credit group under a
// rule, each person with a picture or initials, their name and roles, cols
// people to a row. A name opens the person's artist page (credits.go).
func (s *song) creditsShelf(page services.CatalogSong, cols int, first bool) {
	tk := theme.Current().Type
	groups := page.Credits
	kit.Shelf(kit.ShelfOpts{Title: i18n.T("Credits"), First: first}, func() {
		// The roles (and a name that opens nothing) are one selection: drag
		// across people, double-click a role. A name that is a link is not
		// part of it (a link keeps its own click), and the group titles and
		// the pictures' initials are headings or decoration
		// (docs/design.md, "Selectable text"): Unselectable.
		ui.Column().Key("groups").Style(style.Width(style.Fill), style.Gap(20)).Selectable().Children(func() {
			for gi, g := range groups {
				title := creditTitle(g)
				ui.Column().Key(gi).Style(style.Width(style.Fill)).Role(ui.RoleGroup).Label(title).Children(func() {
					ui.Box().Key("rule").Style(style.Width(style.Fill), style.Height(1), style.Background(theme.C("line")))
					ui.Text(title).Style(style.FontSize(tk["secondary"].Size), style.FixedLineHeight(tk["secondary"].LineHeight), style.FontWeight(600), style.TextColor(theme.C("ink-muted")), style.Margin(12, 0, 12, 0)).Role(ui.RoleHeading).Level(3).Unselectable()
					ui.Column().Key("people").Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
						for from := 0; from < len(g.Credits); from += cols {
							ui.Row().Key(from).Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(colGap)).Children(func() {
								for i := from; i < from+cols; i++ {
									if i >= len(g.Credits) {
										ui.Box().Key(i).Style(style.Grow(1), style.Basis(0))
										continue
									}
									s.person(page, g.Credits[i])
								}
							})
						}
					})
				})
			}
		})
	})
}

// person is one credit: the avatar, the name (a link) and the roles joined by
// ", ".
func (s *song) person(page services.CatalogSong, p services.Credit) {
	tk := theme.Current().Type
	ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12), style.Align(style.Start)).Children(func() {
		kit.PersonAvatar(s.env.Art, p.Name, p.Art.Small, avatar).Style(style.Shrink(0)).Unselectable()
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(avatar), style.Justify(style.Center)).Children(func() {
			s.creditName(page, p)
			ui.Text(strings.Join(p.Roles, ", ")).Style(style.FontSize(tk["secondary"].Size), style.FixedLineHeight(tk["secondary"].LineHeight), style.TextColor(theme.C("ink-muted")))
		})
	})
}

// ledger is the song's facts, one per row: a muted name and its value. A
// fact Apple does not give has no row (the DTO has no label or ℗ line); it
// reports whether there is a ledger at all.
func (s *song) ledger(page services.CatalogSong) bool {
	sg := page.Song
	type fact struct {
		name, value string
		copy        *kit.CopyOpts // an identifier also has a Copy button
	}
	var rows []fact
	add := func(name, value string) {
		if value != "" {
			rows = append(rows, fact{name: name, value: value})
		}
	}
	if sg.ReleaseDate != "" {
		add(i18n.T("Released"), i18n.FormatISODate(sg.ReleaseDate, i18n.DateLong))
	}
	if sg.DurationMs > 0 {
		add(i18n.T("Duration"), i18n.FormatDuration(time.Duration(sg.DurationMs)*time.Millisecond))
	}
	add(i18n.T("Genre"), sg.Genre)
	if sg.TrackNumber > 0 {
		add(i18n.T("Track"), strconv.Itoa(sg.TrackNumber))
	}
	if sg.DiscNumber > 1 {
		add(i18n.T("Disc"), strconv.Itoa(sg.DiscNumber))
	}
	add(i18n.T("Written by"), page.Composer)
	if page.ISRC != "" {
		add(i18n.T("ISRC"), page.ISRC)
		rows[len(rows)-1].copy = &kit.CopyOpts{Label: i18n.T("Copy ISRC"), Done: i18n.T("ISRC copied")}
	}
	if len(rows) == 0 {
		return false
	}
	tk := theme.Current().Type["secondary"]
	kit.Shelf(kit.ShelfOpts{Title: i18n.T("Details"), First: true}, func() {
		ui.Box().Key("rule").Style(style.Width(style.Fill), style.Height(1), style.Background(theme.C("line")), style.Margin(0, 0, 12, 0))
		// The values are one selection (a double click takes a word, a triple
		// click the line, a drag runs across rows); the names are muted type
		// and stay out of it. The ISRC, which people paste into forms, also
		// has a Copy button for the keyboard.
		ui.Column().Key("facts").Style(style.Width(style.Fill), style.MaxWidth(ledgerMax), style.Gap(6)).Selectable().Children(func() {
			for i, r := range rows {
				ui.Row().Key(i).Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(16)).Children(func() {
					ui.Text(r.name).Key("name").Style(style.FontSize(tk.Size), style.FixedLineHeight(tk.LineHeight), style.TextColor(theme.C("ink-muted")), style.Width(nameColumn), style.NoShrink(true)).Unselectable()
					value := ui.Text(r.value).Key("value").Style(style.FontSize(tk.Size), style.FixedLineHeight(tk.LineHeight), style.TextColor(theme.C("ink")), style.MinWidth(0))
					if r.copy == nil {
						value.Style(style.Grow(1), style.Basis(0))
						return
					}
					kit.CopyButton(s.env.Copy, r.value, *r.copy).Style(style.Margin(-2, 0, -2, -8))
				})
			}
		})
	})
	return true
}

// signIn opens the account dialog from the "not signed in" error; nil (no
// button) without the shell's surfaces.
func (s *song) signIn() func() {
	if s.env.Surfaces == nil {
		return nil
	}
	return s.env.Surfaces.OpenAccount
}

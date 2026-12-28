package discover

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// topSongs is how many top songs the overview lists before "See all".
const topSongs = 10

// chartsPage is the state of the Charts overview.
type chartsPage struct {
	pg     pageView
	menus  *kit.ActionMenus
	skel   kit.WidthTracker
	shelf  map[string]*kit.CoverShelfState
	tracks kit.TrackListState
	// last is the top songs listed last, kept on screen while another genre's
	// load.
	last []services.Item
}

// chartPage is the state of one chart in full.
type chartPage struct {
	pg    pageView
	menus *kit.ActionMenus
	list  listState
	skel  kit.WidthTracker
}

// genreChoice is the Genre select: a chart genre, "All genres" for the
// catch-all (Go names it in English, Apple's genre names come localised). It
// is shown only with two genres at least; change is told the new genre ID.
// value follows the URL's genre.
func (d *discover) genreChoice(genres []services.Genre, value func() string, change func(genre string)) {
	if len(genres) < 2 {
		return
	}
	items := make([]kit.SelectItem, len(genres))
	for i, g := range genres {
		name := g.Name
		if g.ID == "" {
			name = i18n.T("All genres")
		}
		items[i] = kit.SelectOption(sortToken(g.ID), name)
	}
	v := ui.NewSignal("")
	ui.Watch(func() string { return sortToken(value()) }, func(token, _ string) { v.Set(token) })
	kit.Select(v, items, kit.SelectOpts{Small: true, A11yLabel: i18n.T("Genre"), Width: 192}).Key("genre")
	ui.Watch(v.Get, func(token, _ string) {
		if token != sortToken(value()) {
			change(sortFromToken(token))
		}
	})
}

// chartsPage is Charts: Apple Music's most played plus city and country
// charts. The genre (the URL's ?genre=) filters the top songs only: the page's
// query and body are the overall charts', so the shelves stay mounted and keep
// their place when it changes.
func (d *discover) chartsPage(r *ui.Route) {
	st := &d.charts
	genre := func() string { return chartsSearch(r) }
	q := resultOf(func() store.Result[services.ChartsPage] { return d.chartsFor("") })
	st.pg.body(func() string { return "charts" }, func(_ *kit.Pane) {
		ui.DynamicOn(stateOf(q).Get, func(k loadState) {
			switch k {
			case stateLoaded:
				d.masthead(i18n.T("Charts"), func() string {
					p := q.Get().Data
					return freshness(p.FetchedAt, p.Stale, d.now())
				}, false, nil)
				remakeOn(func() services.ChartsPage { return q.Get().Data }, func(page services.ChartsPage) {
					d.chartList(page, genre)
				})
			case stateFailed:
				d.masthead(i18n.T("Charts"), nil, false, nil)
				kit.QueryError(d.env.Queries, i18n.T("Couldn't load the charts"), q.Get, keyCharts(""))
			default:
				d.masthead(i18n.T("Charts"), nil, true, nil)
				d.chartsSkeleton(&st.skel)
			}
		})
	})
}

// chartList is the overview's charts, in Apple's order: the top songs ranked
// (for genre), the others as shelves with "See all" to the chart in full.
func (d *discover) chartList(page services.ChartsPage, genre func() string) {
	st := &d.charts
	ctx := d.env.ItemsCtx(st.menus)
	ctx.NoPopup = true // the page draws the menus' popup once, after the charts
	for i, ch := range page.Charts {
		if ch.Key == services.ChartSongs {
			d.topSongs(ch, page.Genres, genre, ctx)
			continue
		}
		id := ch.Key + ":" + ch.ChartID
		sh := kit.Entry(&st.shelf, id)
		minTile := float32(160)
		if ch.Key == services.ChartMusicVideos {
			minTile = 240
		}
		kit.ItemShelf(sh, chartTitle(ch), ch.Items, ctx, kit.ItemShelfOpts{First: i == 0, More: chartURL(ch.Key, "", ch.ChartID), Min: minTile})
	}
	st.menus.Popup()
}

// topView is what the top songs show: the items of the genre, an error, or
// the loading rows.
type topView struct {
	items   []services.Item
	failed  bool
	loading bool
}

// topSongs is the top songs, ranked, with Play for the whole chart's first
// page, and the Genre select that filters them. all is the overall chart the
// overview fetched; another genre has its own query, and the rows of the
// last list stay (or row placeholders, with none yet) while it loads.
func (d *discover) topSongs(all services.Chart, genres []services.Genre, genre func() string, ctx kit.ItemsCtx) {
	st := &d.charts
	title := chartTitle(all)
	view := ui.NewMemoFunc(func() topView {
		items := all.Items
		var v topView
		if g := genre(); g != "" {
			switch q := d.topSongsFor(g); {
			case q.HasData:
				items = q.Data.Items
			case q.Err != nil:
				v.failed = true
			default:
				items = st.last
				v.loading = len(items) == 0
			}
		}
		if !v.failed && !v.loading {
			st.last = items
		}
		v.items = items
		return v
	}, nil)
	songs := ui.NewMemoFunc(func() []services.Song {
		var out []services.Song
		for _, it := range view.Get().items {
			if it.Song != nil {
				out = append(out, *it.Song)
			}
		}
		return out
	}, nil)
	more := func() string { return chartURL(all.Key, genre(), all.ChartID) }
	ui.Column().Key("top-songs").Style(s.Width(s.Fill), s.Margin(8, 0, 40, 0)).Role(ui.RoleGroup).Label(title).Children(func() {
		ui.Row().Key("heading").Style(s.Width(s.Fill), s.MinHeight(32), s.Margin(0, 0, 12, 0), s.Wrap(true), s.Gap(16), s.Align(s.Center)).Children(func() {
			theme.Text(title, "heading").Style(s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleHeading).Level(2)
			ui.Row().Key("play").Style(s.Gap(8), s.Align(s.Center)).Children(func() { d.playButtons(title, songs) })
			ui.Box().Key("fill").Style(s.Grow(1))
			d.genreChoice(genres, genre, func(g string) { d.env.Nav.Replace(chartsURL(g)) })
			kit.ShelfSeeAll("see-all", func() { d.env.Nav.Push(more()) })
		})
		type body struct {
			failed, loading bool
			genre           string
		}
		ui.DynamicOn(func() body {
			v := view.Get()
			return body{v.failed, v.loading, genre()}
		}, func(b body) {
			switch {
			case b.failed:
				kit.QueryError(d.env.Queries, i18n.T("Couldn't load the top songs"), func() store.Result[services.ItemPage] { return d.topSongsFor(b.genre) }, keyChartSongs(b.genre))
			case b.loading:
				ui.Column().Key("rows-skeleton").Style(s.Width(s.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() { d.songRowsSkeleton(topSongs) })
			default:
				shown := func() []services.Song {
					list := songs.Get()
					return list[:min(len(list), topSongs)]
				}
				opts := d.env.TrackOpts(st.menus, ctx.Restricted)
				opts.Label = title
				opts.Columns = kit.TrackColumns{Artwork: true, Artist: true, Album: true}
				opts.Rank = &kit.TrackRank{}
				opts.OnPlay = func(i int) { d.env.Queue.PlaySongs(songs.Peek(), i, services.PlayFrom{ID: title}) }
				opts.NoPopup = true
				kit.TrackList(&st.tracks, func() int { return len(shown()) }, func(i int) *services.Song {
					list := shown()
					return &list[i]
				}, opts)
			}
		})
	})
}

// chartsSkeleton is the charts overview while it loads: the top songs'
// heading and rows, then a shelf of tiles, as flat bars at their real sizes.
func (d *discover) chartsSkeleton(m *kit.WidthTracker) {
	ui.Column().Key("top-songs-skeleton").Style(s.Width(s.Fill), s.Margin(8, 0, 40, 0)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		ui.Row().Style(s.Height(32), s.Margin(0, 0, 12, 0), s.Align(s.Center)).Children(func() { kit.Bar(112, 16) })
		d.songRowsSkeleton(6)
	})
	d.shelvesSkeleton(m, false)
}

// songRowsSkeleton is n track rows as flat bars at their real size.
func (d *discover) songRowsSkeleton(n int) {
	tk := theme.Current()
	for i := range n {
		ui.Row().Key(i).Style(s.Width(s.Fill), s.Height(kit.TrackRowHeight), s.Padding(0, 8, 0, 8), s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(kit.TrackRankWidth), s.NoShrink(true), s.Height(1))
			ui.Box().Style(s.Width(tk.Metric["track-art"]), s.Height(tk.Metric["track-art"]), s.NoShrink(true), s.Radius(tk.Radius["sm"]), s.Background(theme.C("hover")))
			ui.Box().Style(s.Width(s.Percent(30)), s.Height(14), s.Radius(tk.Radius["sm"]), s.Background(theme.C("hover")))
		})
	}
}

// chartPage is one chart in full, in pages of 50 as it scrolls.
func (d *discover) chartPage(r *ui.Route) {
	st := &d.chart
	key := r.Param("chart")
	params := func() (genre, chartID string) { return chartSearch(r) }
	q := resultOf(func() store.Result[services.ChartsPage] {
		genre, _ := params()
		return d.chartsFor(genre)
	})
	st.list.pager.start()
	identity := func() string {
		genre, chartID := params()
		return "chart/" + key + "|" + chartID + "|" + genre
	}
	st.pg.body(identity, func(pane *kit.Pane) {
		// Another genre or chart starts over from the first page.
		ui.Watch(identity, func(_, prev string) {
			if prev != "" {
				st.list.pager.want.Set(0)
			}
		})
		ui.DynamicOn(stateOf(q).Get, func(k loadState) {
			switch k {
			case stateLoaded:
				type in struct {
					page           services.ChartsPage
					genre, chartID string
				}
				remakeOn(func() in {
					genre, chartID := params()
					return in{q.Get().Data, genre, chartID}
				}, func(v in) {
					d.chartContent(r, pane, key, v.chartID, v.genre, v.page)
				})
			case stateFailed:
				genre, _ := params()
				kit.QueryError(d.env.Queries, i18n.T("Couldn't load this chart"), q.Get, keyCharts(genre))
			default:
				d.masthead("", nil, true, nil)
				if key == services.ChartSongs {
					d.chartsSkeleton(&st.skel)
				} else {
					d.shelvesSkeleton(&st.skel, false)
				}
			}
		})
	})
}

func (d *discover) chartContent(r *ui.Route, pane *kit.Pane, key, chartID, genre string, page services.ChartsPage) {
	st := &d.chart
	genres := func() {
		d.genreChoice(page.Genres, func() string {
			g, _ := chartSearch(r)
			return g
		}, func(g string) { d.env.Nav.Replace(chartURL(key, g, chartID)) })
	}
	i := slices.IndexFunc(page.Charts, func(ch services.Chart) bool {
		return ch.Key == key && (chartID == "" || ch.ChartID == chartID)
	})
	if i < 0 {
		r.Title(i18n.T("Charts"))
		d.masthead(i18n.T("Charts"), nil, false, genres)
		kit.EmptyState(i18n.T("No chart here"), i18n.T("Apple Music has no such chart for this genre."),
			kit.EmptyOpts{Action: &kit.EmptyAction{Label: i18n.T("All charts"), Run: func() { d.env.Nav.Push(pathCharts) }}})
		return
	}
	ch := page.Charts[i]
	title := chartTitle(ch)
	r.Title(title)
	sub := ""
	if genre != "" {
		if j := slices.IndexFunc(page.Genres, func(g services.Genre) bool { return g.ID == genre }); j >= 0 {
			sub = page.Genres[j].Name
		}
	}
	ctx := d.env.ItemsCtx(st.menus)
	pages := ui.NewMemoFunc(func() itemPages {
		return d.morePages(&st.list.pager, keyChart(key, ch.ChartID, genre), ch.Items, ch.Next, func(ctx context.Context, offset int) (services.ItemPage, error) {
			return d.api.ChartItems(ctx, key, ch.ChartID, genre, offset)
		})
	}, nil)
	isSongs := key == services.ChartSongs
	var songs *ui.Memo[[]services.Song]
	if isSongs {
		songs = st.list.listSongs(pages)
		d.masthead(title, func() string { return sub }, false, func() {
			d.playButtons(title, songs)
			genres()
		})
	} else {
		d.masthead(title, func() string { return sub }, false, genres)
	}
	minTile := float32(160)
	if key == services.ChartMusicVideos {
		minTile = 240
	}
	d.itemList(&st.list, pane, pages, songs, ctx, listOpts{title: title, songs: isSongs, placeholders: 6, near: 12, min: minTile, menus: st.menus, ranked: true})
}

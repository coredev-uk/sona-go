package replay

import (
	"context"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

// chartPlaces is how many places a chart shows before "Show all".
const chartPlaces = 10

// chartState is one chart of the period shown: whether it is open, the places
// loaded (the summary's and the pages ReplayService.More added), and its
// list's selection, keyboard and menu.
type chartState struct {
	rows rowsState
	open bool

	// fetched is the summary the places came from: a summary read again
	// starts the chart afresh.
	fetched int64
	init    bool
	all     []services.ReplayEntry
	// offset is where Apple's list stands: what More is asked from. It is
	// past len(all) where an entry could not be shown.
	offset int
	// next says more places remain on Apple's side; loading and err are the
	// request for them.
	next    bool
	loading bool
	err     error
}

// reset takes the places of a summary's chart.
func (st *chartState) reset(sum services.ReplaySummary, ch services.ReplayChart) {
	st.init, st.fetched = true, sum.FetchedAt
	// Clipped, so that a page appended later is a copy and the summary's own
	// slice (the cache's) is never written to.
	st.all, st.next, st.offset = slices.Clip(ch.Entries), ch.Next, ch.NextOffset
	st.loading, st.err = false, nil
}

// pending reports whether an open chart is still loading its places: Top
// Songs, whose two columns split every place in half, holds the ten it shows
// until it has them all, so no place moves from one column to the other as a
// page lands. A failure keeps what loaded.
func (st *chartState) pending() bool {
	return st.open && st.err == nil && (st.loading || st.next)
}

// closedPlaces is how many places a closed chart shows: ten, or nine where
// the tenth would stand alone on the last row of cover tiles (three a row);
// "Show all" brings it.
func (r *replay) closedPlaces(st *chartState, kind string) int {
	if kind != services.ReplayAlbums {
		return chartPlaces
	}
	cols := st.rows.cols
	if cols == 0 {
		cols = r.tileColumns(0)
	}
	if cols > 1 && chartPlaces%cols == 1 {
		return chartPlaces - 1
	}
	return chartPlaces
}

// chartTitle is a chart's heading.
func chartTitle(kind string) string {
	switch kind {
	case services.ReplayArtists:
		return i18n.T("Top Artists")
	case services.ReplaySongs:
		return i18n.T("Top Songs")
	case services.ReplayAlbums:
		return i18n.T("Top Albums")
	case services.ReplayPlaylists:
		return i18n.T("Top Playlists")
	case services.ReplayStations:
		return i18n.T("Top Stations")
	case services.ReplayGenres:
		return i18n.T("Top Genres")
	}
	return ""
}

// chart is one ranked list as a ruled section, set as what it ranks (Top
// Artists as an A-side, Top Songs as a track list, Top Albums as cover tiles,
// playlists and stations as compact rows, genres as a run of text): ten
// places, with "Show all N" in the head opening the rest in place (and loading
// what the summary did not carry), then "Show fewer".
func (r *replay) chart(c *ui.Context, sum services.ReplaySummary, ch services.ReplayChart, first bool, ctx kit.ItemsCtx) {
	title := chartTitle(ch.Kind)
	if title == "" || len(ch.Entries) == 0 {
		return
	}
	st := kit.Entry(&r.charts, sum.Period.ID+"|"+ch.View)
	if !st.init || st.fetched != sum.FetchedAt {
		st.reset(sum, ch)
		if st.open && st.next {
			r.more(sum.Period.ID, ch.View, st) // the places it was loading went with the reset
		}
	}
	total := max(ch.Total, len(st.all))
	limit := r.closedPlaces(st, ch.Kind)
	head := kit.RuledOpts{Title: title, First: first}
	if total > limit || st.open {
		head.Actions = func() {
			before := st.open
			kit.ShowAll(c, total, &st.open)
			if st.open != before {
				c.Announce(r.openedText(title, st.open, limit))
				if st.open && st.next && !st.loading {
					r.more(sum.Period.ID, ch.View, st)
				}
			}
		}
	}
	kit.RuledShelf(c, head, func() {
		shown := st.all
		if !st.open {
			shown = shown[:min(len(shown), limit)]
		}
		r.places(c, st, ch, shown, title, ctx)
		if !st.open {
			return
		}
		switch {
		case st.err != nil:
			kit.ErrorBlock(c, i18n.T("Couldn't load the rest of this chart"), st.err, kit.ErrorBlockOpts{
				OnRetry: func() { r.more(sum.Period.ID, ch.View, st) },
			}).Margin(8, 0, 0, 0)
		case st.loading || st.next:
			moreSkeleton(c, ch.Kind)
		}
	})
}

// openedText is what a screen reader hears when Show all or Show fewer is
// pressed: the control keeps the focus and changes its name. closed is how
// many places the closed chart shows.
func (r *replay) openedText(title string, open bool, closed int) string {
	if open {
		return i18n.T("{title}: showing every place", "title", title)
	}
	return i18n.T("{title}: showing the first {n, plural, one {place} other {# places}}", "title", title, "n", closed)
}

// more loads the next page of a chart (ReplayService.More) off the main
// thread, and the one after it while the chart stays open, until Apple has no
// more.
func (r *replay) more(id, view string, st *chartState) {
	st.loading, st.err = true, nil
	offset, fetched, key := st.offset, st.fetched, id+"|"+view
	go func() {
		page, err := r.api.More(context.Background(), id, view, offset)
		r.env.Post(func() {
			if r.charts[key] != st || st.fetched != fetched || st.offset != offset {
				return // the period was left, or the chart reset or answered, while this was away
			}
			st.loading = false
			if err != nil {
				st.err = err
				return
			}
			st.all = append(st.all, page.Entries...)
			st.offset = page.NextOffset
			st.next = page.Next && page.NextOffset > offset
			if st.next && st.open {
				r.more(id, view, st)
			}
		})
	}()
}

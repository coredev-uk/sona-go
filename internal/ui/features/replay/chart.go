package replay

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// chartPlaces is how many places a chart shows before "Show all".
const chartPlaces = 10

// chartState is one chart of the period shown, kept as long as the period is
// (the sections made anew for the same period keep it): whether it is open,
// its list's selection, keyboard and menu, and the places it holds now.
type chartState struct {
	rows rowsState
	open *ui.Signal[bool]
	data *chartData
}

// chartData is a chart's places: the summary's and the pages
// ReplayService.More added. A summary read again starts the chart afresh
// with new data, so a page still on its way for the old is dropped.
type chartData struct {
	// ver is what the places, loading and err are followed by.
	ver     store.Version
	fetched int64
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

// newChartData takes the places of a summary's chart.
func newChartData(sum services.ReplaySummary, ch services.ReplayChart) *chartData {
	// Clipped, so that a page appended later is a copy and the summary's own
	// slice (the cache's) is never written to.
	return &chartData{fetched: sum.FetchedAt, all: slices.Clip(ch.Entries), next: ch.Next, offset: ch.NextOffset}
}

// places is the places loaded, followed.
func (d *chartData) places() []services.ReplayEntry {
	d.ver.Track()
	return d.all
}

// pending reports whether an open chart is still loading its places: Top
// Songs, whose two columns split every place in half, holds the ten it shows
// until it has them all, so no place moves from one column to the other as a
// page lands. A failure keeps what loaded. Followed.
func (st *chartState) pending() bool {
	d := st.data
	d.ver.Track()
	return st.open.Get() && d.err == nil && (d.loading || d.next)
}

// chartFor is the state of the chart under key, made when missing.
func (r *replay) chartFor(key string) *chartState {
	if r.charts == nil {
		r.charts = map[string]*chartState{}
	}
	st := r.charts[key]
	if st == nil {
		st = &chartState{open: ui.NewSignal(false), rows: newRowsState()}
		r.charts[key] = st
	}
	return st
}

// closedPlaces is how many places a closed chart shows: ten, or nine where
// the tenth would stand alone on the last row of cover tiles (three a row);
// "Show all" brings it. Followed (the tile columns).
func (r *replay) closedPlaces(st *chartState, kind string) int {
	if kind != services.ReplayAlbums {
		return chartPlaces
	}
	cols := st.rows.cols.Get()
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
func (r *replay) chart(sum services.ReplaySummary, ch services.ReplayChart, first bool, ctx kit.ItemsCtx) {
	c := ui.Current()
	title := chartTitle(ch.Kind)
	if title == "" || len(ch.Entries) == 0 {
		return
	}
	id := sum.Period.ID
	st := r.chartFor(id + "|" + ch.View)
	d := st.data
	if d == nil || d.fetched != sum.FetchedAt {
		// A summary read again starts the chart afresh.
		d = newChartData(sum, ch)
		st.data = d
		if st.open.Peek() && d.next {
			r.more(id, ch.View, st, d) // the places it was loading went with the reset
		}
	}
	total := func() int {
		d.ver.Track()
		return max(ch.Total, len(d.all))
	}
	limit := func() int { return r.closedPlaces(st, ch.Kind) }
	shown := ui.NewMemoFunc(func() []services.ReplayEntry {
		all := d.places()
		if !st.open.Get() {
			all = all[:min(len(all), limit())]
		}
		return all
	}, sameEntries)

	head := kit.RuledOpts{Title: title, First: first}
	// The head's "Show all" is there for a chart with more than it shows,
	// and while it is open.
	if ch.Total > chartPlaces-1 || len(ch.Entries) > chartPlaces || st.open.Peek() {
		head.Actions = func() {
			ui.Show(func() bool { return total() > limit() || st.open.Get() }, func() {
				kit.ShowAll(total, st.open)
			})
		}
	}
	opened := false // the first run of the watch below is the chart as it was made
	ui.Watch(st.open.Get, func(open, _ bool) {
		if !opened {
			opened = true
			return
		}
		c.Announce(r.openedText(title, open, limit()))
		if open && d.next && !d.loading {
			r.more(id, ch.View, st, d)
			d.ver.Bump()
		}
	})
	kit.RuledShelf(head, func() {
		r.places(st, ch, shown.Get, title, ctx)
		ui.Show(func() bool { d.ver.Track(); return st.open.Get() && d.err != nil }, func() {
			kit.ErrorBlock(i18n.T("Couldn't load the rest of this chart"), func() error { d.ver.Track(); return d.err }, kit.ErrorBlockOpts{
				OnRetry: func() {
					r.more(id, ch.View, st, d)
					d.ver.Bump()
				},
			}).Style(s.Margin(8, 0, 0, 0))
		})
		ui.Show(func() bool { return st.open.Get() && st.pending() }, func() { moreSkeleton(ch.Kind) })
	})
}

// sameEntries reports whether two lists of places are the same places: the
// same slice, as far as it goes.
func sameEntries(a, b []services.ReplayEntry) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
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
// more. d.ver tells what follows the chart, which the caller bumps once it
// has asked (not as the chart is made).
func (r *replay) more(id, view string, st *chartState, d *chartData) {
	d.loading, d.err = true, nil
	offset, key := d.offset, id+"|"+view
	go func() {
		page, err := r.api.More(context.Background(), id, view, offset)
		r.env.Post(func() {
			if r.charts[key] != st || st.data != d || d.offset != offset {
				return // the period was left, or the chart reset or answered, while this was away
			}
			d.loading = false
			if err != nil {
				d.err = err
				d.ver.Bump()
				return
			}
			d.all = append(d.all, page.Entries...)
			d.offset = page.NextOffset
			d.next = page.Next && page.NextOffset > offset
			if d.next && st.open.Peek() {
				r.more(id, view, st, d)
			}
			d.ver.Bump()
		})
	}()
}

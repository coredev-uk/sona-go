package replay

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// pageData is what a visit of the page reads: the sign-in, the index of
// periods and the period the route names. Made once as the page is.
type pageData struct {
	rt *ui.Route
	// auth is the sign-in; idx the index of periods, read only once the
	// account is signed in; cur the period the route names, else the newest
	// year.
	auth  *ui.Memo[store.Result[services.AuthStatus]]
	idx   *ui.Memo[store.Result[services.ReplayIndex]]
	cur   *ui.Memo[period]
	state *ui.Memo[bodyState]
}

// bodyState is what the account's state and the index allow.
type bodyState uint8

const (
	stSignedOut bodyState = iota
	stRestoring
	stIndexError
	stOffline
	stLoading
	stEmpty
	stPeriod
)

// page is the route: the period the route names, or the newest year. With
// reel=1 on a year it asks for that year's highlight reel, which the module's
// Layer shows over the page (reel.go).
func (r *replay) page(rt *ui.Route) {
	d := &pageData{rt: rt}
	d.auth = ui.NewMemoFunc(func() store.Result[services.AuthStatus] {
		return store.UseAuth(r.env.Queries, r.env.Core)
	}, nil)
	d.idx = store.Query(r.env.Queries, keyIndex(), func(ctx context.Context) (services.ReplayIndex, error) {
		return r.api.Index(ctx)
	}, store.Options{Stale: stale})
	d.cur = ui.NewMemo(func() period {
		cur := parsePeriod(rt.Query(periodQuery))
		if cur.kind == "" {
			cur = defaultPeriod(d.idx.Get().Data)
		}
		return cur
	})
	d.state = ui.NewMemo(func() bodyState { return r.state(d) })
	r.reelWatch(d)
	r.frame.Scroll(func() string { return rt.Query(periodQuery) }, func(*kit.Pane, func() float32) {
		root := ui.Column().Key("replay")
		r.inner = r.pageWidth.Track(root)
		root.Children(func() { r.body(d) })
	})
}

// state is what the page shows: signed out, loading, failed, empty, or a
// period.
func (r *replay) state(d *pageData) bodyState {
	auth := d.auth.Get()
	state := ""
	if auth.HasData {
		state = auth.Data.State
	}
	if account.IsSignedOut(state) {
		return stSignedOut
	}
	if state == "restoring" || !auth.HasData {
		// Go is still reading the sign-in: not signed out, not yet known.
		return stRestoring
	}
	idx := d.idx.Get()
	switch {
	case idx.Err != nil && !idx.HasData:
		if services.CodeOf(idx.Err) == services.CodeNotSignedIn {
			return stSignedOut
		}
		if auth.Data.Offline {
			return stOffline
		}
		return stIndexError
	case !idx.HasData:
		return stLoading
	case len(idx.Data.Periods) == 0:
		return stEmpty
	}
	return stPeriod
}

// body is what the account's state and the index allow: signed out, loading,
// failed, empty, or a period.
func (r *replay) body(d *pageData) {
	ui.DynamicOn(d.state.Get, func(st bodyState) {
		switch st {
		case stSignedOut:
			r.signedOut()
		case stRestoring, stLoading:
			r.titleLine(nil, nil, true)
			r.statementSkeleton(true)
			r.skeleton()
		case stOffline:
			r.titleLine(nil, nil, false)
			r.offline()
		case stIndexError:
			r.titleLine(nil, nil, false)
			kit.QueryError(r.env.Queries, i18n.T("Couldn't load Replay"), d.idx.Get, keyReplay)
		case stEmpty:
			r.titleLine(nil, nil, false)
			kit.EmptyState(i18n.T("No Replay yet"),
				i18n.T("Apple Music builds Replay from what you play. Once it has enough of your listening, your years appear here."), kit.EmptyOpts{})
		case stPeriod:
			r.period(d)
		}
	})
}

// summaryState is what a period's summary came to.
type summaryState uint8

const (
	sumLoading summaryState = iota
	sumFailed
	sumNotFound
	sumNote
	sumData
)

// bodyKey is what the part of a period under the title line is made for: it
// is made anew when the period, how its summary stands or the summary read
// changes.
type bodyKey struct {
	id      string
	state   summaryState
	fetched int64
}

// period is one period of Replay: the title line with the months of its year
// and the opening statement on the band, then the charts and the ledgers; or
// the state that says why not. The title line stays as the period changes;
// what is under it is made anew.
func (r *replay) period(d *pageData) {
	cur := d.cur
	tabs := ui.NewMemoFunc(func() []tab { return tabsOf(d.idx.Get().Data, cur.Get()) }, slices.Equal[[]tab])
	sum := store.QueryFunc(r.env.Queries, func() store.Key { return keySummary(cur.Get().id()) },
		func(ctx context.Context, k store.Key) (services.ReplaySummary, error) {
			return r.api.Summary(ctx, k[len(k)-1].(string))
		}, store.Options{Stale: stale})
	state := ui.NewMemo(func() summaryState {
		res := sum.Get()
		switch {
		case res.Err != nil && !res.HasData:
			if services.CodeOf(res.Err) == services.CodeNotFound {
				return sumNotFound
			}
			return sumFailed
		case !res.HasData:
			return sumLoading
		case res.Data.Period.Note != "":
			return sumNote
		}
		return sumData
	})
	// The wash is the playlist's cover, or a month's number one album's; a
	// period with a note, or none, has no wash.
	wash := ui.NewMemoFunc(func() *services.Item {
		if res := sum.Get(); res.HasData && res.Data.Period.Note == "" {
			return washOf(res.Data)
		}
		return nil
	}, func(a, b *services.Item) bool { return a == nil && b == nil || a != nil && b != nil && a.ID == b.ID })
	art := ui.NewMemo(func() string {
		w := wash.Get()
		if w == nil {
			return ""
		}
		if w.Art.Medium != "" {
			return kit.BackdropURL(w.Art.Medium)
		}
		return kit.BackdropURL(w.Art.Large)
	})
	color := ui.NewMemo(func() string {
		if w := wash.Get(); w != nil {
			return w.Color
		}
		return ""
	})
	ctx := r.env.ItemsCtx(nil)
	key := func() bodyKey {
		res := sum.Get()
		return bodyKey{id: cur.Get().id(), state: state.Get(), fetched: res.Data.FetchedAt}
	}

	r.bandWash(art.Get, color.Get, func() {
		r.titleLine(tabs.Get, cur.Get, false)
		ui.Show(func() bool { return cur.Get().year > 0 }, func() { r.monthRow(d) })
		ui.DynamicOn(key, func(k bodyKey) {
			c := cur.Peek()
			switch k.state {
			case sumLoading:
				r.statementSkeleton(c.kind != services.ReplayMonth)
			case sumData:
				r.statement(sum.Peek().Data, d.idx.Peek().Data, ctx)
			}
		})
	})

	ui.DynamicOn(key, func(k bodyKey) {
		c, idx := cur.Peek(), d.idx.Peek().Data
		switch k.state {
		case sumFailed:
			ui.Column().Key("failed").Style(s.Margin(kit.ShelfGapTop/2, 0, 0, 0)).Children(func() {
				kit.QueryError(r.env.Queries, i18n.T("Couldn't load this Replay"), sum.Get, keyReplay)
			})
		case sumNotFound:
			ui.Column().Key("failed").Style(s.Margin(kit.ShelfGapTop/2, 0, 0, 0)).Children(func() {
				kit.EmptyState(i18n.T("No Replay for {period}", "period", r.nameOf(c, idx)),
					i18n.T("Apple Music has no Replay to show for this period."), kit.EmptyOpts{})
			})
		case sumLoading:
			r.skeleton()
		case sumNote:
			ui.Column().Key("note").Style(s.Margin(kit.ShelfGapTop/2, 0, 0, 0)).Children(func() {
				kit.EmptyState(i18n.T("No Replay for {period}", "period", r.nameOf(c, idx)), sum.Peek().Data.Period.Note, kit.EmptyOpts{})
			})
		case sumData:
			r.sections(sum.Peek().Data, ctx)
		}
	})
}

// sections are a period's charts, then its By Month ledger, last year's
// comparison and its milestones, each only when Apple gave it, ShelfGapTop
// apart. Top Playlists and Top Stations sit side by side from pairFrom, as
// two half-width columns, where Apple gave both.
func (r *replay) sections(sum services.ReplaySummary, ctx kit.ItemsCtx) {
	if id := sum.Period.ID; r.shown != id {
		r.charts, r.shown = nil, id
	}
	root := ui.Column().Key("sections")
	width := r.sectionsWidth.Track(root)
	root.Children(func() {
		drew, paired := false, false
		for _, ch := range sum.Charts {
			if len(ch.Entries) == 0 || chartTitle(ch.Kind) == "" {
				continue
			}
			drew = true
			if ch.Kind != services.ReplayPlaylists && ch.Kind != services.ReplayStations {
				r.chart(sum, ch, false, ctx)
				continue
			}
			if paired {
				continue
			}
			paired = true
			pair := [...]*services.ReplayChart{chartOf(sum, services.ReplayPlaylists), chartOf(sum, services.ReplayStations)}
			both := pair[0] != nil && pair[1] != nil
			ui.Show(func() bool { return both && width() >= pairFrom }, func() {
				ui.Row().Key("pair").Style(s.Gap(pairGap), s.Align(s.Start), s.Margin(kit.ShelfGapTop, 0, 0, 0)).Children(func() {
					for _, half := range pair {
						ui.Column().Key("half."+half.View).Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
							r.chart(sum, *half, true, ctx)
						})
					}
				})
			}, func() {
				for _, half := range pair {
					if half != nil {
						r.chart(sum, *half, false, ctx)
					}
				}
			})
		}
		if sum.Period.Kind == services.ReplayYear && len(sum.ByMonth) > 0 {
			r.byMonth(sum.Period.Year, sum.ByMonth, ctx)
		}
		if sum.Comparison != nil && len(sum.Comparison.Pairs) > 0 {
			r.comparison(*sum.Comparison, ctx)
		}
		if len(sum.Milestones) > 0 {
			r.milestones(sum)
		}
		if !drew && len(sum.ByMonth) == 0 && sum.Comparison == nil && len(sum.Milestones) == 0 {
			ui.Column().Key("nothing").Style(s.Margin(kit.ShelfGapTop/2, 0, 0, 0)).Children(func() {
				kit.EmptyState(i18n.T("Nothing to show yet"),
					i18n.T("Apple Music has no top songs, artists or albums for this period."), kit.EmptyOpts{})
			})
		}
	})
}

// chartOf is the summary's chart of kind with places in it; nil for none.
func chartOf(s services.ReplaySummary, kind string) *services.ReplayChart {
	for i := range s.Charts {
		if s.Charts[i].Kind == kind && len(s.Charts[i].Entries) > 0 {
			return &s.Charts[i]
		}
	}
	return nil
}

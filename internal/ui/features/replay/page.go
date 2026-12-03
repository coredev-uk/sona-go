package replay

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// page is the route: the period the route names, or the newest year. With
// reel=1 on a year it asks for that year's highlight reel, which the module's
// Layer shows over the page (reel.go).
func (r *replay) page(c *ui.Context, rt *ui.Route) {
	want := rt.Query(periodQuery)
	was := r.reel.year
	r.reel.year, r.reel.asked = 0, rt.Query(reelQuery) == "1"
	r.frame.Scroll(c, want, func(*kit.Pane, float32) {
		ui.Column(c.Key("replay")).Children(func() { r.body(c, want) })
	})
	if r.reel.year != was {
		c.Invalidate() // the shell asks LayerOpen before the page builds
	}
}

// body is what the account's state and the index allow: signed out, loading,
// failed, empty, or a period.
func (r *replay) body(c *ui.Context, want string) {
	auth := store.UseAuth(r.env.Queries, r.env.Core)
	state := ""
	if auth.HasData {
		state = auth.Data.State
	}
	offline := auth.HasData && auth.Data.Offline
	if account.IsSignedOut(state) {
		r.signedOut(c)
		return
	}
	if state == "restoring" || !auth.HasData {
		// Go is still reading the sign-in: not signed out, not yet known.
		r.titleLine(c, nil, period{}, true)
		r.statementSkeleton(c, true)
		r.skeleton(c)
		return
	}
	idx := store.Use(r.env.Queries, keyIndex(), r.api.Index, store.Options{Stale: stale})
	switch {
	case idx.Err != nil && !idx.HasData:
		if services.CodeOf(idx.Err) == services.CodeNotSignedIn {
			r.signedOut(c)
			return
		}
		r.titleLine(c, nil, period{}, false)
		if offline {
			r.offline(c)
			return
		}
		kit.QueryError(c, r.env.Queries, i18n.T("Couldn't load Replay"), idx, keyReplay)
	case !idx.HasData:
		r.titleLine(c, nil, period{}, true)
		r.statementSkeleton(c, true)
		r.skeleton(c)
	case len(idx.Data.Periods) == 0:
		r.titleLine(c, nil, period{}, false)
		kit.EmptyState(c, i18n.T("No Replay yet"),
			i18n.T("Apple Music builds Replay from what you play. Once it has enough of your listening, your years appear here."), kit.EmptyOpts{})
	default:
		r.period(c, idx.Data, want)
	}
}

// period is one period of Replay: the title line with the months of its year
// and the opening statement on the band, then the charts and the ledgers; or
// the state that says why not.
func (r *replay) period(c *ui.Context, idx services.ReplayIndex, want string) {
	cur := parsePeriod(want)
	if cur.kind == "" {
		cur = defaultPeriod(idx)
	}
	id := cur.id()
	if r.shown != id {
		r.charts, r.shown = nil, id
	}
	if r.reel.asked && cur.kind == services.ReplayYear {
		r.reelFor(cur.year)
	}
	tabs := tabsOf(idx, cur)
	sum := store.Use(r.env.Queries, keySummary(id),
		func(ctx context.Context) (services.ReplaySummary, error) { return r.api.Summary(ctx, id) },
		store.Options{Stale: stale})

	var s services.ReplaySummary
	if sum.HasData {
		s = sum.Data
	}
	// The wash is the playlist's cover, or a month's number one album's; a
	// period with a note, or none, has no wash.
	var wash *services.Item
	if sum.HasData && s.Period.Note == "" {
		wash = washOf(s)
	}
	ctx := r.env.ItemsCtx(nil)
	r.bandWash(c, wash, func() {
		r.titleLine(c, tabs, cur, false)
		if cur.year > 0 {
			r.monthRow(c, idx, cur)
		}
		switch {
		case !sum.HasData && sum.Err == nil:
			r.statementSkeleton(c, cur.kind != services.ReplayMonth)
		case sum.HasData && s.Period.Note == "":
			r.statement(c, s, idx, ctx)
		}
	})

	switch {
	case sum.Err != nil && !sum.HasData:
		margin := ui.Column(c.Key("failed")).Margin(kit.ShelfGapTop/2, 0, 0, 0)
		margin.Children(func() {
			if services.CodeOf(sum.Err) == services.CodeNotFound {
				kit.EmptyState(c, i18n.T("No Replay for {period}", "period", r.nameOf(cur, idx)),
					i18n.T("Apple Music has no Replay to show for this period."), kit.EmptyOpts{})
				return
			}
			kit.QueryError(c, r.env.Queries, i18n.T("Couldn't load this Replay"), sum, keyReplay)
		})
	case !sum.HasData:
		r.skeleton(c)
	case s.Period.Note != "":
		ui.Column(c.Key("note")).Margin(kit.ShelfGapTop/2, 0, 0, 0).Children(func() {
			kit.EmptyState(c, i18n.T("No Replay for {period}", "period", r.nameOf(cur, idx)), s.Period.Note, kit.EmptyOpts{})
		})
	default:
		r.sections(c, s, ctx)
	}
}

// sections are a period's charts, then its By Month ledger, last year's
// comparison and its milestones, each only when Apple gave it, ShelfGapTop
// apart. Top Playlists and Top Stations sit side by side from pairFrom, as
// two half-width columns, where Apple gave both.
func (r *replay) sections(c *ui.Context, s services.ReplaySummary, ctx kit.ItemsCtx) {
	root := ui.Column(c.Key("sections"))
	width := r.sectionsWidth.Track(c, root)
	root.Children(func() {
		drew, paired := false, false
		for _, ch := range s.Charts {
			if len(ch.Entries) == 0 || chartTitle(ch.Kind) == "" {
				continue
			}
			drew = true
			if ch.Kind != services.ReplayPlaylists && ch.Kind != services.ReplayStations {
				r.chart(c, s, ch, false, ctx)
				continue
			}
			if paired {
				continue
			}
			paired = true
			pair := [...]*services.ReplayChart{chartOf(s, services.ReplayPlaylists), chartOf(s, services.ReplayStations)}
			if pair[0] == nil || pair[1] == nil || width < pairFrom {
				for _, half := range pair {
					if half != nil {
						r.chart(c, s, *half, false, ctx)
					}
				}
				continue
			}
			ui.Row(c.Key("pair")).Gap(pairGap).AlignItems(ui.Start).Margin(kit.ShelfGapTop, 0, 0, 0).Children(func() {
				for _, half := range pair {
					ui.Column(c.Key("half." + half.View)).Grow(1).Basis(0).MinWidth(0).Children(func() {
						r.chart(c, s, *half, true, ctx)
					})
				}
			})
		}
		if s.Period.Kind == services.ReplayYear && len(s.ByMonth) > 0 {
			r.byMonth(c, s.Period.Year, s.ByMonth, ctx)
		}
		if s.Comparison != nil && len(s.Comparison.Pairs) > 0 {
			r.comparison(c, *s.Comparison, ctx)
		}
		if len(s.Milestones) > 0 {
			r.milestones(c, s)
		}
		if !drew && len(s.ByMonth) == 0 && s.Comparison == nil && len(s.Milestones) == 0 {
			ui.Column(c.Key("nothing")).Margin(kit.ShelfGapTop/2, 0, 0, 0).Children(func() {
				kit.EmptyState(c, i18n.T("Nothing to show yet"),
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

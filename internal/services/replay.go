package services

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/auth"
)

// Replay cache policy. Apple refreshes the newest year's Replay (and its
// months') as the user listens, weekly in the year in progress, so those
// pages live 6 hours: a page opened twice in a sitting is not fetched
// twice, and one opened the next day is. A past year or month is final:
// it only changes if Apple corrects it, so a week keeps the page for
// good in practice (discoverKeep prunes what nobody opened for a month)
// while still picking a correction up. Entries are keyed by language and
// storefront like every discover_cache page, and wiped on sign-out
// (personal).
const (
	replayLiveTTL = 6 * time.Hour
	replayPastTTL = 7 * 24 * time.Hour
)

// ReplayService is the Replay page: the user's listening in All Time, a
// year or a month, as Apple sums it up (the music-summaries routes of
// internal/applemusic). Charts hold ordinary Items, so an entry opens and
// plays like any other; the movement of each entry is worked out here,
// against the year before a year and the month before a month.
type ReplayService struct {
	e *Env
}

func newReplayService(e *Env) *ReplayService { return &ReplayService{e: e} }

func (s *ReplayService) fail(err error) error { return s.e.Fail(err) }

// timezone is the local UTC offset the period lists take ("+01:00").
func (s *ReplayService) timezone() string { return s.e.Now().Format("-07:00") }

// signedIn fails with auth.ErrNotSignedIn when there is no Music User
// Token: Replay is the user's own listening.
func (s *ReplayService) signedIn() error {
	if !s.e.hasMUT() {
		return auth.ErrNotSignedIn
	}
	return nil
}

// replayTTL is how long a page of period pid lives (see the constants): All
// Time and the newest year with its months are live.
func replayTTL(pid applemusic.ReplayID, idx ReplayIndex) time.Duration {
	if pid.Kind == ReplayAllTime || pid.Year >= idx.LatestYear {
		return replayLiveTTL
	}
	return replayPastTTL
}

func notFound(what string) error { return fmt.Errorf("%w: replay %s", applemusic.ErrNotFound, what) }

// Index returns the periods Apple keeps a Replay for: All Time, then each
// year with data, newest first.
func (s *ReplayService) Index(ctx context.Context) (ReplayIndex, error) {
	if err := s.signedIn(); err != nil {
		return ReplayIndex{}, err
	}
	r, info, err := cachedPage(ctx, s.e, "replay|index", true, replayLiveTTL,
		func(ctx context.Context, _ string) (applemusic.MapResponse, error) {
			return applemusic.ReplayPeriods(ctx, s.e.API, s.timezone())
		}, nil)
	if err != nil {
		return ReplayIndex{}, s.fail(err)
	}
	meta := r.ReplayListMeta()
	idx := ReplayIndex{
		Periods: []ReplayPeriod{}, LatestYear: meta.LatestYear, YearEnded: meta.IsEndOfYear,
		FetchedAt: info.FetchedAt, Stale: info.Stale,
	}
	for _, n := range r.Primary() {
		if p := replayPeriod(n); p.Kind != ReplayMonth {
			idx.Periods = append(idx.Periods, p)
		}
	}
	// All Time first, then the years newest first.
	slices.SortStableFunc(idx.Periods, func(a, b ReplayPeriod) int {
		if (a.Kind == ReplayAllTime) != (b.Kind == ReplayAllTime) {
			if a.Kind == ReplayAllTime {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Year, a.Year)
	})
	for _, p := range idx.Periods {
		idx.LatestYear = max(idx.LatestYear, p.Year)
	}
	return idx, nil
}

// Months returns the 12 months of year in calendar order. A month with no
// Replay to show carries Apple's note and 0 minutes.
func (s *ReplayService) Months(ctx context.Context, year int) ([]ReplayPeriod, error) {
	if err := s.signedIn(); err != nil {
		return nil, err
	}
	idx, err := s.Index(ctx)
	if err != nil {
		return nil, err
	}
	if !idx.has(year) {
		return nil, notFound(strconv.Itoa(year))
	}
	r, _, err := cachedPage(ctx, s.e, fmt.Sprintf("replay|months|%d", year), true, replayTTL(applemusic.ReplayYearID(year), idx),
		func(ctx context.Context, _ string) (applemusic.MapResponse, error) {
			return applemusic.ReplayMonths(ctx, s.e.API, year, s.timezone())
		}, nil)
	if err != nil {
		return nil, s.fail(err)
	}
	out := []ReplayPeriod{}
	for _, n := range r.Primary() {
		if p := replayPeriod(n); p.Kind == ReplayMonth && p.Month >= 1 && p.Month <= 12 {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b ReplayPeriod) int { return cmp.Compare(a.Month, b.Month) })
	return out, nil
}

// has reports whether the index has a Replay of year.
func (idx ReplayIndex) has(year int) bool {
	return slices.ContainsFunc(idx.Periods, func(p ReplayPeriod) bool { return p.Kind == ReplayYear && p.Year == year })
}

// replayPeriodID resolves id for the index: "" is the default period (the
// newest year, else All Time), anything that is not a period of Apple's
// or that has no Replay on this account is not found.
func replayPeriodID(id string, idx ReplayIndex) (applemusic.ReplayID, error) {
	if id == "" {
		for _, p := range idx.Periods {
			if p.Kind == ReplayYear {
				return applemusic.ReplayYearID(p.Year), nil
			}
		}
		if len(idx.Periods) > 0 {
			return applemusic.ReplayID{Kind: applemusic.ReplayAllTime}, nil
		}
		return applemusic.ReplayID{}, notFound("(no periods)")
	}
	pid, ok := applemusic.ParseReplayID(id)
	switch {
	case !ok:
		return applemusic.ReplayID{}, notFound(id)
	case pid.Kind == ReplayAllTime && len(idx.Periods) > 0, idx.has(pid.Year):
		return pid, nil
	}
	return applemusic.ReplayID{}, notFound(id)
}

// summary reads the cached summary of period pid. The year Apple has not
// closed yet (and its months) is asked for the milestones under way too;
// a finished year has only the ones reached, as on Apple's own page.
func (s *ReplayService) summary(ctx context.Context, pid applemusic.ReplayID, idx ReplayIndex) (applemusic.MapResponse, cacheInfo, error) {
	live := pid.Kind != ReplayAllTime && pid.Year == idx.LatestYear && !idx.YearEnded
	return cachedPage(ctx, s.e, fmt.Sprintf("replay|summary|%s|%t", pid, live), true, replayTTL(pid, idx),
		func(ctx context.Context, _ string) (applemusic.MapResponse, error) {
			return applemusic.ReplaySummary(ctx, s.e.API, pid, live)
		}, nil)
}

// Summary returns one period's Replay; id "" is the default period (the
// newest year). A period Apple has no Replay for wraps
// applemusic.ErrNotFound.
func (s *ReplayService) Summary(ctx context.Context, id string) (ReplaySummary, error) {
	if err := s.signedIn(); err != nil {
		return ReplaySummary{}, err
	}
	idx, err := s.Index(ctx)
	if err != nil {
		return ReplaySummary{}, err
	}
	pid, err := replayPeriodID(id, idx)
	if err != nil {
		return ReplaySummary{}, err
	}
	r, info, err := s.summary(ctx, pid, idx)
	if err != nil {
		return ReplaySummary{}, s.fail(err)
	}
	nodes := r.Primary()
	if len(nodes) == 0 {
		return ReplaySummary{}, notFound(pid.String())
	}
	n := nodes[0]
	var a applemusic.ReplayAttributes
	_ = n.Attrs(&a)
	p := replayPeriod(n)
	sum := ReplaySummary{
		Period: p, Minutes: a.ListenTimeInMinutes,
		Songs: a.UniqueSongCount, Artists: a.UniqueArtistCount, Albums: a.UniqueAlbumCount,
		Genres: a.UniqueGenreCount, Playlists: a.UniquePlaylistCount, Stations: a.UniqueStationCount,
		Charts: []ReplayChart{}, ByMonth: []ReplayMonthTop{}, Milestones: []ReplayMilestone{},
		FetchedAt: info.FetchedAt, Stale: info.Stale,
	}
	if pid.Kind == ReplayAllTime {
		for _, ip := range idx.Periods {
			if ip.Kind == ReplayYear && (sum.FirstYear == 0 || ip.Year < sum.FirstYear) {
				sum.FirstYear = ip.Year
			}
		}
	}
	if p.Note != "" {
		return sum, nil // Apple's sentence is all there is to show
	}
	sum.Charts = s.charts(r.Resources, n, pid)
	sum.Milestones = s.milestones(r.Resources, n)
	if pid.Kind != ReplayMonth {
		if rel := n.Relationships["playlist"]; len(rel.Data) > 0 {
			for _, pl := range r.Resources.Resolve(rel.Data) {
				if it, ok := s.e.m.amItem(pl); ok && it.Kind == ItemPlaylist {
					sum.Playlist = &it
					break
				}
			}
		}
	}
	if pid.Kind == ReplayYear {
		sum.ByMonth = s.byMonth(r.Resources, n)
	}
	prior := s.prior(ctx, pid, idx)
	if prior != nil {
		sum.Compared = &prior.period
		for i := range sum.Charts {
			c := &sum.Charts[i]
			prior.apply(c.View, c.Entries)
		}
		if pid.Kind == ReplayYear {
			sum.Comparison = s.comparison(r.Resources, n, pid.Year)
		}
	}
	return sum, nil
}

// More returns the entries of chart view (ReplayChart.View) of period id
// from offset on: offset is where Apple's list stands (ReplayChart.NextOffset
// or ReplayChartPage.NextOffset), not how many entries were shown.
func (s *ReplayService) More(ctx context.Context, id, view string, offset int) (ReplayChartPage, error) {
	if err := s.signedIn(); err != nil {
		return ReplayChartPage{}, err
	}
	kind, ok := replayChartKinds[view]
	if offset < 0 || !ok {
		return ReplayChartPage{}, fmt.Errorf("%w: replay view %q at %d", ErrInvalidArgument, view, offset)
	}
	idx, err := s.Index(ctx)
	if err != nil {
		return ReplayChartPage{}, err
	}
	pid, err := replayPeriodID(id, idx)
	if err != nil {
		return ReplayChartPage{}, err
	}
	if !slices.Contains(applemusic.ReplayViews(pid.Kind, false), view) {
		return ReplayChartPage{}, notFound(pid.String() + " " + view)
	}
	r, _, err := cachedPage(ctx, s.e, fmt.Sprintf("replay|more|%s|%s|%d", pid, view, offset), true, replayTTL(pid, idx),
		func(ctx context.Context, _ string) (applemusic.MapResponse, error) {
			return applemusic.ReplayView(ctx, s.e.API, pid, view, offset)
		}, nil)
	if err != nil {
		return ReplayChartPage{}, s.fail(err)
	}
	page := ReplayChartPage{Entries: s.entries(r.Resources, r.Data, kind, offset), Next: r.Next != "", NextOffset: offset + len(r.Data)}
	if prior := s.prior(ctx, pid, idx); prior != nil {
		prior.apply(view, page.Entries)
	}
	return page, nil
}

// replayChartKinds are the views that are charts and what each ranks.
var replayChartKinds = map[string]string{
	applemusic.ReplayTopArtists:        ReplayArtists,
	applemusic.ReplayTopSongs:          ReplaySongs,
	applemusic.ReplayTopSongsForMonths: ReplaySongs,
	applemusic.ReplayTopAlbums:         ReplayAlbums,
	applemusic.ReplayTopPlaylists:      ReplayPlaylists,
	applemusic.ReplayTopStations:       ReplayStations,
	applemusic.ReplayTopGenres:         ReplayGenres,
}

// replayChartRel is the relationship of a chart's summary that holds the
// ranked resource (a genre summary names its genre itself).
var replayChartRel = map[string]string{
	ReplayArtists: "artist", ReplaySongs: "song", ReplayAlbums: "album",
	ReplayPlaylists: "playlist", ReplayStations: "station",
}

// replayPeriod maps a music-summaries resource.
func replayPeriod(n applemusic.Node) ReplayPeriod {
	var a applemusic.ReplayAttributes
	_ = n.Attrs(&a)
	p := ReplayPeriod{ID: n.ID, Kind: a.Period, Name: a.Name, Year: a.Year, Month: a.Month, Minutes: a.ListenTimeInMinutes, Note: a.Description}
	if id, ok := applemusic.ParseReplayID(n.ID); ok {
		p.Kind = cmp.Or(p.Kind, id.Kind)
		p.Year, p.Month = cmp.Or(p.Year, id.Year), cmp.Or(p.Month, id.Month)
	}
	if p.Kind == ReplayAllTime {
		p.Year, p.Month = 0, 0
	}
	return p
}

// viewOrder is the summary's views in Apple's order, falling back to the
// ones the request asked for.
func viewOrder(n applemusic.Node, id applemusic.ReplayID) []string {
	if order := n.ReplayViewOrder(); len(order) > 0 {
		return order
	}
	return applemusic.ReplayViews(id.Kind, false)
}

// charts maps the summary's ranked lists, in Apple's order, leaving out
// the empty ones (and the views that are not charts).
func (s *ReplayService) charts(res applemusic.Resources, n applemusic.Node, id applemusic.ReplayID) []ReplayChart {
	out := []ReplayChart{}
	for _, view := range viewOrder(n, id) {
		kind, ok := replayChartKinds[view]
		rel := n.Views[view]
		if !ok || len(rel.Data) == 0 {
			continue
		}
		entries := s.entries(res, rel.Data, kind, 0)
		if len(entries) == 0 {
			continue
		}
		total := cmp.Or(rel.ReplayViewCount(), len(rel.Data))
		out = append(out, ReplayChart{
			View: view, Kind: kind, Total: total, Entries: entries,
			Next: rel.Next != "" || total > len(rel.Data), NextOffset: len(rel.Data),
		})
	}
	return out
}

// entries maps a chart's summaries to entries. Rank follows Apple's
// order from offset+1; a summary whose resource did not come, or that
// Sona cannot show, leaves its rank unused.
func (s *ReplayService) entries(res applemusic.Resources, refs []applemusic.Ref, kind string, offset int) []ReplayEntry {
	out := make([]ReplayEntry, 0, len(refs))
	for i, ref := range refs {
		sn, ok := res.Get(ref)
		if !ok {
			continue
		}
		var a applemusic.ReplayEntryAttributes
		_ = sn.Attrs(&a)
		e := ReplayEntry{
			Rank: offset + i + 1, Minutes: a.ListenTimeInMinutes, Plays: a.PlayCount,
			FirstPlayed: a.FirstPlayedMillis(), LastPlayed: a.LastPlayedMillis(),
		}
		if kind == ReplayGenres {
			if e.Genre = a.GenreName; e.Genre == "" {
				continue
			}
		} else {
			it, ok := s.ranked(res, sn, kind)
			if !ok {
				continue
			}
			e.Item = it
		}
		out = append(out, e)
	}
	return out
}

// ranked is the Item a chart summary ranks.
func (s *ReplayService) ranked(res applemusic.Resources, sn applemusic.Node, kind string) (Item, bool) {
	targets := res.Resolve(sn.Rel(replayChartRel[kind]))
	if len(targets) == 0 {
		return Item{}, false
	}
	return s.e.m.amItem(targets[0])
}

// byMonth maps the by-month views: each month's number one artist, song
// and album, for the months Apple has any, in calendar order.
func (s *ReplayService) byMonth(res applemusic.Resources, n applemusic.Node) []ReplayMonthTop {
	months := map[int]*ReplayMonthTop{}
	for view, set := range map[string]func(*ReplayMonthTop, *Item){
		applemusic.ReplayArtistByMonth: func(t *ReplayMonthTop, it *Item) { t.Artist = it },
		applemusic.ReplaySongByMonth:   func(t *ReplayMonthTop, it *Item) { t.Song = it },
		applemusic.ReplayAlbumByMonth:  func(t *ReplayMonthTop, it *Item) { t.Album = it },
	} {
		for _, ref := range n.Views[view].Data {
			target, ok := res.Get(ref)
			if !ok {
				continue
			}
			it, ok := s.e.m.amItem(target)
			if !ok {
				continue
			}
			for _, m := range ref.ReplayTopMonths() {
				if m < 1 || m > 12 {
					continue
				}
				if months[m] == nil {
					months[m] = &ReplayMonthTop{Month: m}
				}
				c := it
				set(months[m], &c)
			}
		}
	}
	out := make([]ReplayMonthTop, 0, len(months))
	for _, t := range months {
		out = append(out, *t)
	}
	slices.SortFunc(out, func(a, b ReplayMonthTop) int { return cmp.Compare(a.Month, b.Month) })
	return out
}

// replayComparisonKinds is what each kind of summary in the comparison
// view ranks, and the order Apple's comparisonOrder falls back to.
var replayComparisonKinds = map[string]string{
	applemusic.TypeArtistPeriod: ReplayArtists,
	applemusic.TypeSongPeriod:   ReplaySongs,
	applemusic.TypeAlbumPeriod:  ReplayAlbums,
}

var replayComparisonOrder = []string{applemusic.TypeArtistPeriod, applemusic.TypeSongPeriod, applemusic.TypeAlbumPeriod}

// comparison maps "Remember last year?": per kind, the number one of the
// year and of the year before it. nil when Apple sent no complete pair.
func (s *ReplayService) comparison(res applemusic.Resources, n applemusic.Node, year int) *ReplayComparison {
	rel, ok := n.Views[applemusic.ReplayComparison]
	if !ok || len(rel.Data) == 0 {
		return nil
	}
	y, prior := rel.ReplayViewYears()
	y, prior = cmp.Or(y, year), cmp.Or(prior, year-1)
	order := rel.ReplayComparisonOrder()
	if len(order) == 0 {
		order = replayComparisonOrder
	}
	out := &ReplayComparison{Year: y, PriorYear: prior, Pairs: []ReplayPair{}}
	for _, typ := range order {
		kind, ok := replayComparisonKinds[typ]
		if !ok {
			continue
		}
		var this, before *ReplayEntry
		for _, ref := range rel.Data {
			if ref.Type != typ {
				continue
			}
			sn, ok := res.Get(ref)
			if !ok {
				continue
			}
			var a applemusic.ReplayEntryAttributes
			_ = sn.Attrs(&a)
			e := s.entries(res, []applemusic.Ref{ref}, kind, 0)
			if len(e) == 0 {
				continue
			}
			switch yr, _ := strconv.Atoi(a.Year.String()); yr {
			case y:
				this = &e[0]
			case prior:
				before = &e[0]
			}
		}
		if this != nil && before != nil {
			out.Pairs = append(out.Pairs, ReplayPair{Kind: kind, This: *this, Prior: *before})
		}
	}
	if len(out.Pairs) == 0 {
		return nil
	}
	return out
}

// milestones maps the milestones view the summary has (the one with the
// ones under way for the current year).
func (s *ReplayService) milestones(res applemusic.Resources, n applemusic.Node) []ReplayMilestone {
	for _, view := range []string{applemusic.ReplayMilestonesLive, applemusic.ReplayMilestones} {
		if rel, ok := n.Views[view]; ok {
			return milestoneList(res, rel.Data)
		}
	}
	return []ReplayMilestone{}
}

// milestoneList maps milestone references, in Apple's order, leaving out
// the ones that did not come or that Sona cannot read.
func milestoneList(res applemusic.Resources, refs []applemusic.Ref) []ReplayMilestone {
	out := []ReplayMilestone{}
	for _, ref := range refs {
		mn, ok := res.Get(ref)
		if !ok {
			continue
		}
		var a applemusic.ReplayMilestoneAttributes
		_ = mn.Attrs(&a)
		v, err := strconv.Atoi(a.Value)
		if err != nil || a.Kind == "" {
			continue
		}
		out = append(out, ReplayMilestone{
			ID: mn.ID, Kind: a.Kind, Value: v, Reached: a.DateReachedMillis(),
			InProgress: a.Status == "in-progress", Minutes: a.ListenTimeInMinutes,
		})
	}
	return out
}

// replayPrior is the period a summary's charts are compared with: each
// chart's places by what they rank.
type replayPrior struct {
	period ReplayPeriod
	ranks  map[string]map[string]int // view → ranked ID (a genre's name) → rank
	more   map[string]bool           // view → the chart has entries not fetched
}

// prior returns the period before pid (the year before a year, the month
// before a month; nothing for All Time) with its charts, nil when it has
// none to compare with: it is not in the index, Apple has no Replay of it
// or only a note, or it could not be fetched.
func (s *ReplayService) prior(ctx context.Context, pid applemusic.ReplayID, idx ReplayIndex) *replayPrior {
	var before applemusic.ReplayID
	switch pid.Kind {
	case ReplayYear:
		before = applemusic.ReplayYearID(pid.Year - 1)
	case ReplayMonth:
		before = applemusic.ReplayMonthID(pid.Year, pid.Month-1)
		if pid.Month == 1 {
			before = applemusic.ReplayMonthID(pid.Year-1, 12)
		}
	default:
		return nil
	}
	if !idx.has(before.Year) {
		return nil
	}
	r, _, err := s.summary(ctx, before, idx)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, applemusic.ErrNotFound) {
			s.e.Logger.Warn("replay: compared period unavailable", "period", before.String(), "err", err)
		}
		return nil
	}
	nodes := r.Primary()
	if len(nodes) == 0 {
		return nil
	}
	n := nodes[0]
	p := replayPeriod(n)
	if p.Note != "" {
		return nil
	}
	out := &replayPrior{period: p, ranks: map[string]map[string]int{}, more: map[string]bool{}}
	for view, kind := range replayChartKinds {
		rel := n.Views[view]
		if len(rel.Data) == 0 {
			continue
		}
		ranks := make(map[string]int, len(rel.Data))
		for i, ref := range rel.Data {
			sn, ok := r.Resources.Get(ref)
			if !ok {
				continue
			}
			key := ""
			if kind == ReplayGenres {
				var a applemusic.ReplayEntryAttributes
				_ = sn.Attrs(&a)
				key = a.GenreName
			} else if t := sn.Rel(replayChartRel[kind]); len(t) > 0 {
				key = t[0].ID
			}
			if key != "" {
				ranks[key] = i + 1
			}
		}
		out.ranks[view] = ranks
		out.more[view] = rel.Next != "" || rel.ReplayViewCount() > len(rel.Data)
	}
	return out
}

// apply sets the movement of each entry of chart view against the compared
// period. A chart the compared period lacks leaves the moves unknown; so
// does an entry the compared chart does not hold when that chart was only
// partly fetched.
func (p *replayPrior) apply(view string, entries []ReplayEntry) {
	was, ok := p.ranks[view]
	if !ok {
		return
	}
	for i := range entries {
		e := &entries[i]
		prev, found := was[cmp.Or(e.Genre, e.Item.ID)]
		switch {
		case !found && p.more[view]:
			// It may be further down the compared chart than was fetched.
		case !found:
			e.Move = ReplayMove{Kind: ReplayMoveNew}
		case prev > e.Rank:
			e.Move = ReplayMove{Kind: ReplayMoveUp, By: prev - e.Rank, Was: prev}
		case prev < e.Rank:
			e.Move = ReplayMove{Kind: ReplayMoveDown, By: e.Rank - prev, Was: prev}
		default:
			e.Move = ReplayMove{Kind: ReplayMoveSame, Was: prev}
		}
	}
}

package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
)

// replayListenerTops are Apple's listener insights by tier, best first.
var replayListenerTops = []struct {
	kind string
	top  int
}{
	{applemusic.ReplayTop100Listener, 100},
	{applemusic.ReplayTop500Listener, 500},
	{applemusic.ReplayTop1000Listener, 1000},
}

// Reel returns year's highlight reel: the year's page (Summary) for its
// totals, months, comparison and playlist, and one more request
// (applemusic.ReplayReel, cached like the page) for the highlight extras.
// A year not in the index, or whose Replay is only a note, wraps
// applemusic.ErrNotFound.
func (s *ReplayService) Reel(ctx context.Context, year int) (ReplayReel, error) {
	sum, err := s.Summary(ctx, applemusic.ReplayYearID(year).String())
	if err != nil {
		return ReplayReel{}, err
	}
	pid := applemusic.ReplayYearID(year)
	if sum.Period.Note != "" {
		return ReplayReel{}, notFound(pid.String() + " (note only)")
	}
	idx, err := s.Index(ctx)
	if err != nil {
		return ReplayReel{}, err
	}
	r, info, err := cachedPage(ctx, s.e, "replay|reel|"+pid.String(), true, replayTTL(pid, idx),
		func(ctx context.Context, _ string) (applemusic.MapResponse, error) {
			return applemusic.ReplayReel(ctx, s.e.API, year)
		}, nil)
	if err != nil {
		return ReplayReel{}, s.fail(err)
	}
	nodes := r.Primary()
	if len(nodes) == 0 {
		return ReplayReel{}, notFound(pid.String())
	}
	n := nodes[0]
	var a applemusic.ReplayReelAttributes
	_ = n.Attrs(&a)
	reel := ReplayReel{
		Period: sum.Period, Minutes: sum.Minutes, DailyMinutes: a.DailyAverageListenTimeInMinutes,
		Songs: sum.Songs, Artists: sum.Artists, Albums: sum.Albums,
		Playlist: sum.Playlist, Months: sum.ByMonth, Run: replayRun(sum.ByMonth),
		Genres: s.entries(r.Resources, n.Views[applemusic.ReplayTopGenres].Data, ReplayGenres, 0),
		Moods:  []string{}, Streak: replayStreak(a.ListeningStreaks, s.e.Now().Location()),
		MilestoneCount: a.AchievedMilestoneCount, Milestones: milestoneList(r.Resources, n.Rel("highest-milestones")),
		Comparison: sum.Comparison,
		FetchedAt:  min(sum.FetchedAt, info.FetchedAt), Stale: sum.Stale || info.Stale,
	}
	if sum.Compared != nil && sum.Compared.Kind == ReplayYear && sum.Compared.Year == year-1 {
		reel.PriorMinutes = sum.Compared.Minutes
	}
	if len(reel.Genres) > 5 {
		reel.Genres = reel.Genres[:5]
	}
	for _, t := range a.EditorialTags {
		if t.Tag != "" {
			reel.Moods = append(reel.Moods, t.Tag)
		}
	}
	reel.Artist = s.reelArtist(r.Resources, n)
	if e, attrs, ok := s.reelTop(r.Resources, n, applemusic.ReplayTopSongs, ReplaySongs); ok {
		reel.Song = &ReplayReelSong{Entry: e}
		if attrs.PeakMonth >= 1 && attrs.PeakMonth <= 12 {
			reel.Song.PeakMonth = attrs.PeakMonth
		}
	}
	if e, _, ok := s.reelTop(r.Resources, n, applemusic.ReplayTopAlbums, ReplayAlbums); ok {
		reel.Album = &ReplayReelAlbum{Entry: e}
		if sn, ok := r.Resources.Get(n.Views[applemusic.ReplayTopAlbums].Data[0]); ok {
			for _, song := range r.Resources.Resolve(sn.Rel("top-song")) {
				if it, ok := s.e.m.amItem(song); ok {
					reel.Album.TopSong = &it
					break
				}
			}
		}
	}
	return reel, nil
}

// reelTop is the number one of view with its summary's attributes.
func (s *ReplayService) reelTop(res applemusic.Resources, n applemusic.Node, view, kind string) (ReplayEntry, applemusic.ReplayEntryAttributes, bool) {
	var a applemusic.ReplayEntryAttributes
	refs := n.Views[view].Data
	if len(refs) == 0 {
		return ReplayEntry{}, a, false
	}
	e := s.entries(res, refs[:1], kind, 0)
	if len(e) == 0 {
		return ReplayEntry{}, a, false
	}
	sn, _ := res.Get(refs[0])
	_ = sn.Attrs(&a)
	return e[0], a, true
}

// reelArtist is the year's number one artist with its extras.
func (s *ReplayService) reelArtist(res applemusic.Resources, n applemusic.Node) *ReplayReelArtist {
	e, a, ok := s.reelTop(res, n, applemusic.ReplayTopArtists, ReplayArtists)
	if !ok {
		return nil
	}
	out := &ReplayReelArtist{Entry: e, FirstYear: a.FirstListenYear, ListenerYears: []int{}}
	for _, h := range n.Views[applemusic.ReplayTopArtists].ReplayHighlights() {
		switch h.Kind {
		case ReplayHighlightDiscovery:
			out.Highlight = h.Kind
		case ReplayHighlightLoyalty, ReplayHighlightThrowback:
			out.Highlight, out.HighlightYear = h.Kind, h.PastYear
		default:
			continue
		}
		break
	}
	for _, tier := range replayListenerTops {
		if !slices.Contains(a.InsightKinds, tier.kind) {
			continue
		}
		out.ListenerTop = tier.top
		for _, h := range a.InsightHistory {
			if h.Kind == tier.kind {
				out.ListenerYears = append(out.ListenerYears, h.AchievedYears...)
			}
		}
		slices.Sort(out.ListenerYears)
		out.ListenerYears = slices.Compact(out.ListenerYears)
		break
	}
	if all, _, ok := s.reelTop(res, n, applemusic.ReplayAllTimeTopArtists, ReplayArtists); ok && all.Item.ID == e.Item.ID {
		out.AllTime = true
	}
	return out
}

// replayRun is the longest run of consecutive months one artist (by
// catalog ID) led, two months or more; the earliest of equal runs. nil
// when there is none.
func replayRun(months []ReplayMonthTop) *ReplayRun {
	var best *ReplayRun
	for i := 0; i < len(months); {
		j := i
		for j+1 < len(months) && months[j+1].Month == months[j].Month+1 &&
			months[i].Artist != nil && months[j+1].Artist != nil && months[j+1].Artist.ID == months[i].Artist.ID {
			j++
		}
		if j > i && (best == nil || months[j].Month-months[i].Month > best.To-best.From) {
			best = &ReplayRun{Artist: *months[i].Artist, From: months[i].Month, To: months[j].Month}
		}
		i = j + 1
	}
	return best
}

// replayStreak is the longest of Apple's listening streaks, the latest of
// equal ones, with its days' starts in loc. nil when there is none.
func replayStreak(streaks []applemusic.ReplayStreak, loc *time.Location) *ReplayStreak {
	var best *ReplayStreak
	for _, st := range streaks {
		from, err1 := time.ParseInLocation(time.DateOnly, strings.TrimSpace(st.StartDate), loc)
		to, err2 := time.ParseInLocation(time.DateOnly, strings.TrimSpace(st.EndDate), loc)
		if err1 != nil || err2 != nil || st.LengthInDays <= 0 {
			continue
		}
		if best == nil || st.LengthInDays > best.Days || st.LengthInDays == best.Days && from.UnixMilli() > best.From {
			best = &ReplayStreak{Days: st.LengthInDays, From: from.UnixMilli(), To: to.UnixMilli()}
		}
	}
	return best
}

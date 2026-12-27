package replay

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

func has(calls []string, want string) bool { return slices.Contains(calls, want) }

// rows is how many places the list named label shows.
func rows(t *testing.T, r *rig, label string) int {
	t.Helper()
	tr := access.Read(t, r.tt.Tester)
	list, ok := tr.Find(ui.RoleList, label)
	if !ok {
		t.Fatalf("no list %q:\n%s", label, tr.Dump())
	}
	return len(tr.Children(list))
}

func TestPeriodsAreRead(t *testing.T) {
	cases := map[string]period{
		"all-time":      {kind: services.ReplayAllTime},
		"year-2025":     {kind: services.ReplayYear, year: 2025},
		"month-2025-11": {kind: services.ReplayMonth, year: 2025, month: 11},
		"":              {},
		"year-":         {},
		"year-02025":    {},
		"month-2025-13": {},
		"month-2025":    {},
		"week-2025-1":   {},
	}
	for id, want := range cases {
		if got := parsePeriod(id); got != want {
			t.Errorf("parsePeriod(%q) = %+v, want %+v", id, got, want)
		}
		if want.kind != "" && want.id() != id {
			t.Errorf("%+v.id() = %q, want %q", want, want.id(), id)
		}
	}
}

func TestTheDefaultPeriodIsTheNewestYear(t *testing.T) {
	if got := defaultPeriod(index()); got != (period{kind: services.ReplayYear, year: 2025}) {
		t.Errorf("default %+v", got)
	}
	only := services.ReplayIndex{Periods: []services.ReplayPeriod{{ID: "all-time", Kind: services.ReplayAllTime}}}
	if got := defaultPeriod(only); got.kind != services.ReplayAllTime {
		t.Errorf("default with All Time alone %+v", got)
	}
	if got := defaultPeriod(services.ReplayIndex{}); got.kind != "" {
		t.Errorf("default of nothing %+v", got)
	}
}

func TestMovesAreSaidInWords(t *testing.T) {
	for m, want := range map[services.ReplayMove]string{
		{Kind: services.ReplayMoveUp, By: 3}:   "up 3 places",
		{Kind: services.ReplayMoveUp, By: 1}:   "up 1 place",
		{Kind: services.ReplayMoveDown, By: 2}: "down 2 places",
		{Kind: services.ReplayMoveSame}:        "same place",
		{Kind: services.ReplayMoveNew}:         "new",
		{}:                                     "",
	} {
		if got := moveSpoken(m); got != want {
			t.Errorf("moveSpoken(%+v) = %q, want %q", m, got, want)
		}
	}
}

func TestValuesAreMinutesOrPlays(t *testing.T) {
	if got := valueText(services.ReplayEntry{Minutes: 4120, Plays: 9}); got != "4,120 min" {
		t.Errorf("minutes: %q", got)
	}
	if got := valueText(services.ReplayEntry{Plays: 212}); got != "212 plays" {
		t.Errorf("plays: %q", got)
	}
	if got := valueText(services.ReplayEntry{Plays: 1}); got != "1 play" {
		t.Errorf("one play: %q", got)
	}
	if got := valueText(services.ReplayEntry{}); got != "" {
		t.Errorf("nothing: %q", got)
	}
}

// zoneChild names the child process TestAMilestoneIsReachedOnAppleSDayInEveryZone
// runs itself in.
const zoneChild = "SONA_REPLAY_ZONE_CHILD"

// Apple's date is a day at midnight UTC: no zone may move it to the day before.
// The test runs again in a child process running it alone, which puts the
// local zone eight hours west: writing time.Local here would race the
// goroutines earlier tests leave running (timers, workers), which read it.
func TestAMilestoneIsReachedOnAppleSDayInEveryZone(t *testing.T) {
	if os.Getenv(zoneChild) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestAMilestoneIsReachedOnAppleSDayInEveryZone$", "-test.count=1")
		cmd.Env = append(os.Environ(), zoneChild+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("in a zone eight hours west: %v\n%s", err, out)
		}
		return
	}
	time.Local = time.FixedZone("west", -8*3600)
	m := services.ReplayMilestone{Reached: utc(2025, time.August, 18)}
	got, exact := reachedText(m, services.ReplayPeriod{Kind: services.ReplayYear}, 0)
	if got != "Reached Aug 18" || exact != "Monday, August 18, 2025" {
		t.Errorf("%q, %q", got, exact)
	}
	if got, _ := reachedText(services.ReplayMilestone{InProgress: true}, services.ReplayPeriod{}, 0); got != "In progress" {
		t.Errorf("in progress: %q", got)
	}
	if got, _ := reachedText(m, services.ReplayPeriod{Kind: services.ReplayAllTime}, 0); got != "Reached Aug 18, 2025" {
		t.Errorf("all time carries its year: %q", got)
	}
}

// A milestone under way says what is left of it, and only the next of each
// kind shows.
func TestAMilestoneUnderWaySaysWhatIsLeft(t *testing.T) {
	year := services.ReplaySummary{Period: services.ReplayPeriod{Kind: services.ReplayYear}, Minutes: 42340, Songs: 900}
	next := services.ReplayMilestone{Kind: services.ReplayMilestoneMinutes, Value: 50000, InProgress: true}
	if got, _ := reachedText(next, year.Period, milestoneHave(next, year)); got != "7,660 to go" {
		t.Errorf("under way: %q", got)
	}
	// A month's totals are its own, so nothing is worked out for it.
	month := year
	month.Period.Kind = services.ReplayMonth
	if got, _ := reachedText(next, month.Period, milestoneHave(next, month)); got != "In progress" {
		t.Errorf("a month: %q", got)
	}
	list := []services.ReplayMilestone{
		{ID: "a", Kind: services.ReplayMilestoneMinutes, Value: 25000, Reached: 1},
		{ID: "b", Kind: services.ReplayMilestoneMinutes, Value: 75000, InProgress: true},
		next,
		{ID: "c", Kind: services.ReplayMilestoneSongs, Value: 1000, InProgress: true},
	}
	got := shownMilestones(list)
	if len(got) != 3 || got[0].ID != "a" || got[1].Value != 50000 || got[2].ID != "c" {
		t.Errorf("shown = %+v", got)
	}
}

func TestMilestonesNameTheirKind(t *testing.T) {
	for m, want := range map[services.ReplayMilestone]string{
		{Kind: services.ReplayMilestoneMinutes, Value: 10000}: "10,000 minutes",
		{Kind: services.ReplayMilestoneArtists, Value: 250}:   "250 artists",
		{Kind: services.ReplayMilestoneSongs, Value: 1000}:    "1,000 songs",
	} {
		if got := milestoneText(m); got != want {
			t.Errorf("milestoneText(%+v) = %q, want %q", m, got, want)
		}
	}
}

func TestTheRouteWithNoPeriodOpensTheNewestYear(t *testing.T) {
	r := newRig(t, "/replay", 1132, 1000)
	r.until("the statement", "52,340 minutes", "of music in 2025", "1,512 songs · 402 artists · 118 albums · 30 genres", "Top Artists")
	if !has(r.api.seen(), "summary year-2025") {
		t.Errorf("asked %q", r.api.seen())
	}
}

func TestTheStatementsOfAllTimeAndAMonth(t *testing.T) {
	r := newRig(t, "/replay?period=all-time", 1132, 1000)
	r.until("All Time", "120,431 minutes", "of music since 2017", "6,420 songs · 1,210 artists · 640 albums", "Top Artists")
	if r.tt.HasText("By Month") || r.tt.HasText("Top Genres") {
		t.Errorf("All Time shows what it has none of: %q", r.tt.Texts())
	}
	m := newRig(t, "/replay?period=month-2025-10", 1132, 1000)
	m.until("October", "4,100 minutes", "of music in October 2025", "210 songs · 64 artists · 31 albums", "Top Songs")
	if m.tt.HasText("Shuffle") || m.tt.HasText("By Month") {
		t.Errorf("a month has no playlist or ledger: %q", m.tt.Texts())
	}
}

func TestAYearInProgressSaysSoFar(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000, withAPI(func(f *fakeAPI) { f.idx.YearEnded = false }))
	r.until("so far", "of music in 2025 so far", "Year So Far")
}

func TestChoosingAPeriodChangesTheRouteAndBackReturns(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000)
	r.until("2025", "Top Artists")
	r.click("2024")
	if got := r.router.Location(); got != "/replay?period=year-2024" {
		t.Fatalf("route %q", got)
	}
	r.until("2024", "of music in 2024")
	if !has(r.api.seen(), "summary year-2024") {
		t.Errorf("asked %q", r.api.seen())
	}
	r.click("All Time")
	if got := r.router.Location(); got != "/replay?period=all-time" {
		t.Errorf("route %q", got)
	}
	r.until("All Time", "of music since 2017")
	r.router.Back()
	r.tt.Drain()
	if got := r.router.Location(); got != "/replay?period=year-2024" {
		t.Errorf("back went to %q", got)
	}
	r.until("2024 again", "of music in 2024")
}

func TestChoosingAMonthOpensItAndTheWholeYearReturns(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000)
	r.until("the months", "Top Artists", "Oct")
	r.click("Oct")
	if got := r.router.Location(); got != "/replay?period=month-2025-10" {
		t.Fatalf("route %q", got)
	}
	r.until("October", "of music in October 2025")
	r.click("Whole Year")
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("route %q", got)
	}
}

func TestAMonthWithANoteIsDisabledAndWhereItIsOpenedTheNoteIsSaid(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000)
	r.until("the months", "Top Artists", "Nov")
	tr := access.Read(t, r.tt.Tester)
	for _, m := range []string{"Nov", "Dec"} {
		tab, ok := tr.Find(ui.RoleTab, m)
		if !ok || !tab.Has(access.Disabled) {
			t.Errorf("tab %s: %+v\n%s", m, tab, tr.Dump())
		}
	}
	if tab, ok := tr.Find(ui.RoleTab, "Oct"); !ok || tab.Has(access.Disabled) {
		t.Errorf("Oct is disabled: %+v", tab)
	}
	n := newRig(t, "/replay?period=month-2025-11", 1132, 700)
	n.until("the note", "No Replay for November 2025", "November Replay is still in progress. Check back in early December.")
	if n.tt.HasText("Replay playlist") || n.tt.HasText("Top Artists") {
		t.Errorf("a month with a note shows more: %q", n.tt.Texts())
	}
	// Opened all the same, the disabled month is still the chosen one. The
	// months are a query of their own, which may land after the note.
	n.until("the months", "Nov")
	nt := access.Read(t, n.tt.Tester)
	if tab, ok := nt.Find(ui.RoleTab, "Nov"); !ok || !tab.Has(access.Checked) && !tab.Has(access.Selected) {
		t.Errorf("the month opened is not the chosen tab: %+v\n%s", tab, nt.Dump())
	}
}

func TestAPeriodAppleHasNoReplayForSaysSoAndTheSwitcherKeepsWorking(t *testing.T) {
	r := newRig(t, "/replay?period=year-2010", 1132, 700)
	r.until("not found", "No Replay for 2010", "Apple Music has no Replay to show for this period.")
	tr := access.Read(t, r.tt.Tester)
	if tab, ok := tr.Find(ui.RoleTab, "2010"); !ok || !tab.Has(access.Selected|access.Checked) && !tab.Has(access.Checked) {
		t.Errorf("the switcher does not say where the page is: %+v", tab)
	}
	r.click("2025")
	r.until("2025", "of music in 2025")
}

func TestShowAllOpensTheRestAndShowFewerClosesIt(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000)
	r.until("the charts", "Top Artists", "Show all 20")
	if got := rows(t, r, "Top Artists"); got != chartPlaces {
		t.Fatalf("%d places before Show all", got)
	}
	r.click("Show all 20")
	r.until("the rest", "Show fewer")
	r.tt.Until("every place", func() bool { return rows(t, r, "Top Artists") == 20 })
	if !has(r.api.seen(), "more year-2025 top-artists 12") {
		t.Errorf("asked %q", r.api.seen())
	}
	r.click("Show fewer")
	if got := rows(t, r, "Top Artists"); got != chartPlaces {
		t.Errorf("%d places after Show fewer", got)
	}
	// Open again: what was loaded stays, nothing is asked twice.
	r.click("Show all 20")
	if got := rows(t, r, "Top Artists"); got != 20 {
		t.Errorf("%d places the second time", got)
	}
	n := 0
	for _, c := range r.api.seen() {
		if c == "more year-2025 top-artists 12" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the second page was asked for %d times", n)
	}
}

func TestShowAllLoadsEveryFurtherPageOfALongChart(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1500)
	r.until("the charts", "Show all 100")
	r.click("Show all 100")
	r.tt.Until("all hundred", func() bool { return rows(t, r, "Top Songs") == 100 })
	calls := r.api.seen()
	if !has(calls, "more year-2025 top-songs 10") || !has(calls, "more year-2025 top-songs 55") {
		t.Errorf("asked %q", calls)
	}
}

// Two song columns split every place in half, so they hold their ten while
// the rest of the chart loads: a page landing would move places from the
// right column to the left.
func TestTwoSongColumnsHoldTheirTenUntilTheChartHasLoaded(t *testing.T) {
	release := make(chan struct{})
	r := newRig(t, "/replay?period=year-2025", 1132, 1500, withAPI(func(f *fakeAPI) { f.moreHold = release }))
	r.until("the charts", "Show all 100")
	r.click("Show all 100")
	r.tt.Until("the second page asked for", func() bool { return has(r.api.seen(), "more year-2025 top-songs 55") })
	r.tt.Frame()
	if got := rows(t, r, "Top Songs"); got != chartPlaces {
		t.Errorf("%d places while the chart loads", got)
	}
	close(release)
	r.tt.Until("all hundred", func() bool { return rows(t, r, "Top Songs") == 100 })
}

// Three cover tiles a row would leave the tenth alone on the last: the closed
// chart shows nine, and Show all brings the rest.
func TestTilesThreeARowShowNineClosed(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 720, 1500)
	r.until("the charts", "Top Albums", "Show all 15")
	r.tt.Frame()
	if got := rows(t, r, "Top Albums"); got != 9 {
		t.Errorf("%d tiles closed at three a row", got)
	}
	w := newRig(t, "/replay?period=year-2025", 1132, 1500)
	w.until("the charts", "Top Albums", "Show all 15")
	if got := rows(t, w, "Top Albums"); got != chartPlaces {
		t.Errorf("%d tiles closed at five a row", got)
	}
}

func TestAFailureLoadingMoreIsSaidInTheChartWithRetry(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1500, withAPI(func(f *fakeAPI) { f.moreErr = errors.New("down") }))
	r.until("the charts", "Show all 20")
	r.click("Show all 20")
	r.until("the error", "Couldn't load the rest of this chart", "Try again")
	if got := rows(t, r, "Top Artists"); got != 12 {
		t.Errorf("the places already loaded went: %d", got)
	}
	r.api.mu.Lock()
	r.api.moreErr = nil
	r.api.mu.Unlock()
	r.click("Try again")
	r.tt.Until("the rest", func() bool { return rows(t, r, "Top Artists") == 20 })
}

func TestSignedOutSaysReplayNeedsAppleMusic(t *testing.T) {
	r := newRig(t, "/replay", 1132, 600, withAuth(services.AuthStatus{State: "signed_out"}))
	r.until("the band", "Replay needs Apple Music", "Sign in")
	if has(r.api.seen(), "index") {
		t.Errorf("a signed-out page asked Apple: %q", r.api.seen())
	}
}

func TestLoadingShowsTheLayoutAndTheSwitcherStaysUsable(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 900, withAPI(func(f *fakeAPI) { f.hold = make(chan struct{}) }))
	r.until("the switcher", "2024")
	tr := access.Read(t, r.tt.Tester)
	if _, ok := tr.Find(ui.RoleStatus, "Loading"); !ok {
		t.Errorf("no loading status:\n%s", tr.Dump())
	}
	r.click("2023")
	if got := r.router.Location(); got != "/replay?period=year-2023" {
		t.Errorf("route %q", got)
	}
}

func TestAFailureIsSaidInTheBlockWithRetry(t *testing.T) {
	r := newRig(t, "/replay", 1132, 600, withAPI(func(f *fakeAPI) { f.errs["year-2025"] = errors.New("down") }))
	r.until("the error", "Couldn't load this Replay")
	r.api.mu.Lock()
	delete(r.api.errs, "year-2025")
	r.api.mu.Unlock()
	r.click("Try again")
	r.until("the page", "Top Artists")
}

func TestTheIndexFailingIsSaidAndOfflineWithNoCopyHasNothingToRetry(t *testing.T) {
	r := newRig(t, "/replay", 1132, 600, withAPI(func(f *fakeAPI) { f.idxErr = errors.New("down") }))
	r.until("the error", "Couldn't load Replay")
	o := newRig(t, "/replay", 1132, 600,
		withAPI(func(f *fakeAPI) { f.idxErr = errors.New("down") }),
		withAuth(services.AuthStatus{State: "signed_in", Offline: true}))
	o.until("offline", "No Replay while offline", "Sona reads it from Apple Music as soon as it reconnects.")
	if o.tt.HasText("Try again") {
		t.Error("offline offers a retry")
	}
}

func TestAnAccountWithNoReplayYetSaysSoPlainly(t *testing.T) {
	r := newRig(t, "/replay", 1132, 600, withAPI(func(f *fakeAPI) { f.idx = services.ReplayIndex{} }))
	r.until("the empty state", "No Replay yet", "Apple Music builds Replay from what you play. Once it has enough of your listening, your years appear here.")
	if r.tt.HasText("%") {
		t.Errorf("an invented percentage: %q", r.tt.Texts())
	}
}

func TestAStaleCopySaysHowOldItIs(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000, withAPI(func(f *fakeAPI) {
		s := f.sums["year-2025"]
		s.Stale, s.FetchedAt = true, now.Add(-3*time.Hour).UnixMilli()
		f.sums["year-2025"] = s
	}))
	r.until("the age", "Couldn't refresh · from 3 hr. ago")
}

func TestAManyYearsSwitcherIsASelectWhereTheTabsDoNotFit(t *testing.T) {
	many := func(f *fakeAPI) {
		for y := 2022; y >= 2012; y-- {
			f.idx.Periods = append(f.idx.Periods, services.ReplayPeriod{ID: yearID(y), Kind: services.ReplayYear, Name: fmt.Sprint(y), Year: y})
		}
	}
	wide := newRig(t, "/replay?period=year-2025", 1400, 600, withAPI(many))
	wide.until("tabs", "Top Artists")
	if _, ok := access.Read(t, wide.tt.Tester).Find(ui.RoleTab, "2012"); !ok {
		t.Error("the wide window has no year tabs")
	}
	narrow := newRig(t, "/replay?period=year-2025", 900, 600, withAPI(many))
	narrow.until("select", "Top Artists")
	tr := access.Read(t, narrow.tt.Tester)
	if _, ok := tr.Find(ui.RoleTab, "2012"); ok {
		t.Errorf("tabs at half width:\n%s", tr.Dump())
	}
	if len(tr.Labelled(ui.RolePopUpButton, "Period")) == 0 {
		t.Fatalf("no period select:\n%s", tr.Dump())
	}
	narrow.click("Period")
	narrow.click("2024")
	if got := narrow.router.Location(); got != "/replay?period=year-2024" {
		t.Errorf("route %q", got)
	}
}

func TestTheBandIsWashedInThePlaylistElseAMonthsNumberOneAlbum(t *testing.T) {
	y := yearSummary()
	if w := washOf(y); w == nil || w.ID != y.Playlist.ID {
		t.Errorf("a year's wash: %+v", w)
	}
	m := monthSummary()
	if w := washOf(m); w != nil {
		t.Errorf("a month with no album chart is washed in %q", w.ID)
	}
	m.Charts = append(m.Charts, services.ReplayChart{View: "top-albums", Kind: services.ReplayAlbums, Entries: entries(1, 3, albumItem, 500, 0)})
	if w := washOf(m); w == nil || w.ID != "al1" {
		t.Errorf("a month's wash: %+v", w)
	}
}

func TestAStatementWithNoMinutesLeadsWithThePeriod(t *testing.T) {
	s := yearSummary()
	s.Minutes = 0
	big, what, line := statementLines(s, index())
	if big != "2025" || what != "" || line != "1,512 songs · 402 artists · 118 albums · 30 genres" {
		t.Errorf("got %q, %q, %q", big, what, line)
	}
	a := allTimeSummary()
	a.FirstYear = 0
	if _, what, _ := statementLines(a, index()); what != "of music over all time" {
		t.Errorf("All Time with no first year: %q", what)
	}
}

// Top Playlists and Top Stations share a row on a wide window and stack on a
// narrow one; either way each is its own named list.
func TestPlaylistsAndStationsArePairedWhenWide(t *testing.T) {
	for _, w := range []int{1132, 720} {
		r := newRig(t, "/replay?period=year-2025", w, 3000)
		r.until("the pair", "Top Playlists", "Top Stations")
		if got := rows(t, r, "Top Playlists"); got != 3 {
			t.Errorf("%d wide: %d playlists", w, got)
		}
		if got := rows(t, r, "Top Stations"); got != 2 {
			t.Errorf("%d wide: %d stations", w, got)
		}
	}
}

// Where an entry could not be shown, Apple's list stands past the places
// shown: the next page is asked from there, or the entry would repeat.
func TestShowAllAsksFromApplesPositionNotFromTheCountShown(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000, withAPI(func(f *fakeAPI) {
		s := f.sums["year-2025"]
		s.Charts = slices.Clone(s.Charts)
		s.Charts[0].NextOffset = 13 // twelve shown, one dropped before them
		f.sums["year-2025"] = s
	}))
	r.until("the charts", "Top Artists", "Show all 20")
	r.click("Show all 20")
	r.tt.Until("every place", func() bool { return rows(t, r, "Top Artists") == 20 })
	if calls := r.api.seen(); !has(calls, "more year-2025 top-artists 13") || has(calls, "more year-2025 top-artists 12") {
		t.Errorf("asked %q", calls)
	}
}

// A summary read again resets an open chart; it carries on loading the rest
// instead of showing "Loading more" for good.
func TestAnOpenChartCarriesOnLoadingWhenItsSummaryIsReadAgain(t *testing.T) {
	release := make(chan struct{})
	r := newRig(t, "/replay?period=year-2025", 1132, 1500, withAPI(func(f *fakeAPI) {
		f.moreHold = release
		// The first answer is the page held back behind; the chart asked
		// again from the summary's ten is given all the rest at once.
		f.pages["year-2025|top-songs"] = []services.ReplayChartPage{
			{Entries: entries(11, 45, songItem, 0, 150), Next: true, NextOffset: 55},
			{Entries: entries(11, 90, songItem, 0, 150), NextOffset: 100},
		}
	}))
	r.until("the charts", "Show all 100")
	r.click("Show all 100")
	r.tt.Until("the second page asked for", func() bool { return has(r.api.seen(), "more year-2025 top-songs 55") })
	r.api.mu.Lock()
	s := r.api.sums["year-2025"]
	s.FetchedAt++
	r.api.sums["year-2025"] = s
	r.api.mu.Unlock()
	r.h.Env.Queries.Invalidate(keySummary("year-2025"))
	r.tt.Until("the chart asked for its rest again", func() bool {
		n := 0
		for _, c := range r.api.seen() {
			if c == "more year-2025 top-songs 10" {
				n++
			}
		}
		return n == 2
	})
	close(release)
	r.tt.Until("all hundred", func() bool { return rows(t, r, "Top Songs") == 100 })
}

// A page that lands after its period was left neither shows nor asks for the
// one after it.
func TestALeftPeriodsPagesStopLoading(t *testing.T) {
	release := make(chan struct{})
	r := newRig(t, "/replay?period=year-2025", 1132, 1500, withAPI(func(f *fakeAPI) {
		f.moreHold = release
		f.pages["year-2025|top-songs"][1].Next = true
	}))
	r.until("the charts", "Show all 100")
	r.click("Show all 100")
	r.tt.Until("the second page asked for", func() bool { return has(r.api.seen(), "more year-2025 top-songs 55") })
	r.click("2024")
	r.until("2024", "of music in 2024")
	close(release)
	time.Sleep(100 * time.Millisecond)
	r.tt.Drain()
	if calls := r.api.seen(); has(calls, "more year-2025 top-songs 100") {
		t.Errorf("the left period went on loading: %q", calls)
	}
}

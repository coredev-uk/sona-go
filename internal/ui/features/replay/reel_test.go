package replay

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

const reelRoute2025 = "/replay?period=year-2025&reel=1"

// reelRig is the 2025 reel over its page, on its first slide.
func reelRig(t *testing.T, w, h int, opts ...rigOpt) *rig {
	t.Helper()
	r := newRig(t, reelRoute2025, w, h, opts...)
	r.tt.SetFocused(true)
	r.until("the reel", "143 minutes a day.")
	return r
}

// at is the slide shown, by its kind.
func (r *rig) at() slideKind {
	d := &r.r.reel
	if len(d.slides) == 0 {
		return -1
	}
	return d.slides[d.at]
}

// after lets d of the tester's clock go by and draws a frame.
func (r *rig) after(d time.Duration) {
	r.tt.Advance(d)
	r.tt.Frame()
}

func (r *rig) key(k ui.Key) {
	r.tt.Key(0, k)
	r.tt.Frame()
}

// wake moves the pointer, which brings the strip.
func (r *rig) wake() {
	r.tt.Move(10, 300)
	r.tt.Frame()
	r.tt.Move(12, 302)
	r.tt.Frame()
}

func reducedMotion(t *testing.T) {
	theme.SetReducedMotion(true)
	t.Cleanup(func() { theme.SetReducedMotion(false) })
}

var allSlides = []slideKind{slideYear, slideArtist, slideMonths, slideSong, slideAlbum, slideGenres, slideRun, slideCompare, slideThree}

func TestReelSlidesTellOnlyWhatAppleGave(t *testing.T) {
	full := yearReel()
	if got := slidesOf(full); !slices.Equal(got, allSlides) {
		t.Fatalf("a full reel: %v", got)
	}
	some := full
	some.Song, some.Streak, some.Milestones, some.MilestoneCount, some.Comparison = nil, nil, nil, 0, nil
	if got, want := slidesOf(some), []slideKind{slideYear, slideArtist, slideMonths, slideAlbum, slideGenres, slideThree}; !slices.Equal(got, want) {
		t.Errorf("no song, run, milestones or comparison: %v, want %v", got, want)
	}
	runOnly := full
	runOnly.Milestones, runOnly.MilestoneCount = nil, 0
	if !slices.Contains(slidesOf(runOnly), slideRun) {
		t.Error("the run of days stands alone")
	}
	milestonesOnly := full
	milestonesOnly.Streak = nil
	if !slices.Contains(slidesOf(milestonesOnly), slideRun) {
		t.Error("the milestones stand alone")
	}
	if got := slidesOf(services.ReplayReel{Period: full.Period}); len(got) != 0 {
		t.Errorf("a reel with nothing to tell has slides %v", got)
	}
}

// The top artist's line follows what Apple says, in order: the listener
// tier, loyalty or a return, discovery, else since when.
func TestReelArtistNoteFollowsApplesOrder(t *testing.T) {
	cases := []struct {
		a    services.ReplayReelArtist
		want string
	}{
		{services.ReplayReelArtist{ListenerTop: 100, ListenerYears: []int{2025}, Highlight: services.ReplayHighlightLoyalty, HighlightYear: 2021, FirstYear: 2019}, "Among their top 100 listeners."},
		{services.ReplayReelArtist{ListenerTop: 1000, ListenerYears: []int{2023, 2025}}, "Among their top 1,000 listeners in 2023 and 2025."},
		{services.ReplayReelArtist{Highlight: services.ReplayHighlightLoyalty, HighlightYear: 2021, FirstYear: 2019}, "A top artist of yours since 2021."},
		{services.ReplayReelArtist{Highlight: services.ReplayHighlightThrowback, HighlightYear: 2021, FirstYear: 2019}, "Back among your top artists for the first time since 2021."},
		{services.ReplayReelArtist{Highlight: services.ReplayHighlightThrowback, FirstYear: 2019}, "Back among your top artists."},
		{services.ReplayReelArtist{Highlight: services.ReplayHighlightDiscovery, FirstYear: 2025}, "New to you this year."},
		{services.ReplayReelArtist{Highlight: services.ReplayHighlightLoyalty, FirstYear: 2019}, "You've listened since 2019."},
		{services.ReplayReelArtist{FirstYear: 2019}, "You've listened since 2019."},
		{services.ReplayReelArtist{}, ""},
	}
	for _, tc := range cases {
		if got := artistNote(tc.a); got != tc.want {
			t.Errorf("artistNote(%+v) = %q, want %q", tc.a, got, tc.want)
		}
	}
}

func texts(lines []reelLine) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.text
	}
	return out
}

func TestReelSaysItsFactsInPlainSentences(t *testing.T) {
	rl := yearReel()
	if got, want := texts(yearLines(rl)), []string{"2025", "52,340 minutes of music.", "143 minutes a day.", "8,210 minutes more than in 2024."}; !slices.Equal(got, want) {
		t.Errorf("the year: %q", got)
	}
	less := rl
	less.PriorMinutes = 60000
	if got := texts(yearLines(less))[3]; got != "7,660 minutes fewer than in 2024." {
		t.Errorf("fewer: %q", got)
	}
	art := artistItem(1).Name
	if got, want := texts(artistLines(*rl.Artist)), []string{art, "Your top artist: 4,120 minutes.", "A top artist of yours since 2021.", "Also your top artist of all time."}; !slices.Equal(got, want) {
		t.Errorf("the artist: %q", got)
	}
	song := songItem(2)
	if got, want := texts(songLines(*rl.Song)), []string{song.Name, song.Subtitle, "Your top song: 212 plays.", "Most of them in July."}; !slices.Equal(got, want) {
		t.Errorf("the song: %q", got)
	}
	album := albumItem(3)
	if got, want := texts(albumLines(*rl.Album)), []string{album.Name, album.Subtitle, "Your top album: 2,400 minutes.", "Its top song: " + songItem(3).Name + "."}; !slices.Equal(got, want) {
		t.Errorf("the album: %q", got)
	}
	if got := runLine(rl); got != art+" led 5 months, January to May." {
		t.Errorf("the run of months: %q", got)
	}
	if got := moodsLine(rl.Moods); got != "Mostly party and chill." {
		t.Errorf("the moods: %q", got)
	}
	run := texts(runLines(rl))
	if len(run) != 3 || run[0] != "20 days" || !strings.HasPrefix(run[1], "Your longest run without a day off, ") || !strings.Contains(run[1], "March") ||
		run[2] != "7 milestones reached: 50,000 minutes, 1,000 songs, and 250 artists." {
		t.Errorf("the run of days and the milestones: %q", run)
	}
	alone := rl
	alone.Streak = nil
	if got := texts(runLines(alone)); len(got) != 1 || got[0] != run[2] {
		t.Errorf("the milestones alone: %q", got)
	}
	for _, s := range append(slideSay(slideThree, rl), slideSay(slideCompare, rl)...) {
		if strings.Contains(s, "!") {
			t.Errorf("an exclamation: %q", s)
		}
	}
}

func TestReelAdvancesEverySevenSecondsAndStopsOnTheLast(t *testing.T) {
	r := reelRig(t, 1280, 720)
	if r.at() != slideYear {
		t.Fatalf("opens on %v", r.at())
	}
	r.after(slideFor - time.Second)
	if r.at() != slideYear {
		t.Fatalf("moved on after 6 s: %v", r.at())
	}
	for i := 1; i < len(allSlides); i++ {
		r.after(time.Second)
		if r.at() != allSlides[i] {
			t.Fatalf("after %d × 7 s: %v, want %v", i, r.at(), allSlides[i])
		}
		r.after(slideFor - time.Second)
	}
	r.after(time.Second)
	r.after(slideFor * 3)
	if r.at() != slideThree {
		t.Errorf("the deck went on from its last slide: %v", r.at())
	}
	r.until("the last slide", "Play Replay 2025", "See the charts", "Watch again")
	if got := r.rec.all(); len(got) != 0 {
		t.Errorf("the reel played %q by itself", got)
	}
}

// A slide whose fact is missing is left out, and the count says so.
func TestReelLeavesOutAMissingFactAndCountsIt(t *testing.T) {
	r := reelRig(t, 1280, 720, withAPI(func(f *fakeAPI) {
		rl := yearReel()
		rl.Song = nil
		f.reels[2025] = rl
	}))
	r.wake()
	r.until("the strip", "1 of 8")
	tr := access.Read(t, r.tt.Tester)
	tr.MustFind(t, ui.RoleText, "Slide 1 of 8")
	r.key(ui.KeyRight)
	r.key(ui.KeyRight)
	r.key(ui.KeyRight)
	if r.at() != slideAlbum {
		t.Errorf("the fourth slide is %v, want the album (no song)", r.at())
	}
	r.until("the count", "4 of 8")
}

func TestReelKeysMovePauseRestartAndLeave(t *testing.T) {
	r := reelRig(t, 1280, 720)
	r.key(ui.KeyRight)
	if r.at() != slideArtist {
		t.Fatalf("Right: %v", r.at())
	}
	r.until("the artist", "Your top artist: 4,120 minutes.")
	r.key(ui.KeyRight)
	r.key(ui.KeyLeft)
	if r.at() != slideArtist {
		t.Fatalf("Right then Left: %v", r.at())
	}
	r.key(ui.KeySpace)
	if !r.r.reel.paused {
		t.Fatal("Space did not pause")
	}
	r.after(3 * slideFor)
	if r.at() != slideArtist {
		t.Fatalf("a paused deck moved on: %v", r.at())
	}
	r.until("the strip stays while paused", "Play", "2 of 9")
	r.key(ui.KeySpace)
	r.after(slideFor)
	if r.at() != slideMonths {
		t.Fatalf("Space again did not resume: %v", r.at())
	}
	r.key(ui.KeyHome)
	if r.at() != slideYear {
		t.Fatalf("Home: %v", r.at())
	}
	r.key(ui.KeyEscape)
	r.tt.Frame()
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("Escape left the route at %q", got)
	}
	if r.r.reelOpen() || r.tt.HasText("143 minutes a day.") {
		t.Error("the reel is still open")
	}
	r.until("the page", "Top Artists")
	if got := r.rec.all(); len(got) != 0 {
		t.Errorf("keys played %q", got)
	}
}

func TestReelClicksOnTheThirdsMove(t *testing.T) {
	r := reelRig(t, 1280, 720)
	r.tt.ClickAt(1100, 360)
	r.tt.Frame()
	if r.at() != slideArtist {
		t.Fatalf("a click on the right third: %v", r.at())
	}
	r.tt.ClickAt(640, 360)
	r.tt.Frame()
	if r.at() != slideArtist {
		t.Fatalf("a click in the middle moved: %v", r.at())
	}
	// On the words, in the left third: the words take no click.
	r.tt.ClickAt(140, 300)
	r.tt.Frame()
	if r.at() != slideYear {
		t.Fatalf("a click on the left third: %v", r.at())
	}
}

// With reduced motion a slide waits for the visitor: nothing enters, nothing
// counts and the deck does not move on.
func TestReelWithReducedMotionWaitsForTheVisitor(t *testing.T) {
	reducedMotion(t)
	r := reelRig(t, 1280, 720)
	r.until("the final figure at once", "52,340 minutes of music.")
	if r.r.reel.count != nil {
		t.Error("the minutes counted under reduced motion")
	}
	r.after(5 * slideFor)
	if r.at() != slideYear {
		t.Fatalf("moved on by itself: %v", r.at())
	}
	r.key(ui.KeyRight)
	if r.at() != slideArtist {
		t.Errorf("Right: %v", r.at())
	}
}

// The minutes count up once, painted from steps shaped as the slide arrives,
// and then stand as text; coming back to the slide does not count again.
func TestReelMinutesCountUpOnce(t *testing.T) {
	r := reelRig(t, 1280, 720)
	cs := r.r.reel.count
	if cs == nil || len(cs.steps) != countSteps {
		t.Fatal("the minutes did not count")
	}
	if w, _ := cs.steps[0].Size(); w <= 0 || w > cs.w {
		t.Errorf("the first step is %v wide, the count %v", w, cs.w)
	}
	from := r.r.reel.countAt
	r.after(countFor)
	r.until("the figure", "52,340 minutes of music.")
	r.key(ui.KeyRight)
	r.key(ui.KeyLeft)
	r.until("the figure again", "52,340 minutes of music.")
	if r.r.reel.countAt != from {
		t.Error("the figure counted again on coming back")
	}
	r.key(ui.KeyHome)
	if r.r.reel.countAt == from {
		t.Error("starting again did not count again")
	}
}

func TestReelPausesWhileTheWindowIsNotFocused(t *testing.T) {
	r := reelRig(t, 1280, 720)
	// The shell draws a frame as the window's focus changes.
	r.h.Env.Window.SetFocused(false)
	r.tt.Frame()
	r.after(2 * slideFor)
	if r.at() != slideYear {
		t.Fatalf("moved on in an unfocused window: %v", r.at())
	}
	r.h.Env.Window.SetFocused(true)
	r.tt.Frame()
	r.after(slideFor)
	if r.at() != slideArtist {
		t.Errorf("did not go on once focused: %v", r.at())
	}
}

// The strip's play disc plays the slide's item, and only that press plays.
func TestReelStripPlaysTheSlidesItemAndNothingPlaysWithoutIt(t *testing.T) {
	r := reelRig(t, 1280, 720)
	for range 3 {
		r.key(ui.KeyRight)
	}
	if r.at() != slideSong {
		t.Fatalf("on %v", r.at())
	}
	song := songItem(2)
	r.wake()
	r.until("the strip's song", "Play "+song.Name)
	if got := r.rec.all(); len(got) != 0 {
		t.Fatalf("played %q before the press", got)
	}
	r.click("Play " + song.Name)
	if got := r.rec.all(); !slices.Equal(got, []string{"song:" + song.ID}) {
		t.Errorf("the disc played %q", got)
	}
	if r.at() != slideSong || !r.r.reelOpen() {
		t.Error("playing left the slide")
	}
}

// The name in the strip opens its page and leaves the reel: Back returns to
// the page, not the reel.
func TestReelNameOpensItsPageAndLeavesTheReel(t *testing.T) {
	r := reelRig(t, 1280, 720)
	for range 4 {
		r.key(ui.KeyRight)
	}
	album := albumItem(3)
	r.wake()
	r.until("the strip's album", album.Name)
	tr := access.Read(t, r.tt.Tester)
	link := tr.MustFind(t, ui.RoleLink, album.Name)
	_ = link
	r.click(album.Name)
	if got := r.router.Location(); !strings.HasPrefix(got, "/album/") {
		t.Fatalf("the name opened %q", got)
	}
	r.router.Back()
	r.tt.Frame()
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("Back went to %q", got)
	}
}

// The page's button opens the reel in place; closing takes reel off the
// route again, so Back does not reopen it.
func TestReelRouteGainsAndLosesReel(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1280, 1000)
	r.until("the page", "Highlight reel", "Top Artists")
	r.click("Highlight reel")
	if got := r.router.Location(); got != reelRoute2025 {
		t.Fatalf("the button went to %q", got)
	}
	r.until("the reel", "143 minutes a day.")
	for range len(allSlides) - 1 {
		r.key(ui.KeyRight)
	}
	r.until("the last slide", "See the charts")
	r.click("See the charts")
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("See the charts left the route at %q", got)
	}
	r.tt.Frame()
	if r.r.reelOpen() {
		t.Error("the reel is still open")
	}
	m := newRig(t, "/replay?period=month-2025-10", 1280, 1000)
	m.until("a month", "4,100 minutes")
	if m.tt.HasText("Highlight reel") {
		t.Error("a month offers a reel")
	}
	a := newRig(t, "/replay?period=all-time", 1280, 1000)
	a.until("All Time", "120,431 minutes")
	if a.tt.HasText("Highlight reel") {
		t.Error("All Time offers a reel")
	}
}

// Watch again starts the deck over, and the minutes count again.
func TestReelWatchAgainStartsOver(t *testing.T) {
	reducedMotion(t)
	r := reelRig(t, 1280, 720)
	for range len(allSlides) - 1 {
		r.key(ui.KeyRight)
	}
	r.until("the last slide", "Watch again")
	r.click("Watch again")
	if r.at() != slideYear {
		t.Errorf("Watch again: %v", r.at())
	}
	r.until("the first slide again", "52,340 minutes of music.")
	if r.tt.HasText("Watch again") {
		t.Error("the last slide's actions stayed")
	}
}

// Play Replay 2025 plays the playlist, as the page's Play does.
func TestReelPlaysReplayFromItsLastSlide(t *testing.T) {
	r := reelRig(t, 1280, 720)
	for range len(allSlides) - 1 {
		r.key(ui.KeyRight)
	}
	r.until("the last slide", "Play Replay 2025")
	r.click("Play Replay 2025")
	if got := r.rec.all(); !slices.Equal(got, []string{"playlist:pl.rp-1"}) {
		t.Errorf("played %q", got)
	}
}

// A year Apple has no reel for leaves the page as it is.
func TestReelThatAppleDoesNotHaveDoesNotOpen(t *testing.T) {
	r := newRig(t, reelRoute2025, 1280, 1000, withAPI(func(f *fakeAPI) { delete(f.reels, 2025) }))
	r.until("the page", "Top Artists")
	r.tt.Until("the route without reel", func() bool { return r.router.Location() == "/replay?period=year-2025" })
	if r.r.reelOpen() {
		t.Error("the reel opened")
	}
	empty := newRig(t, reelRoute2025, 1280, 1000, withAPI(func(f *fakeAPI) {
		f.reels[2025] = services.ReplayReel{Period: yearReel().Period}
	}))
	empty.until("the page", "Top Artists")
	empty.tt.Until("the route without reel", func() bool { return empty.router.Location() == "/replay?period=year-2025" })
	month := newRig(t, "/replay?period=month-2025-10&reel=1", 1280, 1000)
	month.until("the month", "4,100 minutes")
	if month.r.reelOpen() {
		t.Error("a month opened a reel")
	}
	if has(month.api.seen(), "reel 2025") {
		t.Error("a month asked for a reel")
	}
}

func TestReelFailedLoadShowsRetryAndEscapeLeaves(t *testing.T) {
	r := newRig(t, reelRoute2025, 1280, 720, withAPI(func(f *fakeAPI) { f.reelErr = errors.New("boom") }))
	r.tt.SetFocused(true)
	r.until("the error", "Couldn't load the highlight reel", "Try again")
	if !r.r.reelOpen() {
		t.Fatal("the reel closed on an error")
	}
	r.api.mu.Lock()
	r.api.reelErr = nil
	r.api.mu.Unlock()
	r.click("Try again")
	r.until("the reel", "143 minutes a day.")
	r.key(ui.KeyEscape)
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("Escape: %q", got)
	}
}

// The palette's "Play Highlight Reel" opens the newest year's.
func TestReelPaletteCommandOpensTheNewestYear(t *testing.T) {
	r := newRig(t, "/home", 1280, 720)
	var run func()
	for _, s := range r.r.module().Shortcuts {
		if s.ID == scReel {
			run = s.Run
			if s.Label() != "Play Highlight Reel" || s.NoPalette {
				t.Errorf("the command: %q (no palette %v)", s.Label(), s.NoPalette)
			}
		}
	}
	if run == nil {
		t.Fatal("no palette command")
	}
	run()
	r.tt.SetFocused(true)
	r.until("the reel", "143 minutes a day.")
	if !has(r.api.seen(), "reel 2025") {
		t.Errorf("asked %q", r.api.seen())
	}
}

// The reel's keys are in their own context, for the shortcut list.
func TestReelKeysAreShortcutsInTheirOwnContext(t *testing.T) {
	r := newReplay(nil, nil)
	want := map[string]string{scReelPrev: "ArrowLeft", scReelNext: "ArrowRight", scReelPause: "Space", scReelRestart: "Home", scReelClose: "Escape"}
	for _, s := range r.reelShortcuts() {
		k, ok := want[s.ID]
		if !ok {
			continue
		}
		delete(want, s.ID)
		if s.Scope != reelScope || len(s.Keys) != 1 || s.Keys[0] != k || !s.NoPalette || s.When == nil {
			t.Errorf("%s: %+v", s.ID, s)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing %v", want)
	}
}

func TestA11yReelIsARegionReadSlideBySlide(t *testing.T) {
	r := reelRig(t, 1280, 720)
	heard := strings.Join(r.tt.Announcements(), " ")
	if !strings.Contains(heard, "52,340 minutes of music. 143 minutes a day. 8,210 minutes more than in 2024.") || strings.Contains(heard, "2025 52,340") {
		t.Errorf("the first slide was read as %q", heard)
	}
	r.wake()
	tr := access.Read(t, r.tt.Tester)
	region := tr.MustFind(t, ui.RoleRegion, "Highlight Reel")
	if !strings.Contains(region.Description, "Escape leaves") {
		t.Errorf("the region says %q", region.Description)
	}
	tr.MustFind(t, ui.RoleText, "Slide 1 of 9")
	for _, name := range []string{"Previous slide", "Pause", "Next slide", "Close"} {
		n := tr.MustFind(t, ui.RoleButton, name)
		if !tr.Within(n, ui.RoleRegion) {
			t.Errorf("%q is outside the region", name)
		}
	}
	access.NoNestedControls(t, r.tt.Tester)
	stops := access.StopLabels(access.TabWalk(t, r.tt.Tester, 20))
	access.InOrder(t, stops, "Pause", "Next slide", "Close")

	r.key(ui.KeyRight)
	heard = strings.Join(r.tt.Announcements(), " ")
	if !strings.Contains(heard, artistItem(1).Name+" Your top artist: 4,120 minutes.") {
		t.Errorf("the second slide was read as %q", heard)
	}
	r.wake()
	tr = access.Read(t, r.tt.Tester)
	tr.MustFind(t, ui.RoleText, "Slide 2 of 9")
	tr.MustFind(t, ui.RoleLink, artistItem(1).Name)
	for _, n := range tr.Roles(ui.RoleImage) {
		if n.Label != "" {
			t.Errorf("a picture is named %q: pictures are decoration", n.Label)
		}
	}
}

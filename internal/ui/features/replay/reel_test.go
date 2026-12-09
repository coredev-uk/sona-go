package replay

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

const reelRoute2025 = "/replay?period=year-2025&reel=1"

// reelRig is the 2025 reel over its page, on its welcome.
func reelRig(t *testing.T, w, h int, opts ...rigOpt) *rig {
	t.Helper()
	r := newRig(t, reelRoute2025, w, h, opts...)
	r.tt.SetFocused(true)
	r.until("the welcome", "Get started")
	if r.at() != pageWelcome {
		t.Fatalf("opens on %v, want the welcome", r.at())
	}
	return r
}

// startedRig is the reel started: on the year's page.
func startedRig(t *testing.T, w, h int, opts ...rigOpt) *rig {
	t.Helper()
	r := reelRig(t, w, h, opts...)
	r.key(ui.KeyEnter)
	if r.at() != pageYear {
		t.Fatalf("Enter on the welcome: %v, want the year", r.at())
	}
	return r
}

// at is the page shown, by its kind.
func (r *rig) at() pageKind { return r.r.reel.kind() }

// after lets d of the tester's clock go by and draws a frame.
func (r *rig) after(d time.Duration) {
	r.tt.Advance(d)
	r.tt.Frame()
}

func (r *rig) key(k ui.Key) {
	r.tt.Key(0, k)
	r.tt.Frame()
}

// step goes to the next page and lets its transition run out.
func (r *rig) step() {
	r.key(ui.KeyRight)
	if r.r.reel.shifting(r.clock()) {
		r.after(shiftFor)
	}
}

// stepTo steps until the page shown is k.
func (r *rig) stepTo(k pageKind) {
	r.t.Helper()
	for range 12 {
		if r.at() == k {
			return
		}
		r.step()
	}
	r.t.Fatalf("never reached %v (on %v)", k, r.at())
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

// fullInput is 2025's reel and summary as the deck reads them.
func fullInput() reelInput {
	s := yearSummary()
	return reelInput{Reel: yearReel(), Summary: &s}
}

func kinds(pages []reelPage) []pageKind {
	out := make([]pageKind, len(pages))
	for i, p := range pages {
		out[i] = p.Kind
	}
	return out
}

var allPages = []pageKind{pageWelcome, pageYear, pageArtist, pageMonths, pageGuess, pageSong, pageAlbum, pageMilestones, pageThree}

func TestReelPagesTellOnlyWhatAppleGave(t *testing.T) {
	if got := kinds(reelPages(fullInput())); !slices.Equal(got, allPages) {
		t.Fatalf("a full reel: %v", got)
	}
	in := fullInput()
	in.Reel.Song = nil
	if got := kinds(reelPages(in)); slices.Contains(got, pageSong) || slices.Contains(got, pageGuess) {
		t.Errorf("no song: %v", got)
	}
	in = fullInput()
	in.Summary = nil
	if got := kinds(reelPages(in)); slices.Contains(got, pageGuess) {
		t.Errorf("no song chart, still a guess: %v", got)
	}
	if got := reelPages(reelInput{Reel: services.ReplayReel{Period: yearReel().Period}}); len(got) != 0 {
		t.Errorf("a reel with nothing to tell has pages %v", kinds(got))
	}
}

// The welcome holds the deck until the visitor starts it: Enter, Space,
// Right or Get started.
func TestReelWelcomeHoldsTheDeckUntilStarted(t *testing.T) {
	r := reelRig(t, 1280, 720)
	r.after(3 * pageFor)
	if r.at() != pageWelcome || r.r.reel.started {
		t.Fatalf("the welcome moved on by itself: %v", r.at())
	}
	tr := access.Read(t, r.tt.Tester)
	if _, ok := tr.Find(ui.RoleButton, "Pause"); ok {
		t.Error("the deck's Pause shows on the welcome")
	}
	r.click("Get started")
	if r.at() != pageYear || !r.r.reel.started {
		t.Fatalf("Get started: %v", r.at())
	}
	for _, k := range []ui.Key{ui.KeySpace, ui.KeyRight} {
		r := reelRig(t, 1280, 720)
		r.key(k)
		if r.at() != pageYear {
			t.Errorf("%v on the welcome: %v", k, r.at())
		}
	}
	// Once started, Previous never goes back to the welcome.
	r.key(ui.KeyLeft)
	if r.at() != pageYear {
		t.Errorf("Left from the first page: %v", r.at())
	}
}

func TestReelAdvancesPageByPageAndStopsOnTheLast(t *testing.T) {
	r := startedRig(t, 1280, 720)
	r.after(pageFor - time.Second)
	if r.at() != pageYear {
		t.Fatalf("moved on early: %v", r.at())
	}
	r.after(time.Second)
	if r.at() != pageArtist {
		t.Fatalf("after one page's time: %v", r.at())
	}
	r.after(pageFor)
	if r.at() != pageMonths {
		t.Fatalf("after two: %v", r.at())
	}
	r.after(pageFor)
	if r.at() != pageGuess {
		t.Fatalf("after three: %v", r.at())
	}
	// The guess waits while the visitor is choosing, then moves on.
	for range 5 {
		r.wake()
		r.after(reelIdle - time.Second)
	}
	if r.at() != pageGuess {
		t.Fatalf("the guess timed out while the visitor moved: %v", r.at())
	}
	r.after(reelIdle) // still: the clock starts again
	r.after(guessFor)
	if r.at() != pageSong || r.r.reel.guess != "" {
		t.Fatalf("the guess did not move on unanswered: %v (guess %q)", r.at(), r.r.reel.guess)
	}
	for range 6 {
		r.after(pageFor)
	}
	if r.at() != pageThree {
		t.Errorf("the deck went on from its last page: %v", r.at())
	}
	r.until("the last page", "Play Replay 2025", "See the charts", "Watch again")
	if got := r.rec.all(); len(got) != 0 {
		t.Errorf("the reel played %q by itself", got)
	}
}

// A page whose facts are missing is left out, and the count says so.
func TestReelLeavesOutAMissingPageAndCountsIt(t *testing.T) {
	r := startedRig(t, 1280, 720, withAPI(func(f *fakeAPI) {
		rl := yearReel()
		rl.Streak, rl.Milestones, rl.MilestoneCount = nil, nil, 0
		f.reels[2025] = rl
		s := yearSummary()
		s.Milestones = nil
		f.sums["year-2025"] = s
	}))
	n := len(r.r.reel.pages) - 1
	if slices.Contains(kinds(r.r.reel.pages), pageMilestones) {
		t.Fatal("the milestones page without milestones")
	}
	r.wake()
	r.until("the strip", "1 of "+strconv.Itoa(n))
	tr := access.Read(t, r.tt.Tester)
	tr.MustFind(t, ui.RoleText, "Page 1 of "+strconv.Itoa(n))
}

func TestReelKeysMovePauseRestartAndLeave(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.key(ui.KeyRight)
	if r.at() != pageArtist {
		t.Fatalf("Right: %v", r.at())
	}
	r.key(ui.KeyRight)
	r.key(ui.KeyLeft)
	if r.at() != pageArtist {
		t.Fatalf("Right then Left: %v", r.at())
	}
	r.key(ui.KeySpace)
	if !r.r.reel.paused {
		t.Fatal("Space did not pause")
	}
	r.until("the strip stays while paused", "Resume", "2 of 8")
	tr := access.Read(t, r.tt.Tester)
	if _, ok := tr.Find(ui.RoleButton, "Play"); ok {
		t.Error("the paused deck's control is named Play, as the item's disc is")
	}
	r.key(ui.KeySpace)
	if r.r.reel.paused {
		t.Fatal("Space again did not resume")
	}
	r.key(ui.KeyHome)
	if r.at() != pageYear {
		t.Fatalf("Home: %v", r.at())
	}
	r.key(ui.KeyEscape)
	r.tt.Frame()
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("Escape left the route at %q", got)
	}
	if r.r.reelOpen() {
		t.Error("the reel is still open")
	}
	r.until("the page", "Top Artists")
	if got := r.rec.all(); len(got) != 0 {
		t.Errorf("keys played %q", got)
	}
}

// A key held down sends its auto-repeat on: Space held pauses the deck once
// and Space held again resumes it once, as one press each, not a pause and a
// resume in turn for as long as the key is down.
func TestReelHeldSpacePausesOnce(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	hold := func(k ui.Key) {
		r.tt.KeyPress(0, k)
		for range 3 { // the press and three repeats toggle an even number of times, so a toggle per repeat would show as no pause
			r.tt.KeyRepeat(0, k)
		}
		r.tt.KeyRelease(0, k)
		r.tt.Frame()
	}
	hold(ui.KeySpace)
	if !r.r.reel.paused {
		t.Fatal("Space held did not leave the deck paused")
	}
	hold(ui.KeySpace)
	if r.r.reel.paused {
		t.Fatal("Space held again did not resume the deck")
	}
}

// A page arriving by the clock or Next comes after a transition; Right
// during one jumps to its page, Left goes back a page; neither plays one.
func TestReelKeysDuringATransitionJumpToThePage(t *testing.T) {
	r := startedRig(t, 1280, 720)
	d := &r.r.reel
	if !d.shift {
		t.Fatal("the first page came without its transition")
	}
	r.after(shiftFor)
	r.key(ui.KeyRight)
	if r.at() != pageArtist || !d.shifting(r.clock()) {
		t.Fatalf("Next: %v (shifting %v)", r.at(), d.shifting(r.clock()))
	}
	gen := d.gen
	r.key(ui.KeyRight)
	if r.at() != pageArtist || d.shift || d.gen == gen {
		t.Fatalf("Right during the transition: %v, shift %v", r.at(), d.shift)
	}
	r.key(ui.KeyRight)
	r.key(ui.KeyLeft)
	if r.at() != pageArtist || d.shift {
		t.Fatalf("Left during the transition: %v, shift %v", r.at(), d.shift)
	}
}

// With reduced motion there are no transitions: pages cut, nothing enters,
// nothing counts, and the deck waits for the visitor.
func TestReelWithReducedMotionCutsAndWaitsForTheVisitor(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	d := &r.r.reel
	if d.shift || d.count != nil {
		t.Errorf("a transition (%v) or a count (%v) under reduced motion", d.shift, d.count != nil)
	}
	r.after(5 * pageFor)
	if r.at() != pageYear {
		t.Fatalf("moved on by itself: %v", r.at())
	}
	r.key(ui.KeyRight)
	if r.at() != pageArtist || d.shift {
		t.Errorf("Right: %v, shift %v", r.at(), d.shift)
	}
}

// The minutes count up once, painted from steps shaped as the page arrives,
// and then stand; coming back to the page does not count again.
func TestReelMinutesCountUpOnce(t *testing.T) {
	r := startedRig(t, 1280, 720)
	d := &r.r.reel
	cs := d.count
	if cs == nil || len(cs.steps) != countSteps {
		t.Fatal("the minutes did not count")
	}
	if cs.h <= 0 || cs.w <= 0 {
		t.Errorf("the count is %v×%v", cs.w, cs.h)
	}
	from := d.countAt
	if !from.After(d.arrived) {
		t.Error("the count did not wait for the transition")
	}
	r.after(shiftFor + countFor)
	r.step()
	r.key(ui.KeyLeft)
	if !d.countAt.Equal(from) {
		t.Error("the figure counted again on coming back")
	}
	r.key(ui.KeyHome)
	if d.countAt.Equal(from) {
		t.Error("starting again did not count again")
	}
}

// A page's words wait out its transition hidden, then enter; the minutes
// count from then too.
func TestReelWordsWaitForTheTransition(t *testing.T) {
	r := startedRig(t, 1280, 720)
	d := &r.r.reel
	if !d.shifting(r.clock()) || d.released == d.gen {
		t.Fatal("the year's words entered under its transition")
	}
	if !d.countAt.Equal(d.arrived.Add(shiftFor)) {
		t.Errorf("the count starts %v after the page, not after its transition", d.countAt.Sub(d.arrived))
	}
	r.after(shiftFor)
	if d.released != d.gen {
		t.Error("the words did not enter once the transition ended")
	}
	r.key(ui.KeyRight)
	if d.released == d.gen {
		t.Error("the artist's words entered under its transition")
	}
}

func TestReelPausesWhileTheWindowIsNotFocused(t *testing.T) {
	r := startedRig(t, 1280, 720)
	// The shell draws a frame as the window's focus changes.
	r.h.Env.Window.SetFocused(false)
	r.tt.Frame()
	r.after(2 * pageFor)
	if r.at() != pageYear {
		t.Fatalf("moved on in an unfocused window: %v", r.at())
	}
	r.h.Env.Window.SetFocused(true)
	r.tt.Frame()
	r.after(pageFor)
	if r.at() != pageArtist {
		t.Errorf("did not go on once focused: %v", r.at())
	}
}

// The guess: 1, 2 and 3 pick, the song page then answers; Space moves on
// without a pick.
func TestReelGuessPicksAndTheSongPageAnswers(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.stepTo(pageGuess)
	choices := r.r.reel.pages[r.r.reel.at].Choices
	if len(choices) != 3 {
		t.Fatalf("choices: %d", len(choices))
	}
	tr := access.Read(t, r.tt.Tester)
	for _, ch := range choices {
		tr.MustFind(t, ui.RoleButton, ch.Name)
	}
	heard := strings.Join(r.tt.Announcements(), " ")
	if q := r.r.reel.pages[r.r.reel.at].Say(); len(q) == 0 || !strings.Contains(heard, q[0]) {
		t.Errorf("the question was not read out: %q", heard)
	}
	r.after(3 * guessFor)
	if r.at() != pageGuess {
		t.Fatalf("the guess moved on under reduced motion: %v", r.at())
	}
	r.key(ui.Key2)
	if r.at() != pageSong || r.r.reel.guess != choices[1].ID {
		t.Fatalf("2: %v, guess %q", r.at(), r.r.reel.guess)
	}
	right := fullInput()
	right.Guess = choices[1].ID
	want := reelPages(right)
	if got := r.r.reel.pages[r.r.reel.at].Say(); !slices.Equal(got, want[r.r.reel.at].Say()) {
		t.Errorf("the song page does not answer the guess: %q", got)
	}

	s := startedRig(t, 1280, 720)
	s.stepTo(pageGuess)
	s.key(ui.KeySpace)
	if s.at() != pageSong || s.r.reel.guess != "" {
		t.Errorf("Space on the guess: %v, guess %q", s.at(), s.r.reel.guess)
	}

	c := startedRig(t, 1280, 720)
	c.stepTo(pageGuess)
	ch := c.r.reel.pages[c.r.reel.at].Choices[0]
	c.click(ch.Name)
	if c.at() != pageSong || c.r.reel.guess != ch.ID {
		t.Errorf("a click on %q: %v, guess %q", ch.Name, c.at(), c.r.reel.guess)
	}
}

// The strip's play disc plays the page's item, and only that press plays.
func TestReelStripPlaysThePagesItemAndNothingPlaysWithoutIt(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.stepTo(pageSong)
	song := *r.r.reel.pages[r.r.reel.at].Item
	r.wake()
	r.until("the strip's song", "Play "+song.Name)
	if got := r.rec.all(); len(got) != 0 {
		t.Fatalf("played %q before the press", got)
	}
	r.click("Play " + song.Name)
	if got := r.rec.all(); !slices.Equal(got, []string{"song:" + song.ID}) {
		t.Errorf("the disc played %q", got)
	}
	if r.at() != pageSong || !r.r.reelOpen() {
		t.Error("playing left the page")
	}
}

// The name in the strip opens its page and leaves the reel: Back returns to
// the page, not the reel.
func TestReelNameOpensItsPageAndLeavesTheReel(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.stepTo(pageAlbum)
	album := albumItem(3)
	r.wake()
	r.until("the strip's album", album.Name)
	tr := access.Read(t, r.tt.Tester)
	tr.MustFind(t, ui.RoleLink, album.Name)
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
	reducedMotion(t)
	r := newRig(t, "/replay?period=year-2025", 1280, 1000)
	r.until("the page", "Highlight reel", "Top Artists")
	r.click("Highlight reel")
	if got := r.router.Location(); got != reelRoute2025 {
		t.Fatalf("the button went to %q", got)
	}
	r.tt.SetFocused(true)
	r.until("the reel", "Get started")
	r.key(ui.KeyEnter)
	r.stepTo(pageThree)
	r.until("the last page", "See the charts")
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

// Watch again starts the story over from its first page, and asks the
// guess again.
func TestReelWatchAgainStartsOver(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.stepTo(pageGuess)
	r.key(ui.Key1)
	r.stepTo(pageThree)
	r.until("the last page", "Watch again")
	r.click("Watch again")
	if r.at() != pageYear || r.r.reel.guess != "" {
		t.Errorf("Watch again: %v, guess %q", r.at(), r.r.reel.guess)
	}
	if r.tt.HasText("Watch again") {
		t.Error("the last page's actions stayed")
	}
}

// Play Replay 2025 plays the playlist, as the page's Play does.
func TestReelPlaysReplayFromItsLastPage(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.stepTo(pageThree)
	r.until("the last page", "Play Replay 2025")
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
	r.until("the reel", "Get started")
	r.key(ui.KeyEscape)
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("Escape: %q", got)
	}
}

// The summary failing leaves the reel to tell what it knows alone.
func TestReelWithoutItsSummaryTellsWhatItKnows(t *testing.T) {
	r := reelRig(t, 1280, 720, withAPI(func(f *fakeAPI) { f.errs["year-2025"] = errors.New("boom") }))
	if slices.Contains(kinds(r.r.reel.pages), pageGuess) {
		t.Error("a guess without the song chart")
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
	r.until("the reel", "Get started")
	if !has(r.api.seen(), "reel 2025") {
		t.Errorf("asked %q", r.api.seen())
	}
}

// The reel's keys are in their own context, for the shortcut list.
func TestReelKeysAreShortcutsInTheirOwnContext(t *testing.T) {
	r := newReplay(nil, nil)
	want := map[string]string{scReelPrev: "ArrowLeft", scReelNext: "ArrowRight", scReelPause: "Space", scReelRestart: "Home", scReelClose: "Escape", scReelMute: "M"}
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

// The deck notes each page's preview as it arrives, and none once closed:
// the seam the previews are asked from.
func TestReelNotesEachPagesSong(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	d := &r.r.reel
	if d.song != d.pages[d.at].Song {
		t.Errorf("the year's song %q, noted %q", d.pages[d.at].Song, d.song)
	}
	r.stepTo(pageGuess)
	if d.song != "" {
		t.Errorf("the guess is not silent: %q", d.song)
	}
	r.key(ui.KeyEscape)
	r.tt.Frame()
	if d.song != "" {
		t.Errorf("a song is due after closing: %q", d.song)
	}
}

// The read-out reads each page's sentences in order as it arrives, the
// inline pictures silent; each paragraph is one text named by its words.
func TestA11yReelIsARegionReadPageByPage(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	pages := reelPages(fullInput())
	heard := strings.Join(r.tt.Announcements(), " ")
	for i := range 2 {
		if want := strings.Join(pages[i].Say(), " "); !strings.Contains(heard, want) {
			t.Errorf("page %v was read as %q, want %q", pages[i].Kind, heard, want)
		}
	}
	for _, s := range pages[1].Say() {
		if strings.ContainsFunc(s, func(r rune) bool { return r == '\uFFFC' || r >= markClose && r < markOpen+maxTokens }) {
			t.Errorf("a marker or picture is read: %q", s)
		}
	}
	r.wake()
	tr := access.Read(t, r.tt.Tester)
	region := tr.MustFind(t, ui.RoleRegion, "Highlight Reel")
	if !strings.Contains(region.Description, "Escape leaves") {
		t.Errorf("the region says %q", region.Description)
	}
	tr.MustFind(t, ui.RoleText, "Page 1 of 8")
	tr.MustFind(t, ui.RoleText, pages[1].Lead.Plain())
	for _, name := range []string{"Previous page", "Pause", "Next page", "Close"} {
		n := tr.MustFind(t, ui.RoleButton, name)
		if !tr.Within(n, ui.RoleRegion) {
			t.Errorf("%q is outside the region", name)
		}
	}
	access.NoNestedControls(t, r.tt.Tester)
	stops := access.StopLabels(access.TabWalk(t, r.tt.Tester, 20))
	access.InOrder(t, stops, "Pause", "Next page", "Close")

	r.key(ui.KeyRight)
	heard = strings.Join(r.tt.Announcements(), " ")
	if want := strings.Join(pages[2].Say(), " "); !strings.Contains(heard, want) {
		t.Errorf("the artist's page was read as %q, want %q", heard, want)
	}
	r.wake()
	tr = access.Read(t, r.tt.Tester)
	tr.MustFind(t, ui.RoleText, "Page 2 of 8")
	tr.MustFind(t, ui.RoleLink, artistItem(1).Name)
	for _, n := range tr.Roles(ui.RoleImage) {
		if n.Label != "" {
			t.Errorf("a picture is named %q: pictures are decoration", n.Label)
		}
	}
}

// A paragraph's inline pictures stand in its lines: inside the paragraph's
// box, at the picture size, none overlapping another.
func TestReelInlinePicturesStandInTheirLines(t *testing.T) {
	g := newReelGeom(1280, 720, ui.TitleBar{}, false)
	for _, p := range reelPages(fullInput()) {
		for _, para := range []paragraph{p.Lead, p.Body} {
			if len(para.Sentences) == 0 {
				continue
			}
			for _, st := range []paraStyle{g.leadStyle(style.Color{}), g.bodyStyle(style.Color{})} {
				ps := shapeParagraph(para.Sentences, st, g.wordsW, false)
				for i, o := range ps.objs {
					if o.rect.X < 0 || o.rect.Y < 0 || o.rect.X+o.rect.W > ps.w+0.5 || o.rect.Y+o.rect.H > ps.h+0.5 {
						t.Errorf("%v: object %d at %+v outside %v×%v", p.Kind, i, o.rect, ps.w, ps.h)
					}
					for j := range i {
						q := ps.objs[j].rect
						if o.rect.X < q.X+q.W && q.X < o.rect.X+o.rect.W && o.rect.Y < q.Y+q.H && q.Y < o.rect.Y+o.rect.H {
							t.Errorf("%v: objects %d and %d overlap", p.Kind, j, i)
						}
					}
				}
			}
		}
	}
}

// An inline object takes nothing from the system: its line has the
// interface font's own extent, not that of the fallback font the system
// picks for a character the font lacks (the object replacement character was
// one, and the lines with pictures grew by whatever fonts were installed),
// and the words after it stand clear of the object's own width.
func TestReelInlineObjectsTakeNothingFromTheSystem(t *testing.T) {
	if err := theme.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	const w = 30
	for _, size := range []float32{28, 48, 69} {
		look := style.Of(style.Font(theme.FontFamily), style.FontSize(size), style.FontWeight(500))
		plain := ui.ShapeText("Hg", look, 0).Lines[0]
		l := ui.ShapeRichTextWith([]ui.Span{{Text: "H"}, {Text: reelObject, ObjectWidth: w, ObjectHeight: 10, ObjectDescent: 4}, {Text: "g"}}, look, ui.TextShape{})
		if len(l.Lines) != 1 || len(l.Lines[0].Glyphs) != 3 {
			t.Fatalf("size %v: %d lines, want one of three glyphs", size, len(l.Lines))
		}
		line := l.Lines[0]
		if line.Ascent != plain.Ascent || line.Descent != plain.Descent {
			t.Errorf("size %v: the line with an object extends %v above and %v below the baseline, the font's own %v and %v", size, line.Ascent, line.Descent, plain.Ascent, plain.Descent)
		}
		obj, after := line.Glyphs[1], line.Glyphs[2]
		if !obj.Object || after.X-obj.X < w-0.5 {
			t.Errorf("size %v: the word after the object starts %v after it, the object is %v wide", size, after.X-obj.X, float32(w))
		}
	}
}

// An accent that does not read on the stage moves to one that does; a grey
// cover's is ink.
func TestReelAccentReadsOnTheStage(t *testing.T) {
	r := newReplay(nil, nil)
	if c := r.accentOf("#808080"); c != (style.Color{}) {
		t.Errorf("a grey cover's accent: %v", c)
	}
	if c := r.accentOf(""); c != (style.Color{}) {
		t.Errorf("no colour's accent: %v", c)
	}
	if c := r.accentOf("#1a2a8a"); c == (style.Color{}) {
		t.Error("a blue cover has no accent")
	}
}

// songsAfter is the songs of the pages after i, in order, without the
// silent ones: what a page asks to have prepared.
func songsAfter(pages []reelPage, i int) []string {
	var out []string
	for _, p := range pages[i+1:] {
		if p.Song != "" {
			out = append(out, p.Song)
		}
	}
	return out
}

// asked waits until the reel's latest Play asks for the page shown: its
// song (want "" for a silent page) and the songs after it.
func (r *rig) asked(song string) {
	r.t.Helper()
	d := &r.r.reel
	next := songsAfter(d.pages, d.at)
	r.tt.Until("Play "+strconv.Quote(song), func() bool {
		_, plays, _, _ := r.snd.calls()
		if len(plays) == 0 {
			return false
		}
		last := plays[len(plays)-1]
		return last.song == song && slices.Equal(last.next, next)
	})
}

// stopped waits until the reel's sound is stopped, then lets it settle and
// checks it was stopped once.
func (r *rig) stopped(how string) {
	r.t.Helper()
	r.tt.Until(how+": Stop", func() bool { _, _, stops, _ := r.snd.calls(); return stops > 0 })
	r.after(time.Second)
	r.tt.Drain()
	if starts, _, stops, _ := r.snd.calls(); len(starts) != 1 || stops != 1 {
		r.t.Errorf("%s: Start %d times, Stop %d times", how, len(starts), stops)
	}
}

// Opening the reel starts its sound once, preparing the first song; each
// page then asks for its own song with the songs after it, the guess for
// none, all the way to the last page. Reduced motion leaves the sound alone.
func TestReelSoundAsksForEachPagesSong(t *testing.T) {
	reducedMotion(t)
	r := reelRig(t, 1280, 720, sounding)
	d := &r.r.reel
	first := ""
	for _, p := range d.pages {
		if p.Song != "" {
			first = p.Song
			break
		}
	}
	if first == "" {
		t.Fatal("the fixture's reel sounds no song")
	}
	r.asked(d.pages[0].Song)
	if starts, _, _, _ := r.snd.calls(); len(starts) != 1 || !slices.Equal(starts[0], []string{first}) {
		t.Errorf("Start: %q, want once with %q", starts, first)
	}
	r.key(ui.KeyEnter)
	sawGuess := false
	for {
		song := d.pages[d.at].Song
		if r.at() == pageGuess {
			sawGuess = true
			if song != "" {
				t.Errorf("the guess sounds %q", song)
			}
		}
		r.asked(song)
		if r.at() == pageThree {
			break
		}
		r.step()
	}
	if !sawGuess {
		t.Error("never reached the guess")
	}
	if starts, _, stops, _ := r.snd.calls(); len(starts) != 1 || stops != 0 {
		t.Errorf("while open: Start %d times, Stop %d times", len(starts), stops)
	}
}

// A visitor skipping fast cancels the wait of the page they left, and only
// the page they stopped on is asked for next; the frames go on while a Play
// waits.
func TestReelSoundSkipsCancelAndNeverBlockAFrame(t *testing.T) {
	reducedMotion(t)
	r := newRig(t, reelRoute2025, 1280, 720, sounding)
	release := r.snd.block()
	t.Cleanup(release)
	r.tt.SetFocused(true)
	r.until("the welcome", "Get started")
	d := &r.r.reel
	r.asked(d.pages[0].Song)
	r.key(ui.KeyEnter)
	r.key(ui.KeyRight)
	r.key(ui.KeyRight)
	if r.at() != pageMonths {
		t.Fatalf("the deck stood still while Play waited: on %v", r.at())
	}
	_, plays, _, _ := r.snd.calls()
	if len(plays) != 1 {
		t.Fatalf("asked %d times while the first Play waited", len(plays))
	}
	r.tt.Until("the first wait cancelled", func() bool { return plays[0].ctx.Err() != nil })
	release()
	r.asked(d.pages[d.at].Song)
	r.after(time.Second)
	if _, plays, _, _ = r.snd.calls(); len(plays) != 2 {
		var songs []string
		for _, p := range plays {
			songs = append(songs, p.song)
		}
		t.Errorf("asked for %q, want the welcome's and the months' only", songs)
	}
}

// Closing while a Play waits stops the sound once that wait ends.
func TestReelSoundStopsAfterAWaitingPlay(t *testing.T) {
	reducedMotion(t)
	r := newRig(t, reelRoute2025, 1280, 720, sounding)
	release := r.snd.block()
	t.Cleanup(release)
	r.tt.SetFocused(true)
	r.until("the welcome", "Get started")
	r.asked(r.r.reel.pages[0].Song)
	r.key(ui.KeyEscape)
	r.after(time.Second)
	if r.r.reelOpen() {
		t.Fatal("Escape left the reel open")
	}
	release()
	r.stopped("Escape during a Play")
}

// However the reel closes, its sound stops once.
func TestReelSoundStopsOnceHoweverItCloses(t *testing.T) {
	reducedMotion(t)
	for _, c := range []struct {
		how   string
		close func(r *rig)
	}{
		{"Escape", func(r *rig) { r.key(ui.KeyEscape) }},
		{"Close", func(r *rig) { r.click("Close") }},
		{"See the charts", func(r *rig) {
			r.key(ui.KeyEnter)
			r.stepTo(pageThree)
			r.until("the last page", "See the charts")
			r.click("See the charts")
		}},
		{"navigating away", func(r *rig) {
			r.router.Push("/home")
			r.tt.Frame()
		}},
		{"the route losing reel", func(r *rig) {
			r.router.Replace("/replay?period=year-2025")
			r.tt.Frame()
		}},
	} {
		t.Run(c.how, func(t *testing.T) {
			r := reelRig(t, 1280, 720, sounding)
			r.asked(r.r.reel.pages[0].Song)
			c.close(r)
			if r.r.reelOpen() {
				t.Fatal("the reel is still open")
			}
			r.stopped(c.how)
		})
	}
}

// The window hidden (closed to the tray, minimised) silences the page, and
// shown again the page asks for its song again; neither stops the sound.
func TestReelSoundFallsSilentWhileTheWindowIsHidden(t *testing.T) {
	reducedMotion(t)
	var motion *kit.MotionPolicy
	r := startedRig(t, 1280, 720, sounding, withMotion(&motion))
	d := &r.r.reel
	song := d.pages[d.at].Song
	r.asked(song)
	motion.SetVisible(false)
	r.tt.Frame()
	r.asked("")
	motion.SetVisible(true)
	r.tt.Frame()
	r.asked(song)
	if starts, _, stops, _ := r.snd.calls(); len(starts) != 1 || stops != 0 {
		t.Errorf("Start %d times, Stop %d times", len(starts), stops)
	}
}

// The strip's mute is a toggle button that follows Go's state; it and M
// mute and unmute, and each change is read out.
func TestReelMuteTogglesAndFollowsTheState(t *testing.T) {
	r := reelRig(t, 1280, 720, sounding)
	r.tt.Until("the mute", r.tt.ShowsExactly("Mute"))
	if a, ok := r.tt.AccessByRole(ui.RoleToggleButton, "Mute"); !ok || a.Checked {
		t.Fatalf("the mute: %+v (found %v), want a toggle button not pressed", a, ok)
	}
	r.click("Mute")
	r.tt.Until("muted", r.tt.ShowsExactly("Unmute"))
	if a, ok := r.tt.AccessByRole(ui.RoleToggleButton, "Unmute"); !ok || !a.Checked {
		t.Errorf("muted: %+v (found %v), want a toggle button pressed", a, ok)
	}
	r.tt.Until("Muted read out", func() bool { return slices.Contains(r.tt.Announcements(), "Muted") })
	r.tt.Key(0, ui.KeyM)
	r.tt.Until("unmuted", r.tt.ShowsExactly("Mute"))
	r.tt.Until("Unmuted read out", func() bool { return slices.Contains(r.tt.Announcements(), "Unmuted") })
	if _, _, _, mutes := r.snd.calls(); !slices.Equal(mutes, []bool{true, false}) {
		t.Errorf("SetMuted: %v, want true then false", mutes)
	}
	// The control shows Go's state, whoever changed it.
	r.h.Env.Bus.Emit(services.EventReelSound, services.ReelSoundState{Available: true, Muted: true})
	r.tt.Until("muted by Go", r.tt.ShowsExactly("Unmute"))
	if !hasShortcut(r.r, scReelMute) {
		t.Error("M is not offered while the reel can sound")
	}
}

// Where the reel can't sound there is no mute, and M does nothing.
func TestReelWithoutSoundHasNoMute(t *testing.T) {
	r := reelRig(t, 1280, 720)
	r.tt.Until("Go's state", func() bool { return r.r.told })
	r.tt.Frame()
	for _, name := range []string{"Mute", "Unmute"} {
		if _, ok := r.tt.AccessByRole(ui.RoleToggleButton, name); ok {
			t.Errorf("a %q control where the reel can't sound", name)
		}
	}
	r.tt.Key(0, ui.KeyM)
	r.after(time.Second)
	r.tt.Drain()
	if _, _, _, mutes := r.snd.calls(); len(mutes) != 0 {
		t.Errorf("M muted: %v", mutes)
	}
	if hasShortcut(r.r, scReelMute) {
		t.Error("M is offered where the reel can't sound")
	}
}

// hasShortcut reports whether the reel's shortcut id applies now (its When).
func hasShortcut(r *replay, id string) bool {
	for _, s := range r.reelShortcuts() {
		if s.ID == id {
			return s.When == nil || s.When()
		}
	}
	return false
}

// A Start that failed holds nothing, so closing the reel sends no Stop.
func TestReelSoundNoStopAfterAFailedStart(t *testing.T) {
	reducedMotion(t)
	r := reelRig(t, 1280, 720, withSound(func(f *fakeSound) { f.state.Available = true; f.startErr = errors.New("no sound") }))
	r.key(ui.KeyEscape)
	r.after(time.Second)
	r.tt.Drain()
	if r.r.reelOpen() {
		t.Fatal("Escape left the reel open")
	}
	if starts, _, stops, _ := r.snd.calls(); len(starts) != 1 || stops != 0 {
		t.Errorf("Start %d times, Stop %d times, want one Start and no Stop", len(starts), stops)
	}
}

// After a pick the screen reader hears the page the pick led to, told from
// the guess, and not the song page built before it.
func TestReelGuessIsAnnouncedWithItsAnswer(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.stepTo(pageGuess)
	r.key(ui.Key2)
	r.after(time.Second)
	d := &r.r.reel
	if r.at() != pageSong || d.told.guess != d.guess {
		t.Fatalf("on %v, told from %q, guess %q", r.at(), d.told.guess, d.guess)
	}
	want := strings.Join(d.pages[d.at].Say(), " ")
	if heard := r.tt.Announcements(); !slices.Contains(heard, want) {
		t.Errorf("heard %q, want the answered page %q", heard, want)
	}
}

// The reel of another year opening over an open one starts afresh, stops the
// old page's sound, and the palette command from the Replay page leaves no
// history entry that reopens it.
func TestReelOfAnotherYearStartsAfresh(t *testing.T) {
	reducedMotion(t)
	r := newRig(t, "/replay?period=year-2024&reel=1", 1280, 720, withAPI(func(f *fakeAPI) {
		rl := yearReel()
		rl.Period.Year, rl.Period.ID, rl.Period.Name = 2024, "year-2024", "2024"
		f.reels[2024] = rl
	}))
	r.tt.SetFocused(true)
	r.until("the welcome", "Get started")
	r.key(ui.KeyEnter)
	r.stepTo(pageThree)
	d := &r.r.reel
	if d.deckYear != 2024 {
		t.Fatalf("the deck belongs to %d", d.deckYear)
	}
	d.song = "stale"
	for _, s := range r.r.module().Shortcuts {
		if s.ID == scReel {
			s.Run()
		}
	}
	r.until("the newest year's welcome", "Get started")
	if d.deckYear != 2025 || r.at() != pageWelcome || d.started || d.song != d.pages[0].Song {
		t.Errorf("deck of %d on %v (started %v, song %q), want 2025's welcome and its song", d.deckYear, r.at(), d.started, d.song)
	}
	r.key(ui.KeyEscape)
	r.router.Back()
	r.tt.Frame()
	if r.r.reelOpen() {
		t.Errorf("Back reopened the reel at %q", r.router.Location())
	}
}

// A reel key bound to none does nothing: the default key is only for an Env
// with no shortcut registry.
func TestReelKeyBoundToNoneDoesNothing(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.r.env.Shortcuts = func() []module.BoundShortcut {
		var out []module.BoundShortcut
		for _, s := range r.r.reelShortcuts() {
			b := module.BoundShortcut{Shortcut: s, Keys: s.Keys}
			if s.ID == scReelNext {
				b.Keys = nil
			}
			out = append(out, b)
		}
		return out
	}
	at := r.at()
	r.key(ui.KeyRight)
	if r.at() != at {
		t.Errorf("Right moved from %v to %v with Next unbound", at, r.at())
	}
	r.key(ui.KeyLeft)
	r.key(ui.KeyRight)
	if r.at() != at {
		t.Errorf("Right moved on: %v", r.at())
	}
}

// Skipping the year page's transition starts the count with the words.
func TestReelSkippedTransitionCountsAtOnce(t *testing.T) {
	r := startedRig(t, 1280, 720)
	d := &r.r.reel
	if !d.shifting(r.clock()) {
		t.Fatal("the year page is not in its transition")
	}
	r.key(ui.KeyRight)
	if r.at() != pageYear || d.shift {
		t.Fatalf("Right during the transition: %v, shift %v", r.at(), d.shift)
	}
	if d.countAt.After(r.clock()) {
		t.Errorf("the count waits %v after the words entered", d.countAt.Sub(r.clock()))
	}
}

// When the reel is read again with another set of pages, the visitor stays
// on the kind of page they were on, and it arrives afresh.
func TestReelRefetchWithOtherPagesKeepsTheKind(t *testing.T) {
	reducedMotion(t)
	r := startedRig(t, 1280, 720)
	r.stepTo(pageAlbum)
	d := &r.r.reel
	// Read again, the reel has no song: no guess or song page, so the page at
	// this index is another.
	was, gen, n := d.kind(), d.gen, len(d.pages)
	rl := yearReel()
	rl.Song = nil
	rl.FetchedAt++
	store.Set(r.h.Env.Queries, keyReel(2025), rl)
	r.tt.Drain()
	if len(d.pages) >= n || slices.Contains(kinds(d.pages), pageGuess) {
		t.Fatalf("the pages were not told again: %v", kinds(d.pages))
	}
	if r.at() != was || d.gen == gen {
		t.Errorf("on %v (gen %d to %d), want %v afresh: %v at %d", r.at(), gen, d.gen, was, kinds(d.pages), d.at)
	}
}

// Previous on the first page stays put: nothing enters or is read again.
func TestReelPreviousOnTheFirstPageDoesNothing(t *testing.T) {
	r := startedRig(t, 1280, 720)
	d := &r.r.reel
	gen := d.gen
	r.key(ui.KeyLeft)
	if d.gen != gen {
		t.Error("Left on the first page brought it back")
	}
}

// The strip's button pauses and resumes the guess page and does not move on.
func TestReelStripPauseDoesNotSkipTheGuess(t *testing.T) {
	r := startedRig(t, 1280, 720)
	r.stepTo(pageGuess)
	r.wake()
	r.until("the strip", "Pause")
	r.click("Pause")
	if r.at() != pageGuess || !r.r.reel.paused {
		t.Errorf("Pause on the guess: %v, paused %v", r.at(), r.r.reel.paused)
	}
}

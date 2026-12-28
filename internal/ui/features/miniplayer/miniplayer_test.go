package miniplayer

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/auth"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/fixture"
)

// hangGuard is how long a test waits for an event before it calls the wait
// hung. It is no part of what a test checks, so it is far longer than a
// loaded machine needs.
const hangGuard = 30 * time.Second

// fakeDesk records the window calls.
type fakeDesk struct {
	mu    sync.Mutex
	calls []string
	done  chan struct{}
}

func newDesk() *fakeDesk { return &fakeDesk{done: make(chan struct{}, 16)} }

func (d *fakeDesk) record(name string) {
	d.mu.Lock()
	d.calls = append(d.calls, name)
	d.mu.Unlock()
	d.done <- struct{}{}
}

func (d *fakeDesk) ShowMainWindow()   { d.record("show main") }
func (d *fakeDesk) CloseMiniPlayer()  { d.record("close mini") }
func (d *fakeDesk) ToggleMiniPlayer() { d.record("toggle mini") }
func (d *fakeDesk) snapshot() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.calls)
}

func (d *fakeDesk) wait(t *testing.T) []string {
	t.Helper()
	select {
	case <-d.done:
	case <-time.After(hangGuard):
		t.Fatal("no window call")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.calls)
}

// fakeLyrics answers the lyrics query.
type fakeLyrics struct {
	mu sync.Mutex
	l  services.Lyrics
}

func (f *fakeLyrics) Lyrics(context.Context, string) (services.Lyrics, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.l, nil
}

func (f *fakeLyrics) set(l services.Lyrics) {
	f.mu.Lock()
	f.l = l
	f.mu.Unlock()
}

type rig struct {
	m    *mini
	tt   *uitest.Session
	svc  *uitest.Transport
	desk *fakeDesk
	lyr  *fakeLyrics
	h    *uitest.Harness
}

func newRig(t *testing.T) *rig {
	t.Helper()
	h := uitest.New(t, uitest.Bare())
	r := &rig{h: h, svc: uitest.NewTransport(), desk: newDesk(), lyr: &fakeLyrics{}}
	r.m = newMini(h.Env)
	r.m.tr.Svc, r.m.desk, r.m.lyr, r.m.now = r.svc, r.desk, r.lyr, h.Clock.Now
	lyricsync.Session().Clear()
	t.Cleanup(lyricsync.Session().Clear)
	// The mini window is 420×132, frameless; the shell draws nothing else in it.
	r.tt = h.Tester(t, func() {
		c := ui.Current()
		c.DisableAnimations() // a frozen fake clock never finishes a transition
		r.m.content()
	}, 420, 132)
	return r
}

// show seeds the mirror with a song playing at ms into its 3 minutes.
func (r *rig) show(ms int64, mutate ...func(*services.PlaybackState)) {
	r.h.Play(ms, append([]func(*services.PlaybackState){func(s *services.PlaybackState) {
		s.DurationMs, s.Current.ArtistID, s.Current.AlbumID = 180_000, "", ""
	}}, mutate...)...)
	r.tt.Frame()
}

// station is a live station playing.
func station(s *services.PlaybackState) {
	s.Current = &services.QueueItem{ID: "ra.1", Name: "KISS", Live: true}
	s.Controls = services.PlaybackControls{}
	s.DurationMs = 0
}

// advance moves the song and the tester's clock on by d.
func (r *rig) advance(d time.Duration) {
	r.h.Clock.Advance(d)
	r.tt.Advance(d)
	r.tt.Frame()
}

func TestTheMiniPlayerIsIdleWithNothingPlaying(t *testing.T) {
	r := newRig(t)
	r.tt.Want("Sona Mini Player", "Not playing", "Choose music in the main window", "–:––", "Open Sona", "Close mini player")
	for _, b := range []string{"Play", "Previous", "Next"} {
		_ = r.tt.Click(b)
	}
	if got := r.svc.Snapshot(); len(got) != 0 {
		t.Errorf("an idle mini player sent %v", got)
	}
}

func TestTheMiniPlayerShowsTheSongAndFollowsThePlaybackMirror(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	r.tt.Want("Song Title", "The Artist", "The Album", "Pause", "−2:30", "Seek")
	r.advance(10 * time.Second)
	r.tt.Want("−2:20")

	// Go sends a new snapshot: paused, another song.
	s := r.h.Env.Play.State()
	s.State = store.StatePaused
	s.Current = &services.QueueItem{ID: "i.2", Name: "Another", Artist: "Someone", Album: "Other Album"}
	r.h.Env.Bus.Emit(services.EventPlaybackState, s)
	r.h.Main.Drain()
	r.tt.Frame()
	r.tt.Want("Another", "Someone", "Other Album", "Play")
	r.tt.Lacks("Song Title", "Pause")
}

func TestTheThirdLineSaysWhatNeedsTheUserOrWhatPlays(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(*services.PlaybackState)
		want   string
	}{
		"a music video": {func(s *services.PlaybackState) { s.Current.Video = true }, "Music video"},
		"signed out":    {func(s *services.PlaybackState) { s.AuthRequired = true }, "Sign in again in Sona to keep playing"},
		"no CDM":        {func(s *services.PlaybackState) { s.NoCDM = true }, "Waiting for Widevine: see Settings → Playback in Sona"},
		"a live station": {func(s *services.PlaybackState) {
			station(s)
		}, "Live radio"},
		"a song that failed": {func(s *services.PlaybackState) {
			s.State, s.Error = store.StateError, services.CodeNotReleased
		}, "Couldn't play this song. Press play to try again."},
		"a video that failed": {func(s *services.PlaybackState) {
			s.State, s.Error = store.StateError, services.CodeNotReleased
			s.Current.Video = true
		}, "Couldn't play this video."},
	} {
		r := newRig(t)
		r.show(30_000, c.mutate)
		if !r.tt.HasText(c.want) {
			t.Errorf("%s: no %q in %q", name, c.want, r.tt.Texts())
		}
	}
}

func TestTransportButtonsCallThePlaybackService(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	for _, c := range []struct{ button, call string }{
		{"Pause", "toggle"},
		{"Next", "next"},
		{"Previous", "prev"},
	} {
		r.tt.MustClick(c.button)
		got := r.svc.Wait(t, 1)
		if last := got[len(got)-1]; last != c.call {
			t.Errorf("%s sent %q, want %q", c.button, last, c.call)
		}
		r.h.Main.Drain()
	}
}

func TestPlayShowsLoadingAndOffersPlayWhenPaused(t *testing.T) {
	r := newRig(t)
	r.show(0, func(s *services.PlaybackState) { s.State = store.StatePaused })
	r.tt.Want("Play")
	r.tt.MustClick("Play")
	if got := r.svc.Wait(t, 1); got[0] != "toggle" {
		t.Errorf("sent %v", got)
	}
}

func TestEndOfQueueDisablesNextWithoutAReason(t *testing.T) {
	r := newRig(t)
	r.show(30_000, func(s *services.PlaybackState) { s.Controls.Next = false })
	_ = r.tt.Click("Next")
	if got := r.svc.Snapshot(); len(got) != 0 {
		t.Errorf("Next at the end of the queue sent %v", got)
	}
	r.tt.Want("Next")
}

func TestALiveStationKeepsPreviousAndNextOffSayingWhyAndPauseWorking(t *testing.T) {
	r := newRig(t)
	r.show(0, station)
	reason := "Not available while listening to a live station"
	tr := access.Read(t, r.tt.Tester)
	for _, name := range []string{"Previous", "Next"} {
		n, ok := tr.Find(ui.RoleButton, name)
		if !ok || n.Description != reason || !n.Has(access.Disabled) || !n.Has(access.Focusable) {
			t.Errorf("%s: %+v, want a disabled but focusable button described by the reason", name, n)
		}
		_ = r.tt.Click(name)
	}
	if got := r.svc.Snapshot(); len(got) != 0 {
		t.Fatalf("a live station's Previous/Next sent %v", got)
	}
	r.tt.Want("Live")
	r.tt.Lacks("Seek")
	r.tt.MustClick("Pause")
	if got := r.svc.Wait(t, 1); got[0] != "toggle" {
		t.Errorf("sent %v", got)
	}
}

func TestSeekingCommitsWhereThePointerLetsGo(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	b, ok := r.tt.Find("Seek")
	if !ok {
		t.Fatal("no seek slider")
	}
	r.tt.ClickAt(ui.Point{X: b.X + b.W*3/4, Y: b.Y + b.H/2})
	r.svc.Wait(t, 1)
	seeks := r.svc.Seeks()
	if len(seeks) != 1 || seeks[0] < 125_000 || seeks[0] > 145_000 {
		t.Fatalf("a click three quarters along a 3:00 song sought %v ms", seeks)
	}
	// The mirror shows the new position at once.
	if got := r.h.Env.Play.State().PositionMs; got != seeks[0] {
		t.Errorf("the mirror shows %d ms, want %d", got, seeks[0])
	}
}

func TestSeekingByKeyCommitsOnce(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	for range 12 {
		r.tt.Key(0, ui.KeyTab)
		if r.tt.Focused("Seek") {
			break
		}
	}
	if !r.tt.Focused("Seek") {
		t.Fatal("Tab never reached the seek slider")
	}
	r.tt.Key(0, ui.KeyRight)
	r.svc.Wait(t, 1)
	if seeks := r.svc.Seeks(); len(seeks) != 1 || seeks[0] != 31_000 {
		t.Errorf("an arrow sought %v, want one seek to 31000", seeks)
	}
}

func TestExpandAndCloseCallTheDesktopService(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	r.tt.MustClick("Open Sona")
	if got := r.desk.wait(t); got[len(got)-1] != "show main" {
		t.Errorf("Open Sona called %v", got)
	}
	r.tt.MustClick("Close mini player")
	if got := r.desk.wait(t); got[len(got)-1] != "close mini" {
		t.Errorf("Close called %v", got)
	}
}

func TestCloseIsOutermostOnTheSideThePlatformPutsIt(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	x := func(label string) float32 {
		b, ok := r.tt.Find(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		return b.X
	}
	if x("Close mini player") < x("Open Sona") {
		t.Error("Close is not the outer button at the end by default")
	}
	// macOS's inset title bar, and a desktop that puts Close first, lead.
	for name, wc := range map[string]services.WindowControls{
		"inset":      {Native: "inset"},
		"start side": {Native: "frame", Start: []string{"close"}, End: []string{"minimize"}},
	} {
		store.Set(r.h.Env.Queries, store.KeyCapabilities, services.Capabilities{WindowControls: wc})
		r.tt.Drain()
		if x("Close mini player") > x("Open Sona") {
			t.Errorf("%s: Close is not outermost at the start", name)
		}
		if x("Open Sona") > x("Song Title") {
			t.Errorf("%s: the buttons are not before the title", name)
		}
	}
}

func TestAFailedCommandIsSaidOnTheThirdLineForFourSecondsAndAnnouncedOnce(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	r.tt.Announcements()
	r.svc.Fail = services.ErrNotReleased
	_ = r.tt.Click("Pause")
	r.svc.Wait(t, 1)
	why := "Couldn't play or pause: " + i18n.ErrorText(services.CodeNotReleased)
	r.tt.Until("the notice", r.tt.Shows(why))
	r.tt.Lacks("The Album")
	got := r.tt.Announcements()
	if !slices.Contains(got, why) || countOf(got, why) != 1 {
		t.Errorf("announced %q, want %q once", got, why)
	}
	r.advance(3 * time.Second)
	r.tt.Want(why)
	if again := r.tt.Announcements(); slices.Contains(again, why) {
		t.Errorf("announced again: %q", again)
	}
	r.advance(1100 * time.Millisecond)
	r.tt.Lacks(why)
	r.tt.Want("The Album")
}

func countOf(l []string, s string) (n int) {
	for _, v := range l {
		if v == s {
			n++
		}
	}
	return n
}

func TestASignInFailureSaysToSignInInSona(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	r.svc.Fail = auth.ErrNotSignedIn
	_ = r.tt.Click("Next")
	r.svc.Wait(t, 1)
	r.tt.Until("the notice", r.tt.Shows("Couldn't skip: sign in to Apple Music in Sona"))
}

func TestARepeatedFailureStartsItsFourSecondsAgain(t *testing.T) {
	r := newRig(t)
	r.show(30_000)
	r.svc.Fail = errors.New("boom")
	_ = r.tt.Click("Next")
	r.svc.Wait(t, 1)
	msg := "Couldn't skip: " + i18n.ErrorText("")
	r.tt.Until("the notice", r.tt.Shows(msg))
	r.advance(3 * time.Second)
	_ = r.tt.Click("Next")
	r.svc.Wait(t, 1)
	r.tt.Until("a second notice", func() bool { return r.m.noticeID == 2 })
	r.advance(3 * time.Second)
	r.tt.Want(msg)
}

func TestTheMiniPlayerAnnouncesANewTrackPolitelyOnce(t *testing.T) {
	r := newRig(t)
	r.tt.Announcements()
	r.show(0, func(s *services.PlaybackState) {
		s.Current = &services.QueueItem{ID: "a", Name: "Yellow", Artist: "Coldplay"}
	})
	if got := r.tt.Announcements(); !slices.Equal(got, []string{"Now playing: Yellow by Coldplay"}) {
		t.Fatalf("announced %q", got)
	}
	r.tt.Frame()
	if got := r.tt.Announcements(); len(got) != 0 {
		t.Errorf("announced again: %q", got)
	}
	// A preview says so, and waits for the engine's report while loading.
	r.show(0, func(s *services.PlaybackState) {
		s.Current = &services.QueueItem{ID: "b", Name: "Clocks"}
		s.State = store.StateLoading
	})
	if got := r.tt.Announcements(); len(got) != 0 {
		t.Fatalf("announced while loading: %q", got)
	}
	r.show(0, func(s *services.PlaybackState) {
		s.Current = &services.QueueItem{ID: "b", Name: "Clocks"}
		s.Preview = true
	})
	if got := r.tt.Announcements(); !slices.Equal(got, []string{"Now playing a preview: Clocks"}) {
		t.Errorf("announced %q", got)
	}
}

// The sung line.

// lineAt is a lyric line from begin to end ms.
func lineAt(text string, begin, end int64) services.LyricLine {
	return services.LyricLine{BeginMs: begin, EndMs: end, Text: text, Agent: "v1", AgentType: "person"}
}

// withWords gives a line its text as words of 500 ms from its begin.
func withWords(l services.LyricLine) services.LyricLine {
	for i, w := range []string{"Hello ", "there ", "friend"} {
		b := l.BeginMs + int64(i)*500
		l.Words = append(l.Words, services.LyricWord{BeginMs: b, EndMs: b + 500, Text: w})
	}
	return l
}

func TestTheSungLineShowsTheLineBeingSungAndFallsBackBetweenLines(t *testing.T) {
	r := newRig(t)
	r.lyr.set(services.Lyrics{Timing: "Line", Lines: []services.LyricLine{
		lineAt("First line of the song", 1000, 3000),
		lineAt("Second line of the song", 5000, 7000),
		lineAt("Third line after a break", 15_000, 17_000),
	}})
	r.show(0)
	r.tt.Want("The Album") // before the first line
	r.advance(2 * time.Second)
	r.tt.Until("the first line", r.tt.Shows("First line of the song"))
	r.tt.Lacks("The Album")

	// The next line, on the timer that waits for it.
	r.advance(3 * time.Second)
	r.tt.Want("Second line of the song")
	r.tt.Lacks("First line of the song")

	// A break of three seconds or more rests the voice: the album is back.
	r.advance(4 * time.Second)
	r.tt.Want("The Album")
	r.tt.Lacks("Second line of the song")
	r.advance(6 * time.Second)
	r.tt.Want("Third line after a break")
}

func TestTheSungLineFollowsTheTimingOffset(t *testing.T) {
	r := newRig(t)
	r.lyr.set(services.Lyrics{Timing: "Line", Lines: []services.LyricLine{
		lineAt("First line of the song", 1000, 3000),
		lineAt("Second line of the song", 5000, 7000),
	}})
	r.show(4000)
	r.tt.Until("the first line", r.tt.Shows("First line of the song"))
	// Shown half a second later each press: two presses push the second line
	// past the position.
	lyricsync.Session().Nudge("1001", 1)
	lyricsync.Session().Nudge("1001", 1)
	r.h.Main.Drain()
	r.advance(600 * time.Millisecond)
	r.tt.Want("First line of the song")
	lyricsync.Session().Reset("1001")
	r.h.Main.Drain()
	r.advance(200 * time.Millisecond)
	r.tt.Want("Second line of the song")
}

func TestTheSungLineIsLeftToSyncedLyricsOfSongs(t *testing.T) {
	// Plain lyrics, a live station, a music video and a signed-out player show
	// the third line as it is.
	plain := services.Lyrics{Timing: "None", Lines: []services.LyricLine{{Text: "Plain words"}}}
	synced := services.Lyrics{Timing: "Line", Lines: []services.LyricLine{lineAt("Sung words", 0, 100_000)}}
	for name, c := range map[string]struct {
		lyr    services.Lyrics
		mutate func(*services.PlaybackState)
	}{
		"plain lyrics": {plain, nil},
		"a station":    {synced, station},
		"a video":      {synced, func(s *services.PlaybackState) { s.Current.Video = true }},
		"signed out":   {synced, func(s *services.PlaybackState) { s.AuthRequired = true }},
		"a failure":    {synced, func(s *services.PlaybackState) { s.State, s.Error = store.StateError, services.CodeNotReleased }},
	} {
		r := newRig(t)
		r.lyr.set(c.lyr)
		var mutate []func(*services.PlaybackState)
		if c.mutate != nil {
			mutate = append(mutate, c.mutate)
		}
		r.show(1000, mutate...)
		r.tt.Drain()
		r.tt.Frame()
		r.tt.Lacks("Sung words", "Plain words")
		if t.Failed() {
			t.Fatalf("%s showed lyrics", name)
		}
	}
}

func TestTheSungLineLightsWordsWholeAsTheyBegin(t *testing.T) {
	words := withWords(lineAt("Hello there friend", 1000, 4000))
	for _, c := range []struct {
		at       int64
		lit      int
		wantNext int64
	}{
		{999, 0, 1},
		{1000, 1, 500},
		{1499, 1, 1},
		{1500, 2, 500},
		{2000, 3, lyricsync.Never},
		{9000, 3, lyricsync.Never},
	} {
		lit, next := litWords(words.Words, c.at)
		if lit != c.lit || next != c.wantNext {
			t.Errorf("at %d ms: %d lit, next in %d; want %d, %d", c.at, lit, next, c.lit, c.wantNext)
		}
	}
	// And the line shows as its words, whole.
	r := newRig(t)
	r.lyr.set(services.Lyrics{Timing: "Word", Lines: []services.LyricLine{words}})
	r.show(1200)
	r.tt.Until("the line", r.tt.Shows("Hello", "there", "friend"))
}

// The shell's contract.

func TestTheModuleOffersTheContentTheButtonAndTheShortcut(t *testing.T) {
	env := uitest.New(t, uitest.Bare()).Env
	mod := New(env)
	if mod.ID != "miniplayer" || mod.Slots.Mini == nil {
		t.Fatalf("module %q, mini content %v", mod.ID, mod.Slots.Mini != nil)
	}
	if len(mod.Shortcuts) != 1 {
		t.Fatalf("shortcuts %d", len(mod.Shortcuts))
	}
	s := mod.Shortcuts[0]
	if s.ID != "miniplayer.toggle" || s.Label() != "Show the mini player" || s.Group != "view" ||
		!slices.Equal(s.Keys, []string{"Ctrl+Shift+M"}) || s.Keywords() != "compact small window" || s.Run == nil {
		t.Errorf("shortcut %+v", s)
	}
	if env.PlayerControls.Empty() {
		t.Error("no Mini player button in the player bar's controls")
	}
}

// barRig is the player bar's controls as the bar builds them, with the toasts.
type barRig struct {
	tt   *uitest.Session
	desk *fakeDesk
	mod  module.Module
}

func newBarRig(t *testing.T) *barRig {
	t.Helper()
	h := uitest.New(t, uitest.Bare())
	b := &barRig{desk: newDesk()}
	b.mod = New(h.Env)
	// The module's own state, over fakes.
	m := newMini(h.Env)
	m.desk = b.desk
	h.Env.PlayerControls = module.Point{}
	h.Env.PlayerControls.Add(controlOrder, m.button)
	b.mod.Shortcuts[0].Run = m.toggle
	b.tt = h.Tester(t, func() {
		c := ui.Current()
		c.DisableAnimations()
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { h.Env.PlayerControls.Build() })
		kit.Toaster()
	}, 400, 100)
	return b
}

func TestTheBarsMiniPlayerButtonTogglesTheMiniPlayer(t *testing.T) {
	b := newBarRig(t)
	b.tt.MustClick("Mini player")
	if got := b.desk.wait(t); got[len(got)-1] != "toggle mini" {
		t.Errorf("called %v", got)
	}
	// The shortcut does the same.
	b.mod.Shortcuts[0].Run()
	if got := b.desk.wait(t); len(got) != 2 || got[1] != "toggle mini" {
		t.Errorf("the shortcut called %v", got)
	}
}

// The mini player over the real playback coordinator, as the bar's flow test.

func TestTheMiniPlayerPlaysPausesAndSkipsThroughTheCoordinator(t *testing.T) {
	h := uitest.New(t)
	mod := New(h.Env)
	pb := services.Service[services.PlaybackService](h.Env.Core)
	h.Env.Play.Seed(pb.State(), pb.Queue())
	tt := h.Tester(t, func() { mod.Slots.Mini() }, 420, 132)
	refs := []services.TrackRef{
		{ID: fixture.SongLibraryID(1, 0), Source: services.SourceLibrary},
		{ID: fixture.SongLibraryID(1, 1), Source: services.SourceLibrary},
	}
	if err := pb.PlayItems(context.Background(), refs, 0, services.PlayFrom{Kind: "album", ID: fixture.AlbumLibraryID(1)}); err != nil {
		t.Fatal(err)
	}
	tt.Until("the first song playing", tt.Shows("Pause"))
	hasCall := func(prefix string) bool {
		for _, c := range h.Engine.Calls() {
			if len(c) >= len(prefix) && c[:len(prefix)] == prefix {
				return true
			}
		}
		return false
	}
	tt.MustClick("Pause")
	paused, playing := tt.ShowsExactly("Play"), tt.ShowsExactly("Pause")
	tt.Until("the engine paused and the mini player offering Play", func() bool { return hasCall("pause") && paused() })
	tt.MustClick("Play")
	tt.Until("the engine resumed and the mini player offering Pause", func() bool { return hasCall("resume") && playing() })
	before := len(h.Engine.Played())
	tt.MustClick("Next")
	tt.Until("the second song played", func() bool { return len(h.Engine.Played()) > before })
}

// The button follows the player bar's queue button (v0.2.0's order: Private,
// Sleep, Lyrics, Queue, Mini player, Equaliser).
func TestTheButtonComesAfterTheQueueButton(t *testing.T) {
	if controlOrder < module.ControlsAfterQueue {
		t.Errorf("order %d puts the Mini player button before the queue's", controlOrder)
	}
}

// The line along the window's foot follows the clock a fraction of a pixel
// at a time, in every frame, between the views the seconds build; it asks
// for nothing while the song is paused.
func TestTheMiniPlayersLineFollowsTheClockFrameByFrame(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	r := newRig(t)
	r.show(30_000)
	r.advance(time.Second) // what the first frames set going has run out
	r.show(30_000)
	amber := theme.C("amber")
	satAmber := float64(max(amber.R, amber.G, amber.B) - min(amber.R, amber.G, amber.B))
	line := func() float64 { // the amber of the window's last row, in pixels
		img := r.tt.Image()
		y := img.Bounds().Dy() - 1
		var sum float64
		for x := 0; x < img.Bounds().Dx(); x++ {
			c := img.RGBAAt(x, y)
			sum += min(float64(max(c.R, c.G, c.B)-min(c.R, c.G, c.B))/satAmber, 1)
		}
		return sum
	}
	const frame = time.Second / 60
	prev := line()
	first, changed, widest := prev, 0, 0.0
	for range 60 {
		r.h.Clock.Advance(frame)
		r.tt.Advance(frame)
		if l := line(); l > prev+0.001 {
			changed++
			widest = max(widest, l-prev)
			prev = l
		}
	}
	// 420 px in 180 s. The CPU rasteriser takes a quarter of a pixel of edge
	// as a step, so the line changes in some frames and not in all: nine times
	// in a second, by a quarter of a pixel each, where the 250 ms tick moved
	// it four times by more than half of one.
	if want := 420.0 / 180; math.Abs(prev-first-want) > 0.25*want {
		t.Errorf("the line grew %.2f px in a second, want about %.2f", prev-first, want)
	}
	if changed < 7 || widest > 0.4 {
		t.Errorf("the line changed in %d of 60 frames, by %.2f px at most: it steps", changed, widest)
	}

	r.show(30_000, func(s *services.PlaybackState) { s.State = store.StatePaused })
	r.advance(time.Second)
	for range 20 {
		r.h.Clock.Advance(50 * time.Millisecond)
		r.tt.Advance(50 * time.Millisecond)
		if r.tt.FrameRequested() {
			t.Fatal("a paused mini player asks for frames")
		}
	}
}

// The artist is the player bar's links: a song with several artists offers
// them in a chooser, and the one chosen opens in the main window, which comes
// back first.
func TestTheArtistOfSeveralOpensAChooserInTheMainWindow(t *testing.T) {
	r := newRig(t)
	nav := &uitest.Nav{}
	r.h.Env.Nav, r.h.Env.HasRoute = nav, func(string) bool { return true }
	r.show(30_000, func(s *services.PlaybackState) {
		s.Current.Artist = "Mia & Di Lemma"
		s.Current.Artists = []services.Artist{{ID: "ar.1", Name: "Mia"}, {ID: "ar.2", Name: "Di Lemma"}}
	})
	tr := access.Read(t, r.tt.Tester)
	if b, ok := tr.Find(ui.RoleMenuButton, "Mia & Di Lemma"); !ok || b.HasPopup != ui.PopupMenu {
		t.Fatalf("no artist chooser:\n%s", tr.Dump())
	}
	r.tt.MustClick("Mia & Di Lemma")
	r.tt.Frame()
	r.tt.MustClick("Di Lemma")
	r.tt.Until("the second artist's page", func() bool { return nav.Last() == "/artist/ar.2" })
	if got := r.desk.wait(t); got[len(got)-1] != "show main" {
		t.Errorf("the main window was not brought back: %v", got)
	}
}

package player

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

// hangGuard is how long a test waits for state before it calls the wait
// hung. It is no part of what a test checks, so it is far longer than a
// loaded machine needs.
const hangGuard = 30 * time.Second

// routed makes every page a registered one, or none.
func routed(r *rig, all bool) *uitest.Nav {
	nav := &uitest.Nav{}
	r.env.Nav = nav
	r.env.HasRoute = func(string) bool { return all }
	return nav
}

func TestTitleAndArtistLinkToPagesThatExist(t *testing.T) {
	r := newRig(t, true)
	nav := routed(r, true)
	r.seed(func(s *services.PlaybackState) {
		s.Current.AlbumID, s.Current.ArtistID = "al.9", "ar.7"
	})
	r.tt.MustClick("Song Title")
	r.tt.MustClick("The Artist")
	r.tt.MustClick("The Album")
	if want := []string{"/album/al.9?song=i.1", "/artist/ar.7", "/album/al.9"}; !slices.Equal(nav.Pushed, want) {
		t.Errorf("pushed %q, want %q", nav.Pushed, want)
	}
	if !r.tt.HasText("The Album") {
		t.Errorf("the album is missing: %q", r.tt.Texts())
	}
}

func TestLinksArePlainTextWithoutTheirPage(t *testing.T) {
	r := newRig(t, true)
	nav := routed(r, false)
	r.seed(func(s *services.PlaybackState) {
		s.Current.AlbumID, s.Current.ArtistID = "al.9", "ar.7"
	})
	_ = r.tt.Click("Song Title")
	if len(nav.Pushed) != 0 {
		t.Errorf("pushed %q for a page that is not ported", nav.Pushed)
	}
	if !r.tt.HasText("The Artist · The Album") {
		t.Errorf("the line is not whole: %q", r.tt.Texts())
	}
}

func TestTitleLinksOfStationsAndVideos(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*services.QueueItem)
		want string
	}{
		{"a station", func(q *services.QueueItem) { q.Live = true }, "/station/i.1"},
		{"a music video", func(q *services.QueueItem) { q.Video, q.CatalogID = true, "mv.5" }, "/music-video/mv.5"},
		{"a broadcaster", func(q *services.QueueItem) { q.Live, q.Broadcast = true, true }, ""},
	} {
		r := newRig(t, true)
		nav := routed(r, true)
		r.seed(func(s *services.PlaybackState) { tc.mut(s.Current) })
		_ = r.tt.Click("Song Title")
		got := ""
		if len(nav.Pushed) > 0 {
			got = nav.Pushed[0]
		}
		if got != tc.want {
			t.Errorf("%s: pushed %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCoverButtonOpensAndClosesNowPlaying(t *testing.T) {
	r := newRig(t, true)
	r.tt.Frame()
	if _, ok := r.tt.Find("Nothing playing"); !ok {
		t.Fatalf("no disabled cover button while idle: %q", r.tt.Texts())
	}
	_ = r.tt.Click("Nothing playing")
	if r.p.ui.overlay.Peek() != overlayNone {
		t.Error("an idle cover opened now playing")
	}
	r.seed()
	r.tt.MustClick("Open now playing")
	r.tt.Frame()
	if r.p.ui.overlay.Peek() != overlayNowPlaying {
		t.Fatalf("overlay %v", r.p.ui.overlay.Peek())
	}
	if err := r.tt.Click("Close now playing"); err != nil {
		t.Fatalf("the button should now close it: %v", err)
	}
	if r.p.ui.overlay.Peek() != overlayNone {
		t.Errorf("overlay %v after closing", r.p.ui.overlay.Peek())
	}
}

func TestQueueToggleShowsAndHidesTheQueue(t *testing.T) {
	r := newRig(t, true)
	r.seed()
	if r.p.ui.queueOpen.Peek() {
		t.Fatal("the queue starts open")
	}
	r.tt.MustClick("Queue")
	r.tt.Frame()
	if !r.p.ui.queueOpen.Peek() {
		t.Error("the Queue button did not show the queue")
	}
	_ = r.tt.Click("Queue")
	if r.p.ui.queueOpen.Peek() {
		t.Error("the Queue button did not hide the queue")
	}
}

func TestLyricsButtonIsOfferedUnlessAMusicVideoPlays(t *testing.T) {
	r := newRig(t, true)
	r.seed()
	_, shown := r.tt.Find("Lyrics")
	if shown != !r.p.videoPlaying() {
		t.Errorf("Lyrics button shown %v, videoPlaying %v", shown, r.p.videoPlaying())
	}
}

// fakeRatings is the library service behind the rating buttons.
// wait blocks until a call was made.
func (f *fakeRatings) wait(t *testing.T) {
	t.Helper()
	select {
	case <-f.done:
	case <-time.After(hangGuard):
		t.Fatal("the rating call never came")
	}
}

type fakeRatings struct {
	mu     sync.Mutex
	state  services.ItemState
	calls  []string
	failed error
	done   chan struct{}
}

func (f *fakeRatings) States(context.Context, []services.ItemRef) ([]services.ItemState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return []services.ItemState{f.state}, nil
}

func (f *fakeRatings) record(call string, on bool, value int) (services.ItemState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := f.state
	f.calls = append(f.calls, fmt.Sprint(call, " ", on))
	if f.failed == nil {
		st.Rating = 0
		if on {
			st.Rating = value
		}
		f.state = st
	}
	f.done <- struct{}{}
	return st, f.failed
}

func (f *fakeRatings) Remove(context.Context, services.ItemRef) (services.ItemState, error) {
	return services.ItemState{}, nil
}

func (f *fakeRatings) Add(context.Context, string, []string) error { return nil }

func (f *fakeRatings) Favorite(_ context.Context, r services.ItemRef, on bool) (services.ItemState, error) {
	return f.record("favorite "+r.ID, on, 1)
}

func (f *fakeRatings) SuggestLess(_ context.Context, r services.ItemRef, on bool) (services.ItemState, error) {
	return f.record("suggest-less "+r.ID, on, -1)
}

func ratedRig(t *testing.T, state services.ItemState) (*rig, *fakeRatings) {
	t.Helper()
	r := newRig(t, true)
	f := &fakeRatings{state: state, done: make(chan struct{}, 8)}
	r.env.ItemStates = kit.NewItemStates(r.env.Queries, r.env.Post, f)
	r.seed(func(s *services.PlaybackState) { s.Current.CatalogID = "100" })
	// The buttons are disabled until Go has answered the (batched) state load.
	r.tt.Until("the item states", func() bool {
		return r.env.ItemStates.Use(kit.StateSongs, kit.StateItem{ID: "i.1", CatalogID: "100"}).HasData
	})
	return r, f
}

// until runs the main thread's posted work and frames until the element
// shows.
func (r *rig) until(t *testing.T, name string) {
	t.Helper()
	r.tt.Until(fmt.Sprintf("%q", name), func() bool {
		_, ok := r.tt.Find(name)
		return ok
	})
}

func TestRatingButtonsFavouriteTheSong(t *testing.T) {
	r, f := ratedRig(t, services.ItemState{Kind: "songs", ID: "i.1"})
	r.until(t, "Favourite Song Title")
	if _, ok := r.tt.Find("Suggest less like Song Title"); ok {
		t.Error("the bar's compact buttons show Suggest Less")
	}
	r.tt.MustClick("Favourite Song Title")
	f.wait(t)
	r.until(t, "Undo favourite for Song Title")
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.calls, []string{"favorite i.1 true"}) {
		t.Errorf("calls %q", f.calls)
	}
}

func TestRatingButtonsUndoAFavourite(t *testing.T) {
	r, f := ratedRig(t, services.ItemState{Kind: "songs", ID: "i.1", Rating: 1})
	r.until(t, "Undo favourite for Song Title")
	_ = r.tt.Click("Undo favourite for Song Title")
	f.wait(t)
	r.until(t, "Favourite Song Title")
}

// inBubble runs a test body in a synctest bubble on one core: MyGo's rasteriser
// shares helper goroutines between frames, and a helper (or the WaitGroup it
// signals) that belongs to a bubble breaks the next frame drawn outside it. One
// core draws without helpers.
func inBubble(t *testing.T, body func(*testing.T)) {
	t.Helper()
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	synctest.Test(t, body)
}

func TestNoRatingButtonsForLiveVideoOrUnknownSongs(t *testing.T) {
	for name, mut := range map[string]func(*services.QueueItem){
		"live":  func(q *services.QueueItem) { q.CatalogID, q.Live = "100", true },
		"video": func(q *services.QueueItem) { q.CatalogID, q.Video = "100", true },
		"none":  func(q *services.QueueItem) {},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				r := newRig(t, true)
				r.env.ItemStates = kit.NewItemStates(r.env.Queries, r.env.Post, &fakeRatings{done: make(chan struct{}, 8)})
				r.seed(func(s *services.PlaybackState) { mut(s.Current) })
				r.tt.Quiesce() // the state load, if one was started, has answered
				if _, ok := r.tt.Find("Favourite Song Title"); ok {
					t.Errorf("%s: Favourite shown", name)
				}
			})
		})
	}
}

func TestFavouriteShortcutTogglesTheRating(t *testing.T) {
	r, f := ratedRig(t, services.ItemState{Kind: "songs", ID: "i.1", Rating: 1})
	r.p.toggleFavourite()
	// The state arrives on a goroutine and the change is posted to the main thread.
	for done := false; !done; {
		r.h.Main.Drain()
		select {
		case <-f.done:
			done = true
		case <-time.After(5 * time.Millisecond):
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.calls, []string{"favorite i.1 false"}) {
		t.Errorf("a favourite should be undone: %q", f.calls)
	}
}

func TestFavouriteShortcutIgnoresWhatCannotBeRated(t *testing.T) {
	inBubble(t, favouriteShortcutIgnoresWhatCannotBeRated)
}

func favouriteShortcutIgnoresWhatCannotBeRated(t *testing.T) {
	r, f := ratedRig(t, services.ItemState{})
	r.seed(func(s *services.PlaybackState) { s.Current.Live = true })
	r.p.toggleFavourite()
	r.tt.Quiesce() // a call that got through has run by now
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 0 {
		t.Errorf("calls %q for live radio", f.calls)
	}
}

func TestFavouriteAndQueueShortcutsExist(t *testing.T) {
	r := newRig(t, true)
	got := map[string]string{}
	for _, s := range r.p.shortcuts() {
		got[s.ID] = fmt.Sprint(s.Group, s.Keys)
	}
	if got["player.favourite"] != "playback[F]" || got["player.queue"] != "view[Q]" {
		t.Errorf("shortcuts %v", got)
	}
}

func TestSignInAgainOpensTheAccountDialog(t *testing.T) {
	r := newRig(t, true)
	r.env.Surfaces = store.NewSurfaces()
	r.seed(func(s *services.PlaybackState) { s.AuthRequired = true })
	r.tt.MustClick("Sign in again to keep playing")
	if !r.env.Surfaces.AccountOpen() {
		t.Error("the sign-in line did not open the account dialog")
	}
}

func TestVideoItemShowsTheVideoButtonInsteadOfLyricsAndTheCoverOpensIt(t *testing.T) {
	r := newRig(t, true)
	r.seed(func(s *services.PlaybackState) { s.Current.Video = true })
	if _, ok := r.tt.Find("Lyrics"); ok {
		t.Error("a music video still shows Lyrics")
	}
	if _, ok := r.tt.Find("Show video"); !ok {
		t.Fatalf("no Show video: %q", r.tt.Texts())
	}
	r.tt.MustClick("Show video")
	if !r.env.Video.IsOpen() {
		t.Error("Show video did not open the video")
	}
	r.env.Video.Close()
	r.tt.Frame()
	r.tt.MustClick("Show video")
}

func TestANewVideoItemOpensTheVideoView(t *testing.T) {
	r := newRig(t, true)
	r.p.init()
	st := store.EmptyState()
	st.State = store.StatePlaying
	st.Current = &services.QueueItem{UID: 7, ID: "mv.1", Name: "Clip", Video: true}
	r.env.Bus.Emit(services.EventPlaybackState, st)
	r.h.Main.Drain()
	if !r.env.Video.IsOpen() {
		t.Fatal("a new video item did not open the view")
	}
	r.env.Video.Close()
	r.env.Bus.Emit(services.EventPlaybackState, st)
	r.h.Main.Drain()
	if r.env.Video.IsOpen() {
		t.Error("the same item reopened the view")
	}
}

// A video that is paused (a restored queue's first state) or failed does not
// pop the view open; the next one that starts loading does.
func TestAPausedOrRestoredVideoDoesNotOpenTheVideoView(t *testing.T) {
	r := newRig(t, true)
	r.p.init()
	for _, state := range []string{store.StatePaused, store.StateError} {
		st := store.EmptyState()
		st.State = state
		st.Current = &services.QueueItem{UID: 7, ID: "mv.1", Name: "Clip", Video: true}
		r.env.Bus.Emit(services.EventPlaybackState, st)
		r.h.Main.Drain()
		if r.env.Video.IsOpen() {
			t.Fatalf("a %v video opened the view", state)
		}
	}
	st := store.EmptyState()
	st.State = store.StateLoading
	st.Current = &services.QueueItem{UID: 8, ID: "mv.2", Name: "Clip 2", Video: true}
	r.env.Bus.Emit(services.EventPlaybackState, st)
	r.h.Main.Drain()
	if !r.env.Video.IsOpen() {
		t.Error("a loading video did not open the view")
	}
}

func TestAlbumLinkIsIndependentOfTheArtist(t *testing.T) {
	r := newRig(t, true)
	nav := routed(r, true)
	r.seed(func(s *services.PlaybackState) { s.Current.AlbumID = "al.9" })
	r.tt.MustClick("The Album")
	if want := []string{"/album/al.9"}; !slices.Equal(nav.Pushed, want) {
		t.Errorf("pushed %q, want %q", nav.Pushed, want)
	}
	if !r.tt.HasText("The Artist") {
		t.Errorf("the artist is missing: %q", r.tt.Texts())
	}
}

func TestNoAlbumLinkWithoutAnIDOrRoute(t *testing.T) {
	r := newRig(t, true)
	nav := routed(r, true)
	r.seed(func(s *services.PlaybackState) { s.Current.ArtistID = "ar.7" })
	_ = r.tt.Click("The Album")
	if len(nav.Pushed) != 0 {
		t.Errorf("pushed %q for an album with no id", nav.Pushed)
	}
}

// stayArtists are the artists of "STAY", whose credit Apple writes
// "The Kid LAROI & Justin Bieber".
var stayArtists = []services.Artist{{ID: "1435848034", Name: "The Kid LAROI"}, {ID: "320569549", Name: "Justin Bieber"}}

const stayCredit = "The Kid LAROI & Justin Bieber"

// A song of several artists shows Apple's artist string in the bar as a menu
// button; choosing it lists the artists, and each opens its own page, with
// the album link beside it unchanged.
func TestSeveralArtistsInTheBarOpenAChooserThatNavigates(t *testing.T) {
	r := newRig(t, true)
	nav := routed(r, true)
	r.seed(func(s *services.PlaybackState) {
		s.Current.Artist, s.Current.ArtistID, s.Current.Artists = stayCredit, "1435848034", stayArtists
		s.Current.AlbumID = "al.9"
	})
	tr := access.Read(t, r.tt.Tester)
	btn, ok := tr.Find(ui.RoleMenuButton, stayCredit)
	if !ok || btn.HasPopup != ui.PopupMenu || !btn.Has(access.Focusable) {
		t.Fatalf("no menu button for the credit:\n%s", tr.Dump())
	}
	if _, ok := tr.Find(ui.RoleLink, "The Album"); !ok {
		t.Errorf("the album link is gone:\n%s", tr.Dump())
	}
	r.tt.MustClick(stayCredit)
	if len(nav.Pushed) != 0 {
		t.Fatalf("opening the chooser went to %q", nav.Pushed)
	}
	tr = access.Read(t, r.tt.Tester)
	for _, name := range []string{"The Kid LAROI", "Justin Bieber"} {
		if _, ok := tr.Find(ui.RoleMenuItem, name); !ok {
			t.Fatalf("no menu item %q:\n%s", name, tr.Dump())
		}
	}
	r.tt.MustClick("Justin Bieber")
	r.tt.Pump(3, 50*time.Millisecond)
	if want := []string{"/artist/320569549"}; !slices.Equal(nav.Pushed, want) {
		t.Errorf("pushed %q, want %q", nav.Pushed, want)
	}
}

// One artist stays the plain link it was, even when Apple's list names it.
func TestOneArtistInTheBarStaysALink(t *testing.T) {
	r := newRig(t, true)
	nav := routed(r, true)
	r.seed(func(s *services.PlaybackState) {
		s.Current.ArtistID, s.Current.Artists = "3296287", []services.Artist{{ID: "3296287", Name: "The Artist"}}
	})
	tr := access.Read(t, r.tt.Tester)
	if _, ok := tr.Find(ui.RoleLink, "The Artist"); !ok {
		t.Fatalf("the artist is not a link:\n%s", tr.Dump())
	}
	if _, ok := tr.Find(ui.RoleMenuButton, "The Artist"); ok {
		t.Error("one artist has a menu button")
	}
	r.tt.MustClick("The Artist")
	if want := []string{"/artist/3296287"}; !slices.Equal(nav.Pushed, want) {
		t.Errorf("pushed %q, want %q", nav.Pushed, want)
	}
}

type fakeCatalogArtists struct{ ids chan []string }

func (f fakeCatalogArtists) SongArtists(_ context.Context, ids []string) (map[string][]services.Artist, error) {
	f.ids <- ids
	return map[string][]services.Artist{"1001": stayArtists}, nil
}

// A song played from the library knows its library artist only: the bar looks
// up the catalogue copy and then offers every artist.
func TestALibrarySongInTheBarGetsItsCataloguesArtists(t *testing.T) {
	r := newRig(t, true)
	routed(r, true)
	f := fakeCatalogArtists{ids: make(chan []string, 4)}
	r.env.SongArtists = kit.NewSongArtists(f, r.env.Post)
	r.seed(func(s *services.PlaybackState) {
		s.Current.CatalogID, s.Current.Artist, s.Current.ArtistID = "1001", stayCredit, "r.7"
	})
	if _, ok := access.Read(t, r.tt.Tester).Find(ui.RoleLink, stayCredit); !ok {
		t.Fatal("before the lookup the library artist is a link")
	}
	r.tt.Until("the chooser", func() bool {
		_, ok := access.Read(t, r.tt.Tester).Find(ui.RoleMenuButton, stayCredit)
		return ok
	})
	if got := <-f.ids; !slices.Equal(got, []string{"1001"}) {
		t.Errorf("looked up %v, want the catalogue song", got)
	}
}

// The bar's chooser open over a collaboration, light and dark: the menu opens
// above the bar, its start under the credit.
func TestBarChooserGolden(t *testing.T) {
	if err := theme.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		opts []uitest.Option
	}{
		{"player-chooser-light", nil},
		{"player-chooser-dark", []uitest.Option{uitest.Dark()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRigOptions(t, true, 1132, nil, tc.opts...)
			routed(r, true)
			r.seed(func(s *services.PlaybackState) {
				s.State = store.StatePaused
				s.Current.Artist, s.Current.ArtistID, s.Current.Artists = stayCredit, "1435848034", stayArtists
				s.Current.AlbumID = "al.9"
			})
			r.tt.MustClick(stayCredit)
			r.tt.Pump(8, 50*time.Millisecond)
			uitest.Golden(t, r.tt.Image(), tc.name)
		})
	}
}

// The Spatial badge, Dolby's double-D, shows only while the current item
// plays as its Spatial Audio rendition, and says what it means to assistive
// technology.
func TestBarSpatialBadgeFollowsTheState(t *testing.T) {
	r := newRig(t, true)
	badge := func() (access.Node, bool) { return access.Read(t, r.tt.Tester).Find(ui.RoleImage, "Dolby Atmos") }
	if _, ok := badge(); ok {
		t.Fatal("the badge shows for a stereo song")
	}
	r.seed(func(s *services.PlaybackState) { s.Spatial = true })
	n, ok := badge()
	if !ok {
		t.Fatalf("no badge for a spatial song: %q", r.tt.Texts())
	}
	if n.Description == "" {
		t.Errorf("the badge has no description: %+v", n)
	}
	if r.tt.HasText("Spatial") {
		t.Errorf("the badge reads as words, not the symbol: %q", r.tt.Texts())
	}
	r.seed(func(s *services.PlaybackState) { s.Spatial = false })
	if _, ok := badge(); ok {
		t.Fatal("the badge stays after the song stops being spatial")
	}
}

// The bar with the badge beside the title, light and dark.
func TestBarSpatialGolden(t *testing.T) {
	if err := theme.RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		opts []uitest.Option
	}{
		{"player-spatial-light", nil},
		{"player-spatial-dark", []uitest.Option{uitest.Dark()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRigOptions(t, true, 1132, nil, tc.opts...)
			r.seed(func(s *services.PlaybackState) {
				s.State = store.StatePaused
				s.Spatial = true
			})
			r.tt.Pump(8, 50*time.Millisecond)
			uitest.Golden(t, r.tt.Image(), tc.name)
		})
	}
}

// The artist and the album give way to each other (each ellipsised) but the
// " · " between them never does: it keeps its whole width, with its spaces,
// between the two, whether the artist is a link or a chooser, at the bar's
// normal width and a narrow one.
func TestBarSeparatorStaysWholeBetweenArtistAndAlbum(t *testing.T) {
	var natural float32
	measure := func() {
		sub := theme.Current().Type["sub"]
		w := func(s string) float32 {
			return ui.ShapeText(s, style.Of(style.Font(theme.FontFamily), style.FontSize(sub.Size), style.FontWeight(int(sub.Weight))), 0).Width
		}
		natural = w("x · x") - 2*w("x") // the spaces count: a bare measure drops them
	}
	for name, artists := range map[string]func(*services.QueueItem){
		"link":    func(q *services.QueueItem) { q.Artist, q.ArtistID = stayCredit, "1435848034" },
		"chooser": func(q *services.QueueItem) { q.Artist, q.ArtistID, q.Artists = stayCredit, "1435848034", stayArtists },
	} {
		for _, width := range []int{1132, 700, 560} {
			r := newRigSized(t, true, width, measure)
			routed(r, true)
			r.seed(func(s *services.PlaybackState) {
				artists(s.Current)
				s.Current.Album, s.Current.AlbumID = "A Rather Long Album Title", "al.9"
			})
			a, okA := r.tt.Find(stayCredit)
			sep, okS := r.tt.Find(" · ")
			al, okL := r.tt.Find("A Rather Long Album Title")
			if !okA || !okS || !okL {
				t.Fatalf("%s at %d: artist %v, separator %v, album %v in %q", name, width, okA, okS, okL, r.tt.Texts())
			}
			if natural < 8 {
				t.Fatalf("measured a separator of %v wide", natural)
			}
			// The text rects are trimmed to their ink: what lies between the
			// artist's and the album's is the separator's whole box.
			if gap := al.X - (a.X + a.W); gap < natural-0.5 {
				t.Errorf("%s at %d: %.1f between the artist and the album, the separator's text %.1f: it was shrunk and clips its dot", name, width, gap, natural)
			}
			if a.X+a.W > sep.X+0.5 || sep.X+sep.W > al.X+0.5 || a.W < 20 || al.W < 20 {
				t.Errorf("%s at %d: artist %v, separator %v, album %v are not in a row, each with room", name, width, a, sep, al)
			}
		}
	}
}

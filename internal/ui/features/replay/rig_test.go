package replay

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/fixture"
)

// signedIn is the status of an account that can read Replay.
var signedIn = services.AuthStatus{State: "signed_in", StorefrontID: "gb"}

// recorder notes what was played.
type recorder struct {
	mu  sync.Mutex
	got []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	r.got = append(r.got, s)
	r.mu.Unlock()
}

func (r *recorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

// rig is the page over a full Env: the fake service behind it, a router and a
// tester.
type rig struct {
	t      *testing.T
	h      *uitest.Harness
	r      *replay
	api    *fakeAPI
	snd    *fakeSound
	router *ui.Router
	tt     *uitest.Session
	ctx    *ui.Context
	rec    *recorder
	// shuffled are the playlists whose songs the page asked for.
	shuffled chan string
}

type rigOpt func(*rigSetup)

type rigSetup struct {
	api    func(*fakeAPI)
	sound  func(*fakeSound)
	auth   services.AuthStatus
	motion **kit.MotionPolicy
}

// withMotion gives the window a motion policy of its own, which the test can
// hide and show.
func withMotion(into **kit.MotionPolicy) rigOpt { return func(s *rigSetup) { s.motion = into } }

func withAPI(f func(*fakeAPI)) rigOpt        { return func(s *rigSetup) { s.api = f } }
func withSound(f func(*fakeSound)) rigOpt    { return func(s *rigSetup) { s.sound = f } }
func withAuth(st services.AuthStatus) rigOpt { return func(s *rigSetup) { s.auth = st } }
func withShuffle(r *rig) func(context.Context, kit.Item) ([]services.Song, error) {
	return func(_ context.Context, it kit.Item) ([]services.Song, error) {
		r.shuffled <- it.Playlist().ID
		return []services.Song{{ID: "s1", CatalogID: "s1", Name: "Glass Harbour", Playable: true}}, nil
	}
}

// newRig is the page at start (a route: "/replay?period=year-2025") in a w×h
// window.
func newRig(t *testing.T, start string, w, hgt int, opts ...rigOpt) *rig {
	t.Helper()
	setup := rigSetup{auth: signedIn}
	for _, o := range opts {
		o(&setup)
	}
	api := newFake()
	if setup.api != nil {
		setup.api(api)
	}
	snd := newFakeSound()
	if setup.sound != nil {
		setup.sound(snd)
	}
	h := uitest.New(t, uitest.Empty())
	env := h.Env
	snd.emit = func(st services.ReelSoundState) { env.Bus.Emit(services.EventReelSound, st) }
	if setup.motion != nil {
		*setup.motion = kit.NewTestMotionPolicy(h.Main.Post, nil)
		env.Motion = *setup.motion
		t.Cleanup((*setup.motion).Close)
	}
	rg := &rig{t: t, h: h, api: api, snd: snd, router: ui.NewRouter(start), rec: &recorder{}, shuffled: make(chan string, 4)}
	env.Nav = rg.router
	env.HasRoute = func(p string) bool {
		for _, prefix := range []string{"/album/", "/playlist/", "/station/", "/artist/", "/song/", "/replay"} {
			if len(p) >= len(prefix) && p[:len(prefix)] == prefix {
				return true
			}
		}
		return false
	}
	for _, kind := range []string{"album", "playlist", "station", "song"} {
		env.Players.Register(kind, func(it services.Item) { rg.rec.add(it.Kind + ":" + it.ID) })
	}
	// Every kind has a menu, so each row builds its more button.
	for _, k := range []kit.ItemKind{kit.KindAlbum, kit.KindPlaylist, kit.KindStation, kit.KindSong, kit.KindArtist} {
		env.Actions.Register(kit.ActionDef{
			ID: "test." + string(k), Target: k, Group: kit.GroupItem,
			Label: func(*kit.ActionContext) string { return "Do something" },
			Run:   func(*kit.ActionContext) {},
		})
	}
	store.Set(env.Queries, store.KeyAuth, setup.auth)
	rg.r = newReplay(env, api)
	rg.r.snd = snd
	rg.r.now = func() time.Time { return now }
	rg.r.tracks = withShuffle(rg)
	rg.r.init()
	rg.tt = h.Tester(t, func() {
		c := ui.Current()
		rg.ctx = c
		c.DisableAnimations() // frames settle at once; motion is not what these tests check
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			rg.router.View(func(rt *ui.Route) {
				if rt.Match(path) {
					rg.r.page(rt)
				}
			})
			// The module's Layer, as the shell makes it: a modal overlay over
			// the window while open, an input-less one while closed.
			ui.Show(rg.r.reelOpen, func() {
				ui.Overlay(func() {
					ui.Column().Key("layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Modal().Children(rg.r.reelLayer)
				})
			}, func() {
				ui.Column().Key("layer-closed").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).IgnoreInput(true).Children(rg.r.reelLayer)
			})
			kit.Toaster()
		})
	}, w, hgt)
	return rg
}

// clock is the tester's time.
func (r *rig) clock() time.Time { return r.ctx.Now() }

// until draws frames until every text is on screen.
func (r *rig) until(what string, texts ...string) {
	r.t.Helper()
	r.tt.Until(what, r.tt.Shows(texts...))
}

func (r *rig) click(what string) {
	r.t.Helper()
	if err := r.tt.Click(what); err != nil {
		r.t.Fatal(err)
	}
	r.tt.Drain()
}

// covers waits for the covers the page asked for, and a still picture.
func (r *rig) covers() {
	r.t.Helper()
	r.tt.Until("the covers", func() bool { return r.h.Covers.Hits() > 0 })
	r.tt.Settle()
}

var _ = fixture.CDNHost

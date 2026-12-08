package kit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/media"
	"github.com/coredev-uk/sona-go/internal/ui/media/mediatest"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The GIF's two frames, in the Plan9 palette's nearest colours.
var (
	mediaGifRed  = color.RGBA{204, 0, 0, 255}
	mediaGifBlue = color.RGBA{0, 0, 204, 255}
)

// mediaGifFrames are an animated GIF of two 32×32 frames, red then blue, 100 ms each.
func mediaGifFrames(t testing.TB) []byte {
	t.Helper()
	g := &gif.GIF{LoopCount: 0}
	for _, c := range []color.RGBA{{200, 30, 30, 255}, {30, 30, 200, 255}} {
		img := image.NewPaletted(image.Rect(0, 0, 32, 32), palette.Plan9)
		for i := range img.Pix {
			img.Pix[i] = uint8(img.Palette.Index(c))
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// closing is a decoder that counts the closes it gets.
type mediaClosing struct {
	ui.VideoDecoder
	closed *atomic.Int32
}

func (d mediaClosing) Close() error {
	d.closed.Add(1)
	if c, ok := d.VideoDecoder.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

// mediaFakeOpen stands in for the motion cache and the decoder: it makes players
// of an animated GIF.
type mediaFakeOpen struct {
	t     testing.TB
	mu    sync.Mutex
	calls []mediaOpenCall
	fail  error
	gate  chan struct{}
	// ignoreCancel makes a gated open finish even if it was cancelled, as a
	// decoder that was already opening when the view went away does.
	ignoreCancel bool
	closed       atomic.Int32
}

type mediaOpenCall struct {
	url string
	px  int
}

func (f *mediaFakeOpen) open(ctx context.Context, url string, px int) (media.Motion, error) {
	if f.gate != nil {
		if f.ignoreCancel {
			<-f.gate
		} else {
			select {
			case <-f.gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	f.mu.Lock()
	f.calls = append(f.calls, mediaOpenCall{url, px})
	fail := f.fail
	f.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	d, err := ui.NewGIFDecoder(mediaGifFrames(f.t))
	if err != nil {
		return nil, err
	}
	k, err := media.NewClip(mediaClosing{d, &f.closed})
	if err != nil {
		return nil, err
	}
	return k, nil
}

func (f *mediaFakeOpen) opened() []mediaOpenCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]mediaOpenCall(nil), f.calls...)
}

// waitClosed waits for n decoders to have been closed (the player closes its
// decoder on a goroutine of its own).
func (f *mediaFakeOpen) waitClosed(t *testing.T, n int32) {
	t.Helper()
	deadline := time.Now().Add(hangGuard)
	for f.closed.Load() < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d decoders closed, want %d", f.closed.Load(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

type mediaMotionFiles struct{}

func (mediaMotionFiles) Local(context.Context, string, int, string) (string, error) { return "", nil }

// mediaMotionEnv is a policy over a fake decoder, in a light theme, with the
// settings the policy reads under the test's control.
type mediaMotionEnv struct {
	p       *MotionPolicy
	f       *mediaFakeOpen
	bus     *store.Bus
	mt      *mainThread
	setting *atomic.Bool
	keep    *atomic.Bool // Keep motion on battery
}

func newMediaMotionEnv(t *testing.T) *mediaMotionEnv {
	t.Helper()
	theme.SetMode(theme.ModeLight)
	t.Cleanup(func() {
		theme.SetMode(theme.ModeSystem)
		theme.SetReduceEffects(false)
		theme.SetReducedMotion(false)
	})
	e := &mediaMotionEnv{f: &mediaFakeOpen{t: t}, bus: store.NewBus(nil), mt: newMainThread(), setting: &atomic.Bool{}, keep: &atomic.Bool{}}
	e.bus.SetPoster(nil)
	e.setting.Store(true)
	e.p = NewMotionPolicy(e.bus, e.mt.post, MotionOptions{Files: mediaMotionFiles{}, Setting: e.setting.Load, KeepOnBattery: e.keep.Load})
	e.p.open = e.f.open
	e.p.setCodec("avc")
	t.Cleanup(e.p.Close)
	return e
}

// pump runs what the policy posted (its wake-ups) on the test's main thread.
func (e *mediaMotionEnv) pump() { e.mt.run(e.f.t, 0) }

// setSetting is the motion artwork setting changing: what reads it is woken, as
// a settings store's own signal does in the app.
func (e *mediaMotionEnv) setSetting(on bool) {
	e.setting.Store(on)
	e.p.changed()
	e.pump()
}

func TestMotionPolicyAllowsMotionOnlyWhenNothingArguesAgainstIt(t *testing.T) {
	e := newMediaMotionEnv(t)
	if !e.p.Allowed() {
		t.Fatal("not allowed with the setting on, nothing reduced, on mains power")
	}
	e.setting.Store(false)
	if e.p.Allowed() {
		t.Error("allowed with the setting off")
	}
	e.setting.Store(true)

	theme.SetReduceEffects(true)
	if e.p.Allowed() {
		t.Error("allowed under reduce effects")
	}
	theme.SetReduceEffects(false)
	theme.SetReducedMotion(true)
	if e.p.Allowed() {
		t.Error("allowed under reduced motion")
	}
	theme.SetReducedMotion(false)

	// Battery, from Go's event; mains again clears it.
	e.bus.Emit(services.EventPower, services.PowerState{Followed: true, OnBattery: true, Source: "battery"})
	if e.p.Allowed() {
		t.Error("allowed on battery")
	}
	e.bus.Emit(services.EventPower, services.PowerState{Followed: true, Source: "ac"})
	if !e.p.Allowed() {
		t.Error("not allowed again on mains power")
	}

	e.p.setCodec("")
	if e.p.Allowed() {
		t.Error("allowed with no decoder")
	}
}

// Ambient motion (the wash's drift behind full-screen lyrics) wants no
// decoder and no setting, but is as quiet as the other motion: not under
// reduced motion, Reduce effects, on battery or while the window is hidden.
func TestMotionPolicyAmbientMotionStopsWhereMotionStops(t *testing.T) {
	e := newMediaMotionEnv(t)
	if !e.p.Ambient() {
		t.Fatal("no ambient motion with nothing against it")
	}
	e.setSetting(false) // the motion artwork setting is not its switch
	e.p.setCodec("")
	if !e.p.Ambient() {
		t.Error("ambient motion followed the motion artwork's setting or decoder")
	}
	theme.SetReduceEffects(true)
	if e.p.Ambient() {
		t.Error("ambient motion under reduce effects")
	}
	theme.SetReduceEffects(false)
	theme.SetReducedMotion(true)
	if e.p.Ambient() {
		t.Error("ambient motion under reduced motion")
	}
	theme.SetReducedMotion(false)
	e.bus.Emit(services.EventPower, services.PowerState{Followed: true, OnBattery: true, Source: "battery"})
	if e.p.Ambient() {
		t.Error("ambient motion on battery")
	}
	e.bus.Emit(services.EventPower, services.PowerState{Followed: true, Source: "ac"})
	e.p.SetVisible(false)
	e.pump()
	if e.p.Ambient() {
		t.Error("ambient motion with the window hidden")
	}
	var none *MotionPolicy
	if none.Ambient() {
		t.Error("a nil policy allows ambient motion")
	}
}

// Keep motion on battery makes the computer count as on mains power for
// every gate, motion artwork and ambient motion alike, as soon as it is
// turned on or off: nothing is rebuilt. Reduce effects and reduced motion
// still stop motion, and Report still says the real power source.
func TestMotionPolicyKeepsMotionOnBatteryWhenAsked(t *testing.T) {
	e := newMediaMotionEnv(t)
	e.bus.Emit(services.EventPower, services.PowerState{Followed: true, OnBattery: true, Source: "battery"})
	if e.p.Allowed() || e.p.Ambient() {
		t.Fatal("motion runs on battery with the pause on")
	}
	if r := e.p.Report(); !r.OnBattery || r.KeepOnBattery || r.Allowed {
		t.Errorf("report %+v: on battery, not kept, not allowed", r)
	}

	e.keep.Store(true)
	if !e.p.Allowed() {
		t.Error("motion artwork paused on battery with Keep motion on battery on")
	}
	if !e.p.Ambient() {
		t.Error("ambient motion paused on battery with Keep motion on battery on")
	}
	if r := e.p.Report(); !r.OnBattery || !r.KeepOnBattery || !r.Allowed {
		t.Errorf("report %+v: still on battery, kept, allowed", r)
	}

	// The rest still argues against it.
	e.setSetting(false)
	if e.p.Allowed() {
		t.Error("allowed with the motion artwork setting off")
	}
	if !e.p.Ambient() {
		t.Error("the motion artwork setting stopped ambient motion")
	}
	e.setSetting(true)
	theme.SetReduceEffects(true)
	if e.p.Allowed() || e.p.Ambient() {
		t.Error("motion runs under reduce effects on battery")
	}
	theme.SetReduceEffects(false)
	theme.SetReducedMotion(true)
	if e.p.Allowed() || e.p.Ambient() {
		t.Error("motion runs under reduced motion on battery")
	}
	theme.SetReducedMotion(false)
	e.p.SetVisible(false)
	e.pump()
	if e.p.Ambient() {
		t.Error("ambient motion with the window hidden")
	}
	e.p.SetVisible(true)
	e.pump()

	// Off again: the pause is back, with nothing rebuilt.
	e.keep.Store(false)
	if e.p.Allowed() || e.p.Ambient() {
		t.Error("motion kept running on battery after Keep motion on battery was turned off")
	}
	// On mains power the setting changes nothing.
	e.bus.Emit(services.EventPower, services.PowerState{Followed: true, Source: "ac"})
	e.keep.Store(true)
	if !e.p.Allowed() || !e.p.Ambient() {
		t.Error("motion stopped on mains power with Keep motion on battery on")
	}
}

func TestMotionPolicyStartsFromThePowerSnapshotAndNeedsFiles(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	p := NewMotionPolicy(nil, nil, MotionOptions{Files: mediaMotionFiles{}, Power: func() services.PowerState { return services.PowerState{OnBattery: true} }})
	p.setCodec("avc")
	defer p.Close()
	if p.Allowed() {
		t.Error("allowed on battery at the start")
	}
	// Kept on battery from the start, too.
	k := NewMotionPolicy(nil, nil, MotionOptions{
		Files: mediaMotionFiles{}, Power: func() services.PowerState { return services.PowerState{OnBattery: true} },
		KeepOnBattery: func() bool { return true },
	})
	k.setCodec("avc")
	defer k.Close()
	if !k.Allowed() || !k.Ambient() {
		t.Error("not allowed on battery at the start with Keep motion on battery on")
	}
	// No motion cache, no motion.
	q := NewMotionPolicy(nil, nil, MotionOptions{})
	q.setCodec("avc")
	if q.Allowed() {
		t.Error("allowed with no files to play")
	}
	// A nil policy allows nothing and tolerates everything.
	var n *MotionPolicy
	n.SetVisible(false)
	n.Cover()()
	n.Close()
	if n.Allowed() || n.Covered() || n.Visible() {
		t.Error("a nil policy allowed something")
	}
	if r := n.Report(); r.Allowed || r.Playing != 0 {
		t.Errorf("nil report %+v", r)
	}
}

func TestMotionPolicyCoverNestsAndReleasesOnce(t *testing.T) {
	e := newMediaMotionEnv(t)
	a := e.p.Cover()
	e.pump()
	b := e.p.Cover()
	e.pump()
	if !e.p.Covered() {
		t.Fatal("not covered")
	}
	a()
	a() // a second release is nothing
	if !e.p.Covered() {
		t.Error("one release uncovered a doubly covered page")
	}
	b()
	if e.p.Covered() {
		t.Error("still covered")
	}
	e.p.SetVisible(false)
	e.pump()
	if e.p.Visible() {
		t.Error("visible after SetVisible(false)")
	}
}

func TestMotionPx(t *testing.T) {
	for _, tc := range []struct {
		size, scale float32
		want        int
	}{
		{180, 1, 180}, {180, 2, 360}, {180, 3, 360}, // density at most 2
		{420, 1.5, 630}, {200, 0.5, 200}, // and at least 1
		{4, 1, 16}, {5000, 1, 2048}, // the cache serves 16–2048
	} {
		if got := motionPx(tc.size, tc.scale); got != tc.want {
			t.Errorf("motionPx(%v, %v) = %d, want %d", tc.size, tc.scale, got, tc.want)
		}
	}
}

type mediaCoverApp struct {
	e      *mediaMotionEnv
	l      *ArtLoader
	motion *ui.Signal[string] // the cover is made anew with another file
	size   float32
	top    *ui.Signal[float32] // padding above the cover: far enough, it is out of the window
	opts   MotionOpts
	builds int              // how many times the cover was made
	gone   *ui.Signal[bool] // drops the cover altogether
}

func (a *mediaCoverApp) view() {
	theme.Apply()
	ui.Column().Style(style.PaddingY(func() float32 { return 10 + a.top.Get() }), style.PaddingX(10)).Children(func() {
		ui.Show(func() bool { return !a.gone.Get() }, func() {
			ui.Dynamic(func() {
				a.builds++
				MotionCover(a.e.p, a.l, "/art/k1/300x300.jpg", a.motion.Get(), a.size, a.opts)
			})
		})
	})
}

// newMediaCoverApp builds the cover and its Tester; set changes the app
// before the Tester's first frame, which builds the view at once (and so
// asks for the decoder at the size it has by then).
func newMediaCoverApp(t *testing.T, e *mediaMotionEnv, motion string, set ...func(*mediaCoverApp)) (*mediaCoverApp, *ui.Tester) {
	t.Helper()
	a := &mediaCoverApp{e: e, motion: ui.NewSignal(motion), size: 100, top: ui.NewSignal[float32](0), gone: ui.NewSignal(false)}
	for _, f := range set {
		f(a)
	}
	a.l = newArtLoader(&fakeArt{}, e.mt.post, 2)
	t.Cleanup(a.l.Close)
	return a, ui.NewTester(a.view, 200, 200)
}

// mediaFrames builds the view twice (the second sees what the first laid out)
// and runs what posted.
func mediaFrames(t *testing.T, tt *ui.Tester, mt *mainThread) {
	t.Helper()
	tt.Frame()
	mt.run(t, 0)
	tt.Frame()
}

// mediaSettle runs frames and posted funcs until the n-th decoder has opened and
// its outcome has come in (no slot is loading).
func mediaSettle(t *testing.T, tt *ui.Tester, e *mediaMotionEnv, opens int) {
	t.Helper()
	deadline := time.Now().Add(hangGuard)
	for {
		tt.Frame()
		e.mt.run(t, 0)
		tt.Frame()
		if len(e.f.opened()) >= opens && !e.loading() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d opens, want %d", len(e.f.opened()), opens)
		}
		time.Sleep(time.Millisecond)
	}
}

// loading is whether any slot waits for its decoder.
func (e *mediaMotionEnv) loading() bool {
	e.p.mu.Lock()
	defer e.p.mu.Unlock()
	for s := range e.p.slots {
		if s.state == slotLoading {
			return true
		}
	}
	return false
}

// mediaIsMoving reports whether the pixel at the centre of the cover is one of the
// GIF's two frames (not the still's --hover or the art's red).
func mediaIsMoving(tt *ui.Tester) bool {
	got := at(tt, 60, 60)
	return near(got, mediaGifRed) || near(got, mediaGifBlue)
}

func TestMotionCoverPlaysOverTheStillAtTheRequestedRendition(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaCoverApp(t, e, "") // nothing to play until the window has painted at its scale
	a.opts.VideoSize = 0
	tt.SetScale(1.5)
	mediaFrames(t, tt, e.mt)
	a.motion.Set("/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Frame()
	tt.Advance(motionFade + 50*time.Millisecond)
	tt.Frame()
	calls := e.f.opened()
	// 100 DIPs at 1.5 is 150 device pixels, which the cache buckets itself.
	if len(calls) != 1 || calls[0].url != "/motion/k1/720.mp4" || calls[0].px != 150 {
		t.Fatalf("opened %v, want the cover's URL at 150 px", calls)
	}
	if !mediaIsMoving(tt) {
		t.Errorf("the video is not drawn over the still: centre %v", at(tt, 60, 60))
	}
	if r := e.p.Report(); r.Playing != 1 || r.Last != "playing" || !r.Allowed {
		t.Errorf("report %+v", r)
	}
}

func TestMotionCoverAsksForTheVideoSizeNotTheCoversWhenGiven(t *testing.T) {
	e := newMediaMotionEnv(t)
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4", func(a *mediaCoverApp) { a.size, a.opts.VideoSize = 100, 420 })
	mediaSettle(t, tt, e, 1)
	if calls := e.f.opened(); calls[0].px != 420 {
		t.Errorf("asked for %d px, want the 420 VideoSize", calls[0].px)
	}
}

func TestMotionCoverShowsOnlyTheStillWhereMotionIsNotAllowed(t *testing.T) {
	for name, off := range map[string]func(*mediaMotionEnv){
		"setting off":    func(e *mediaMotionEnv) { e.setSetting(false) },
		"reduce effects": func(*mediaMotionEnv) { theme.SetReduceEffects(true) },
		"reduced motion": func(*mediaMotionEnv) { theme.SetReducedMotion(true) },
		"battery": func(e *mediaMotionEnv) {
			e.bus.Emit(services.EventPower, services.PowerState{OnBattery: true})
		},
		"no decoder": func(e *mediaMotionEnv) { e.p.setCodec("") },
	} {
		t.Run(name, func(t *testing.T) {
			e := newMediaMotionEnv(t)
			off(e)
			_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
			mediaFrames(t, tt, e.mt)
			time.Sleep(20 * time.Millisecond)
			mediaFrames(t, tt, e.mt)
			if n := len(e.f.opened()); n != 0 {
				t.Errorf("%d decoders opened where motion is off", n)
			}
		})
	}
	// And a cover with no motion URL opens nothing.
	e := newMediaMotionEnv(t)
	_, tt := newMediaCoverApp(t, e, "")
	mediaFrames(t, tt, e.mt)
	time.Sleep(20 * time.Millisecond)
	mediaFrames(t, tt, e.mt)
	if n := len(e.f.opened()); n != 0 {
		t.Errorf("%d decoders opened with no motion URL", n)
	}
}

// On battery the cover plays all the same when the user keeps motion on
// battery.
func TestMotionCoverPlaysOnBatteryWhenKept(t *testing.T) {
	e := newMediaMotionEnv(t)
	e.bus.Emit(services.EventPower, services.PowerState{Followed: true, OnBattery: true, Source: "battery"})
	e.keep.Store(true)
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Frame()
	tt.Advance(motionFade + 50*time.Millisecond)
	tt.Frame()
	if !mediaIsMoving(tt) {
		t.Errorf("the video is not drawn on battery with Keep motion on battery on: centre %v", at(tt, 60, 60))
	}
	if r := e.p.Report(); r.Playing != 1 || !r.OnBattery || !r.KeepOnBattery {
		t.Errorf("report %+v", r)
	}
}

func TestMotionCoverKeepsTheStillWhenTheVideoFails(t *testing.T) {
	e := newMediaMotionEnv(t)
	e.f.fail = errors.New("download failed")
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Advance(time.Second)
	tt.Frame()
	if mediaIsMoving(tt) {
		t.Error("a video is drawn after the download failed")
	}
	if r := e.p.Report(); r.Last != "download-failed: download failed" || r.Playing != 0 {
		t.Errorf("report %+v", r)
	}
	// It is not asked for again every frame.
	for range 3 {
		mediaFrames(t, tt, e.mt)
	}
	if n := len(e.f.opened()); n != 1 {
		t.Errorf("%d attempts after one failure", n)
	}
}

// mediaSlotOf is the one registered slot.
func mediaSlotOf(t *testing.T, p *MotionPolicy) *motionSlot {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for s := range p.slots {
		return s
	}
	t.Fatal("no slot registered")
	return nil
}

func TestMotionCoverPausesWhileCoveredOrHidden(t *testing.T) {
	e := newMediaMotionEnv(t)
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Frame()
	s := mediaSlotOf(t, e.p)
	if !s.player.Playing() {
		t.Fatal("the video is not playing on screen")
	}

	release := e.p.Cover()
	e.pump()
	tt.Frame()
	if s.player.Playing() {
		t.Error("the video plays under a covering overlay")
	}
	release()
	e.pump()
	tt.Frame()
	if !s.player.Playing() {
		t.Error("the video did not resume when the page was uncovered")
	}

	e.p.SetVisible(false)
	e.pump()
	tt.Frame()
	if s.player.Playing() {
		t.Error("the video plays in a hidden window")
	}
	e.p.SetVisible(true)
	e.pump()
	tt.Frame()
	if !s.player.Playing() {
		t.Error("the video did not resume when the window showed")
	}

	// A cover that is part of the overlay keeps playing while the page is covered.
	o := newMediaMotionEnv(t)
	_, ot := newMediaCoverApp(t, o, "/motion/k1/720.mp4", func(a *mediaCoverApp) { a.opts.Overlay = true })
	mediaSettle(t, ot, o, 1)
	ot.Frame()
	os := mediaSlotOf(t, o.p)
	o.p.Cover()
	o.pump()
	ot.Frame()
	if !os.player.Playing() {
		t.Error("an overlay's own cover paused under itself")
	}
}

func TestMotionCoverDropsItsDecoderWhenMotionStopsOrTheViewIsGone(t *testing.T) {
	e := newMediaMotionEnv(t)
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Frame()
	if e.f.closed.Load() != 0 {
		t.Fatal("closed early")
	}
	// Motion no longer allowed: the decoder goes at once.
	e.setSetting(false)
	tt.Frame()
	e.f.waitClosed(t, 1)
	if r := e.p.Report(); r.Playing != 0 {
		t.Errorf("%d videos playing after motion stopped", r.Playing)
	}

	// Allowed again: it opens anew.
	e.setSetting(true)
	mediaSettle(t, tt, e, 2)
	s := mediaSlotOf(t, e.p)
	if s.state != slotReady {
		t.Errorf("the reopened slot is %v", s.state)
	}
}

func TestMotionCoverClosesALateDecoderNobodyWantsAnyMore(t *testing.T) {
	e := newMediaMotionEnv(t)
	e.f.gate, e.f.ignoreCancel = make(chan struct{}), true
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	tt.Frame()
	e.pump()   // the paint told the loader the scale
	tt.Frame() // the open starts and waits at the gate
	e.setSetting(false)
	tt.Frame() // nothing wants it now: the slot is released, the load cancelled
	close(e.f.gate)
	// The decoder opens anyway, and is closed when it arrives: nobody plays it.
	deadline := time.Now().Add(hangGuard)
	for len(e.f.opened()) < 1 {
		if time.Now().After(deadline) {
			t.Fatal("the late open never finished")
		}
		time.Sleep(time.Millisecond)
	}
	for deadline := time.Now().Add(hangGuard); e.f.closed.Load() < 1; time.Sleep(time.Millisecond) {
		e.mt.run(t, 0) // the late answer is among what posted
		if time.Now().After(deadline) {
			break
		}
	}
	e.f.waitClosed(t, 1)
	tt.Frame()
	if r := e.p.Report(); r.Playing != 0 {
		t.Errorf("a cancelled load is playing: %+v", r)
	}
}

func TestMotionCoverThatLoadsWhileCoveredOrOffScreenDoesNotPlay(t *testing.T) {
	// Covered by Now Playing while the file is still opening: the player
	// starts playing when made, and must be paused as soon as the view sees it.
	e := newMediaMotionEnv(t)
	e.f.gate = make(chan struct{})
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	tt.Frame()
	release := e.p.Cover()
	e.pump()
	close(e.f.gate)
	mediaSettle(t, tt, e, 1)
	tt.Frame()
	s := mediaSlotOf(t, e.p)
	if s.state != slotReady || s.player.Playing() {
		t.Errorf("a video that loaded under an overlay plays: state %v", s.state)
	}
	if r := e.p.Report(); r.Playing != 0 {
		t.Errorf("report counts %d playing", r.Playing)
	}
	release()
	e.pump()
	tt.Frame()
	if !s.player.Playing() {
		t.Error("it did not play once uncovered")
	}

	// Out of the window: the same.
	e = newMediaMotionEnv(t)
	a, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	a.top.Set(600)
	mediaSettle(t, tt, e, 1)
	tt.Frame()
	s = mediaSlotOf(t, e.p)
	if s.state != slotReady || s.player.Playing() {
		t.Errorf("a cover out of view plays: state %v", s.state)
	}
	// Scrolled into view, it plays.
	a.top.Set(0)
	tt.Frame()
	tt.Frame()
	if !s.player.Playing() {
		t.Error("it did not play once in view")
	}
}

func TestMotionPolicyReportsADecoderFailureAsAMediaError(t *testing.T) {
	e := newMediaMotionEnv(t)
	e.f.fail = fmt.Errorf("%w: no plugin", media.ErrDecode)
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	if r := e.p.Report(); !strings.HasPrefix(r.Last, "media-error: ") {
		t.Errorf("last = %q, want a media-error", r.Last)
	}
}

func TestMotionPolicyProbesTheDecoderOffTheMainThread(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	mt := newMainThread()
	gate := make(chan struct{})
	var probes atomic.Int32
	p := NewMotionPolicy(nil, mt.post, MotionOptions{Files: mediaMotionFiles{}})
	p.probe = func() string { probes.Add(1); <-gate; return "avc" }
	defer p.Close()
	// The first ask returns at once with "no", however long GStreamer takes.
	done := make(chan bool)
	go func() { done <- p.Allowed() }()
	select {
	case ok := <-done:
		if ok {
			t.Error("allowed before the probe answered")
		}
	case <-time.After(hangGuard):
		t.Fatal("Allowed waited for the probe")
	}
	if p.Allowed() {
		t.Error("allowed while probing")
	}
	close(gate)
	mt.run(t, 1) // the answer is posted to the main thread, which redraws
	if !p.Allowed() {
		t.Error("not allowed once the probe found a decoder")
	}
	if probes.Load() != 1 {
		t.Errorf("%d probes", probes.Load())
	}
	if r := p.Report(); r.H264 != "probably" {
		t.Errorf("report %+v", r)
	}
}

func TestMotionPolicyProbedIsFalseUntilTheProbeAnswers(t *testing.T) {
	mt := newMainThread()
	gate := make(chan struct{})
	p := NewMotionPolicy(nil, mt.post, MotionOptions{Files: mediaMotionFiles{}})
	p.probe = func() string { <-gate; return "" }
	defer p.Close()
	if p.Probed() {
		t.Error("probed before the probe answered")
	}
	close(gate)
	mt.run(t, 1)
	if !p.Probed() {
		t.Error("not probed after the answer, even a negative one")
	}
	var n *MotionPolicy
	if n.Probed() {
		t.Error("a nil policy is probed")
	}
}

type mediaTilesApp struct {
	e   *mediaMotionEnv
	l   *ArtLoader
	hot [2]*ui.Signal[bool]
	// focus marks a hot tile as having only the keyboard focus.
	focus [2]*ui.Signal[bool]
	// gone drops a tile altogether (it is not made).
	gone [2]*ui.Signal[bool]
	url  [2]*ui.Signal[string]
}

// newMediaTilesState is the state of a tiles app: nothing hot, both tiles shown.
func newMediaTilesState(e *mediaMotionEnv, urls [2]string) *mediaTilesApp {
	a := &mediaTilesApp{e: e}
	for i := range a.hot {
		a.hot[i], a.focus[i], a.gone[i], a.url[i] = ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(urls[i])
	}
	return a
}

func (a *mediaTilesApp) view() {
	theme.Apply()
	ui.Row().Style(style.Padding(10), style.Gap(10)).Children(func() {
		for i := range a.hot {
			ui.Show(func() bool { return !a.gone[i].Get() }, func() {
				ui.Box().Key(i).Style(style.Width(80), style.Height(80), style.Background(theme.C("hover"))).Children(func() {
					ui.DynamicOn(a.url[i].Get, func(url string) {
						TileMotion(a.e.p, url, 80, TileMotionOpts{Hot: a.hot[i], Focus: a.focus[i]})
					})
				})
			})
		}
	})
}

func newMediaTilesApp(t *testing.T, e *mediaMotionEnv) (*mediaTilesApp, *ui.Tester) {
	t.Helper()
	a := newMediaTilesState(e, [2]string{"/motion/k1/720.mp4", "/motion/k2/720.mp4"})
	a.l = newArtLoader(&fakeArt{}, e.mt.post, 1)
	t.Cleanup(a.l.Close)
	e.p.opts.Art = a.l // the window's scale, for the tiles' video size
	return a, ui.NewTester(a.view, 220, 100)
}

func TestTileMotionPlaysAfterTheDwellOnly(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaTilesApp(t, e)
	tt.SetScale(2)
	mediaFrames(t, tt, e.mt)
	if n := len(e.f.opened()); n != 0 {
		t.Fatalf("a tile at rest opened %d decoders", n)
	}

	a.hot[0].Set(true)
	tt.Frame()
	tt.Advance(300 * time.Millisecond) // short of the dwell
	time.Sleep(20 * time.Millisecond)
	e.mt.run(t, 0)
	if n := len(e.f.opened()); n != 0 {
		t.Fatalf("a tile hot for 300 ms opened %d decoders", n)
	}
	tt.Advance(120 * time.Millisecond) // 420 ms
	mediaSettle(t, tt, e, 1)
	calls := e.f.opened()
	// The tile's own size (80 DIPs) at 2x: never a rendition narrower than
	// the tile draws.
	if len(calls) != 1 || calls[0].url != "/motion/k1/720.mp4" || calls[0].px != 160 {
		t.Fatalf("opened %v, want the first tile's motion at 160 px", calls)
	}
	tt.Advance(motionFade + 50*time.Millisecond)
	tt.Frame()
	if got := at(tt, 50, 50); !near(got, mediaGifRed) && !near(got, mediaGifBlue) {
		t.Errorf("tile video not drawn: %v", got)
	}

	// Cold again: the decoder goes.
	a.hot[0].Set(false)
	tt.Frame()
	e.f.waitClosed(t, 1)
}

func TestTileMotionPlaysOneTileAtATime(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaTilesApp(t, e)
	mediaFrames(t, tt, e.mt)
	a.hot[0].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	mediaSettle(t, tt, e, 1)

	// The second tile is hot too (focus on one, hover on the other): it waits.
	a.hot[1].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	e.mt.run(t, 0)
	tt.Frame()
	if n := len(e.f.opened()); n != 1 {
		t.Fatalf("%d decoders open for two hot tiles", n)
	}
	// The first goes cold: the second plays.
	a.hot[0].Set(false)
	tt.Frame()
	e.f.waitClosed(t, 1)
	tt.Advance(100 * time.Millisecond)
	mediaSettle(t, tt, e, 2)
	if calls := e.f.opened(); calls[1].url != "/motion/k2/720.mp4" {
		t.Errorf("the second tile's motion did not play: %v", calls)
	}
}

func TestTileMotionPlaysTheHoveredTileBeforeTheFocusedOne(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaTilesApp(t, e)
	mediaFrames(t, tt, e.mt)
	// The first tile keeps the keyboard focus (after a click on its play
	// button) and plays.
	a.hot[0].Set(true)
	a.focus[0].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	mediaSettle(t, tt, e, 1)

	// Hovering the second takes over once its dwell is done: the first's
	// decoder goes at once, though it is still focused.
	a.hot[1].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	mediaSettle(t, tt, e, 2)
	e.f.waitClosed(t, 1)
	if calls := e.f.opened(); calls[1].url != "/motion/k2/720.mp4" {
		t.Errorf("the hovered tile's motion did not play: %v", calls)
	}
	// The focused one waits for the owner's release, it does not reopen.
	tt.Frame()
	e.mt.run(t, 0)
	tt.Frame()
	if len(e.f.opened()) != 2 {
		t.Errorf("%d decoders opened", len(e.f.opened()))
	}
}

func TestTileMotionOwnerThatFailedOrVanishedDoesNotBlockOthers(t *testing.T) {
	e := newMediaMotionEnv(t)
	e.f.fail = errors.New("offline")
	a, tt := newMediaTilesApp(t, e)
	mediaFrames(t, tt, e.mt)
	a.hot[0].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	mediaSettle(t, tt, e, 1) // the first tile's load failed: it owns nothing worth keeping
	e.f.mu.Lock()
	e.f.fail = nil
	e.f.mu.Unlock()
	a.hot[1].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	mediaSettle(t, tt, e, 2)
	if calls := e.f.opened(); len(calls) != 2 || calls[1].url != "/motion/k2/720.mp4" {
		t.Errorf("a failed owner blocked the next tile: %v", calls)
	}
}

func TestTileMotionOwnerThatVanishedIsReplacedWhenItsViewIsDropped(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaTilesApp(t, e)
	mediaFrames(t, tt, e.mt)
	a.hot[0].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	mediaSettle(t, tt, e, 1)

	// The first tile's view is dropped (a page change, a scrolled-away row):
	// its unmount closes its decoder, which wakes the second, now hovered.
	a.gone[0].Set(true)
	a.hot[1].Set(true)
	tt.Frame()
	tt.Advance(450 * time.Millisecond) // its dwell
	tt.Frame()
	for deadline := time.Now().Add(hangGuard); len(e.f.opened()) < 2; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the second tile never took over")
		}
		tt.Frame()
	}
	e.f.waitClosed(t, 1)
	if calls := e.f.opened(); calls[1].url != "/motion/k2/720.mp4" {
		t.Errorf("the second tile did not take over: %v", calls)
	}
}

func TestTileMotionNothingWithoutMotionOrWhereNotAllowed(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaTilesApp(t, e)
	a.url[0].Set("") // Apple has no motion for this tile
	a.hot[0].Set(true)
	mediaFrames(t, tt, e.mt)
	tt.Advance(time.Second)
	mediaFrames(t, tt, e.mt)
	if n := len(e.f.opened()); n != 0 {
		t.Errorf("a tile with no motion opened %d decoders", n)
	}

	e = newMediaMotionEnv(t)
	e.setSetting(false)
	a, tt = newMediaTilesApp(t, e)
	a.hot[1].Set(true)
	mediaFrames(t, tt, e.mt)
	tt.Advance(time.Second)
	mediaFrames(t, tt, e.mt)
	if n := len(e.f.opened()); n != 0 {
		t.Errorf("a tile opened %d decoders with motion off", n)
	}

	// A nil policy is nothing at all.
	nilApp := newMediaTilesState(&mediaMotionEnv{}, [2]string{a.url[0].Peek(), a.url[1].Peek()})
	nilApp.l = a.l
	nilApp.hot[1].Set(true)
	tt = ui.NewTester(nilApp.view, 220, 100)
	mediaFrames(t, tt, e.mt)
	tt.Advance(time.Second)
	tt.Frame()
}

// TestMotionCoverPlaysARealFile decodes a generated H.264 clip through
// GStreamer into a MotionCover: the whole path but the download. It skips
// without GStreamer's H.264 decoder and encoder.
func TestMotionCoverPlaysARealFile(t *testing.T) {
	if media.Codec() != "avc" {
		t.Skip("no H.264 decoder in this GStreamer")
	}
	path := mediatest.Clip(t, 60)
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	mt := newMainThread()
	files := &mediaLocalFile{path: path}
	p := NewMotionPolicy(nil, mt.post, MotionOptions{Files: files})
	defer p.Close()
	e := &mediaMotionEnv{p: p, mt: mt, f: &mediaFakeOpen{t: t}}
	_, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	deadline := time.Now().Add(hangGuard)
	for {
		tt.Frame()
		mt.run(t, 0)
		if s := mediaOnlySlot(p); s != nil && s.state == slotReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the clip did not open")
		}
		time.Sleep(5 * time.Millisecond)
	}
	tt.Frame()
	tt.Advance(motionFade + 100*time.Millisecond)
	tt.Frame()
	// The clip's picture is drawn: not the still's red and not the placeholder.
	hover := theme.C("hover")
	if got := at(tt, 60, 60); near(got, color.RGBA{220, 30, 30, 255}) || near(got, color.RGBA{hover.R, hover.G, hover.B, 255}) {
		t.Errorf("the clip is not drawn: %v", got)
	}
	if got := files.asked(); got != "/motion/k1/720.mp4" {
		t.Errorf("the cache was asked for %q", got)
	}
}

type mediaLocalFile struct {
	path string
	mu   sync.Mutex
	got  string
}

func (f *mediaLocalFile) asked() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.got
}

func (f *mediaLocalFile) Local(_ context.Context, url string, _ int, codec string) (string, error) {
	f.mu.Lock()
	f.got = url
	f.mu.Unlock()
	if codec != "avc" {
		return "", errors.New("codec " + codec)
	}
	return f.path, nil
}

func mediaOnlySlot(p *MotionPolicy) *motionSlot {
	p.mu.Lock()
	defer p.mu.Unlock()
	for s := range p.slots {
		return s
	}
	return nil
}

func TestMotionReportSaysWhenTheLastVideoWent(t *testing.T) {
	at := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	p := &MotionPolicy{now: func() time.Time { return at }}
	if r := p.Report(); r.LastAt != 0 {
		t.Errorf("LastAt %d before any video", r.LastAt)
	}
	p.outcome("playing", nil)
	if r := p.Report(); r.Last != "playing" || r.LastAt != at.UnixMilli() {
		t.Errorf("report %+v, want playing at %d", r, at.UnixMilli())
	}
}

// A motion cover that shows is never closed for want of a build: a clip's
// frames paint without building the view, and a paused one paints nothing, so
// neither is built for as long as it shows. A sweep that closed the decoders
// of slots nothing had built for 1.5 s closed such a cover every 2 s, and the
// build its release asked for opened it again and faded it in again, a build
// per frame for 300 ms each time. Only the element's unmount closes it now.
func TestMotionCoverThatShowsIsKeptOpenWhetherItPlaysOrIsPaused(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaCoverApp(t, e, "")
	a.opts.VideoSize = 0
	tt.SetScale(2)
	mediaFrames(t, tt, e.mt)
	a.motion.Set("/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	tt.Frame()
	tt.Advance(motionFade + 50*time.Millisecond)
	idle := func(what string) {
		t.Helper()
		built := a.builds
		for range 180 { // 3 s
			frame60(tt)
		}
		time.Sleep(2200 * time.Millisecond) // longer than the old sweep's idle time and tick, in real time
		e.mt.run(t, 0)
		if n := e.f.closed.Load(); n != 0 || len(e.f.opened()) != 1 {
			t.Errorf("%s: %d decoders closed, %d opened: the cover was closed and opened again", what, n, len(e.f.opened()))
		}
		if n := a.builds - built; n > 2 {
			t.Errorf("%s: the view was built %d times in 3 s", what, n)
		}
	}
	idle("playing")
	if !mediaIsMoving(tt) {
		t.Errorf("the video does not move")
	}
	uncover := e.p.Cover() // under Now Playing the cover is paused, and still shows
	e.pump()
	defer uncover()
	tt.Frame()
	idle("paused")
}

// The unmount of the element closes the decoder: a view that is gone does not
// tell, but MyGo closes the slot's Local once a frame no longer builds it.
func TestMotionCoverClosesItsDecoderWhenItsElementIsGone(t *testing.T) {
	e := newMediaMotionEnv(t)
	a, tt := newMediaCoverApp(t, e, "/motion/k1/720.mp4")
	mediaSettle(t, tt, e, 1)
	a.gone.Set(true)
	tt.Frame()
	e.f.waitClosed(t, 1)
	if n := len(e.p.slots); n != 0 {
		t.Errorf("%d slots registered after the unmount", n)
	}
}

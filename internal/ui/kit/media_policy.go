package kit

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/media"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// MotionOptions are what a MotionPolicy reads.
type MotionOptions struct {
	// Files serves the motion artwork files (*motion.Cache); nil: none is
	// offered and nothing plays.
	Files media.MotionFiles
	// Setting is Settings → Appearance → Motion artwork
	// (config.Settings.MotionArtwork.Enabled); nil: on.
	Setting func() bool
	// KeepOnBattery is Settings → Appearance → Keep motion on battery
	// (config.Settings.MotionArtwork.KeepOnBattery): while it says true the
	// computer counts as on mains power for every gate (Allowed and
	// Ambient); nil: false, motion pauses on battery.
	KeepOnBattery func() bool
	// Power is the power source now (MotionService.Power), read once to
	// seed what "power:changed" keeps current; nil: mains power.
	Power func() services.PowerState
	// Art is the window's artwork loader, which knows the screen's scale: the
	// size a tile's video is requested at (TileMotion takes no loader). nil:
	// scale 1.
	Art *ArtLoader
	// Log is told how motion went (never a file path or a title); nil:
	// nowhere.
	Log func(msg string, args ...any)
	// Levels says what is heard at time now (EqualiserBars and a Backdrop
	// with a Beat ask while they paint, with the frame's time): the band
	// loudness of the item playing
	// at the position the playback has reached, or that nothing is heard yet,
	// or nothing known (app.levelsAt over the engine's Holder and the
	// playback mirror). Called on the main thread, up to 60 times a second,
	// it must be quick, take no lock it may wait on and not allocate. Nil:
	// nothing is ever known, and the bars move on their own.
	Levels func(now time.Time) (levels.Levels, Heard)
}

// Heard is what the bars know of the audio at a frame (MotionOptions.Levels).
type Heard uint8

const (
	// HeardUnknown: nothing measures what plays; the bars move on their own.
	HeardUnknown Heard = iota
	// HeardNothing: the track is loading, or has just started and its levels
	// are on their way; the bars wait, low and still, rather than move before
	// there is sound.
	HeardNothing
	// HeardLevels: the levels are those of what is heard.
	HeardLevels
)

// MotionPolicy decides whether motion artwork may play, and owns what plays:
// the covers' and tiles' decoders, which it opens off the main thread and
// closes once nothing builds them (a view that went away has no unmount).
//
// Motion plays only when asked for and nothing argues against it: the setting
// is on, Reduce effects and the desktop's reduced motion are off, the
// computer is not on battery (Go's "power:changed", UPower's devices, not its
// OnBattery; MotionOptions.KeepOnBattery turns this one off, for Ambient too)
// and the platform has a decoder (media.Codec; a system whose video
// framework turns out to be missing ends motion for the session). A playing video
// also pauses while it is out of view, while the window is hidden
// (SetVisible) and while the page is covered (Cover): under Now Playing,
// full-screen lyrics or a modal dialog, which keep drawing what lies under
// them (React paused when the page went inert). Its methods run on the main
// thread; nil is a policy that allows nothing.
//
// What it answers is followed: Allowed, Ambient, Visible and Covered, read in a
// binding, memo or effect, run it again when the setting, the look (Reduce
// effects, reduced motion), the power source, the decoder probe, the window's
// visibility or a cover changes. A Draw reads the same answers without
// following (it repaints from what its element follows).
type MotionPolicy struct {
	opts MotionOptions
	post store.Poster
	// open makes a player of a motion file (tests replace it).
	open func(ctx context.Context, urlPath string, px int) (media.Motion, error)
	// probe is media.Codec: what decodes motion artwork, "" for nothing. On
	// Linux it starts GStreamer and scans its plugins, so it runs on a
	// goroutine, once.
	probe func() string

	// The main thread only.
	codec     string // the probe's answer, once codecDone
	codecDone bool
	probing   bool
	onBattery bool
	covers    int
	offPower  func()
	owner     *motionSlot // the tile whose motion plays
	last      string      // the newest video's outcome, for Diagnostics
	lastAt    int64       // when it was recorded, Unix milliseconds

	hidden atomic.Bool // the window is hidden (the sweep reads it)
	quit   chan struct{}
	closed sync.Once

	mu    sync.Mutex // the registry and the clock, which the sweep reads
	now   func() time.Time
	slots map[*motionSlot]struct{}

	// beat is the music's envelope, shared by every drawing that follows it
	// (BackdropOpts.Beat), on the main thread.
	beat beatEnv

	// ver changes with what Allowed, Ambient, Visible and Covered answer
	// (and when a tile takes or leaves the motion): see follow.
	ver store.Version
}

// follow has the binding, memo or effect running follow the policy and the
// look it reads (Reduce effects, reduced motion).
func (p *MotionPolicy) follow() {
	if p != nil {
		p.ver.Track()
	}
	theme.CurrentLook()
}

// changed wakes what follows the policy, from any goroutine and any place a
// signal may not be written (a component's body, a cleanup).
func (p *MotionPolicy) changed() { p.post(p.ver.Bump) }

// NewMotionPolicy returns the policy, following "power:changed" on bus. Call
// it on the main thread (store.On's rule); post is the UI's Poster.
func NewMotionPolicy(bus *store.Bus, post store.Poster, o MotionOptions) *MotionPolicy {
	if post == nil {
		post = func(fn func()) { fn() }
	}
	p := &MotionPolicy{opts: o, post: post, now: time.Now, probe: media.Codec, slots: map[*motionSlot]struct{}{}, quit: make(chan struct{})}
	if o.Power != nil {
		p.onBattery = o.Power().OnBattery
	}
	if bus != nil {
		p.offPower = store.On(bus, services.EventPower, func(s services.PowerState) {
			p.onBattery = s.OnBattery
			p.ver.Bump()
		})
	}
	if o.Files != nil {
		p.open = func(ctx context.Context, urlPath string, px int) (media.Motion, error) {
			path, err := media.FetchMotion(ctx, o.Files, urlPath, px)
			if err != nil {
				return nil, err
			}
			if !media.MainThreadOpen {
				return media.OpenMotionFile(path)
			}
			return p.onMain(ctx, func() (media.Motion, error) { return media.OpenMotionFile(path) })
		}
	}
	return p
}

// onMain runs fn, which makes a player MyGo's signals belong to (a system's
// video player), on the main thread through the Poster, and waits for it:
// open runs on a goroutine of its own, off the main thread. A player made after
// ctx ended is closed on the main thread.
func (p *MotionPolicy) onMain(ctx context.Context, fn func() (media.Motion, error)) (media.Motion, error) {
	type result struct {
		m   media.Motion
		err error
	}
	done := make(chan result, 1)
	p.post(func() {
		if err := ctx.Err(); err != nil {
			done <- result{nil, err}
			return
		}
		m, err := fn()
		done <- result{m, err}
	})
	select {
	case r := <-done:
		return r.m, r.err
	case <-ctx.Done():
		go func() {
			if r := <-done; r.m != nil {
				p.post(r.m.Close)
			}
		}()
		return nil, ctx.Err()
	}
}

// NewTestMotionPolicy is a policy for the tests of the features that build
// motion covers: motion is allowed (the setting on, an "avc" decoder known, no
// battery) and every motion file is opened by open instead of the motion
// cache and the decoder, so a test sees which URL and size a cover asked for.
// post is the test's main thread (uitest's Main.Post); the caller closes the
// policy.
func NewTestMotionPolicy(post store.Poster, open func(ctx context.Context, urlPath string, px int) (media.Motion, error)) *MotionPolicy {
	p := NewMotionPolicy(nil, post, MotionOptions{})
	p.open = open
	p.setCodec("avc")
	return p
}

// Close stops following the power source and closes every decoder.
func (p *MotionPolicy) Close() {
	if p == nil {
		return
	}
	if p.offPower != nil {
		p.offPower()
	}
	p.closed.Do(func() { close(p.quit) })
	p.mu.Lock()
	slots := make([]*motionSlot, 0, len(p.slots))
	for s := range p.slots {
		slots = append(slots, s)
	}
	p.mu.Unlock()
	for _, s := range slots {
		s.release()
	}
}

// Allowed reports whether motion may play at all now: the setting, reduce
// effects, reduced motion, power (unless the user keeps motion on battery)
// and a decoder. Covers and tiles draw nothing
// but their stills when it is false, which it is until the decoder probe has
// answered (the first call starts it on a goroutine and the answer wakes what
// follows it). Followed.
func (p *MotionPolicy) Allowed() bool {
	p.follow()
	return p.allowed()
}

// allowed is Allowed without following, for a Draw.
func (p *MotionPolicy) allowed() bool {
	if p == nil || p.open == nil || !p.codecKnown() || p.codec == "" {
		return false
	}
	if p.opts.Setting != nil && !p.opts.Setting() {
		return false
	}
	return !theme.ReduceEffects() && !theme.ReducedMotion() && !p.paused()
}

// keepsOnBattery reports whether the user keeps motion going on battery.
func (p *MotionPolicy) keepsOnBattery() bool {
	return p.opts.KeepOnBattery != nil && p.opts.KeepOnBattery()
}

// paused reports whether battery power stops motion now: the computer is on
// battery and the user has not turned the pause off. onBattery stays the
// real power source (Report says it as it is).
func (p *MotionPolicy) paused() bool { return p.onBattery && !p.keepsOnBattery() }

// Probed reports whether the decoder probe has answered, starting it the
// first time (Allowed does too). Until then Report's codec fields are blank
// because nothing is known, not because nothing decodes.
func (p *MotionPolicy) Probed() bool { return p != nil && p.codecKnown() }

// codecKnown reports whether the decoder probe has answered, starting it the
// first time: GStreamer's start-up on Linux (its plugin registry may be
// scanned) must not run on the main thread.
func (p *MotionPolicy) codecKnown() bool {
	if !p.codecDone && !p.probing {
		p.probing = true
		go func() {
			name := p.probe()
			p.post(func() {
				p.codec, p.codecDone = name, true
				p.ver.Bump()
			})
		}()
	}
	return p.codecDone
}

// setCodec is the probe's answer, given (tests).
func (p *MotionPolicy) setCodec(name string) { p.codec, p.codecDone, p.probing = name, true, true }

// SetVisible says whether the window shows (not minimised, not hidden to the
// tray): playing videos pause while it does not, and keep their decoders.
func (p *MotionPolicy) SetVisible(v bool) {
	if p != nil && p.hidden.Swap(!v) != !v {
		p.changed()
	}
}

// Visible reports what SetVisible last said (true at first). Followed.
func (p *MotionPolicy) Visible() bool {
	p.follow()
	return p.visible()
}

func (p *MotionPolicy) visible() bool { return p != nil && !p.hidden.Load() }

// Ambient reports whether quiet motion of a view's own may run (the wash's
// drift behind full-screen lyrics): the window shows, Reduce effects and
// reduced motion are off and the computer is not on battery (or the user
// keeps motion on battery). It needs neither the motion artwork setting nor a
// decoder, which Allowed does. A nil policy allows nothing. Followed.
func (p *MotionPolicy) Ambient() bool {
	p.follow()
	return p.ambient()
}

// ambient is Ambient without following, for a Draw.
func (p *MotionPolicy) ambient() bool {
	return p != nil && p.visible() && !theme.ReduceEffects() && !theme.ReducedMotion() && !p.paused()
}

// HeardChanged tells the drawings that follow the music (EqualiserBars, a
// Backdrop with a Beat) that what is heard changed in a way they cannot see
// from their own paint: the levels became measurable or stopped (a track
// began, a pause, a lane the engine cannot follow). They paint themselves
// alone and ask for their next frame by what they hear, so one at rest looks
// again only when something wakes it. The app calls it where it knows, from a
// ui.Watch of the playback state, for example. Any goroutine.
func (p *MotionPolicy) HeardChanged() {
	if p != nil {
		p.changed()
	}
}

// Cover marks the page as covered (Now Playing, full-screen lyrics, a modal
// dialog) until release is called: the videos and equalisers of the page
// pause. Calls nest.
func (p *MotionPolicy) Cover() (release func()) {
	if p == nil {
		return func() {}
	}
	p.covers++
	p.changed()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.covers--
			p.changed()
		})
	}
}

// Covered reports whether something covers the page. Followed.
func (p *MotionPolicy) Covered() bool {
	p.follow()
	return p.covered()
}

func (p *MotionPolicy) covered() bool { return p != nil && p.covers > 0 }

// Levels is what is heard at time now (EqualiserBars asks with the time of
// the frame it paints): with HeardLevels the bass, mids and highs, each 0 to
// 1. Nil, or a policy with no Levels option, knows nothing (HeardUnknown).
func (p *MotionPolicy) Levels(now time.Time) (levels.Levels, Heard) {
	if p == nil || p.opts.Levels == nil {
		return levels.Levels{}, HeardUnknown
	}
	return p.opts.Levels(now)
}

// Report is the native side of motion artwork as Diagnostics sends it
// (MotionService.Report): what decides whether motion plays, which codec
// the decoder has and how the newest video went.
func (p *MotionPolicy) Report() services.MotionReport {
	r := services.MotionReport{Visible: p.Visible(), ReduceEffects: theme.ReduceEffects(), ReducedMotion: theme.ReducedMotion()}
	if p == nil {
		return r
	}
	r.Allowed = p.allowed()
	r.Setting = p.opts.Setting == nil || p.opts.Setting()
	r.OnBattery = p.onBattery
	r.KeepOnBattery = p.keepsOnBattery()
	p.mu.Lock()
	for s := range p.slots {
		if s.live {
			r.Playing++
		}
	}
	p.mu.Unlock()
	r.Last, r.LastAt = p.last, p.lastAt
	switch p.codec {
	case "avc":
		r.H264 = "probably"
	case "hevc":
		r.HEVC = "probably"
	}
	return r
}

// outcome records how a video went: the newest one is what Diagnostics shows.
func (p *MotionPolicy) outcome(kind string, err error) {
	p.last, p.lastAt = kind, p.clock().UnixMilli()
	if err != nil {
		p.last = fmt.Sprintf("%s: %v", kind, err)
	}
	if p.opts.Log != nil {
		if err != nil {
			p.opts.Log("motion: "+kind, "err", err)
		} else {
			p.opts.Log("motion: " + kind)
		}
	}
}

// register adds a slot to the registry.
func (p *MotionPolicy) register(s *motionSlot) {
	p.mu.Lock()
	p.slots[s] = struct{}{}
	p.mu.Unlock()
}

func (p *MotionPolicy) unregister(s *motionSlot) {
	p.mu.Lock()
	delete(p.slots, s)
	p.mu.Unlock()
}

// clock is the policy's time (tests move it).
func (p *MotionPolicy) clock() time.Time {
	p.mu.Lock()
	f := p.now
	p.mu.Unlock()
	return f()
}

// claim says whether tile s may play: one tile's motion plays at a time, the
// hovered one before one that only has the keyboard focus (lib/motion.ts's
// hovered ?? focused). A hovered tile takes over from a focused one at once;
// an owner that failed is gone (one whose view was dropped has been closed
// by its unmount). A tile that cannot
// play now is woken by the owner's release (see motionSlot.release), so it
// polls nothing.
func (p *MotionPolicy) claim(s *motionSlot, hover bool) bool {
	rank := 1
	if hover {
		rank = 2
	}
	if !p.claimable(s, hover) {
		return false
	}
	if o := p.owner; o != nil && o != s {
		o.release()
	}
	if p.owner != s {
		p.owner = s
		p.ver.Bump() // the tiles that waited, or lost it, look again
	}
	s.rank = rank
	return true
}

// claimable says whether claim would give s the motion: it has no owner, s is
// it, the owner failed or the owner only has the focus and s is hovered.
func (p *MotionPolicy) claimable(s *motionSlot, hover bool) bool {
	rank := 1
	if hover {
		rank = 2
	}
	o := p.owner
	return o == nil || o == s || o.state == slotFailed || o.rank < rank
}

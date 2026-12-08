package kit

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/media"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// tileDwell is how long a tile must stay hovered or focused before its
// motion loads (React's TILE_DWELL_MS), so a pointer sweeping across a shelf
// starts none.
const tileDwell = 400 * time.Millisecond

// motionFade is how long a video takes to fade in over its still.
const motionFade = 300 * time.Millisecond

// motionPx is the device pixels a motion rendition is requested at for a
// cover drawn size DIPs wide at scale device pixels per DIP: scale clamped to
// 1–2 as artwork's density, the result to the 16–2048 the cache serves.
func motionPx(size, scale float32) int {
	scale = min(2, max(1, scale))
	return int(min(2048, max(16, size*scale+0.5)))
}

type slotState uint8

const (
	slotIdle    slotState = iota // nothing wanted or opened
	slotLoading                  // a goroutine is fetching the file and opening a player on it
	slotOpening                  // player is set, built but not Ready: the system is loading the file
	slotReady                    // the player has its first picture: the video shows
	slotFailed                   // it did not load or decode: the still stays
)

// motionSlot is one cover's or tile's motion: its decoder from open to
// close. It is made with the element and closed (Close) with it, by the
// element's ui.OnCleanup: nothing needs to be built, painted or polled for a
// visible slot to stay open, as a paused video or a playing one that paints
// without building shows. What changes is announced through ver: the layer
// that shows the video follows it.
type motionSlot struct {
	p          *MotionPolicy
	c          *ui.Context
	registered bool // in the policy's registry (main thread only)

	url     string
	px      int
	state   slotState
	player  media.Motion
	cancel  context.CancelFunc
	attempt int  // tells a late answer from the current one
	gen     int  // counts players: each plays at once and fades in
	live    bool // Play was the last call
	err     error
	failing bool // a clip's failure is on its way to fail

	rank int // tiles: 2 while hovered, 1 with only the focus (see claim)

	// ver changes with state and gen; fade is the video's opacity, 0 until it
	// is Ready, then up over motionFade.
	ver  store.Version
	fade *ui.Animated
	// video is the element showing the player: it paints again as the player
	// plays or pauses (a paused clip asks for no frames of its own).
	video ui.Element
}

// newMotionSlot is the slot of the element being made: it belongs to its
// owner, and the caller closes it with ui.OnCleanup(slot.Close).
func newMotionSlot(p *MotionPolicy) *motionSlot {
	return &motionSlot{p: p, c: ui.Current(), fade: ui.NewAnimated(0, ui.Animation{})}
}

// touch registers the slot with the policy while it holds a file or asks for
// one.
func (s *motionSlot) touch() {
	if !s.registered {
		s.registered = true
		s.p.register(s)
	}
}

// Close is the element's unmount: the decoder goes.
func (s *motionSlot) Close() {
	if s.p == nil { // no policy: nothing is ever opened
		return
	}
	s.release()
}

// release closes the decoder and forgets the file: nothing wants this
// motion now (the view is gone, motion is not allowed, the tile went cold).
// It may run in a cleanup, where no signal is written: what it changes is
// announced through the Poster.
func (s *motionSlot) release() {
	s.attempt++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.player != nil {
		s.player.Close()
		s.player = nil
	}
	s.live, s.state, s.err, s.url, s.px = false, slotIdle, nil, "", 0
	if s.p.owner == s {
		s.p.owner = nil
	}
	s.p.unregister(s)
	s.registered = false
	// Tiles that waited for the motion look again and may play, and what
	// shows the video lets go of it.
	s.p.post(func() {
		s.ver.Bump()
		s.p.ver.Bump()
	})
}

// sync brings the slot to what the view wants: url at px when want, nothing
// otherwise. It starts the load (off the main thread: the download, the
// decoder and its first frame) and reads its outcome. Call it where a signal
// may be written (a ui.Watch's apply).
func (s *motionSlot) sync(url string, px int, want bool) {
	if !want || url == "" {
		if s.state != slotIdle {
			s.release()
		}
		return
	}
	s.touch()
	if s.url != url || s.px != px {
		if s.state != slotIdle {
			s.release()
			s.touch()
		}
		s.url, s.px = url, px
	}
	if s.state == slotIdle {
		s.state = slotLoading
		s.attempt++
		attempt := s.attempt
		ctx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		open := s.p.open
		go func() {
			player, err := open(ctx, url, px)
			s.p.post(func() { s.arrived(attempt, player, err) })
		}()
	}
}

// fail ends a player that stopped (its engine's Err): the still stays.
func (s *motionSlot) fail(err error) {
	if s.player == nil {
		return
	}
	s.p.outcome("media-error", err)
	s.err = err
	s.player.Close()
	s.player, s.live, s.state = nil, false, slotFailed
	s.ver.Bump()
}

// settle moves an opening player on: failed when its system could not play the
// file, ready once it has its first picture (a decoder's player has it at
// once). Only a built ui.Video loads a system's player, so the layer that
// builds one calls it as the player becomes Ready.
func (s *motionSlot) settle() {
	if s.state != slotOpening {
		return
	}
	if err := s.player.Err(); err != nil {
		s.fail(err)
		return
	}
	if !s.player.Ready() {
		return
	}
	s.state = slotReady
	s.ver.Bump()
	s.p.outcome("playing", nil)
}

// arrived takes the outcome of a load, on the main thread.
func (s *motionSlot) arrived(attempt int, player media.Motion, err error) {
	if attempt != s.attempt || s.state != slotLoading {
		if player != nil {
			player.Close() // nobody wants it any more
		}
		return
	}
	s.cancel = nil
	if err != nil {
		s.state, s.err = slotFailed, err
		switch {
		case errors.Is(err, media.ErrNoDecoder):
			// The system cannot play video (a Windows without its Media
			// Feature Pack): nothing will, so motion is off.
			s.p.codec = ""
			s.p.outcome("media-error", err)
			s.p.ver.Bump()
		case errors.Is(err, media.ErrDecode):
			s.p.outcome("media-error", err) // the file came, the decoder did not take it
		default:
			s.p.outcome("download-failed", err)
		}
		s.ver.Bump()
		return
	}
	// A new player plays at once, whatever the view says: play pauses it
	// when the cover is covered or out of view. The video shows once it is
	// Ready (settle), which a system's player is not until it is built.
	s.player, s.state, s.live = player, slotOpening, true
	s.gen++
	s.settle()
	s.ver.Bump() // a clip is Ready already, a system's player is built to load
}

// play plays or pauses the player (while open) as the view says: a video
// plays only while on screen, the window shows and the page is not covered.
func (s *motionSlot) play(on bool) {
	if (s.state != slotReady && s.state != slotOpening) || s.live == on {
		return
	}
	s.live = on
	if on {
		s.player.Play()
	} else {
		s.player.Pause()
	}
	if s.video.Valid() {
		s.video.Repaint()
	}
}

// fill makes host the motion's layer: while the file is open it builds the
// muted loop into it, with the edge outline of artwork, and fades it in over
// 300 ms once it is Ready: it has its first picture. A clip (Linux) has it at
// once and paints its frames in a Draw callback, at the clip's own frame
// times: a frame of the video paints the cover again and nothing else, the
// view is not built or laid out for it. A system's player (macOS, Windows)
// loads its first picture only while a ui.Video is built, so that video is
// built, transparent, from the open on. round makes it a circle. host is
// made with the slot's element and closes with it.
func (s *motionSlot) fill(host ui.Element, size float32, round bool) ui.Element {
	radius := theme.Current().Radius["sm"]
	if round {
		radius = size / 2
	}
	host.Style(style.Radius(radius), style.Overflow(style.Clip))
	edge := theme.C("edge")
	host.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if s.state == slotReady {
			p.Border(r, edge.Alpha(s.fade.Peek()), 1, radius)
		}
	})
	ui.Effect(func() {
		s.fade.Get()
		host.Repaint()
	})
	host.Children(func() {
		ui.Show(func() bool {
			s.ver.Track()
			return s.state == slotOpening || s.state == slotReady
		}, func() { s.layer(size) })
	})
	return host
}

// layer builds the video of the player open now.
func (s *motionSlot) layer(size float32) {
	player := s.player
	var video ui.Element
	if clip, ok := player.(*media.Clip); ok {
		video = ui.Box().Style(style.Width(size), style.Height(size)).Draw(func(pt *ui.Painter, r ui.Rect) {
			clip.Paint(pt, r)
			if err := clip.Err(); err != nil && !s.failing && s.player == player {
				// A clip's failure is not a signal: tell the slot after the paint.
				s.failing = true
				s.c.Post(func() {
					s.failing = false
					if s.player == player {
						s.fail(err)
					}
				})
			}
		})
	} else {
		video = ui.Video(player.(*ui.VideoPlayer)).Fit(ui.Cover).Style(style.Width(size), style.Height(size))
	}
	video.Style(ui.LiveOpacity(s.fade))
	s.video = video
	// The video fades in once it has its first picture, and fails as its
	// engine says it stopped.
	ui.Watch(func() bool {
		s.ver.Track()
		return s.state == slotReady || (s.state == slotOpening && player.Ready())
	}, func(ready, _ bool) {
		if !ready {
			return
		}
		s.settle()
		s.fade.Jump(0)
		s.fade.Play([]ui.Keyframe{{At: 0, Value: 0}, {At: motionFade, Value: 1, Ease: theme.Current().Motion["backdrop"].Ease}})
	})
	if vp, ok := player.(*ui.VideoPlayer); ok {
		ui.Watch(func() bool { return vp.Err() != nil }, func(failed, _ bool) {
			if failed && s.player == player {
				s.fail(vp.Err())
			}
		})
	}
}

// MotionOpts are the options of MotionCover.
type MotionOpts struct {
	// VideoSize is the size the video is requested for when the cover
	// changes size in place (the now-playing view), so a resize does not
	// reload it; 0 is the cover's size.
	VideoSize float32
	// Round is a round picture (artists).
	Round bool
	// Overlay is for a cover that belongs to what covers the page (Now
	// Playing's own): it keeps playing while MotionPolicy.Covered.
	Overlay bool
	// A11yLabel names the cover (the still's alt text); decoration without.
	A11yLabel string
}

// MotionCover is a cover that moves: Apple's looping motion artwork over its
// still, when there is one (motion is the DTO's "/motion/<key>/<n>.mp4", ""
// for none) and the policy allows motion. The still shows until the first
// frame is decoded (Ready: the system's player, on macOS and Windows, loads in
// the background), the video then fades in over 300 ms, and the still stays if
// the video fails (the policy's Report says why). The file comes from the
// motion cache directly (no HTTP), the player is the system's own on macOS and
// Windows and GStreamer's on Linux, requested at VideoSize or size × the
// window's scale (at most 2x). The video plays only while on screen, the
// window shows and the page is not covered, and is dropped, decoder
// included, when the policy stops allowing motion or the cover goes. On Linux
// its frames paint at the clip's own frame times without building the view
// (see fill).
func MotionCover(p *MotionPolicy, l *ArtLoader, art, motion string, size float32, o MotionOpts) ui.Element {
	root := ui.Box().Style(style.Width(size), style.Height(size))
	slot := newMotionSlot(p)
	ui.OnCleanup(slot.Close)
	v := l.view()
	inView := root.InView(ui.InViewOptions{})
	root.Draw(func(pt *ui.Painter, _ ui.Rect) { l.noteScale(v, pt.Scale()) })
	root.Children(func() {
		Artwork(l, art, size, ArtOpts{Round: o.Round, Edge: true, A11yLabel: o.A11yLabel})
		// Not before the window's scale is known: a first request at the
		// wrong size would be dropped and the video opened again.
		ui.Watch(func() motionWant {
			l.scaleVer.Track()
			want := p.Allowed() && motion != "" && l.scaleKnown(v)
			return motionWant{want: want, px: motionPx(mediaOr(o.VideoSize, size), l.scaleOf(v))}
		}, func(w, _ motionWant) {
			if p != nil {
				slot.sync(motion, w.px, w.want)
			}
		})
		ui.Watch(func() motionPlay {
			slot.ver.Track()
			on := p.Allowed() && motion != "" && p.Visible() && (o.Overlay || !p.Covered()) && inView.Get()
			return motionPlay{on: on, gen: slot.gen}
		}, func(w, _ motionPlay) { slot.play(w.on) })
		slot.fill(ui.Box().Key("video").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size)).IgnoreInput(true), size, o.Round)
	})
	return root
}

// motionWant is what a MotionCover asks of its slot: a file at a size, or none.
type motionWant struct {
	want bool
	px   int
}

// motionPlay is whether the video plays, for the player that is open (gen).
type motionPlay struct {
	on  bool
	gen int
}

func mediaOr(v, fallback float32) float32 {
	if v != 0 {
		return v
	}
	return fallback
}

// TileMotionOpts are the options of TileMotion.
type TileMotionOpts struct {
	// Round is a round picture (artists).
	Round bool
	// Hot is whether the tile is hovered or has keyboard focus (read it from
	// the tile's own element: a function of its hover and focus, or a signal):
	// a bool, or a function, signal or memo of one.
	Hot any
	// Focus says the tile is hot only by keyboard focus, not hovered: a hovered
	// tile's motion plays before a focused one's, as in the reference. A bool,
	// or a function, signal or memo of one.
	Focus any
}

// TileMotion is a cover tile's motion artwork, played only after the tile
// has been hot (hovered or focused) for 400 ms and only one tile at a time
// (the hovered one before one that only has the focus): the video loads then,
// at the tile's own size for the window's scale (MotionOptions.Art), so the
// rendition is never narrower than the tile draws, and is
// dropped as the tile goes cold, so a page of tiles at rest decodes nothing.
// Build it inside the tile's art box (size × size DIPs): it draws over the
// cover, takes no input and draws nothing at rest. motion is the DTO's motion
// URL; "" (Apple has none), a nil policy or motion that is not allowed make it
// do nothing at all.
func TileMotion(p *MotionPolicy, motion string, size float32, o TileMotionOpts) ui.Element {
	c := ui.Current()
	host := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size)).IgnoreInput(true)
	if p == nil || motion == "" {
		return host
	}
	slot := newMotionSlot(p)
	ui.OnCleanup(slot.Close)
	hotOf, focusOf := getter[bool](o.Hot), getter[bool](o.Focus)
	var art *ArtLoader
	var v *artWindow
	if p.opts.Art != nil {
		art = p.opts.Art
		v = art.view()
		host.Draw(func(pt *ui.Painter, _ ui.Rect) { art.noteScale(v, pt.Scale()) })
	}
	inView := host.InView(ui.InViewOptions{})

	// The dwell: hot for tileDwell, as the window's clock counts it.
	dwelt := ui.NewSignal(false)
	ui.Watch(func() bool { return p.Allowed() && hotOf() }, func(hot, _ bool) {
		dwelt.Set(false)
		if !hot {
			return
		}
		ui.OnCleanup(c.After(tileDwell, func() { dwelt.Set(true) }))
	})
	// The load: once the dwell is over and the tile may have the motion, at the
	// window's scale once that is known. A tile that cannot play now looks again
	// when the owner lets go (the policy changed).
	ui.Watch(func() tileWant {
		p.ver.Track()
		active := p.Allowed() && hotOf() && dwelt.Get()
		w := tileWant{}
		if !active {
			return w
		}
		scale, known := float32(1), true
		if art != nil {
			art.scaleVer.Track()
			scale, known = art.scaleOf(v), art.scaleKnown(v)
		}
		hover := !focusOf()
		w.active = known && p.claimable(slot, hover)
		w.hover, w.px = hover, motionPx(size, scale)
		return w
	}, func(w, _ tileWant) {
		if !w.active {
			slot.sync("", 0, false) // cold: the decoder goes
			return
		}
		if !p.claim(slot, w.hover) {
			return
		}
		slot.sync(motion, w.px, true)
	})
	ui.Watch(func() motionPlay {
		slot.ver.Track()
		on := p.Visible() && !p.Covered() && inView.Get()
		return motionPlay{on: on, gen: slot.gen}
	}, func(w, _ motionPlay) { slot.play(w.on) })
	return slot.fill(host, size, o.Round)
}

// tileWant is what a TileMotion asks of its slot: the file at px when active.
type tileWant struct {
	active, hover bool
	px            int
}

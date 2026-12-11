package player

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Full-Screen Lyrics is the Layer slot of the player. Its identifiers keep
// the name of the view it replaced ("room": overlayRoom, roomLayer, and the
// shortcut ID player.lyrics-room, which a user's own binding may be saved
// under); what the listener sees is called Full-Screen Lyrics.

const (
	// idleAfter is how long the pointer and the keys stay still before the
	// foot strip and the pointer go, while the song plays.
	idleAfter = 3 * time.Second
	// stageSeek is Left and Right in the view: a shorter step than the
	// player's Shift+arrows.
	stageSeek = 5 * time.Second
)

// roomOpen reports Full-Screen Lyrics showing: the shell's Layer is open,
// and the window behind it inert. Followed.
func (p *player) roomOpen() bool {
	return p.ui.overlay.Get() == overlayRoom && lyricsync.SongID(p.cur()) != ""
}

// keepArg is fn run in the colour scopes open now, whenever it runs later (a
// Dynamic's or a For row's function): Full-Screen Lyrics is made in a
// theme.Scope, which what is made after it closed must be told of.
func keepArg[K any](fn func(K)) func(K) {
	var arg K
	call := theme.Keep(func() { fn(arg) })
	return func(k K) {
		arg = k
		call()
	}
}

// roomLayer is Full-Screen Lyrics for the shell's Layer slot: the whole
// window given to the song's phrasing over the cover's wash, the words in
// the colours of the lyric sheet, and a foot strip (the song, previous, play
// or pause and next, its progress, the timing nudge and Exit full screen) that is there only for a moment
// after the pointer moves or a key is pressed. Escape returns to Now
// Playing. The window goes full screen while it is open (and back when it
// closes, if it was not already), and the screen is kept on while the music
// plays.
//
// The view is dark whatever the theme: it is read across a room and left on
// a TV, so it keeps the house board's dark form (theme.Scope over the dark
// tokens) in light mode too.
func (p *player) roomLayer() {
	// Nothing to read once the queue is cleared or the song has no lyrics.
	ui.Watch(func() bool { return p.ui.overlay.Get() == overlayRoom && lyricsync.SongID(p.cur()) == "" }, func(bad, _ bool) {
		if bad {
			p.ui.closeOverlay()
		}
	})
	ui.Watch(p.roomOpen, func(open, _ bool) { p.roomFullscreen(open) })
	if w := p.env.Window; w != nil {
		ui.Watch(func() bool { return p.roomOpen() && p.playing() }, func(on, _ bool) {
			w.KeepScreenOn(stageScope, i18n.T("Showing lyrics"), on)
		})
	}
	ui.Show(p.roomOpen, func() {
		theme.Scope(theme.TokensFor(true).Color, func() { p.stageView(newStageChrome()) })
		ui.OnCleanup(func() { p.np.stage = nil })
	})
}

// roomFullscreen puts the window in full screen while the lyrics are open,
// and back on leaving if the window was not full screen before.
func (p *player) roomFullscreen(open bool) {
	w := p.env.Window
	if w == nil {
		return
	}
	switch {
	case open && !p.np.roomEntered:
		p.np.roomEntered = true
		if !w.FullScreen() {
			w.SetFullScreen(true)
			p.np.roomFull = true
		}
	case !open && p.np.roomEntered:
		p.np.roomEntered = false
		if p.np.roomFull {
			p.np.roomFull = false
			w.SetFullScreen(false)
		}
	}
}

// stageShape is what the lines are shaped for: when it changes they are made
// again.
type stageShape struct {
	g       stageGeom
	prefs   lyricsPrefsView
	reduced bool
}

// stageView is the view: the wash, what the lyrics are (the cascade, or its
// stand-in), and the strip, over the dark ground. It keeps the idle clock.
// It is made once as Full-Screen Lyrics opens: a song change makes only the
// lyrics again, so the focus on the strip, the fade in and the idle clock
// carry on.
func (p *player) stageView(st *stageChrome) {
	c := ui.Current()
	reduced := theme.ReducedMotion()
	size := c.Size()
	geom := ui.NewMemo(func() stageGeom {
		z := size.Get()
		return newStageGeom(z.Width, z.Height)
	})
	p.stageSeek = p.newSeek()
	// The strip is there while paused (or loading, or failed), and for
	// idleAfter after the pointer moved or a key was pressed.
	shown := func() bool { return !p.playing() || !st.idle.Get() }
	wake := func() {
		st.wake = c.Now()
		st.idle.Set(false)
		if st.cancelIdle != nil {
			st.cancelIdle()
		}
		st.cancelIdle = c.After(idleAfter, func() { st.idle.Set(true) })
	}
	ui.OnCleanup(func() {
		if st.cancelIdle != nil {
			st.cancelIdle()
		}
	})
	ground := theme.C("ground")
	root := ui.Box().Key("room").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(ground),
		style.Cursor(func() style.CursorShape {
			if shown() {
				return 0
			}
			return style.CursorNone
		})).Role(ui.RoleGroup).Label(i18n.T("Full-Screen Lyrics")).
		Description(i18n.T("Space plays and pauses, Up and Down go to the previous or next line, Left and Right go back or ahead 5 seconds, Home goes to the start, Escape leaves.")).
		TabStop(false).FocusRing(false).AutoFocus()
	if !reduced {
		m := theme.Current().Motion["backdrop"]
		root.Style(style.Enter(style.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}, Colors: true, Opacity: true}))
	}
	// Any pointer move or press, and any key that reaches the view, brings
	// the strip back. A key goes where it goes first (a Tab that finds no
	// control moves nothing): the strip is there after it.
	root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown:
			c.Post(wake)
		case ui.InputPointerDown:
			wake()
		}
	})
	root.OnPointerMove(func(x, y float32) {
		if !st.ptrSeen || x != st.ptrX || y != st.ptrY {
			wake()
		}
		st.ptrX, st.ptrY, st.ptrSeen = x, y, true
	})
	root.Children(func() {
		p.stageWash(st, reduced)
		ui.DynamicOn(func() string { return lyricsync.SongID(p.cur()) }, keepArg(func(songID string) {
			song := newStage(songID, st)
			p.np.stage = song
			p.stageBody(song, geom, reduced)
		}))
		ui.Show(shown, theme.Keep(func() { p.stageStrip(st, geom, reduced) }))
	})
	// The strip went with the focus on it: the view takes it back.
	ui.Watch(shown, func(on, was bool) {
		if was && !on && !root.FocusWithin() {
			root.Focus()
		}
	})
}

// stageWash is the cover's pre-blurred wash (kit.Backdrop) under everything,
// drifting very slowly: it scales and slides a few percent over 40 seconds
// and back. The wash works the pose out in its own paint and asks for the next
// paint only when it has moved by about a device pixel (kit.BackdropDrift), so
// it is a few repaints a second, not one per frame. It also follows the music
// (kit.BackdropOpts.Beat): a swell and a glow of the picture's own colours
// on the bass, a slide on the mids and highs, in its own paint too, at up to
// 60 frames a second while levels are
// heard and none otherwise. The drift stops under reduced motion and Reduce
// effects (which draw no wash), on battery unless the user keeps motion going
// there (kit.MotionPolicy), and, as every animation, while the window is not
// shown; the beat stops with it.
func (p *player) stageWash(st *stageChrome, reduced bool) {
	c := ui.Current()
	scrim := theme.TokensFor(true).Scalar["backdrop-scrim"]
	src := func() string {
		if cur := p.cur(); cur != nil {
			return cur.Backdrop
		}
		return ""
	}
	ui.DynamicOn(func() bool { return !reduced && p.env.Motion.Ambient() }, keepArg(func(ambient bool) {
		opts := kit.BackdropOpts{Src: src, Tone: kit.ToneGround, Scrim: scrim, Beat: p.env.Motion}
		if !ambient {
			st.drifted = false
		} else {
			if !st.drifted {
				st.drifted, st.driftAt = true, c.Now()
			}
			opts.Drift = &kit.BackdropDrift{Start: st.driftAt, Period: theme.Current().Motion["drift"].Duration, Scale: 1.08, X: -0.01, Y: -0.015}
		}
		kit.Backdrop(p.env.Art, opts, nil).Key("wash").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).IgnoreInput(true)
	}))
}

// stageBody is the lyrics: the cascade, or what stands for it while they
// load, failed to load or do not exist.
func (p *player) stageBody(st *stage, geom *ui.Memo[stageGeom], reduced bool) {
	prefs := p.prefsFor()
	key := ui.NewMemo(func() stageShape { return stageShape{geom.Get(), prefs.get(), reduced} })
	sig, result := p.lyricsViewFor(st.songID)
	ui.DynamicOn(key.Get, keepArg(func(k stageShape) {
		ui.DynamicOn(sig.Get, keepArg(func(lyricsSig) {
			v := result()
			g := k.g
			switch v.kind {
			case lyricsLoading:
				p.stageLoading(g)
			case lyricsNone:
				p.stageNone(p.curM.Peek(), g)
			case lyricsFailed:
				ui.Column().Key("error").Style(style.Position(style.Absolute), style.Left(g.left), style.Top(0), style.Bottom(g.h*(1-2*stageFocus)), style.Justify(style.Center), style.MaxWidth(576)).Children(func() {
					kit.ErrorBlock(i18n.T("Couldn't load the lyrics"), v.r.Err, kit.ErrorBlockOpts{
						OnRetry: func() { p.retryLyrics(st.songID) }, Retrying: v.r.Fetching,
					})
				})
			default:
				l := v.r.Data
				p.stageSung(st, &l, k)
			}
		}))
	}))
}

// stageSung follows the sung line and builds the cascade.
func (p *player) stageSung(st *stage, l *services.Lyrics, k stageShape) {
	st.load(l)
	st.fit(k.g, k.prefs, k.reduced)
	sung := p.sungMemo(&st.lyricsModel, p.lyricsOffset(st.songID), k.reduced)
	p.cascade(st, k.g, sung, k.reduced)
}

// stageLoading is the layout with flat bars where the lines will be: the
// sung line's in the middle, two before and two after it. Nothing moves.
func (p *player) stageLoading(g stageGeom) {
	bars := [...]struct{ size, wide float32 }{{44, 0.34}, {52, 0.46}, {84, 0.62}, {58, 0.5}, {48, 0.4}}
	const mid = 2
	gap := round32(22 * g.scale)
	var tops, heights [len(bars)]float32
	y := float32(0)
	for i, b := range bars {
		heights[i] = round32(b.size * g.scale * 0.6)
		tops[i] = y
		y += heights[i] + gap
	}
	shift := g.focus - (tops[mid] + heights[mid]/2)
	ink := theme.C("ink")
	ui.Box().Key("loading").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).IgnoreInput(true).Role(ui.RoleStatus).Label(i18n.T("Loading lyrics")).
		Children(func() {
			for i, b := range bars {
				a := float32(0.1)
				if i == mid {
					a = 0.18
				}
				ui.Box().Key("bar:"+strconv.Itoa(i)).Style(style.Position(style.Absolute), style.Left(g.left), style.Top(shift+tops[i]), style.Width(round32(g.colW*b.wide)), style.Height(heights[i]), style.Radius(heights[i]/2), style.Background(ink.Alpha(a)))
			}
		})
}

// stageNone is a song with no lyrics, or an instrumental: the wash, the
// cover large in the column's place, the title and artist, and a quiet word.
func (p *player) stageNone(cur *services.QueueItem, g stageGeom) {
	if cur == nil {
		return
	}
	cover := min(max(round32(0.42*g.h), 200), 640)
	gap := round32(48 * g.scale)
	ui.Row().Key("none").Style(style.Position(style.Absolute), style.Left(g.left), style.Right(g.left), style.Top(0), style.Bottom(g.h*(1-2*stageFocus)), style.Align(style.Center), style.Gap(gap)).
		Children(func() {
			kit.Artwork(p.env.Art, cur.Art.Large, cover, kit.ArtOpts{}).Key("cover").Style(style.NoShrink(true))
			ui.Column().Key("words").Style(style.Grow(1), style.MinWidth(0), style.Gap(round32(10*g.scale))).Children(func() {
				name, by, none := round32(max(44*g.scale, 28)), round32(max(26*g.scale, 18)), round32(max(24*g.scale, 17))
				lineText(cur.Name, name, round32(name*1.15), 700, theme.C("ink")).Role(ui.RoleHeading)
				if cur.Artist != "" {
					lineText(cur.Artist, by, round32(by*1.25), 500, theme.C("ink-muted"))
				}
				lineText(i18n.T("No lyrics for this song"), none, round32(none*1.3), 400, theme.C("ink-muted")).Style(style.Margin(round32(14*g.scale), 0, 0, 0))
			})
		})
}

// stageFigures is a time in tabular figures at a size of its own.
func stageFigures(text func() string, size, lineH float32, col style.Color) ui.Element {
	return ui.Spans(func() []ui.Span { return theme.FigureSpans(text(), size) }).Style(style.FontFeatures("tnum"), style.FontSize(size), style.FixedLineHeight(lineH),
		style.FontWeight(400), style.TextColor(col), style.SingleLine(true))
}

// stageStrip is the foot strip, as the verse block's foot: a 1 DIP rule, then
// three parts on one line. At the left the song: the 56 DIP cover, the title
// and artists. In the middle one control cluster: previous, play or pause and
// next (the bar's own) with the scrubber under them, the time elapsed and the
// time left at its ends, so that the transport and the thing it moves are read
// as one. At the right the timing nudge and Exit full screen. The sides share
// what the cluster leaves equally, so it stays at the strip's middle. It fades
// in and out.
func (p *player) stageStrip(st *stageChrome, geom *ui.Memo[stageGeom], reduced bool) {
	ui.DynamicOn(geom.Get, keepArg(func(g stageGeom) { p.stageFoot(st, g, reduced) }))
}

func (p *player) stageFoot(st *stageChrome, g stageGeom, reduced bool) {
	cur := p.curM.Peek()
	if cur == nil {
		return
	}
	ss := min(max(g.scale, 1), 2)
	live := cur.Live
	ink, muted := theme.C("ink"), theme.C("ink-muted")
	text := func(s string, size, h float32, weight int, tone style.Color) ui.Element {
		return lineText(s, round32(size*ss), round32(h*ss), weight, tone).Style(style.SingleLine(true))
	}
	// A dissolve under the strip: the coming lines fade out over the 150 DIP
	// above its rule and are gone from the rule down, so no glyph shows behind
	// the cover, the song or the time (the strip is 110 DIP of the 260).
	ground := theme.C("ground")
	fade := ui.Box().Key("strip-fade").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(round32(260*ss)),
		ui.GradientFill(ui.LinearGradient{From: ground.Alpha(0), To: ground, Angle: 180, End: 150.0 / 260})).IgnoreInput(true)
	strip := ui.Column().Key("strip").Style(style.Position(style.Absolute), style.Left(g.left), style.Right(g.left), style.Bottom(0))
	if !reduced {
		m := theme.Current().Motion["backdrop"]
		tr := s2(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}, Opacity: true, Colors: true}), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
		fade.Style(tr)
		strip.Style(tr)
	}
	// The right side never gets less than the tools' own width, as last laid
	// out (st.toolsW).
	toolsW := st.toolsW
	// The cluster is 44% of the window wide, at most 640 DIP (scaled); where
	// the window is narrow it gives up width, down to what the transport
	// needs, before the song's cover and name or the right controls do.
	gap := round32(18 * ss)
	cluster := func() float32 {
		room := g.w - 2*g.left - toolsW.Get() - 2*gap - round32(190*ss)
		return max(min(round32(0.44*g.w), round32(640*ss), room), 240)
	}
	strip.Role(ui.RoleGroup).Label(i18n.T("Song")).Children(func() {
		ui.Box().Key("rule").Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(theme.C("line")))
		ui.Row().Key("foot").Style(style.Width(style.Fill), style.Height(round32(109*ss)), style.Gap(round32(18*ss)), style.Align(style.Center)).Children(func() {
			ui.Row().Key("song").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(round32(18*ss)), style.Align(style.Center)).Children(func() {
				kit.Artwork(p.env.Art, cur.Art.Small, round32(56*ss), kit.ArtOpts{}).Key("art").Style(style.NoShrink(true))
				ui.Column().Key("words").Style(style.Shrink(1), style.MinWidth(0)).Children(func() {
					text(cur.Name, 20, 26, 600, ink)
					text(cur.Artist, 17, 24, 400, muted)
				})
			})
			ui.Column().Key("cluster").Style(style.Width(cluster), style.NoShrink(true), style.Align(style.Center), style.Gap(round32(6*ss))).Children(func() {
				// The bar's transport: its buttons, commands and guards.
				ui.Row().Key("transport").Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Role(ui.RoleGroup).Label(i18n.T("Playback controls")).Children(func() {
					p.prevButton()
					p.playButton()
					p.nextButton()
				})
				ui.Row().Key("scrub").Style(style.Width(style.Fill), style.Gap(round32(10*ss)), style.Align(style.Center)).Children(func() {
					timed := func() bool { return !live && p.length() > 0 }
					w := round32(60 * ss)
					stageFigures(func() string {
						if !timed() {
							return "–:––"
						}
						return i18n.FormatDuration(p.stageSeek.drag.Pos())
					}, round32(15*ss), round32(20*ss), muted).Style(style.Width(w), style.NoShrink(true), style.TextAlign(style.End))
					p.seekSlider(p.stageSeek, "seek", seekLook{fill: "amber-ink", centered: true, motion: p.env.Motion}, p.can).
						Style(style.Grow(1), style.MinWidth(0), style.Height(round32(20*ss)))
					stageFigures(func() string {
						if !timed() {
							return "–:––"
						}
						return "\u2212" + i18n.FormatDuration(max(p.length()-p.stageSeek.drag.Pos(), 0))
					}, round32(15*ss), round32(20*ss), muted).Style(style.Width(w), style.NoShrink(true))
				})
			})
			// The sides share what the cluster leaves, but the right one never
			// less than its own controls' width as last laid out (as the bar's
			// right group): the song gives way first. The controls are out of
			// the flow, at the strip's right edge, built after the scrubber.
			tools := ui.Row().Key("tools").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Align(style.Center), style.Gap(round32(8*ss)))
			ui.Watch(tools.Size().Get, func(z, _ ui.Size) {
				if z.Width > 0 {
					toolsW.Set(z.Width + gap)
				}
			})
			ui.Box().Key("tools-room").Style(style.Grow(1), style.Basis(0), style.MinWidth(toolsW.Get))
			tools.Children(func() {
				ui.DynamicOn(func() string { return lyricsync.SongID(p.cur()) }, keepArg(func(songID string) { p.lyricsTiming(songID) }))
				kit.Button(i18n.T("Exit full screen"), kit.ButtonOpts{
					Variant: kit.Ghost, Size: kit.SizeSM, Icon: "minimize-2", Tip: i18n.T("Exit Full-Screen Lyrics"), Keys: p.keysOf("player.close-overlay"),
				}).Key("exit").Ref(&p.np.roomExit).OnClick(func() { p.ui.closeOverlay() })
			})
		})
	})
}

// s2 bundles attributes.
func s2(a ...style.Attr) style.Attr { return style.Of(a...) }

// stageScope is the context of Full-Screen Lyrics' own keys (stageShortcuts).
const stageScope = "lyrics-room"

// stageStep goes to the previous (-1) or next (1) line: it seeks to it, where
// the lyrics are timed. From a break the line just sung is the one to step
// from. Plain lyrics move the reading line.
func (p *player) stageStep(dir int) {
	st := p.np.stage
	if st == nil || st.lyr == nil || len(st.lyr.Lines) == 0 {
		return
	}
	n := len(st.lyr.Lines)
	if !st.synced {
		st.cursor = min(max(st.cursor+dir, 0), n-1)
		if st.cursorSig != nil {
			st.cursorSig.Set(st.cursor)
		}
		return
	}
	from := st.active
	if from < 0 {
		from = st.anchor - 1
	}
	p.seekLine(&st.lyr.Lines[min(max(from+dir, 0), n-1)])
}

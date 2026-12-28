package video

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// seekStep is Left and Right in the view: a shorter step than the
	// player's Shift+arrows.
	seekStep = 5 * time.Second
	// idleAfter is how long the pointer and the keys stay still before the
	// controls fade, while playing.
	idleAfter = 3 * time.Second
	// fadeFor is how long the controls take to fade.
	fadeFor = 300 * time.Millisecond
	// fadeIn is how long the view takes to appear.
	fadeIn = 200 * time.Millisecond
	// openWait is how long the view waits for Go's state to name the video
	// that opened it.
	openWait = 2 * time.Second
	// stallAfter is how long a playing video may show no new picture before
	// the view says it is buffering.
	stallAfter = time.Second
	// stallEvery is how often a playing video's pictures are counted for it.
	stallEvery = 250 * time.Millisecond
	// posterWidth is the poster's request: 16:9, the picture box's usual size.
	posterWidth = 960
)

// shapeVideo is the picture's shape before the first one: a video frame.
const shapeVideo = 16.0 / 9

// viewState is what the view keeps while it is open; it is dropped when the
// view closes.
type viewState struct {
	open bool // the layer has been built since it opened

	// activity brings the controls back (the pointer, a key, the wheel over
	// the volume); fade is how opaque they are; focused counts the controls
	// that have the keyboard focus visibly.
	activity func()
	fade     *ui.Animated
	focused  *ui.Signal[int]

	// seek is the seek bar while the pointer drags it: the position shown,
	// committed when the pointer lets go.
	seek *kit.SeekDrag

	stage ui.Rect // the picture area as laid out
}

// wake brings the faded controls back, if the view is open.
func (s *viewState) wake() {
	if s.activity != nil {
		s.activity()
	}
}

// alpha is how opaque the controls are now.
func (s *viewState) alpha() float32 { return s.fade.Peek() }

// layerOpen is the shell's: the view covers the window while it is open and a
// music video plays (until Go's state names the video that opened it, the
// page behind stays usable).
func (v *video) layerOpen() bool {
	return v.env.Video.IsOpen() && v.playingVideo()
}

func (v *video) playingVideo() bool {
	cur := v.env.Play.State().Current
	return cur != nil && cur.Video
}

// follow keeps the view honest while it is open, though it covers nothing
// yet: it closes when the play that opened it never reaches the playback
// mirror as a video within two seconds, and when the queue moves on from the
// video. It lasts as long as the window (the module's Init).
func (v *video) follow() {
	c := ui.Current()
	type now struct{ open, video bool }
	var cancel func()
	ui.Watch(func() now { return now{v.env.Video.IsOpen(), v.playingVideo()} }, func(cur, prev now) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		switch {
		case !cur.open:
			v.wasVideo, v.seen = false, false
			return
		case !prev.open:
			v.wasVideo, v.seen = cur.video, false
		}
		switch {
		case cur.video:
			v.seen = true
		case v.seen:
			// A video that was playing and moved on closes the view at once.
			v.env.Video.Close()
		default:
			// Opened by a play before Go's state named the video: wait a moment.
			cancel = c.After(openWait, func() {
				cancel = nil
				if v.env.Video.IsOpen() && !v.playingVideo() {
					v.env.Video.Close()
				}
			})
		}
	})
}

// closed drops what the view held: its pictures and its state.
func (v *video) closed() {
	if !v.view.open {
		return
	}
	if v.feed != nil {
		v.feed.Stop()
	}
	v.view = viewState{}
}

// hasPicture reports whether a picture of the current video is on show.
// Followed.
func (v *video) hasPicture() bool { return v.feed != nil && v.feed.HasPicture() }

// problem is why there is no picture, in the picture's place; the zero one
// is none.
type problem struct {
	title, detail string
	retry         bool
}

// itemKey is what the caption and the poster are made of: they are made
// anew when the playing item changes.
type itemKey struct {
	uid                     uint64
	id, name, artist, large string
}

// layer is the shell's Layer slot: the video view over the whole window,
// made while it covers it (layerOpen). Its picture feed runs as long as it
// does; dropping the layer, however it closes, stops the feed.
//
// The view is the playing music video's picture, letterboxed on black at the
// picture's shape, between the button strip and the foot (caption, seek bar,
// transport). The controls fade while the video plays and nothing moves, and
// come back with the pointer, any key, a pause, or focus.
func (v *video) layer() {
	c := ui.Current()
	v.view = viewState{open: true, focused: ui.NewSignal(0)}
	st := &v.view
	ui.OnCleanup(v.closed)
	state := v.env.Play.State
	plat := v.platform()

	// The picture feed starts for the playing queue entry; a picture of an
	// earlier one is never shown for the next. A video that named itself after
	// the view opened (a play opened it first) shows only pictures from now.
	ui.Watch(func() uint64 {
		if cur := state().Current; cur != nil {
			return cur.UID
		}
		return 0
	}, func(uid, prev uint64) {
		switch {
		case v.feed == nil || uid == 0:
		case prev != 0 && uid != prev, !v.wasVideo:
			v.feed.Restart()
		default:
			v.feed.Start()
		}
	})

	playing := ui.NewMemo(func() bool { return state().State == store.StatePlaying })
	loading := ui.NewMemo(func() bool { return state().State == store.StateLoading })
	item := ui.NewMemo(func() itemKey {
		cur := state().Current
		if cur == nil {
			return itemKey{}
		}
		id := cur.CatalogID
		if id == "" {
			id = cur.ID
		}
		return itemKey{cur.UID, id, cur.Name, cur.Artist, cur.Art.Large}
	})
	pr := ui.NewMemo(func() problem {
		s, p := state(), plat.Get()
		switch {
		case p.known && !p.caps.Video:
			return problem{
				title:  i18n.T("Music videos don't play here"),
				detail: i18n.T("This platform or build of Sona can't play music videos. You can watch it in Apple Music."),
			}
		case s.State == store.StateError && s.Error != "":
			return problem{
				title:  i18n.T("Couldn't play this video"),
				detail: i18n.ErrorText(s.Error),
				// Pressing play again can't change what Apple offers or refuses.
				retry: s.Error != services.CodeVideoHDOnly && s.Error != services.CodeVideoLicence,
			}
		}
		return problem{}
	})

	// Pictures that stop coming while playing are buffering: while one is on
	// show the count of pictures is read every stallEvery.
	stalled := ui.NewSignal(false)
	var stallCancel func()
	ui.Watch(func() bool { return playing.Get() && v.hasPicture() }, func(on, _ bool) {
		if stallCancel != nil {
			stallCancel()
			stallCancel = nil
		}
		stalled.Set(false)
		if !on || v.feed == nil {
			return
		}
		last, at := v.feed.Pictures(), c.Now()
		var check func()
		check = func() {
			if n := v.feed.Pictures(); n != last {
				last, at = n, c.Now()
				stalled.Set(false)
			} else if c.Now().Sub(at) >= stallAfter {
				stalled.Set(true)
			}
			stallCancel = c.After(stallEvery, check)
		}
		stallCancel = c.After(stallEvery, check)
	})
	ui.OnCleanup(func() {
		if stallCancel != nil {
			stallCancel()
		}
	})
	status := ui.NewMemo(func() string {
		if pr.Get() != (problem{}) || (!loading.Get() && !playing.Get()) {
			return ""
		}
		switch {
		case !v.hasPicture():
			return i18n.T("Loading the video…")
		case loading.Get() || stalled.Get():
			return i18n.T("Buffering…")
		}
		return ""
	})

	// The controls: shown while paused, loading, on a problem, or while one
	// has the keyboard focus (Tab never lands on an unseen control); else
	// they fade once nothing has moved for idleAfter.
	idle := ui.NewSignal(false)
	var wake time.Time
	var idleCancel func()
	var arm func(d time.Duration)
	arm = func(d time.Duration) {
		idleCancel = c.After(d, func() {
			idleCancel = nil
			if rest := idleAfter - c.Now().Sub(wake); rest > 0 {
				arm(rest)
				return
			}
			idle.Set(true)
		})
	}
	wake = c.Now()
	arm(idleAfter)
	st.activity = func() {
		wake = c.Now()
		if idle.Peek() {
			idle.Set(false)
		}
		if idleCancel == nil {
			arm(idleAfter)
		}
	}
	ui.OnCleanup(func() {
		if idleCancel != nil {
			idleCancel()
		}
	})
	focused := st.focused
	shown := ui.NewMemo(func() bool {
		return !playing.Get() || !idle.Get() || focused.Get() > 0 || status.Get() != "" || pr.Get() != (problem{})
	})
	st.fade = ui.NewAnimated(1, ui.Animation{Duration: fadeFor})
	ui.Watch(shown.Get, func(on, _ bool) {
		if on {
			st.fade.Set(1)
		} else {
			st.fade.Set(0)
		}
	})
	alpha := st.fade.Get
	hidden := ui.Current().WindowHidden() // a hidden window arms no second timer
	st.seek = kit.NewSeekDrag(kit.SeekOpts{
		Playing: playing.Get,
		Length:  func() time.Duration { return time.Duration(state().DurationMs) * time.Millisecond },
		Live:    v.env.Play.Position,
		Visible: func() bool { return !hidden.Get() },
		Commit:  func(to time.Duration) { v.tr.SeekTo(to, v.now()) },
	})

	help := func() string {
		if plat.Get().caps.Volume {
			return i18n.T("Space or K plays and pauses, Left and Right go back or ahead 5 seconds, F switches full screen, M mutes, Escape closes the video.")
		}
		return i18n.T("Space or K plays and pauses, Left and Right go back or ahead 5 seconds, F switches full screen, Escape closes the video.")
	}
	root := ui.Column().Key("video-view").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.C("ground")),
		s.Dynamic(func() s.Attr {
			if shown.Get() {
				return s.Of()
			}
			return s.Cursor(s.CursorNone)
		})).Role(ui.RoleGroup).
		Label(i18n.T("Music video")).Description(help).TabStop(false).FocusRing(false).AutoFocus()
	if !theme.ReducedMotion() {
		// The view fades in over 200 ms. Its own opacity, not s.Enter: the
		// view is made along with the layer it is in, and an element made
		// with its parent does not enter.
		in := ui.NewAnimated(0, ui.Animation{Duration: fadeIn, Ease: ui.Linear})
		root.Style(s.Opacity(in.Get))
		in.Set(1)
	}
	// Any pointer move or press, and any key that reaches the view, brings
	// the controls back.
	root.OnPointerMove(func(float32, float32) { st.wake() })
	root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown, ui.InputPointerDown:
			st.wake()
		}
	})
	root.Children(func() {
		v.header(alpha)
		v.stage(item, pr)
		v.footer(item, pr, status, plat, playing, loading, alpha)
	})
	v.keys(root, plat)
}

// keys are the view's keys, which go to it while the focus is in it (an
// element around the focus takes a key before the window's shortcuts do, as
// v0.2.0's onKeyDown did): Space or K play and pause, Left and Right seek 5 s,
// F is full screen, M mutes, Escape leaves full screen, then closes the view.
// A focused button or link keeps Space and a focused slider its arrows;
// Shift+arrows are not the view's, they go on to the player's 10 s seek.
// A key held down brings the controls back and seeks on, but toggles only
// once: the auto-repeat of Space, K, F, M or Escape does nothing else.
func (v *video) keys(root ui.Element, plat *ui.Memo[platform]) {
	// An element's OnShortcut is an OnKey: the auto-repeat of a key held
	// down is its KeyEvent.Repeat (Context.ShortcutRepeated is the window's
	// shortcuts').
	keyed := func(mods ui.Modifiers, key ui.Key, repeats bool, fn func()) {
		root.OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != mods || k.Key != key {
				return false
			}
			v.view.wake()
			if repeats || !k.Repeat {
				fn()
			}
			return true
		})
	}
	on := func(mods ui.Modifiers, key ui.Key, fn func()) { keyed(mods, key, true, fn) }
	press := func(mods ui.Modifiers, key ui.Key, fn func()) { keyed(mods, key, false, fn) }
	// Space is the view's only while the focus is on the view itself: a
	// button or a link with the focus keeps it, and a slider does nothing
	// with it.
	root.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 || k.Key != ui.KeySpace || !root.Focused() {
			return false
		}
		v.view.wake()
		if !k.Repeat {
			v.tr.Toggle()
		}
		return true
	})
	for _, m := range []ui.Modifiers{0, ui.Shift} {
		press(m, ui.KeyK, v.tr.Toggle)
		press(m, ui.KeyF, func() { v.env.Video.SetFullscreen(!v.env.Video.Fullscreen()) })
		press(m, ui.KeyM, func() {
			if plat.Peek().caps.Volume {
				v.tr.ToggleMute()
			}
		})
	}
	on(0, ui.KeyLeft, func() { v.seekBy(-seekStep, v.now()) })
	on(0, ui.KeyRight, func() { v.seekBy(seekStep, v.now()) })
	press(0, ui.KeyEscape, func() {
		if v.env.Video.Fullscreen() {
			v.env.Video.SetFullscreen(false)
		} else {
			v.env.Video.Close()
		}
	})
}

// text is a single line in one of the theme's type styles; v is a string, or
// a function, signal or memo of one.
func text[V ui.StringValue](v V, style string) ui.Element {
	return theme.Text(v, style).Style(s.SingleLine(true), s.MinWidth(0))
}

// control notes a control's keyboard focus for the idle rule (the controls
// stay while one has it visibly) and returns it.
func (v *video) control(e ui.Element) ui.Element {
	n := v.view.focused
	var seen bool
	ui.Watch(e.FocusVisible, func(on, _ bool) {
		if on == seen {
			return
		}
		seen = on
		if on {
			n.Set(n.Peek() + 1)
		} else {
			n.Set(n.Peek() - 1)
		}
	})
	ui.OnCleanup(func() {
		if seen {
			seen = false
			n.Set(n.Peek() - 1)
		}
	})
	return e
}

// header is the strip over the picture's ground: only the Full screen and
// Close buttons, at the right. The title is the caption in the foot.
func (v *video) header(alpha func() float32) {
	c := ui.Current()
	// Over a hidden title bar (zero in full screen) the picture's top strip
	// is the window's: the buttons it has stay clear of the window's, and the
	// strip drags the window.
	bar := c.TitleBar()
	rtl := ui.Untrack(c.Direction) == ui.RightToLeft // the shell remakes the content when the language changes
	head := ui.Row().Key("header").Style(s.NoShrink(true), s.Gap(4), s.Align(s.Center), s.Justify(s.End),
		s.Dynamic(func() s.Attr {
			b := bar.Get()
			lead, trail := b.Left, b.Right
			if rtl {
				lead, trail = trail, lead
			}
			return s.Of(s.Height(max(48, b.Height)), s.PaddingStart(max(32, lead+8)), s.PaddingEnd(max(32, trail+8)), s.Opacity(alpha()))
		}))
	if ui.Untrack(bar.Get).Height > 0 {
		head.DragWindow()
	}
	head.Children(func() {
		full := v.env.Video.Fullscreen
		v.control(kit.IconButton(
			func() string {
				if full() {
					return "minimize"
				}
				return "maximize"
			},
			func() string {
				if full() {
					return i18n.T("Exit full screen")
				}
				return i18n.T("Full screen")
			}, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM})).Key("full").OnClick(func() {
			v.view.wake()
			v.env.Video.SetFullscreen(!full())
		})
		v.control(kit.IconButton("x", i18n.T("Close video"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM})).Key("close").OnClick(v.env.Video.Close)
	})
}

// caption is the title block at the foot's lower left, on the stage's ground
// and never over the picture: the title with the "SD" mark, then the artist
// and the status. The title and the artist link to their pages and close the
// view.
func (v *video) caption(item *ui.Memo[itemKey], pr *ui.Memo[problem], status *ui.Memo[string]) {
	ui.Column().Key("caption").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
		// Made anew with the playing item.
		ui.DynamicOn(item.Get, func(k itemKey) {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				if path := "/music-video/" + k.id; v.env.Routed(path) {
					// The heading holds the link (MyGo v0.8.1 allows it), so
					// the title is on the headings list and still opens.
					ui.Row().Key("title-h").Style(s.Shrink(1), s.MinWidth(0)).Role(ui.RoleHeading).Level(1).Children(func() {
						l := theme.StyleText(ui.Link(k.name, ""), "heading").Key("title").Style(s.Shrink(1), s.MinWidth(0), s.TextColor(theme.C("ink")), s.SingleLine(true))
						v.control(l)
						l.OnClick(func() {
							v.env.Video.Close()
							v.env.Nav.Push(path)
						})
					})
				} else {
					text(k.name, "heading").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(1)
				}
				ui.Show(func() bool { return pr.Get() == (problem{}) }, func() { kit.SDMark().Style(s.NoShrink(true)) })
			})
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				open := v.env.ArtistOpener()
				if open != nil {
					// The view closes as it goes, like the title's link.
					page := open
					open = func(id string) {
						v.env.Video.Close()
						page(id)
					}
				}
				cur := v.env.Play.State().Current
				kit.ArtistLinks(func() []services.Artist { return v.env.SongArtists.OfPlaying(cur) }, k.artist, theme.C("ink-muted"), kit.ArtistLinksOpts{
					Open: open, Hover: theme.C("ink"),
					Style: func(e ui.Element) { theme.StyleText(e, "sub").Style(s.SingleLine(true), s.MinWidth(0)) },
					Wire:  func(e ui.Element) { v.control(e) },
				})
				v.statusRow(status)
			})
		})
	})
}

// statusRow is the status: Loading the video…, Buffering…, or nothing. It
// reads its text when that changes; the frame the view opens in, which makes
// it with its first text, says it.
func (v *video) statusRow(status *ui.Memo[string]) {
	first := true
	ui.Row().Key("status").Style(s.NoShrink(true), s.Align(s.Center)).Role(ui.RoleStatus).Children(func() {
		ui.DynamicOn(status.Get, func(msg string) {
			// The status row reads its text as it changes; the one it is made
			// with is said here.
			if first {
				first = false
				kit.AnnounceMounted(msg)
			}
			if msg == "" {
				return
			}
			ui.Row().Key(msg).Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Spinner().Style(s.Width(14), s.Height(14)).Role(ui.RoleNone) // the status names it
				text(msg, "meta").Style(s.TextColor(theme.C("ink-muted")))
			})
		})
	})
}

// fitPicture is the largest box of the picture's shape that fits box: the
// picture is letterboxed, never cropped or stretched. Empty before either is
// measured.
func fitPicture(pw, ph, bw, bh float32) (w, h float32) {
	if pw <= 0 || ph <= 0 || bw <= 0 || bh <= 0 {
		return 0, 0
	}
	scale := min(bw/pw, bh/ph)
	return float32(int(pw * scale)), float32(int(ph * scale))
}

// stage is the area between the button strip and the foot: the picture at its
// own shape on black (16:9 before the first picture, with the video's cover
// as a poster until it comes), or the problem in its place. The picture box
// stays built under a problem, so the feed keeps running for a retry.
func (v *video) stage(item *ui.Memo[itemKey], pr *ui.Memo[problem]) {
	st := &v.view
	stage := ui.Column().Key("stage").Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Margin(0, 32, 0, 32), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip))
	size := stage.Size()
	ui.Watch(size.Get, func(sz, _ ui.Size) { st.stage = ui.Rect{W: sz.Width, H: sz.Height} })
	fit := func() (w, h float32) {
		pw, ph := float32(16), float32(9)
		if w, h := v.pictureSize(); w > 0 {
			pw, ph = float32(w), float32(h)
		}
		sz := size.Get()
		return fitPicture(pw, ph, sz.Width, sz.Height)
	}
	stage.Children(func() {
		ui.DynamicOn(pr.Get, func(p problem) {
			if p != (problem{}) {
				v.problemBox(item, p)
			}
		})
		ui.Box().Key("picture").Style(
			s.Width(func() float32 { w, _ := fit(); return w }), s.Height(func() float32 { _, h := fit(); return h }),
			s.Background(s.RGB(0, 0, 0)), s.Overflow(s.Clip)).Hidden(func() bool { return pr.Get() != (problem{}) }).Children(func() {
			if v.feed != nil {
				kit.VideoSurface(v.feed, kit.VideoOpts{})
			}
			ui.DynamicOn(func() string { return item.Get().large }, func(large string) {
				ui.Show(func() bool { return !v.hasPicture() && large != "" }, func() {
					ui.Box().Key("poster").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Children(func() {
						kit.FluidArtwork(v.env.Art, large, posterWidth, kit.ArtOpts{Aspect: shapeVideo, Radius: 0.01})
					})
				})
			})
		})
	})
}

func (v *video) pictureSize() (w, h int) {
	if v.feed == nil {
		return 0, 0
	}
	return v.feed.PictureSize()
}

// problemBox says why there is no picture, in the picture's place, with Apple
// Music as the way to watch.
func (v *video) problemBox(item *ui.Memo[itemKey], pr problem) {
	e := ui.Row().Key("problem").Style(s.MaxWidth(520), s.Gap(12), s.Align(s.Start), s.Padding(16, 20), s.Radius(theme.Current().Radius["lg"]), s.BorderWidth(1), s.BorderColor(theme.C("control-line")), s.BorderStyle(s.Dashed))
	id := item.Peek().id
	e.Children(func() {
		ui.Icon(theme.Icon("circle-alert")).Style(s.FontSize(16), s.TextColor(theme.C("danger")), s.Margin(2, 0, 0, 0), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			// The message is the alert, read as it appears; the ways out
			// under it are not.
			ui.Column().Key("alert").Role(ui.RoleAlert).Label(pr.title).Children(func() {
				theme.StyleText(ui.Text(pr.title), "label").Style(s.TextColor(theme.C("ink")))
				ui.Text(pr.detail).Style(s.TextColor(theme.C("ink-muted")), s.FontSize(theme.Current().Type["sub"].Size), s.Margin(2, 0, 0, 0))
			})
			ui.Row().Style(s.Margin(12, 0, 0, 0), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				v.watchInAppleMusic(id)
				if pr.retry {
					kit.Button(i18n.T("Try again"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("retry").OnClick(v.tr.Toggle)
				}
			})
		})
	})
}

// watchInAppleMusic is the "Watch in Apple Music" button, once the video's
// page (with its link) has loaded.
func (v *video) watchInAppleMusic(id string) {
	q := v.videoQuery(id)
	ui.Show(func() bool { r := q.Get(); return r.HasData && r.Data.Video.URL != "" }, func() {
		kit.Button(i18n.T("Watch in Apple Music"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "external-link"}).Key("watch").OnClick(func() {
			v.openInAppleMusic(q.Peek().Data.Video.URL)
		})
	})
}

// footer is the foot: the seek bar across the full width, then one row on the
// stage's ground: the caption (title, artist, status) at the left, previous,
// play or pause and next in the exact middle, the volume at the right. The
// two outer cells share the leftover width, so the transport stays centred
// whatever the title's length.
func (v *video) footer(item *ui.Memo[itemKey], pr *ui.Memo[problem], status *ui.Memo[string], plat *ui.Memo[platform], playing, loading *ui.Memo[bool], alpha func() float32) {
	state := v.env.Play.State
	ui.Column().Key("footer").Style(s.NoShrink(true), s.Padding(8, 32, 20), s.Opacity(alpha)).Children(func() {
		v.seekBar(playing)
		ui.Row().Style(s.Width(s.Fill), s.Margin(8, 0, 0, 0), s.Gap(24), s.Align(s.Center)).Children(func() {
			v.caption(item, pr, status)
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				v.control(kit.IconButton("skip-back", i18n.T("Previous"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Filled: true, Disabled: func() bool { return !state().Controls.Previous }})).Key("prev").OnClick(v.tr.Prev)
				disc := kit.Button("", kit.ButtonOpts{
					Variant: kit.Play, Size: kit.SizeLG,
					Icon:      func() string { icon, _ := kit.PlayPauseIcon(state().State); return icon },
					Spin:      loading.Get,
					Filled:    func() bool { return !loading.Get() },
					A11yLabel: func() string { _, name := kit.PlayPauseIcon(state().State); return name },
				}).Key("play").Style(s.Width(44), s.Height(44))
				v.control(disc).OnClick(v.tr.Toggle)
				v.control(kit.IconButton("skip-forward", i18n.T("Next"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Filled: true, Disabled: func() bool { return !state().Controls.Next }})).Key("next").OnClick(v.tr.Next)
			})
			ui.Row().Style(s.Grow(1), s.Basis(0), s.Justify(s.End), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Show(func() bool { return plat.Get().caps.Volume }, v.volume)
			})
		})
	})
}

// seekBar is the elapsed time, the slider and what is left, live from the
// playback mirror. Dragging shows where it will go and seeks once, when the
// pointer lets go (or a key moved it).
func (v *video) seekBar(playing *ui.Memo[bool]) {
	st := &v.view
	state := v.env.Play.State
	dur := func() time.Duration { return time.Duration(state().DurationMs) * time.Millisecond }
	pos := func() time.Duration {
		d := dur()
		if d <= 0 {
			return 0
		}
		return min(st.seek.Pos(), d)
	}
	ui.Row().Key("seek").Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
		theme.FiguresOf(func() string { return i18n.FormatDuration(pos()) }, "meta").Style(s.SingleLine(true), s.MinWidth(0), s.Width(48), s.NoShrink(true), s.TextColor(theme.C("ink-muted")))
		sl := st.seek.Slider(kit.SliderOpts{
			A11yLabel: i18n.T("Seek"),
			ValueText: func() string {
				return i18n.T("{at} of {total}", "at", i18n.FormatDuration(pos()), "total", i18n.FormatDuration(dur()))
			},
			Disabled: func() bool { return dur() <= 0 },
			Step:     1,
			Range:    theme.C("amber"),
		})
		v.control(sl).Key("seek-slider")
		left := func() string { return i18n.FormatDuration(max(dur()-pos(), 0)) }
		theme.FiguresOf(func() string { return "−" + left() }, "meta").Style(s.SingleLine(true), s.MinWidth(0), s.Width(48), s.TextAlign(s.End), s.NoShrink(true), s.TextColor(theme.C("ink-muted"))).
			Label(func() string { return i18n.T("{left} left", "left", left()) })
	})
}

// volume is the mute button and the volume slider; the wheel and a
// trackpad's swipe over them change the volume (kit.VolumeWheel), and bring
// the faded controls back.
func (v *video) volume() {
	state := v.env.Play.State
	vol := ui.Row().Key("volume-control").Style(s.Gap(4), s.Align(s.Center))
	v.wheel.Attach(vol, v.tr)
	vol.Children(func() {
		v.control(kit.IconButton(
			func() string { icon, _ := kit.VolumeIcon(state().Volume); return icon },
			func() string { _, name := kit.VolumeIcon(state().Volume); return name },
			kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM})).Key("mute").OnClick(v.tr.ToggleMute)
		pct := ui.NewSignal(ui.Untrack(func() float64 { return state().Volume * 100 }))
		ui.Watch(func() float64 { return state().Volume * 100 }, func(p, _ float64) { pct.Set(p) })
		sl := kit.Slider(pct, 0, 100, kit.SliderOpts{
			A11yLabel: i18n.T("Volume"), Width: 96, Range: theme.C("ink-muted"), // 0 to 100: no value text, which would say the number a third time
		}).Key("volume")
		v.control(sl).OnChange(func() { v.tr.SetVolume(pct.Peek() / 100) })
	})
}

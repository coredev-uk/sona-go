package miniplayer

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// pad is the margin of the text block from the window's other edges, and
	// coverSize the cover's side: the cover takes the window's whole height
	// (132 DIPs) and its leading edge, with no margin.
	pad       = 12
	coverSize = 132
	// hitH is the height of the seek line's hit area at the window's foot;
	// the line itself is 2px (4 while hovered or focused).
	hitH = 12
)

// content is the mini player window's whole content (Slots.Mini): the cover
// fills the window's height at the leading edge, the song, the line being
// sung and the transport sit beside it over the cover's wash, and the
// progress is a hairline along the whole foot. The background is the
// window's handle: dragging it moves the window; the controls take their own
// presses.
//
//	[cover | Title                         [Open Sona][x]
//	[cover | Artist
//	[cover | ♪ the line being sung
//	[cover | −2:31                    ( prev PLAY next )
//	━━━━━━━━━━━━━━━━o─────────────────────────────────────
//
// It is made once; what the playback changes is followed by the parts that
// show it.
func (m *mini) content() {
	m.win = ui.Current()
	state := m.env.Play.State
	m.announce.Watch(state)
	hidden := ui.Current().WindowHidden() // a hidden window arms no second timer
	m.seek = kit.NewSeekDrag(kit.SeekOpts{
		Playing: func() bool { return state().State == store.StatePlaying },
		Length:  func() time.Duration { return time.Duration(state().DurationMs) * time.Millisecond },
		Live:    m.env.Play.Position,
		Visible: func() bool { return !hidden.Get() },
		Commit:  func(to time.Duration) { m.tr.SeekTo(to, m.now()) },
	})
	// The sung line follows the lyrics' timing offset the main window changes,
	// even while the song is paused.
	stop := lyricsync.Session().OnChange(func() { m.env.Post(func() { m.tick.Set(m.tick.Peek() + 1) }) })
	ui.OnCleanup(stop)
	m.menusFor()

	backdrop := func() string {
		if cur := state().Current; cur != nil {
			return cur.Backdrop
		}
		return ""
	}
	cover := func() string {
		if cur := state().Current; cur != nil {
			return cur.Art.Medium
		}
		return ""
	}
	hasCur := ui.NewMemo(func() bool { return state().Current != nil })
	root := kit.Backdrop(m.env.Art, kit.BackdropOpts{Src: backdrop}, func() {
		ui.Row().Key("body").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			// A radius that rounds nothing: the cover meets the window's
			// corners, which are the window's to round.
			ui.DynamicOn(cover, func(src string) {
				m.playingRow("cover", kit.Artwork(m.env.Art, src, coverSize, kit.ArtOpts{Radius: 0.01}).Style(s.NoShrink(true)))
			})
			ui.Column().Key("col").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.Padding(pad, pad, pad, pad+2)).Children(func() {
				m.head()
				m.third()
				m.controls()
			})
			m.menus.PopupFor(hasCur.Get)
		})
		m.seekLine()
	}).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.C("surface"))).DragWindow().Role(ui.RoleGroup).Label(i18n.T("Sona Mini Player"))
	m.playingMenu(root)
	m.playingKeys(root)
}

// leadingWindowButtons reports the window's own buttons on the start side:
// macOS's inset title bar, or a desktop that puts Close first. Followed.
func (m *mini) leadingWindowButtons() bool {
	r := store.UseCapabilities(m.env.Queries, m.env.Core)
	if !r.HasData {
		return false
	}
	w := r.Data.WindowControls
	if w.Native == "inset" {
		return true
	}
	for _, b := range w.Start {
		if b == "close" {
			return true
		}
	}
	return false
}

// songKey is what the song's lines are made of: they are made anew when it
// changes.
type songKey struct {
	has              bool
	id, name, artist string
}

// head is the song's title and artist, and the window's own buttons, Close
// outermost on the side the platform puts it.
func (m *mini) head() {
	state := m.env.Play.State
	leading := ui.NewMemo(m.leadingWindowButtons)
	key := ui.NewMemo(func() songKey {
		cur := state().Current
		if cur == nil {
			return songKey{}
		}
		return songKey{true, cur.ID, cur.Name, cur.Artist}
	})
	ui.DynamicOn(leading.Get, func(leading bool) {
		ui.Row().Key("head").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
			if leading {
				m.chrome(leading)
			}
			song := ui.Column().Key("song").Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
			song.Children(func() {
				ui.DynamicOn(key.Get, func(k songKey) {
					if !k.has {
						text(i18n.T("Not playing"), "heading").Style(s.TextColor(theme.C("ink-muted")))
						// translators: Line of the small player when nothing is playing.
						text(i18n.T("Choose music in the main window"), "sub").Style(s.TextColor(theme.C("ink-faint")))
						return
					}
					cur := state().Current
					text(cur.Name, "heading").Style(s.TextColor(theme.C("ink"))).Tooltip(cur.Name)
					m.artist(cur)
				})
			})
			m.playingRow("song", song)
			if !leading {
				m.chrome(leading)
			}
		})
	})
}

// chrome is the window's buttons: Open Sona and Close.
func (m *mini) chrome(leading bool) {
	ui.Row().Key("window").Style(s.Gap(2), s.NoShrink(true), s.Margin(-2, 0, 0, 0), s.Align(s.Center)).Role(ui.RoleGroup).Label(i18n.T("Window")).Children(func() {
		open := func() {
			kit.Button("", kit.ButtonOpts{
				// translators: Button of the small player: brings the main window back.
				Variant: kit.Ghost, Size: kit.SizeXS, Icon: "app-window", Muted: true, A11yLabel: i18n.T("Open Sona"),
			}).Key("expand").OnClick(m.expand)
		}
		closeBtn := func() {
			kit.Button("", kit.ButtonOpts{
				// translators: Button of the small player: closes it. Sentence case, unlike the tray's "Close Mini Player".
				Variant: kit.Ghost, Size: kit.SizeXS, Icon: "x", Muted: true, A11yLabel: i18n.T("Close mini player"),
			}).Key("close").OnClick(m.close)
		}
		if leading {
			closeBtn()
			open()
			return
		}
		open()
		closeBtn()
	})
}

// third is the line under the song, which takes the room left: a failed
// command's message for a few seconds, else the line being sung, else what
// needs the user or what plays (the album, Live radio…).
func (m *mini) third() {
	c := ui.Current()
	third := ui.NewMemoFunc(m.thirdNow, sameThird)
	// The timer of the next sung line or word, set again each time the line
	// is worked out afresh.
	type wake struct {
		next    int64
		tick    int
		playing bool
	}
	var cancel func()
	ui.Watch(func() wake {
		return wake{third.Get().next, m.tick.Get(), m.env.Play.State().State == store.StatePlaying}
	}, func(w, _ wake) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if w.playing && w.next != lyricsync.Never {
			cancel = c.After(lyricsync.Dur(max(w.next, 0)+1), func() {
				cancel = nil
				m.tick.Set(m.tick.Peek() + 1)
			})
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	col := ui.Column().Key("third").Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(18), s.Margin(2, 0, 0, 0))
	col.Children(func() {
		ui.Dynamic(func() {
			t := third.Get()
			switch t.kind {
			case thirdNotice:
				ui.Row().Key("notice").Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Tooltip(t.text).Children(func() {
					ui.Icon(theme.Icon("circle-alert")).Key("alert").Style(s.FontSize(14), s.TextColor(theme.C("danger")), s.NoShrink(true))
					quiet(t.text).Style(s.TextColor(theme.C("ink")))
				})
			case thirdSung:
				m.sungLine(t)
			default:
				quiet(t.text).Style(s.TextColor(theme.C("ink-faint")))
			}
		})
	})
	m.playingRow("third", col)
}

// controls is the foot of the text block: the time left (a live station has
// its live marker) at the start, the transport at the trailing side.
func (m *mini) controls() {
	state := m.env.Play.State
	live := ui.NewMemo(func() bool { cur := state().Current; return cur != nil && cur.Live })
	idle := func() bool { return state().Current == nil }
	ui.Row().Key("controls").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Show(live, func() {
			kit.LiveMarker(func() bool { return state().State == store.StatePlaying }).Style(s.NoShrink(true))
		}, m.timeLeft)
		ui.Box().Key("gap").Style(s.Grow(1), s.Basis(0))
		ui.Row().Key("transport").Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			m.stepButton("prev", "skip-back", i18n.T("Previous"), func(st services.PlaybackState) bool { return st.Controls.Previous }, m.tr.Prev)

			kit.Button("", kit.ButtonOpts{
				Variant: kit.Play, Size: kit.SizeSM,
				Icon:      func() string { icon, _ := kit.PlayPauseIcon(state().State); return icon },
				Spin:      func() bool { return state().State == store.StateLoading },
				Disabled:  idle,
				A11yLabel: func() string { _, name := kit.PlayPauseIcon(state().State); return name },
			}).Key("play").OnClick(m.tr.Toggle)

			m.stepButton("next", "skip-forward", i18n.T("Next"), func(st services.PlaybackState) bool { return st.Controls.Next }, m.tr.Next)
		})
	})
}

// stepButton is Previous or Next. It is disabled for what can't be pressed
// now (nothing playing, the end of the queue); a control that doesn't apply
// to what plays (a live station) stays enabled, keeps its place in the Tab
// order and says why as its description, and the press does nothing.
func (m *mini) stepButton(key, icon, name string, applies func(services.PlaybackState) bool, act func()) {
	state := m.env.Play.State
	reason := func() string {
		st := state()
		return kit.ControlUnavailable(st, applies(st))
	}
	disabled := func() bool {
		st := state()
		return st.Current == nil || (!applies(st) && reason() == "")
	}
	kit.Button("", kit.ButtonOpts{
		Variant: kit.Ghost, Size: kit.SizeSM, Icon: icon, A11yLabel: name, Disabled: disabled,
		Reason: func() string {
			if disabled() {
				return ""
			}
			return reason()
		},
	}).Key(key).OnClick(func() {
		if !disabled() && reason() == "" {
			act()
		}
	})
}

// position is where the song is: the dragged position while the user drags
// the seek line, else the mirror's, kept inside the song. Followed.
func (m *mini) position() (pos, dur time.Duration) {
	s := m.env.Play.State()
	dur = time.Duration(s.DurationMs) * time.Millisecond
	pos = m.seek.Pos()
	if s.Current == nil {
		pos = 0
	}
	return min(pos, max(dur, 0)), dur
}

// timeLeft is the time left of the song in the meta style, tabular so the
// figures do not shift as it counts down.
func (m *mini) timeLeft() {
	theme.FiguresOf(func() string {
		pos, dur := m.position()
		if m.env.Play.State().Current == nil || dur <= 0 {
			return "–:––"
		}
		return "−" + i18n.FormatDuration(max(dur-pos, 0))
	}, "meta").Key("left").Style(s.SingleLine(true), s.MinWidth(0), s.NoShrink(true), s.TextColor(theme.C("ink-muted")))
}

// seekLine is the progress and the seek bar in one: a hairline along the
// window's whole foot, over the cover too, drawn by a slider whose hit area
// is hitH high. Dragging shows where it will go and seeks once, when the
// pointer lets go (or a key moved it). It grows to 4px under the pointer and
// while focused, which also draws its thumb. A live station has no seek bar
// (its marker is in the controls); the line is then not drawn. While the
// song plays the line follows the clock a frame at a time (kit.Playhead).
func (m *mini) seekLine() {
	c := ui.Current()
	state := m.env.Play.State
	live := ui.NewMemo(func() bool { cur := state().Current; return cur != nil && cur.Live })
	ui.Show(func() bool { return !live.Get() }, func() {
		can := func() bool {
			st := state()
			return st.Current != nil && st.DurationMs > 0 && st.Controls.Seek
		}
		sl := m.seek.Slider(kit.SliderOpts{
			A11yLabel: i18n.T("Seek"), Step: 1,
			Disabled: func() bool { return !can() },
			ValueText: func() string {
				if !can() {
					return ""
				}
				pos, dur := m.position()
				return i18n.T("{at} of {total}", "at", i18n.FormatDuration(pos), "total", i18n.FormatDuration(dur))
			},
		}).Key("seek").Style(s.Cursor(s.CursorPointer), s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(hitH), s.Padding(0))
		head := m.seek.Playhead()
		track, rng, ink, ring := theme.C("ink").Alpha(0.12), theme.C("amber"), theme.C("ink"), theme.C("ring")
		rtl := ui.Untrack(c.Direction) == ui.RightToLeft // the shell remakes the content when the language changes
		// What the drawing reads, set where it is followed.
		var built float32
		var grown, focus, hovered bool
		sl.OnHover(func(in bool) { hovered = in; sl.Repaint() })
		ui.Effect(func() {
			pos, dur := m.position()
			built = 0
			if can() {
				built = float32(min(max(pos.Seconds()/max(dur.Seconds(), 1), 0), 1))
			}
			focus = sl.FocusVisible()
			grown = can() && (focus || m.seek.Active())
			sl.Repaint()
		})
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			at := head.Frac(p, built)
			grow := grown || (hovered && can())
			h := float32(2)
			if grow {
				h = 4
			}
			y := r.Y + r.H - h
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: h}, track, 0)
			// The line grows from the window's leading edge (the right one in
			// right-to-left): whole while the bar moves, scaled by how far along.
			head.Fill(p, ui.Rect{X: r.X, Y: y, W: r.W, H: h}, at, rtl, rng, 0)
			if grow {
				const d = 10
				// The thumb's centre is at the fill's edge, kept inside the line.
				thumb := func(at float32) float32 {
					edge := r.X + r.W*at
					if rtl {
						edge = r.X + r.W*(1-at)
					}
					return min(max(edge-d/2, r.X), r.X+r.W-d)
				}
				head.Travel(p, thumb(at)-thumb(0), func(off float32) {
					k := ui.Rect{X: thumb(0) + off, Y: y + h/2 - d/2, W: d, H: d}
					if focus {
						p.Fill(ui.Rect{X: k.X - 3, Y: k.Y - 3, W: d + 6, H: d + 6}, ring, d/2+3)
					}
					p.Fill(k, ink, d/2)
				})
			}
		})
	})
}

// text is a single line of text in one of the theme's type styles; v is a
// string, or a function, signal or memo of one.
func text[V ui.StringValue](v V, style string) ui.Element {
	return theme.Text(v, style).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
}

// quiet is text of the line under the song's size.
func quiet(v string) ui.Element { return text(v, "sub").Tooltip(v) }

// artist is the playing song's artist: a link to their page, or a button that
// opens a menu of them when the song has several (kit.ArtistLinks, as the
// player bar's), plain text where that page is not ported. The page opens in
// the main window, which comes back first.
func (m *mini) artist(cur *services.QueueItem) {
	var open func(id string)
	if o := m.env.ArtistOpener(); o != nil {
		open = func(id string) {
			m.expand()
			o(id)
		}
	}
	kit.ArtistLinks(func() []services.Artist { return m.env.SongArtists.OfPlaying(cur) }, cur.Artist, theme.C("ink-muted"), kit.ArtistLinksOpts{
		Open: open,
		Style: func(e ui.Element) {
			theme.StyleText(e, "sub").Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1)).Tooltip(cur.Artist)
		},
		Wire: func(e ui.Element) { m.playingRow("artist", e) },
	})
}

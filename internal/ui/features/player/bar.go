package player

import (
	"math"
	"net/url"
	"reflect"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// getter reads v, a T or a function, signal or memo giving one, as a
// function (a nil v is T's zero).
func getter[T any](v any) func() T {
	switch x := v.(type) {
	case nil:
		var zero T
		return func() T { return zero }
	case T:
		return func() T { return x }
	case func() T:
		return x
	case *ui.Signal[T]:
		return x.Get
	case *ui.Memo[T]:
		return x.Get
	}
	panic("player: a " + reflect.TypeOf(v).String() + " is not a value, function, signal or memo of the wanted type")
}

// sameItem says whether two playing items are the same entry with the same
// words: the playing item's memo wakes only for a change of it, not for each
// snapshot of the position.
func sameItem(a, b *services.QueueItem) bool {
	if a == nil || b == nil {
		return a == b
	}
	return reflect.DeepEqual(a, b)
}

// state is the playback snapshot, followed.
func (p *player) state() services.PlaybackState { return p.env.Play.State() }

// cur is the playing item (nil: nothing), followed: it changes with the
// item, not with each snapshot.
func (p *player) cur() *services.QueueItem { return p.curM.Get() }

// idle reports nothing playing, followed.
func (p *player) idle() bool { return p.curM.Get() == nil }

// live reports a live station playing, followed.
func (p *player) live() bool { c := p.curM.Get(); return c != nil && c.Live }

// playing reports the song playing, followed.
func (p *player) playing() bool { return p.state().State == store.StatePlaying }

// bar is NowPlayingBar, the transport deck: the seek bar runs along the whole
// top edge, the song stands at the left, the transport (the times flanking
// it) in the middle, the sleep timer, lyrics, queue and volume at the right,
// 72 high over a wash of the cover.
//
//	━━━━━━━━━━━━━━━━o───────────────────────────────────────────────────────
//	[cover] Title ☆            0:42  shuffle prev (PLAY) next repeat  3:58       [moon][mic][queue][mute] ──o──
//	        Artist · Album
func (p *player) bar() {
	p.toasts()
	p.announce.Watch(p.state)
	p.seek = p.newSeek()
	tk := theme.Current()
	backdrop := func() string {
		if cur := p.cur(); cur != nil {
			return cur.Backdrop
		}
		return ""
	}
	ui.Column().Style(s.Height(tk.Metric["player-bar"]), s.Width(s.Fill), s.Background(theme.C("surface"))).Label(i18n.T("Player")).Role(ui.RoleRegion).Children(func() {
		kit.Backdrop(p.env.Art, kit.BackdropOpts{Src: backdrop}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, barPadX), s.Gap(24), s.Align(s.Center)).Children(func() {
				p.song()
				p.transport()
				// Built after the transport, so that Tab goes on from Repeat to
				// Seek; it is out of the flow, over the bar's top edge.
				p.seekStrip()
				p.volumeControls()
			})
		}).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill))
	})
}

// can reports that the song can be sought: it has a length and Go says so.
func (p *player) can() bool {
	st := p.state()
	return st.Current != nil && !st.Current.Live && st.DurationMs > 0 && st.Controls.Seek
}

// length is the playing song's length (0 when unknown), followed.
func (p *player) length() time.Duration {
	return time.Duration(p.state().DurationMs) * time.Millisecond
}

// song is the left column: the cover, the title and the line under it.
func (p *player) song() {
	row := ui.Row().Key("song").Style(s.Grow(1), s.Basis(0), s.MinWidth(160), s.Gap(12), s.Align(s.Center))
	row.Children(func() {
		p.cover()
		ui.Column().Style(s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				ui.DynamicOn(p.curM.Get, func(cur *services.QueueItem) {
					if cur == nil {
						label(i18n.T("Not playing"), "label").Style(s.TextColor(theme.C("ink-muted")))
						return
					}
					p.link("title", cur.Name, p.titlePath(cur), "label", theme.C("ink"))
				})
				ui.Show(func() bool { return p.cur() != nil && p.state().Preview }, func() {
					// Apple's 30-second clip instead of the song (SONA_PREVIEW=1).
					tag(i18n.TC("a song playing as its 30-second preview", "Preview"), i18n.T("Apple Music's 30-second preview, not the full song"))
				})
				ui.Show(func() bool { return p.cur() != nil && p.state().Spatial }, func() {
					// Apple's binaural rendition, not the stereo stream. It gives way
					// before the title does: the wrapper shrinks far faster and clips.
					ui.Row().Key("spatial").Style(s.Shrink(100), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
						kit.SpatialMark()
					})
				})
			})
			p.subline()
		})
		ui.DynamicOn(p.curM.Get, func(cur *services.QueueItem) { p.ratingButtons(cur, true) })
	})
	p.playingMenu(row, &p.menus.bar)
}

// cover is the cover in a button that opens or closes Now Playing; what a
// local broadcaster says is on air wins over the station's art.
func (p *player) cover() {
	src := func() string {
		st := p.state()
		if st.Current == nil {
			return ""
		}
		if st.OnAir != nil && st.OnAir.Art.Small != "" {
			return st.OnAir.Art.Small
		}
		return st.Current.Art.Small
	}
	name := func() string {
		switch {
		case p.idle():
			return i18n.T("Nothing playing")
		case p.videoPlaying():
			return i18n.T("Show video")
		case p.ui.overlay.Get() != overlayNone:
			return i18n.T("Close now playing")
		}
		return i18n.T("Open now playing")
	}
	b := ui.ButtonBase().Key("cover").Label(name).Disabled(p.idle).
		Style(s.NoShrink(true), s.Radius(theme.Current().Radius["sm"]), s.Padding(0), s.Background(s.Transparent)).Ref(&p.coverBtn)
	b.Children(func() {
		ui.DynamicOn(src, func(src string) { kit.Artwork(p.env.Art, src, 48, kit.ArtOpts{}).Style(s.NoShrink(true)) })
	})
	// The button takes the pointer from the row: it opens the menu itself.
	p.playingRow(b, &p.menus.bar)
	b.OnClick(func() {
		if p.cur() == nil {
			return
		}
		switch {
		case p.videoPlaying() && p.env.Video != nil:
			p.env.Video.OpenFrom(p.coverBtn)
		case p.ui.overlay.Peek() != overlayNone:
			p.ui.closeOverlay()
		default:
			p.opened(p.coverBtn, func() { p.ui.openNowPlaying("") })
		}
	})
}

// titlePath is the page the playing item's name links to ("" for none): a
// live station its page (a local broadcaster has none), a music video its
// page, a song its album with the song marked.
func (p *player) titlePath(cur *services.QueueItem) string {
	switch {
	case cur.Live && cur.Broadcast:
		return ""
	case cur.Live:
		return "/station/" + url.PathEscape(cur.ID)
	case cur.Video:
		id := cur.CatalogID
		if id == "" {
			id = cur.ID
		}
		return "/music-video/" + url.PathEscape(id)
	case cur.AlbumID != "":
		return "/album/" + url.PathEscape(cur.AlbumID) + "?song=" + url.QueryEscape(cur.ID)
	}
	return ""
}

// link is text that goes to path in the router when that page is ported;
// else plain text. Outside a page ui.Link would hand its URL to the
// browser, so it has an empty URL and the click pushes the path.
func (p *player) link(key, text, path, style string, color s.Color) {
	if path == "" || !p.env.Routed(path) {
		label(text, style).Style(s.TextColor(color))
		return
	}
	l := ui.Link(text, "").Key(key).Style(theme.Type(style), s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.TextColor(color), s.Cursor(s.CursorPointer),
		s.Hover(s.Underline(true)))
	l.OnClick(func() {
		p.env.Nav.Push(path)
	})
	// The link takes the pointer from the song around it: it opens the menu itself.
	p.playingRow(l, &p.menus.bar)
}

// separator is " · " between the artist and the album: as wide as its text
// and never shrunk, so the artist and the album give way to each other and
// it stays whole between them (a single-line text asked to shrink by even a
// pixel would clip its dot).
func (p *player) separator(style string) {
	t := theme.Current().Type[style]
	// Measured between two letters: a text's measure drops its edge spaces.
	base := s.Of(s.Font(theme.FontFamily), s.FontSize(t.Size), s.FontWeight(int(t.Weight)))
	span := func(text string) float32 { return ui.ShapeText(text, base, 0).Width }
	w := float32(math.Ceil(float64(span("x · x")-2*span("x")))) + 1
	// Decorative: the artist and the album are two links, and a screen reader
	// would stop on the dot between them (VoiceOver: a text stop of its own).
	theme.Text(" · ", style).Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Width(w), s.MinWidth(w), s.Shrink(0), s.TextAlign(s.Center)).Role(ui.RoleNone)
}

// artist is the song's artist in the type style given: a link to their page,
// or a button that opens a menu of them when the song has several, plain text
// where that page is not ported.
func (p *player) artist(cur *services.QueueItem, style string, color s.Color) {
	kit.ArtistLinks(func() []services.Artist { return p.env.SongArtists.OfPlaying(cur) }, cur.Artist, color, kit.ArtistLinksOpts{
		Open:  p.env.ArtistOpener(),
		Style: func(e ui.Element) { theme.StyleText(e, style).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1)) },
		// The link takes the pointer from the song around it: it opens the menu itself.
		Wire: func(e ui.Element) { p.playingRow(e, &p.menus.bar) },
	})
}

func (p *player) artistRouted(cur *services.QueueItem) bool {
	return cur.ArtistID != "" && p.env.Routed("/artist/"+url.PathEscape(cur.ArtistID))
}

// albumRouted: the album link opens the album itself (the title's link is the
// one that marks the song).
func (p *player) albumRouted(cur *services.QueueItem) bool {
	return cur.Album != "" && cur.AlbumID != "" && p.env.Routed("/album/"+url.PathEscape(cur.AlbumID))
}

// sublineKind is which line stands under the title.
type sublineKind int

const (
	subNone sublineKind = iota
	subChoose
	subSignIn
	subNoCDM
	subFailed
	subLive
	subEmpty
	subLinks
	subText
)

// sublineKey is what decides the line under the title: the line is made
// again when it changes (not for each snapshot of the position).
type sublineKey struct {
	kind                 sublineKind
	uid                  uint64
	id, name, artist, al string
	err                  services.ErrorCode
}

// sublineOf is the key of the line for the snapshot st.
func (p *player) sublineOf(st services.PlaybackState) sublineKey {
	cur := st.Current
	if cur == nil {
		return sublineKey{kind: subChoose}
	}
	k := sublineKey{uid: cur.UID, id: cur.ID, name: cur.Name, artist: cur.Artist, al: cur.Album}
	switch {
	case st.AuthRequired:
		k.kind = subSignIn
	case st.NoCDM:
		k.kind = subNoCDM
	case st.State == "error" && st.Error != "":
		k.kind, k.err = subFailed, st.Error
	case cur.Live:
		k.kind = subLive
	case cur.Artist == "" && cur.Album == "":
		k.kind = subEmpty
	case p.artistRouted(cur) || p.albumRouted(cur):
		k.kind = subLinks
	default:
		k.kind = subText
	}
	return k
}

// subline is the line under the title: what needs the user, what failed,
// or the artist and album.
func (p *player) subline() {
	key := ui.NewMemo(func() sublineKey { return p.sublineOf(p.state()) })
	ui.DynamicOn(key.Get, func(k sublineKey) {
		cur := p.curM.Peek()
		switch k.kind {
		case subChoose:
			label(i18n.T("Choose a song, album or playlist to start"), "sub").Style(s.TextColor(theme.C("ink-faint")))
		case subSignIn:
			msg := i18n.T("Sign in again to keep playing")
			if p.env.Surfaces == nil {
				label(msg, "sub").Style(s.TextColor(theme.C("ink")))
				return
			}
			// A button that opens the account dialog: it looks as the plain line
			// does (ink, underlined, the line's own height), is a Tab stop and is
			// on the accessibility tree under the line's words.
			b := ui.ButtonBase().Key("sign-in").Style(s.Padding(0), s.MinWidth(0), s.Shrink(1), s.Background(s.Transparent), s.Radius(theme.Current().Radius["sm"]), s.Cursor(s.CursorPointer))
			b.Children(func() { label(msg, "sub").Style(s.TextColor(theme.C("ink")), s.Underline(true)) })
			b.OnClick(func() {
				p.env.Surfaces.OpenAccount()
			})
		case subNoCDM:
			p.env.PlayerNotice.Build() // features/cdm's notice
		case subFailed:
			// The line says what happened, the tooltip why (Go's error code, worded).
			// It is a status, said once as it appears (TrackAnnouncer.AnnounceFailure);
			// keyed by the item, so another item's failure is a new status and not
			// a change MyGo reads as well.
			msg := kit.FailureLine(cur)
			ui.Row().Key("failed:"+cur.ID).Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Role(ui.RoleStatus).Label(msg).Tooltip(i18n.ErrorText(k.err)).Children(func() {
				ui.Icon(theme.Icon("circle-alert")).Style(s.FontSize(14), s.TextColor(theme.C("danger")))
				label(msg, "sub").Style(s.TextColor(theme.C("ink")))
			})
		case subLive:
			// A live station has no seek bar: its marker and what is on air stand
			// under its name.
			p.liveLine(cur)
		case subEmpty:
			// A broadcaster names no provider: its name stands alone.
		case subLinks:
			// Artist, " · ", album: each a link when its page is ported, else
			// text, so a routed album links beside an artist that does not. Several
			// artists are one button that opens a menu of them.
			ui.Row().Style(s.MinWidth(0), s.Shrink(1), s.Align(s.Center)).Children(func() {
				if cur.Artist != "" {
					p.artist(cur, "sub", theme.C("ink-muted"))
				}
				if cur.Album == "" {
					return
				}
				if cur.Artist != "" {
					p.separator("sub")
				}
				alp := ""
				if p.albumRouted(cur) {
					alp = "/album/" + url.PathEscape(cur.AlbumID)
				}
				p.link("album", cur.Album, alp, "sub", theme.C("ink-muted"))
			})
		default:
			line := cur.Artist
			if cur.Album != "" {
				line += " · " + cur.Album
			}
			label(line, "sub").Style(s.TextColor(theme.C("ink-muted")))
		}
	})
}

// transport is the middle: the elapsed time, the buttons with the play disc
// at the centre, the length. The seek bar is the bar's top edge (seekStrip);
// a live station has no times.
func (p *player) transport() {
	notLive := func() bool { return !p.live() }
	ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Show(notLive, func() {
			figuresLabel(func() string {
				if p.idle() {
					return "–:––"
				}
				return i18n.FormatDuration(p.seek.drag.Pos())
			}, "meta").Style(s.Width(40), s.NoShrink(true), s.TextAlign(s.End), s.TextColor(theme.C("ink-muted")))
		})
		shuffle := func() string { return unavailable(p.state(), ctlShuffle) }
		p.iconButton("shuffle", "shuffle", func() string {
			if p.state().Shuffle && shuffle() == "" {
				return i18n.T("Shuffle on")
			}
			return i18n.T("Shuffle off")
		}, p.idle, shuffle, func() bool { return p.state().Shuffle && shuffle() == "" }, p.toggleShuffle)
		p.prevButton()
		p.playButton()
		p.nextButton()
		repeat := func() string { return unavailable(p.state(), ctlRepeat) }
		p.iconButton("repeat", func() string {
			if repeat() == "" && p.state().Repeat == "one" {
				return "repeat-1"
			}
			return "repeat"
		}, func() string {
			switch st := p.state(); {
			case repeat() != "" || st.Repeat == "off":
				return i18n.T("Repeat off")
			case st.Repeat == "all":
				return i18n.T("Repeat all")
			}
			return i18n.T("Repeat one")
		}, p.idle, repeat, func() bool { return p.state().Repeat != "off" && repeat() == "" }, p.cycleRepeat)
		ui.Show(notLive, func() {
			figuresLabel(func() string {
				if p.idle() {
					return "–:––"
				}
				return i18n.FormatDuration(p.length())
			}, "meta").Style(s.Width(40), s.NoShrink(true), s.TextColor(theme.C("ink-faint")))
		})
	})
}

// prevButton, playButton and nextButton are the transport's three controls,
// built as the bar sets them and as Full-Screen Lyrics' strip does: the same
// commands (kit.Transport), the same guards (a live station has no previous
// or next), the same keys in their tooltips.
func (p *player) prevButton() {
	p.iconButton("prev", "skip-back", i18n.T("Previous"), func() bool {
		st := p.state()
		return st.Current == nil || (!st.Controls.Previous && unavailable(st, ctlPrevious) == "")
	}, func() string { return unavailable(p.state(), ctlPrevious) }, nil, p.tr.Prev)
}

// playButton is the amber play disc: play, pause, or the spinner while the
// song loads.
func (p *player) playButton() {
	loading := func() bool { return p.state().State == store.StateLoading }
	icon := func() string { i, _ := kit.PlayPauseIcon(p.state().State); return i }
	name := func() string { _, n := kit.PlayPauseIcon(p.state().State); return n }
	kit.Button("", kit.ButtonOpts{
		Variant: kit.Play, Size: kit.SizeLG, Icon: icon, Filled: func() bool { return !loading() }, Spin: loading, Disabled: p.idle, A11yLabel: name,
		Keys: p.keysOf("player.toggle"),
	}).Key("play").Style(s.Width(playDisc), s.Height(playDisc), s.NoShrink(true)).OnClick(p.tr.Toggle)
	ui.Show(loading, func() {
		// The spinner is only seen: this is what a screen reader finds of
		// it, beside the button (no size, so the row does not move).
		ui.Box().Key("loading").Style(s.Position(s.Absolute), s.Width(0), s.Height(0)).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	})
}

func (p *player) nextButton() {
	p.iconButton("next", "skip-forward", i18n.T("Next"), func() bool {
		st := p.state()
		return st.Current == nil || (!st.Controls.Next && unavailable(st, ctlNext) == "")
	}, func() string { return unavailable(p.state(), ctlNext) }, nil, p.tr.Next)
}

// playDisc is the play disc's diameter: larger than the other controls, as the
// transport's one centre.
const playDisc = 44

// barShortcuts is the shortcut each of the bar's icon buttons stands for,
// whose keys its tooltip shows.
var barShortcuts = map[string]string{
	"shuffle": "player.shuffle", "prev": "player.previous", "next": "player.next", "repeat": "player.repeat",
	"mute": "player.mute", "queue-toggle": "player.queue", "lyrics": "player.lyrics", "video": "player.video",
}

// keysOf are the keys of a shortcut, read when the button shows them.
func (p *player) keysOf(id string) func() []string {
	return func() []string { return p.env.KeysOf(id) }
}

// iconButton is a quiet icon button of the bar; click runs when it is
// pressed. icon, name, disabled, reason and pressed are values or functions
// (signals, memos) giving them. disabled is for what can't be pressed now
// (nothing playing, the end of the queue); reason is for a control that
// doesn't apply to what plays (a live station): it is unavailable to
// assistive technology but stays enabled (focus reaches it, and the tooltip
// and the description say why) while a press does nothing. A nil pressed is
// no toggle.
func (p *player) iconButton(key string, icon, name, disabled, reason, pressed any, click func()) ui.Element {
	off, why := getter[bool](disabled), getter[string](reason)
	reasonNow := func() string {
		if off() {
			return ""
		}
		return why()
	}
	opts := kit.ButtonOpts{
		Variant: kit.Ghost, Size: kit.SizeSM, Icon: icon, Pressed: pressed, Disabled: disabled, A11yLabel: name, Reason: reasonNow,
		Keys: p.keysOf(barShortcuts[key]),
	}
	btn := kit.Button("", opts).Key(key)
	switch key {
	case "queue-toggle":
		btn.Ref(&p.queue.toggle) // the queue's Escape returns the focus here
	case "lyrics":
		btn.Ref(&p.lyricsBtn) // Now Playing's close returns it here
	case "video":
		btn.Ref(&p.videoBtn) // so does the video view's
	}
	return btn.OnClick(func() {
		if reasonNow() == "" && !off() {
			click()
		}
	})
}

// liveLine is a live station's line under its name: a marker, and what the
// station says is on air.
func (p *player) liveLine(cur *services.QueueItem) {
	programme := p.onAirProgramme(cur.ID)
	ui.Row().Style(s.Height(16), s.MinWidth(0), s.Shrink(1), s.Gap(8), s.Align(s.Center)).Children(func() {
		kit.LiveMarker(p.playing).Style(s.NoShrink(true))
		ui.Dynamic(func() {
			if line := onAirLine(p.state().OnAir, programme()); line != "" {
				label(line, "meta").Style(s.TextColor(theme.C("ink-muted")))
			}
		})
	})
}

// onAirLine is what a live station says is on air: the stream's own words,
// else the schedule's programme; "" for neither.
func onAirLine(on *services.OnAir, ev *services.StationEvent) string {
	if on != nil {
		if on.Artist != "" {
			return on.Artist + " – " + on.Title
		}
		return on.Title
	}
	if ev != nil {
		return programmeLine(ev)
	}
	return ""
}

// seekHit is the height of the seek bar's hit area along the bar's top edge;
// the track and the thumb sit at its top.
const seekHit = 12

// seekStrip is the seek slider along the bar's whole top edge, out of the
// flow. Dragging shows where it will go and seeks once, when the pointer lets
// go (or a key moved it). A live station has none: its edge is a line.
//
// The right group (volumeControls) is built after it, for the Tab order, and
// its box runs the bar's height, over the edge: the slider is raised above it
// (ZIndex moves the pointer, not Tab or the reading order), or the pointer
// over the group would reach its box and the slider would take neither a
// press nor a hover there.
func (p *player) seekStrip() {
	ui.Show(p.live, func() {
		ui.Box().Key("edge").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(1), s.Background(theme.C("line"))).IgnoreInput(true)
	}, func() {
		look := seekLook{fill: "amber", motion: p.env.Motion}
		p.seekSlider(p.seek, "seek", look, p.can).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(seekHit), s.ZIndex(1))
	})
}

// seekTo seeks the song to at.
func (p *player) seekTo(at time.Duration) { p.tr.SeekTo(at, p.now()) }

// seekThumb is the seek thumb's diameter; the track is 3 DIP, 5 while the
// pointer or the keyboard is on the bar.
const seekThumb = 10

// seekPad is one seek slider's state: its drag (kit.SeekDrag), and the
// position assistive technology is told while the slider has the focus and
// nobody moves it (holding says there is one): the bar and the time keep
// moving, but a screen reader reads every change of a focused slider, four
// times a second as the position ticks. The bar and the Full-Screen Lyrics
// strip each hold one, so their drags cannot meet.
type seekPad struct {
	drag    *kit.SeekDrag
	focused *ui.Signal[bool]
	holding bool
	held    float64
}

// newSeek makes a seek bar's follower, where its view is made.
func (p *player) newSeek() *seekPad {
	return &seekPad{
		focused: ui.NewSignal(false),
		drag: kit.NewSeekDrag(kit.SeekOpts{
			Playing: p.playing,
			Length:  p.length,
			Live:    p.env.Play.Position,
			Commit:  p.seekTo,
			Motion:  p.env.Motion,
		}),
	}
}

// seekLook is how a seek slider is painted: the fill's colour token, whether
// the track sits in the middle of the hit area (the bar's hangs from its top
// edge), and motion says whether the page is covered (nil: never; see
// kit.Playhead).
type seekLook struct {
	fill     string
	centered bool
	motion   *kit.MotionPolicy
}

// told is the position assistive technology reads: the live one, or while the
// slider has the focus and nobody moves it the one it had as the focus came
// (to the second).
func (sp *seekPad) told(can bool) time.Duration {
	pos := sp.drag.Pos()
	if can && sp.focused.Get() && !sp.drag.Active() {
		if !sp.holding {
			sp.holding, sp.held = true, math.Floor(pos.Seconds())
		}
		return time.Duration(sp.held * float64(time.Second))
	}
	sp.holding = false
	return pos
}

// seekSlider builds a seek slider over drag, which seeks once through the
// drag's commit when the pointer lets go (or a key moved it). It is disabled
// unless can. The caller places the returned element.
func (p *player) seekSlider(sp *seekPad, key string, look seekLook, can func() bool) ui.Element {
	sl := sp.drag.Slider(kit.SliderOpts{
		A11yLabel: i18n.T("Seek"),
		Disabled:  func() bool { return !can() },
	})
	// The position as text (aria-valuetext): VoiceOver reads it as the value
	// (AXValueDescription) in place of the seconds; a description would come
	// after the number, as a hint.
	sl.Value(func() string {
		if !can() {
			return ""
		}
		return i18n.T("{at} of {total}", "at", i18n.FormatDuration(sp.told(true)), "total", i18n.FormatDuration(p.length()))
	})
	sl.Key(key).Style(s.Padding(0, seekThumb/2, 0, seekThumb/2), s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 {
			if can() {
				return 1
			}
			return 0.5
		}))
	// While the slider has the focus and nobody moves it, assistive technology
	// is told the position it had as the focus came, not the live one.
	ui.Watch(p.length, func(d time.Duration, _ time.Duration) {
		sl.Range(0, max(d.Seconds(), 1), func() float64 { return sp.told(can()).Seconds() })
	})
	p.drawSeek(sl, sp, look, can)
	return sl
}

// drawSeek paints the seek bar: the track edge to edge, the fill up to the
// thumb, which is always shown (the thumb, not the fill's colour, marks the
// value). While the song plays the fill and the thumb are painted at the
// clock's position in every frame (the playhead), and asks for frames only
// then.
func (p *player) drawSeek(sl ui.Element, sp *seekPad, look seekLook, can func() bool) {
	track, fill, ink := theme.C("ink-faint").Alpha(0.4), theme.C(look.fill), theme.C("ink")
	head := sp.drag.Playhead()
	hovered := false
	sl.OnHover(func(in bool) { hovered = in; sl.Repaint() })
	sl.OnFocus(func(on bool) { sp.focused.Set(on); sl.Repaint() })
	sl.Draw(func(pt *ui.Painter, r ui.Rect) {
		on := hovered || sl.Focused() || ui.Untrack(sp.drag.Active)
		built := float32(0)
		if dur := ui.Untrack(p.length).Seconds(); dur > 0 {
			built = float32(ui.Untrack(sp.drag.Pos).Seconds() / max(dur, 1))
		}
		built = min(max(built, 0), 1)
		h := float32(3)
		if on {
			h = 5
		}
		at := head.Frac(pt, built)
		x0, w := r.X+seekThumb/2, r.W-seekThumb
		cy := r.Y + seekThumb/2
		if look.centered {
			cy = r.Y + r.H/2
		}
		pt.Fill(ui.Rect{X: r.X, Y: cy - h/2, W: r.W, H: h}, track, 0)
		// The fill runs from the bar's edge to the thumb's centre: at its
		// longest, to the other end's thumb.
		longest := ui.Rect{X: r.X, Y: cy - h/2, W: r.W - seekThumb/2, H: h}
		head.Fill(pt, longest, min((seekThumb/2+w*at)/longest.W, 1), false, fill, 0)
		head.Travel(pt, w*at, func(off float32) {
			pt.Fill(ui.Rect{X: x0 - seekThumb/2 + off, Y: cy - seekThumb/2, W: seekThumb, H: seekThumb}, ink, seekThumb/2)
		})
	})
	ui.Effect(func() {
		sp.drag.Pos()
		sp.drag.Active()
		can()
		p.length()
		sl.Repaint()
	})
}

// volumeWidth is the volume slider's width, v0.2.0's `w-24` in the bar.
const volumeWidth = 96

// barPadX is the bar's padding at its sides.
const barPadX = 16

// volumeControls is the right column: the sleep timer, lyrics, the queue,
// then mute and the volume slider, where Sona sets the playback volume.
func (p *player) volumeControls() {
	// The column never shrinks below its controls (v0.2.0's grid track was
	// minmax(max-content, 1fr)): the transport gives way first. The group's
	// own width is the room kept for it. The group itself is out of the flow,
	// at the bar's right edge, so that it is built, and tabbed to, after
	// Seek, which is out of the flow too.
	group := ui.Row().Key("controls").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(barPadX), s.Align(s.Center), s.Gap(4))
	ui.Box().Key("controls-room").Style(s.Grow(1), s.Basis(0), s.MinWidth(func() float32 { return group.Size().Get().Width }))
	group.Children(func() {
		p.env.PlayerControls.BuildRange(0, module.ControlsAfterQueue) // the other features' controls: private listening…
		p.sleepButton()
		ui.Show(p.videoPlaying, func() {
			p.iconButton("video", "clapperboard", i18n.T("Show video"), p.idle, "", func() bool { return p.env.Video.IsOpen() }, func() { p.env.Video.ToggleFrom(p.videoBtn) })
		}, func() {
			p.iconButton("lyrics", "mic-vocal", i18n.T("Lyrics"), p.idle, "", func() bool {
				return p.ui.overlay.Get() == overlayNowPlaying && shownPane(p.ui.pane.Get(), p.cur()) == paneLyrics
			}, func() { p.opened(p.lyricsBtn, p.toggleLyrics) })
		})
		p.iconButton("queue-toggle", "list-music", i18n.T("Queue"), false, "", p.queueShown, p.toggleQueueView)
		p.env.PlayerControls.BuildRange(module.ControlsAfterQueue, 1<<30) // …and after the queue: Mini player, Equaliser
		if !p.volume() {
			return
		}
		// The mute button and the slider are one control to the wheel and a
		// trackpad's swipe: over either, or the gap between, they change the
		// volume the way dragging the slider does.
		vol := ui.Row().Key("volume-control").Style(s.Gap(4), s.Align(s.Center))
		p.volWheel.Attach(vol, p.tr)
		vol.Children(func() {
			p.iconButton("mute", func() string { i, _ := kit.VolumeIcon(p.state().Volume); return i },
				func() string { _, n := kit.VolumeIcon(p.state().Volume); return n }, false, "", nil, p.tr.ToggleMute)
			v := ui.NewSignal(ui.Untrack(func() float64 { return p.state().Volume * 100 }))
			ui.Watch(func() float64 { return p.state().Volume * 100 }, func(now, _ float64) { v.Set(now) })
			// v0.2.0's w-24 shrink-0. No description: its range is 0 to 100, so a
			// screen reader already says the value and the percentage ("80, 80
			// percent"); "80%" again would be a third time.
			kit.Slider(v, 0, 100, kit.SliderOpts{A11yLabel: i18n.T("Volume"), Range: theme.C("ink-muted"), Width: volumeWidth}).Key("volume").
				OnChange(func() { p.tr.SetVolume(v.Peek() / 100) })
		})
	})
}

// tag is a small bordered label (shared/components/Badges.tsx's Tag).
func tag(text, tip string) {
	ui.Row().Style(s.Height(20), s.Padding(0, 6, 0, 6), s.NoShrink(true), s.Align(s.Center), s.Radius(4), s.BorderWidth(1), s.BorderColor(theme.C("control-line"))).Tooltip(tip).Children(func() {
		ui.Text(text).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
	})
}

// label is a single line of text in one of the theme's type styles; text is
// a string, or a function, signal or memo giving one.
func label[V ui.StringValue](text V, style string) ui.Element {
	return theme.Text(text, style).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
}

// figuresLabel is label in tabular figures, of a text that changes.
func figuresLabel(text func() string, style string) ui.Element {
	return theme.FiguresOf(text, style).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
}

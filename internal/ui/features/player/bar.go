package player

import (
	"math"
	"net/url"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// bar is NowPlayingBar, the transport deck: the seek bar runs along the whole
// top edge, the song stands at the left, the transport (the times flanking
// it) in the middle, the sleep timer, lyrics, queue and volume at the right,
// 72 high over a wash of the cover.
//
//	━━━━━━━━━━━━━━━━o───────────────────────────────────────────────────────
//	[cover] Title ☆            0:42  shuffle prev (PLAY) next repeat  3:58       [moon][mic][queue][mute] ──o──
//	        Artist · Album
func (p *player) bar(c *ui.Context) {
	p.toasts(c)
	s := p.env.Play.State()
	p.announce.Announce(c, s)
	p.announce.AnnounceFailure(c, s)
	if p.repeatSaid {
		p.repeatSaid = false
		c.Announce(i18n.T("Repeat one"))
	}
	p.returnFocus(c)
	tk := theme.Current()
	backdrop := ""
	if s.Current != nil {
		backdrop = s.Current.Backdrop
	}
	ui.Column(c).Height(tk.Metric["player-bar"]).FillWidth().Background(theme.C("surface")).Label(i18n.T("Player")).Role(ui.RoleRegion).Children(func() {
		kit.Backdrop(c, p.env.Art, kit.BackdropOpts{Src: backdrop}, func() {
			ui.Row(c).Fill().Padding(0, barPadX).Gap(24).AlignItems(ui.Center).Children(func() {
				p.song(c, s)
				p.transport(c, s)
				// Built after the transport, so that Tab goes on from Repeat to
				// Seek; it is out of the flow, over the bar's top edge.
				p.seekStrip(c, s)
				p.volumeControls(c, s)
			})
		}).Grow(1).Basis(0).MinHeight(0).FillWidth()
	})
}

// song is the left column: the cover, the title and the line under it.
func (p *player) song(c *ui.Context, s services.PlaybackState) {
	cur := s.Current
	// The song keeps room for its title at the window's minimum width: the
	// transport shrinks towards its 280 first (v0.2.0's grid let it fall to
	// nothing once the right group grew).
	row := ui.Row(c.Key("song")).Grow(1).Basis(0).MinWidth(160).Gap(12).AlignItems(ui.Center)
	row.Children(func() {
		p.cover(c, s)
		ui.Column(c).Shrink(1).MinWidth(0).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				if cur == nil {
					label(c, i18n.T("Not playing"), "label").TextColor(theme.C("ink-muted"))
					return
				}
				p.link(c, "title", cur.Name, p.titlePath(cur), "label", theme.C("ink"))
				if s.Preview {
					// Apple's 30-second clip instead of the song (SONA_PREVIEW=1).
					tag(c, i18n.TC("a song playing as its 30-second preview", "Preview"), i18n.T("Apple Music's 30-second preview, not the full song"))
				}
				if s.Spatial {
					// Apple's binaural rendition, not the stereo stream. It gives way
					// before the title does: the wrapper shrinks far faster and clips.
					ui.Row(c.Key("spatial")).Shrink(100).MinWidth(0).Clip().Children(func() {
						kit.SpatialMark(c)
					})
				}
			})
			p.subline(c, s)
		})
		p.ratingButtons(c, cur, true)
	})
	p.playingMenu(c, row, cur, &p.menus.bar)
}

// cover is the cover in a button that opens or closes Now Playing; what a
// local broadcaster says is on air wins over the station's art.
func (p *player) cover(c *ui.Context, s services.PlaybackState) {
	cur := s.Current
	src := ""
	if cur != nil {
		src = cur.Art.Small
		if s.OnAir != nil && s.OnAir.Art.Small != "" {
			src = s.OnAir.Art.Small
		}
	}
	open := p.ui.overlay != overlayNone
	name := i18n.T("Open now playing")
	switch {
	case cur == nil:
		name = i18n.T("Nothing playing")
	case p.videoPlaying():
		name = i18n.T("Show video")
	case open:
		name = i18n.T("Close now playing")
	}
	b := ui.ButtonBase(c.Key("cover")).Label(name).Shrink(0).Radius(theme.Current().Radius["sm"]).Padding(0).Bind(&p.coverBtn)
	b.Background(ui.Transparent)
	if cur == nil {
		b.Disabled(true)
	}
	b.Children(func() { kit.Artwork(c, p.env.Art, src, 48, kit.ArtOpts{}).Shrink(0) })
	// The button takes the pointer from the row: it opens the menu itself.
	p.playingRow(b, cur, &p.menus.bar)
	if b.Clicked() && cur != nil {
		if p.videoPlaying() && p.env.Video != nil {
			p.env.Video.OpenFrom(&p.coverBtn)
		} else if open {
			p.ui.closeOverlay()
		} else {
			p.opened(&p.coverBtn, func() { p.ui.openNowPlaying("") })
		}
	}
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
func (p *player) link(c *ui.Context, key, text, path, style string, color ui.Color) {
	if path == "" || !p.env.Routed(path) {
		label(c, text, style).TextColor(color)
		return
	}
	t := theme.Current().Type[style]
	l := ui.Link(c.Key(key), text, "").FontSize(t.Size).FixedLineHeight(t.LineHeight).FontWeight(int(t.Weight)).
		LetterSpacing(t.Tracking).SingleLine().MinWidth(0).Shrink(1).TextColor(color).Cursor(ui.CursorPointer)
	if l.Hovered() {
		l.Underline()
	}
	if l.Clicked() {
		p.env.Nav.Push(path)
	}
	// The link takes the pointer from the song around it: it opens the menu itself.
	p.playingRow(l, p.env.Play.State().Current, &p.menus.bar)
}

// separator is " · " between the artist and the album: as wide as its text
// and never shrunk, so the artist and the album give way to each other and
// it stays whole between them (a single-line text asked to shrink by even a
// pixel would clip its dot).
func (p *player) separator(c *ui.Context, style string) {
	t := theme.Current().Type[style]
	// Measured between two letters: a text's measure drops its edge spaces.
	span := func(text string) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: text, Font: theme.FontFamily, Size: t.Size, Weight: int(t.Weight)})
		return w
	}
	w := float32(math.Ceil(float64(span("x · x")-2*span("x")))) + 1
	// Decorative: the artist and the album are two links, and a screen reader
	// would stop on the dot between them (VoiceOver: a text stop of its own).
	theme.Text(c, " · ", style).TextColor(theme.C("ink-muted")).SingleLine().Width(w).MinWidth(w).Shrink(0).TextAlign(ui.Center).Role(ui.RoleNone)
}

// artist is the song's artist in the type style given: a link to their page,
// or a button that opens a menu of them when the song has several, plain text
// where that page is not ported.
func (p *player) artist(c *ui.Context, cur *services.QueueItem, style string, color ui.Color) {
	kit.ArtistLinks(c, p.env.SongArtists.OfPlaying(cur), cur.Artist, color, kit.ArtistLinksOpts{
		Open:  p.env.ArtistOpener(),
		Style: func(e ui.Element) { theme.StyleText(e, style).SingleLine().MinWidth(0).Shrink(1) },
		// The link takes the pointer from the song around it: it opens the menu itself.
		Wire: func(e ui.Element) { p.playingRow(e, cur, &p.menus.bar) },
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

// subline is the line under the title: what needs the user, what failed,
// or the artist and album.
func (p *player) subline(c *ui.Context, s services.PlaybackState) {
	cur := s.Current
	switch {
	case cur == nil:
		label(c, i18n.T("Choose a song, album or playlist to start"), "sub").TextColor(theme.C("ink-faint"))
	case s.AuthRequired:
		msg := i18n.T("Sign in again to keep playing")
		if p.env.Surfaces == nil {
			label(c, msg, "sub").TextColor(theme.C("ink"))
			break
		}
		// A button that opens the account dialog: it looks as the plain line
		// does (ink, underlined, the line's own height), is a Tab stop and is
		// on the accessibility tree under the line's words.
		b := ui.ButtonBase(c.Key("sign-in")).Padding(0).MinWidth(0).Shrink(1).Background(ui.Transparent).
			Radius(theme.Current().Radius["sm"]).Cursor(ui.CursorPointer)
		b.Children(func() { label(c, msg, "sub").TextColor(theme.C("ink")).Underline() })
		if b.Clicked() {
			p.env.Surfaces.OpenAccount()
		}
	case s.NoCDM:
		p.env.PlayerNotice.Build(c) // features/cdm's notice
	case s.State == "error" && s.Error != "":
		// The line says what happened, the tooltip why (Go's error code, worded).
		// It is a status, said once as it appears (TrackAnnouncer.AnnounceFailure);
		// keyed by the item, so another item's failure is a new status and not
		// a change MyGo reads as well.
		msg := kit.FailureLine(cur)
		ui.Row(c.Key("failed:" + cur.ID)).Gap(6).AlignItems(ui.Center).MinWidth(0).Role(ui.RoleStatus).Label(msg).Tooltip(i18n.ErrorText(s.Error)).Children(func() {
			ui.Icon(c, theme.Icon("circle-alert")).FontSize(14).TextColor(theme.C("danger"))
			label(c, msg, "sub").TextColor(theme.C("ink"))
		})
	case cur.Live:
		// A live station has no seek bar: its marker and what is on air stand
		// under its name.
		p.live(c, s)
	case cur.Artist == "" && cur.Album == "":
		// A broadcaster names no provider: its name stands alone.
	case p.artistRouted(cur) || p.albumRouted(cur):
		// Artist, " · ", album: each a link when its page is ported, else
		// text, so a routed album links beside an artist that does not. Several
		// artists are one button that opens a menu of them.
		ui.Row(c).MinWidth(0).Shrink(1).AlignItems(ui.Center).Children(func() {
			if cur.Artist != "" {
				p.artist(c, cur, "sub", theme.C("ink-muted"))
			}
			if cur.Album == "" {
				return
			}
			if cur.Artist != "" {
				p.separator(c, "sub")
			}
			alp := ""
			if p.albumRouted(cur) {
				alp = "/album/" + url.PathEscape(cur.AlbumID)
			}
			p.link(c, "album", cur.Album, alp, "sub", theme.C("ink-muted"))
		})
	default:
		line := cur.Artist
		if cur.Album != "" {
			line += " · " + cur.Album
		}
		label(c, line, "sub").TextColor(theme.C("ink-muted"))
	}
}

// transport is the middle: the elapsed time, the buttons with the play disc
// at the centre, the length. The seek bar is the bar's top edge (seekStrip);
// a live station has no times.
func (p *player) transport(c *ui.Context, s services.PlaybackState) {
	idle := s.Current == nil
	live := s.Current != nil && s.Current.Live
	pos, dur := p.position(s, idle)
	ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
		if !live {
			elapsed := "–:––"
			if !idle {
				elapsed = i18n.FormatDuration(pos)
			}
			figuresLabel(c, elapsed, "meta").Width(40).Shrink(0).TextAlign(ui.End).TextColor(theme.C("ink-muted"))
		}
		shuffle := unavailable(s, ctlShuffle)
		on := s.Shuffle && shuffle == ""
		name := i18n.T("Shuffle off")
		if on {
			name = i18n.T("Shuffle on")
		}
		if p.iconButton(c, "shuffle", "shuffle", name, idle, shuffle, &on) {
			p.toggleShuffle()
		}
		p.prevButton(c, s)
		p.playButton(c, s)
		p.nextButton(c, s)
		repeat := unavailable(s, ctlRepeat)
		on = s.Repeat != "off" && repeat == ""
		rname, ricon := i18n.T("Repeat off"), "repeat"
		switch {
		case repeat != "" || s.Repeat == "off":
		case s.Repeat == "all":
			rname = i18n.T("Repeat all")
		default:
			rname, ricon = i18n.T("Repeat one"), "repeat-1"
		}
		if p.iconButton(c, "repeat", ricon, rname, idle, repeat, &on) {
			p.cycleRepeat()
		}
		if !live {
			total := "–:––"
			if !idle {
				total = i18n.FormatDuration(dur)
			}
			figuresLabel(c, total, "meta").Width(40).Shrink(0).TextColor(theme.C("ink-faint"))
		}
	})
	if !live {
		p.seek.Tick(c, s.State == store.StatePlaying, pos, dur)
	}
}

// prevButton, playButton and nextButton are the transport's three controls,
// built as the bar sets them and as Full-Screen Lyrics' strip does: the same
// commands (kit.Transport), the same guards (a live station has no previous
// or next), the same keys in their tooltips.
func (p *player) prevButton(c *ui.Context, s services.PlaybackState) {
	idle := s.Current == nil
	if p.iconButton(c, "prev", "skip-back", i18n.T("Previous"), idle || (!s.Controls.Previous && unavailable(s, ctlPrevious) == ""), unavailable(s, ctlPrevious), nil) {
		p.tr.Prev()
	}
}

// playButton is the amber play disc: play, pause, or the spinner while the
// song loads.
func (p *player) playButton(c *ui.Context, s services.PlaybackState) {
	idle := s.Current == nil
	loading := s.State == store.StateLoading
	icon, name := kit.PlayPauseIcon(s.State)
	play := kit.Button(c.Key("play"), "", kit.ButtonOpts{
		Variant: kit.Play, Size: kit.SizeLG, Icon: icon, Filled: !loading, Spin: loading, Disabled: idle, A11yLabel: name, Keys: p.env.KeysOf("player.toggle"),
	})
	play.Size(playDisc, playDisc).Shrink(0)
	if play.Clicked() {
		p.tr.Toggle()
	}
	if loading {
		// The spinner is only seen: this is what a screen reader finds of
		// it, beside the button (no size, so the row does not move).
		ui.Box(c.Key("loading")).Absolute().Size(0, 0).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	}
}

func (p *player) nextButton(c *ui.Context, s services.PlaybackState) {
	idle := s.Current == nil
	if p.iconButton(c, "next", "skip-forward", i18n.T("Next"), idle || (!s.Controls.Next && unavailable(s, ctlNext) == ""), unavailable(s, ctlNext), nil) {
		p.tr.Next()
	}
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

// iconButton is a quiet icon button of the bar. disabled is for what can't
// be pressed now (nothing playing, the end of the queue); reason is for a
// control that doesn't apply to what plays (a live station): it is
// unavailable to assistive technology but stays enabled (focus reaches it,
// and the tooltip and the description say why) while a press does nothing.
// It reports a click.
func (p *player) iconButton(c *ui.Context, key, icon, name string, disabled bool, reason string, pressed *bool) bool {
	if disabled {
		reason = ""
	}
	btn := kit.Button(c.Key(key), "", kit.ButtonOpts{
		Variant: kit.Ghost, Size: kit.SizeSM, Icon: icon, Pressed: pressed, Disabled: disabled, A11yLabel: name, Reason: reason,
		Keys: p.env.KeysOf(barShortcuts[key]),
	})
	switch key {
	case "queue-toggle":
		btn.Bind(&p.queue.toggle) // the queue's Escape returns the focus here
	case "lyrics":
		btn.Bind(&p.lyricsBtn) // Now Playing's close returns it here
	case "video":
		btn.Bind(&p.videoBtn) // so does the video view's
	}
	return btn.Clicked() && reason == ""
}

// live is a live station's line under its name: a marker, and what the
// station says is on air.
func (p *player) live(c *ui.Context, s services.PlaybackState) {
	ui.Row(c).Height(16).MinWidth(0).Shrink(1).Gap(8).AlignItems(ui.Center).Children(func() {
		kit.LiveMarker(c, s.State == store.StatePlaying).Shrink(0)
		if on := s.OnAir; on != nil {
			line := on.Title
			if on.Artist != "" {
				line = on.Artist + " – " + on.Title
			}
			label(c, line, "meta").TextColor(theme.C("ink-muted"))
		} else if ev := p.onAirProgramme(c, s.Current.ID); ev != nil {
			// What the station's schedule says is on air, while it names no song.
			label(c, programmeLine(ev), "meta").TextColor(theme.C("ink-muted"))
		}
	})
}

// position is where the song is and how long it is: while the seek bar is
// dragged, where the drag would land; 0 with nothing playing.
func (p *player) position(s services.PlaybackState, idle bool) (pos, dur time.Duration) {
	dur = time.Duration(s.DurationMs) * time.Millisecond
	pos = p.seek.Pos(p.env.Play.Position())
	if idle {
		pos = 0
	}
	return pos, dur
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
func (p *player) seekStrip(c *ui.Context, s services.PlaybackState) {
	if s.Current != nil && s.Current.Live {
		p.seek.holding = false
		ui.Box(c.Key("edge")).Absolute().Left(0).Right(0).Top(0).Height(1).Background(theme.C("line")).IgnoreInput(true)
		return
	}
	idle := s.Current == nil
	pos, dur := p.position(s, idle)
	can := !idle && dur > 0 && s.Controls.Seek
	look := seekLook{fill: "amber", playing: s.State == store.StatePlaying, live: p.env.Play.Position, motion: p.env.Motion}
	p.seek.slider(c, "seek", pos, dur, can, look, p.seekTo).Absolute().Left(0).Right(0).Top(0).Height(seekHit).ZIndex(1)
}

// seekTo seeks the song to at.
func (p *player) seekTo(at time.Duration) { p.tr.SeekTo(at, p.now()) }

// seekThumb is the seek thumb's diameter; the track is 3 DIP, 5 while the
// pointer or the keyboard is on the bar.
const seekThumb = 10

// seekPad is one seek slider's state: its drag, and the position assistive
// technology is told while the slider has the focus and nobody moves it
// (holding says there is one): the bar and the time keep moving, but a screen
// reader reads every change of a focused slider, four times a second as the
// position ticks. The bar and the Full-Screen Lyrics strip each hold one, so
// their drags cannot meet.
type seekPad struct {
	kit.SeekDrag
	holding bool
	held    float64
}

// seekLook is how a seek slider is painted and moved: the fill's colour
// token, whether the track sits in the middle of the hit area (the bar's hangs
// from its top edge), and what moves the fill while the song plays: live is
// the playback position now, read in every frame the fill is painted, and
// motion says whether the page is covered (nil: never; see kit.Playhead).
type seekLook struct {
	fill     string
	centered bool
	playing  bool
	live     func() time.Duration
	motion   *kit.MotionPolicy
}

// slider builds a seek slider for a song pos in of dur, which seeks once
// through to when the pointer lets go (or a key moved it). It is disabled
// unless can. The caller places the returned element.
func (s *seekPad) slider(c *ui.Context, key string, pos, dur time.Duration, can bool, look seekLook, to func(time.Duration)) ui.Element {
	v := pos.Seconds()
	hi := max(dur.Seconds(), 1)
	sl := ui.SliderBase(c.Key(key), &v, 0, hi).PaddingX(seekThumb / 2).Cursor(ui.CursorPointer).Label(i18n.T("Seek"))
	if !can {
		sl.Disabled(true).Opacity(0.5)
	}
	told := pos // what assistive technology reads of the position
	if can && sl.Focused() && !s.Active() {
		if !s.holding {
			s.holding, s.held = true, math.Floor(pos.Seconds())
		}
		told = time.Duration(s.held * float64(time.Second))
		sl.Range(0, hi, s.held)
	} else {
		s.holding = false
	}
	if can {
		// The position as text (aria-valuetext): VoiceOver reads it as the
		// value (AXValueDescription) in place of the seconds; a description
		// would come after the number, as a hint.
		sl.Value(i18n.T("{at} of {total}", "at", i18n.FormatDuration(told), "total", i18n.FormatDuration(dur)))
	}
	if at, ok := s.Update(sl, v); ok {
		to(at)
	}
	drawSeek(sl, v, 0, hi, sl.Hovered() || sl.Focused() || s.Active(), look, s.Playhead(look.playing, dur, look.live, look.motion))
	return sl
}

// drawSeek paints the seek bar: the track edge to edge, the fill up to the
// thumb, which is always shown (the thumb, not the fill's colour, marks the
// value). The value v is where the bar was built; while head follows the
// clock the fill and the thumb are painted at its position in every frame.
func drawSeek(sl ui.Element, v, lo, hi float64, on bool, look seekLook, head kit.Playhead) {
	built := float32(0)
	if hi > lo {
		built = float32((v - lo) / (hi - lo))
	}
	built = min(max(built, 0), 1)
	track, fill, ink := theme.C("ink-faint").Alpha(0.4), theme.C(look.fill), theme.C("ink")
	h := float32(3)
	if on {
		h = 5
	}
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		at := head.Frac(p, built)
		x0, w := r.X+seekThumb/2, r.W-seekThumb
		cy := r.Y + seekThumb/2
		if look.centered {
			cy = r.Y + r.H/2
		}
		p.Fill(ui.Rect{X: r.X, Y: cy - h/2, W: r.W, H: h}, track, 0)
		// The fill runs from the bar's edge to the thumb's centre: at its
		// longest, to the other end's thumb.
		longest := ui.Rect{X: r.X, Y: cy - h/2, W: r.W - seekThumb/2, H: h}
		head.Fill(p, longest, min((seekThumb/2+w*at)/longest.W, 1), false, fill, 0)
		head.Travel(p, w*at, func(off float32) {
			p.Fill(ui.Rect{X: x0 - seekThumb/2 + off, Y: cy - seekThumb/2, W: seekThumb, H: seekThumb}, ink, seekThumb/2)
		})
	})
}

// volumeWidth is the volume slider's width, v0.2.0's `w-24` in the bar.
const volumeWidth = 96

// barPadX is the bar's padding at its sides.
const barPadX = 16

// volumeControls is the right column: the sleep timer, lyrics, the queue,
// then mute and the volume slider, where Sona sets the playback volume.
func (p *player) volumeControls(c *ui.Context, s services.PlaybackState) {
	idle := s.Current == nil
	// The column never shrinks below its controls (v0.2.0's grid track was
	// minmax(max-content, 1fr)): the transport gives way first. The group's
	// own width, read from the last frame, is the room kept for it. The
	// group itself is out of the flow, at the bar's right edge, so that it
	// is built, and tabbed to, after Seek, which is out of the flow too.
	ui.Box(c.Key("controls-room")).Grow(1).Basis(0).MinWidth(p.rightW)
	group := ui.Row(c.Key("controls")).Absolute().Top(0).Bottom(0).Right(barPadX).AlignItems(ui.Center).Gap(4)
	group.Children(func() {
		p.env.PlayerControls.BuildRange(c, 0, module.ControlsAfterQueue) // the other features' controls: private listening…
		p.sleepButton(c)
		if p.videoPlaying() {
			on := p.env.Video.IsOpen()
			if p.iconButton(c, "video", "clapperboard", i18n.T("Show video"), idle, "", &on) {
				p.env.Video.ToggleFrom(&p.videoBtn)
			}
		}
		if !p.videoPlaying() {
			on := p.ui.overlay == overlayNowPlaying && shownPane(p.ui.pane, s.Current) == paneLyrics
			if p.iconButton(c, "lyrics", "mic-vocal", i18n.T("Lyrics"), idle, "", &on) {
				p.opened(&p.lyricsBtn, p.toggleLyrics)
			}
		}
		queue := p.queueShown()
		if p.iconButton(c, "queue-toggle", "list-music", i18n.T("Queue"), false, "", &queue) {
			p.toggleQueueView()
		}
		p.env.PlayerControls.BuildRange(c, module.ControlsAfterQueue, 1<<30) // …and after the queue: Mini player, Equaliser
		if !p.volume() {
			return
		}
		// The mute button and the slider are one control to the wheel and a
		// trackpad's swipe: over either, or the gap between, they change the
		// volume the way dragging the slider does.
		vol := ui.Row(c.Key("volume-control")).Gap(4).AlignItems(ui.Center)
		p.volWheel.Attach(c, vol, p.tr)
		vol.Children(func() {
			icon, name := kit.VolumeIcon(s.Volume)
			if p.iconButton(c, "mute", icon, name, false, "", nil) {
				p.tr.ToggleMute()
			}
			v := s.Volume * 100
			// v0.2.0's w-24 shrink-0.
			sl := kit.Slider(c.Key("volume"), &v, 0, 100, kit.SliderOpts{A11yLabel: i18n.T("Volume"), Range: theme.C("ink-muted"), Width: volumeWidth})
			// No description: its range is 0 to 100, so a screen reader already
			// says the value and the percentage ("80, 80 percent"); "80%" again
			// would be a third time.
			if sl.Changed() {
				p.tr.SetVolume(v / 100)
			}
		})
	})
	if w := group.Bounds().W; w != p.rightW {
		p.rightW = w
		c.Invalidate()
	}
}

// tag is a small bordered label (shared/components/Badges.tsx's Tag).
func tag(c *ui.Context, s, tip string) {
	ui.Row(c).Height(20).PaddingX(6).Shrink(0).AlignItems(ui.Center).Radius(4).Border(1, theme.C("control-line")).Tooltip(tip).Children(func() {
		ui.Text(c, s).FontSize(11).FontWeight(500).TextColor(theme.C("ink-muted")).SingleLine()
	})
}

// label is a single line of text in one of the theme's type styles.
func label(c *ui.Context, s, style string) ui.Element {
	return theme.Text(c, s, style).SingleLine().MinWidth(0).Shrink(1)
}

// figuresLabel is label in tabular figures.
func figuresLabel(c *ui.Context, s, style string) ui.Element {
	return theme.Figures(c, s, style).SingleLine().MinWidth(0).Shrink(1)
}

package player

import (
	"reflect"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The cover classes of the sleeve beside the pane: Go serves each at its exact
// box. maxCover is the largest, which the motion rendition is asked at so it
// is never narrower than the cover. The thresholds are the view's own box.
const (
	maxCover      = 560
	maxBodyWidth  = 1760 // the sleeve at its largest and an insert of about 1100
	stackedBelow  = 880
	stackedCover  = 168
	coverRoomWide = 1800 // width from which the cover may be 560
	coverRoomTall = 1050 // and the height
)

// nowPlayingLayoutFor is how the view is laid out in a box of w × h DIPs
// (NowPlayingView.tsx's useNowPlayingLayout): the cover beside the pane, or,
// in a column under 880 wide, the song as a header over the pane. The cover
// comes from a fixed set (560, 480, 400, 320, 240; 168 stacked), the smaller
// of the one the width allows and the one the height allows, so Go serves the
// art at its exact size and a big window's sleeve fills its column.
func nowPlayingLayoutFor(w, h float32) nowPlayingLayout {
	if w < stackedBelow {
		return nowPlayingLayout{stacked: true, cover: stackedCover}
	}
	byWidth := float32(320)
	switch {
	case w >= coverRoomWide:
		byWidth = maxCover
	case w >= 1500:
		byWidth = 480
	case w >= 1000:
		byWidth = 400
	}
	byHeight := float32(240)
	switch {
	case h >= coverRoomTall:
		byHeight = maxCover
	case h >= 900:
		byHeight = 480
	case h >= 720:
		byHeight = 400
	case h >= 640:
		byHeight = 320
	}
	return nowPlayingLayout{cover: min(byWidth, byHeight)}
}

// panes are the panes the view offers: a station, a music video or a song
// outside the catalogue has only Up next.
func panesFor(cur *services.QueueItem) []paneKind {
	if lyricsync.SongID(cur) != "" && !cur.Live {
		return []paneKind{paneLyrics, paneQueue}
	}
	return []paneKind{paneQueue}
}

func paneName(k paneKind) string {
	if k == paneLyrics {
		return i18n.T("Lyrics")
	}
	return i18n.T("Up next")
}

// openingLayout is the layout before the view has a box of its own: from
// the window less the sidebar, top bar and bar.
func (p *player) openingLayout() nowPlayingLayout {
	size := ui.Current().Size().Peek()
	tk := theme.Current().Metric
	return nowPlayingLayoutFor(size.Width-tk["sidebar"]-1, size.Height-tk["top-bar"]-tk["player-bar"]-2)
}

// nowPlaying is NowPlayingView: the record and its insert. The cover on a
// wash of its colour, the song's label copy under it, and beside it one pane
// at a time, switched by tabs: the lyric sheet, or Up next (the queue). Each
// pane's own controls sit in a strip at its foot; Close ends the tab row.
// Under 880 of column the song becomes a header over the pane. Escape or Close
// returns to the page. It is made as the view opens: the sheet and the focus
// start again.
func (p *player) nowPlaying() {
	p.np.sheet = nil // mounted again: scroll and focus start from the sung line
	p.np.focusFirst = true
	p.np.layout = ui.NewSignal(p.openingLayout())
	// Nothing to show once the queue is cleared.
	ui.Watch(p.curM.Get, func(cur, _ *services.QueueItem) {
		if cur == nil {
			p.ui.closeOverlay()
		}
	})
	wash := func() string {
		if cur := p.cur(); cur != nil {
			return cur.Backdrop
		}
		return ""
	}
	// The wash is the root itself, so what the view holds draws over it: an
	// Absolute sibling paints above the content, and its scrim covers the
	// whole view once the cover's backdrop has loaded.
	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0)).Key("now-playing")
	root.Children(func() {
		kit.Backdrop(p.env.Art, kit.BackdropOpts{Src: wash, Tone: kit.ToneGround, Beat: p.env.Motion}, nil).
			Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).IgnoreInput(true)
		ui.Row().Key("center").Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0), s.Justify(s.Center), s.Align(s.Stretch)).Children(func() {
			ui.DynamicOn(p.np.layout.Get, func(lay nowPlayingLayout) { p.nowPlayingBody(lay) })
		})
	})
	root.Role(ui.RoleRegion).Label(i18n.T("Now playing")).Ref(&p.np.root)
	p.ui.focusIn = func() bool { return p.np.root.Valid() && p.np.root.FocusWithin() }
	ui.OnCleanup(func() { p.ui.focusIn = nil })
	if !theme.ReducedMotion() {
		root.Style(s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}))
	}
	// The view's own box tells how it is laid out (not the window: the sidebar
	// takes 232 of it or none).
	sized := false
	ui.Watch(root.Size().Get, func(sz, _ ui.Size) {
		if sz.Width <= 0 || sz.Height <= 0 {
			return
		}
		lay := nowPlayingLayoutFor(sz.Width, sz.Height)
		if !sized && lay != p.np.layout.Peek() {
			// The first layout of the view's own box differs from the one guessed
			// from the window: the body is made again, and the focus starts again.
			p.np.focusFirst = true
		}
		sized = true
		p.np.layout.Set(lay)
	})
}

// shownNow is the pane shown (followed).
func (p *player) shownNow() paneKind { return shownPane(p.ui.pane.Get(), p.cur()) }

// nowPlayingBody is the body of the view for a layout: the sleeve and the
// insert side by side, or the song as a header over the insert.
func (p *player) nowPlayingBody(lay nowPlayingLayout) {
	var body ui.Element
	if lay.stacked {
		body = ui.Column().Key("body").Style(s.Padding(20, 24, 16))
	} else {
		body = ui.Row().Key("body")
	}
	body.Style(s.MaxWidth(maxBodyWidth), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Align(s.Stretch))
	body.Children(func() {
		if lay.stacked {
			ui.Row().Key("header").Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(20), s.Align(s.Start), s.Padding(0, 0, 20)).Children(func() {
				ui.DynamicOn(p.curM.Get, func(cur *services.QueueItem) {
					if cur != nil {
						p.nowPlayingArt(cur, lay.cover)
					}
				})
				ui.Column().Key("copy").Style(s.Grow(1), s.MinWidth(0), s.Padding(4, 0, 0)).Children(func() {
					ui.DynamicOn(p.curM.Get, func(cur *services.QueueItem) {
						if cur != nil {
							p.songCopy(cur, false)
						}
					})
				})
				p.closeButton()
			})
		} else {
			// The sleeve: the cover and its label copy as one block, held
			// at the top of the column on the insert's own top inset, so
			// the two halves start on one line at any height (a block
			// taller than the column is cut at the foot).
			ui.Column().Key("left").Style(s.Width(lay.cover+2*sleeveX), s.NoShrink(true), s.Overflow(s.Clip), s.Padding(paneTop, sleeveX, 0)).Children(func() {
				ui.DynamicOn(p.curM.Get, func(cur *services.QueueItem) {
					if cur != nil {
						p.nowPlayingArt(cur, lay.cover)
					}
				})
				ui.Column().Key("sleeve-copy").Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0)).Children(func() {
					ui.DynamicOn(p.curM.Get, func(cur *services.QueueItem) {
						if cur != nil {
							p.songCopy(cur, lay.cover >= 320)
						}
					})
				})
			})
			// The fold between the sleeve and the insert.
			ui.Box().Key("fold").Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(theme.C("line")))
		}
		pane := ui.Column().Key("pane").Style(s.Height(s.Fill), s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
		if !lay.stacked {
			pane.Style(s.Padding(paneTop, paneEdge, 8))
		}
		pane.Children(func() {
			// The insert's header: the tabs and Close over a rule that
			// starts where the words do.
			ui.Row().Key("tabs-row").Style(s.Width(s.Fill), s.Height(paneHeadH), s.NoShrink(true), s.Gap(24), s.PaddingStart(paneInset), s.Align(s.Center)).Children(func() {
				p.paneTabs()
				if !lay.stacked {
					ui.Box().Key("grow").Style(s.Grow(1))
					p.closeButton().Style(s.Margin(0, 4, 0, 0))
				}
			})
			paneRule()
			ui.Column().Key("panel").Style(s.Height(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0), s.Margin(12, 0, 0, 0)).Role(ui.RoleGroup).Label(func() string { return paneName(p.shownNow()) }).Children(func() {
				ui.DynamicOn(func() paneKey { return p.paneKeyNow() }, func(k paneKey) {
					if p.curM.Peek() == nil {
						return
					}
					if k.shown == paneLyrics {
						p.lyricsPane(k.song)
					} else {
						p.queuePane()
					}
				})
			})
		})
	})
}

// paneKey is what decides the insert's content: the pane shown, and for
// lyrics the song, so the pane is made again for the next song (scroll and
// focus start again). Up next is the same pane for every song: it stays, and
// the focus in it with it.
type paneKey struct {
	shown paneKind
	song  string
	two   bool
}

func (p *player) paneKeyNow() paneKey {
	cur := p.cur()
	k := paneKey{shown: shownPane(p.ui.pane.Get(), cur), two: len(panesFor(cur)) > 1}
	if k.shown == paneLyrics {
		k.song = lyricsync.SongID(cur)
	}
	return k
}

// closeButton is the view's Close.
func (p *player) closeButton() ui.Element {
	b := kit.Button("", kit.ButtonOpts{
		Variant: kit.Ghost, Size: kit.SizeSM, Icon: "x", A11yLabel: i18n.T("Close now playing (Escape)"),
	}).Key("close").Ref(&p.np.closeBtn).Style(s.NoShrink(true)).OnClick(func() { p.ui.closeOverlay() })
	if p.np.focusFirst && len(panesFor(p.curM.Peek())) < 2 {
		p.np.focusFirst = false
		b.AutoFocus()
	}
	return b
}

// sleeveX is the sleeve's room at each side of the cover, paneHeadH the
// insert's header (its tabs; the rule under it makes it 48) and paneFootH its
// foot, where a pane's own controls sit.
const (
	sleeveX   = 48
	paneHeadH = 47
	paneFootH = 52
	paneEdge  = 12 // the insert's room at its sides, beside the fold
	paneTop   = 24 // the room above the sleeve's cover and the insert's tabs alike
	paneInset = 12 // where its words start, from the pane's own edge
)

// paneRule is a 1px rule across the insert, from where its words start to
// where they end.
func paneRule() {
	ui.Box().Style(s.Height(1), s.NoShrink(true), s.Margin(0, paneInset), s.Background(theme.C("line")))
}

// paneTabs is the switch between the panes: tabs named in words, the shown
// one in ink over a 2 px ink rule. One Tab stop; the arrows move and show,
// Home and End go to the ends. With one pane it is only that pane's heading.
func (p *player) paneTabs() {
	ui.DynamicOn(func() bool { return len(panesFor(p.cur())) > 1 }, func(two bool) {
		if !two {
			ui.Text(func() string { return paneName(p.shownNow()) }).Key("heading").Style(s.FontSize(16), s.FixedLineHeight(40), s.FontWeight(600), s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(3)
			return
		}
		panes := []paneKind{paneLyrics, paneQueue}
		at := 0
		if p.shownNow() == paneQueue {
			at = 1
		}
		sel := ui.NewSignal(at)
		// The shown pane follows the tab chosen, and the tab a pane changed from
		// outside (the Queue button) moves the focus to its tab when one of the
		// tabs had it, so that the arrows go on from where the view now is.
		ui.Watch(p.shownNow, func(shown, _ paneKind) {
			at := slicesIndex(panes, shown)
			if sel.Peek() == at {
				return
			}
			had := p.np.tabs[0].Valid() && p.np.tabs[0].Focused() || p.np.tabs[1].Valid() && p.np.tabs[1].Focused()
			sel.Set(at)
			if had {
				p.np.tabs[at].Focus()
			}
		})
		ui.Watch(sel.Get, func(i, _ int) {
			if panes[i] != p.shownNow() {
				p.ui.setPane(panes[i])
			}
		})
		tabs := ui.TabsBase(sel)
		tabs.List.Key("pane-tabs").Style(s.Gap(24), s.Align(s.Center))
		tabs.List.Children(func() {
			for i, k := range panes {
				tab := tabs.Tab().Style(s.Height(paneHeadH), s.PaddingX(6), s.Margin(0, -6), s.Radius(theme.Current().Radius["sm"])).Label(paneName(k)).Ref(&p.np.tabs[i])
				if p.np.focusFirst && k == p.shownNow() && (!p.ui.fromRoom || lyricsync.SongID(p.curM.Peek()) == "") {
					p.np.focusFirst = false
					tab.AutoFocus()
				}
				col := func() s.Color { return theme.C("ink-muted") }
				ink := theme.C("ink")
				colour := func() s.Color {
					if sel.Get() == i {
						return ink
					}
					return col()
				}
				tab.Children(func() {
					ui.Text(paneName(k)).Key("t"+strconv.Itoa(i)).Style(s.FontSize(16), s.FixedLineHeight(22), s.FontWeight(600), s.TextColor(colour), s.Hover(s.TextColor(ink)))
					ui.Show(func() bool { return sel.Get() == i }, func() {
						ui.Box().Key("rule").Style(s.Position(s.Absolute), s.Left(6), s.Right(6), s.Bottom(0), s.Height(2), s.Radius(1), s.Background(ink))
					})
				})
			}
		})
	})
}

func slicesIndex(panes []paneKind, k paneKind) int {
	for i, p := range panes {
		if p == k {
			return i
		}
	}
	return 0
}

// nowPlayingArt is the playing song's cover, moving when its album has motion
// artwork; a music video's cover is a 16:9 frame of its art; a local
// broadcaster's the art of the song its stream names on air.
func (p *player) nowPlayingArt(cur *services.QueueItem, size float32) {
	if cur.Video {
		box := ui.Box().Key("art").Style(s.Width(size))
		box.Children(func() {
			kit.FluidArtwork(p.env.Art, cur.Art.Large, size, kit.ArtOpts{Aspect: 16.0 / 9})
		})
		p.playingRow(box, &p.menus.np)
		return
	}
	art := func() string {
		if st := p.state(); cur.Live && cur.Broadcast && st.OnAir != nil && st.OnAir.Art.Large != "" {
			return st.OnAir.Art.Large
		}
		return cur.Art.Large
	}
	label := ""
	if cur.Album != "" {
		label = i18n.T("{albumName} cover", "albumName", cur.Album)
	}
	type coverKey struct{ art, motion string }
	// One rendition for every size, at the largest, so a resize never reloads
	// the video and it is never narrower than the cover.
	box := ui.Box().Key("art").Style(s.Width(size))
	box.Children(func() {
		ui.DynamicOn(func() coverKey { return coverKey{art(), p.albumMotion(cur.AlbumID)} }, func(k coverKey) {
			cover := kit.MotionCover(p.env.Motion, p.env.Art, k.art, k.motion, size, kit.MotionOpts{
				VideoSize: maxCover, Overlay: true, A11yLabel: label,
			})
			p.playingRow(cover, &p.menus.np)
		})
	})
}

// idPath is the page of an item: "" when it has no ID.
func idPath(prefix, id string) string {
	if id == "" {
		return ""
	}
	return prefix + id
}

// outLink is a line of muted text that links out of the view when the page it
// names is ported (path "": it is plain): the view closes as it goes.
func (p *player) outLink(key, text, path string, size, lineH float32, weight int, top float32) {
	t := lineText(text, size, lineH, weight, theme.C("ink-muted")).Style(s.SingleLine(true), s.MinWidth(0), s.Margin(top, 0, 0, 0))
	if path == "" || !p.env.Routed(path) {
		return
	}
	t.Role(ui.RoleLink).Focusable().Style(s.Cursor(s.CursorPointer), s.Hover(s.Underline(true), s.TextColor(theme.C("ink"))))
	t.OnClick(func() {
		p.ui.closeOverlay()
		p.env.Nav.Push(path)
	})
	// The link takes the pointer from the song copy around it: it opens the menu itself.
	p.playingRow(t, &p.menus.np)
}

// outArtist is the playing song's artist under its title, as outLink is the
// album: a link out of the view, or a button that opens a menu of the artists
// when the song has several; the view closes as the chosen page opens.
func (p *player) outArtist(cur *services.QueueItem) {
	open := p.env.ArtistOpener()
	if open != nil {
		page := open
		open = func(id string) {
			p.ui.closeOverlay()
			page(id)
		}
	}
	ui.Row().Key("artist-row").Style(s.Margin(8, 0, 0, 0), s.MinWidth(0)).Children(func() {
		kit.ArtistLinks(func() []services.Artist { return p.env.SongArtists.OfPlaying(cur) }, cur.Artist, theme.C("ink-muted"), kit.ArtistLinksOpts{
			Open:  open,
			Hover: theme.C("ink"),
			Style: func(e ui.Element) {
				e.Style(s.FontSize(16), s.FixedLineHeight(22), s.FontWeight(500), s.SingleLine(true), s.MinWidth(0))
			},
			// The link takes the pointer from the song copy around it: it opens the menu itself.
			Wire: func(e ui.Element) { p.playingRow(e, &p.menus.np) },
		})
	})
}

// songCopy is the song's label copy under (or, narrow, beside) the cover: the
// title, the artist and the album as links out, the marks the bar also shows
// (Explicit, Preview), and the song's own actions: Favourite, Suggest Less and
// its credits. A local broadcaster is headed by the song its stream names on
// air; a music video offers its picture. It is made for cur.
func (p *player) songCopy(cur *services.QueueItem, large bool) {
	broadcast := cur.Live && cur.Broadcast
	onAir := func() *services.OnAir {
		if broadcast {
			return p.state().OnAir
		}
		return nil
	}
	heading := func() string {
		if on := onAir(); on != nil {
			return on.Title
		}
		return cur.Name
	}
	byline := func() string {
		if on := onAir(); on != nil {
			return on.Artist
		}
		return cur.Artist
	}
	copy := ui.Column().Key("song-copy").Style(s.Width(s.Fill), s.MinWidth(0))
	copy.Children(func() {
		style := "page"
		if large {
			style = "display"
		}
		theme.StyleText(ui.Text(heading).Key("title"), style).Style(s.TextColor(theme.C("ink")), s.MaxLines(3)).Role(ui.RoleHeading).Level(2)
		if cur.Live {
			if broadcast {
				ui.Show(func() bool { return byline() != "" }, func() {
					lineText(byline, 16, 22, 500, theme.C("ink-muted")).Style(s.Margin(8, 0, 0, 0), s.SingleLine(true))
				})
			}
			p.liveLines(cur, broadcast)
			if broadcast {
				ui.Dynamic(func() { p.broadcasterBlock(cur.Name, p.state().Broadcaster) })
			}
		} else {
			if cur.Artist != "" {
				p.outArtist(cur)
			}
			if cur.Album != "" {
				p.outLink("album", cur.Album, idPath("/album/", cur.AlbumID), 13, 18, 400, 2)
			}
			marks := func() bool { st := p.state(); return cur.Explicit || st.Preview || st.Spatial }
			ui.Show(marks, func() {
				ui.Row().Key("marks").Style(s.Margin(10, 0, 0, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
					if cur.Explicit {
						kit.ExplicitMark()
					}
					ui.Show(func() bool { return p.state().Preview }, func() { kit.PreviewMark() })
					ui.Show(func() bool { return p.state().Spatial }, func() { kit.SpatialMark() })
				})
			})
			// Why the song is not in Spatial Audio although the setting is on
			// (the engine says it only for a song Apple lists with a mix).
			miss := func() string {
				if st := p.state(); !st.Spatial {
					return kit.SpatialMissNote(st.SpatialMiss)
				}
				return ""
			}
			ui.Show(func() bool { return miss() != "" }, func() {
				lineText(miss, 12, 16, 450, theme.C("ink-muted")).Style(s.Margin(8, 0, 0, 0), s.MaxLines(2))
			})
		}
		if cur.Video {
			kit.Button(i18n.T("Show video"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "clapperboard"}).Key("show-video").
				Style(s.Margin(12, 0, 0, 0)).OnClick(func() { p.env.Video.Open() })
		}
		song := !cur.Live && !cur.Video && (cur.CatalogID != "" || cur.LibraryID != "")
		target, hasMenu := kit.PlayingTarget(cur)
		hasMenu = hasMenu && p.menusIn(&p.menus.np) != nil
		if song || hasMenu {
			ui.Row().Key("actions").Style(s.Margin(12, 0, 0, -8), s.Gap(4), s.Align(s.Center)).Children(func() {
				if song && p.np.rating != nil {
					p.np.rating(cur)
				}
				credits := "/song/" + cur.CatalogID
				if song && cur.CatalogID != "" && p.env.Routed(credits) {
					kit.Button(i18n.T("View credits"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "info", Muted: true}).Key("credits").OnClick(func() {
						p.ui.closeOverlay()
						p.env.Nav.Push(credits)
					})
				}
				if hasMenu {
					p.menus.np.Trigger(copy, target, kit.TriggerOpts{Header: true})
				}
			})
		}
		p.menus.np.PopupFor(func() bool { return p.cur() != nil })
	})
}

// liveLines is a live station's line: Live, and what is on air (the stream's
// own words, else the schedule), unless the heading already says it.
func (p *player) liveLines(cur *services.QueueItem, broadcast bool) {
	programme := p.onAirProgramme(cur.ID)
	dot := func() s.Color {
		if p.playingOrLoading() {
			return theme.C("play")
		}
		return theme.C("ink-faint")
	}
	ui.Row().Key("live").Style(s.Margin(8, 0, 0, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Box().Key("dot").Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dot)).Role(ui.RoleNone)
		lineText(i18n.T("Live"), 16, 22, 500, theme.C("ink"))
	})
	line := func() string {
		on := p.state().OnAir
		if broadcast && on != nil {
			return "" // the heading says it
		}
		return onAirLine(on, programme())
	}
	ui.Show(func() bool { return line() != "" }, func() {
		lineText(line, 13, 18, 400, theme.C("ink-muted")).Style(s.Margin(4, 0, 0, 0), s.MaxLines(2))
	})
}

// onAirProgramme is the programme on air on live station id (nil when the
// station has no schedule): the station's page query, shared with the radio
// pages, and a wake-up when the slot ends. The bar's live line and Now
// Playing both read it. Make it where it is read; call the result in a
// binding.
func (p *player) onAirProgramme(id string) func() *services.StationEvent {
	c := ui.Current()
	wake := ui.NewSignal(0)
	var cancel func()
	programme := ui.NewMemoFunc(func() *services.StationEvent {
		wake.Get()
		if id == "" {
			return nil
		}
		r := kit.UseStation(p.env.Queries, id, p.station)
		if !r.HasData {
			return nil
		}
		e, ok := kit.OnAirProgramme(r.Data.Schedule, p.now().UnixMilli())
		if !ok {
			return nil
		}
		return &e
	}, func(a, b *services.StationEvent) bool { return reflect.DeepEqual(a, b) })
	ui.WatchFunc(programme.Get, func(e, _ *services.StationEvent) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if e != nil {
			cancel = c.After(time.Duration(max(e.EndMs-p.now().UnixMilli(), 1000))*time.Millisecond, func() { wake.Set(wake.Peek() + 1) })
		}
	}, func(a, b *services.StationEvent) bool { return reflect.DeepEqual(a, b) })
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return programme.Get
}

// broadcasterBlock is what the view says about a local broadcaster under the
// song on air: the station's name with its genre and place, its description
// and a link to its website.
func (p *player) broadcasterBlock(name string, info *services.BroadcasterInfo) {
	parts := []string{name}
	if info != nil {
		for _, s := range []string{info.Genre, info.Location} {
			if s != "" {
				parts = append(parts, s)
			}
		}
	}
	muted := theme.C("ink-muted")
	ui.Column().Key("broadcaster").Style(s.Margin(16, 0, 0, 0), s.MinWidth(0)).Children(func() {
		ui.Row().Key("on-air-line").Style(s.MinWidth(0), s.Gap(0)).Children(func() {
			lineText(i18n.T("On air"), 13, 18, 500, theme.C("ink"))
			lineText(" · "+strings.Join(parts, " · "), 13, 18, 400, muted).Style(s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
		})
		if info == nil {
			return
		}
		if info.Description != "" {
			lineText(info.Description, 13, 18, 400, muted).Style(s.MaxLines(3), s.Margin(4, 0, 0, 0))
		}
		if info.Website != "" {
			kit.Button(i18n.T("Open website"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Key("website").Style(s.Margin(12, 0, 0, 0)).OnClick(func() {
				_ = p.env.OpenURL(info.Website)
			})
		}
	})
}

// programmeLine is a programme as the live line says it: "Title · until
// 14:00".
func programmeLine(e *services.StationEvent) string {
	return e.Title + " · " + i18n.T("until {until}", "until", i18n.FormatClock(time.UnixMilli(e.EndMs)))
}

// languageName is a language tag's name in the UI's language ("en-US" →
// "English"), the tag itself when it has none.
func languageName(tag string) string {
	t, err := language.Parse(tag)
	if err != nil {
		return tag
	}
	base, _ := t.Base()
	name := display.Languages(language.Make(i18n.Locale())).Name(language.Make(base.String()))
	if name == "" {
		return tag
	}
	return name
}

// queuePane is Up next: the queue panel's list with its foot strip (the queue
// summary, leaving closes the view, and the queue tools), when there is one.
func (p *player) queuePane() {
	if p.np.queueView != nil {
		p.np.queueView(func() { p.ui.closeOverlay() })
	}
}

// lyricsPane is the Lyrics pane: the sheet over a size container (so the first
// line starts at 14% of the sheet's height however tall the window), and the
// tools strip below it.
func (p *player) lyricsPane(songID string) {
	// The pane is made per song: scroll and focus start again.
	p.np.sheet = newLyricsSheet(songID)
	ui.Column().Key("lyrics-box:"+songID).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		p.lyricsBody(songID)
	})
	p.lyricsTools(songID)
}

// lyricsView is what the lyrics query says, as the panes show it.
type lyricsKind int

const (
	lyricsLoading lyricsKind = iota
	lyricsNone
	lyricsFailed
	lyricsReady
)

type lyricsView struct {
	kind lyricsKind
	r    store.Result[services.Lyrics]
}

func lyricsViewOf(r store.Result[services.Lyrics]) lyricsView {
	switch {
	case !r.HasData && r.Err == nil:
		return lyricsView{kind: lyricsLoading}
	case lyricsMissing(r):
		return lyricsView{kind: lyricsNone}
	case !r.HasData:
		return lyricsView{kind: lyricsFailed, r: r}
	}
	return lyricsView{kind: lyricsReady, r: r}
}

// sameLyricsView says two views show the same: the same kind, and for lyrics
// the same lines (the query hands out a copy of them each time).
func sameLyricsView(a, b lyricsView) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case lyricsReady:
		return lyricsync.SameLines(a.r.Data.Lines, b.r.Data.Lines)
	case lyricsFailed:
		return a.r.Fetching == b.r.Fetching && a.r.Err == b.r.Err
	}
	return true
}

// lyricsSig is what tells a new lyrics view: its kind, and a count of the
// lyrics shown (the query hands out a copy of the lines each time).
type lyricsSig struct {
	kind     lyricsKind
	gen      int
	fetching bool
}

// lyricsViewFor follows the lyrics view of a song: the memo wakes as what is
// shown changes, and result is the view it is of (read it where the memo
// wakes).
func (p *player) lyricsViewFor(songID string) (sig *ui.Memo[lyricsSig], result func() lyricsView) {
	var last lyricsView
	gen := 0
	sig = ui.NewMemo(func() lyricsSig {
		v := lyricsViewOf(p.lyricsFor(songID))
		if !sameLyricsView(last, v) || gen == 0 {
			gen++
		}
		last = v
		return lyricsSig{v.kind, gen, v.kind == lyricsFailed && v.r.Fetching}
	})
	return sig, func() lyricsView { return last }
}

// lyricsBody is the sheet, or what stands in for it while the lyrics load,
// failed or do not exist.
func (p *player) lyricsBody(songID string) {
	sig, result := p.lyricsViewFor(songID)
	ui.DynamicOn(sig.Get, func(lyricsSig) {
		v := result()
		switch v.kind {
		case lyricsLoading:
			ui.Column().Key("loading").Style(s.Width(s.Fill), s.Gap(20), s.Padding(60, 12, 0)).Role(ui.RoleStatus).Label(i18n.T("Loading lyrics")).Children(func() {
				for i, w := range []float32{72, 56, 64, 40, 60} {
					ui.Box().Key("bar" + strconv.Itoa(i)).Style(s.Width(s.Fill)).Children(func() {
						kit.Skeleton(0, 24).Style(s.Width(s.Percent(w)))
					})
				}
			})
		case lyricsNone:
			p.noLyrics()
		case lyricsFailed:
			kit.ErrorBlock(i18n.T("Couldn't load the lyrics"), v.r.Err, kit.ErrorBlockOpts{
				OnRetry: func() { p.retryLyrics(songID) }, Retrying: v.r.Fetching,
			}).Style(s.Margin(96, 0, 0, paneInset))
		default:
			l := v.r.Data
			p.lyricsScroller(p.np.sheet, &l, sheetIn{look: sheetLook(), clickable: true, wash: p.washAt})
		}
	})
}

// noLyrics is the empty card of a song none of the lyrics sources has.
func (p *player) noLyrics() {
	var action *kit.EmptyAction
	if p.env.Routed("/settings") {
		action = &kit.EmptyAction{Label: i18n.T("Lyrics sources"), Run: func() {
			p.ui.closeOverlay()
			p.env.Nav.Push("/settings?section=playback")
		}}
	}
	kit.EmptyState(i18n.T("No lyrics for this song"), i18n.T("None of the lyrics sources in Settings has lyrics for it."),
		kit.EmptyOpts{Action: action}).Key("no-lyrics").Style(s.MaxWidth(448), s.Margin(60, 0, 0, paneInset))
}

// lyricsTools is the lyric sheet's own controls, in a strip at its foot as
// full screen keeps them: translation and pronunciation at the start (only
// when the lyrics have them for this song; each adds its line under every
// sung line, and the choice is kept for every song), then, for synced lyrics,
// the timing nudge and full screen at the end.
func (p *player) lyricsTools(songID string) {
	type toolsKey struct {
		show, hasTr, hasPr, synced bool
		trLang                     string
	}
	key := ui.NewMemo(func() toolsKey {
		r := p.lyricsFor(songID)
		if !r.HasData || len(r.Data.Lines) == 0 {
			return toolsKey{}
		}
		l := &r.Data
		hasTr, hasPr := lyricsync.Extras(l)
		synced := lyricsync.IsSynced(l) && len(l.Lines) > 0
		return toolsKey{show: hasTr || hasPr || synced, hasTr: hasTr, hasPr: hasPr, synced: synced, trLang: l.TranslationLanguage}
	})
	ui.DynamicOn(key.Get, func(k toolsKey) {
		if !k.show {
			return
		}
		prefs := p.prefsFor()
		paneRule()
		ui.Row().Key("lyrics-tools").Style(s.Width(s.Fill), s.Height(paneFootH), s.NoShrink(true), s.Gap(12), s.Padding(0, 0, 0, 2), s.Align(s.Center)).Children(func() {
			if k.hasTr || k.hasPr {
				ui.Row().Key("toggles").Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					if k.hasTr {
						kit.Button(i18n.T("Translation"), kit.ButtonOpts{
							Variant: kit.Ghost, Size: kit.SizeSM, Icon: "languages", Pressed: func() bool { return prefs.get().Translation },
							Tip: i18n.T("Translation into {language}", "language", languageName(k.trLang)),
						}).Key("translation").OnClick(func() {
							cur := prefs.get()
							cur.Translation = !cur.Translation
							prefs.set(cur)
						})
					}
					if k.hasPr {
						kit.Button(i18n.T("Pronunciation"), kit.ButtonOpts{
							Variant: kit.Ghost, Size: kit.SizeSM, Icon: "spell-check", Pressed: func() bool { return prefs.get().Pronunciation }, Tip: i18n.T("The words in Latin letters"),
						}).Key("pronunciation").OnClick(func() {
							cur := prefs.get()
							cur.Pronunciation = !cur.Pronunciation
							prefs.set(cur)
						})
					}
				})
			}
			if k.synced {
				ui.Box().Key("grow").Style(s.Grow(1))
				ui.Row().Key("timing-room").Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					p.lyricsTiming(songID)
					kit.Button(i18n.T("Full screen"), kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeSM, Icon: "maximize-2",
						Tip:  i18n.T("Full-Screen Lyrics: the words across the whole screen, each as large as it is held long"),
						Keys: p.keysOf("player.lyrics-room"),
					}).Key("room").Ref(&p.np.roomToggle).OnClick(func() { p.ui.openRoom() })
				})
			}
		})
		if p.np.focusFirst && p.ui.fromRoom {
			p.np.focusFirst = false
			p.np.roomToggle.AutoFocus()
		}
	})
}

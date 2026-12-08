package player

import (
	"net/url"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// rowPlace is where a row stands in the queue now: its index, whether it is
// the song after the current one, and the other things that move with the
// queue. Its place in its list is the list's: each group is a list of its
// own, which tells the place as it makes the row.
type rowPlace struct {
	qi, start, userEnd, n int
	num                   int
	upNext, autoPlay      bool
	withheld              bool
}

// rowLabel is the row's name for assistive technology.
func rowLabel(it *services.QueueItem, withheld, upNext bool) string {
	var l string
	switch {
	case it.Video && withheld:
		l = i18n.T("{name}, {artist}, music video, skipped: explicit", "name", it.Name, "artist", it.Artist)
	case it.Video:
		l = i18n.T("{name}, {artist}, music video", "name", it.Name, "artist", it.Artist)
	case withheld:
		l = i18n.T("{name}, {artist}, skipped: explicit", "name", it.Name, "artist", it.Artist)
	default:
		l = i18n.T("{name}, {artist}", "name", it.Name, "artist", it.Artist)
	}
	if it.IsUpload() {
		l = kit.UploadedLabel(l)
	}
	if upNext {
		return i18n.T("Up next: {label}", "label", l)
	}
	return l
}

// rowHelp is the keyboard help read after the row's name: the rows that keep
// their place (station and AutoPlay songs) leave out the move keys.
func rowHelp(inView, auto bool) string {
	switch {
	case inView && auto:
		return i18n.T("Enter plays the song, Delete removes it, Shift+F10 opens its menu, Escape closes now playing.")
	case inView:
		return i18n.T("Enter plays the song, Delete removes it, Alt+Up and Alt+Down move it, Shift+F10 opens its menu, Escape closes now playing.")
	case auto:
		return i18n.T("Enter plays the song, Delete removes it, Shift+F10 opens its menu, Escape closes the queue.")
	}
	return i18n.T("Enter plays the song, Delete removes it, Alt+Up and Alt+Down move it, Shift+F10 opens its menu, Escape closes the queue.")
}

// rowPayload is what a row drags: the song itself, so a sidebar playlist
// takes it as well as the queue (which only moves its own row).
func rowPayload(it *services.QueueItem, qi int) *kit.DragPayload {
	item := kit.PlayingItem(it)
	return &kit.DragPayload{
		Items:  []kit.Item{item},
		Origin: &kit.DragOrigin{List: queueDropID, Index: qi},
		Label:  it.Name,
		Art:    it.Art.Small,
	}
}

// placeOf is where the entry uid stands in the queue now (followed).
func (p *player) placeOf(uid uint64) rowPlace {
	v := p.queueNow()
	qi, ok := v.byUID[uid]
	if !ok {
		return rowPlace{qi: -1}
	}
	it := &v.items[qi]
	pl := rowPlace{qi: qi, start: v.start, userEnd: v.geom.userEnd, n: len(v.items), num: qi - v.start, upNext: qi == v.start+1}
	pl.autoPlay = qi != v.index && it.Auto && v.station != nil && v.station.AutoPlay
	pl.withheld = it.Explicit && p.restricted()
	return pl
}

// queueRow is QueueRow: 52 high, the song's number in the running order, the
// cover, the title and the artist, then the duration (the song's menu and
// Remove buttons while the pointer or the focus is on the row). The song
// playing is a row of its own, 72 high, with a larger cover and the
// equaliser. Rows of the user's songs drag by their grip, which takes the
// number's place while the pointer or the focus is on the row. A row is made
// for an entry and follows where the entry goes in the queue.
func (p *player) queueRow(st *queueList, l queueLine, row ui.ListRow, size func() int, inView bool) {
	c := ui.Current()
	v := p.qv.Peek()
	qi0, ok := v.byUID[l.uid]
	if !ok {
		return
	}
	item := v.items[qi0]
	it, uid, current := &item, item.UID, l.cur
	place := ui.NewMemo(func() rowPlace { return p.placeOf(uid) })
	tk := theme.Current()
	radius := tk.Radius["md"]
	rowH := float32(queueRowH)
	if current {
		radius, rowH = tk.Radius["lg"], queueNowH
	}
	movable := !current && !it.Auto
	hover, focused := ui.NewSignal(false), ui.NewSignal(false)
	hot := func() bool { return hover.Get() || focused.Get() }
	dragged := func() bool {
		return kit.DragActive(func(pl *kit.DragPayload) bool {
			return pl.Origin != nil && pl.Origin.List == queueDropID && pl.Origin.Index == place.Peek().qi
		})
	}
	links := newRowLinks()

	wrap, src := kit.DragItem(kit.DragOpts{
		Key: it.UID, Scope: st, Art: p.env.Art, Row: true,
		Payload: func() *kit.DragPayload {
			if !movable {
				return nil
			}
			return rowPayload(it, place.Peek().qi)
		},
		Outer: func(w ui.Element) {
			w.Style(style.Height(rowH), style.Width(style.Fill), style.NoShrink(true), style.Radius(radius),
				style.Opacity(func() float32 {
					switch {
					case dragged():
						return 0.6
					case place.Get().withheld:
						return 0.5
					}
					return 1
				}),
				style.Background(func() style.Color {
					switch {
					case dragged():
						return theme.C("active")
					case hot() && inView:
						return theme.C("ink").Alpha(0.06)
					case hot():
						return theme.C("hover")
					case current && inView:
						return theme.C("ink").Alpha(0.05)
					case current:
						return theme.C("hover")
					}
					return style.Transparent
				})).Role(ui.RoleNone)
			w.Tooltip(func() string {
				if place.Get().withheld {
					return i18n.T("Explicit content is restricted on this account; it will be skipped")
				}
				return ""
			})
			w.OnHover(func(in bool) {
				hover.Set(in)
				if !in {
					links.over.Set(-1)
				}
			})
		},
		Source: func(s ui.Element) {
			s.Style(style.PaddingX(8), style.Gap(10), style.Radius(radius), style.Cursor(func() style.CursorShape {
				if links.over.Get() >= 0 {
					return style.CursorPointer
				}
				return 0
			})).Role(ui.RoleListItem).Focusable()
			s.Label(func() string { pl := place.Get(); return rowLabel(it, pl.withheld, pl.upNext) })
			if !current {
				s.Description(rowHelp(inView, it.Auto))
			} else {
				// The song playing is the list's current item.
				s.Current(ui.CurrentItem).Style(style.Background(style.Transparent))
			}
		},
	}, func(w, s ui.Element) {
		p.rowContent(links, place, it, current, movable, inView, hot, dragged)
	})
	st.rows[uid] = wrap
	ui.OnCleanup(func() { delete(st.rows, uid) })
	// The row's own element would be a second list item around ours: the
	// item is the focusable one, with its place in its group's list.
	row.Element().Role(ui.RoleNone)
	ui.Watch(func() [2]int { return [2]int{row.Index() + 1, size()} }, func(ps, _ [2]int) { src.PositionInSet(ps[0], ps[1]) })
	src.OnFocus(func(on bool) {
		focused.Set(on)
		if on {
			p.queue.focus = &focusTarget{uid: uid, qi: place.Peek().qi}
			st.focusedUID, st.focusedGroup = uid, l.group
			return
		}
		// A focus that left for another element is not one to hand on; a row
		// that went with it is (handOverFocus).
		c.Post(func() {
			if src.Valid() && st.focusedUID == uid {
				st.focusedUID = 0
			}
		})
	})
	// Focus scrolls the row into view only when the focus moves to it. A move
	// target is the row that already holds the focus when a keyboard move
	// reorders it, which Focus leaves where it is: so the scroll stays
	// explicit.
	ui.Watch(func() bool { return st.want.Get() == uid }, func(is, _ bool) {
		if is {
			st.want.Set(0)
			src.Focus()
			src.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
	src.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerMove:
			links.over.Set(links.at(ev.Window))
		case ui.PointerPress:
			switch ev.Button {
			case 0:
				links.press = ev.Window
				if ev.Clicks == 2 && links.at(ev.Window) < 0 {
					p.jumpTo(place.Peek().qi)
				}
			case 1:
				if !current {
					p.openRowMenu(uid, ev.Window.X, ev.Window.Y, false)
				}
			}
		}
	})
	src.OnClick(func() {
		if i := links.at(links.press); i >= 0 {
			links.items[i].open()
			return
		}
		if !src.Focused() {
			src.Focus()
		}
	})
	if current {
		// The playing song's row opens the song's menu, as the bar and the
		// cover do (the queue's own menu is for the songs still to play).
		p.playingMenu(src, &p.menus.queue)
	}
	p.rowKeys(st, src, place, it, current)
}

// rowContent is the inside of a row.
func (p *player) rowContent(links *rowLinks, place *ui.Memo[rowPlace], it *services.QueueItem, current, movable, inView bool, hot, dragged func() bool) {
	ink, muted, faint := theme.C("ink"), theme.C("ink-muted"), theme.C("ink-faint")
	if current {
		p.playingRowContent(links, it)
		return
	}
	auto := func() bool { return place.Get().autoPlay }
	// The place in the running order: its number, or the grip while the
	// pointer or the focus is on a row that moves.
	ui.Row().Key("num").Style(style.Width(24), style.NoShrink(true), style.Align(style.Center)).Children(func() {
		ui.Show(func() bool { return hot() && movable && !dragged() }, func() {
			ui.Icon(theme.Icon("grip-vertical")).Key("grip").Style(style.FontSize(14), style.TextColor(faint), style.Margin(0, 0, 0, -2), style.Cursor(style.CursorGrab)).IgnoreInput(true)
		}, func() {
			figuresLabel(func() string { return strconv.Itoa(place.Get().num) }, "meta").Style(style.TextColor(faint))
		})
	})
	kit.Artwork(p.env.Art, it.Art.Small, 36, kit.ArtOpts{}).Key("art").Style(style.NoShrink(true), style.Opacity(func() float32 {
		if auto() && !hot() {
			return 0.7
		}
		return 1
	}))
	pick := func(a, b style.Color) func() style.Color {
		return func() style.Color {
			if auto() {
				return b
			}
			return a
		}
	}
	ui.Column().Key("text").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.Center)).Children(func() {
		ui.Row().Key("name").Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			p.nameLink(links, it, pick(ink, muted), false)
			if it.Video {
				ui.Icon(theme.Icon("clapperboard")).Key("video").Style(style.FontSize(14), style.TextColor(muted), style.NoShrink(true)).
					Role(ui.RoleImage).Label(i18n.T("Music video"))
				return
			}
			if it.IsUpload() {
				kit.UploadedBadge()
			}
		})
		p.rowArtist(links, it, pick(muted, faint))
	})
	ui.Show(func() bool { return !hot() }, func() {
		figuresLabel(func() string { return i18n.FormatDuration(time.Duration(it.DurationMs) * time.Millisecond) }, "meta").Style(style.TextColor(faint), style.NoShrink(true))
	})
	// More and Remove show while the row is hot. At rest they are built all
	// the same, over the duration and unseen (the pointer goes through them,
	// Tab skips them), so that a screen reader finds and presses them.
	ui.Row().Key("actions").Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true), style.Position(style.Absolute), style.Right(8), style.Top((queueRowH-24)/2),
		style.Opacity(func() float32 {
			if hot() {
				return 1
			}
			return 0
		})).IgnoreInput(func() bool { return !hot() }).Children(func() {
		menuOpen := func() bool { return p.queue.menu.IsOpen() && p.queue.menuUID == it.UID }
		p.rowButton("more", "ellipsis", i18n.T("More for {name}", "name", it.Name), ui.RoleMenuButton, menuOpen, func(b ui.Rect) {
			p.openRowMenu(it.UID, b.X, b.Y+b.H, false) // below the button
		})
		p.rowButton("remove", "x", i18n.T("Remove {name} from the queue", "name", it.Name), ui.RoleButton, nil, func(ui.Rect) {
			p.removeAt(place.Peek().qi)
		})
	})
}

// playingRowContent is the inside of the playing song's row: a larger cover,
// the title in amber ink over the artist and the album, the equaliser at the
// end. The song playing has no Remove; its menu is the bar's (playingMenu).
func (p *player) playingRowContent(links *rowLinks, it *services.QueueItem) {
	kit.Artwork(p.env.Art, it.Art.Small, queueNowArt, kit.ArtOpts{}).Key("art")
	play, muted := theme.C("play-ink"), theme.C("ink-muted")
	ui.Column().Key("text").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.Center)).Children(func() {
		ui.Row().Key("name").Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
			p.nameLink(links, it, func() style.Color { return play }, true)
			if it.Video {
				ui.Icon(theme.Icon("clapperboard")).Key("video").Style(style.FontSize(14), style.TextColor(muted), style.NoShrink(true)).
					Role(ui.RoleImage).Label(i18n.T("Music video"))
				return
			}
			if it.IsUpload() {
				kit.UploadedBadge()
			}
		})
		p.rowArtist(links, it, func() style.Color { return muted })
		if it.Album != "" && !it.Video {
			p.rowAlbum(links, it)
		}
	})
	kit.EqualiserBars(p.playingOrLoading, p.env.Motion).Style(style.Margin(0, 6, 0, 0))
}

// queueNowArt is the cover of the playing song's row.
const queueNowArt = 56

// rowLinks are the links of one row. They are not elements that take the
// pointer: a press on one would not start the row's drag, so a row could not
// be dragged by its title or artist. They are text the row's own click is
// matched against (and that shows the link's underline and pointer while the
// pointer is over it); the row stays the list's one Tab stop.
type rowLinks struct {
	// over is the link the pointer is over (-1 none); press where the last
	// press was, in window coordinates.
	over  *ui.Signal[int]
	press ui.Point
	items []rowLink
}

type rowLink struct {
	el   ui.Element
	open func()
}

func newRowLinks() *rowLinks { return &rowLinks{over: ui.NewSignal(-1)} }

// add makes el, text as last laid out, a link that open follows.
func (l *rowLinks) add(el ui.Element, open func()) {
	i := len(l.items)
	el.Role(ui.RoleLink).Style(style.Underline(func() bool { return l.over.Get() == i }))
	l.items = append(l.items, rowLink{el, open})
}

// at is the link at a point of the window, -1 for none.
func (l *rowLinks) at(p ui.Point) int {
	for i, it := range l.items {
		if it.el.Bounds().Contains(p) {
			return i
		}
	}
	return -1
}

// nameLink is a song's or music video's title: a link to its page (the song
// in its album, the video's own page) when that page is ported, as the bar's
// title is, else plain text. A live station's row has no page to link.
func (p *player) nameLink(links *rowLinks, it *services.QueueItem, col func() style.Color, current bool) {
	t := label(it.Name, "ui").Style(style.TextColor(col))
	if current {
		t.Style(style.FontWeight(600))
	}
	path := ""
	if !it.Live {
		path = p.titlePath(it)
	}
	if path == "" || !p.env.Routed(path) {
		return
	}
	links.add(t, func() { p.env.Nav.Push(path) })
}

// rowArtist is the row's artist under the title: a link to their page, as
// the bar's is. A song credited to several artists stays plain text here: the
// bar's menu of them is a button, which would take the press from the row's
// drag.
func (p *player) rowArtist(links *rowLinks, it *services.QueueItem, col func() style.Color) {
	t := label(it.Artist, "sub").Style(style.TextColor(col))
	open := p.env.ArtistOpener()
	artists := p.env.SongArtists.OfPlaying(it)
	if open == nil || len(artists) != 1 || artists[0].ID == "" {
		return
	}
	id := artists[0].ID
	links.add(t, func() { open(id) })
}

// rowAlbum is the playing row's album: a link to the album when it is ported,
// as the bar's is.
func (p *player) rowAlbum(links *rowLinks, it *services.QueueItem) {
	t := label(it.Album, "meta").Style(style.TextColor(theme.C("ink-faint")))
	path := "/album/" + url.PathEscape(it.AlbumID)
	if it.AlbumID == "" || !p.env.Routed(path) {
		return
	}
	links.add(t, func() { p.env.Nav.Push(path) })
}

// rowKeys is the keyboard of a row: Enter plays, Delete removes, Alt+Up and
// Alt+Down move the user's song a step, the Menu key and Shift+F10 open its
// menu. The arrows move the list's focus (it is a focus group), Home and End
// are the list's.
func (p *player) rowKeys(st *queueList, src ui.Element, place *ui.Memo[rowPlace], it *services.QueueItem, current bool) {
	_ = st
	src.OnShortcut(0, ui.KeyEnter, func() { p.jumpTo(place.Peek().qi) })
	src.OnShortcut(0, ui.KeyDelete, func() { p.removeAt(place.Peek().qi) })
	src.OnShortcut(0, ui.KeyBackspace, func() { p.removeAt(place.Peek().qi) })
	src.OnShortcut(ui.Alt, ui.KeyUp, func() { p.keyMove("ArrowUp", it, place.Peek()) })
	src.OnShortcut(ui.Alt, ui.KeyDown, func() { p.keyMove("ArrowDown", it, place.Peek()) })
	if !current {
		menu := func() {
			b := src.Bounds()
			p.openRowMenu(it.UID, b.X+min(48, b.W/2), b.Y+min(b.H, 40), true)
		}
		src.OnShortcut(0, ui.KeyContextMenu, menu)
		src.OnShortcut(ui.Shift, ui.KeyF10, menu)
	}
}

// keyMove moves the user's song one step: station and AutoPlay songs keep
// their place, and the user's stay before them.
func (p *player) keyMove(key string, it *services.QueueItem, pl rowPlace) {
	if it.Auto {
		return
	}
	to, ok := moveForKey(key, pl.qi, pl.userEnd)
	if !ok {
		return
	}
	from := pl.qi
	p.askMove(*it, from, true, func() error { return p.svc.Move(from, to) })
}

// rowButton is a row's quiet 24 DIP icon button. It is not a tab stop (the
// list is one stop: Enter, Delete and Shift+F10 on the row do the same);
// click is told where the button is. A menu button says whether its menu is
// open (expanded).
func (p *player) rowButton(key, icon, name string, role ui.AccessRole, expanded func() bool, click func(at ui.Rect)) ui.Element {
	btn := ui.Row().Key(key).Style(style.Width(24), style.Height(24), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(theme.Current().Radius["md"]), style.Cursor(style.CursorPointer), style.TextColor(theme.C("ink-muted")),
		style.Hover(style.Background(theme.C("hover")), style.TextColor(theme.C("ink")))).Role(role).Label(name)
	if role == ui.RoleMenuButton {
		btn.HasPopup(ui.PopupMenu).Expanded(expanded)
	}
	btn.Children(func() { theme.Glyph(icon, 16, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}) })
	btn.OnClick(func() { click(btn.Bounds()) })
	return btn
}

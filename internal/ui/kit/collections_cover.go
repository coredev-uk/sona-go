package kit

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of cover tiles (v0.2.0's CoverGrid and useCoverColumns), in DIPs.
const (
	// TileGapX is the gap between tiles of a row, TileGapY the one between rows.
	TileGapX = 24
	TileGapY = 28
	// TileMin is the default smallest tile width; tiles grow to fill the row.
	TileMin = 160
	// tileText is the cover-to-title gap plus the 14/20 title and 13/18
	// subtitle lines.
	tileText = 8 + 20 + 18
	// coverAhead is how many rows beyond those built a long grid has the
	// loader fetch the covers of (PrefetchArtwork), so a scroll finds them
	// decoded.
	coverAhead = 2
)

// CoverColumns is how many tiles of at least min DIPs fit a row of the given
// width with TileGapX between, and the exact tile width that fills it. Artwork
// is requested at that width. A width of 0 (before the first layout) gives
// one column of min.
func CoverColumns(width, min float32) (cols int, tile float32) {
	if min <= 0 {
		min = TileMin
	}
	if width <= 0 {
		return 1, min
	}
	cols = max(1, int((width+TileGapX)/(min+TileGapX)))
	return cols, (width - TileGapX*float32(cols-1)) / float32(cols)
}

// coverArtHeight is the height of a tile's cover: square, or 16:9, rounded to
// whole DIPs as ArtBox rounds a cover's. A fluid tile's width is a fraction of
// a DIP at most window widths; the height every overlay is placed from (the
// play disc, the play mark, the release badge) is this whole one, so each
// keeps its 8 DIP inset from the cover's edges at 1x and 2x.
func coverArtHeight(tile float32, video bool) float32 {
	if video {
		return float32(math.Round(float64(tile * 9 / 16)))
	}
	return float32(math.Round(float64(tile)))
}

// CoverRowHeight is the height one row of a CoverGrid takes at a tile width,
// the gap below it included.
func CoverRowHeight(tile float32, video bool) float32 {
	return coverArtHeight(tile, video) + tileText + TileGapY
}

// CoverPlay is a tile's play control: its label ("Airbag" in "Play Airbag")
// and what it does.
type CoverPlay struct {
	Label string
	Run   func()
	// RunFrom, when set, runs instead of Run with the play button (made by
	// the tile): what opens a view over the page passes it on
	// (store.VideoView.OpenFrom), so closing the view puts the focus back
	// on this button.
	RunFrom func(opener ui.Element)
}

// CoverItem is one cover tile (v0.2.0's CoverItem).
type CoverItem struct {
	// Key identifies the tile; unique in its grid.
	Key      string
	Title    string
	Subtitle string
	// Art is the artwork's URL (a DTO's "/art/<key>/…").
	Art string
	// Round draws the cover as a circle and centres the texts (artists).
	Round bool
	// Video makes the cover 16:9 (music videos); else it is square.
	Video bool
	// Open runs when the tile is opened (a click or Enter on it): the
	// navigation to the item's page, or what a page-less item does. Nil:
	// the tile is not a link.
	Open func()
	// Play is a play control on the cover, for items that play directly.
	Play *CoverPlay
	// PlaysOnOpen: the tile plays when opened (a station with no page); its
	// opener is named "{title} Play" and the cover shows a play mark on
	// hover, which is not a second control.
	PlaysOnOpen bool
	// Playing: the PlaysOnOpen station is playing, so opening the tile
	// pauses it: the opener is named "{title} Pause" and the mark is the
	// pause bars.
	Playing bool
	// Web: choosing the tile opens the browser (OpensInBrowser): the title
	// row draws WebCue and the opener is named WebCueLabel.
	Web bool
	// Badge is a short note on the cover's corner where the play control
	// would be: an upcoming album's release date. It is read after the title.
	Badge string
	// Item is what the tile is, for its menu, selection and drag. Without
	// one (music videos, web-only items) the tile has no menu and cannot
	// be selected.
	Item *Item
	// Explicit marks the title; a restricted account sees the tile dimmed
	// and cannot play it.
	Explicit bool
	// Motion is Go's square motion artwork URL, played on hover or focus.
	Motion string
}

// CoverOpts are what a cover collection (grid, row, shelf) needs from its
// feature.
type CoverOpts struct {
	// Label names the grid for assistive technology.
	Label string
	// Min is the smallest tile width (default 160); tiles grow to fill the row.
	Min float32
	// Video makes the tiles' covers 16:9 unless an item says otherwise.
	Video bool
	// Art decodes the covers at the exact tile size.
	Art *ArtLoader
	// Motion decides whether motion covers play; nil: none.
	Motion *MotionPolicy
	// Menus is the item menu of the list (right-click, Shift+F10, the more
	// button); nil: no menu.
	Menus *ActionMenus
	// NoPopup: the page draws the menu's popup itself (Menus.Popup, once),
	// as several lists share one ActionMenus.
	NoPopup bool
	// Container is the collection the tiles are listed in, for menu actions.
	Container *ActionContainer
	// Restricted: the account may not play explicit items: they are dimmed
	// and cannot be played.
	Restricted bool
	// Hold, when it reports true, keeps a press outside the list from
	// clearing the selection (a feature's own dialog); open menus and a
	// pending confirmation always hold it.
	Hold func() bool
}

// collectionsHold is the Selection.Hold of a list: its menu open, a question
// waiting for an answer, or the feature's own hold.
func collectionsHold(menus *ActionMenus, extra func() bool) func() bool {
	return func() bool {
		return (menus != nil && menus.IsOpen()) || ConfirmPending() || (extra != nil && extra())
	}
}

// CoverState is the state of one cover collection: its selection, its
// keyboard navigation and the columns of its last layout. A feature keeps one
// per grid or row, as a field of its own state.
type CoverState struct {
	// Sel is the selection of the tiles (Ctrl+click, Shift+click, Shift+arrows, Ctrl+A).
	Sel Selection
	nav GridNav

	rows  coverRows
	width WidthTracker

	ver  store.Version
	cols int
	// menus is the item menu over this list's own selection, made by
	// menusOver for lists that share one page's ActionMenus.
	menus *ActionMenus
}

// menusOver is the item menu of a list that shares a page's ActionMenus with
// others: same actions, but bulk runs follow this list's own selection (the
// page's menu has one scope, fixed when it was made). nil for no menus.
func (st *CoverState) menusOver(base *ActionMenus) *ActionMenus {
	if base == nil {
		return nil
	}
	if st.menus == nil || st.menus.reg != base.reg {
		st.menus = NewActionMenus(base.reg, &st.Sel)
	}
	return st.menus
}

// Nav is the keyboard navigation, for a feature that wants to move the focus
// (Want) or know it (Focus).
func (st *CoverState) Nav() *GridNav { return &st.nav }

// Columns is the tile columns of the last layout. It is followed.
func (st *CoverState) Columns() int {
	st.ver.Track()
	return st.cols
}

// setColumns records the columns the collection laid out in.
func (st *CoverState) setColumns(cols int) {
	if st.cols != cols {
		st.cols = cols
		st.nav.Columns = cols
		st.ver.Bump()
	}
}

// coverRows is Rows over a grid's items, without building a key slice.
type coverRows struct {
	n  int
	at func(i int) *CoverItem
}

func (r *coverRows) Len() int { return r.n }

func (r *coverRows) Key(i int) string {
	if i < 0 || i >= r.n || r.at == nil {
		return ""
	}
	if it := r.at(i); it != nil && it.Item != nil {
		return it.Key
	}
	return ""
}

func (r *coverRows) item(i int) (Item, bool) {
	if i < 0 || i >= r.n || r.at == nil {
		return Item{}, false
	}
	if it := r.at(i); it != nil && it.Item != nil {
		return *it.Item, true
	}
	return Item{}, false
}

// setRows points the selection and the navigation at the current items.
func (st *CoverState) setRows(count int, at func(i int) *CoverItem, menus *ActionMenus, hold func() bool) {
	st.rows = coverRows{n: count, at: at}
	st.Sel.Hold = collectionsHold(menus, hold)
	st.Sel.Rows(&st.rows, st.rows.item)
	st.nav.Count = count
}

// asBool reads a BoolValue (a bool, or a function, signal or memo of one) as
// a function.
func asBool(v any) func() bool {
	switch x := v.(type) {
	case bool:
		return func() bool { return x }
	case func() bool:
		return x
	case *ui.Signal[bool]:
		return x.Get
	case *ui.Memo[bool]:
		return x.Get
	}
	return func() bool { return false }
}

// hoverOf follows whether the pointer is over el, as a reader. It takes el's
// OnHover.
func hoverOf(el ui.Element) func() bool {
	in := ui.NewSignal(false)
	el.OnHover(in.Set)
	return in.Get
}

// tile makes one cover tile at index i of count, in the row of the grid that
// holds it: a row is only the line the tiles wrap on, and a long grid makes
// only the rows in view, so PositionInSet gives the tile's place among all
// count tiles.
func (st *CoverState) tile(o *CoverOpts, it *CoverItem, i, count int, size float32) {
	tk := theme.Current()
	if it == nil {
		st.loadingTile(i, size, o.Video)
		return
	}
	c := ui.Current()
	video := it.Video || o.Video
	artH := coverArtHeight(size, video)
	withheld := o.Restricted && it.Explicit
	selectable := it.Item != nil

	opener := it.Title
	if it.Badge != "" {
		opener += ", " + it.Badge
	}
	switch {
	case it.PlaysOnOpen:
		opener += " " + StationAction(it.Playing)
	case it.Web:
		opener = WebCueLabel(opener)
	}

	var hovered func() bool
	_, src := DragItem(DragOpts{
		Key:    it.Key,
		Scope:  st,
		Art:    o.Art,
		Button: true,
		Payload: func() *DragPayload {
			if !selectable || withheld {
				return nil
			}
			items, _, group := st.Sel.GroupWith(it.Key)
			label := it.Title
			if group {
				label = DescribeItems(items)
			} else {
				items = []Item{*it.Item}
			}
			return &DragPayload{Items: items, Label: label, Art: it.Art}
		},
		Outer: func(w ui.Element) {
			w.Style(style.Width(size), style.Height(artH+tileText), style.NoShrink(true)).Role(ui.RoleCell).PositionInSet(i+1, count)
			hovered = hoverOf(w)
			if selectable {
				w.Checked(func() bool { return st.Sel.Selected(it.Key) })
				plate := theme.C("ink").Alpha(0.12)
				w.Draw(func(p *ui.Painter, r ui.Rect) {
					if st.Sel.Set().PeekHas(it.Key) {
						p.Fill(ui.Rect{X: r.X - 8, Y: r.Y - 8, W: r.W + 16, H: r.H + 16}, plate, tk.Radius["lg"])
					}
				})
				ui.Effect(func() {
					st.Sel.Selected(it.Key)
					w.Repaint()
				})
			}
			if withheld {
				w.Style(style.Opacity(0.5)).Tooltip(i18n.T("Explicit content is restricted on this account"))
			}
		},
		After: func(w, src ui.Element) {
			// The play control and the more button are elements of their own,
			// beside the opener: a button or a link is a leaf for assistive
			// technology, so inside it they would not be on its tree.
			hot := func() bool { return hovered() || w.FocusWithin() }
			st.playControl(it, artH, hot, withheld)
			if it.Item != nil && o.Menus != nil {
				o.Menus.Trigger(src, ActionTarget{Item: *it.Item, Name: it.Title, Container: o.Container, Key: it.Key},
					TriggerOpts{Visible: hot, Select: &st.Sel, Index: func() int { return i }}).
					Style(style.Position(style.Absolute), style.Right(0), style.Top(artH+6))
			}
		},
		Source: func(src ui.Element) {
			// The keyboard ring goes round the title, as v0.2.0's link had it,
			// not round the whole tile (titleRow draws it).
			src.Style(style.Direction(style.Vertical), style.Radius(tk.Radius["sm"])).Label(opener).FocusRing(false)
			if it.Subtitle != "" {
				// A button or link is a leaf on the accessibility tree, so the
				// subtitle drawn inside it is read as its description.
				src.Description(it.Subtitle)
			}
			switch {
			case it.PlaysOnOpen:
				src.Role(ui.RoleButton)
			case it.Open == nil:
				src.Role(ui.RoleGroup) // nothing to open: not a control that does nothing
			default:
				src.Role(ui.RoleLink)
			}
		},
	}, func(w, src ui.Element) {
		hot := func() bool { return hovered() || w.FocusWithin() }
		st.cover(o, it, size, artH, hot, func() bool { return !hovered() && w.FocusWithin() }, withheld)
		st.titleRow(o, it, src, hovered, hot)
		if it.Subtitle == "" {
			ui.Box().Style(style.Height(18))
			return
		}
		sub := theme.Text(it.Subtitle, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.TextAlign(style.Start))
		if it.Round {
			sub.Style(style.TextAlign(style.Center))
		}
	})

	at := func() int { return i }
	st.nav.ClaimFocus(src, at)
	ClickRun(src, func(again bool) {
		mods := ModsOf(c.Modifiers())
		switch {
		case (mods.Range || mods.Toggle) && selectable:
			st.Sel.Click(i, mods)
		case it.Open != nil && !again:
			// A tile that cannot be selected (no Item) opens on a modified click
			// as on a plain one: the modifier is never swallowed.
			it.Open()
		}
	})
	st.nav.Keys(src, at, &st.Sel)
	st.Sel.Keys(src, at)
}

// prefetch has the loader decode tile it's cover, which no row makes yet, at
// the size cover will ask for.
func (st *CoverState) prefetch(o *CoverOpts, it *CoverItem, size float32) {
	if it == nil || o.Art == nil {
		return
	}
	artH := coverArtHeight(size, it.Video || o.Video)
	aspect := float32(0)
	if artH != size {
		aspect = size / artH
	}
	PrefetchArtwork(o.Art, it.Art, size, ArtOpts{Edge: true, Round: it.Round, Aspect: aspect})
}

// cover makes the art box: the cover, the motion over it, and its corner
// control (play, play mark or release badge).
func (st *CoverState) cover(o *CoverOpts, it *CoverItem, size, artH float32, hot, focus func() bool, withheld bool) {
	tk := theme.Current()
	ui.Box().Style(style.Width(size), style.Height(artH)).Children(func() {
		aspect := float32(0)
		if artH != size {
			aspect = size / artH
		}
		Artwork(o.Art, it.Art, size, ArtOpts{Edge: true, Round: it.Round, Aspect: aspect})
		if it.Motion != "" && !withheld {
			TileMotion(o.Motion, it.Motion, size, TileMotionOpts{Round: it.Round, Hot: hot, Focus: focus}).Style(style.Position(style.Absolute), style.Left(0), style.Top(0))
		}
		switch {
		case it.Play != nil && !withheld:
			// The play control is made beside the tile (playControl).
		case it.PlaysOnOpen && !withheld:
			mark := ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Bottom(8), style.Width(36), style.Height(36),
				style.Align(style.Center), style.Justify(style.Center), style.Radius(tk.Radius["full"]), style.Background(theme.C("play"))).
				IgnoreInput(true)
			Fade(mark, hot)
			mark.Children(func() {
				theme.Glyph(StationMarkIcon(it.Playing), 16, theme.GlyphOpts{Color: theme.C("on-play"), Filled: true})
			})
		case it.Badge != "":
			ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Bottom(8), style.Padding(2, 6, 2, 6), style.Radius(tk.Radius["md"]), style.Background(theme.C("raised")), style.BorderWidth(1), style.BorderColor(theme.C("ink").Alpha(0.1))).IgnoreInput(true).Children(func() {
				theme.Tabular(it.Badge, tk.Type["meta"].Size).Style(theme.Type("meta"), style.FontWeight(500), style.TextColor(theme.C("ink")), style.SingleLine(true))
			})
		}
	})
}

// StationMarkIcon is the icon of the play mark over a station's cover: the
// pause bars while it plays.
func StationMarkIcon(playing bool) string {
	if playing {
		return "pause"
	}
	return "play"
}

// titleRow makes the title (underlined while the tile is hovered), the
// explicit mark and room for the item's more button.
func (st *CoverState) titleRow(o *CoverOpts, it *CoverItem, src ui.Element, hovered, hot func() bool) {
	tk := theme.Current()
	ui.Row().Style(style.Height(20), style.Margin(8, 0, 0, 0), style.Gap(4), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		t := theme.Text(it.Title, "label").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
			style.Underline(func() bool { return hovered() && it.Open != nil }))
		if !it.Explicit {
			t.Style(style.Grow(1))
		}
		if it.Round {
			t.Style(style.TextAlign(style.Center))
		} else {
			t.Style(style.TextAlign(style.Start))
		}
		radius := tk.Radius["sm"]
		t.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if !hovered() && src.FocusVisible() {
				p.FocusRing(r, radius)
			}
		})
		ui.Effect(func() {
			hovered()
			src.FocusVisible()
			t.Repaint()
		})
		if it.Explicit {
			ExplicitMark()
			ui.Box().Style(style.Grow(1))
		}
		if it.Web {
			WebCue()
		}
		if it.Item != nil && o.Menus != nil {
			ui.Box().Style(style.Width(24), style.Height(24), style.NoShrink(true)).IgnoreInput(true) // where the more button sits (tile)
		}
	})
}

// playControl is a tile's play button over the cover's bottom left, shown
// while the tile is hovered or has the focus within, and always on the
// accessibility tree and a stop of Tab. It sits beside the opener, not inside
// it.
func (st *CoverState) playControl(it *CoverItem, artH float32, hot func() bool, withheld bool) {
	if it.Play == nil || withheld {
		return
	}
	const size = 36
	play := PlayButton(i18n.T("Play {playLabel}", "playLabel", it.Play.Label), size).Style(style.Position(style.Absolute), style.Left(8), style.Top(artH-8-size))
	Fade(play, func() bool { return hot() || play.Focused() })
	play.OnClick(func() {
		if it.Play.RunFrom != nil {
			it.Play.RunFrom(play)
		} else {
			it.Play.Run()
		}
	})
}

// loadingTile is a tile whose page is still loading: flat bars at the real
// sizes, for assistive technology nothing.
func (st *CoverState) loadingTile(i int, size float32, video bool) {
	tk := theme.Current()
	hover := theme.C("hover")
	artH := coverArtHeight(size, video)
	ui.Column().Style(style.Width(size), style.Height(artH+tileText), style.NoShrink(true)).
		Role(ui.RoleNone).Children(func() {
		ui.Box().Style(style.Width(size), style.Height(artH), style.Radius(tk.Radius["sm"]), style.Background(hover))
		ui.Box().Style(style.Width(size*3/4), style.Height(14), style.Margin(8+3, 0, 0, 0), style.Radius(tk.Radius["sm"]), style.Background(hover))
		ui.Box().Style(style.Width(size/2), style.Height(12), style.Margin(6+3, 0, 0, 0), style.Radius(tk.Radius["sm"]), style.Background(hover))
	})
}

// ArtworkWash is the ground colour laid over a cover to dim it under a play
// glyph, so the glyph reads on any cover (a pale one, a dark one). A row's
// 40 DIP cover takes 70%: the cover still shows through. A small cover (the
// sidebar's 20 DIP shuffle button) takes 85%, because a glyph of 12 DIPs
// covers most of it and a weaker wash lets the picture fight the strokes.
func ArtworkWash(small bool) style.Color {
	if small {
		return theme.C("ground").Alpha(0.85)
	}
	return theme.C("ground").Alpha(0.7)
}

// Fade shows or hides e over the theme's press duration, at once while motion
// is reduced: the play button and the playing mark over a cover. show is a
// bool or a function, signal or memo of one.
func Fade(e ui.Element, show any) {
	f := asBool(show)
	attrs := []style.Attr{style.Opacity(func() float32 {
		if f() {
			return 1
		}
		return 0
	})}
	if !theme.ReducedMotion() {
		m := theme.Current().Motion["press"]
		attrs = append(attrs, ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}}))
	}
	e.Style(attrs...)
}

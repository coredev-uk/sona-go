package replay

import (
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of a chart's places (DIPs). A row is Home's 56 high row with its
// 40 art, with the rank and the movement before the art and the value at the
// far end; a compact row is the track row's 44 with 32 art.
const (
	rowH       = 56
	rowArt     = 40
	compactH   = 44
	compactArt = 32
	rowPadX    = 8
	rowGap     = 12
	// rankW is the rank's column (three digits of tabular figures), moveW the
	// movement's (▲12, NEW) and valueW the value's ("12,040 min").
	rankW  = 28
	moveW  = 40
	valueW = 92
	// moreBtn is the room at the end for the more button.
	moreBtn = 24
	// tilePad is the plate around a tile's cover and words. The lead's is
	// the row's rowPadX, so its art lines up with the rows' edge.
	tilePad = 6
	// tileDisc is the play disc over a tile's cover; leadDisc over the
	// lead's art.
	tileDisc = 36
	leadDisc = 48
)

// shape is how a chart sets one of its places.
type shape int

const (
	// shapeRow is Home's row: rank, movement, art, the name (with the artist
	// under it for a song or an album), the value.
	shapeRow shape = iota
	// shapeCompact is the row at the track row's height: playlists and
	// stations, at half width.
	shapeCompact
	// shapeLead is the number one set large: its round art, then the rank
	// and movement, the name at 24/650 and the minutes at 16/500.
	shapeLead
	// shapeTile is a cover tile: the cover, then the rank and the movement
	// on one small line, the title, the artist and the value.
	shapeTile
)

// placeOpts is how one place is set.
type placeOpts struct {
	shape shape
	// art is the art's size: the lead's (160, 120) or a tile's cover.
	art float32
	// wide sets the lead as a column, its words under its art; else they
	// sit beside it.
	wide bool
	// col and row place it in its list's grid, from 1; span says the lead
	// covers the rows beside it. Zero leaves it to the grid's flow.
	col, row int
	span     bool
	// rule draws a hairline under a row: the running order beside the lead.
	rule bool
}

// height is a row's height (0: as tall as its content).
func (o placeOpts) height() float32 {
	switch o.shape {
	case shapeRow:
		return rowH
	case shapeCompact:
		return compactH
	}
	return 0
}

// artSize is the art's size.
func (o placeOpts) artSize() float32 {
	switch o.shape {
	case shapeRow:
		return rowArt
	case shapeCompact:
		return compactArt
	}
	return o.art
}

// placeItem is one place of a list as its row is made: the entry, its
// position, how it is set, and what selection and menus know of it. A row is
// made anew when any of it changes.
type placeItem struct {
	i int
	e services.ReplayEntry
	// id names the row; key is its selection key ("" for a place that
	// cannot be selected) and target its item's action target.
	id, key string
	target  kit.Item
	o       placeOpts
}

// rowsState is a list of places' selection, keyboard navigation and item
// menu, its width, and the tile columns of its last layout.
type rowsState struct {
	sel   kit.Selection
	nav   kit.GridNav
	menus *kit.ActionMenus
	width kit.WidthTracker
	// cols is how many tiles a row of a grid of cover tiles held last.
	cols *ui.Signal[int]
}

func newRowsState() rowsState { return rowsState{cols: ui.NewSignal(0)} }

// oneCol is the columns of a list read place by place.
func oneCol() int { return 1 }

// list is a chart's places as one list in rank order, whatever its shape on
// screen: one Tab stop; the arrow keys, Home and End move between places
// (Up and Down by a row of a grid of cover tiles, by one place elsewhere,
// Left and Right by one place); Enter opens, Space plays, Shift+F10 or the
// Menu key opens a place's menu. Places select, open their menu on a
// right-click and drag like Home's rows. root is the list's element (a grid
// set up by the chart), kind the chart's; shown is the places (followed),
// cols how many tiles a row of the grid holds, 1 for a list read place by
// place; set says how place i of n is set.
func (r *replay) list(rs *rowsState, root ui.Element, kind, title string, shown func() []services.ReplayEntry, cols func() int, ctx kit.ItemsCtx, set func(i, n int) placeOpts) {
	menus := kit.MenusIn(&rs.menus, r.env.Actions, &rs.sel)
	root.Role(ui.RoleList).Label(title).Description(i18n.T("Enter opens, Space plays, Shift+F10 shows more actions."))
	items := ui.NewMemoFunc(func() []placeItem {
		list := shown()
		out := make([]placeItem, len(list))
		for i := range list {
			it := &list[i].Item
			id := it.ID
			if id == "" {
				id = it.URL
			}
			if id == "" {
				id = list[i].Genre
			}
			p := placeItem{i: i, e: list[i], id: strconv.Itoa(i) + ":" + it.Kind + ":" + id, o: set(i, len(list))}
			if t, ok := kit.ActionItemOf(*it, ctx.Players); ok {
				p.target, p.key = t, p.id
			}
			out[i] = p
		}
		return out
	}, nil)
	// What the selection and the keys see of the places.
	ui.WatchFunc(func() []placeItem { return items.Get() }, func(list, _ []placeItem) {
		keys := make(kit.RowKeys, len(list))
		for i, p := range list {
			keys[i] = p.key
		}
		rs.sel.Hold = func() bool { return menus.IsOpen() || kit.ConfirmPending() }
		rs.sel.Rows(keys, func(i int) (kit.Item, bool) {
			if i < 0 || i >= len(list) || list[i].key == "" {
				return kit.Item{}, false
			}
			return list[i].target, true
		})
		rs.nav.Count, rs.nav.Columns, rs.nav.Page, rs.nav.Ends, rs.nav.ScrollTo = len(list), max(1, ui.Untrack(cols)), 0, true, nil
		if f := rs.nav.Focus(); f >= len(list) {
			rs.nav.SetFocus(max(0, len(list)-1)) // the roving stop stays on a place
		}
	}, nil)
	ui.Effect(func() { rs.nav.Columns = max(1, cols()) })
	count := func() int { return len(items.Get()) }
	root.Children(func() {
		ui.For(items, func(p placeItem) string { return p.id }, func(p placeItem) {
			r.place(rs, kind, p, ctx, count)
		})
		rs.sel.OutsidePress(root)
		menus.Popup()
	})
}

// opens reports whether an item whose page is link can be opened: an item
// with no page opens by its own means, one with a page only when a module
// serves it.
func (r *replay) opens(link string) bool { return link == "" || r.env.Routed(link) }

// openItem opens an item as Home's rows do: its page, or what a page-less
// item does.
func (r *replay) openItem(it services.Item, ctx kit.ItemsCtx) {
	link := kit.ItemLink(it)
	if link != "" && !r.opens(link) {
		return
	}
	if ctx.OnOpen != nil {
		ctx.OnOpen(it)
	}
	if link != "" {
		if ctx.Nav != nil {
			ctx.Nav(link)
		}
		return
	}
	kit.OpenWithoutPage(it, ctx)
}

// withLine reports whether a kind's places carry a second line, the artist:
// the songs and the albums.
func withLine(kind string) bool { return kind == services.ReplaySongs || kind == services.ReplayAlbums }

// place is one place of a chart, in its shape: the rank, the movement, the
// art, the name with its artist for a song or an album, the value, and the
// play and more controls over the art and at the end. count is how many
// places the list holds now.
func (r *replay) place(st *rowsState, kind string, p placeItem, ctx kit.ItemsCtx, count func() int) {
	c := ui.Current()
	tk := theme.Current()
	e, i, o, key := p.e, p.i, p.o, p.key
	it := e.Item
	selectable := key != ""
	selected := func() bool { return selectable && st.sel.Selected(key) }
	withheld := ctx.Restricted && it.Explicit
	link := kit.ItemLink(it)
	canOpen := r.opens(link)
	playable := ui.Untrack(func() bool { return ctx.Players.CanPlay(it) }) && !withheld
	// A station with no page plays when it is opened: the name is that
	// button, and the cover's play mark is not a second control.
	direct := playable && ui.Untrack(func() bool { return kit.PlaysWhenOpened(it, ctx.Players) })
	web := ui.Untrack(func() bool { return kit.OpensInBrowser(it, ctx.Players) })
	round := kit.ItemRound(it)
	subtitle := ""
	if withLine(kind) {
		subtitle = kit.ItemSubtitle(it)
	}
	name := it.Name
	size := o.artSize()
	art := it.Art.Small
	if size > rowArt || art == "" {
		art = it.Art.Medium
	}
	if art == "" {
		art = it.Art.Large
	}
	spoken := i18n.Meta(i18n.T("Number {rank}", "rank", i18n.FormatNumber(float64(e.Rank))), subtitle, moveSpoken(e.Move), valueSpoken(e))
	target := kit.ActionTarget{Item: p.target, Name: name, Key: key}
	menu := selectable && ui.Untrack(func() bool { return st.menus.HasMenu(p.target) })
	hoverBg := theme.C("hover")
	radius := tk.Radius["sm"]
	if round {
		radius = tk.Radius["full"]
	}
	h := o.height()
	isRow := h > 0
	stacked := o.shape == shapeTile || (o.shape == shapeLead && o.wide)
	// Where the art sits in the place: after the rank and the movement in a
	// row, inside the plate in a tile or the lead.
	pad := float32(tilePad)
	if o.shape == shapeLead {
		pad = rowPadX
	}
	artX, artY := pad, pad
	if isRow {
		artX, artY = rowPadX+rankW+rowGap+moveW+rowGap, (h-size)/2
	}
	rule := kit.Hairline()
	at := func() int { return i }

	var hovered func() bool
	_, src := kit.DragItem(kit.DragOpts{
		Key: p.id, Scope: st, Art: r.env.Art, Row: !stacked,
		Payload: func() *kit.DragPayload {
			if !selectable || withheld {
				return nil
			}
			items, _, group := st.sel.GroupWith(key)
			label := name
			if group {
				label = kit.DescribeItems(items)
			} else {
				items = []kit.Item{target.Item}
			}
			return &kit.DragPayload{Items: items, Label: label, Art: it.Art.Small}
		},
		Outer: func(w ui.Element) {
			hov := ui.NewSignal(false)
			w.OnHover(hov.Set)
			hovered = hov.Get
			w.Style(s.NoShrink(true), s.MinWidth(0), s.Radius(tk.Radius["md"]))
			w.Role(ui.RoleListItem)
			if isRow {
				w.Style(s.Height(h))
			}
			if o.col > 0 {
				w.Style(s.ColumnStart(o.col))
			}
			if o.row > 0 {
				w.Style(s.RowStart(o.row))
			}
			if o.span {
				w.Style(s.RowSpan(func() int { return max(1, count()-1) }), s.AlignSelf(s.Start))
			}
			if selectable {
				w.Checked(selected)
			}
			if withheld {
				w.Style(s.Opacity(0.5)).Tooltip(i18n.T("Explicit content is restricted on this account"))
			}
			selectedBg := theme.C("ink").Alpha(0.12)
			w.Style(s.Dynamic(func() s.Attr {
				if selected() {
					return s.Background(selectedBg)
				}
				return s.Of(s.Background(hoverBg.Alpha(0)), s.Hover(s.Background(hoverBg)))
			}), theme.FadeStyle("press"))
			if o.rule {
				w.Draw(func(pt *ui.Painter, rc ui.Rect) {
					pt.Fill(ui.Rect{X: rc.X + rowPadX, Y: rc.Y + rc.H - 1, W: rc.W - 2*rowPadX, H: 1}, rule, 0)
				})
			}
		},
		Source: func(src ui.Element) {
			switch {
			case isRow:
				src.Style(s.Padding(0, rowPadX), s.Gap(rowGap))
			case stacked:
				src.Style(s.Padding(pad), s.Gap(8))
			default: // the lead beside its words
				src.Style(s.Padding(pad), s.Gap(20), s.Align(s.End))
			}
			src.Style(s.Radius(tk.Radius["md"])).Label(name)
			// A button or a link is read as one piece: the rank, the line
			// under the name, the movement and the value are its description.
			src.Description(spoken)
			switch {
			case direct:
				src.Role(ui.RoleButton).Label(kit.StationLabel(it, ctx))
			case web:
				src.Role(ui.RoleLink).Label(kit.WebCueLabel(name))
			case link != "" && canOpen:
				src.Role(ui.RoleLink)
			case link != "":
				src.Role(ui.RoleGroup) // its page is not served: nothing to press
			default:
				src.Role(ui.RoleButton)
			}
		},
		After: func(w, src ui.Element) {
			// The play control and the more button are elements of their own,
			// beside the opener (a button or a link is a leaf for assistive
			// technology): both are built at rest, hidden. The pointer and
			// Tab ignore them (the list is one stop; Space plays, Shift+F10
			// opens the menu), assistive technology finds and presses them.
			hot := func() bool { return hovered() || src.FocusWithin() }
			if playable && !direct {
				label := i18n.T("Play {name}", "name", name)
				var play ui.Element
				if isRow {
					// A row's cover takes the wash and the triangle.
					play = ui.ButtonBase().Key("play").Style(s.Position(s.Absolute), s.Left(artX), s.Top(artY), s.Width(size), s.Height(size),
						s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Background(kit.ArtworkWash(false))).Label(label)
					play.Children(func() {
						kit.PlayGlyph(16, theme.GlyphOpts{Color: theme.C("ink")})
					})
					kit.Fade(play, hovered)
				} else {
					// A tile's and the lead's is the play disc on the cover,
					// as a cover shelf's tile has it.
					disc := float32(tileDisc)
					x, y := artX+8, artY+size-8-disc
					if o.shape == shapeLead {
						disc = leadDisc
						if size < 160 {
							disc = tileDisc
						}
						x, y = artX+(size-disc)/2, artY+(size-disc)/2 // the middle of the round art
					}
					play = kit.PlayButton(label, disc).Key("play")
					play.Style(s.Position(s.Absolute), s.Left(x), s.Top(y))
					kit.Fade(play, hot)
				}
				play.IgnoreInput(func() bool { return !hovered() })
				play.OnClick(func() { ctx.Players.PlayItem(it) })
			}
			if menu {
				more := st.menus.Trigger(src, target, kit.TriggerOpts{Visible: hot, Select: &st.sel, Index: at})
				switch {
				case isRow:
					more.Style(s.Position(s.Absolute), s.Right(rowPadX), s.Top((h-moreBtn)/2))
				case o.shape == shapeTile:
					more.Style(s.Position(s.Absolute), s.Left(artX+size-moreBtn-6), s.Top(artY+6))
				default:
					more.Style(s.Position(s.Absolute), s.Right(pad), s.Top(pad))
				}
			}
		},
	}, func(w, src ui.Element) {
		hot := func() bool { return hovered() || src.FocusWithin() }
		underline := func() bool { return hovered() && canOpen }
		if isRow {
			rankCell(e.Rank)
			moveCell(e.Move, true)
		}
		ui.Box().Key("art").Style(s.Width(size), s.Height(size), s.NoShrink(true)).Children(func() {
			kit.Artwork(r.env.Art, art, size, kit.ArtOpts{Round: round, Edge: !isRow && !round})
			if direct {
				disc := size
				if !isRow {
					disc = tileDisc
				}
				mr := radius
				if !isRow {
					mr = tk.Radius["full"]
				}
				mark := ui.Row().Key("mark").Style(s.Position(s.Absolute), s.Left((size-disc)/2), s.Top((size-disc)/2), s.Width(disc), s.Height(disc),
					s.Align(s.Center), s.Justify(s.Center), s.Radius(mr), s.Background(kit.ArtworkWash(false))).IgnoreInput(true)
				kit.Fade(mark, hot)
				mark.Children(func() {
					ui.Dynamic(func() {
						icon := "play"
						if kit.StationPlaying(it, ctx) {
							icon = "pause"
						}
						theme.Glyph(icon, 16, theme.GlyphOpts{Color: theme.C("ink"), Filled: true})
					})
				})
			}
		})
		switch o.shape {
		case shapeRow, shapeCompact:
			ui.Column().Key("text").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				nameLine(it, name, "label", web, underline, 1)
				if subtitle != "" {
					theme.Text(subtitle, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start)).Tooltip(subtitle)
				}
			})
			valueCell(valueText(e))
			if menu {
				ui.Box().Key("more-room").Style(s.Width(moreBtn), s.Height(moreBtn), s.NoShrink(true)).IgnoreInput(true) // where the more button sits
			}
		case shapeTile:
			ui.Column().Key("text").Style(s.Width(size), s.MinWidth(0)).Children(func() {
				rankLine(e, "meta")
				nameLine(it, name, "label", web, underline, 1).Style(s.Margin(2, 0, 0, 0))
				if subtitle != "" {
					theme.Text(subtitle, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start)).Tooltip(subtitle)
				}
				if v := valueText(e); v != "" {
					theme.Figures(v, "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Margin(2, 0, 0, 0))
				}
			})
		case shapeLead:
			words := ui.Column().Key("text").Style(s.MinWidth(0))
			if o.wide {
				words.Style(s.Width(size), s.Margin(4, 0, 0, 0))
			} else {
				words.Style(s.Grow(1), s.Basis(0), s.Padding(0, 0, 4, 0))
			}
			words.Children(func() {
				rankLine(e, "sub")
				nameLine(it, name, "title", web, underline, 2).Style(s.Margin(4, 0, 0, 0))
				if v := valueSpoken(e); v != "" {
					theme.Text(v, "heading").Style(s.FontWeight(500), s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Margin(4, 0, 0, 0))
				}
			})
		}
	})

	st.nav.Claim(src, at)
	kit.ClickRun(src, func(again bool) {
		mods := kit.ModsOf(c.Modifiers())
		st.nav.SetFocus(i)
		if !src.Focused() {
			st.nav.Want(i) // the clicked place takes the keyboard focus
		}
		switch {
		case mods.Range || mods.Toggle:
			if selectable {
				st.sel.Click(i, mods)
			}
		case !again:
			r.openItem(it, ctx)
		}
	})
	st.nav.Keys(src, at, &st.sel)
	src.OnKey(func(ev ui.KeyEvent) bool {
		if !src.Focused() {
			return false
		}
		switch {
		case st.nav.Columns == 1 && st.sideways(ev, i):
			return true
		case ev.Mods != 0:
			return false
		case ev.Key == ui.KeySpace:
			if playable {
				ctx.Players.PlayItem(it)
			}
			return true
		case ev.Key == ui.KeyEnter:
			r.openItem(it, ctx)
			return true
		}
		return false
	})
	st.sel.Keys(src, at)
}

// nameLine is a place's name in style, with the explicit mark and the web
// cue after it: clipped to lines, with the full name as its tooltip, and
// underlined while the pointer is on a place that opens.
func nameLine(it services.Item, name, style string, web bool, underline func() bool, lines int) ui.Element {
	row := ui.Row().Key("name").Style(s.Gap(4), s.Align(s.Center), s.MinWidth(0))
	row.Children(func() {
		t := theme.Text(name, style).Style(s.TextColor(theme.C("ink")), s.Shrink(1), s.MinWidth(0), s.TextAlign(s.Start), s.Underline(underline)).Tooltip(name)
		if lines > 1 {
			t.Style(s.MaxLines(lines))
		} else {
			t.Style(s.SingleLine(true))
		}
		if it.Explicit {
			kit.ExplicitMark()
		}
		if web {
			kit.WebCue()
		}
	})
	return row
}

// rankLine is the rank and the movement on one line, over a tile's or the
// lead's name: the rank in the ink tier, tabular.
func rankLine(e services.ReplayEntry, style string) {
	ui.Row().Key("rank").Style(s.Gap(8), s.Align(s.Center)).Role(ui.RoleNone).Children(func() {
		theme.Figures(i18n.FormatNumber(float64(e.Rank)), style).Style(s.FontWeight(600), s.TextColor(theme.C("ink")), s.SingleLine(true))
		moveCell(e.Move, false)
	})
}

// sideways moves the focus with Left and Right in a list read place by place,
// as Up and Down do (the kit's grid navigation leaves them to the columns).
func (st *rowsState) sideways(ev ui.KeyEvent, i int) bool {
	d := 0
	switch ev.Key {
	case ui.KeyLeft:
		d = -1
	case ui.KeyRight:
		d = 1
	default:
		return false
	}
	shift := false
	switch ev.Mods {
	case 0:
	case ui.Shift:
		shift = true
	default:
		return false
	}
	if to := i + d; to >= 0 && to < st.nav.Count {
		st.nav.Want(to)
		st.sel.ArrowTo(to, shift)
	}
	return true
}

// genreRun is the genre chart: a genre has no art, no page and no menu, so
// its places are a run of text in rank order ("1 ▲3 Pop 6,400 min"),
// wrapping, and the list is not a Tab stop.
func (r *replay) genreRun(shown func() []services.ReplayEntry, title string) {
	type genre struct {
		i int
		e services.ReplayEntry
	}
	items := ui.NewMemoFunc(func() []genre {
		list := shown()
		out := make([]genre, len(list))
		for i, e := range list {
			out[i] = genre{i, e}
		}
		return out
	}, nil)
	ui.Row().Key("genres").Style(s.Wrap(true), s.GapX(genreGapX), s.GapY(genreGapY), s.Align(s.Center)).Role(ui.RoleList).Label(title).Children(func() {
		ui.For(items, func(g genre) int { return g.i }, func(g genre) {
			e := g.e
			spoken := i18n.Meta(i18n.T("Number {rank}", "rank", i18n.FormatNumber(float64(e.Rank))), moveSpoken(e.Move), valueSpoken(e))
			ui.Row().Key("genre."+strconv.Itoa(g.i)).Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).
				Role(ui.RoleListItem).Label(e.Genre).Description(spoken).Children(func() {
				theme.Figures(i18n.FormatNumber(float64(e.Rank)), "sub").Style(s.FontWeight(600), s.TextColor(theme.C("ink")), s.SingleLine(true)).AccessHidden(true)
				moveCell(e.Move, false)
				theme.Text(e.Genre, "label").Style(s.TextColor(theme.C("ink")), s.SingleLine(true)).AccessHidden(true)
				if v := valueText(e); v != "" {
					theme.Figures(v, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true)).AccessHidden(true)
				}
			})
		})
	})
}

// The genre run's gaps: generous across, so each genre reads as one entry,
// and a line apart down.
const (
	genreGapX = 40
	genreGapY = 12
)

// rankCell is the place, in tabular figures, right-aligned.
func rankCell(rank int) {
	theme.Figures(i18n.FormatNumber(float64(rank)), "sub").Style(s.TextColor(theme.C("ink-muted")),
		s.Width(rankW), s.TextAlign(s.End), s.SingleLine(true), s.NoShrink(true))
}

// valueCell is what the place was played for, at the row's end.
func valueCell(value string) {
	if value == "" {
		ui.Box().Key("value").Style(s.Width(valueW), s.Height(1), s.NoShrink(true))
		return
	}
	theme.Figures(value, "sub").Style(s.TextColor(theme.C("ink-muted")),
		s.Width(valueW), s.TextAlign(s.End), s.SingleLine(true), s.NoShrink(true))
}

// valueText is the value of a place: its minutes ("4,120 min") or, on the
// song chart, its plays ("212 plays"); "" when Apple gave neither.
func valueText(e services.ReplayEntry) string {
	switch {
	case e.Minutes > 0:
		return i18n.T("{n, plural, one {# min} other {# min}}", "n", e.Minutes)
	case e.Plays > 0:
		return i18n.T("{n, plural, one {# play} other {# plays}}", "n", e.Plays)
	}
	return ""
}

// valueSpoken is valueText in words ("4,120 minutes"), for assistive
// technology and the lead.
func valueSpoken(e services.ReplayEntry) string {
	switch {
	case e.Minutes > 0:
		return minutesText(e.Minutes)
	case e.Plays > 0:
		return valueText(e)
	}
	return ""
}

// moveSpoken is where the place stood before, in words: "up 3 places", "down
// 2 places", "same place", "new"; "" when it is not known.
func moveSpoken(m services.ReplayMove) string {
	switch m.Kind {
	case services.ReplayMoveUp:
		return i18n.T("{by, plural, one {up # place} other {up # places}}", "by", m.By)
	case services.ReplayMoveDown:
		return i18n.T("{by, plural, one {down # place} other {down # places}}", "by", m.By)
	case services.ReplayMoveSame:
		return i18n.T("same place")
	case services.ReplayMoveNew:
		return i18n.T("new")
	}
	return ""
}

// moveCell is the movement: a small triangle and the places gained or lost,
// a dash for the same place, NEW for a place not on the chart before,
// nothing when there is nothing to compare with. It is ink-muted, NEW in ink:
// never amber, which means what is playing. In a row (column) it is as wide
// for every row, so the art lines up; on a tile's or the lead's rank line and
// in the genre run it is as wide as it is.
func moveCell(m services.ReplayMove, column bool) {
	box := ui.Row().Key("move").Style(s.NoShrink(true), s.Align(s.Center), s.Gap(4)).AccessHidden(true)
	if column {
		box.Style(s.Width(moveW))
	}
	box.Children(func() {
		muted := theme.C("ink-muted")
		switch m.Kind {
		case services.ReplayMoveUp, services.ReplayMoveDown:
			triangle(m.Kind == services.ReplayMoveUp, muted)
			theme.Figures(i18n.FormatNumber(float64(m.By)), "meta").Style(s.TextColor(muted), s.SingleLine(true))
		case services.ReplayMoveSame:
			theme.Text("–", "meta").Style(s.TextColor(muted), s.SingleLine(true))
		case services.ReplayMoveNew:
			theme.Text(i18n.TC("movement", "NEW"), "meta").Style(s.FontWeight(600), s.TextColor(theme.C("ink")), s.SingleLine(true))
		}
	})
}

// triangle is the movement's arrow: drawn, since the grotesque has no ▲ or ▼
// and a fallback face would differ from one system to the next.
func triangle(up bool, col s.Color) {
	const w, h = 8, 7
	ui.Box().Key("arrow").Style(s.Width(w), s.Height(h), s.NoShrink(true)).Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
		var path ui.Path
		if up {
			path.MoveTo(r.X, r.Y+r.H).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X+r.W/2, r.Y).Close()
		} else {
			path.MoveTo(r.X, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W/2, r.Y+r.H).Close()
		}
		p.FillPath(&path, col)
	})
}

// tileArtFor is a tile's cover in a column colW wide: the column less the
// plate, in whole DIPs, so Go serves the exact box.
func tileArtFor(colW float32) float32 {
	return max(rowArt, float32(math.Floor(float64(colW)))-2*tilePad)
}

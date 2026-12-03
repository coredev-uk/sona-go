package replay

import (
	"math"
	"strconv"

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
	// col and row place it in its list's grid, from 1; span is the rows the
	// lead covers. Zero leaves it to the grid's flow.
	col, row, span int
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

// rowsState is a list of places' selection, keyboard navigation and item
// menu, its width, and what its last frame showed.
type rowsState struct {
	sel   kit.Selection
	nav   kit.GridNav
	menus *kit.ActionMenus
	width kit.WidthTracker
	// cols is how many tiles a row of a grid of cover tiles held last.
	cols int

	// The places shown: an ID per place, and the item's action target where
	// it has one (keys is "" for a place that cannot be selected).
	first   *services.ReplayEntry
	count   int
	ids     []string
	keys    kit.RowKeys
	targets []kit.Item
}

// sync brings the IDs, keys and targets up to date with the places shown;
// they are rebuilt only when the places are another slice.
func (st *rowsState) sync(entries []services.ReplayEntry, p *kit.ItemPlayers) {
	if st.ids != nil && len(entries) == st.count && (len(entries) == 0 || &entries[0] == st.first) {
		return
	}
	st.count, st.first = len(entries), nil
	if len(entries) > 0 {
		st.first = &entries[0]
	}
	st.ids = make([]string, len(entries))
	st.keys = make(kit.RowKeys, len(entries))
	st.targets = make([]kit.Item, len(entries))
	for i := range entries {
		it := &entries[i].Item
		id := it.ID
		if id == "" {
			id = it.URL
		}
		if id == "" {
			id = entries[i].Genre
		}
		st.ids[i] = strconv.Itoa(i) + ":" + it.Kind + ":" + id
		if t, ok := kit.ActionItemOf(*it, p); ok {
			st.targets[i], st.keys[i] = t, st.ids[i]
		}
	}
}

func (st *rowsState) itemAt(i int) (kit.Item, bool) {
	if i < 0 || i >= len(st.keys) || st.keys[i] == "" {
		return kit.Item{}, false
	}
	return st.targets[i], true
}

// list is a chart's places as one list in rank order, whatever its shape on
// screen: one Tab stop; the arrow keys, Home and End move between places
// (Up and Down by a row of a grid of cover tiles, by one place elsewhere,
// Left and Right by one place); Enter opens, Space plays, Shift+F10 or the
// Menu key opens a place's menu. Places select, open their menu on a
// right-click and drag like Home's rows. root is the list's element (a grid
// set up by the chart), kind the chart's; cols is how many tiles a row of the grid holds, 1 for
// a list read place by place; set says how place i is set.
func (r *replay) list(c *ui.Context, rs *rowsState, root ui.Element, kind, title string, shown []services.ReplayEntry, cols int, ctx kit.ItemsCtx, set func(i int) placeOpts) {
	kit.MenusIn(&rs.menus, r.env.Actions, &rs.sel)
	root.Role(ui.RoleList).Label(title).Description(i18n.T("Enter opens, Space plays, Shift+F10 shows more actions."))
	root.Children(func() {
		rs.sync(shown, ctx.Players)
		rs.sel.Hold = func() bool { return rs.menus.IsOpen() || kit.ConfirmPending() }
		rs.sel.Rows(rs.keys, rs.itemAt)
		rs.nav.Count, rs.nav.Columns, rs.nav.Page, rs.nav.Ends, rs.nav.ScrollTo = len(shown), cols, 0, true, nil
		if f := rs.nav.Focus(); f >= len(shown) {
			rs.nav.SetFocus(max(0, len(shown)-1)) // the roving stop stays on a place
		}
		for i := range shown {
			r.place(c, rs, kind, shown[i], i, ctx, set(i))
		}
		rs.nav.Tick(c)
		rs.sel.OutsidePress(root)
		rs.menus.Popup(c)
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
// play and more controls over the art and at the end.
func (r *replay) place(c *ui.Context, st *rowsState, kind string, e services.ReplayEntry, i int, ctx kit.ItemsCtx, o placeOpts) {
	tk := theme.Current()
	it := e.Item
	key := st.keys[i]
	selectable := key != ""
	selected := selectable && st.sel.Selected(key)
	withheld := ctx.Restricted && it.Explicit
	link := kit.ItemLink(it)
	canOpen := r.opens(link)
	playable := ctx.Players.CanPlay(it) && !withheld
	// A station with no page plays when it is opened: the name is that
	// button, and the cover's play mark is not a second control.
	direct := playable && kit.PlaysWhenOpened(it, ctx.Players)
	web := kit.OpensInBrowser(it, ctx.Players)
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
	target := kit.ActionTarget{Item: st.targets[i], Name: name, Key: key}
	menu := selectable && st.menus.HasMenu(st.targets[i])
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

	_, src := kit.DragItem(c, kit.DragOpts{
		Key: st.ids[i], Scope: st, Index: i, Art: r.env.Art, Row: !stacked,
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
			w.Shrink(0).MinWidth(0).Role(ui.RoleListItem)
			if isRow {
				w.Height(h)
			}
			if o.col > 0 {
				w.ColumnStart(o.col)
			}
			if o.row > 0 {
				w.RowStart(o.row)
			}
			if o.span > 1 {
				w.RowSpan(o.span).AlignSelf(ui.Start)
			}
			if selectable {
				w.Checked(selected)
			}
			if withheld {
				w.Opacity(0.5).Tooltip(i18n.T("Explicit content is restricted on this account"))
			}
			bg := hoverBg.Alpha(0)
			switch {
			case selected:
				bg = theme.C("ink").Alpha(0.12)
			case w.Hovered():
				bg = hoverBg
			}
			if !selected && !theme.ReducedMotion() {
				m := tk.Motion["press"]
				bg = w.AnimateColor("replay.bg", bg, ui.Animation{Duration: m.Duration, Ease: m.Ease})
			}
			rad := tk.Radius["md"]
			w.Draw(func(p *ui.Painter, rc ui.Rect) {
				if bg.A > 0 {
					p.Fill(rc, bg, rad)
				}
				if o.rule {
					p.Fill(ui.Rect{X: rc.X + rowPadX, Y: rc.Y + rc.H - 1, W: rc.W - 2*rowPadX, H: 1}, rule, 0)
				}
			})
		},
		Source: func(s ui.Element) {
			switch {
			case isRow:
				s.PaddingX(rowPadX).Gap(rowGap)
			case stacked:
				s.Padding(pad).Gap(8)
			default: // the lead beside its words
				s.Padding(pad).Gap(20).AlignItems(ui.End)
			}
			s.Radius(tk.Radius["md"]).Label(name)
			// A button or a link is read as one piece: the rank, the line
			// under the name, the movement and the value are its description.
			s.Description(spoken)
			switch {
			case direct:
				s.Role(ui.RoleButton).Label(kit.StationLabel(it, ctx))
			case web:
				s.Role(ui.RoleLink).Label(kit.WebCueLabel(name))
			case link != "" && canOpen:
				s.Role(ui.RoleLink)
			case link != "":
				s.Role(ui.RoleGroup) // its page is not served: nothing to press
			default:
				s.Role(ui.RoleButton)
			}
			if i == st.nav.Focus() {
				s.Focusable()
			}
		},
		After: func(w, src ui.Element) {
			// The play control and the more button are elements of their own,
			// beside the opener (a button or a link is a leaf for assistive
			// technology): both are built at rest, hidden. The pointer and
			// Tab ignore them (the list is one stop; Space plays, Shift+F10
			// opens the menu), assistive technology finds and presses them.
			hover := w.Hovered()
			hot := hover || src.FocusWithin()
			if playable && !direct {
				label := i18n.T("Play {name}", "name", name)
				var play ui.Element
				if isRow {
					// A row's cover takes the wash and the triangle.
					play = ui.ButtonBase(c.Key("play")).Absolute().Left(artX).Top(artY).Size(size, size).Center().Radius(radius).
						Background(kit.ArtworkWash(false)).Label(label)
					play.Children(func() {
						kit.PlayGlyph(c, 16, theme.GlyphOpts{Color: theme.C("ink")})
					})
					kit.Fade(play, hover)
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
					play = kit.PlayButton(c.Key("play"), label, disc).Absolute().Left(x).Top(y)
					kit.Fade(play, hot)
				}
				play.IgnoreInput(!hover)
				if play.Clicked() {
					ctx.Players.PlayItem(it)
				}
			}
			if menu {
				more := st.menus.Trigger(c.Key("more"), src, target, kit.TriggerOpts{Visible: hot, Select: &st.sel, Index: i}).Absolute()
				switch {
				case isRow:
					more.Right(rowPadX).Top((h - moreBtn) / 2)
				case o.shape == shapeTile:
					more.Left(artX + size - moreBtn - 6).Top(artY + 6)
				default:
					more.Right(pad).Top(pad)
				}
			}
		},
	}, func(w, src ui.Element) {
		hot := w.Hovered() || src.FocusWithin()
		underline := w.Hovered() && canOpen
		if isRow {
			rankCell(c, e.Rank)
			moveCell(c, e.Move, true)
		}
		ui.Box(c.Key("art")).Size(size, size).Shrink(0).Children(func() {
			kit.Artwork(c, r.env.Art, art, size, kit.ArtOpts{Round: round, Edge: !isRow && !round})
			if direct {
				disc := size
				if !isRow {
					disc = tileDisc
				}
				mark := ui.Row(c.Key("mark")).Absolute().Left((size-disc)/2).Top((size-disc)/2).Size(disc, disc).Center().
					Background(kit.ArtworkWash(false)).IgnoreInput(true)
				if isRow {
					mark.Radius(radius)
				} else {
					mark.Radius(tk.Radius["full"])
				}
				kit.Fade(mark, hot)
				mark.Children(func() {
					icon := "play"
					if kit.StationPlaying(it, ctx) {
						icon = "pause"
					}
					theme.Glyph(c, icon, 16, theme.GlyphOpts{Color: theme.C("ink"), Filled: true})
				})
			}
		})
		switch o.shape {
		case shapeRow, shapeCompact:
			ui.Column(c.Key("text")).Grow(1).MinWidth(0).Children(func() {
				nameLine(c, it, name, "label", web, underline, 1)
				if subtitle != "" {
					theme.Text(c, subtitle, "sub").TextColor(theme.C("ink-muted")).SingleLine().TextAlign(ui.Start).Tooltip(subtitle)
				}
			})
			valueCell(c, valueText(e))
			if menu {
				ui.Box(c.Key("more-room")).Size(moreBtn, moreBtn).Shrink(0).IgnoreInput(true) // where the more button sits
			}
		case shapeTile:
			ui.Column(c.Key("text")).Width(size).MinWidth(0).Children(func() {
				rankLine(c, e, "meta")
				nameLine(c, it, name, "label", web, underline, 1).Margin(2, 0, 0, 0)
				if subtitle != "" {
					theme.Text(c, subtitle, "sub").TextColor(theme.C("ink-muted")).SingleLine().TextAlign(ui.Start).Tooltip(subtitle)
				}
				if v := valueText(e); v != "" {
					theme.Figures(c, v, "meta").TextColor(theme.C("ink-muted")).SingleLine().Margin(2, 0, 0, 0)
				}
			})
		case shapeLead:
			words := ui.Column(c.Key("text")).MinWidth(0)
			if o.wide {
				words.Width(size).Margin(4, 0, 0, 0)
			} else {
				words.Grow(1).Basis(0).Padding(0, 0, 4, 0)
			}
			words.Children(func() {
				rankLine(c, e, "sub")
				nameLine(c, it, name, "title", web, underline, 2).Margin(4, 0, 0, 0)
				if v := valueSpoken(e); v != "" {
					theme.Text(c, v, "heading").FontWeight(500).TextColor(theme.C("ink-muted")).SingleLine().Margin(4, 0, 0, 0)
				}
			})
		}
	})

	st.nav.Claim(src, i)
	if clicked, again := kit.ClickRun(src); clicked {
		mods := kit.ModsOf(src.ClickModifiers())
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
	}
	if src.Focused() {
		switch {
		case st.nav.Keys(src, i, &st.sel):
		case st.nav.Columns == 1 && st.sideways(src, i):
		case st.sel.Keys(src, i):
		case src.Shortcut(0, ui.KeySpace):
			if playable {
				ctx.Players.PlayItem(it)
			}
		case src.Shortcut(0, ui.KeyEnter):
			r.openItem(it, ctx)
		}
	}
}

// nameLine is a place's name in style, with the explicit mark and the web
// cue after it: clipped to lines, with the full name as its tooltip, and
// underlined while the pointer is on a place that opens.
func nameLine(c *ui.Context, it services.Item, name, style string, web, underline bool, lines int) ui.Element {
	row := ui.Row(c.Key("name")).Gap(4).AlignItems(ui.Center).MinWidth(0)
	row.Children(func() {
		t := theme.Text(c, name, style).TextColor(theme.C("ink")).Shrink(1).MinWidth(0).TextAlign(ui.Start).Tooltip(name)
		if lines > 1 {
			t.MaxLines(lines)
		} else {
			t.SingleLine()
		}
		if underline {
			t.Underline()
		}
		if it.Explicit {
			kit.ExplicitMark(c.Key("explicit"))
		}
		if web {
			kit.WebCue(c)
		}
	})
	return row
}

// rankLine is the rank and the movement on one line, over a tile's or the
// lead's name: the rank in the ink tier, tabular.
func rankLine(c *ui.Context, e services.ReplayEntry, style string) {
	ui.Row(c.Key("rank")).Gap(8).AlignItems(ui.Center).Role(ui.RoleNone).Children(func() {
		theme.Figures(c, i18n.FormatNumber(float64(e.Rank)), style).FontWeight(600).TextColor(theme.C("ink")).SingleLine()
		moveCell(c, e.Move, false)
	})
}

// sideways moves the focus with Left and Right in a list read place by place,
// as Up and Down do (the kit's grid navigation leaves them to the columns).
func (st *rowsState) sideways(src ui.Element, i int) bool {
	for _, shift := range [...]bool{false, true} {
		mods := ui.Modifiers(0)
		if shift {
			mods = ui.Shift
		}
		d := 0
		switch {
		case src.Shortcut(mods, ui.KeyLeft):
			d = -1
		case src.Shortcut(mods, ui.KeyRight):
			d = 1
		default:
			continue
		}
		if to := i + d; to >= 0 && to < st.nav.Count {
			st.nav.Want(to)
			st.sel.ArrowTo(to, shift)
		}
		return true
	}
	return false
}

// genreRun is the genre chart: a genre has no art, no page and no menu, so
// its places are a run of text in rank order ("1 ▲3 Pop 6,400 min"),
// wrapping, and the list is not a Tab stop.
func (r *replay) genreRun(c *ui.Context, shown []services.ReplayEntry, title string) {
	ui.Row(c.Key("genres")).Wrap().GapX(genreGapX).GapY(genreGapY).AlignItems(ui.Center).Role(ui.RoleList).Label(title).Children(func() {
		for i, e := range shown {
			spoken := i18n.Meta(i18n.T("Number {rank}", "rank", i18n.FormatNumber(float64(e.Rank))), moveSpoken(e.Move), valueSpoken(e))
			ui.Row(c.Key("genre." + strconv.Itoa(i))).Shrink(0).Gap(8).AlignItems(ui.Center).
				Role(ui.RoleListItem).Label(e.Genre).Description(spoken).Children(func() {
				theme.Figures(c, i18n.FormatNumber(float64(e.Rank)), "sub").FontWeight(600).TextColor(theme.C("ink")).SingleLine().Role(ui.RoleNone)
				moveCell(c, e.Move, false)
				theme.Text(c, e.Genre, "label").TextColor(theme.C("ink")).SingleLine().Role(ui.RoleNone)
				if v := valueText(e); v != "" {
					theme.Figures(c, v, "sub").TextColor(theme.C("ink-muted")).SingleLine().Role(ui.RoleNone)
				}
			})
		}
	})
}

// The genre run's gaps: generous across, so each genre reads as one entry,
// and a line apart down.
const (
	genreGapX = 40
	genreGapY = 12
)

// rankCell is the place, in tabular figures, right-aligned.
func rankCell(c *ui.Context, rank int) {
	theme.Figures(c, i18n.FormatNumber(float64(rank)), "sub").TextColor(theme.C("ink-muted")).
		Width(rankW).TextAlign(ui.End).SingleLine().Shrink(0)
}

// valueCell is what the place was played for, at the row's end.
func valueCell(c *ui.Context, value string) {
	if value == "" {
		ui.Box(c.Key("value")).Size(valueW, 1).Shrink(0)
		return
	}
	theme.Figures(c, value, "sub").TextColor(theme.C("ink-muted")).
		Width(valueW).TextAlign(ui.End).SingleLine().Shrink(0)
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
func moveCell(c *ui.Context, m services.ReplayMove, column bool) {
	box := ui.Row(c.Key("move")).Shrink(0).AlignItems(ui.Center).Gap(4).AccessHidden(true)
	if column {
		box.Width(moveW)
	}
	box.Children(func() {
		muted := theme.C("ink-muted")
		switch m.Kind {
		case services.ReplayMoveUp, services.ReplayMoveDown:
			triangle(c, m.Kind == services.ReplayMoveUp, muted)
			theme.Figures(c, i18n.FormatNumber(float64(m.By)), "meta").TextColor(muted).SingleLine()
		case services.ReplayMoveSame:
			theme.Text(c, "–", "meta").TextColor(muted).SingleLine()
		case services.ReplayMoveNew:
			theme.Text(c, i18n.TC("movement", "NEW"), "meta").FontWeight(600).TextColor(theme.C("ink")).SingleLine()
		}
	})
}

// triangle is the movement's arrow: drawn, since the grotesque has no ▲ or ▼
// and a fallback face would differ from one system to the next.
func triangle(c *ui.Context, up bool, col ui.Color) {
	const w, h = 8, 7
	ui.Box(c.Key("arrow")).Size(w, h).Shrink(0).Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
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

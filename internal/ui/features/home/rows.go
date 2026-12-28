package home

import (
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of the item rows (v0.2.0's ItemRows), in DIPs.
const (
	rowMin  = 264 // the smallest column
	rowH    = 56  // h-14
	rowArt  = 40
	rowPadX = 8
	rowGap  = 12
	rowGapX = kit.TileGapX
	// rowInline is the column width from which an inline row (a running
	// order) sets its reason beside its name instead of under it.
	rowInline = 480
	// tilePad is the plate around a tile's cover and text.
	tilePad = 6
	// tileDisc is the play disc over a tile's cover.
	tileDisc = 40
)

// rowsState is the state of one ItemRows list: its selection and menu, its
// keyboard navigation and how many columns it laid out.
type rowsState struct {
	sel   kit.Selection
	nav   kit.GridNav
	menus *kit.ActionMenus
	width kit.WidthTracker

	ver  store.Version
	cols int

	// The rows shown, for the selection and the drags: an ID per row, and
	// the item's action target where it has one (keys is "" for a row that
	// cannot be selected).
	keys    kit.RowKeys
	targets []kit.Item
}

// Columns is how many columns the list fitted at its last layout (0 before
// the first). It is followed.
func (st *rowsState) Columns() int {
	st.ver.Track()
	return st.cols
}

func (st *rowsState) setColumns(n int) {
	if st.cols != n {
		st.cols = n
		st.ver.Bump()
	}
}

// rowsOpts are the options of itemRows.
type rowsOpts struct {
	// Label names the grid for assistive technology.
	Label string
	// Rows shown until Open.
	Rows int
	// Open shows every item while it returns true (followed); nil: never.
	Open func() bool
	// Min is the smallest column width (rowMin).
	Min float32
	// OnColumns reports the columns that fit, when they change.
	OnColumns func(cols int)
	// OnBackdrop: the rows sit on a cover's backdrop, where a hover tints
	// with ink, not the opaque --hover fill.
	OnBackdrop bool
	// Inline sets a row's name and Apple's reason side by side, in two
	// columns of one width, once the column is rowInline wide: a ledger line.
	Inline bool
	// Cols forces the column count (a running order is one column); zero
	// fits as many as the width allows.
	Cols int
	// Rules draws a hairline under every row, a ledger.
	Rules bool
	// Tile sets each item as a cover tile (the cover as wide as its column,
	// the name and the line under it) in place of a row: a strip. The list
	// is still one Tab stop with the same keys.
	Tile bool
}

// rowItem is one row: its place, its item and what the selection knows of it.
type rowItem struct {
	i      int
	it     services.Item
	id     string
	key    string
	target kit.Item
}

// rowLayout is what a row follows of its list's width: the column's width and
// the width of a tile's cover.
type rowLayout struct {
	colW *ui.Memo[float32]
	art  *ui.Memo[float32]
}

func (st *rowsState) itemAt(i int) (kit.Item, bool) {
	if i < 0 || i >= len(st.keys) || st.keys[i] == "" {
		return kit.Item{}, false
	}
	return st.targets[i], true
}

// itemRows is albums, playlists and stations as compact rows (40 DIP art,
// title, Apple's reason and the artist or curator) in as many columns as fit,
// reading across (v0.2.0's ItemRows). One Tab stop: the arrow keys, Home and
// End move between rows, Enter opens, Space plays, Shift+F10 or the Menu key
// opens the row's menu. Rows select, open their menu on a right-click and
// drag like cover tiles. items is read in a binding: the rows follow it.
func (h *home) itemRows(st *rowsState, items func() []services.Item, ctx kit.ItemsCtx, o rowsOpts) {
	kit.MenusIn(&st.menus, h.env.Actions, &st.sel)
	if o.Min == 0 {
		o.Min = rowMin
	}
	open := o.Open
	if open == nil {
		open = func() bool { return false }
	}
	hint := i18n.T("Enter opens, Space plays, Shift+F10 shows more actions.")
	root := ui.Box().Key("rows." + o.Label).Style(s.GapX(rowGapX)).Role(ui.RoleList).Label(o.Label).Description(hint)
	// The art, not the plate behind it, sits on the page's edges.
	bleed := float32(rowPadX)
	if o.Tile {
		bleed = tilePad
	}
	root.Style(s.Margin(0, -bleed, 0, -bleed))
	width := st.width.Track(root)
	// The first frame measures (no columns, no rows); the next makes the rows.
	cols := ui.NewMemo(func() int {
		w := width()
		if w <= 0 {
			return 0
		}
		c, _ := kit.CoverColumns(w, o.Min)
		if o.Cols > 0 {
			c = o.Cols
		}
		return c
	})
	root.Style(s.Columns(func() s.TrackList { return s.Repeat(max(1, cols.Get()), s.Fr(1)) }))
	lay := rowLayout{
		colW: ui.NewMemo(func() float32 {
			c := cols.Get()
			if c <= 0 {
				return 0
			}
			return (width() - float32(c-1)*rowGapX) / float32(c)
		}),
	}
	// A tile's cover is its column less the plate.
	lay.art = ui.NewMemo(func() float32 {
		return max(rowArt, float32(math.Floor(float64(lay.colW.Get())))-2*tilePad)
	})
	shown := ui.NewMemoFunc(func() []rowItem {
		list, c := items(), cols.Get()
		n := 0
		if c > 0 {
			n = len(list)
			if !open() {
				n = min(n, c*o.Rows)
			}
		}
		out := make([]rowItem, n)
		st.keys, st.targets = make(kit.RowKeys, n), make([]kit.Item, n)
		for i := range out {
			it := &list[i]
			id := it.ID
			if id == "" {
				id = it.URL
			}
			out[i] = rowItem{i: i, it: *it, id: strconv.Itoa(i) + ":" + it.Kind + ":" + id}
			if t, ok := kit.ActionItemOf(*it, ctx.Players); ok {
				out[i].target, out[i].key = t, out[i].id
				st.targets[i], st.keys[i] = t, out[i].id
			}
		}
		st.sel.Hold = func() bool { return st.menus.IsOpen() || kit.ConfirmPending() }
		st.sel.Rows(st.keys, st.itemAt)
		st.nav.Count, st.nav.Columns, st.nav.Page, st.nav.Ends, st.nav.ScrollTo = n, max(1, c), 0, true, nil
		return out
	}, nil)
	ui.Watch(cols.Get, func(c, _ int) {
		st.setColumns(c)
		if c > 0 && o.OnColumns != nil {
			o.OnColumns(c)
		}
	})
	// The roving stop stays on a row.
	ui.Watch(func() int {
		if n := len(shown.Get()); n > 0 && st.nav.Focus() >= n {
			return n - 1
		}
		return -1
	}, func(to, _ int) {
		if to >= 0 {
			st.nav.SetFocus(to)
		}
	})
	root.Children(func() {
		ui.For(shown, func(r rowItem) string { return r.id }, func(r rowItem) { h.itemRow(st, ctx, o, lay, r) })
		st.sel.OutsidePress(root)
		st.menus.Popup()
	})
}

// itemRow is one row.
func (h *home) itemRow(st *rowsState, ctx kit.ItemsCtx, o rowsOpts, lay rowLayout, r rowItem) {
	c := ui.Current()
	tk := theme.Current()
	i, it, key := r.i, r.it, r.key
	selectable := key != ""
	withheld := ctx.Restricted && it.Explicit
	link := kit.ItemLink(it)
	canOpen := h.opens(link)
	playable := ctx.Players.CanPlay(it) && !withheld
	// A station with no page plays when it is opened: the name is that
	// button, and the cover's play mark is not a second control.
	direct := playable && kit.PlaysWhenOpened(it, ctx.Players)
	web := kit.OpensInBrowser(it, ctx.Players)
	round := kit.ItemRound(it)
	subtitle := kit.ItemSubtitle(it)
	name := it.Name
	art := it.Art.Small
	if art == "" {
		art = it.Art.Medium
	}
	target := kit.ActionTarget{Item: r.target, Name: name, Key: key}
	// Whether the item has a menu is asked once, as the row is made.
	menu := selectable && ui.Untrack(func() bool { return st.menus.HasMenu(r.target) })
	ink := theme.C("ink")
	hoverBg := theme.C("hover")
	if o.OnBackdrop {
		hoverBg = ink.Alpha(0.06)
	}
	radius := tk.Radius["sm"]
	if round {
		radius = tk.Radius["full"]
	}
	if o.Tile && it.Art.Medium != "" {
		art = it.Art.Medium
	}
	rule := kit.Hairline()
	at := func() int { return i }
	inline := ui.NewMemo(func() bool { return o.Inline && lay.colW.Get() >= rowInline && subtitle != "" })
	// A tile's play disc and mark sit at the middle of its cover.
	middle := func(disc, within float32) func() float32 {
		return func() float32 { return within + (lay.art.Get()-disc)/2 }
	}

	var hovered func() bool
	_, src := kit.DragItem(kit.DragOpts{
		Key: r.id, Scope: st, Art: h.env.Art, Row: !o.Tile,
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
			w.Group().Style(s.NoShrink(true), s.MinWidth(0), s.Radius(tk.Radius["md"])).Role(ui.RoleListItem)
			hovered = kit.RowHover(w)
			if !o.Tile {
				w.Style(s.Height(rowH))
			}
			if selectable {
				w.Checked(func() bool { return st.sel.Selected(key) })
				w.Style(s.Dynamic(func() s.Attr {
					if st.sel.Selected(key) {
						return s.Background(ink.Alpha(0.12))
					}
					return s.Of(s.Background(hoverBg.Alpha(0)), s.Hover(s.Background(hoverBg)))
				}))
			} else {
				w.Style(s.Background(hoverBg.Alpha(0)), s.Hover(s.Background(hoverBg)))
			}
			theme.Fade(w, "press")
			if withheld {
				w.Style(s.Opacity(0.5)).Tooltip(i18n.T("Explicit content is restricted on this account"))
			}
			if o.Rules {
				w.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(ui.Rect{X: r.X + rowPadX, Y: r.Y + r.H - 1, W: r.W - 2*rowPadX, H: 1}, rule, 0)
				})
			}
		},
		Source: func(e ui.Element) {
			if o.Tile {
				e.Style(s.Padding(tilePad), s.Gap(8), s.Radius(tk.Radius["md"])).Label(name)
			} else {
				e.Style(s.PaddingX(rowPadX), s.Gap(rowGap), s.Radius(tk.Radius["md"])).Label(name)
			}
			if subtitle != "" {
				// A button or a link is read as one piece: the line under
				// the name is its description.
				e.Description(subtitle)
			}
			switch {
			case direct:
				e.Role(ui.RoleButton).Label(func() string { return kit.StationLabel(it, ctx) })
			case web:
				e.Role(ui.RoleLink).Label(kit.WebCueLabel(name))
			case link != "" && canOpen:
				e.Role(ui.RoleLink)
			case link != "":
				e.Role(ui.RoleGroup) // its page is not served: nothing to press
			default:
				e.Role(ui.RoleButton)
			}
		},
		After: func(w, src ui.Element) {
			// The play control and the more button are elements of their own,
			// beside the opener: a button or a link is a leaf for assistive
			// technology, so inside it they would not be on its tree. Both
			// are built at rest, hidden: the pointer and Tab ignore them (the
			// row is the list's one stop; Space plays, Shift+F10 opens the
			// menu), assistive technology finds and presses them.
			if playable && !direct {
				play := ui.ButtonBase().Key("play").Style(s.Position(s.Absolute), s.Left(rowPadX), s.Top((rowH-rowArt)/2), s.Width(rowArt), s.Height(rowArt),
					s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Background(kit.ArtworkWash(false))).
					Label(i18n.T("Play {name}", "name", name)).IgnoreInput(func() bool { return !hovered() })
				if o.Tile {
					// A disc at the middle of the cover.
					play.Style(s.Left(middle(tileDisc, tilePad)), s.Top(middle(tileDisc, tilePad)), s.Width(tileDisc), s.Height(tileDisc), s.Radius(tk.Radius["full"]))
				}
				kit.Fade(play, hovered)
				play.Children(func() {
					kit.PlayGlyph(16, theme.GlyphOpts{Color: ink})
				})
				play.OnClick(func() {
					ctx.Players.PlayItem(it)
				})
			}
			if menu {
				more := st.menus.Trigger(src, target, kit.TriggerOpts{
					Visible: func() bool { return hovered() || src.FocusWithin() }, Select: &st.sel, Index: at,
				})
				more.Style(s.Position(s.Absolute), s.Right(rowPadX), s.Top((rowH-24)/2))
				if o.Tile {
					more.Style(s.Right(tilePad+6), s.Top(tilePad+6))
				}
			}
		},
	}, func(w, _ ui.Element) {
		hot := func() bool { return hovered() || w.FocusWithin() }
		artBox := ui.Box().Key("art").Style(s.NoShrink(true))
		if o.Tile {
			artBox.Style(s.Width(lay.art.Get), s.Height(lay.art.Get))
		} else {
			artBox.Style(s.Width(rowArt), s.Height(rowArt))
		}
		artBox.Children(func() {
			if o.Tile {
				ui.DynamicOn(lay.art.Get, func(size float32) { kit.Artwork(h.env.Art, art, size, kit.ArtOpts{Round: round}) })
			} else {
				kit.Artwork(h.env.Art, art, rowArt, kit.ArtOpts{Round: round})
			}
			if direct {
				// A station with no page plays when it is opened: the mark is
				// the name's button, not a second control.
				mark := ui.Row().Key("mark").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(rowArt), s.Height(rowArt),
					s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Background(kit.ArtworkWash(false))).IgnoreInput(true)
				if o.Tile {
					mark.Style(s.Left(middle(tileDisc, 0)), s.Top(middle(tileDisc, 0)), s.Width(tileDisc), s.Height(tileDisc), s.Radius(tk.Radius["full"]))
				}
				kit.Fade(mark, hot)
				mark.Children(func() {
					ui.Dynamic(func() {
						icon := "play"
						if kit.StationPlaying(it, ctx) {
							icon = "pause"
						}
						theme.Glyph(icon, 16, theme.GlyphOpts{Color: ink, Filled: true})
					})
				})
			}
		})
		textBox := ui.Column().Key("text").Style(s.Grow(1), s.MinWidth(0))
		// An inline row wide enough is a ledger line: the name and Apple's
		// reason side by side, in two columns of one width.
		textBox.Style(s.Dynamic(func() s.Attr {
			if inline.Get() {
				return s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(rowGap))
			}
			return s.Attr{}
		}))
		textBox.Children(func() {
			nameRow := ui.Row().Key("name").Style(s.Gap(4), s.Align(s.Center), s.MinWidth(0), s.When(inline.Get, s.Grow(1), s.Basis(0)))
			nameRow.Children(func() {
				label := tk.Type["label"]
				t := ui.Text(name).Style(s.FontSize(tk.Type["ui"].Size), s.FixedLineHeight(tk.Type["ui"].LineHeight), s.FontWeight(s.Weight(int(label.Weight))),
					s.TextColor(ink), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.TextAlign(s.Start)).Tooltip(name) // clipped: the full name
				if canOpen {
					t.Style(s.GroupHover(s.Underline(true)))
				}
				if it.Explicit {
					kit.ExplicitMark()
				}
				if web {
					kit.WebCue()
				}
			})
			if subtitle != "" {
				theme.Text(subtitle, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start),
					s.When(inline.Get, s.Grow(1), s.Basis(0), s.MinWidth(0))).Tooltip(subtitle)
			}
		})
		if menu && !o.Tile {
			ui.Box().Key("more-room").Style(s.Width(24), s.Height(24), s.NoShrink(true)).IgnoreInput(true) // where the more button sits
		}
	})

	st.nav.Claim(src, at)
	kit.ClickRun(src, func(again bool) {
		mods := kit.ModsOf(c.Modifiers())
		switch {
		case mods.Range || mods.Toggle:
			if selectable {
				st.sel.Click(i, mods)
			}
		case !again:
			h.open(it, ctx)
		}
	})
	st.nav.Keys(src, at, &st.sel)
	st.sideways(src, at)
	st.sel.Keys(src, at)
	src.OnShortcut(0, ui.KeySpace, func() {
		if src.Focused() && playable {
			ctx.Players.PlayItem(it)
		}
	})
	src.OnShortcut(0, ui.KeyEnter, func() {
		if src.Focused() {
			h.open(it, ctx)
		}
	})
}

// sideways moves the focus with Left and Right in a list of one column, where
// v0.2.0's rows moved by one with them as with Up and Down (the kit's grid
// navigation leaves them to the columns).
func (st *rowsState) sideways(src ui.Element, at func() int) {
	src.OnKey(func(ev ui.KeyEvent) bool {
		if !src.Focused() || st.cols != 1 {
			return false
		}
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
		if to := at() + d; to >= 0 && to < st.nav.Count {
			st.nav.Want(to)
			st.sel.ArrowTo(to, shift)
		}
		return true
	})
}

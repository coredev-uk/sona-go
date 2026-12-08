package kit

import (
	"context"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// SelectionScope is the enclosing list's selection (collections' Selection
// implements it): when the item with this key is one of several selected,
// the menu acts on all of them (the `targets[]` form).
type SelectionScope interface {
	// GroupWith returns the selected items in list order and their
	// positions when key is one of two or more selected rows; ok is false
	// when the row is alone or outside the selection.
	GroupWith(key string) (items []Item, indices []int, ok bool)
}

// ActionTarget is the row or tile a menu belongs to.
type ActionTarget struct {
	Item Item
	// Name is the item's name for the trigger's accessible name: "More for
	// Airbag".
	Name string
	// Container is the collection the item is listed in (a playlist's
	// tracks); Index is filled in by the menu for bulk runs.
	Container *ActionContainer
	// Key is the item's key in the enclosing selection ("" for none).
	Key string
}

// TriggerOpts shapes Trigger.
type TriggerOpts struct {
	// Header makes the trigger an always-visible outline icon button (a
	// collection header's action row); otherwise it is a quiet ghost button
	// that shows while Visible.
	Header bool
	// Visible says the row is hovered (RowHover); it is read as it changes.
	// The trigger is shown while the row has the focus within or its menu is
	// open as well.
	Visible func() bool
	// Select is the enclosing list's selection (nil for an item outside a
	// list): a right-click on an item outside the selection selects it alone
	// first, so the menu acts on it and not on the selection. Index is the
	// item's place in that list.
	Select *Selection
	// Index gives the item's place in that list, read as a menu opens (a row
	// whose list is sorted again changes it); nil is 0.
	Index func() int
}

// ActionMenus is the "more" menu of a list's rows and tiles (v0.2.0's
// ActionMenu, ItemActionMenu and ContextActionMenu): every registered
// action for the target, grouped and ordered by the registry, with the
// menu data (ratings) read when the menu opens, not per row. A row in a
// multi-selection lists the bulk actions for the whole selection instead,
// under a muted "<what> selected" label.
//
// One ActionMenus serves a whole list or page; only one menu is open at a
// time. Per row call Trigger (the button; it draws its own menu), which also
// wires the row it is given to open the same menu on a right-click, Shift+F10
// or the Menu key, at a point: a "More" button always comes with the
// right-click, because the row is Trigger's argument. Call Popup once after
// the rows to draw point menus. Row alone wires an item with no button (a
// surface with no room for one). Everything runs on the main thread.
type ActionMenus struct {
	reg  *ActionRegistry
	sel  SelectionScope
	menu Menu
	cur  openMenu
	// Navigate, when set, opens the pages of the menu's actions instead of the
	// registry's navigator (a surface that covers the page closes first).
	Navigate func(path string)
	// Before, when set, runs just before a chosen action does (a surface that
	// is not the main window brings it back for an action that needs it).
	Before func(d *ActionDef)
	// ver is what the menu's items and OpenKey follow: it changes as a menu
	// opens and as its data loads.
	ver store.Version
}

type overlaysLoaded struct {
	id string
	v  any
}

// openMenu is what the menu captured when it opened: the selection is
// taken then, not as it changes under an open menu.
type openMenu struct {
	target  ActionTarget
	items   []Item
	bulk    bool
	indices []int
	loaded  map[string]any
	// results carries loaded menu data from the goroutines; the main thread
	// alone writes loaded, from it (the Poster only asks for a frame, so a
	// synchronous test Poster cannot race the map).
	results chan overlaysLoaded
	cancel  context.CancelFunc
	// anchored: opened from its trigger rather than at a point.
	anchored bool
}

// NewActionMenus returns the menus of a list. sel may be nil (no bulk
// menus).
func NewActionMenus(reg *ActionRegistry, sel SelectionScope) *ActionMenus {
	return &ActionMenus{reg: reg, sel: sel}
}

// MenusIn returns the menus in *slot, made over reg and sel the first time
// (a page's item menu, made once on its first frame).
func MenusIn(slot **ActionMenus, reg *ActionRegistry, sel SelectionScope) *ActionMenus {
	if *slot == nil {
		*slot = NewActionMenus(reg, sel)
	}
	return *slot
}

// IsOpen reports whether a menu shows. Followed.
func (a *ActionMenus) IsOpen() bool { return a.menu.IsOpen() }

// OpenKey is the selection key of the row whose menu is open ("" when none).
// Followed.
func (a *ActionMenus) OpenKey() string {
	a.ver.Track()
	if !a.menu.IsOpen() {
		return ""
	}
	return a.cur.target.Key
}

// Close closes the open menu.
func (a *ActionMenus) Close() { a.menu.Close(); a.release() }

func (a *ActionMenus) release() {
	if a.cur.cancel != nil {
		a.cur.cancel()
		a.cur.cancel = nil
	}
}

// open captures the selection and starts loading the menu data.
func (a *ActionMenus) open(t ActionTarget, anchored bool) {
	a.release()
	cur := openMenu{target: t, items: []Item{t.Item}, anchored: anchored, loaded: map[string]any{}}
	if a.sel != nil && t.Key != "" {
		if items, idx, ok := a.sel.GroupWith(t.Key); ok && len(items) >= 2 {
			cur.items, cur.indices, cur.bulk = items, idx, true
		}
	}
	a.cur = cur
	a.loadData()
	a.ver.Bump()
}

// actions are the registered actions the open menu lists, unfiltered by
// availability.
func (a *ActionMenus) actions() []*ActionDef {
	if a.cur.bulk {
		return a.reg.BulkFor(a.cur.items)
	}
	return a.reg.For(a.cur.target.Item.Kind)
}

// context is the ActionContext of the open menu with the data loaded so far.
func (a *ActionMenus) context() *ActionContext {
	var ct *ActionContainer
	if c := a.cur.target.Container; c != nil {
		cp := *c
		if a.cur.bulk {
			cp.Indices, cp.Index = make([]int, len(a.cur.indices)), 0
			for i, row := range a.cur.indices {
				cp.Indices[i] = c.place(row)
			}
		}
		ct = &cp
	}
	for drained := false; !drained && a.cur.results != nil; {
		select {
		case r := <-a.cur.results:
			a.cur.loaded[r.id] = r.v
		default:
			drained = true
		}
	}
	ctx := a.reg.Context(a.cur.items, ct, a.cur.loaded)
	if a.Navigate != nil {
		ctx.Navigate = a.Navigate
	}
	return ctx
}

// loadData loads every distinct menu data the open menu's actions read,
// once, off the main thread; the results come back through the registry's
// Poster. Actions sharing a MenuData (by ID) share one load.
func (a *ActionMenus) loadData() {
	seen := map[string]bool{}
	var datas []MenuData
	for _, d := range a.actions() {
		for _, md := range d.Data {
			if !seen[md.ID] {
				seen[md.ID] = true
				datas = append(datas, md)
			}
		}
	}
	if len(datas) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cur.cancel = cancel
	results := make(chan overlaysLoaded, len(datas))
	a.cur.results = results
	items := a.cur.items
	post := a.reg.poster()
	for _, md := range datas {
		go func() {
			v := md.Load(ctx, items)
			if ctx.Err() != nil {
				return
			}
			results <- overlaysLoaded{md.ID, v}
			post(a.ver.Bump) // the menu's items read the result
		}()
	}
}

// menuItems are the rows of the open menu: the actions available for the
// target in group order, a separator between neighbouring non-empty groups.
func (a *ActionMenus) menuItems() []MenuItem {
	a.ver.Track()
	ctx := a.context()
	var out []MenuItem
	if a.cur.bulk {
		out = append(out, MenuItem{
			Key: "selected", Kind: MenuLabel,
			Label: i18n.T("{what} selected", "what", DescribeItems(a.cur.items)),
		})
	}
	var avail []*ActionDef
	for _, d := range a.actions() {
		if !d.refusedBy(ctx) && (d.Available == nil || d.Available(ctx)) {
			avail = append(avail, d)
		}
	}
	for i, sec := range Sections(avail) {
		if i > 0 {
			out = append(out, MenuItem{Key: "sep:" + string(rune('0'+i)), Kind: MenuSeparator})
		}
		for _, d := range sec.Actions {
			it := MenuItem{Key: d.ID, Label: d.Label(ctx), Icon: d.Icon, Run: func() {
				if a.Before != nil {
					a.Before(d)
				}
				d.Run(ctx)
			}}
			if d.Filled != nil {
				it.Filled = d.Filled(ctx)
			}
			if d.Enabled != nil {
				it.Disabled = !d.Enabled(ctx)
			}
			if d.DisabledReason != nil {
				it.Reason = d.DisabledReason(ctx)
			}
			if d.Choices != nil {
				if choices := d.Choices(ctx); len(choices) > 1 {
					it.Kind, it.Run = MenuSub, nil
					it.Sub = a.choiceItems(d, ctx, choices)
				}
			}
			out = append(out, it)
		}
	}
	return out
}

// choiceItems are the rows of an action's submenu: a choice with Sub is a
// submenu of its own, a Rule a separator before its row. Choosing a row
// runs it with ctx, after Before.
func (a *ActionMenus) choiceItems(d *ActionDef, ctx *ActionContext, choices []ActionChoice) []MenuItem {
	icons := slices.ContainsFunc(choices, func(ch ActionChoice) bool { return ch.Icon != "" })
	var out []MenuItem
	for i, ch := range choices {
		if ch.Rule && i > 0 {
			out = append(out, MenuItem{Key: "rule:" + ch.Key, Kind: MenuSeparator})
		}
		it := MenuItem{Key: ch.Key, Label: ch.Label, Icon: ch.Icon, Inset: icons && ch.Icon == ""}
		if len(ch.Sub) > 0 {
			it.Kind, it.Sub = MenuSub, a.choiceItems(d, ctx, ch.Sub)
		} else {
			it.Run = func() {
				if a.Before != nil {
					a.Before(d)
				}
				ch.Run(ctx)
			}
		}
		out = append(out, it)
	}
	return out
}

// Trigger makes the "More for <name>" button of row; its menu opens below it
// (aligned to its end, 224 DIPs wide). It also wires row to the same menu: a
// right-click on it (at the pointer) and Shift+F10 or the Menu key while it has
// the focus within (below it), as Row does, or as it does with
// TriggerOpts.Select. Every surface that shows the button therefore answers a
// right-click too. row is the item the button belongs to: a list row or
// tile, or a page's head (its artwork and title; the buttons on it keep their
// own press). also are elements inside row that take the pointer themselves
// (a title that is a link, a result row's open button) and so would not pass a
// right-click on to it: a right-click on them opens the menu too. Nothing is
// made or wired for a kind with no registered actions. Call it once, as the
// row is made, inside row. The row variant is a quiet 24 DIP ghost button,
// visible while TriggerOpts.Visible says so, the row has the focus within or
// its menu is open; it is not a tab stop (a list is one stop: Shift+F10 or the
// Menu key on the row open the same menu). The header variant is an
// always-visible outline icon button.
func (a *ActionMenus) Trigger(row ui.Element, t ActionTarget, o TriggerOpts, also ...ui.Element) ui.Element {
	if a == nil || a.reg == nil {
		return ui.Element{}
	}
	c := ui.Current()
	a.wire(o.Select, row, t, o.Index)
	for _, e := range also {
		a.rightClick(o.Select, e, t, o.Index)
	}
	mine := func() bool {
		a.ver.Track()
		return a.menu.IsOpen() && a.cur.anchored && a.cur.target.Key == t.Key && a.cur.target.Item.Kind == t.Item.Kind &&
			a.cur.target.Item.ID() == t.Item.ID()
	}
	label := i18n.T("More for {name}", "name", t.Name)
	id := "more:" + t.Key + string(t.Item.Kind) + t.Item.ID()
	var btn ui.Element
	toggle := func(keyboard bool) {
		if mine() {
			a.Close()
			return
		}
		a.open(t, true)
		a.menu.OpenBelow(btn, keyboard)
	}
	if o.Header {
		btn = Button("", ButtonOpts{Variant: Outline, Size: SizeSM, Icon: "ellipsis", A11yLabel: label})
		btn.OnClick(func() { toggle(btn.FocusVisible()) })
		btn.Role(ui.RoleMenuButton).HasPopup(ui.PopupMenu).Expanded(mine)
	} else {
		accent, ink := theme.C("accent-soft"), theme.C("ink")
		btn = ui.Row().Key(id).Style(s.Width(24), s.Height(24), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			s.Radius(theme.Current().Radius["md"]), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if mine() {
					return accent
				}
				return s.Transparent
			}),
			s.TextColor(func() s.Color {
				if mine() {
					return ink
				}
				return theme.C("ink-muted")
			}),
			s.Hover(s.Background(accent), s.TextColor(ink))).
			Role(ui.RoleMenuButton).Label(label).HasPopup(ui.PopupMenu).Expanded(mine)
		btn.Style(s.Opacity(func() float32 {
			if mine() || o.Visible != nil && o.Visible() || btn.FocusWithin() {
				return 1
			}
			return 0
		}))
		btn.OnClick(func() { toggle(false) })
		btn.Children(func() { theme.Glyph("ellipsis", 16, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}) })
	}
	// The button went (a row scrolled out of a virtualised list) with its menu
	// open below it: the menu has nothing to hang from.
	// Made for every item and shown while the registry has a menu for its kind:
	// actions registered later (an add-on starting) give the row its button.
	btn.Hidden(func() bool { return !a.HasMenu(t.Item) })
	ui.OnCleanup(func() {
		c.Post(func() {
			if a.menu.IsOpen() && a.cur.anchored && !a.menu.anchor.Valid() {
				a.Close()
			}
		})
	})
	return btn
}

// RowHover is a reader of whether the pointer is on row, for
// TriggerOpts.Visible: it takes the row's OnHover.
func RowHover(row ui.Element) func() bool {
	on := ui.NewSignal(false)
	row.OnHover(func(in bool) { on.Set(in) })
	return on.Get
}

// Row wires a row or tile to open its menu at a point: right-click (where
// the pointer is) and Shift+F10 or the Menu key while the row has the
// focus within (below the row's start). Call it after building the row
// element; make the menu with Popup.
func (a *ActionMenus) Row(row ui.Element, t ActionTarget) { a.wire(nil, row, t, nil) }

// HasMenu says whether the item has a more menu: a kind with actions, or one
// the bulk actions take. False for nil menus or no registry.
// It follows the registry (Register, ReplacePrefix).
func (a *ActionMenus) HasMenu(it Item) bool {
	if a == nil || a.reg == nil {
		return false
	}
	a.reg.Track()
	return a.reg.Has(it.Kind) || len(a.reg.BulkFor([]Item{it})) > 0
}

// menuIndex is the item's place in its list: index, 0 for none.
func menuIndex(index func() int) int {
	if index == nil {
		return 0
	}
	return index()
}

// wire opens an item's menu on a right-click on row (at the pointer), or on
// Shift+F10 or the Menu key while row has the focus within (below it), but
// first selects the item alone when it is outside the selection (a menu acts on
// the whole selection only when the item is in it). A nil sel is no selection.
func (a *ActionMenus) wire(sel *Selection, row ui.Element, t ActionTarget, index func() int) {
	a.rightClick(sel, row, t, index)
	below := func() {
		if !a.HasMenu(t.Item) {
			return
		}
		sel.MenuOn(menuIndex(index))
		b := row.Bounds()
		a.OpenAt(t, b.X+16, b.Y+b.H, true)
	}
	row.OnShortcut(ui.Shift, ui.KeyF10, below)
	row.OnShortcut(0, ui.KeyContextMenu, below)
}

// rightClick opens the item's menu at the pointer when src is right-clicked,
// selecting the item alone first when it is outside the selection (sel may be
// nil).
func (a *ActionMenus) rightClick(sel *Selection, src ui.Element, t ActionTarget, index func() int) {
	src.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 1 && a.HasMenu(t.Item) {
			sel.MenuOn(menuIndex(index))
			a.OpenAt(t, ev.Window.X, ev.Window.Y, false)
		}
	})
}

// OpenAt opens the target's menu at a point in window DIPs; keyboard starts
// it on its first row. Make it with Popup.
func (a *ActionMenus) OpenAt(t ActionTarget, x, y float32, keyboard bool) {
	if !a.reg.Has(t.Item.Kind) {
		return
	}
	a.open(t, false)
	a.menu.OpenAt(x, y, keyboard)
}

// Popup makes the menu: once per list or page, inside it. It shows below a
// Trigger's button or at a point, while open, and runs what a chosen row left
// to run once the menu closed.
func (a *ActionMenus) Popup() {
	a.menu.init()
	a.menu.Show(MenuOpts{
		ID: "actions", Width: 224,
		LabelOf: func() string { return i18n.T("More for {name}", "name", a.cur.target.Name) },
	}, ui.Element{}, a.menuItems)
	ui.Watch(a.menu.IsOpen, func(on, _ bool) {
		if !on {
			a.release()
		}
	})
	ui.OnCleanup(a.release)
}

package kit

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// MenuItemKind is what a menu row is.
type MenuItemKind int

const (
	// MenuAction runs Run when chosen.
	MenuAction MenuItemKind = iota
	// MenuCheckbox shows a check at its start while Checked.
	MenuCheckbox
	// MenuRadio shows a filled dot at its start while Checked.
	MenuRadio
	// MenuLabel is a muted heading; it cannot be chosen.
	MenuLabel
	// MenuSeparator is a 1 px line between groups.
	MenuSeparator
	// MenuSub opens Sub beside it: on hover or Right, closing on Left.
	MenuSub
)

// MenuItem is one row of a Menu (shadcn's DropdownMenuItem and its
// siblings: checkbox, radio, label, separator, sub-trigger, shortcut).
type MenuItem struct {
	// Key is the row's stable ID (keys, tests).
	Key   string
	Kind  MenuItemKind
	Label string
	// Icon is a Lucide name; Filled draws it filled.
	Icon   string
	Filled bool
	// Checked is the state of a MenuCheckbox or MenuRadio.
	Checked  bool
	Disabled bool
	// Reason greys the row out and prints this faint line under its label.
	Reason string
	// Description is read to assistive technology as the row's description,
	// never shown ("Opens in your browser" on a seller's row).
	Description string
	// Destructive colours the row --danger (a MenuLabel: its Icon).
	Destructive bool
	// Note styles a MenuLabel: the default is the faint heading line;
	// LabelHeader is a medium ink line (the account menu's "Apple Music"),
	// LabelNote a muted one that may lead with Icon.
	Note MenuLabelNote
	// Hint is a muted right-aligned shortcut ("Ctrl+K").
	Hint string
	// Inset indents the row to line up with rows that have an icon or mark.
	Inset bool
	// Sub holds a MenuSub's rows.
	Sub []MenuItem
	// Run runs after the menu has closed and given the focus back, or at
	// once while the menu stays open when KeepOpen is set.
	Run func()
	// KeepOpen keeps the menu open when the row is chosen (a checkbox whose
	// tick is the confirmation: shadcn's onSelect with preventDefault).
	KeepOpen bool
}

// MenuLabelNote is how a MenuLabel reads.
type MenuLabelNote uint8

const (
	// LabelFaint is a faint meta heading above a group.
	LabelFaint MenuLabelNote = iota
	// LabelHeader is a 14 medium ink line heading the menu.
	LabelHeader
	// LabelNote is a 12 muted line of explanation, with a leading Icon when
	// set.
	LabelNote
)

func (it *MenuItem) choosable() bool {
	if it.Disabled || it.Reason != "" {
		return false
	}
	switch it.Kind {
	case MenuAction, MenuCheckbox, MenuRadio, MenuSub:
		return true
	}
	return false
}

// MenuOpts places and names a menu.
type MenuOpts struct {
	// ID keys the menu's elements; give each menu on a page its own.
	ID string
	// Label names the menu for assistive technology.
	Label string
	// LabelOf names the menu in place of Label, read as the menu opens: for
	// a menu whose name follows what it opens on ("More for Airbag").
	LabelOf func() string
	// Width is the panel's width in DIPs; 0 sizes it to its rows (at least
	// 8 rem).
	Width float32
	// Start lines the panel's start up with its trigger's, as under a text;
	// the default lines the ends up, as under a button at a row's end.
	Start bool
}

// menuMark is the row highlighted at one level: byKey says the keys put it
// there, so it draws the ring.
type menuMark struct {
	key   string
	byKey bool
}

// menuAim is what the menu-aim rule knows of the pointer at one level.
type menuAim struct {
	// last is where the pointer was over the panel as it last moved, when
	// lastOK; until, nonzero, is when the pointer heading for the sub-menu
	// stops keeping it open.
	last   [2]float32
	lastOK bool
	until  time.Time
	// held is the row the pointer is on whose highlight the aim withholds;
	// cancel drops the timer that gives it once the grace ends.
	held   string
	cancel func()
}

// menuAimGrace is how long a pointer heading for an open sub-menu across the
// rows of the menu that holds it keeps the sub-menu open after its last move
// toward it: the menu-aim rule of macOS's menus and Radix's.
const menuAimGrace = 300 * time.Millisecond

// Menu is the state of a dropdown or context menu and makes it (shadcn's
// dropdown-menu): 4 DIP offset, min width 8 rem, capped to the room there
// is, scrolling, rounded popover with border and shadow, fading in. It is
// opened at a point (right-click, Shift+F10) or from its trigger and holds
// the keyboard focus while it shows: Up and Down, Home and End and
// type-ahead move among the rows past those disabled, Enter and Space
// choose, Right opens a sub-menu and Left closes it, Escape closes (the
// sub-menu on top first) and so does Tab or a press outside; closing gives
// the focus back to the element that had it. A menu opened from the
// keyboard starts on its first row. The chosen row's Run runs once the menu
// is gone and the focus is back, so a dialog it opens returns the focus to
// the page.
//
// The menu is an ui.Overlay: Show, called once where the trigger is made,
// makes its panels while it is open. Its open state and highlight are
// signals; items is read as the menu opens and again when what it reads
// changes. The zero Menu is ready; it must not be copied.
//
//	var m kit.Menu                       // field of the component's state
//	more := kit.Button("", …)
//	more.OnClick(func() { m.OpenFrom(more.FocusVisible()) })
//	m.Show(kit.MenuOpts{ID: "more"}, more, func() []kit.MenuItem { return items })
type Menu struct {
	open  *ui.Signal[bool]
	epoch *ui.Signal[int] // a new start remakes the panels
	// path holds the key of the item whose sub-menu is each open level
	// after the menu's own; hi the row highlighted at every level.
	path *ui.Signal[[]string]
	hi   *ui.Signal[[]menuMark]
	at   *ui.Signal[[2]float32]

	c        *ui.Context
	opts     MenuOpts
	anchor   ui.Element
	items    func() []MenuItem
	anchored bool
	typed    string
	typedAt  time.Time
	aim      []menuAim
	// panels and rowEls are the panel and the rows by key of each level, as
	// last made.
	panels []ui.Element
	rowEls []map[string]ui.Element
	// dismissed is set when the user closed the menu (Escape, a press
	// outside, Tab): Dismissed reports it once.
	dismissed bool
	// counted says the menu is in the count of open ones.
	counted bool
}

func (m *Menu) init() {
	if m.open != nil {
		return
	}
	m.open = ui.NewSignal(false)
	m.epoch = ui.NewSignal(0)
	m.path = ui.NewSignalFunc([]string(nil), slices.Equal)
	m.hi = ui.NewSignalFunc([]menuMark(nil), slices.Equal)
	m.at = ui.NewSignal([2]float32{})
}

// IsOpen reports whether the menu shows. Followed.
func (m *Menu) IsOpen() bool { return m.open != nil && m.open.Get() }

// openMenus counts the menus that are open, whoever owns them (main thread
// only, like every view); openVersion is what MenusOpen follows.
var (
	openMenus   int
	openVersion store.Version
)

// MenusOpen reports whether any menu is open anywhere: a page's, the
// sidebar's, the account's. What rotates by itself waits while one is.
// Followed.
func MenusOpen() bool { openVersion.Track(); return openMenus > 0 }

// setOpen opens or closes the menu, keeping the count of open ones.
func (m *Menu) setOpen(on bool) {
	m.init()
	if m.counted != on {
		m.counted = on
		if on {
			openMenus++
		} else {
			openMenus--
		}
		openVersion.Bump()
	}
	m.open.Set(on)
}

// OpenAt opens the menu at a point in window DIPs (a right-click, the
// focused row's corner for Shift+F10). keyboard starts it on its first row.
func (m *Menu) OpenAt(x, y float32, keyboard bool) {
	m.init()
	m.at.Set([2]float32{x, y})
	m.start(false, keyboard)
}

// OpenOn wires row to open the menu, for a row with a "More" button of its
// own (not an ActionMenus item): a right-click opens it at the pointer, and
// Shift+F10 or the Menu key while the row has the focus within, below the row
// (starting on its first entry). Call it after building the row.
func (m *Menu) OpenOn(row ui.Element) {
	m.init()
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 1 {
			m.OpenAt(ev.Window.X, ev.Window.Y, false)
		}
	})
	below := func() {
		b := row.Bounds()
		m.OpenAt(b.X+16, b.Y+b.H, true)
	}
	row.OnShortcut(ui.Shift, ui.KeyF10, below)
	row.OnShortcut(0, ui.KeyContextMenu, below)
}

// OpenFrom opens the menu below its trigger (Show's anchor); keyboard
// (Enter, Space, a click with no pointer) starts it on its first row.
func (m *Menu) OpenFrom(keyboard bool) { m.start(true, keyboard) }

// OpenBelow opens the menu below anchor in place of Show's: one Menu that
// several triggers share (ActionMenus).
func (m *Menu) OpenBelow(anchor ui.Element, keyboard bool) {
	m.anchor = anchor
	m.start(true, keyboard)
}

func (m *Menu) start(anchored, keyboard bool) {
	m.init()
	m.anchored = anchored
	m.typed = ""
	m.dismissed = false
	for i := range m.aim {
		m.dropHeld(i)
	}
	m.path.Set(nil)
	hi := menuMark{}
	if keyboard {
		hi = menuMark{key: firstChoice(m.rowsAt(0)), byKey: true}
	}
	m.hi.Set([]menuMark{hi})
	m.epoch.Update(func(n int) int { return n + 1 })
	m.setOpen(true)
}

// Close closes the menu (a trigger pressed again).
func (m *Menu) Close() {
	if m.open != nil {
		m.setOpen(false)
	}
}

// Dismissed reports, once, that the user closed the menu without choosing.
func (m *Menu) Dismissed() bool { d := m.dismissed; m.dismissed = false; return d }

// Show makes the menu's panels while it is open; call it once, after the
// trigger, whose element is anchor (the panel goes below it, above where
// there is no room, its end lined up with the trigger's; ignored for a menu
// opened at a point). items gives the rows: it is read as the menu opens and
// again when what it reads changes (data that loads while the menu is open).
func (m *Menu) Show(o MenuOpts, anchor ui.Element, items func() []MenuItem) {
	m.init()
	if o.ID == "" {
		o.ID = "menu"
	}
	m.c, m.opts, m.anchor, m.items = ui.Current(), o, anchor, items
	ui.OnCleanup(func() {
		// The menu's component went with the menu open: it closes, so the
		// next Show of this Menu starts shut.
		if m.counted {
			m.c.Post(m.Close)
		}
	})
	ui.Show(m.open.Get, func() {
		ui.DynamicOn(m.epoch.Get, func(int) { ui.Overlay(m.build) })
	})
}

// build makes the menu's level 0 and, from it, the sub-menus open.
func (m *Menu) build() {
	anchor := m.anchor
	if !m.anchored {
		anchor = ui.Box().Key(m.opts.ID+":at").Style(s.Position(s.Absolute), s.Width(0), s.Height(0),
			s.Left(func() float32 { return m.at.Get()[0] }), s.Top(func() float32 { return m.at.Get()[1] }))
	}
	m.level(0, anchor)
}

// level makes the panel at level lv beside anchor (the trigger or point for
// the menu, the sub-menu's row for a sub-menu).
func (m *Menu) level(lv int, anchor ui.Element) {
	var place ui.Placement
	switch {
	case lv > 0:
		place = ui.Placement{Side: ui.SideRight, Align: s.Start}
	case m.anchored && m.opts.Start:
		place = ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4}
	case m.anchored:
		place = ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4}
	default:
		place = ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 2}
	}
	ui.AttachTo(anchor, place, func(panel ui.Element) { m.panel(lv, panel) })
}

// panel makes the menu (lv 0) or the sub-menu at level lv: the layer's
// root, whose rows are made again when the items change.
func (m *Menu) panel(lv int, panel ui.Element) {
	tk := theme.Current()
	o := m.opts
	for len(m.panels) <= lv {
		m.panels = append(m.panels, ui.Element{})
		m.rowEls = append(m.rowEls, nil)
		m.aim = append(m.aim, menuAim{})
	}
	m.panels[lv], m.rowEls[lv] = panel, map[string]ui.Element{}
	ui.OnCleanup(func() {
		m.panels[lv], m.rowEls[lv] = ui.Element{}, nil
		m.dropHeld(lv)
		m.aim[lv] = menuAim{}
	})
	sh := tk.Shadow["float"]
	label := o.Label
	if o.LabelOf != nil {
		label = o.LabelOf()
	}
	panel.Role(ui.RoleMenu).Focusable().FocusRing(false).Label(label).Key(o.ID + ":" + strconv.Itoa(lv))
	bars := ui.NewScrollState()
	panel.TrackScroll(bars)
	panel.Style(s.MinWidth(128), s.Padding(4), BarRoom(4, bars), s.Overflow(s.Scroll), s.Radius(tk.Radius["lg"]), s.Background(theme.C("popover")),
		s.BorderWidth(1), s.BorderColor(theme.C("border")), s.Shadow(s.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}))
	if o.Width > 0 {
		panel.Style(s.Width(o.Width))
	}
	// A sub-menu's first row lines up with the row it opened from: the panel
	// sits its padding and border higher.
	rest, enter := s.Of(), s.Of(s.Opacity(0), s.Y(4))
	if lv > 0 {
		rest, enter = s.Y(-5), s.Of(s.Opacity(0), s.Y(-1))
	}
	panel.Style(rest)
	if !theme.ReducedMotion() {
		mo := tk.Motion["float"]
		panel.Style(ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: mo.Duration, Ease: mo.Ease}}),
			s.Enter(enter))
	}
	panel.OnKey(func(ev ui.KeyEvent) bool { return m.key(lv, ev) })
	panel.OnHover(func(in bool) {
		if !in {
			m.leave(lv)
		}
	})
	if lv == 0 {
		panel.AutoFocus()
		panel.OnPressOutside(m.dismiss)
	}
	// A key the focus holds is taken above; Escape is taken for a menu the
	// focus has left as well. MyGo builds the tips after the view, over every
	// overlay, so a tip of one of the menu's rows would take the overlay's
	// Escape and leave the menu open: the panel takes it first, with the
	// focus in it.
	panel.OverlayShortcut(0, ui.KeyEscape, func() { m.escape(lv) })

	prefix := ui.NewMemo(func() string {
		p := m.path.Get()
		if len(p) < lv {
			return ""
		}
		return strings.Join(p[:lv], "\x00")
	})
	// The rows are kept by key across the items changing (data that loads
	// while the menu is open): each follows its own item, so the sub-menu
	// open from one of them, its panel, focus and highlight, stays.
	rows := ui.NewMemoFunc(func() []MenuItem { prefix.Get(); return m.rowsAt(lv) }, nil)
	keyed := ui.NewMemoFunc(func() []menuRowKey { return menuRowKeys(rows.Get()) }, slices.Equal)
	byKey := ui.NewMemoFunc(func() map[string]MenuItem {
		out := map[string]MenuItem{}
		for i, rk := range keyed.Get() {
			out[rk.id] = rows.Get()[i]
		}
		return out
	}, nil)
	marks := ui.NewMemo(func() bool {
		return slices.ContainsFunc(rows.Get(), func(it MenuItem) bool { return it.Kind == MenuCheckbox || it.Kind == MenuRadio })
	})
	panel.Children(func() {
		ui.For(keyed, func(rk menuRowKey) string { return rk.id }, func(rk menuRowKey) {
			cur := ui.NewMemoFunc(func() MenuItem { return byKey.Get()[rk.id] }, sameMenuLook)
			switch rk.kind {
			case MenuSeparator:
				ui.Box().Key(o.ID+":"+strconv.Itoa(lv)+":sep:"+rk.id).Style(s.Height(1), s.Margin(4, 0), s.Background(theme.C("line")), s.NoShrink(true))
			case MenuLabel:
				ui.Dynamic(func() { menuLabel(cur.Get()) })
			default:
				el := m.row(lv, rk, cur, marks)
				key := rk.key
				m.rowEls[lv][key] = el
				ui.OnCleanup(func() {
					if len(m.rowEls) > lv && m.rowEls[lv][key] == el {
						delete(m.rowEls[lv], key)
					}
				})
			}
		})
		ui.Watch(func() string { return m.hiKey(lv) }, func(k, _ string) {
			if el, ok := m.rowEls[lv][k]; ok {
				panel.ActiveDescendant(el)
			}
		})
		// The open sub-menu goes beside its row.
		ui.DynamicOn(func() string { return m.subAt(lv) }, func(sub string) {
			if el, ok := m.rowEls[lv][sub]; ok {
				m.level(lv+1, el)
			}
		})
	})
}

// menuRowKey identifies a row across rebuilds: its item's Key and Kind (a row
// whose kind changes is made anew), told from another with the same key by its
// place.
type menuRowKey struct {
	id   string
	key  string
	kind MenuItemKind
}

func menuRowKeys(rows []MenuItem) []menuRowKey {
	out := make([]menuRowKey, len(rows))
	seen := map[string]bool{}
	for i, it := range rows {
		id := strconv.Itoa(int(it.Kind)) + ":" + it.Key
		if it.Key == "" || seen[id] {
			id += "#" + strconv.Itoa(i)
		}
		seen[id] = true
		out[i] = menuRowKey{id, it.Key, it.Kind}
	}
	return out
}

// sameMenuLook reports whether two rows look and answer alike: everything but
// what choosing runs and the sub-menu's own rows, which have their own panel.
func sameMenuLook(a, b MenuItem) bool {
	a.Run, b.Run, a.Sub, b.Sub = nil, nil, nil, nil
	return a.Key == b.Key && a.Kind == b.Kind && a.Label == b.Label && a.Icon == b.Icon && a.Filled == b.Filled &&
		a.Checked == b.Checked && a.Disabled == b.Disabled && a.Reason == b.Reason && a.Description == b.Description &&
		a.Destructive == b.Destructive && a.Note == b.Note && a.Hint == b.Hint && a.Inset == b.Inset && a.KeepOpen == b.KeepOpen
}

// subAt is the key of the item whose sub-menu is open from level lv ("" for
// none). Followed.
func (m *Menu) subAt(lv int) string {
	if p := m.path.Get(); lv < len(p) {
		return p[lv]
	}
	return ""
}

// hiAt is the highlight at level lv. Followed.
func (m *Menu) hiAt(lv int) menuMark {
	if h := m.hi.Get(); lv < len(h) {
		return h[lv]
	}
	return menuMark{}
}

func (m *Menu) hiKey(lv int) string { return m.hiAt(lv).key }

// depth is the number of levels open.
func (m *Menu) depth() int { return len(m.path.Peek()) + 1 }

// rowsAt returns the rows of level lv: the menu's items, or those of the
// sub-menu its path leads to; none while that item is gone or cannot open.
func (m *Menu) rowsAt(lv int) []MenuItem {
	rows := m.items()
	path := m.path.Peek()
	for i := 0; i < lv; i++ {
		if i >= len(path) {
			return nil
		}
		j := slices.IndexFunc(rows, func(it MenuItem) bool { return it.Key == path[i] })
		if j < 0 || rows[j].Kind != MenuSub || !rows[j].choosable() {
			return nil
		}
		rows = rows[j].Sub
	}
	return rows
}

// setHi highlights key at level lv.
func (m *Menu) setHi(lv int, key string, byKey bool) {
	h := slices.Clone(m.hi.Peek())
	for len(h) <= lv {
		h = append(h, menuMark{})
	}
	h[lv] = menuMark{key, byKey}
	m.hi.Set(h)
}

// openSub opens the sub-menu of item key from level lv, with hi highlighted
// in it, closing the sub-menus beyond.
func (m *Menu) openSub(lv int, key, hi string, byKey bool) {
	path := append(slices.Clone(m.path.Peek()[:min(lv, len(m.path.Peek()))]), key)
	h := slices.Clone(m.hi.Peek())
	h = append(h[:min(lv+1, len(h))], menuMark{hi, byKey})
	m.hi.Set(h)
	m.path.Set(path)
}

// closeSubs closes the sub-menus beyond level lv.
func (m *Menu) closeSubs(lv int) {
	p := m.path.Peek()
	if len(p) > lv {
		m.path.Set(slices.Clone(p[:lv]))
	}
	if h := m.hi.Peek(); len(h) > lv+1 {
		m.hi.Set(slices.Clone(h[:lv+1]))
	}
}

// focusLevel gives the focus to the panel at level lv.
func (m *Menu) focusLevel(lv int) {
	if lv < len(m.panels) && m.panels[lv].Valid() {
		m.panels[lv].Focus()
	}
}

// reveal scrolls the row key of level lv into view.
func (m *Menu) reveal(lv int, key string) {
	if lv < len(m.rowEls) {
		if el, ok := m.rowEls[lv][key]; ok {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	}
}

// itemAt is the item with key at level lv now.
func (m *Menu) itemAt(lv int, key string) (MenuItem, bool) {
	rows := m.rowsAt(lv)
	i := slices.IndexFunc(rows, func(it MenuItem) bool { return it.Key == key })
	if i < 0 {
		return MenuItem{}, false
	}
	return rows[i], true
}

// row makes one row for the item cur follows: the element lasts while its key
// does, and what shows of the item is bound to cur.
func (m *Menu) row(lv int, rk menuRowKey, cur *ui.Memo[MenuItem], marks *ui.Memo[bool]) ui.Element {
	tk := theme.Current()
	key := rk.key
	hi := func() bool { return m.hiKey(lv) == key }
	fg := func() s.Color {
		if cur.Get().Destructive {
			return theme.C("danger")
		}
		return theme.C("ink")
	}
	row := ui.Row().Key(m.opts.ID+":"+strconv.Itoa(lv)+":row:"+rk.id).Label(func() string { return cur.Get().Label }).Style(
		s.Align(s.Center), s.Gap(8), s.Radius(tk.Radius["sm"]), s.NoShrink(true), s.Padding(6, 8), s.TextColor(fg),
		// The ring is always laid out (transparent) so a highlight never moves the text.
		s.BorderWidth(2))
	switch rk.kind {
	case MenuCheckbox:
		row.Role(ui.RoleMenuItemCheckBox).Checked(func() bool { return cur.Get().Checked })
	case MenuRadio:
		row.Role(ui.RoleMenuItemRadio).Checked(func() bool { return cur.Get().Checked })
	default:
		row.Role(ui.RoleMenuItem)
	}
	if rk.kind == MenuSub {
		row.Expanded(func() bool { return m.subAt(lv) == key })
	}
	row.Description(func() string {
		it := cur.Get()
		switch {
		case it.Reason != "":
			// Menu items are leaves for assistive technology: say why it is dimmed.
			return it.Reason
		case it.Description != "":
			return it.Description
		}
		return it.Hint
	})
	choosable := func() bool { it := cur.Get(); return it.choosable() }
	row.Disabled(func() bool { return !choosable() })
	row.Style(
		s.Opacity(func() float32 {
			if choosable() {
				return 1
			}
			return 0.5
		}),
		s.Background(func() s.Color {
			if it := cur.Get(); hi() && it.choosable() {
				if it.Destructive {
					return theme.C("danger-wash")
				}
				return theme.C("accent")
			}
			return s.Transparent
		}),
		s.BorderColor(func() s.Color {
			if h := m.hiAt(lv); h.key == key && h.byKey && choosable() {
				return theme.C("ring")
			}
			return s.Transparent
		}))
	row.OnClick(func() {
		it, ok := m.itemAt(lv, key)
		if !ok || !it.choosable() {
			return
		}
		if it.Kind == MenuSub {
			m.openSub(lv, key, "", false)
			m.setHi(lv, key, false)
			return
		}
		m.choose(&it)
	})
	row.OnPointerMove(func(x, y float32) {
		if it, ok := m.itemAt(lv, key); ok && it.choosable() {
			wx, wy := row.LocalToWindow(x, y)
			m.rowMove(lv, it, wx, wy)
		}
	})
	row.Children(func() {
		// The content is made again when the item looks otherwise.
		ui.Dynamic(func() {
			it := cur.Get()
			inset := marks.Get() || it.Inset
			fg := fg()
			switch {
			case it.Kind == MenuCheckbox || it.Kind == MenuRadio:
				slot := ui.Row().Key("mark").Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
				slot.Children(func() {
					if !it.Checked {
						return
					}
					if it.Kind == MenuRadio {
						ui.Icon(theme.IconFilled("circle")).Key("dot").Style(s.FontSize(8), s.TextColor(fg))
					} else {
						ui.Icon(theme.Icon("check")).Key("check").Style(s.FontSize(16), s.TextColor(fg))
					}
				})
			case it.Icon != "":
				col := fg
				if !it.Destructive {
					col = theme.C("ink-muted")
				}
				theme.Glyph(it.Icon, 16, theme.GlyphOpts{Color: col, Filled: it.Filled}).Key("ic")
			case inset:
				ui.Box().Key("pad").Style(s.Width(16), s.Height(16), s.NoShrink(true))
			}
			if it.Reason != "" {
				ui.Column().Key("txt").Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					theme.Text(it.Label, "body").Style(s.SingleLine(true))
					theme.Text(it.Reason, "meta").Style(s.TextColor(theme.C("ink-faint")), s.FontWeight(400))
				})
			} else {
				theme.Text(it.Label, "body").Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			}
			if it.Hint != "" {
				theme.Text(it.Hint, "meta").Style(s.SingleLine(true), s.TextColor(theme.C("ink-faint")), s.MarginStart(16))
			}
			if it.Kind == MenuSub {
				theme.Glyph("chevron-right", 16, theme.GlyphOpts{Color: theme.C("ink-muted")})
			}
		})
	})
	return row
}

// rowMove is the pointer moving over row it of level lv, at a window point:
// the row takes the highlight, opening its sub-menu and closing the others',
// unless the pointer heads for an open sub-menu across it (aiming); the keys
// go on from there.
func (m *Menu) rowMove(lv int, it MenuItem, wx, wy float32) {
	if lv >= len(m.aim) {
		return
	}
	l := &m.aim[lv]
	now := m.c.Now()
	at := [2]float32{wx, wy}
	moved := l.lastOK && at != l.last
	last := l.last
	l.last, l.lastOK = at, true
	subOpen := m.depth() > lv+1 && lv+1 < len(m.panels)
	if !subOpen {
		l.until = time.Time{}
	} else if moved {
		l.until = time.Time{}
		if menuAimToward(m.panels[lv+1].Bounds(), last, at) {
			l.until = now.Add(menuAimGrace)
		}
	}
	if subOpen && it.Key != m.subAt(lv) && !l.until.IsZero() && now.Before(l.until) {
		// Aiming: the highlight stays where it is, and the row under the
		// pointer takes it once the grace ends with the pointer still there.
		l.held = it.Key
		if l.cancel != nil {
			l.cancel()
		}
		l.cancel = m.c.After(l.until.Sub(now), func() { m.release(lv) })
		return
	}
	m.dropHeld(lv)
	m.take(lv, it)
}

// release gives the highlight to the row the pointer rested on while it
// aimed, once the grace is over.
func (m *Menu) release(lv int) {
	if lv >= len(m.aim) || !m.open.Peek() {
		return
	}
	l := &m.aim[lv]
	key := l.held
	l.held, l.cancel, l.until = "", nil, time.Time{}
	if key == "" || lv >= len(m.rowEls) {
		return
	}
	rows := m.rowsAt(lv)
	if i := slices.IndexFunc(rows, func(it MenuItem) bool { return it.Key == key }); i >= 0 && rows[i].choosable() {
		m.take(lv, rows[i])
	}
}

// take highlights row it of level lv for the pointer.
func (m *Menu) take(lv int, it MenuItem) {
	changed := m.hiKey(lv) != it.Key || m.hiAt(lv).byKey
	isSub := it.Kind == MenuSub
	open := m.depth() > lv+1 && m.subAt(lv) == it.Key
	switch {
	case isSub && !open:
		m.openSub(lv, it.Key, "", false)
		m.setHi(lv, it.Key, false)
	case !isSub && changed:
		m.closeSubs(lv)
		m.setHi(lv, it.Key, false)
	case changed:
		m.setHi(lv, it.Key, false)
	}
	if changed {
		m.focusLevel(lv)
	}
}

// leave is the pointer leaving the panel at level lv: it aims at nothing.
func (m *Menu) leave(lv int) {
	if lv < len(m.aim) {
		m.aim[lv].lastOK, m.aim[lv].until = false, time.Time{}
		m.dropHeld(lv)
	}
}

// dropHeld ends the pointer's claim on the highlight at level lv.
func (m *Menu) dropHeld(lv int) {
	if lv >= len(m.aim) {
		return
	}
	l := &m.aim[lv]
	if l.cancel != nil {
		l.cancel()
	}
	l.held, l.cancel = "", nil
}

// dropAim ends every level's claim: a key acts on the menu, so a pointer
// move held back while it aimed at a sub-menu is not taken once its grace
// ends.
func (m *Menu) dropAim() {
	for i := range m.aim {
		m.dropHeld(i)
		m.aim[i].until = time.Time{}
	}
}

// menuAimToward reports whether a pointer moving from one window point to
// another heads for the sub-menu panel sub: it lies in the triangle from
// where it was to the corners of the panel's edge facing it: its left edge
// where the pointer is to the left of the panel, its right edge where it is to
// the right (a sub-menu that opened before its menu, flipped at the window's
// edge or in a right-to-left layout).
func menuAimToward(sub ui.Rect, from, to [2]float32) bool {
	if sub.W <= 0 || sub.H <= 0 {
		return false
	}
	var edge float32
	switch {
	case from[0] < sub.X:
		edge = sub.X
	case from[0] > sub.X+sub.W:
		edge = sub.X + sub.W
	default:
		return false // over it, or beside it, which no triangle leads to
	}
	if (to[0]-from[0])*(edge-from[0]) <= 0 {
		return false // not toward it
	}
	top, bottom := sub.Y, sub.Y+sub.H
	side := func(ax, ay, bx, by float32) float32 {
		return (bx-ax)*(to[1]-ay) - (by-ay)*(to[0]-ax)
	}
	d1 := side(from[0], from[1], edge, top)
	d2 := side(edge, top, edge, bottom)
	d3 := side(edge, bottom, from[0], from[1])
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !neg || !pos
}

// key moves the highlight, opens and closes sub-menus and chooses for the
// keys pressed while the panel at level lv has the focus.
func (m *Menu) key(lv int, ev ui.KeyEvent) bool {
	now := m.c.Now()
	// Type-ahead reads the keys: GTK and AppKit send no text to an element
	// that takes none.
	if r, ok := overlaysTypedRune(ev.Mods, ev.Key); ok {
		if now.Sub(m.typedAt) > time.Second {
			m.typed = ""
		}
		if r != ' ' || m.typed != "" { // Space chooses
			return m.typeAhead(lv, string(r), now)
		}
	}
	rows := m.rowsAt(lv)
	var choices []string
	for i := range rows {
		if rows[i].choosable() {
			choices = append(choices, rows[i].Key)
		}
	}
	n := len(choices)
	at := slices.Index(choices, m.hiKey(lv))
	// Space while typing ahead is part of the word, not a choice (Radix).
	typing := m.typed != "" && now.Sub(m.typedAt) <= time.Second
	move := func(i int) {
		m.dropAim()
		if n > 0 {
			k := choices[(i%n+n)%n]
			m.closeSubs(lv)
			m.setHi(lv, k, true)
			m.reveal(lv, k)
		}
	}
	find := func(k string) *MenuItem {
		if i := slices.IndexFunc(rows, func(it MenuItem) bool { return it.Key == k }); i >= 0 {
			return &rows[i]
		}
		return nil
	}
	enter := func() {
		m.dropAim()
		it := find(m.hiKey(lv))
		switch {
		case it == nil || !it.choosable():
		case it.Kind == MenuSub:
			m.openSub(lv, it.Key, firstChoice(it.Sub), true)
			m.setHi(lv, it.Key, true)
			ui.Flush()
			m.focusLevel(lv + 1)
		default:
			m.choose(it)
		}
	}
	plain := ev.Mods == 0
	switch {
	case plain && ev.Key == ui.KeyDown:
		move(at + 1)
	case plain && ev.Key == ui.KeyUp:
		if at < 0 {
			at = 0
		}
		move(at - 1)
	case plain && ev.Key == ui.KeyHome:
		move(0)
	case plain && ev.Key == ui.KeyEnd:
		move(n - 1)
	case plain && ev.Key == ui.KeyRight:
		if it := find(m.hiKey(lv)); it != nil && it.Kind == MenuSub {
			enter()
		}
	case plain && ev.Key == ui.KeyLeft:
		if lv > 0 {
			m.dropAim()
			m.closeSubs(lv - 1)
			m.focusLevel(lv - 1)
		}
	case plain && ev.Key == ui.KeyEnter, plain && ev.Key == ui.KeySpace && !typing:
		enter()
	case ev.Key == ui.KeyTab && (plain || ev.Mods == ui.Shift):
		m.dismiss()
	case plain && ev.Key == ui.KeyEscape:
		m.escape(lv)
	default:
		return false
	}
	return true
}

// escape closes the sub-menu at level lv, or the menu for level 0.
func (m *Menu) escape(lv int) {
	if lv == 0 {
		m.dismiss()
		return
	}
	m.dropAim()
	m.closeSubs(lv - 1)
	m.focusLevel(lv - 1)
}

// typeAhead moves to the next choosable row whose label starts with what
// was typed (the same letter again goes on to the next).
func (m *Menu) typeAhead(lv int, text string, now time.Time) bool {
	if now.Sub(m.typedAt) > time.Second {
		m.typed = ""
	}
	m.typedAt = now
	m.typed += strings.ToLower(text)
	rows := m.rowsAt(lv)
	var choices []*MenuItem
	for i := range rows {
		if rows[i].choosable() {
			choices = append(choices, &rows[i])
		}
	}
	if len(choices) == 0 {
		return true
	}
	hi := m.hiKey(lv)
	at := slices.IndexFunc(choices, func(it *MenuItem) bool { return it.Key == hi })
	// The same letter again goes on to the next row starting with it.
	q := m.typed
	if r := []rune(q); len(r) > 1 && strings.Count(q, string(r[0])) == len(r) {
		q = string(r[0])
	}
	start := at
	if len([]rune(q)) > 1 && at >= 0 {
		start = at - 1
	}
	for k := 1; k <= len(choices); k++ {
		j := ((start+k)%len(choices) + len(choices)) % len(choices)
		if strings.HasPrefix(strings.ToLower(choices[j].Label), q) {
			m.closeSubs(lv)
			m.setHi(lv, choices[j].Key, true)
			m.reveal(lv, choices[j].Key)
			m.dropAim()
			break
		}
	}
	return true
}

func firstChoice(items []MenuItem) string {
	for i := range items {
		if items[i].choosable() {
			return items[i].Key
		}
	}
	return ""
}

// choose runs a row's Run: at once while the menu stays (KeepOpen), else
// once the menu is gone and the focus is back, so a dialog it opens returns
// the focus to the page.
func (m *Menu) choose(it *MenuItem) {
	run := it.Run
	if it.KeepOpen {
		if run != nil {
			run()
		}
		return
	}
	m.setOpen(false)
	if run != nil {
		m.c.After(0, run)
	}
}

func (m *Menu) dismiss() {
	m.setOpen(false)
	m.dismissed = true
}

// overlaysTypedRune is the character a key types for type-ahead: letters and
// digits as the layout types them, and Space; none with Ctrl, Alt or Super.
func overlaysTypedRune(mods ui.Modifiers, key ui.Key) (rune, bool) {
	if mods&^ui.Shift != 0 {
		return 0, false
	}
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return 'a' + rune(key-ui.KeyA), true
	case key >= ui.Key0 && key <= ui.Key9:
		return '0' + rune(key-ui.Key0), true
	case key == ui.KeySpace:
		return ' ', true
	}
	return 0, false
}

// menuLabel makes a MenuLabel row by its Note.
func menuLabel(it MenuItem) {
	switch it.Note {
	case LabelHeader:
		theme.Text(it.Label, "label").Style(s.TextColor(theme.C("ink")), s.Padding(6, 8), s.NoShrink(true))
	case LabelNote:
		ui.Row().Style(s.Align(s.Start), s.Gap(6), s.Padding(2, 8), s.NoShrink(true)).Children(func() {
			if it.Icon != "" {
				fg := theme.C("ink-muted")
				if it.Destructive {
					fg = theme.C("danger")
				}
				theme.Glyph(it.Icon, 14, theme.GlyphOpts{Color: fg}).Style(s.NoShrink(true), s.Margin(1, 0, 0, 0))
			}
			theme.Text(it.Label, "meta").Style(s.TextColor(theme.C("ink-muted")))
		})
	default:
		theme.Text(it.Label, "meta").Style(s.TextColor(theme.C("ink-faint")), s.Padding(6, 8), s.NoShrink(true))
	}
}

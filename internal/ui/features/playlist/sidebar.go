package playlist

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The sidebar's playlists, under the library links (PlaylistSidebar.tsx):
// Pinned, Apple Music (Apple's personal mixes, then the playlists added from
// Apple Music or another curator, which cannot be edited) and the user's own
// Playlists with their folders (a SidebarSection slot, stacked in
// the shell's scrolling middle). A pinned playlist shows under Pinned only.
// The sidebar is not a routed page, so its links are rows that push the path
// through env.Nav.

// sidebarContainer is the ActionContainer kind of the sidebar's rows.
const sidebarContainer = "sidebar"

// shuffleGlyph is the shuffle glyph's size over a row's art.
const shuffleGlyph = 14

const (
	// rowArt is a row's picture and rowArtGap the space after it: with the
	// 10 DIP padding, the name starts where the navigation's labels do.
	rowArt    = 20
	rowArtGap = 6
	// springDelay is how long a drag rests on a closed folder before it
	// opens.
	springDelay = 600 * time.Millisecond
	// folderIndent is the indent of each folder level.
	folderIndent = 14
)

// rowArtLeft is where a row's picture starts across, at folder depth depth:
// the row's left padding (the shuffle button's wash is placed from the same
// number, so it lies on the picture).
func rowArtLeft(depth int) float32 { return 10 + float32(depth)*folderIndent }

// rowArtTop is where a row's picture starts down: the row centres it.
func rowArtTop() float32 { return (theme.Current().Metric["nav-row"] - rowArt) / 2 }

// sidebar is the sidebar's UI state: one menu per row that has one, the item
// menus, the lists derived from the tree and the drag's hint. Main thread
// only.
type sidebar struct {
	// ctx is the window's context, taken as the section is made.
	ctx     *ui.Context
	menus   map[string]*kit.Menu
	actions *kit.ActionMenus
	// derived is the sections' lists, replaced by a new one when the tree or
	// the pins change.
	derived *derived
	// hint is where the pointer of a drag of a sidebar playlist is on the
	// row under it (dropOnTreeRow).
	hint *ui.Signal[dropHint]
	// focused is the playlist whose row in the tree has the focus: the tree is
	// made again when it changes (a move), and the new row takes the focus
	// back, as the row kept it when it was the same element.
	focused string
}

func newSidebar() sidebar {
	return sidebar{hint: ui.NewSignal(dropHint{})}
}

// derived is what the sidebar makes of the tree and the pins. Building it
// sorts every playlist by name, so it is kept until the tree or the pins
// change (a refetch brings new slices).
type derived struct {
	ready     bool
	folders   *services.PlaylistFolder
	nFolders  int
	playlists *services.TreePlaylist
	nLists    int
	pins      *services.Pin
	nPins     int

	lists    sidebarLists
	editable map[string]bool
	anyEdit  bool
	// favourites are the library IDs of Apple's Favourite Songs playlist
	// (pinPath sends a pin of one to Library → Favourite songs).
	favourites map[string]bool
}

func firstOf[T any](s []T) *T {
	if len(s) == 0 {
		return nil
	}
	return &s[0]
}

// derive is the sections for tree, with what the pins hide (ready: the pins
// are known; until then nothing is listed, so a pinned playlist does not
// show in its section for a moment first), and the editable playlists by ID.
// It answers the same *derived while its inputs stay the same slices.
func (s *sidebar) derive(tree services.PlaylistTree, pins []services.Pin, ready bool) *derived {
	d := s.derived
	if d != nil && d.ready == ready && d.folders == firstOf(tree.Folders) && d.nFolders == len(tree.Folders) &&
		d.playlists == firstOf(tree.Playlists) && d.nLists == len(tree.Playlists) && d.pins == firstOf(pins) && d.nPins == len(pins) {
		return d
	}
	d = &derived{
		ready:   ready,
		folders: firstOf(tree.Folders), nFolders: len(tree.Folders),
		playlists: firstOf(tree.Playlists), nLists: len(tree.Playlists),
		pins: firstOf(pins), nPins: len(pins),
		editable: map[string]bool{}, favourites: map[string]bool{},
	}
	for _, it := range tree.Playlists {
		if it.Favorited {
			d.favourites[it.Playlist.ID] = true
		}
		if it.Playlist.CanEdit {
			d.editable[it.Playlist.ID] = true
			d.anyEdit = true
		}
	}
	if ready {
		pinned := make(map[string]bool, len(pins))
		for _, pin := range pins {
			pinned[pin.ID] = true
		}
		d.lists = sidebarPlaylists(tree, pinned)
	}
	s.derived = d
	return d
}

// menu is the state of the menu keyed id.
func (s *sidebar) menu(id string) *kit.Menu {
	if s.menus == nil {
		s.menus = map[string]*kit.Menu{}
	}
	m := s.menus[id]
	if m == nil {
		m = &kit.Menu{}
		s.menus[id] = m
	}
	return m
}

// sidebarActions are the item actions' menus of the playlist rows (nil when the
// Env has no registry).
func (p *playlists) sidebarActions() *kit.ActionMenus {
	if p.env.Actions == nil {
		return p.side.actions
	}
	return kit.MenusIn(&p.side.actions, p.env.Actions, nil)
}

// sidebarSection makes the sections of the sidebar's playlists.
func (p *playlists) sidebarSection() {
	p.side.ctx = ui.Current()
	treeQ := ui.NewMemoFunc(func() store.Result[services.PlaylistTree] { return p.tree() }, nil)
	pinsQ := ui.NewMemoFunc(func() store.Result[[]services.Pin] { return p.pins() }, nil)
	pending := ui.NewMemo(func() bool {
		tree, pins := treeQ.Get(), pinsQ.Get()
		return !tree.HasData && tree.Err == nil || !pins.HasData && pins.Err == nil
	})
	pinsOf := ui.NewMemoFunc(func() []services.Pin { return pinsQ.Get().Data }, sameSlice[services.Pin])
	d := ui.NewMemoFunc(func() *derived {
		tree, pins := treeQ.Get(), pinsQ.Get()
		if !tree.HasData {
			return &derived{}
		}
		return p.side.derive(tree.Data, pins.Data, pins.HasData || pins.Err != nil)
	}, func(a, b *derived) bool { return a == b || a != nil && b != nil && a.sameAs(b) })
	p.pinsSection(pinsOf, d)
	p.readOnlySection(config.SidebarAppleSection, i18n.T("Apple Music"), func() []services.TreePlaylist { return d.Get().lists.Apple })
	p.ownSection(d, pending)
	if am := p.sidebarActions(); am != nil {
		am.Popup()
	}
}

// sameSlice reports whether a and b are the same slice (the query hands out
// one until it fetches again).
func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// sameAs reports whether d was made from the same inputs as o (an empty
// derived, made while the tree is unknown, from none).
func (d *derived) sameAs(o *derived) bool {
	return d.ready == o.ready && d.folders == o.folders && d.nFolders == o.nFolders && d.playlists == o.playlists &&
		d.nLists == o.nLists && d.pins == o.pins && d.nPins == o.nPins
}

// hotOf is a reader of whether the pointer is on row or the focus is inside
// it: a row shows its actions then. It takes the row's OnHover.
func hotOf(row ui.Element) func() bool {
	in := ui.NewSignal(false)
	row.OnHover(in.Set)
	return func() bool { return in.Get() || row.FocusWithin() }
}

// never is the reader of a condition that never holds.
func never() bool { return false }

// markCurrent tells assistive technology that row is the page shown while
// active holds.
func markCurrent(row ui.Element, active func() bool) {
	ui.Watch(active, func(on, _ bool) {
		if on {
			row.Current(ui.CurrentPage)
		} else {
			row.Current(ui.CurrentNone)
		}
	})
}

// sideHeading is a section's heading (12 at weight 600 in the muted ink,
// then how many it holds in the faint one; 22 above and 4 below, 20 high)
// with an action at its end.
func sideHeading(title string, count func() int, action func()) {
	ui.Row().Style(style.Width(style.Fill), style.Height(20), style.Align(style.Center), style.Gap(6), style.Padding(0, 4, 0, 10), style.Margin(22, 0, 4, 0)).Children(func() {
		headingTitle(title, count, func() style.Color { return theme.C("ink-muted") })
		ui.Box().Style(style.Grow(1))
		if action != nil {
			action()
		}
	})
}

// headingTitle is a section's name, a heading of its own, and the count
// beside it.
func headingTitle(title string, count func() int, fg func() style.Color) {
	theme.Text(title, "meta").Style(style.TextColor(fg), style.FontWeight(600), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).
		Role(ui.RoleHeading).Level(2)
	ui.Show(func() bool { return count() > 0 }, func() {
		theme.FiguresOf(func() string { return strconv.Itoa(count()) }, "meta").
			Style(style.TextColor(theme.C("ink-faint")), style.SingleLine(true), style.NoShrink(true))
	})
}

// constCount is the count of a section whose size is known as it is made.
func constCount(n int) func() int { return func() int { return n } }

// countPlaylists is how many playlists the tree holds, folders opened.
func countPlaylists(nodes []*treeNode) int {
	n := 0
	for _, node := range nodes {
		if node.Item != nil {
			n++
		}
		n += countPlaylists(node.Children)
	}
	return n
}

// rowFace styles a sidebar row as navLink does: 32 high, 10 across, radius
// md, the page's row on --active in ink at weight 500, a hovered one on
// --hover, and a row a drag is over inverted so where the drop lands is
// unmistakable. It returns the ink for the content, followed.
func rowFace(row ui.Element, hot, active, over func() bool) func() style.Color {
	ink, active_, hover := theme.C("ink"), theme.C("active"), theme.C("hover")
	row.Style(style.Height(theme.Current().Metric["nav-row"]), style.Justify(style.Start), style.Align(style.Center),
		style.Radius(theme.Current().Radius["md"]), style.Cursor(style.CursorPointer),
		style.Background(func() style.Color {
			switch {
			case over():
				return ink
			case active():
				return active_
			case hot():
				return hover
			}
			return style.Transparent
		}))
	return func() style.Color {
		switch {
		case over():
			return theme.C("ground")
		case active(), hot():
			return ink
		}
		return theme.C("ink-muted")
	}
}

// rowContent is a row's picture (20, round for a person) and name.
func (p *playlists) rowContent(art string, round bool, name string, fg func() style.Color, bold func() bool) {
	kit.Artwork(p.env.Art, art, rowArt, kit.ArtOpts{Round: round})
	theme.Text(name, "body").Style(style.TextColor(fg), style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
		style.FontWeight(func() style.Weight {
			if bold() {
				return 500
			}
			return style.Weight(theme.Current().Type["body"].Weight)
		}))
}

// moreMenu is the "more" trigger of row, at its end (a right-click on the row
// and Shift+F10 open the same menu): invisible until the row is
// hovered or has the focus within, and shown while its menu is open, and the
// menu of items (kit.Menu, 192 wide).
func (p *playlists) moreMenu(row ui.Element, key, label string, hot func() bool, items func() []kit.MenuItem) {
	m := p.side.menu(key)
	m.OpenOn(row) // a right-click on the row opens it too
	ui.Box().Key("more:"+key).Style(style.Position(style.Absolute), style.Top(4), style.Right(4)).Children(func() {
		btn := kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Icon: "ellipsis", A11yLabel: label}).Key("btn")
		btn.Role(ui.RoleMenuButton).HasPopup(ui.PopupMenu).Expanded(m.IsOpen)
		btn.Style(style.Opacity(func() float32 {
			if hot() || m.IsOpen() || btn.FocusWithin() {
				return 1
			}
			return 0
		}))
		btn.OnClick(func() {
			if m.IsOpen() {
				m.Close()
			} else {
				m.OpenFrom(btn.FocusVisible())
			}
		})
		m.Show(kit.MenuOpts{ID: key, Label: label, Width: 192}, btn, items)
	})
}

// Pinned.

// pinPath is where a pin opens: its library page (a song opens its album);
// "" when there is none or the page is not ported.
func (p *playlists) pinPath(pin services.Pin) string {
	switch pin.Kind {
	case "playlist":
		if p.side.derived != nil && p.side.derived.favourites[pin.ID] {
			return favouritesPath
		}
		return "/playlist/" + pin.ID
	case "album":
		return p.routeOr("/album/" + pin.ID)
	case "artist":
		return p.routeOr("/artist/" + pin.ID)
	}
	if pin.AlbumID != "" {
		return p.routeOr("/album/" + pin.AlbumID)
	}
	return ""
}

func (p *playlists) routeOr(path string) string {
	if p.env.Routed(path) {
		return path
	}
	return ""
}

// pinsOffered reports whether a drag in progress holds library items that
// can be pinned.
func pinsOffered(pins []services.Pin) bool {
	return kit.DragActive(func(d *kit.DragPayload) bool { return len(pinnable(d, pins)) > 0 })
}

// pinsSection is Pinned: the pins, and while library items that can be
// pinned are dragged a dashed "Pin here" zone, even when nothing is pinned
// yet. The whole section takes the drop. It is made at once and hidden while
// it shows nothing: a section made as the drag starts is gone as the drag
// ends, before MyGo hands it the drop.
func (p *playlists) pinsSection(pinsOf *ui.Memo[[]services.Pin], d *ui.Memo[*derived]) {
	shown := ui.NewMemo(func() bool { pins := pinsOf.Get(); return len(pins) > 0 || pinsOffered(pins) })
	sec := ui.Column().Key("section:pinned").Style(style.Width(style.Fill)).Hidden(func() bool { return !shown.Get() })
	over := p.dropOnPins(sec, pinsOf.Peek)
	sec.Children(func() {
		sideHeading(i18n.T("Pinned"), func() int { return len(pinsOf.Get()) }, nil)
		ui.Column().Key("pins").Style(style.Width(style.Fill), style.Gap(2)).Role(ui.RoleList).Label(i18n.T("Pinned")).Children(func() {
			type pinsKey struct {
				pins *services.Pin
				n    int
				d    *derived
			}
			ui.DynamicOn(func() pinsKey { pins := pinsOf.Get(); return pinsKey{firstOf(pins), len(pins), d.Get()} }, func(k pinsKey) {
				pins, dv := pinsOf.Peek(), k.d
				for i, pin := range pins {
					// Moving up one place puts the pin after the one two above it.
					upAfter, canUp := "", i > 0
					if i >= 2 {
						upAfter = pins[i-2].ID
					}
					p.pinRow(pin, i+1, len(pins), upAfter, canUp, dv.editable[pin.ID] && pin.Kind == "playlist")
				}
			})
			ui.Show(func() bool { return pinsOffered(pinsOf.Get()) }, func() {
				p.dropZone("pin-here", "pin", i18n.T("Pin here"), over, nil)
			})
		})
	})
}

// dropZone is a dashed row shown only while a drag it takes is in progress;
// it inverts while the drag is over it (over, or what on, which makes the row
// a drop target, reports).
func (p *playlists) dropZone(key, icon, label string, over func() bool, on func(ui.Element) func() bool) ui.Element {
	tk := theme.Current()
	z := ui.Row().Key(key).Style(style.Width(style.Fill), style.Height(tk.Metric["nav-row"]), style.Padding(0, 10, 0, 10), style.Gap(10), style.Align(style.Center),
		style.Radius(tk.Radius["md"]), style.BorderWidth(1), style.BorderStyle(style.Dashed)).Role(ui.RoleListItem)
	if on != nil {
		over = on(z)
	}
	z.Style(style.BorderColor(func() style.Color {
		if over() {
			return theme.C("ink")
		}
		return theme.C("control-line")
	}), style.Background(func() style.Color {
		if over() {
			return theme.C("ink")
		}
		return style.Transparent
	}))
	fg := func() style.Color {
		if over() {
			return theme.C("ground")
		}
		return theme.C("ink-muted")
	}
	z.Children(func() {
		theme.Glyph(icon, 16, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}).Style(style.TextColor(fg))
		theme.Text(label, "body").Style(style.TextColor(fg), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
	})
	return z
}

// pinClick is what choosing a pin does.
type pinClick int

const (
	// pinInert does nothing: the pin is set to Open and its page is not
	// ported (it never plays instead).
	pinInert pinClick = iota
	pinOpen
	pinPlay
	pinShuffle
)

// clickOf is what choosing pin does, given where it opens (pinPath). An
// artist always opens (there is no artist player to honour Play or Shuffle),
// and a pin set to Open with no page does nothing.
func clickOf(pin services.Pin, path string) pinClick {
	switch {
	case pin.Kind == "artist", pin.Action == "drillIn":
		if path == "" {
			return pinInert
		}
		return pinOpen
	case pin.Action == "shuffle":
		return pinShuffle
	}
	return pinPlay
}

// pinShuffles reports whether a pin holds a queue that Shift+Enter and the
// shuffle glyph over its art can shuffle (a playlist or an album; a song is
// one track and an artist has no player).
func pinShuffles(pin services.Pin) bool { return pin.Kind == "playlist" || pin.Kind == "album" }

// pinRow is one pin: a link (it opens), a button (it plays or shuffles, with
// its glyph at the row's end) or, for an Open pin with no page, a row that
// does nothing, with a "More for <name>" menu. A playlist or album pin has
// the shuffle glyph over its art and shuffles on Shift+Enter. A pinned
// playlist the user can edit takes drops like its row would.
func (p *playlists) pinRow(pin services.Pin, pos, size int, upAfter string, canUp, editable bool) {
	path := p.pinPath(pin)
	click := clickOf(pin, path)
	wrap := ui.Row().Key("pin:"+pin.ID).Style(style.Width(style.Fill)).Role(ui.RoleListItem).PositionInSet(pos, size)
	over := p.dropOnPlaylist(wrap, "pin:"+pin.ID, pin.ID, pin.Name, editable)
	hot := hotOf(wrap)
	wrap.Children(func() {
		var row ui.Element
		active := never
		switch click {
		case pinOpen:
			row = ui.ButtonBase().Key("open").Role(ui.RoleLink).Label(pin.Name)
			active = func() bool { return p.env.Nav != nil && p.env.Nav.Path() == path }
		case pinInert:
			row = ui.ButtonBase().Key("open").Label(pin.Name).AccessDisabled(true)
		default:
			// The words a screen reader adds: what choosing it does.
			suffix := i18n.T(", plays")
			if click == pinShuffle {
				suffix = i18n.T(", shuffles")
			}
			row = ui.ButtonBase().Key("open").Label(pin.Name + suffix)
		}
		row.Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 32, 0, rowArtLeft(0)), style.Gap(rowArtGap))
		fg := rowFace(row, hot, active, over)
		if click == pinInert {
			row.Style(style.Cursor(style.CursorDefault))
		}
		markCurrent(row, active)
		row.OnClick(func() {
			switch click {
			case pinOpen:
				p.env.Nav.Push(path)
			case pinPlay, pinShuffle:
				p.playPin(pin.ID, pin.Name, click == pinShuffle)
			}
		})
		if pinShuffles(pin) {
			row.OnShortcut(ui.Shift, ui.KeyEnter, func() {
				if p.shuffleReason(-1) == "" {
					p.playPin(pin.ID, pin.Name, true)
				}
			})
		}
		row.Children(func() { p.rowContent(pin.Art.Small, pin.Kind == "artist", pin.Name, fg, active) })
		if pinShuffles(pin) {
			p.shuffleButton(pin.ID, pin.Name, -1, rowArtLeft(0), hot)
		}

		menuKey := "pin:" + pin.ID
		if click == pinPlay || click == pinShuffle {
			m := p.side.menu(menuKey)
			p.pinCue(click, func() bool { return hot() || m.IsOpen() })
		}

		p.moreMenu(row, menuKey, i18n.T("More for {pinName}", "pinName", pin.Name), hot, func() []kit.MenuItem {
			return p.pinMenu(pin, path, click == pinOpen, upAfter, canUp)
		})
	})
}

// pinCue is the glyph at the end of a pin that plays or shuffles on a click:
// the play triangle or the shuffle glyph, in the faint ink, so the row does
// not read as a link. It gives way to the More button while the row is hot.
func (p *playlists) pinCue(click pinClick, hide func() bool) {
	const size = 12
	box := ui.Box().Key("cue").Style(style.Position(style.Absolute), style.Top((theme.Current().Metric["nav-row"]-size)/2), style.Right(10)).IgnoreInput(true)
	kit.Fade(box, func() bool { return !hide() })
	box.Children(func() {
		o := theme.GlyphOpts{Color: theme.C("ink-faint")}
		if click == pinShuffle {
			theme.Glyph("shuffle", size, o)
			return
		}
		kit.PlayGlyph(size, o)
	})
}

// pinMenu is a pin's menu: what choosing it does (a radio group of what the
// pin's kind can honour: an artist always opens, so it has none; Open is off
// for a pin whose page is not ported, and checked when that is the choice,
// since choosing the pin then does nothing), Open or Go to album for a pin
// that does not open on a click, Move up (not for the first) and Unpin.
func (p *playlists) pinMenu(pin services.Pin, path string, opens bool, upAfter string, canUp bool) []kit.MenuItem {
	choose := func(action string) func() {
		return func() {
			if pin.Action == action {
				return
			}
			p.run(i18n.T("Couldn't change the pin"),
				func(ctx context.Context) error { return p.api.SetPinAction(ctx, pin.ID, action) }, nil)
		}
	}
	var items []kit.MenuItem
	if pin.Kind != "artist" {
		items = []kit.MenuItem{
			{Key: "when", Kind: kit.MenuLabel, Label: i18n.T("When chosen")},
			{Key: "play", Kind: kit.MenuRadio, Label: i18n.T("Play"), Checked: pin.Action != "shuffle" && pin.Action != "drillIn", Run: choose("play")},
			{Key: "shuffle", Kind: kit.MenuRadio, Label: i18n.T("Shuffle"), Checked: pin.Action == "shuffle", Run: choose("shuffle")},
			{Key: "drillIn", Kind: kit.MenuRadio, Label: i18n.T("Open"), Checked: pin.Action == "drillIn", Disabled: path == "", Run: choose("drillIn")},
			{Key: "sep", Kind: kit.MenuSeparator},
		}
	}
	if path != "" && !opens {
		label := i18n.T("Open")
		if pin.Kind == "song" {
			label = i18n.T("Go to album")
		}
		items = append(items, kit.MenuItem{Key: "open", Label: label, Run: func() { p.env.Nav.Push(path) }})
	}
	if canUp {
		items = append(items, kit.MenuItem{Key: "up", Label: i18n.T("Move up"), Run: func() {
			p.run(i18n.T("Couldn't move the pin"),
				func(ctx context.Context) error { return p.api.MovePin(ctx, pin.ID, upAfter) }, nil)
		}})
	}
	return append(items, kit.MenuItem{Key: "unpin", Label: i18n.T("Unpin"), Run: func() { p.unpin(pin.ID, pin.Name) }})
}

// Playlist rows.

// playlistRow is a library playlist: a link to its page (indented by its
// folder depth) with its art, the item actions' "more" menu, and a drop
// target when the user can edit it. A row of the user's own playlists (own;
// next is the playlist listed after it, "") can be dragged to move it and
// takes another sidebar row's drop as a place (dropOnTreeRow); Alt+↑ and
// Alt+↓ on it move it up and down.
func (p *playlists) playlistRow(item services.TreePlaylist, depth, pos, size int, own bool, next string) {
	pl := item.Playlist
	path := "/playlist/" + pl.ID
	wrap := ui.Row().Key("playlist:"+pl.ID).Style(style.Width(style.Fill)).Role(ui.RoleListItem).PositionInSet(pos, size)
	over, zone := never, func() dropZone { return zoneOnto }
	if own {
		over, zone = p.dropOnTreeRow(wrap, item, next)
	} else {
		over = p.dropOnPlaylist(wrap, "playlist:"+pl.ID, pl.ID, pl.Name, pl.CanEdit)
	}
	hot := hotOf(wrap)
	wrap.Children(func() {
		active := func() bool { return p.env.Nav != nil && p.env.Nav.Path() == path }
		var fg func() style.Color
		opts := kit.DragOpts{
			Key: pl.ID, Scope: &p.side, Art: p.env.Art, Row: true, Button: true,
			Outer: func(w ui.Element) { w.Style(style.Grow(1), style.MinWidth(0)) },
			Source: func(s ui.Element) {
				s.Role(ui.RoleLink).Label(pl.Name).Style(style.Padding(0, 32, 0, rowArtLeft(depth)), style.Gap(rowArtGap))
				fg = rowFace(s, hot, active, func() bool { return over() && zone() == zoneOnto })
				markCurrent(s, active)
			},
		}
		if own {
			opts.Payload = func() *kit.DragPayload { return p.sidebarPayload(pl, pos-1) }
		}
		_, row := kit.DragItem(opts, func(_, _ ui.Element) {
			p.rowContent(pl.Art.Small, false, pl.Name, fg, active)
		})
		row.OnClick(func() { p.env.Nav.Push(path) })
		// Shift+Enter on the focused row shuffles it (Enter opens it).
		row.OnShortcut(ui.Shift, ui.KeyEnter, func() {
			if p.shuffleReason(pl.TrackCount) == "" {
				p.playPin(pl.ID, pl.Name, true)
			}
		})
		if own {
			row.OnShortcut(ui.Alt, ui.KeyUp, func() { p.nudge(pl.ID, -1) })
			row.OnShortcut(ui.Alt, ui.KeyDown, func() { p.nudge(pl.ID, 1) })
			row.OnFocus(func(on bool) {
				switch {
				case on:
					p.side.focused = pl.ID
				case p.side.focused == pl.ID:
					p.side.focused = ""
				}
			})
			if p.side.focused == pl.ID {
				row.AutoFocus()
			}
		}

		p.shuffleButton(pl.ID, pl.Name, pl.TrackCount, rowArtLeft(depth), hot)
		if am := p.sidebarActions(); am != nil {
			ui.Box().Key("more").Style(style.Position(style.Absolute), style.Top(4), style.Right(4)).Children(func() {
				am.Trigger(row, kit.ActionTarget{
					Item: kit.PlaylistItem(pl), Name: pl.Name, Key: pl.ID,
					Container: &kit.ActionContainer{Kind: sidebarContainer, ID: pl.ID},
				}, kit.TriggerOpts{Visible: hot})
			})
		}
		ui.Show(func() bool { return over() && zone() != zoneOnto }, func() { dropLine(zone, depth, wrap) })
	})
}

// dropLine is the 2 DIP line in the gap above a row (zoneBefore) or below
// it (zoneAfter) where a dragged playlist would land.
func dropLine(zone func() dropZone, depth int, row ui.Element) {
	ui.Box().Key("slot").Style(style.Position(style.Absolute), style.Left(rowArtLeft(depth)), style.Right(8), style.Height(2), style.Radius(1),
		style.Background(theme.C("ink")),
		style.Top(func() float32 {
			if zone() != zoneAfter {
				return -2
			}
			if h := row.Bounds().H; h > 0 {
				return h
			}
			return theme.Current().Metric["nav-row"]
		})).IgnoreInput(true).Role(ui.RoleNone)
}

// shuffleReason is why a playlist of songs songs (negative: not known, as a
// pin's) cannot be shuffled now, "" when it can: it holds no songs, or Apple rejected the credentials (playback is paused
// until the user signs in again). A Widevine CDM still downloading is not
// one: playing is what retries it. It is followed.
func (p *playlists) shuffleReason(songs int) string {
	switch {
	case songs == 0:
		return i18n.T("No songs to play")
	case p.env.Play != nil && p.env.Play.State().AuthRequired:
		return i18n.T("Sign in again to play")
	}
	return ""
}

// shuffleButton is a playlist or album row's shuffle control, over its artwork
// (left: where the artwork starts): the shuffle glyph (the play triangle is for
// what plays in order) in ink on a wash of the ground, so it
// reads on any cover and is not amber (amber marks what plays). It is a
// sibling of the row's link, not inside it. It fades in while the row is
// hovered or has the focus within and takes no input while hidden. It is no
// Tab stop (the list has a row, and its More button, per item already): the
// menu's Shuffle and Shift+Enter are the keyboard's ways. A playlist that
// cannot play shows it in faint ink with the reason as its tooltip.
func (p *playlists) shuffleButton(id, plName string, songs int, left float32, hot func() bool) {
	name := i18n.T("Shuffle {playlist}", "playlist", plName)
	reason := func() string { return p.shuffleReason(songs) }
	btn := ui.ButtonBase().Key("shuffle").Style(style.Position(style.Absolute), style.Left(left), style.Top(rowArtTop()), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(theme.Current().Radius["sm"]), style.Cursor(style.CursorPointer), style.Background(kit.ArtworkWash(true)), style.Width(rowArt), style.Height(rowArt)).
		Label(name).TabStop(false).IgnoreInput(func() bool { return !hot() })
	kit.Fade(btn, hot)
	btn.Children(func() {
		theme.Glyph("shuffle", shuffleGlyph, theme.GlyphOpts{Color: theme.C("ink"), Inherit: true}).Style(style.TextColor(func() style.Color {
			if reason() != "" {
				return theme.C("ink-faint")
			}
			return theme.C("ink")
		}))
	})
	btn.AccessDisabled(func() bool { return reason() != "" })
	kit.TooltipDescribed(btn, func() string {
		if r := reason(); r != "" {
			return name + "\n" + r
		}
		return name
	}, reason)
	btn.OnClick(func() {
		if reason() == "" {
			p.playPin(id, plName, true)
		}
	})
}

// readOnlySection is a flat list of library playlists the user cannot edit:
// no folders, no drops, no "New playlist". Its heading is a button that
// folds the list shut (kept across restarts; every section starts open);
// the folded list is not built. A section with no playlists is omitted.
func (p *playlists) readOnlySection(id, title string, items func() []services.TreePlaylist) {
	ui.DynamicOn(func() int { return len(items()) }, func(int) {
		n := len(items())
		if n == 0 {
			return
		}
		folded := func() bool { return p.prefs.Collapsed(id) }
		ui.Column().Key("section:" + id).Style(style.Width(style.Fill)).Children(func() {
			// The heading and the button that folds the list are siblings: MyGo
			// reads a heading as one piece, so a button inside it would be out
			// of reach of a screen reader. The title is drawn over the button
			// (the pointer goes through it) and is the section's heading.
			var fold ui.Element
			ui.Row().Key("head").Style(style.Width(style.Fill), style.Height(20), style.Margin(22, 0, 4, 0)).Children(func() {
				hover := ui.NewSignal(false)
				fold = ui.ButtonBase().Key("fold").Role(ui.RoleDisclosure).Label(title).Expanded(func() bool { return !folded() }).
					Style(style.Width(style.Fill), style.Height(20), style.Padding(0, 10), style.Align(style.Center), style.Radius(theme.Current().Radius["md"]), style.Cursor(style.CursorPointer))
				fold.OnHover(hover.Set)
				fg := func() style.Color {
					if hover.Get() {
						return theme.C("ink")
					}
					return theme.C("ink-muted")
				}
				fold.OnClick(func() { p.prefs.ToggleCollapsed(id) })
				ui.Row().Key("title").Style(style.Position(style.Absolute), style.Left(10), style.Right(34), style.Top(0), style.Bottom(0), style.Align(style.Center), style.Gap(6)).IgnoreInput(true).Children(func() {
					headingTitle(title, constCount(n), fg)
				})
				fold.Children(func() {
					ui.Box().Style(style.Grow(1))
					ui.Show(folded, func() {
						theme.Glyph("chevron-right", 14, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}).Style(style.TextColor(fg))
					}, func() {
						theme.Glyph("chevron-down", 14, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}).Style(style.TextColor(fg))
					})
				})
			})
			ui.Show(func() bool { return !folded() }, func() {
				list := ui.Column().Key("list").Style(style.Width(style.Fill), style.Gap(2)).Role(ui.RoleList).Label(title)
				list.Children(func() {
					for i, it := range items() {
						p.playlistRow(it, 0, i+1, n, false, "")
					}
				})
				fold.Controls(list)
			})
		})
	})
}

// Playlists.

// ownSection is Playlists: the user's own playlists in their folders under
// a heading with the "New playlist or folder" menu, and, while addable items
// are dragged, a dashed "New playlist" drop row. pending: the tree or the
// pins are not known yet (no empty message then); anyEditable: the user has
// playlists they can edit (they are all pinned when none is listed).
func (p *playlists) ownSection(d *ui.Memo[*derived], pending *ui.Memo[bool]) {
	section := ui.Column().Key("section:playlists").Style(style.Width(style.Fill))
	p.dropOnLevel(section, "level:top", "")
	section.Children(func() {
		sideHeading(i18n.T("Playlists"), func() int { return countPlaylists(d.Get().lists.Own) }, p.newMenu())
		p.dropZone("new-playlist", "list-plus", i18n.T("New playlist"), never, p.dropOnNewPlaylist).
			Hidden(func() bool { return !kit.DragActive(addable) })
		ui.DynamicOn(func() ownKey {
			dv := d.Get()
			return ownKey{dv, len(dv.lists.Own) > 0, !pending.Get()}
		}, func(k ownKey) {
			switch {
			case k.listed:
				p.treeLevel(k.d.lists.Own, 0)
			case k.settled:
				msg := i18n.T("Your playlists appear here.")
				if k.d.anyEdit {
					msg = i18n.T("All your playlists are pinned above.")
				}
				theme.Text(msg, "meta").Style(style.TextColor(theme.C("ink-faint")), style.Padding(0, 10))
			}
		})
	})
}

// ownKey is what the user's own playlists show of the sidebar's lists.
type ownKey struct {
	d       *derived
	listed  bool
	settled bool
}

// newMenu is the heading's "New playlist or folder" (+) button and its menu.
func (p *playlists) newMenu() func() {
	return func() {
		m := p.side.menu("new")
		label := i18n.T("New playlist or folder")
		btn := kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Icon: "plus", A11yLabel: label}).Key("new")
		btn.Role(ui.RoleMenuButton).HasPopup(ui.PopupMenu).Expanded(m.IsOpen)
		btn.OnClick(func() {
			if m.IsOpen() {
				m.Close()
			} else {
				m.OpenFrom(btn.FocusVisible())
			}
		})
		m.Show(kit.MenuOpts{ID: "new", Label: label, Width: 176}, btn, func() []kit.MenuItem {
			return []kit.MenuItem{
				{Key: "playlist", Label: i18n.T("New playlist"), Run: func() { p.dialogs.show(dialogState{kind: dialogCreate}) }},
				{Key: "folder", Label: i18n.T("New folder…"), Run: func() { p.dialogs.show(dialogState{kind: dialogFolder}) }},
			}
		})
	}
}

// treeLevel builds a level of the folder tree.
func (p *playlists) treeLevel(nodes []*treeNode, depth int) {
	list := ui.Column().Key("level").Style(style.Width(style.Fill), style.Gap(2)).Role(ui.RoleList)
	if depth == 0 {
		list.Label(i18n.T("Playlists")).
			Description(i18n.T("Drag a playlist to reorder it or to move it into a folder, or press Alt+↑ and Alt+↓ on it. Its menu also moves it."))
	}
	list.Children(func() {
		for i, n := range nodes {
			if n.Folder != nil {
				p.folderRow(n, depth, i+1, len(nodes))
				continue
			}
			next := ""
			if i+1 < len(nodes) && nodes[i+1].Item != nil {
				next = nodes[i+1].Item.Playlist.ID
			}
			p.playlistRow(*n.Item, depth, i+1, len(nodes), true, next)
		}
	})
}

// springOpen opens the closed folder f once a drag has rested on its row for
// springDelay, so its playlists can take the drop; leaving cancels. It adds to
// the row's drag handlers beside the drop target's.
func (p *playlists) springOpen(row ui.Element, id string) {
	c := p.side.ctx
	var cancel func()
	row.OnDragOver(func(_ *kit.DragPayload, over bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if !over {
			return
		}
		cancel = c.After(springDelay, func() {
			cancel = nil
			p.prefs.SetFolderOpen(id, true)
		})
	})
}

// folderRow is a folder: a button that opens and closes it (open: the open
// folder icon; kept across restarts), its "More for the folder" menu, and
// below it, when open, its contents or why there are none. A drag of a
// sidebar playlist onto it moves the playlist in; a drag resting on a closed
// one opens it.
func (p *playlists) folderRow(n *treeNode, depth, pos, size int) {
	f := *n.Folder
	open := func() bool { return p.prefs.FolderOpen(f.ID) }
	pad := float32(depth) * folderIndent
	ui.Column().Key("folder:"+f.ID).Style(style.Width(style.Fill), style.Gap(2)).Role(ui.RoleListItem).PositionInSet(pos, size).Children(func() {
		wrap := ui.Row().Key("row").Style(style.Width(style.Fill))
		hot := hotOf(wrap)
		wrap.Children(func() {
			row := ui.ButtonBase().Key("toggle").Role(ui.RoleDisclosure).Label(f.Name).Expanded(open).
				Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 32, 0, rowArtLeft(depth)), style.Gap(rowArtGap))
			// The button is the drop target, as it is the element springOpen
			// asks about: MyGo reports a drag over the innermost one.
			fg := rowFace(row, hot, never, p.dropOnFolder(row, f))
			p.springOpen(row, f.ID)
			row.OnClick(func() { p.prefs.ToggleFolder(f.ID) })
			row.Children(func() {
				ui.Row().Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Show(open, func() {
						theme.Glyph("folder-open", 16, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}).Style(style.TextColor(fg))
					}, func() {
						theme.Glyph("folder-closed", 16, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}).Style(style.TextColor(fg))
					})
				})
				theme.Text(f.Name, "body").Style(style.TextColor(fg), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Box().Style(style.Grow(1))
				ui.Show(open, func() {
					theme.Glyph("chevron-down", 14, theme.GlyphOpts{Color: theme.C("ink-faint")})
				}, func() {
					theme.Glyph("chevron-right", 14, theme.GlyphOpts{Color: theme.C("ink-faint")})
				})
			})
			p.moreMenu(row, "folder:"+f.ID, i18n.T("More for the folder {folderName}", "folderName", f.Name), hot, func() []kit.MenuItem {
				return p.folderMenu(f, len(n.Children)+n.Hidden > 0)
			})
		})
		ui.Show(open, func() {
			if len(n.Children) > 0 {
				// A hairline under the folder's icon runs down its contents, so
				// where the folder ends is plain.
				guide := ui.Column().Key("contents").Style(style.Width(style.Fill))
				guide.Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.Fill(ui.Rect{X: r.X + 19.5 + pad, Y: r.Y + 2, W: 1, H: max(0, r.H-4)}, theme.C("line"), 0)
				})
				p.dropOnLevel(guide, "level:"+f.ID, f.ID)
				guide.Children(func() { p.treeLevel(n.Children, depth+1) })
				return
			}
			msg := i18n.T("Empty folder")
			if n.Hidden > 0 {
				msg = i18n.T("{hidden, plural, one {Its playlist is listed in another section} other {Its # playlists are listed in other sections}}", "hidden", n.Hidden)
			}
			theme.Text(msg, "meta").Style(style.TextColor(theme.C("ink-faint")), style.Padding(6, 10, 6, 36+pad))
		})
	})
}

// folderMenu is a folder's menu: New playlist here, Rename…, and Delete…,
// which is disabled while the folder holds playlists (its own or ones listed
// in another section).
func (p *playlists) folderMenu(f services.PlaylistFolder, holds bool) []kit.MenuItem {
	del := kit.MenuItem{Key: "delete", Label: i18n.T("Delete…"), Run: func() { p.deleteFolder(f.ID, f.Name) }}
	if holds {
		del.Label, del.Disabled = i18n.T("Delete (move its playlists out first)"), true
	}
	return []kit.MenuItem{
		{Key: "new", Label: i18n.T("New playlist here"), Run: func() {
			p.dialogs.show(dialogState{kind: dialogCreate, folderID: f.ID})
		}},
		{Key: "rename", Label: i18n.T("Rename…"), Run: func() {
			p.dialogs.show(dialogState{kind: dialogFolder, folder: &f})
		}},
		del,
	}
}

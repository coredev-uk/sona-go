package main

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

func init() {
	register(section{name: "Overlays / Dialog and Confirm", build: overlaysDialogs})
	register(section{name: "Overlays / Menu and Popover", build: overlaysMenus})
	register(section{name: "Overlays / Actions", build: overlaysActions})
	register(section{name: "Overlays / Toasts", build: overlaysToasts})
	register(section{name: "Overlays / Command palette", build: overlaysPalette})
}

var overlaysState = struct {
	dialog, popover *ui.Signal[bool]
	confirmed       *ui.Signal[string]
	menu            kit.Menu
	ctx             kit.Menu
	checked         *ui.Signal[bool]
	radio           *ui.Signal[int]
	palette         kit.Palette
	ran             *ui.Signal[string]
	am              *kit.ActionMenus
	reg             *kit.ActionRegistry
	sel             *gallerySelection
}{
	dialog: ui.NewSignal(false), popover: ui.NewSignal(false), confirmed: ui.NewSignal(""),
	checked: ui.NewSignal(false), radio: ui.NewSignal(0), ran: ui.NewSignal(""),
}

// gallerySelection treats the first and last rows as a multi-selection, so
// the menu of either shows the bulk actions.
type gallerySelection struct{ rows []kit.Item }

func (s *gallerySelection) GroupWith(key string) ([]kit.Item, []int, bool) {
	if len(s.rows) < 2 || (key != s.rows[0].ID() && key != s.rows[len(s.rows)-1].ID()) {
		return nil, nil, false
	}
	return []kit.Item{s.rows[0], s.rows[len(s.rows)-1]}, []int{0, len(s.rows) - 1}, true
}

// ranNote shows what the last action or command did, once there is one.
func ranNote() {
	s := &overlaysState
	ui.Show(func() bool { return s.ran.Get() != "" }, func() { theme.Text(s.ran, "secondary").Style(style.TextColor(theme.C("ink-muted"))) })
}

func overlaysDialogs(_ *gallery) {
	s := &overlaysState
	kit.OverlayLayer()
	note("kit.Dialog: scrim black at 50 % (70 % in dark), centred panel, X Close, Escape and scrim click close, focus returns to the opener.")
	panel(func() {
		ui.Row().Style(style.Gap(12)).Children(func() {
			kit.Button("Rename playlist…", kit.ButtonOpts{Variant: kit.Outline}).Key("open-dialog").OnClick(func() { s.dialog.Set(true) })
			kit.Button("Delete from library…", kit.ButtonOpts{Variant: kit.Destructive}).Key("open-confirm").OnClick(func() {
				kit.Confirm(kit.ConfirmOptions{
					Title: "Delete “OK Computer” from your library?", Body: "It also leaves any playlists it's in.",
					ConfirmLabel: "Delete", Destructive: true,
				}, func(ok bool) {
					s.confirmed.Set(map[bool]string{true: "confirmed", false: "cancelled"}[ok])
				})
			})
			ui.Show(func() bool { return s.confirmed.Get() != "" }, func() { theme.Text(s.confirmed, "secondary").Style(style.TextColor(theme.C("ink-muted"))) })
		})
	})
	name := ui.NewSignal("Evening")
	kit.Dialog(s.dialog, kit.DialogOpts{Title: "Rename playlist", Description: "Pick a name that says what is in it."}, func() {
		ui.TextInput(name).Label("Name")
		kit.DialogFooter(s.dialog, true, func() {
			kit.Button("Save", kit.ButtonOpts{Size: kit.SizeSM}).Key("save").OnClick(func() { s.dialog.Set(false) })
		})
	})
}

func overlaysMenus(_ *gallery) {
	s := &overlaysState
	note("kit.Menu: arrows, Home/End and type-ahead move; Right opens a sub-menu; Escape closes and the focus goes back to the trigger.")
	items := func() []kit.MenuItem {
		checked, radio := s.checked.Get(), s.radio.Get()
		return []kit.MenuItem{
			{Key: "label", Kind: kit.MenuLabel, Label: "View"},
			{Key: "queue", Kind: kit.MenuCheckbox, Label: "Show queue", Checked: checked, Hint: "Ctrl+Q", Run: func() { s.checked.Set(!checked) }},
			{Key: "sep", Kind: kit.MenuSeparator},
			{Key: "r0", Kind: kit.MenuRadio, Label: "Compact", Checked: radio == 0, Run: func() { s.radio.Set(0) }},
			{Key: "r1", Kind: kit.MenuRadio, Label: "Roomy", Checked: radio == 1, Run: func() { s.radio.Set(1) }},
			{Key: "sub", Kind: kit.MenuSub, Label: "Sort by", Sub: []kit.MenuItem{{Key: "t", Label: "Title"}, {Key: "a", Label: "Artist"}}},
			{Key: "off", Label: "Disabled", Disabled: true},
			{Key: "del", Label: "Delete", Icon: "trash", Destructive: true},
		}
	}
	panel(func() {
		ui.Row().Style(style.Gap(12)).Children(func() {
			more := kit.Button("Menu", kit.ButtonOpts{Variant: kit.Outline, Icon: "ellipsis"}).Key("menu-trigger")
			more.OnClick(func() {
				if s.menu.IsOpen() {
					s.menu.Close()
				} else {
					s.menu.OpenFrom(more.FocusVisible())
				}
			})
			s.menu.Show(kit.MenuOpts{ID: "gallery-menu", Label: "Menu", Width: 224}, more, items)

			area := ui.Box().Key("ctx").Style(style.Width(240), style.Height(64), style.Radius(8), style.BorderWidth(1), style.BorderColor(theme.C("line")), style.Align(style.Center), style.Justify(style.Center)).Focusable().Label("Right-click here")
			s.ctx.OpenOn(area)
			area.Children(func() { text("Right-click here", "secondary").Style(style.TextColor(theme.C("ink-muted"))) })
			s.ctx.Show(kit.MenuOpts{ID: "gallery-ctx", Label: "Context menu", Width: 224}, area, items)

			pop := kit.Button("Popover", kit.ButtonOpts{Variant: kit.Outline}).Key("pop")
			pop.OnClick(func() { s.popover.Update(func(o bool) bool { return !o }) })
			kit.Popover(pop, s.popover, kit.PopoverOpts{}, func() {
				text("Popover", "heading").Style(style.TextColor(theme.C("ink")))
				note("Opens below its anchor; a press outside or Escape closes it.")
			})
		})
	})
}

func overlaysActions(_ *gallery) {
	s := &overlaysState
	if s.reg == nil {
		rating := kit.MenuData{ID: "rating", Load: func(context.Context, []kit.Item) any { return 1 }}
		s.reg = kit.NewActionRegistry(
			kit.ActionDef{
				ID: "player.play-next", Target: kit.KindSong, Group: kit.GroupQueue, Order: 10, Icon: "list-start",
				Label: func(*kit.ActionContext) string { return "Play next" }, Run: func(a *kit.ActionContext) { s.ran.Set("Play next: " + a.Item().Name()) },
			},
			kit.ActionDef{
				ID: "player.add-to-queue", Target: kit.KindSong, Group: kit.GroupQueue, Order: 20, Icon: "list-end",
				Label:          func(*kit.ActionContext) string { return "Play last" },
				DisabledReason: func(*kit.ActionContext) string { return "Not available while listening to a live station" },
				Run:            func(*kit.ActionContext) {},
			},
			kit.ActionDef{
				ID: "library.favorite.song", Target: kit.KindSong, Group: kit.GroupRating, Order: 10, Icon: "star", Data: []kit.MenuData{rating},
				Label: func(a *kit.ActionContext) string {
					if v, _ := kit.DataOf[int](a, rating); v == 1 {
						return "Undo favourite"
					}
					return "Favourite"
				},
				Filled: func(a *kit.ActionContext) bool { v, _ := kit.DataOf[int](a, rating); return v == 1 },
				Run:    func(*kit.ActionContext) {},
			},
		)
		s.reg.SetPoster(func(fn func()) { fn() }) // the gallery has no window to post to: the loads are instant
		s.sel = &gallerySelection{}
		for _, name := range []string{"Airbag", "Paranoid Android", "Karma Police"} {
			s.sel.rows = append(s.sel.rows, kit.SongItem(services.Song{ID: name, Name: name}))
		}
		s.reg.Register(kit.ActionDef{
			ID: "player.play-next.many", Target: kit.KindSelection, Kinds: []kit.ItemKind{kit.KindSong},
			Group: kit.GroupQueue, Order: 10, Icon: "list-start",
			Label: func(*kit.ActionContext) string { return "Play next" },
			Run:   func(a *kit.ActionContext) { s.ran.Set("Play next: " + kit.DescribeItems(a.Items)) },
		})
		s.am = kit.NewActionMenus(s.reg, s.sel)
	}
	note("kit.ActionMenus: the row's More button (hover), right-click and Shift+F10 open the registry's actions for the item, grouped, with menu data loaded when it opens.")
	panel(func() {
		for _, name := range []string{"Airbag", "Paranoid Android", "Karma Police"} {
			it := kit.SongItem(services.Song{ID: name, Name: name})
			t := kit.ActionTarget{Item: it, Name: name, Key: name}
			row := ui.Row().Key("row:"+name).Focusable().Style(style.Height(40), style.Padding(0, 8), style.Align(style.Center), style.Radius(6)).Label(name)
			hot := kit.RowHover(row)
			row.Children(func() {
				text(name, "body").Style(style.TextColor(theme.C("ink")), style.Grow(1))
				s.am.Trigger(row, t, kit.TriggerOpts{Visible: hot})
			})
		}
		s.am.Popup()
		ranNote()
	})
}

func overlaysToasts(_ *gallery) {
	kit.OverlayLayer()
	note("kit.Toaster: bottom right, 88 above the bottom, popover colours; titles and descriptions are announced politely.")
	panel(func() {
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
			kit.Button("Success", kit.ButtonOpts{Variant: kit.Outline}).Key("t-ok").OnClick(func() {
				kit.ToastSuccessf("Added “Airbag” to your library", "")
			})
			kit.Button("Error", kit.ButtonOpts{Variant: kit.Outline}).Key("t-err").OnClick(func() {
				kit.ToastErrorf("Couldn't favourite “Karma Police”", "Check your connection and try again.")
			})
			kit.Button("Loading", kit.ButtonOpts{Variant: kit.Outline}).Key("t-load").OnClick(func() {
				kit.ShowToast(kit.ToastSpec{ID: "sync", Title: "Syncing your library", Kind: kit.ToastLoading, Duration: -1})
			})
			kit.Button("Unavailable (one at a time)", kit.ButtonOpts{Variant: kit.Outline}).Key("t-unavail").OnClick(func() {
				kit.Unavailable("Not available while listening to a live station")
			})
			kit.Button("Close all", kit.ButtonOpts{Variant: kit.Ghost}).Key("t-close").OnClick(func() { kit.CloseToast("") })
		})
	})
}

func overlaysPalette(_ *gallery) {
	s := &overlaysState
	note("kit.Palette: the base of the command palette; the commands feature supplies the sections.")
	panel(func() {
		kit.Button("Open the palette", kit.ButtonOpts{Variant: kit.Outline}).Key("pal").OnClick(s.palette.Open)
		ranNote()
	})
	s.palette.Show(func(q string) []kit.PaletteSection {
		cmds := []kit.PaletteEntry{
			{Key: "queue", Label: "Show or hide the queue", Icon: "list-music", Keys: []string{"Ctrl+Q"}, Run: func() { s.ran.Set("queue") }},
			{Key: "next", Label: "Next track", Icon: "fast-forward", Keys: []string{"Ctrl+ArrowRight"}, Run: func() { s.ran.Set("next") }},
			{Key: "albums", Label: "Library · Albums", Icon: "disc-3", Run: func() { s.ran.Set("albums") }},
		}
		if q == "" {
			return []kit.PaletteSection{{Title: "Playback", Entries: cmds}}
		}
		return []kit.PaletteSection{{Title: "Commands", Entries: kit.RankCommands(q, cmds,
			func(e kit.PaletteEntry) string { return e.Label }, nil)}}
	})
}

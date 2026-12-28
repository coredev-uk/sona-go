package search

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// maxShelf is how many remembered entries the shelf shows.
const maxShelf = 12

// recentEntries are the entries the shelf shows for a scope: the terms
// searched there, and the items from it (library or catalog by source).
func recentEntries(all []services.RecentSearch, scope string) []services.RecentSearch {
	var out []services.RecentSearch
	for _, r := range all {
		if recentVisible(r, scope) {
			out = append(out, r)
		}
	}
	return out[:min(len(out), maxShelf)]
}

// recentShelf is v0.2.0's RecentSearches: the searches and opened results
// remembered on this computer, for the scope on screen. It builds nothing
// while shown (whether there are any, for the scope) does not hold; the first
// entry takes the field's ArrowDown.
func (s *search) recentShelf(pg *pageView, scope string, shown *ui.Memo[bool]) {
	title := i18n.T("Recently Searched")
	entries := func() []services.RecentSearch { return recentEntries(s.recent().Data, scope) }
	ui.Show(shown.Get, func() {
		kit.Shelf(kit.ShelfOpts{Title: title, First: true, Actions: func() {
			kit.Button(i18n.T("Clear"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS}).OnClick(s.clearRecent)
		}}, func() {
			cols := func() int { cols, _ := kit.CoverColumns(pg.Inner(), 260); return cols }
			grid("recent", title, cols, 24, 4, entries, func(e services.RecentSearch) {
				s.recentEntry(pg, e, scope)
			})
		})
	})
}

// recentEntry is one remembered entry: a link that opens it again, and an X
// that forgets it, shown on hover and focus.
func (s *search) recentEntry(pg *pageView, e services.RecentSearch, scope string) {
	tk := theme.Current()
	var (
		path   string
		label  string
		onOpen func()
		art    func()
		plays  bool // a station with no page: choosing it plays it
	)
	if e.Kind == services.RecentTerm {
		label = e.Term
		path = searchLocation(e.Term, scope)
		onOpen = func() { s.rememberTerm(e.Term, scope) }
		art = func() {
			ui.Row().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(tk.Radius["sm"]), style.Background(theme.C("hover"))).Children(func() {
				ui.Icon(theme.Icon("clock")).Style(style.FontSize(16), style.TextColor(theme.C("ink-faint")))
			})
		}
	} else {
		path = recentPath(e)
		label = e.Name
		it := recentItem(e)
		plays = kit.PlaysWhenOpened(it, s.env.Players)
		onOpen = func() { s.rememberItem(it, e.Source) }
		art = func() { kit.Artwork(s.env.Art, e.Art, 40, kit.ArtOpts{Round: kit.ItemRound(it), Edge: true}) }
	}
	linked := e.Kind == services.RecentTerm || (path != "" && s.env.Routed(path))

	row := ui.Row().Key(e.Key).Style(style.Width(style.Fill), style.Align(style.Center), style.Radius(tk.Radius["md"]), style.PaddingEnd(4))
	shown := kit.HoverRow(row)
	row.Children(func() {
		body := func() {
			art()
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Margin(0, 0, 0, 12)).Children(func() {
				theme.Text(label, "body").Style(style.TextColor(theme.C("ink")), style.SingleLine(true))
				if e.Kind != services.RecentTerm {
					if meta := itemMeta(recentItem(e)); meta != "" {
						theme.Text(meta, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
					}
				}
			})
		}
		if linked || plays {
			main := ui.ButtonBase().Key("open").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Padding(6, 8), style.Radius(tk.Radius["md"])).Role(ui.RoleLink)
			if plays {
				// Named by its visible text (WCAG 2.5.3), with the action after it.
				main.Role(ui.RoleButton).Label(e.Name + ", " + i18n.T("Play"))
			}
			hov := ui.NewSignal(false)
			main.OnHover(hov.Set)
			main.Children(func() {
				body()
				if plays {
					kit.Fade(kit.PlayGlyph(14, theme.GlyphOpts{Color: theme.C("ink-muted")}).Style(style.NoShrink(true)),
						func() bool { return hov.Get() || main.FocusVisible() })
				}
			})
			pg.claim(func() { main.Focus() })
			main.OnClick(func() {
				onOpen()
				if plays {
					kit.OpenWithoutPage(recentItem(e), s.env.ItemsCtx(nil))
				} else {
					s.env.Nav.Push(path)
				}
			})
		} else {
			ui.Row().Key("body").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Padding(6, 8)).Children(body)
		}
		x := kit.Button("", kit.ButtonOpts{
			Variant: kit.Ghost, Size: kit.SizeXS, Icon: "x", Muted: true,
			A11yLabel: i18n.T("Remove {label} from recent searches", "label", label),
		})
		kit.Fade(x, shown)
		x.OnClick(func() { s.forget(e.Key) })
	})
}

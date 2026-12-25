package newreleases

import (
	"context"
	"net/url"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of a row (DIPs): the cover plus 8 above and below, an unread dot
// in a slot of its own before it, and the room at the end for the two
// buttons (more, remove).
const (
	cover   = 48
	rowH    = cover + 16
	rowPadX = 8
	rowGap  = 12
	dotSlot = 12
	dotSize = 8
	btn     = 24
	// dateW is the column the date is right-aligned in.
	dateW = 104
)

// releaseList is the list's selection, keyboard navigation and item menu,
// across its groups.
type releaseList struct {
	sel   kit.Selection
	nav   kit.GridNav
	menus *kit.ActionMenus
}

func albumPath(id string) string { return "/album/" + url.PathEscape(id) }

// releases builds the groups: on the page each a heading (with its count)
// over a table of rows, on the shelf (headed false) the tables alone, under
// the shelf's own heading. Rows select, open their menu on right-click or
// Shift+F10 and drag like cover tiles; Up and Down move between them; opening
// one marks it read. groups is followed: a group stays while its id does, a
// row while its release is unchanged.
func (n *newReleases) releases(st *releaseList, groups *ui.Memo[[]group], headed bool) {
	kit.MenusIn(&st.menus, n.env.Actions, &st.sel)
	flat := ui.NewMemoFunc(func() []services.NewRelease {
		var out []services.NewRelease
		for _, g := range groups.Get() {
			out = append(out, g.items...)
		}
		return out
	}, nil)
	pos := ui.NewMemoFunc(func() map[string]int {
		at := map[string]int{}
		for i, r := range flat.Get() {
			at[r.Album.CatalogID] = i
		}
		return at
	}, nil)
	ids := ui.NewMemoFunc(func() []string {
		var out []string
		for _, g := range groups.Get() {
			out = append(out, g.id)
		}
		return out
	}, slices.Equal)
	st.sel.Hold = func() bool { return st.menus.IsOpen() || kit.ConfirmPending() }
	st.nav.Columns = 1
	ui.WatchFunc(flat.Get, func(list, _ []services.NewRelease) {
		keys := kit.KeysOf(len(list), func(i int) string { return list[i].Album.CatalogID })
		st.sel.Rows(keys, func(i int) (kit.Item, bool) { return kit.AlbumItem(list[i].Album), true })
		st.nav.Count = len(list)
	}, nil)
	restricted := n.restrictedReader()
	groupOf := func(id string) group {
		for _, g := range groups.Peek() {
			if g.id == id {
				return g
			}
		}
		return group{}
	}

	root := ui.Column().Key("releases").Style(s.AlignSelf(s.Stretch), s.Margin(0, -rowPadX, 0, -rowPadX), s.Gap(32))
	if headed {
		root.Role(ui.RoleGroup).Label(shelfTitle())
	}
	root.Children(func() {
		ui.For(ids, func(id string) string { return id }, func(id string) {
			g := groupOf(id)
			items := func() []services.NewRelease {
				for _, g := range groups.Get() {
					if g.id == id {
						return g.items
					}
				}
				return nil
			}
			ui.Column().Key("group:" + id).Children(func() {
				if headed {
					ui.Row().Key("heading").Style(s.Gap(8), s.Align(s.Baseline), s.Padding(0, rowPadX, 8)).Children(func() {
						theme.Text(g.title, "heading").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
						theme.FiguresOf(func() string { return i18n.FormatNumber(float64(len(items()))) }, "secondary").Style(s.TextColor(theme.C("ink-faint")))
					})
				}
				ui.Column().Key("rows").Role(ui.RoleTable).Label(g.title).Children(func() {
					ui.For(items, func(r services.NewRelease) string { return r.Album.CatalogID }, func(r services.NewRelease) {
						n.row(st, pos, r, restricted)
					})
				})
			})
		})
		st.sel.OutsidePress(root)
		st.menus.Popup()
	})
}

// restrictedReader is whether the account may not play explicit releases: a
// followed reader (Peek in handlers).
func (n *newReleases) restrictedReader() *ui.Memo[bool] {
	return ui.NewMemo(func() bool {
		r := store.UseAuth(n.env.Queries, n.env.Core)
		return r.HasData && r.Data.Restricted
	})
}

// kindLabel is what a release is, in words.
func kindLabel(kind string) string {
	switch kind {
	case services.ReleaseEP:
		return i18n.T("EP")
	case services.ReleaseSingle:
		return i18n.T("Single")
	}
	return i18n.T("Album")
}

// dateLabel is when the release is, at the row's end: "Out Nov 20" while it
// is still to come, the day once out, the year when that is all Apple says.
func dateLabel(al services.Album, now time.Time) string {
	if b := kit.ReleaseBadge(al, now); b != "" {
		return b
	}
	if al.ReleaseAt == 0 {
		return i18n.YearOf(al.ReleaseDate)
	}
	return i18n.ShortReleaseDate(time.UnixMilli(al.ReleaseAt), now)
}

// row builds one release: the opener (cover, title, the artist and kind
// under it, the date) with the two buttons beside it. pos gives its place in
// the list as the list changes.
func (n *newReleases) row(st *releaseList, pos *ui.Memo[map[string]int], r services.NewRelease, restricted *ui.Memo[bool]) {
	c := ui.Current()
	tk := theme.Current()
	hover := theme.C("hover")
	al := r.Album
	now := n.now()
	title, _ := kit.ReleaseTitle(al.Name)
	line := i18n.Meta(al.Artist, kindLabel(r.Kind))
	when := dateLabel(al, now)
	spoken := i18n.Meta(line, when)
	if !r.Read {
		spoken = i18n.Meta(i18n.T("Unread"), spoken)
	}
	id := al.CatalogID
	at := func() int { return pos.Get()[id] }
	selected := func() bool { return st.sel.Selected(id) }
	path := albumPath(id)
	opens := n.env.Routed(path)
	target := kit.ActionTarget{
		Item: kit.AlbumItem(al), Name: al.Name, Key: id,
		Container: &kit.ActionContainer{Kind: containerKind, ID: containerKind, Index: pos.Peek()[id]},
	}
	dismiss := func() { n.do(func(a api) error { return a.Dismiss(context.Background(), id) }) }

	var hovered func() bool
	var src ui.Element
	ui.Column().Key("row:" + id).Style(s.NoShrink(true)).Role(ui.RoleRow).Children(func() {
		_, src = kit.DragItem(kit.DragOpts{
			Key:    id,
			Scope:  st,
			Art:    n.env.Art,
			Row:    true,
			Button: true,
			Payload: func() *kit.DragPayload {
				if restricted.Peek() && al.Explicit {
					return nil
				}
				items, _, group := st.sel.GroupWith(id)
				label := title
				if group {
					label = kit.DescribeItems(items)
				} else {
					items = []kit.Item{kit.AlbumItem(al)}
				}
				return &kit.DragPayload{Items: items, Label: label, Art: al.Art.Medium}
			},
			Outer: func(w ui.Element) {
				w.Style(s.Height(rowH), s.NoShrink(true), s.Radius(tk.Radius["md"]), theme.FadeStyle("feedback"),
					s.Dynamic(func() s.Attr {
						if selected() {
							return s.Of(s.Background(theme.C("ink").Alpha(0.12)))
						}
						return s.Of(s.Hover(s.Background(hover)))
					})).Role(ui.RoleCell).Checked(selected)
				hovered = kit.RowHover(w)
				if al.Explicit {
					w.Style(s.Opacity(func() float32 {
						if restricted.Get() {
							return 0.5
						}
						return 1
					})).Tooltip(func() string {
						if restricted.Get() {
							return i18n.T("Explicit content is restricted on this account")
						}
						return ""
					})
				}
			},
			Source: func(el ui.Element) {
				// The buttons are beside the source (After), not in it: their
				// room is the padding at the end.
				el.Style(s.Padding(0, rowPadX+2*btn+4+rowGap, 0, rowPadX), s.Gap(rowGap), s.Radius(tk.Radius["md"])).Label(title).Description(spoken)
				if opens {
					el.Role(ui.RoleLink)
				} else {
					el.Role(ui.RoleButton)
				}
			},
			After: func(w, el ui.Element) {
				st.menus.Trigger(w, target, kit.TriggerOpts{Visible: hovered, Select: &st.sel, Index: at}, el).
					Style(s.Position(s.Absolute), s.Right(rowPadX), s.Top((rowH-btn)/2))
				// The remove button shows under the pointer only: for the
				// keyboard it is the menu's entry and the Delete key, so that a
				// row is one Tab stop and not two.
				ui.Show(hovered, func() {
					kit.IconButton("x", i18n.T("Remove {name}", "name", title),
						kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Muted: true}).
						Style(s.Position(s.Absolute), s.Right(rowPadX+btn+4), s.Top((rowH-btn)/2)).OnClick(dismiss)
				})
			},
		}, func(w, el ui.Element) {
			// The unread dot has a slot on every row, so the covers line up.
			ui.Row().Key("dot").Style(s.Width(dotSlot), s.Height(dotSlot), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Role(ui.RoleNone).Children(func() {
				if !r.Read {
					ui.Box().Key("unread").Style(s.Width(dotSize), s.Height(dotSize), s.Radius(dotSize/2), s.Background(theme.C("ink"))).Role(ui.RoleNone)
				}
			})
			kit.Artwork(n.env.Art, al.Art.Medium, cover, kit.ArtOpts{Edge: true})
			ui.Column().Key("text").Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Center)).Children(func() {
				ui.Row().Style(s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
					// Unread is told by weight as well as by the dot.
					weight := 400
					if !r.Read {
						weight = 600
					}
					theme.Text(title, "label").Style(s.FontWeight(weight), s.TextColor(theme.C("ink")), s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
						s.Underline(hovered))
					if al.Explicit {
						kit.ExplicitMark().Key("explicit")
					}
				})
				theme.Text(line, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
			})
			if when != "" {
				theme.Tabular(when, tk.Type["sub"].Size).Style(theme.Type("sub"), s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Width(dateW), s.TextAlign(s.End), s.NoShrink(true))
			}
		})
	})

	st.nav.Claim(src, at)
	src.OnClick(func() {
		if mods := kit.ModsOf(c.Modifiers()); mods.Range || mods.Toggle {
			st.sel.Click(at(), mods)
		} else if opens {
			if !r.Read {
				n.do(func(a api) error { return a.MarkRead(context.Background(), id) })
			}
			n.env.Nav.Push(path)
		}
	})
	src.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods == 0 && (ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace) && src.Focused() {
			dismiss()
			return true
		}
		return false
	})
	st.nav.Keys(src, at, &st.sel)
	st.sel.Keys(src, at)
}

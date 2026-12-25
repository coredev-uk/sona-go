package artist

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of the release list (v0.2.0's ReleaseList), in DIPs: a row is the
// cover plus 6 above and below.
const (
	releaseCover = 40
	releaseRowH  = releaseCover + 12
	releasePadX  = 8
	releaseGap   = 12
	// releaseMore is the size of a row's More button.
	releaseMore = 24
	// releasePlay is the size of a row's Play disc, over its cover.
	releasePlay = 28
	// releaseColGap is the gap between the list's columns.
	releaseColGap = 24
)

// releaseList is the state of one ReleaseList: its selection, keyboard
// navigation and item menu.
type releaseList struct {
	sel   kit.Selection
	nav   kit.GridNav
	menus *kit.ActionMenus
}

// releaseOpts are the options of a release list.
type releaseOpts struct {
	// label names the list for assistive technology.
	label string
	// columns flows the list down the first column, then the next.
	columns int
	// byArtist: the line says whose release it is, then the year, rather
	// than the year and whether it was a single or an EP.
	byArtist bool
	// lines, when set, are the lines under the titles, one per album (the
	// discography's timeline says the kind: its year is the gutter's). The
	// year still rides in a row's description.
	lines []string
}

func albumPath(id string) string { return "/album/" + url.PathEscape(id) }

// releaseList is ReleaseList: releases as a compact list, the label's back
// catalogue: 40 DIP covers, the title, then the year and whether it was a
// single or an EP (or whose it is). Rows select, open their menu on
// right-click or Shift+F10 and drag like cover tiles; Up and Down move
// between them. A nil album is a row still loading. Covers line up with the
// heading above; the hover fill reaches 8 DIPs past them.
func (a *artist) releaseList(st *releaseList, albums []*services.Album, o releaseOpts) {
	kit.MenusIn(&st.menus, a.env.Actions, &st.sel)
	o.columns = max(1, o.columns)
	keys := kit.KeysOf(len(albums), func(i int) string {
		if albums[i] == nil {
			return ""
		}
		return albums[i].ID
	})
	st.sel.Hold = func() bool { return st.menus.IsOpen() || kit.ConfirmPending() }
	st.sel.Rows(keys, func(i int) (kit.Item, bool) {
		if albums[i] == nil {
			return kit.Item{}, false
		}
		return kit.AlbumItem(*albums[i]), true
	})
	st.nav.Count, st.nav.Columns = len(albums), 1
	restricted, now := a.restricted(), a.now()
	perColumn := (len(albums) + o.columns - 1) / o.columns

	root := ui.Row().Key("releases:"+o.label).Style(style.AlignSelf(style.Stretch), style.Margin(0, -releasePadX, 0, -releasePadX), style.Gap(releaseColGap), style.Align(style.Start)).Role(ui.RoleTable).Label(o.label)
	root.Children(func() {
		for col := range o.columns {
			ui.Column().Key(col).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
				for i := col * perColumn; i < min(len(albums), (col+1)*perColumn); i++ {
					a.releaseRow(st, i, albums[i], o, restricted, now)
				}
			})
		}
		st.sel.OutsidePress(root)
		st.menus.Popup()
	})
}

// releaseDescription is what the lines under a release's title say, read as
// its description: the year and kind, and the explicit mark.
func releaseDescription(line string, explicit bool) string {
	if explicit {
		return i18n.Meta(line, i18n.T("Explicit"))
	}
	return line
}

// releaseLine is the line under a release's title.
func releaseLine(al services.Album, kind string, byArtist bool, now time.Time) string {
	when := kit.ReleaseBadge(al, now)
	if when == "" {
		when = i18n.YearOf(al.ReleaseDate)
	}
	if byArtist {
		return i18n.Meta(al.Artist, when)
	}
	k := ""
	switch kind {
	case "single":
		k = i18n.T("Single")
	case "ep":
		k = i18n.T("EP")
	}
	return i18n.Meta(when, k)
}

// releaseRow builds one release at index i of the list.
func (a *artist) releaseRow(st *releaseList, i int, al *services.Album, o releaseOpts, restricted bool, now time.Time) {
	c := ui.Current()
	tk := theme.Current()
	hover := theme.C("hover")
	if al == nil {
		ui.Row().Key("loading-"+strconv.Itoa(i)).Style(style.Height(releaseRowH), style.NoShrink(true), style.Padding(0, releasePadX, 0, releasePadX), style.Gap(releaseGap), style.Align(style.Center)).Role(ui.RoleNone).Children(func() {
			kit.Bar(releaseCover, releaseCover)
			ui.Column().Style(style.Grow(1), style.Gap(6)).Children(func() {
				ui.Box().Style(style.Width(style.Percent(60)), style.Height(14), style.Radius(tk.Radius["sm"]), style.Background(hover))
				ui.Box().Style(style.Width(style.Percent(25)), style.Height(12), style.Radius(tk.Radius["sm"]), style.Background(hover))
			})
		})
		return
	}
	title, kind := kit.ReleaseTitle(al.Name)
	line := releaseLine(*al, kind, o.byArtist, now)
	spoken := line
	if o.lines != nil {
		line = o.lines[i]
		spoken = strings.Join(slices.DeleteFunc([]string{i18n.YearOf(al.ReleaseDate), line}, func(s string) bool { return s == "" }), " · ")
	}
	withheld := restricted && al.Explicit
	selected := func() bool { return st.sel.Selected(al.ID) }
	path := albumPath(al.ID)
	opens := a.env.Routed(path)
	target := kit.ActionTarget{Item: kit.AlbumItem(*al), Name: al.Name, Key: al.ID}
	at := func() int { return i }

	// A release is a row of one cell (v0.2.0's grid): the cell is the opener
	// and carries the selection, the more button beside it.
	var src ui.Element
	ui.Column().Key("row:" + al.ID).Style(style.NoShrink(true)).Role(ui.RoleRow).Children(func() {
		var hovered func() bool
		_, src = kit.DragItem(kit.DragOpts{
			Key:    al.ID,
			Scope:  st,
			Art:    a.env.Art,
			Row:    true,
			Button: true,
			Payload: func() *kit.DragPayload {
				if withheld {
					return nil
				}
				items, _, group := st.sel.GroupWith(al.ID)
				label := title
				if group {
					label = kit.DescribeItems(items)
				} else {
					items = []kit.Item{kit.AlbumItem(*al)}
				}
				return &kit.DragPayload{Items: items, Label: label, Art: al.Art.Medium}
			},
			Outer: func(w ui.Element) {
				hovered = hoverOf(w)
				w.Role(ui.RoleCell).Checked(selected)
				w.Style(style.Height(releaseRowH), style.NoShrink(true), style.Radius(tk.Radius["md"]), style.Background(func() style.Color {
					switch {
					case selected():
						return theme.C("ink").Alpha(0.12)
					case hovered():
						return hover
					}
					return hover.Alpha(0)
				}))
				if withheld {
					w.Style(ui.LiveOpacity(0.5)).Tooltip(i18n.T("Explicit content is restricted on this account"))
				}
			},
			Source: func(s ui.Element) {
				// The more button is beside the source (After), not in it: its
				// room is the padding at the end.
				s.Style(style.Padding(0, releasePadX+releaseMore+releaseGap, 0, releasePadX), style.Gap(releaseGap), style.Radius(tk.Radius["md"])).Label(title)
				// What the lines under the title say rides in the
				// description: the source is one piece for assistive
				// technology.
				if desc := releaseDescription(spoken, al.Explicit); desc != "" {
					s.Description(desc)
				}
				if opens {
					s.Role(ui.RoleLink)
				} else {
					s.Role(ui.RoleButton)
				}
			},
			After: func(w, s ui.Element) {
				st.menus.Trigger(s, target, kit.TriggerOpts{Visible: hovered, Select: &st.sel, Index: at}).
					Style(style.Position(style.Absolute), style.Right(releasePadX), style.Top((releaseRowH-releaseMore)/2))
				// The play disc sits on the cover, beside the opener (a button or
				// link is a leaf on the accessibility tree), shown on hover and
				// focus as a tile's is.
				if item := albumItem(*al, ""); !withheld && a.env.Players.CanPlay(item) {
					play := kit.PlayButton(i18n.T("Play {name}", "name", al.Name), releasePlay).Key("play").
						Style(style.Position(style.Absolute), style.Left(releasePadX+(releaseCover-releasePlay)/2), style.Top((releaseRowH-releasePlay)/2))
					kit.Fade(play, func() bool { return hovered() || w.FocusWithin() })
					play.OnClick(func() { a.env.Players.PlayItem(item) })
				}
			},
		}, func(w, s ui.Element) {
			kit.Artwork(a.env.Art, al.Art.Medium, releaseCover, kit.ArtOpts{Edge: true})
			ui.Column().Key("text").Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Center)).Children(func() {
				ui.Row().Style(style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(title).Style(style.FontSize(tk.Type["ui"].Size), style.FixedLineHeight(tk.Type["ui"].LineHeight), style.FontWeight(500), style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.Underline(hovered))
					if al.Explicit {
						kit.ExplicitMark().Key("explicit")
					}
				})
				if line != "" {
					theme.Tabular(line, tk.Type["sub"].Size).Style(style.FontSize(tk.Type["sub"].Size), style.FixedLineHeight(tk.Type["sub"].LineHeight),
						style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
				}
			})
		})
	})

	st.nav.ClaimFocus(src, at)
	src.OnClick(func() {
		if mods := kit.ModsOf(c.Modifiers()); mods.Range || mods.Toggle {
			st.sel.Click(i, mods)
		} else if opens {
			a.env.Nav.Push(path)
		}
	})
	st.nav.Keys(src, at, &st.sel)
	st.sel.Keys(src, at)
}

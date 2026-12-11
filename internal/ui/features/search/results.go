package search

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The results page's parts: the query as the title with its scope, the rail
// (or, narrow, the row) of the groups found, the best match, and each group
// as a block the rail jumps to.

const (
	// bestArt is the best match's cover, bestRows how many other top results
	// list beside it; bestSplit is the width of the results column from which
	// they sit beside it rather than below.
	bestArt   = 120
	bestRows  = 4
	bestSplit = 640
	// portrait is the smallest artist tile: a round cover about 100 across.
	portrait = 104
	// coverMin is the smallest tile of albums, playlists and the other item
	// shelves, denser than the 160 of other pages.
	coverMin = 136
	// songAlbumFrom is the results column's width from which the song list
	// shows its Album column too.
	songAlbumFrom = 720
)

// railEntry is one group found: what the rail and the narrow row list.
type railEntry struct {
	id, title string
	count     int
}

// groupID is the anchor of a result group.
func groupID(group string) string { return "g:" + group }

// queryHeader is the page's title, the term, with the scope switch on its
// baseline at the end.
func (s *search) queryHeader(q, scope *ui.Memo[string]) {
	title := func() string {
		if q := q.Get(); q != "" {
			return "“" + q + "”"
		}
		return i18n.T("Search")
	}
	ui.Row().Key("header").Style(style.Width(style.Fill), style.Align(style.Baseline), style.Justify(style.SpaceBetween), style.Gap(24), style.Margin(0, 0, 32, 0), style.NoShrink(true)).Children(func() {
		theme.Text(title, "display").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleHeading).Level(1)
		s.scopeSwitch(q, scope)
	})
}

// railList is the groups found as the rail: one jump button per group, its
// name and its count, the one in view marked. Built into the rail's column.
func (s *search) railList(pv *pageView, entries func() []railEntry) {
	label := i18n.T("Result groups")
	cur := ui.NewMemo(func() string {
		es := entries()
		ids := make([]string, len(es))
		for i, e := range es {
			ids[i] = e.id
		}
		cur := pv.current(ids)
		if cur == "" && len(ids) > 0 {
			cur = ids[0]
		}
		return cur
	})
	ui.Column().Key("rail").Style(style.Width(style.Fill), style.Gap(2)).Role(ui.RoleGroup).Label(label).Children(func() {
		ui.For(entries, func(e railEntry) string { return e.id }, func(e railEntry) {
			s.jumpButton(pv, e, func() bool { return cur.Get() == e.id }, true)
		})
	})
}

// chipRow is the rail, narrow: the groups found as a wrapping row of jump
// buttons above the results.
func (s *search) chipRow(pv *pageView, entries func() []railEntry) {
	label := i18n.T("Result groups")
	ui.Row().Key("chips").Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Margin(0, 0, 32, 0)).Role(ui.RoleGroup).Label(label).Children(func() {
		ui.For(entries, func(e railEntry) string { return e.id }, func(e railEntry) {
			s.jumpButton(pv, e, func() bool { return false }, false)
		})
	})
}

// jumpButton is a group's button: its name and count; in the rail the full
// width and a row, as a chip a pill with a line round it. The group in view
// is on the hover tone.
func (s *search) jumpButton(pv *pageView, e railEntry, current func() bool, rail bool) {
	tk := theme.Current()
	hov := ui.NewSignal(false)
	hoverBg, ink, inkMuted := theme.C("hover"), theme.C("ink"), theme.C("ink-muted")
	b := ui.ButtonBase().Key(e.id).Label(i18n.T("{title}, {count}", "title", e.title, "count", e.count))
	b.Style(style.Height(32), style.Padding(0, 10, 0, 10), style.Radius(tk.Radius["md"]), style.Align(style.Center), style.Gap(8),
		style.Background(func() style.Color {
			switch {
			case current():
				return hoverBg
			case hov.Get():
				return hoverBg.Alpha(0.6)
			}
			return style.Transparent
		}))
	if rail {
		b.Style(style.Width(style.Fill))
	} else {
		b.Style(style.BorderWidth(1), style.BorderColor(theme.C("line")))
	}
	b.OnHover(hov.Set)
	b.Children(func() {
		theme.Text(e.title, "label").Style(
			style.FontWeight(func() style.Weight {
				if current() {
					return 600
				}
				return 500
			}),
			style.TextColor(func() style.Color {
				if current() || hov.Get() {
					return ink
				}
				return inkMuted
			}),
			style.SingleLine(true), style.Grow(1), style.MinWidth(0)).Role(ui.RoleNone)
		theme.Figures(strconv.Itoa(e.count), "secondary").Style(style.TextColor(theme.C("ink-faint")), style.SingleLine(true), style.NoShrink(true)).Role(ui.RoleNone)
	})
	b.OnClick(func() { pv.jump(e.id, e.title) })
}

// railSkeleton is the rail while the results load: a bar per group, at the
// buttons' size.
func railSkeleton() {
	ui.Column().Key("rail-skeleton").Style(style.Width(style.Fill), style.Gap(2)).Role(ui.RoleNone).Children(func() {
		for i, w := range []float32{88, 64, 72, 56, 80} {
			ui.Row().Key(i).Style(style.Width(style.Fill), style.Height(32), style.Padding(0, 10, 0, 10), style.Align(style.Center), style.Gap(8)).Children(func() {
				kit.Skeleton(w, 14)
			})
		}
	})
}

// groupBlock is one result group: a hairline above (not the first), the
// group's own shelf, and the place the rail jumps to. first is followed.
func (s *search) groupBlock(pv *pageView, group, title string, first func() bool, build func()) {
	sec := ui.Column().Key(groupID(group)).Style(style.Width(style.Fill), style.MarginTop(func() float32 {
		if first() {
			return 0
		}
		return 32
	}))
	pv.anchored(sec, groupID(group))
	sec.Children(func() {
		ui.Show(func() bool { return !first() }, func() {
			ui.Box().Key("rule").Style(style.Width(style.Fill), style.Height(1), style.Background(theme.C("line")), style.Margin(0, 0, 24, 0)).Role(ui.RoleNone)
		})
		build()
	})
}

// topResults is the Top results: the first as the best match panel, the
// next few as compact rows beside it (below it, narrow).
func (s *search) topResults(ctx kit.ItemsCtx, q string, items []services.Item) {
	v := &s.pages.search
	best := items[0]
	rest := items[1:min(len(items), 1+bestRows)]
	ui.DynamicOn(func() bool { in := v.Inner(); return in <= 0 || in >= bestSplit }, func(wide bool) {
		topFlow(wide).Children(func() {
			s.bestMatch(ctx, best, len(rest) > 0 && wide)
			if len(rest) == 0 {
				return
			}
			col := ui.Column().Key("next").Role(ui.RoleList).Label(i18n.T("{title} for {q}", "title", groupTitle("top"), "q", q)).Style(style.Gap(2))
			if wide {
				col.Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.Justify(style.Center))
			} else {
				col.Style(style.Width(style.Fill))
			}
			col.Children(func() {
				for i, it := range rest {
					ui.Column().Key(strconv.Itoa(i+1) + ":" + it.Kind + ":" + it.ID).Style(style.Width(style.Fill)).Role(ui.RoleListItem).Children(func() {
						s.itemRow(it, rowOpts{
							key: "row", size: 40, onOpen: ctx.OnOpen, menus: s.itemMenus(&v.rowMenus, nil),
						})
					})
				}
			})
		})
	})
	if v.rowMenus != nil {
		v.rowMenus.Popup()
	}
}

// topFlow holds the best match and the rows: side by side when wide, else
// one above the other.
func topFlow(wide bool) ui.Element {
	if wide {
		return ui.Row().Key("top").Style(style.Width(style.Fill), style.Gap(24), style.Align(style.Stretch))
	}
	return ui.Column().Key("top").Style(style.Width(style.Fill), style.Gap(16))
}

// bestMatch is the first top result large: the cover, its name at the title
// size and its catalogue line (its kind, then its subtitle: "Album · Blue
// Band · 2019"). The panel opens the result's page (a song's included) and
// the amber Play disc beside it plays it; only a result with no page here
// (a library upload, a station that plays when opened) plays as a whole,
// with the disc drawn into the panel. beside: it shares its line with the
// compact rows.
func (s *search) bestMatch(ctx kit.ItemsCtx, it services.Item, beside bool) {
	v := &s.pages.search
	tk := theme.Current()
	run, role := s.itemRun(it)
	key := "best:" + it.Kind + ":" + it.ID
	menus := s.itemMenus(&v.rowMenus, nil)

	panel := ui.Row().Key(key)
	shown := kit.HoverRow(panel)
	hoverBg, surface := theme.C("hover"), theme.C("surface")
	panel.Style(style.Align(style.Center), style.Gap(8), style.Padding(16), style.Radius(tk.Radius["lg"]), style.BorderWidth(1), style.BorderColor(theme.C("line")),
		style.Background(func() style.Color {
			if shown() {
				return hoverBg
			}
			return surface
		}))
	if beside {
		panel.Style(style.Grow(3), style.Basis(0), style.MinWidth(0))
	} else {
		panel.Style(style.Width(style.Fill))
	}
	var main ui.Element // the open button, when the panel has one: it takes the right-click
	panel.Children(func() {
		body := func() {
			kit.Artwork(s.env.Art, it.Art.Small, bestArt, kit.ArtOpts{Round: kit.ItemRound(it), Edge: true})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Margin(0, 0, 0, 16), style.Gap(2)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
					theme.Text(it.Name, "title").Style(style.TextColor(theme.C("ink")), style.MaxLines(2), style.Shrink(1), style.MinWidth(0))
					if it.Explicit {
						kit.ExplicitMark().Style(style.NoShrink(true))
					}
					if it.IsUpload() {
						kit.UploadedBadge()
					}
				})
				if meta := itemMeta(it); meta != "" {
					theme.Text(meta, "body").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true)).Role(ui.RoleNone)
				}
			})
		}
		if run == nil {
			ui.Row().Key("body").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center)).Children(body)
		} else {
			main = ui.ButtonBase().Key("open").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Radius(tk.Radius["md"])).Role(role)
			if role == ui.RoleButton {
				// Named by its visible text (WCAG 2.5.3), with the action after it.
				main.Label(accessibleName(it) + ", " + i18n.T("Play"))
				main.Description(itemMeta(it))
			} else {
				main.Label(strings.TrimSpace(accessibleName(it) + " " + itemMeta(it)))
			}
			main.Children(func() {
				body()
				if s.leavesSona(it) {
					outCue()
				}
				if role == ui.RoleButton {
					disc(40)
				}
			})
			v.claim(func() { main.Focus() })
			main.OnClick(func() {
				if ctx.OnOpen != nil {
					ctx.OnOpen(it)
				}
				run()
			})
		}
		// A result that opens a page and also plays has its own disc.
		if role == ui.RoleLink && s.playable(it) {
			kit.PlayButton(i18n.T("Play {label}", "label", it.Name), 40).OnClick(func() {
				if ctx.OnOpen != nil {
					ctx.OnOpen(it)
				}
				s.playResult(it)
			})
		}
		if menus != nil {
			if ai, ok := kit.ActionItemOf(it, s.env.Players); ok {
				// The open button takes the press, so the panel never sees it: it
				// wires the menu as well.
				var also []ui.Element
				if main.Valid() {
					also = append(also, main)
				}
				menus.Trigger(panel, kit.ActionTarget{Item: ai, Name: it.Name, Key: key}, kit.TriggerOpts{Visible: shown}, also...)
			}
		}
	})
}

// disc is the Play disc drawn into a control that plays as a whole: amber,
// with its triangle, not a control of its own.
func disc(size float32) {
	ui.Box().Key("disc").Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(theme.Current().Radius["full"]), style.Background(theme.C("play")),
		style.Align(style.Center), style.Justify(style.Center)).Role(ui.RoleNone).Children(func() {
		kit.PlayGlyph(size*0.45, theme.GlyphOpts{Color: theme.C("on-play")})
	})
}

// itemBlock is an item group as a shelf of covers: round portraits for
// artists, denser covers for the rest. The first tile takes the field's
// focus request.
func (s *search) itemBlock(pv *pageView, st *kit.CoverShelfState, group, title string, items func() []services.Item, ctx kit.ItemsCtx, more string, first func() bool) {
	min := float32(coverMin)
	switch group {
	case "artist":
		min = portrait
	case "music_video":
		min = 0
	}
	s.groupBlock(pv, group, title, first, func() {
		kit.ItemShelf(st, title, items, ctx, kit.ItemShelfOpts{First: true, More: more, Min: min})
		pv.claim(func() { st.Row.Nav().Want(0) })
	})
}

// resultsSkeleton is the results column while they load, at the final
// layout's sizes: the best match and its rows, then a shelf of covers.
func (s *search) resultsSkeleton() {
	v := &s.pages.search
	tk := theme.Current()
	wide := ui.NewMemo(func() bool { in := v.Inner(); return in <= 0 || in >= bestSplit })
	ui.Column().Key("loading").Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Searching")).Children(func() {
		ui.Row().Key("heading").Style(style.Height(28), style.Align(style.Center), style.Margin(0, 0, 12, 0)).Children(func() { kit.Skeleton(96, 16) })
		ui.DynamicOn(wide.Get, func(wide bool) {
			topFlow(wide).Children(func() {
				panel := ui.Row().Key("best").Style(style.Align(style.Center), style.Gap(16), style.Padding(16), style.Radius(tk.Radius["lg"]), style.BorderWidth(1), style.BorderColor(theme.C("line")))
				if wide {
					panel.Style(style.Grow(3), style.Basis(0), style.MinWidth(0))
				} else {
					panel.Style(style.Width(style.Fill))
				}
				panel.Children(func() {
					kit.Skeleton(bestArt, bestArt)
					ui.Column().Style(style.Gap(8)).Children(func() {
						kit.Skeleton(56, 14)
						kit.Skeleton(176, 24)
						kit.Skeleton(112, 14)
					})
				})
				rows := ui.Column().Key("next").Style(style.Gap(2), style.Justify(style.Center))
				if wide {
					rows.Style(style.Grow(2), style.Basis(0), style.MinWidth(0))
				} else {
					rows.Style(style.Width(style.Fill))
				}
				rows.Children(func() {
					for i := range bestRows {
						ui.Row().Key(i).Style(style.Width(style.Fill), style.Height(52), style.Align(style.Center), style.Gap(12), style.Padding(0, 8, 0, 8)).Children(func() {
							kit.Skeleton(40, 40)
							ui.Column().Style(style.Gap(6)).Children(func() {
								kit.Skeleton(128, 14)
								kit.Skeleton(80, 12)
							})
						})
					}
				})
			})
		})
		ui.Box().Key("rule").Style(style.Width(style.Fill), style.Height(1), style.Background(theme.C("line")), style.Margin(32, 0, 24, 0)).Role(ui.RoleNone)
		ui.Row().Key("heading2").Style(style.Height(28), style.Align(style.Center), style.Margin(0, 0, 12, 0)).Children(func() { kit.Skeleton(72, 16) })
		ui.DynamicOn(func() int { cols, _ := kit.CoverColumns(v.Inner(), portrait); return cols }, func(cols int) {
			_, tile := kit.CoverColumns(v.Inner(), portrait)
			ui.Row().Key("covers").Style(style.Gap(24)).Children(func() {
				for i := range cols {
					ui.Box().Key(i).Style(style.Width(tile), style.Height(tile), style.Radius(tk.Radius["full"]), style.Background(theme.C("accent")), style.NoShrink(true)).Role(ui.RoleNone)
				}
			})
		})
	})
}

// noResults is a search that found nothing, in the results column's own
// voice: the finding as the title, what to try, and the other scope as the
// one action.
func (s *search) noResults(title, body string, action *kit.EmptyAction) {
	ui.Column().Key("none").Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(8), style.Margin(16, 0, 0, 0)).Children(func() {
		theme.Text(title, "title").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
		theme.Text(body, "body").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(480))
		if action != nil && action.Run != nil {
			kit.Button(action.Label, kit.ButtonOpts{Size: kit.SizeSM}).Style(style.Margin(16, 0, 0, 0)).OnClick(action.Run)
		}
	})
}

package home

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// sideBySide is the width from which the lead and the other picks sit
	// side by side; below it they stack.
	sideBySide = 900
	// slateRows is the rows of the running order shown before "Show all".
	slateRows = 8
	// leadCover, leadCoverLarge and leadCoverNarrow are the lead pick's cover,
	// in DIPs: the width of its column beside the running order (the large
	// class from leadLargeFrom), or the cover of its row above it.
	leadCover       = 280
	leadCoverLarge  = 360
	leadCoverNarrow = 144
	// leadLargeFrom is the lead's width from which its cover takes the
	// large class, so a wide window's lead is not a small cover beside a
	// long order.
	leadLargeFrom = 1400
	// leadGap is the room between the lead and the running order.
	leadGap = 48
)

// leadCoverFor is the lead's cover for the lead's width: one of three fixed
// classes, so Go serves the exact box.
func leadCoverFor(width float32) float32 {
	switch {
	case width >= leadLargeFrom:
		return leadCoverLarge
	case width >= sideBySide:
		return leadCover
	}
	return leadCoverNarrow
}

// leadShape is how the lead is laid out for its width: side by side or
// stacked, and the class of its cover.
type leadShape struct {
	wide  bool
	cover float32
}

// leadShapeOf follows width (a WidthTracker's reader).
func leadShapeOf(width func() float32) *ui.Memo[leadShape] {
	return ui.NewMemo(func() leadShape {
		w := width()
		return leadShape{wide: w >= sideBySide, cover: leadCoverFor(w)}
	})
}

// leadState is the state of the lead: its width, the picks' rows and their
// toggle, and the lead pick's selection and menu.
type leadState struct {
	width kit.WidthTracker
	open  *ui.Signal[bool]
	rows  rowsState
	pick  pickState
	skel  skeletonState
	cap   captioned
}

// leadBand is the top of Home: the page header and the lead, on a wash of the
// lead's cover (Go's pre-blurred backdrop under the ground scrim), full bleed
// like a collection header. Without a lead it is the plain header.
func (h *home) leadBand(lead bool, d *homeView, children func()) {
	if !lead {
		ui.Column().Key("band").Children(children)
		return
	}
	tk := theme.Current()
	gutter, bar := h.page.Gutter, tk.Metric["scrollbar"]
	item := func() *services.Item {
		if p := d.plan.Get(); p.lead != nil {
			return &p.lead.Items[0]
		}
		return nil
	}
	art := func() string {
		it := item()
		if it == nil {
			return ""
		}
		src := it.Art.Medium
		if src == "" {
			src = it.Art.Large
		}
		return kit.BackdropURL(src)
	}
	color := func() string {
		if it := item(); it != nil {
			return it.Color
		}
		return ""
	}
	// The band is the backdrop: what it holds draws over the wash.
	kit.Backdrop(h.env.Art, kit.BackdropOpts{Src: art, Color: color, Tone: kit.ToneGround}, children).Key("band").Style(
		s.AlignSelf(s.Stretch), s.NoShrink(true),
		s.Padding(func() s.Edges { g := gutter(); return s.Pad(kit.PagePadTop, g+bar, 24, g) }),
		s.Margin(func() s.Edges { g := gutter(); return s.Pad(-kit.PagePadTop, -(g + bar), 0, -g) }),
	)
}

// homeLead is the first "feature" shelf (Top Picks): its first pick large,
// with what it is, Apple's reason and its play control; every other pick
// follows as a running order (cover, name, reason, a hairline between rows)
// in one list beside it, so the first screen answers "what shall I play?"
// without scrolling. Apple's order is not numbered: a reader needs what is
// on offer, not its rank. Under 900 DIPs the lead is a row (cover, name) over
// the full-width order.
func (h *home) homeLead(sec services.Section, ctx kit.ItemsCtx) {
	st := &h.lead
	items := st.cap.of(sec.Items)
	first, rest := items[0], items[1:]
	title := sec.Title
	if title == "" {
		title = i18n.T("Top Picks")
	}
	root := ui.Column().Key("lead").Role(ui.RoleGroup).Label(title)
	shape := leadShapeOf(st.width.Track(root))
	root.Children(func() {
		kit.RuledHead(kit.RuledOpts{Title: title, Actions: func() {
			hidden := func() bool {
				cols := st.rows.Columns()
				return cols > 0 && len(rest) > cols*slateRows
			}
			ui.Show(func() bool { return hidden() || st.open.Get() }, func() { kit.ShowAll(len(sec.Items), st.open) })
		}})
		ui.DynamicOn(shape.Get, func(sh leadShape) {
			body := ui.Box().Key("body")
			if sh.wide {
				body.Style(s.Direction(s.Horizontal), s.Gap(leadGap), s.Align(s.Start))
			} else {
				body.Style(s.Direction(s.Vertical), s.Gap(20))
			}
			body.Style(s.Margin(12, 0, 0, 0)).Children(func() {
				h.leadPick(first, sh.cover, ctx)
				if len(rest) == 0 {
					return
				}
				order := ui.Column().Key("order").Style(s.MinWidth(0))
				if sh.wide {
					order.Style(s.Grow(1), s.Basis(0))
				}
				order.Children(func() {
					h.itemRows(&st.rows, func() []services.Item { return rest }, ctx, rowsOpts{
						Label: title, Rows: slateRows, Cols: 1, Min: rowMin, Open: st.open.Get, OnBackdrop: true,
						Inline: true, Rules: true,
					})
				})
			})
		})
	})
}

// pickState is the lead pick's selection and menu.
type pickState struct {
	sel   kit.Selection
	menus *kit.ActionMenus
}

// leadPick is the lead pick: its cover, name, artist or curator, the catalogue
// line and its controls. It selects, opens its menu on a right-click or
// Shift+F10 and drags like any tile.
func (h *home) leadPick(it services.Item, cover float32, ctx kit.ItemsCtx) {
	c := ui.Current()
	st := &h.lead.pick
	wide := cover > leadCoverNarrow
	menus := kit.MenusIn(&st.menus, h.env.Actions, &st.sel)
	tk := theme.Current()
	target, selectable := kit.ActionItemOf(it, ctx.Players)
	key := ""
	if selectable {
		key = "lead:" + it.Kind + ":" + it.ID
	}
	st.sel.Hold = func() bool { return menus.IsOpen() || kit.ConfirmPending() }
	st.sel.Rows(kit.RowKeys{key}, func(int) (kit.Item, bool) { return target, selectable })

	link := kit.ItemLink(it)
	withheld := ctx.Restricted && it.Explicit
	art := it.Art.Large
	if art == "" {
		art = it.Art.Medium
	}
	at := kit.ActionTarget{Item: target, Name: it.Name, Key: key}
	var opener ui.Element

	dragKey := key
	if dragKey == "" {
		dragKey = "lead"
	}
	w, src := kit.DragItem(kit.DragOpts{
		Key: dragKey, Scope: st, Art: h.env.Art, Row: !wide,
		Payload: func() *kit.DragPayload {
			if !selectable || withheld {
				return nil
			}
			return &kit.DragPayload{Items: []kit.Item{target}, Label: it.Name, Art: it.Art.Small}
		},
		Outer: func(w ui.Element) {
			w.Style(s.MinWidth(0)).Role(ui.RoleNone)
			if wide {
				w.Style(s.Width(cover), s.NoShrink(true))
			}
			if selectable {
				plate := theme.C("ink").Alpha(0.12)
				w.Draw(func(p *ui.Painter, r ui.Rect) {
					if st.sel.Set().PeekHas(key) {
						p.Fill(ui.Rect{X: r.X - 8, Y: r.Y - 8, W: r.W + 16, H: r.H + 16}, plate, tk.Radius["lg"])
					}
				})
				ui.Effect(func() {
					st.sel.Selected(key)
					w.Repaint()
				})
			}
			if withheld {
				w.Style(s.Opacity(0.5)).Tooltip(i18n.T("Explicit content is restricted on this account"))
			}
		},
		Source: func(e ui.Element) {
			if wide {
				e.Style(s.Align(s.Start), s.Gap(16))
			} else {
				e.Style(s.Align(s.End), s.Gap(20))
			}
			e.Style(s.Radius(tk.Radius["sm"])).Role(ui.RoleNone)
		},
	}, func(_, e ui.Element) {
		kit.Artwork(h.env.Art, art, cover, kit.ArtOpts{Edge: true, Round: kit.ItemRound(it)})
		ui.Column().Key("words").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(0, 0, 4, 0)).Children(func() {
			opener = h.titleBlock(it, "page", link, ctx)
			ui.Row().Key("controls").Style(s.Margin(20, 0, 0, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
				// A kind with no player (an artist, a curator) has no Play control
				// at all: no disabled one. A withheld explicit item shows it disabled.
				if ctx.Players.CanPlay(it) && !kit.PlaysWhenOpened(it, ctx.Players) {
					kit.PlayButtons(kit.PlayButtonsOpts{Label: it.Name, Disabled: withheld, OnPlay: func() { ctx.Players.PlayItem(it) }})
				}
				if selectable {
					menus.Trigger(e, at, kit.TriggerOpts{Header: true, Select: &st.sel}, opener)
				}
			})
		})
	})

	open := func() { h.open(it, ctx) }
	click := func(again bool) {
		if mods := kit.ModsOf(c.Modifiers()); (mods.Range || mods.Toggle) && selectable {
			st.sel.Click(0, mods)
		} else if !again {
			open()
		}
	}
	kit.ClickRun(src, click)
	kit.ClickRun(opener, click)
	st.sel.Keys(opener, func() int { return 0 })
	st.sel.OutsidePress(w)
	if selectable {
		menus.Popup()
	}
}

// titleBlock is the head of a featured item's text column: its name (a link
// when its page is served, plain text when it is not) in the type style, the
// subtitle and the catalogue line. It returns the name's button, the zero
// Element when the name is plain text.
func (h *home) titleBlock(it services.Item, style, link string, ctx kit.ItemsCtx) (opener ui.Element) {
	tk := theme.Current()
	ink := theme.C("ink")
	if link != "" && !h.opens(link) {
		// Its page is not served: the name is plain text.
		theme.Text(it.Name, style).Style(s.TextColor(ink), s.MaxLines(2), s.TextAlign(s.Start))
	} else {
		opener = ui.ButtonBase().Key("open").Group().Style(s.Justify(s.Start), s.Radius(tk.Radius["sm"])).Label(it.Name)
		if link != "" {
			opener.Role(ui.RoleLink)
		}
		// A station with no page plays when its name is pressed and pauses
		// while it plays: the name is that one button, with the mark after it.
		direct := kit.PlaysWhenOpened(it, ctx.Players)
		if direct {
			opener.Role(ui.RoleButton).Label(func() string { return kit.StationLabel(it, ctx) })
		}
		hovered := kit.RowHover(opener)
		opener.Children(func() {
			theme.Text(it.Name, style).Style(s.TextColor(ink), s.MaxLines(2), s.TextAlign(s.Start), s.GroupHover(s.Underline(true)))
			if direct {
				kit.StationCue(
					func() bool { return kit.StationPlaying(it, ctx) },
					func() bool { return hovered() || opener.Focused() },
				).Style(s.Margin(0, 0, 0, 8))
			}
		})
	}
	// One line, clipped: the full text is its tooltip. A hero card's line is
	// Apple's line about it (Description); otherwise the artist or curator.
	// A line that only repeats the name is left out.
	line := it.Subtitle
	if it.Description != "" {
		line = it.Description
	}
	if !kit.Repeats(it.Name, line) {
		theme.Text(line, "heading").Style(s.FontWeight(s.Weight(500)), s.TextColor(ink), s.SingleLine(true), s.Margin(6, 0, 0, 0)).Tooltip(line)
	}
	if meta := catalogueLine(it); meta != "" {
		theme.Text(meta, "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Margin(4, 0, 0, 0))
	}
	return opener
}

// signInLead is shown signed out: where the lead will be, what it needs and
// the one action.
func (h *home) signInLead() {
	kit.LedgerNotice("", i18n.T("Recommendations need Apple Music"), func() {
		theme.Text(i18n.T("Sign in to see picks, mixes and stations chosen for you."), "body").
			Style(s.TextColor(theme.C("ink-muted")), s.MaxWidth(60*9), s.Margin(4, 0, 0, 0))
	}, func() {
		kit.Button(i18n.T("Sign in"), kit.ButtonOpts{Size: kit.SizeSM}).Key("signin").OnClick(func() {
			if h.env.Surfaces != nil {
				h.env.Surfaces.OpenAccount()
			}
		})
	})
}

// offlineLead is shown offline with no copy of Home yet: nothing to retry,
// Sona fetches it when it reconnects.
func (h *home) offlineLead() {
	kit.LedgerNotice("wifi-off", i18n.T("No recommendations while offline"), func() {
		theme.Text(i18n.T("Sona fetches them as soon as it reconnects."), "body").
			Style(s.TextColor(theme.C("ink-muted")), s.MaxWidth(60*9), s.Margin(4, 0, 0, 0))
	}, nil)
}

// skeletonState is the loading lead's widths.
type skeletonState struct {
	width kit.WidthTracker
}

// leadSkeleton is the lead's shape while Home loads: the ruled head, the
// cover with the name's lines and the play circle, and the running order's
// eight rows.
func (h *home) leadSkeleton() {
	st := &h.lead.skel
	tk := theme.Current()
	hover, r := theme.C("hover"), tk.Radius["sm"]
	root := ui.Column().Key("lead-skeleton").Role(ui.RoleStatus).Label(i18n.T("Loading"))
	shape := leadShapeOf(st.width.Track(root))
	root.Children(func() {
		ui.Row().Key("head").Style(s.MinHeight(28), s.Margin(0, 0, 12, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
			kit.Bar(140, 16)
			kit.Rule()
		})
		ui.DynamicOn(shape.Get, func(sh leadShape) {
			body := ui.Box().Key("body")
			if sh.wide {
				body.Style(s.Direction(s.Horizontal), s.Gap(leadGap), s.Align(s.Start))
			} else {
				body.Style(s.Direction(s.Vertical), s.Gap(20))
			}
			body.Style(s.Margin(12, 0, 0, 0)).Children(func() {
				words := func() {
					ui.Column().Key("words").Style(s.Grow(1)).Children(func() {
						ui.Box().Style(s.Width(s.Percent(75)), s.Height(24), s.Radius(r), s.Background(hover))
						ui.Box().Style(s.Width(s.Percent(50)), s.Height(16), s.Radius(r), s.Background(hover), s.Margin(10, 0, 0, 0))
						ui.Box().Style(s.Width(40), s.Height(40), s.Radius(tk.Radius["full"]), s.Background(hover), s.Margin(20, 0, 0, 0))
					})
				}
				if sh.wide {
					ui.Column().Key("pick").Style(s.Width(sh.cover), s.NoShrink(true), s.Gap(16)).Children(func() {
						kit.Bar(sh.cover, sh.cover)
						words()
					})
				} else {
					ui.Row().Key("pick").Style(s.Gap(20), s.Align(s.End)).Children(func() {
						kit.Bar(sh.cover, sh.cover)
						words()
					})
				}
				order := ui.Column().Key("order").Style(s.MinWidth(0), s.Margin(0, -rowPadX, 0, -rowPadX))
				if sh.wide {
					order.Style(s.Grow(1), s.Basis(0))
				}
				order.Children(func() {
					for i := range slateRows {
						ui.Row().Key("row"+strconv.Itoa(i)).Style(s.Height(rowH), s.Padding(0, rowPadX, 0, rowPadX), s.Gap(rowGap), s.Align(s.Center)).Children(func() {
							kit.Bar(rowArt, rowArt)
							ui.Column().Style(s.Grow(1)).Children(func() {
								ui.Box().Style(s.Width(s.Percent(float32(40+(i%3)*10))), s.Height(14), s.Radius(r), s.Background(hover))
								ui.Box().Style(s.Width(s.Percent(30)), s.Height(12), s.Radius(r), s.Background(hover), s.Margin(6, 0, 0, 0))
							})
						})
					}
				})
			})
		})
	})
}

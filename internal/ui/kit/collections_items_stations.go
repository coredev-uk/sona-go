package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of the station list (v0.2.0's STATION_GRID), in DIPs: columns of
// 260 or more, 16 across and 4 down, 64 high rows, in a list that reaches 8
// beyond its parent on each side so the rows' own padding lines the text up.
const (
	stationMin    = 260
	stationGapX   = 16
	stationGapY   = 4
	stationRowH   = 64
	stationBleed  = 8
	stationArtDIP = 48
)

// StationListState is the state of a StationList: the width its columns
// follow.
type StationListState struct{ width WidthTracker }

// StationListOpts are the options of StationList.
type StationListOpts struct {
	// Label names the list when no heading labels it.
	Label string
	// OnPlay plays a station (the feature's player, or ItemPlayers).
	OnPlay func(services.Station)
}

// StationList is live stations as a dense list (v0.2.0's StationList): cover,
// name, what is on air (while the station plays and its stream names it) or
// its tagline or provider, and a play control; the one playing carries the
// equaliser. Radio's "Live now" and Apple's broadcaster sections share it.
//
// A station with a page (HasPage) links to it and has a play button, which
// the equaliser takes over while it plays: it pauses and resumes. A station
// without one (a local broadcaster has no schedule) is itself the play control:
// its name is a button that plays it (and pauses it while it plays), and its
// menu is beside it; a station with a page has the menu too. What plays is
// ctx.Current, ctx.Playing and ctx.OnAir (followed); ctx.Toggle pauses or
// resumes. stations is a slice, or a function, signal or memo of one.
func StationList[V ui.ListValue[services.Station]](st *StationListState, stations V, ctx ItemsCtx, o StationListOpts) {
	get := listOf[services.Station](stations)
	root := ui.Box().Style(style.GapX(stationGapX), style.GapY(stationGapY), style.Margin(0, -stationBleed, 0, -stationBleed)).
		Role(ui.RoleList).Label(o.Label)
	width := st.width.Track(root)
	root.Style(style.Columns(func() style.TrackList {
		return style.Repeat(max(1, int((width()+stationGapX)/(stationMin+stationGapX))), style.Fr(1))
	}))
	root.Children(func() {
		// The first frame measures; the next makes the rows.
		keptShow(func() bool { return width() > 0 }, func() {
			keptFor(get, func(s services.Station) string { return s.ID }, func(s services.Station) {
				stationRow(s, ctx, o)
			})
			if ctx.Menus != nil && !ctx.NoPopup {
				ctx.Menus.Popup()
			}
		})
	})
}

// stationRow is one station of the list.
func stationRow(s services.Station, ctx ItemsCtx, o StationListOpts) {
	tk := theme.Current()
	on := ui.NewMemo(func() bool {
		cur := ctx.current()
		return cur != nil && cur.ID == s.ID
	})
	row := ui.Row().Style(style.Height(stationRowH), style.Gap(12), style.Padding(0, 8, 0, 8), style.Radius(tk.Radius["md"])).Role(ui.RoleListItem)
	hot := HoverRow(row)
	unavailable := ""
	if !s.Playable {
		unavailable = StationUnavailableText(s.Unavailable)
	}
	line := func() string {
		if on.Get() {
			if oa := ctx.onAir(); oa != nil {
				return OnAirLine(*oa)
			}
		}
		if s.Tagline != "" {
			return s.Tagline
		}
		return s.Provider
	}

	row.Children(func() {
		// The hit area: the cover and the texts. A station with a page links
		// to it; one without is the play control itself.
		hit := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Gap(12), style.Align(style.Center), style.Justify(style.Start), style.Radius(tk.Radius["sm"]))
		if s.HasPage {
			hit.Role(ui.RoleLink).Label(s.Name)
		} else {
			// Named by its text, with the action after it.
			hit.Role(ui.RoleButton).Label(func() string {
				action := i18n.T("Play")
				if on.Get() && ctx.playing() {
					action = i18n.T("Pause")
				}
				return s.Name + " " + action
			})
			if !s.Playable {
				// The hit area lets the pointer through, so the row says why.
				hit.Disabled(true).IgnoreInput(true)
				row.Tooltip(unavailable)
			}
		}
		hit.Children(func() {
			itemsArtwork(ctx.Art, s.Art.Small, stationArtDIP, ArtOpts{Edge: true})
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				theme.StyleText(ui.Text(s.Name), "label").
					Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.TextAlign(style.Start),
						style.Dynamic(theme.Within(func() style.Attr {
							if on.Get() {
								return style.TextColor(theme.C("play-ink"))
							}
							return style.Attr{}
						})))
				theme.Text(line, "sub").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.TextAlign(style.Start))
			})
		})

		if s.HasPage {
			keptShow(on.Get, func() {
				// The equaliser replaces the Play button once the station
				// plays, and is its pause and resume control.
				eq := ui.ButtonBase().Role(ui.RoleButton).Label(func() string {
					if ctx.playing() {
						return i18n.T("Pause {name}", "name", s.Name)
					}
					return i18n.T("Play {name}", "name", s.Name)
				}).Style(style.Margin(0, 10, 0, 0), style.NoShrink(true), style.Padding(4), style.Radius(tk.Radius["full"]), style.Align(style.Center))
				eq.Children(func() { EqualiserBars(ctx.playingFn(), ctx.Motion) })
				eq.OnClick(func() {
					if ctx.Toggle != nil {
						hit.Focus()
						ctx.Toggle()
					}
				})
			}, func() {
				// Revealed on hover or focus; the equaliser replaces it once
				// the station plays, so focus stays in the row, on the link.
				// An unplayable station's button is disabled, and its tip
				// says why.
				var play ui.Element
				play = Button("", ButtonOpts{
					Variant: Ghost, Size: SizeSM, Icon: "play", Filled: true, Disabled: !s.Playable,
					A11yLabel: i18n.T("Play {name}", "name", s.Name), Tip: unavailable,
				}).Style(style.Radius(tk.Radius["full"]), style.NoShrink(true), style.Opacity(func() float32 {
					if hot() || play.Focused() {
						return 1
					}
					return 0
				}))
				play.OnClick(func() {
					if o.OnPlay != nil {
						ctx.opened(stationResult(s))
						hit.Focus()
						o.OnPlay(s)
					}
				})
			})
		} else {
			keptShow(on.Get, func() {
				ui.Row().Style(style.Margin(0, 4, 0, 0)).Children(func() { EqualiserBars(ctx.playingFn(), ctx.Motion) })
			}, func() {
				if !s.Playable {
					return
				}
				mark := ui.Row().Style(style.Margin(0, 4, 0, 0), style.NoShrink(true), style.TextColor(theme.C("ink-muted"))).IgnoreInput(true)
				Fade(mark, hot)
				mark.Children(func() { PlayGlyph(16, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true}) })
			})
		}
		// Every row has the station's menu, beside its play control. The row
		// opens it too, for a station that cannot be played: its disabled hit
		// area takes no pointer, so a right-click lands on the row.
		if ctx.Menus != nil {
			ctx.Menus.Trigger(row, ActionTarget{Item: StationItem(s), Name: s.Name}, TriggerOpts{Visible: hot}, hit)
		}

		ClickOnce(hit, func() {
			ctx.opened(stationResult(s))
			switch {
			case s.HasPage:
				ctx.nav(itemsPage("/station/", s.ID))
			case on.Peek():
				if ctx.Toggle != nil {
					ctx.Toggle()
				}
			case o.OnPlay != nil:
				o.OnPlay(s)
			}
		})
	})
}

// stationResult is a station as a result item, what OnOpen remembers.
func stationResult(s services.Station) services.Item {
	return services.Item{Kind: services.ItemStation, ID: s.ID, Name: s.Name, Art: s.Art, Station: &s}
}

// itemsArtwork is Artwork that tolerates a missing loader: a plain --hover
// box of the same size.
func itemsArtwork(l *ArtLoader, src string, size float32, o ArtOpts) ui.Element {
	if l == nil {
		return ui.Box().Style(style.Width(size), style.Height(size), style.Radius(theme.Current().Radius["sm"]), style.Background(theme.C("hover")))
	}
	return Artwork(l, src, size, o)
}

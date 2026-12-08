package radio

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// liveKind is how the live stations have fared.
type liveKind int

const (
	liveLoading liveKind = iota
	liveFailed
	liveNone
	liveBoard
)

// liveKey is what the live block is made of.
type liveKey struct {
	kind     liveKind
	stations listKey[services.Station]
	placed   listKey[services.Section]
	board    bool
}

// liveNow is what's on air: Apple Music's live stations as the programme
// guide, then the live shelves of Apple's page (the local broadcasters), each
// under a ruled head. The guide's own heading sits over its station column.
func (r *radio) liveNow(d *radioData, ctx kit.ItemsCtx) {
	pg := &r.radioPg
	title := i18n.T("Live Now")
	key := ui.NewMemo(func() liveKey {
		l, pl := d.live.Get(), d.placed.Get()
		k := liveKey{stations: keyOf(l.Data), placed: pl.src, board: pl.board}
		switch {
		case pending(l):
			k.kind = liveLoading
		case failed(l):
			k.kind = liveFailed
		case len(l.Data) == 0:
			k.kind = liveNone
		default:
			k.kind = liveBoard
		}
		return k
	})
	ui.Column().Key("live-now").Role(ui.RoleGroup).Label(title).Children(func() {
		ui.DynamicOn(key.Get, func(k liveKey) {
			head := railOpts{key: "live-state", title: title, style: "page", first: true}
			live := d.live.Peek()
			switch k.kind {
			case liveLoading:
				r.onAirSkeleton(&pg.loadingBoard)
			case liveFailed:
				pg.rail(head, func() {
					kit.ErrorBlock(i18n.T("Couldn't load the live stations"), func() error { return d.live.Get().Err }, kit.ErrorBlockOpts{
						OnRetry: func() { r.env.Queries.Invalidate(keyLive) }, Retrying: func() bool { return d.live.Get().Fetching },
					})
				})
			case liveNone:
				pg.rail(head, func() {
					kit.EmptyState(i18n.T("No live stations"), i18n.T("Apple Music lists no live radio for your storefront right now."), kit.EmptyOpts{})
				})
			default:
				r.onAirBoard(&pg.board, live.Data, ctx, pg.menus)
			}
			var other []services.Section
			for _, sec := range d.placed.Peek().live {
				if sec.Kind == services.SectionStations {
					r.broadcasters(sec, ctx)
					continue
				}
				other = append(other, sec)
			}
			if len(other) > 0 {
				ui.Column().Key("live-sections").Style(s.Margin(40, 0, 0, 0)).Children(func() {
					kit.EditorialSections(&pg.live, other, ctx, kit.EditorialOpts{})
				})
			}
		})
	})
}

// broadcasters is a station section of Apple's page (the local broadcasters)
// as a ruled block: its heading in the rail, "See all" under it, and the
// shared station list beside them.
func (r *radio) broadcasters(sec services.Section, ctx kit.ItemsCtx) {
	pg := &r.radioPg
	if pg.stations == nil {
		pg.stations = map[string]*kit.StationListState{}
	}
	if pg.stations[sec.ID] == nil {
		pg.stations[sec.ID] = &kit.StationListState{}
	}
	var stations []services.Station
	for i := range sec.Items {
		if sec.Items[i].Station != nil {
			stations = append(stations, *sec.Items[i].Station)
		}
	}
	var more func()
	if path := kit.RoomLink(sec); path != "" {
		more = func() { r.env.Nav.Push(path) }
	}
	pg.rail(railOpts{key: "live-" + sec.ID, title: sec.Title, style: "heading", gap: 40, pad: 20, group: true, more: more}, func() {
		kit.StationList(pg.stations[sec.ID], stations, ctx, kit.StationListOpts{
			Label: sec.Title,
			OnPlay: func(station services.Station) {
				// Playing a station plays the section's item for it.
				at := slices.IndexFunc(sec.Items, func(it services.Item) bool {
					return it.Station != nil && it.Station.ID == station.ID
				})
				if at >= 0 {
					ctx.Players.PlayItem(sec.Items[at])
				}
			},
		})
	})
}

// railOpts are the options of rail.
type railOpts struct {
	key, title string
	// style is the heading's type role: "page" for a band, "heading" for a
	// section of one.
	style string
	// first: nothing above it, so no rule and no space.
	first bool
	// gap is the space above the rule, pad the space under it.
	gap, pad float32
	// group names the block for assistive technology.
	group bool
	// more is a "See all" under the heading.
	more func()
	// head replaces the heading (a loading frame's bar).
	head func()
}

// railed is true when the page is wide enough to hang headings in a rail. It
// is followed.
func (pg *radioPage) railed() bool {
	if pg.Width() <= 0 {
		return true // the first frame; the next one knows the width
	}
	return pg.Inner() >= railMin
}

// rail lays out a block of the page as the guide does: a rule across the
// column, the heading hung in a rail at the left (as wide as the guide's
// station column) and the content beside it, starting where the guide's track
// starts. Where the window is too narrow for the rail the heading stands over
// the content.
func (pg *radioPage) rail(o railOpts, content func()) {
	box := ui.Column().Key(o.key)
	if o.group {
		box.Role(ui.RoleGroup).Label(o.title)
	}
	if !o.first {
		box.Style(s.Margin(o.gap, 0, 0, 0), s.Padding(o.pad, 0, 0, 0))
	}
	heading := func() {
		if o.head != nil {
			o.head()
			return
		}
		theme.Text(o.title, o.style).Style(s.TextColor(theme.C("ink")), s.MaxLines(2)).Role(ui.RoleHeading).Level(2)
		if o.more == nil {
			return
		}
		ink := theme.C("ink-muted")
		see := ui.ButtonBase().Key("more").Role(ui.RoleLink).Style(s.Height(28), s.Padding(0, 6, 0, 6), s.Margin(6, 0, 0, -6), s.Gap(2),
			s.Radius(theme.Current().Radius["md"]), s.AlignSelf(s.Start), s.TextColor(ink), s.Hover(s.TextColor(theme.C("ink")), s.Background(theme.C("hover"))))
		see.Children(func() {
			theme.Text(i18n.T("See all"), "sub").Style(s.SingleLine(true))
			theme.Glyph("chevron-right", 14, theme.GlyphOpts{Color: ink, Inherit: true})
		})
		see.OnClick(o.more)
	}
	railed := ui.NewMemo(pg.railed)
	box.Children(func() {
		if !o.first {
			ui.Box().Key("rule").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(1), s.Background(theme.C("line")))
		}
		ui.DynamicOn(railed.Get, func(railed bool) {
			if !railed {
				ui.Column().Key("head").Style(s.Margin(0, 0, headingGap, 0)).Children(heading)
				content()
				return
			}
			ui.Row().Key("rail").Style(s.Width(s.Fill), s.Align(s.Start)).Children(func() {
				ui.Column().Key("head").Style(s.Width(railW), s.NoShrink(true), s.PaddingEnd(16), s.Position(s.Sticky), s.Top(16)).Children(heading)
				ui.Column().Key("content").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(content)
			})
		})
	})
}

// band is a band of the page: a rule across the column, its heading in the
// rail, then its sections. lead builds what comes first (the user's
// stations).
func (r *radio) band(b band, lead bool, yours func(), ctx kit.ItemsCtx) {
	title := bandTitle(b.id)
	r.radioPg.rail(railOpts{key: "band-" + string(b.id), title: title, style: "page", gap: bandGap, pad: bandPad, group: true}, func() {
		if lead {
			ui.Column().Key("lead").Children(yours)
		}
		if len(b.sections) > 0 {
			kit.EditorialSections(r.radioPg.bandState(b.id), b.sections, ctx, kit.EditorialOpts{First: !lead})
		}
	})
}

// yours is the Stations band's lead: the user's own stations as a shelf, or,
// signed out, an empty state with the way in.
func (r *radio) yours(signedIn bool, recent []services.Station) {
	pg := &r.radioPg
	if signedIn && len(recent) > 0 {
		tiles := make([]kit.CoverItem, len(recent))
		for i, st := range recent {
			tiles[i] = r.stationCover(st)
		}
		kit.CoverShelf(&pg.yours, i18n.T("Your Stations"), tiles, kit.CoverShelfOpts{
			CoverOpts: kit.CoverOpts{Art: r.env.Art, Motion: r.env.Motion, Menus: pg.yoursMenus},
			First:     true,
		})
		return
	}
	var action *kit.EmptyAction
	if r.env.Surfaces != nil {
		action = &kit.EmptyAction{Label: i18n.T("Sign in"), Run: r.env.Surfaces.OpenAccount}
	}
	kit.EmptyState(i18n.T("Your Stations"), i18n.T("Sign in to see the stations you play in Apple Music on any of your devices."),
		kit.EmptyOpts{Action: action})
}

// bandsSkeleton is the frame of Apple's radio page while it loads: the local
// broadcasters' ruled head and rows, then the first band's rule, heading and
// shelves, each at the place it will land.
func (r *radio) bandsSkeleton() {
	pg := &r.radioPg
	headBar := func(w, h float32) func() { return func() { kit.Bar(w, h) } }
	tk := theme.Current()
	ui.Column().Key("bands-skeleton").Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		pg.rail(railOpts{key: "broadcasters", gap: 40, pad: 20, head: headBar(128, 22)}, func() {
			root := ui.Box().Key("stations").Style(s.GapX(16), s.GapY(4), s.Margin(0, -8, 0, -8))
			width := pg.loadingStations.Track(root)
			root.Style(s.Columns(func() s.TrackList { return s.Repeat(max(1, int((width()+16)/(260+16))), s.Fr(1)) }))
			root.Children(func() {
				// The first frame measures; the next makes the rows.
				ui.Show(func() bool { return width() > 0 }, func() {
					for i := range 8 {
						ui.Row().Key(i).Style(s.Height(64), s.Padding(0, 8, 0, 8), s.Gap(12), s.Align(s.Center)).Children(func() {
							kit.Bar(48, 48)
							kit.Bar(112, 14)
						})
					}
				})
			})
		})
		pg.rail(railOpts{key: "first-band", gap: bandGap, pad: bandPad, head: headBar(112, 30)}, func() {
			ui.Column().Key("shelves").Style(s.Gap(40)).Children(func() {
				for sh := range 2 {
					ui.Column().Key(sh).Children(func() {
						ui.Row().Style(s.Height(28), s.Margin(0, 0, 12, 0), s.Align(s.Center)).Children(func() { kit.Bar(160, 16) })
						root := ui.Row().Key("tiles").Style(s.Gap(tk.Metric["tile-gap-x"]), s.Width(s.Fill), s.Overflow(s.Clip))
						width := pg.loadingTiles.Track(root)
						root.Children(func() {
							// The first frame measures; the next makes the tiles.
							ui.DynamicOn(func() float32 {
								if width() <= 0 {
									return 0
								}
								_, tile := kit.CoverColumns(width(), tk.Metric["tile-min"])
								return tile
							}, func(tile float32) {
								if tile <= 0 {
									ui.Box().Style(s.Height(1))
									return
								}
								cols, _ := kit.CoverColumns(ui.Untrack(width), tk.Metric["tile-min"])
								for i := range cols {
									ui.Column().Key(i).Style(s.Width(tile)).Children(func() {
										kit.Bar(tile, tile)
										ui.Box().Style(s.Width(s.Percent(75)), s.Height(14), s.Margin(8, 0, 0, 0), s.Radius(tk.Radius["sm"]), s.Background(theme.C("hover")))
										ui.Box().Style(s.Width(s.Percent(50)), s.Height(12), s.Margin(6, 0, 0, 0), s.Radius(tk.Radius["sm"]), s.Background(theme.C("hover")))
									})
								}
							})
						})
					})
				}
			})
		})
	})
}

package home

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// rowShelfRows is the rows shown before "Show all" on a row shelf.
	rowShelfRows = 2
	// featureMin is the smallest cover of a feature shelf.
	featureMin = 176
	// stripMin is the smallest cover of Recently Played, a strip of one row:
	// squares of 112 to about 130 DIPs with the name and the line under.
	stripMin = 112
	// The lone hero card (heroCard): the item's square art, heroTile (or
	// heroTileNarrow in a row under heroNarrowUnder), and its name, line
	// and controls beside it, heroGap apart, on a band washed in the art's
	// colour with heroPad inside it.
	heroTile        = 200
	heroTileNarrow  = 128
	heroNarrowUnder = 560
	heroGap         = 24
	heroPad         = 32
)

// captioned keeps the shelf's items without their shared caption between
// frames: withoutSharedCaption copies, and the rows and tiles compare their
// items by place.
type captioned struct {
	src *services.Item
	n   int
	out []services.Item
}

func (cp *captioned) of(items []services.Item) []services.Item {
	if len(items) == 0 {
		return items
	}
	if cp.src != &items[0] || cp.n != len(items) {
		cp.src, cp.n, cp.out = &items[0], len(items), withoutSharedCaption(items)
	}
	return cp.out
}

// homeSection is one shelf shown in full, set by what it holds.
func (h *home) homeSection(sec services.Section, ctx kit.ItemsCtx) {
	st := h.section(sec.ID)
	ctx.Menus = st.menus
	more := shelfMore(sec)
	switch sec.Kind {
	case services.SectionHero:
		if len(sec.Items) == 1 {
			h.heroCard(&st.hero, sec.Items[0], ctx, st.menus)
			return
		}
		h.editorial(st, sec, ctx)
	case services.SectionFeature:
		h.itemShelf(st, sec.Title, st.cap.of(sec.Items), ctx, shelfOpts{more: more, min: featureMin})
	case services.SectionConcerts:
		// Home's concerts shelf is the concerts feature's (ConcertsService
		// near the chosen city): features do not import each other, so the
		// concerts module hands it over through the Env.
		if h.env.ConcertsShelf != nil {
			h.env.ConcertsShelf(false)
		}
	case services.SectionShelf:
		switch {
		case sec.Source == recentlyPlayed:
			h.stripShelf(st, sec, ctx)
		case isStations(sec):
			h.rowShelf(st, sec, ctx)
		default:
			h.itemShelf(st, sec.Title, st.cap.of(sec.Items), ctx, shelfOpts{more: more})
		}
	default:
		h.editorial(st, sec, ctx)
	}
}

// releasesShelf is whether the artist tracker's shelf is on the page this visit.
// It is decided the first time Home sets its shelves: shown if the module draws
// it then, out if it does not (nothing unread or upcoming, or its list not read
// yet). It is never added after that, because it would push down shelves that
// are already painted; it can only go (the last release read, the tracker
// turned off), which moves what is under it up and nothing above it.
type releasesShelf int

const (
	shelfUndecided releasesShelf = iota
	shelfShown
	shelfOut
)

// newReleases is the artist tracker's shelf, "New from Artists You Love", right
// under the lead and before Apple's shelves: it is the shelf with a date on it.
// It is the newreleases feature's (ArtistTrackerService's unread and upcoming
// releases) and, as the concerts shelf, handed over through the Env; it draws
// nothing while there is nothing to show, and Home sets it in its own ruled head.
// The module reads its list from SQLite at start-up, so it is there by the time
// Apple's page is (releasesShelf). The module is a component made here once; a
// shelf it shows after it was made (frame called later) is only let in when
// the shelf was drawn as the page was.
func (h *home) newReleases() {
	if h.env.NewReleasesShelf == nil || h.releases == shelfOut {
		return
	}
	making, drew := true, false
	h.env.NewReleasesShelf(func(title string, more func(), body func()) {
		if !making && h.releases != shelfShown {
			return
		}
		drew = drew || making
		kit.RuledShelf(kit.RuledOpts{Title: title, More: more}, body)
	})
	making = false
	h.releases = shelfOut
	if drew {
		h.releases = shelfShown
	}
}

// editorial sets a section as the shared editorial sections do (v0.2.0's
// EditorialSections over one section).
func (h *home) editorial(st *sectionState, sec services.Section, ctx kit.ItemsCtx) {
	kit.EditorialSections(&st.ed, []services.Section{sec}, ctx, kit.EditorialOpts{MoreFor: shelfMore})
}

// shelfOpts are the options of itemShelf.
type shelfOpts struct {
	// more is the section's own "See all" page, as a route path.
	more string
	// min is the smallest tile (the cover shelf's 160 when zero).
	min float32
}

// seeAll is the head's link to a section's own page, as a route path ("" for
// none).
func seeAll(more string, ctx kit.ItemsCtx) func() {
	if more == "" {
		return nil
	}
	return func() {
		if ctx.Nav != nil {
			ctx.Nav(more)
		}
	}
}

// showAll is the head's "Show all {count}" toggle of a shelf that opens in
// place, while more were sent than fit in rows rows of the columns the list
// fitted (or it is open, to close it again).
func showAll(count int, rows int, cols func() int, open *ui.Signal[bool]) func() {
	return func() {
		ui.Show(func() bool { c := cols(); return (c > 0 && count > c*rows) || open.Get() }, func() { kit.ShowAll(count, open) })
	}
}

// itemShelf is a ruled shelf of item tiles, as many as fit in one row and never
// scrolling sideways. A section with its own page links "See all" there;
// otherwise "Show all {count}" opens the rest in place when more were sent
// than fit. It builds nothing for an empty list.
func (h *home) itemShelf(st *sectionState, title string, items []services.Item, ctx kit.ItemsCtx, o shelfOpts) {
	if len(items) == 0 {
		return
	}
	ro := kit.RuledOpts{Title: title, More: seeAll(o.more, ctx)}
	if ro.More == nil {
		ro.Actions = showAll(len(items), 1, st.shelf.Columns, st.open)
	}
	kit.RuledShelf(ro, func() {
		label := title
		if label == "" {
			label = i18n.T("Items")
		}
		if st.cover == nil {
			// The shelf's own menu over its own selection: the page's one
			// menu cannot act on every shelf's selection.
			st.cover = kit.NewActionMenus(h.env.Actions, &st.shelf.Sel)
		}
		// The tiles follow what plays (a station with no page reads "Pause"
		// while it plays).
		tiles := ui.NewMemoFunc(func() []kit.CoverItem {
			out := make([]kit.CoverItem, len(items))
			for i := range out {
				out[i] = kit.CoverItemOf(items[i], ctx, i)
			}
			return out
		}, nil)
		kit.CoverRow(&st.shelf, tiles, kit.CoverRowOpts{
			CoverOpts: kit.CoverOpts{
				Label: label, Min: o.min, Video: kit.RowAspect(items) == kit.AspectVideo, Art: ctx.Art,
				Motion: ctx.Motion, Menus: st.cover, Restricted: ctx.Restricted,
			},
			Rows: 1,
			All:  st.open.Get,
		})
	})
}

// stripShelf is Recently Played: one row of covers (squares of 112 to about
// 130 DIPs, the name and the line under each), the thing you go back to. It is
// one Tab stop like every list of Home: the arrow keys, Home and End move,
// Enter opens, Space plays. "Show all N" opens the rest in place.
func (h *home) stripShelf(st *sectionState, sec services.Section, ctx kit.ItemsCtx) {
	items := st.cap.of(sec.Items)
	so := kit.RuledOpts{Title: sec.Title, More: seeAll(shelfMore(sec), ctx)}
	if so.More == nil {
		so.Actions = showAll(len(sec.Items), 1, st.rows.Columns, st.open)
	}
	kit.RuledShelf(so, func() {
		h.itemRows(&st.rows, func() []services.Item { return items }, ctx, rowsOpts{
			Label: sec.Title, Rows: 1, Open: st.open.Get, Min: stripMin, Tile: true,
		})
	})
}

// rowShelf is a shelf of stations as compact rows: what plays at once needs a
// play control and a name more than a large cover. "Show all N" opens the rest
// in place when the shelf has no page of its own and its rows overflow.
func (h *home) rowShelf(st *sectionState, sec services.Section, ctx kit.ItemsCtx) {
	items := st.cap.of(sec.Items)
	so := kit.RuledOpts{Title: sec.Title, More: seeAll(shelfMore(sec), ctx)}
	if so.More == nil {
		so.Actions = showAll(len(sec.Items), rowShelfRows, st.rows.Columns, st.open)
	}
	kit.RuledShelf(so, func() {
		h.itemRows(&st.rows, func() []services.Item { return items }, ctx, rowsOpts{
			Label: sec.Title, Rows: rowShelfRows, Open: st.open.Get,
		})
	})
}

// heroCard is an untitled hero shelf with one card (Apple's featured station
// on Home): a band across the row washed in the card's colour (the art's
// pre-blurred backdrop under the ground scrim, as the lead band is), holding
// its square art and, beside it, its name, line and play control. The wide
// banner is not used: for Apple's stations it is a gradient with the name
// in a corner, and shown large it is mostly empty colour.
type heroCard struct {
	width kit.WidthTracker
}

// heroArt is the hero card's square picture: its cover, else the centre
// square of its banner, which the CDN crops to the box.
func heroArt(it services.Item) string {
	for _, src := range []string{it.Art.Large, it.Art.Medium, it.Wide.Large, it.Wide.Medium} {
		if src != "" {
			return src
		}
	}
	return ""
}

func (h *home) heroCard(hc *heroCard, it services.Item, ctx kit.ItemsCtx, menus *kit.ActionMenus) {
	tk := theme.Current()
	root := ui.Column().Key("hero").Style(s.Margin(kit.ShelfGapTop, 0, 0, 0)).Role(ui.RoleGroup).Label(i18n.T("Featured"))
	width := hc.width.Track(root)
	tile := ui.NewMemo(func() float32 {
		if width() < heroNarrowUnder {
			return heroTileNarrow
		}
		return heroTile
	})
	src := heroArt(it)
	wash := it.Art.Medium
	if wash == "" {
		wash = it.Art.Large
	}
	link := kit.ItemLink(it)
	target, hasTarget := kit.ActionItemOf(it, ctx.Players)
	var opener ui.Element
	// The group keeps its role and name; the menu is wired to the unnamed row
	// inside, so the group itself takes no press.
	var inner ui.Element
	root.Children(func() {
		band := kit.Backdrop(h.env.Art, kit.BackdropOpts{Src: kit.BackdropURL(wash), Color: it.Color, Tone: kit.ToneGround}, func() {
			inner = ui.Row().Key("body").Style(s.Gap(heroGap), s.Align(s.Center))
			inner.Children(func() {
				bg := theme.C("hover")
				if col, ok := kit.ParseHex(it.Color); ok {
					bg = col
				}
				sh := tk.Shadow["float"]
				ui.Box().Key("art").Style(s.Width(tile.Get), s.Height(tile.Get), s.NoShrink(true), s.Radius(tk.Radius["sm"]), s.Overflow(s.ClipY), s.Background(bg),
					s.Shadow(s.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color})).Children(func() {
					if src != "" {
						// The colour block stays while the picture loads and
						// if it fails.
						ui.DynamicOn(tile.Get, func(size float32) {
							kit.Artwork(h.env.Art, src, size, kit.ArtOpts{Aspect: 1, Edge: true, Fallback: func() {}})
						})
					}
				})
				ui.Column().Key("text").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					opener = h.titleBlock(it, "page", link, ctx)
					kit.ClickOnce(opener, func() { h.open(it, ctx) })
					ui.Row().Key("controls").Style(s.Margin(20, 0, 0, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
						if ctx.Players.CanPlay(it) && !kit.PlaysWhenOpened(it, ctx.Players) {
							kit.PlayButtons(kit.PlayButtonsOpts{Label: it.Name, OnPlay: func() { ctx.Players.PlayItem(it) }})
						}
						if hasTarget {
							menus.Trigger(inner, kit.ActionTarget{Item: target, Name: it.Name}, kit.TriggerOpts{Header: true}, opener)
						}
					})
				})
			})
		})
		band.Style(s.Width(s.Fill), s.Padding(heroPad))
		menus.Popup()
	})
}

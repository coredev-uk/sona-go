package discover

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// editorialPage is the state of the curator, multiroom and grouping pages.
type editorialPage struct {
	pg     pageView
	menus  *kit.ActionMenus
	ed     kit.EditorialState
	skel   kit.WidthTracker
	banner kit.WidthTracker
	// key is the page the sections' state belongs to.
	key string
}

// maxBanner is the tallest a campaign banner gets (max-h-64).
const maxBanner = 256

func (d *discover) curatorPage(r *ui.Route)   { d.editorialPage(r, kindCurator) }
func (d *discover) multiroomPage(r *ui.Route) { d.editorialPage(r, kindMultiroom) }
func (d *discover) groupingPage(r *ui.Route)  { d.editorialPage(r, kindGrouping) }

// editorialPage is a curator (genre, radio show, brand), multiroom (campaign)
// or grouping (hub) page: its header and its sections.
func (d *discover) editorialPage(r *ui.Route, kind string) {
	st := &d.edit
	id := r.Param("id")
	key := kind + "/" + id
	if st.key != key {
		st.ed = kit.EditorialState{} // another page's sections
		st.key = key
	}
	q := resultOf(func() store.Result[services.EditorialPage] { return d.editorial(kind, id) })
	r.Title(func() string {
		if res := q.Get(); res.HasData {
			return res.Data.Title
		}
		return ""
	})
	st.pg.body(func() string { return key }, func(_ *kit.Pane) {
		ui.DynamicOn(stateOf(q).Get, func(k loadState) {
			switch k {
			case stateLoaded:
				remakeOn(func() services.EditorialPage { return q.Get().Data }, func(p services.EditorialPage) {
					d.editorialHeader(p)
					if len(p.Sections) == 0 {
						d.emptyPage()
						return
					}
					ctx := d.env.ItemsCtx(st.menus)
					kit.EditorialSections(&st.ed, p.Sections, ctx, kit.EditorialOpts{First: true})
				})
			case stateFailed:
				var title string
				switch kind {
				case kindCurator:
					title = i18n.T("Couldn't load this curator")
				case kindMultiroom:
					title = i18n.T("Couldn't load this collection")
				default:
					title = i18n.T("Couldn't load this page")
				}
				kit.QueryError(d.env.Queries, title, q.Get, keyPage(kind, id))
			default:
				d.masthead("", nil, true, nil)
				d.shelvesSkeleton(&st.skel, false)
			}
		})
	})
}

// editorialHeader is the page's header: a curator has a square logo and gets
// the collection header (title, byline, notes, its colour behind); a campaign
// or hub has a banner or nothing: the banner, the title and its notes.
func (d *discover) editorialHeader(p services.EditorialPage) {
	st := &d.edit
	meta := freshness(p.FetchedAt, p.Stale, d.now())
	if p.Art.Large != "" {
		o := kit.CollectionHeaderOpts{
			Title: p.Title, Art: p.Art.Large, Loader: d.env.Art, Description: p.Notes,
			Wash: &kit.BackdropOpts{Color: p.Color, Tone: kit.ToneGround},
		}
		if p.Subtitle != "" {
			o.Byline = func() { ui.Text(p.Subtitle) }
		}
		if p.Stale {
			o.Meta = meta
		}
		kit.CollectionHeader(o)
		return
	}
	if p.Wide.Large != "" {
		d.banner(&st.banner, p.Wide.Large, p.Color)
	}
	subline := p.Subtitle
	if p.Stale {
		subline = meta
	}
	d.masthead(p.Title, func() string { return subline }, false, nil)
	if p.Notes != "" {
		body := theme.Current().Type["ui"]
		ui.Text(p.Notes).Style(s.FontSize(body.Size), s.FixedLineHeight(body.LineHeight), s.TextColor(theme.C("ink-muted")), s.MaxWidth(72*9), s.Margin(-12, 0, 32, 0))
	}
}

// bannerGeo is the width a banner is laid out at and the size its picture is
// asked for.
type bannerGeo struct{ width, size float32 }

// banner is a campaign banner at its own shape, at most 256 tall,
// letterboxed on its own colour when that cap bites; never cropped.
func (d *discover) banner(m *kit.WidthTracker, src, colour string) {
	tk := theme.Current()
	aspect := kit.ArtAspect(src)
	col, hasColour := kit.ParseHex(colour)
	root := ui.Row().Key("banner")
	width := m.Track(root)
	geo := ui.NewMemo(func() bannerGeo {
		w := width()
		if w <= 0 {
			return bannerGeo{}
		}
		// Rounded up to 40 DIPs, so resizing the window reuses cached sizes.
		w = min(w, maxBanner*aspect)
		return bannerGeo{w, float32(math.Ceil(float64(w)/40) * 40)}
	})
	// A banner that will not load leaves nothing: no grey box.
	failed := func() bool {
		g := geo.Get()
		return g.width > 0 && d.env.Art.Failed(src, g.size, g.size/aspect)
	}
	root.Style(s.Width(s.Fill), s.Justify(s.Center), s.Radius(tk.Radius["sm"]), s.Overflow(s.ClipY), s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			if failed() {
				return s.Of(s.Margin(0))
			}
			bg := theme.C("hover")
			if hasColour {
				bg = col
			}
			return s.Of(s.Margin(0, 0, 24, 0), s.Background(bg))
		}))
	root.Children(func() {
		ui.DynamicOn(func() bannerGeo {
			if failed() {
				return bannerGeo{}
			}
			return geo.Get()
		}, func(g bannerGeo) {
			if g.width <= 0 {
				ui.Box().Style(s.Height(0))
				return
			}
			ui.Box().Key("art").Style(s.Width(g.width), s.NoShrink(true)).Children(func() {
				kit.FluidArtwork(d.env.Art, src, g.size, kit.ArtOpts{Aspect: aspect})
			})
		})
	})
}

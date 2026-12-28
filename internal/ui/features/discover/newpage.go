package discover

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// newPage is the state of Discover's page.
type newPage struct {
	pg    pageView
	menus *kit.ActionMenus
	ed    kit.EditorialState

	// What loads: the skeletons' measures.
	frontSkel, shelvesSkel kit.WidthTracker

	// anchors are the places in the page's content the contents jump to, by
	// anchor; focus is the anchor that holds the keyboard focus after a jump.
	// Both are made with the page.
	anchors map[string]ui.Element
	focus   *ui.Signal[string]
}

// issue is the page's sections as v0.2.0's Issue sets them: the hero is the
// front page, the rest are in bands.
type issue struct {
	hero  []services.Item
	bands []issueBand
}

type issueBand struct {
	band
	// anchor and title are the band's; each section's anchor is
	// anchor-<index>.
	anchor, title string
}

// makeIssue sets the page: the first hero section is the front page, and
// what it shows isn't repeated in the cover shelves below it (unless that
// would empty the shelf); the other sections go to their bands.
func makeIssue(sections []services.Section) issue {
	var out issue
	hero := -1
	for i := range sections {
		if sections[i].Kind == services.SectionHero {
			hero = i
			break
		}
	}
	featured := map[string]bool{}
	if hero >= 0 {
		out.hero = sections[hero].Items
		for _, it := range out.hero {
			if it.ID != "" {
				featured[it.Kind+":"+it.ID] = true
			}
		}
	}
	var below []services.Section
	for i, sec := range sections {
		if i == hero {
			continue
		}
		if sec.Kind == services.SectionShelf || sec.Kind == services.SectionFeature {
			var items []services.Item
			for _, it := range sec.Items {
				if !featured[it.Kind+":"+it.ID] {
					items = append(items, it)
				}
			}
			if len(items) > 0 {
				sec.Items = items
			}
		}
		below = append(below, sec)
	}
	for _, b := range toBands(below) {
		out.bands = append(out.bands, issueBand{band: b, anchor: "new:" + string(b.id), title: bandTitle(b.id)})
	}
	return out
}

// newPage is Discover: Apple Music's editorial front page, set as Sona's own
// issue: the featured cards as a lead and a list, the contents, then the
// shelves in bands (songs and albums, playlists, radio, videos, browse).
func (d *discover) newPage(_ *ui.Route) {
	st := &d.newPg
	st.anchors = map[string]ui.Element{}
	st.focus = ui.NewSignal("")
	q := resultOf(func() store.Result[services.EditorialPage] { return d.editorial(kindNew, "") })
	st.pg.body(func() string { return pathNew }, func(_ *kit.Pane) {
		ui.DynamicOn(stateOf(q).Get, func(k loadState) {
			switch k {
			case stateLoaded:
				d.masthead(i18n.T("Discover"), func() string {
					p := q.Get().Data
					return freshness(p.FetchedAt, p.Stale, d.now())
				}, false, nil)
				remakeOn(func() []services.Section { return q.Get().Data.Sections }, func(sections []services.Section) {
					if len(sections) == 0 {
						d.emptyPage()
						return
					}
					d.issueView(makeIssue(sections))
				})
			case stateFailed:
				d.masthead(i18n.T("Discover"), nil, false, nil)
				kit.QueryError(d.env.Queries, i18n.T("Couldn't load what's new"), q.Get, keyPage(kindNew, ""))
			default:
				d.masthead(i18n.T("Discover"), nil, true, nil)
				d.newSkeleton()
			}
		})
	})
}

// anchorOf marks e as a place the contents jump to: it takes the keyboard
// focus after a jump (a TabStop(false), so Tab never stops at it). While it
// has the focus it is a group named label (the shelf's title), so that what
// the focus lands on is read; label "" leaves a place that is named already.
func (d *discover) anchorOf(e ui.Element, id, label string) ui.Element {
	st := &d.newPg
	st.anchors[id] = e
	focus := st.focus
	e.OnFocus(func(on bool) {
		if !on && focus.Peek() == id {
			focus.Set("")
		}
	})
	if label != "" {
		e.Role(ui.RoleGroup).Label(func() string {
			if focus.Get() == id {
				return label
			}
			return ""
		})
	}
	ui.Effect(func() {
		if focus.Get() == id {
			e.Focusable().TabStop(false).FocusRing(false)
		}
	})
	return e
}

// anchorY is the anchor's place in the page's content (0, false for none).
// Read it in a handler.
func (d *discover) anchorY(id string) (float32, bool) {
	st := &d.newPg
	e, ok := st.anchors[id]
	if !ok || !e.Valid() {
		return 0, false
	}
	return e.Bounds().Y - st.pg.Top() + st.pg.Pos.Y(), true
}

// jump scrolls the anchor to the top of the page (the 24 DIPs of room its
// scroll margin leaves) and moves the focus to it.
func (d *discover) jump(id string) {
	st := &d.newPg
	if y, ok := d.anchorY(id); ok {
		st.pg.Pos.ScrollTo(0, max(0, y-24))
	}
	st.focus.Set(id)
	ui.Flush()
	if e, ok := st.anchors[id]; ok {
		e.Focus()
	}
}

// issueView is the page's content once it has sections.
func (d *discover) issueView(is issue) {
	st := &d.newPg
	ctx := d.env.ItemsCtx(st.menus)
	ctx.NoPopup = true // the page draws the menus' popup once, after the shelves
	if len(is.hero) > 0 {
		d.frontPage(is.hero, ctx)
	}
	if len(is.bands) > 1 {
		d.contents(is.bands)
	}
	ui.Column().Key("bands").Style(s.Width(s.Fill)).Children(func() {
		for bi, b := range is.bands {
			sec := ui.Column().Key("band:" + string(b.id)).Style(s.Width(s.Fill)).Role(ui.RoleGroup).Label(b.title)
			if bi > 0 {
				sec.Style(s.Margin(56, 0, 0, 0))
			}
			d.anchorOf(sec, b.anchor, "")
			sec.Children(func() {
				ui.Box().Key("rule").Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C("line")))
				shelves := func() {
					for i, sh := range b.sections {
						w := ui.Column().Key(strconv.Itoa(i) + ":" + sh.ID).Style(s.Width(s.Fill))
						// An untitled link list continues the one above it.
						if i > 0 && (sh.Kind != services.SectionLinks || sh.Title != "") {
							w.Style(s.Margin(40, 0, 0, 0))
						}
						d.anchorOf(w, b.anchor+"-"+strconv.Itoa(i), sh.Title)
						w.Children(func() {
							kit.EditorialSections(&st.ed, []services.Section{sh}, ctx, kit.EditorialOpts{First: true})
						})
					}
				}
				ui.Show(func() bool { return st.pg.Width() >= marginAt }, func() {
					// The heading stands in a margin column beside its shelves; the
					// shelves' first title is set 6 lower, so the two baselines meet.
					ui.Row().Key("body").Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0), s.Gap(marginGap), s.Align(s.Start)).Children(func() {
						ui.Column().Key("margin").Style(s.Width(marginWidth), s.NoShrink(true)).Children(func() { bandHeading(b.title) })
						ui.Column().Key("shelves").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Margin(6, 0, 0, 0)).Children(shelves)
					})
				}, func() {
					bandHeading(b.title).Style(s.Margin(24, 0, 20, 0))
					shelves()
				})
			})
		}
	})
	st.menus.Popup()
}

// bandHeading is a band's name, at the page-title size (the rule above it is
// what sets it apart from the page's h1).
func bandHeading(title string) ui.Element {
	return theme.Text(title, "title").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
}

// contents is the page's contents: side by side, wrapping when the width runs
// out, a column for each band, its button (with the number of its titled
// shelves) over a button for each of its shelves, each a jump to that place. It
// saves scrolling (and tabbing) through a page of twenty-odd shelves to reach
// one near the end.
func (d *discover) contents(bands []issueBand) {
	label := i18n.T("On this page")
	ui.Column().Key("contents").Style(s.Width(s.Fill), s.Margin(0, 0, 48, 0)).Role(ui.RoleGroup).Label(label).Children(func() {
		theme.Text(label, "heading").Style(s.TextColor(theme.C("ink")), s.Margin(0, 0, 12, 0)).Role(ui.RoleHeading).Level(2)
		ui.Row().Key("columns").Style(s.Width(s.Fill), s.Wrap(true), s.Gap(24), s.Align(s.Start)).Children(func() {
			for _, b := range bands {
				var titled []int
				for i, sh := range b.sections {
					if sh.Title != "" {
						titled = append(titled, i)
					}
				}
				ui.Column().Key(b.anchor).Style(s.Width(contentsColumn), s.NoShrink(true), s.Gap(2)).Children(func() {
					d.jumpButton(b.anchor, b.title, len(titled))
					ui.Column().Key("shelves").Role(ui.RoleList).Label(b.title).Style(s.Margin(4, 0, 0, 0)).Children(func() {
						for _, i := range titled {
							ui.Row().Key(i).Style(s.MinWidth(0)).Role(ui.RoleListItem).Label(b.sections[i].Title).Children(func() {
								d.shelfButton(b.anchor+"-"+strconv.Itoa(i), b.sections[i].Title)
							})
						}
					})
				})
			}
		})
	})
}

// shelfButton is a shelf of the contents: a button that jumps to the shelf at
// 13 muted, underlined while hovered.
func (d *discover) shelfButton(id, title string) ui.Element {
	tk := theme.Current()
	b := ui.ButtonBase().Key(id).Label(title).Style(s.Radius(tk.Radius["sm"]), s.AlignSelf(s.Start), s.MinWidth(0), s.Padding(0, 12, 0, 12), s.Height(24), s.Align(s.Center))
	hover := ui.NewSignal(false)
	b.OnHover(func(in bool) { hover.Set(in) })
	b.Children(func() {
		theme.Text(title, "secondary").Style(s.SingleLine(true), s.MinWidth(0),
			s.TextColor(func() s.Color {
				if hover.Get() {
					return theme.C("ink")
				}
				return theme.C("ink-muted")
			}), s.Underline(hover.Get))
	})
	b.OnClick(func() {
		d.jump(id)
	})
	return b
}

// jumpButton is a band's button of the contents: its name and its number of
// shelves, jumping to the band's place.
func (d *discover) jumpButton(id, title string, shelves int) ui.Element {
	tk := theme.Current()
	b := ui.ButtonBase().Key(id).Label(title).Style(s.Height(tk.Metric["control"]), s.Padding(0, 12, 0, 12), s.Gap(8), s.Align(s.Center), s.Radius(tk.Radius["md"]), s.AlignSelf(s.Start),
		s.Background(theme.C("hover")), s.Hover(s.Background(theme.C("active"))), theme.FadeStyle("press"))
	if shelves > 0 {
		b.Description(i18n.T("{0, plural, one {# shelf} other {# shelves}}", "0", shelves))
	}
	b.Children(func() {
		theme.Text(title, "label").Style(s.TextColor(theme.C("ink")), s.SingleLine(true))
		if shelves > 0 {
			theme.Figures(strconv.Itoa(shelves), "secondary").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
		}
	})
	b.OnClick(func() {
		d.jump(id)
	})
	return b
}

// newSkeleton is the page while it loads: the front page, the contents, the
// heading of the first band and the shelves, as flat bars at their real
// sizes.
func (d *discover) newSkeleton() {
	st := &d.newPg
	tk := theme.Current()
	d.frontSkeleton(&st.frontSkel)
	ui.Column().Key("contents-skeleton").Style(s.Width(s.Fill), s.Margin(0, 0, 48, 0)).Role(ui.RoleNone).Children(func() {
		ui.Row().Style(s.Height(22), s.Margin(0, 0, 12, 0), s.Align(s.Center)).Children(func() { kit.Bar(112, 16) })
		ui.Row().Style(s.Width(s.Fill), s.Gap(24), s.Align(s.Start)).Children(func() {
			for i := range 3 {
				ui.Column().Key(i).Style(s.Width(contentsColumn), s.NoShrink(true), s.Gap(6)).Children(func() {
					ui.Box().Style(s.Width(136), s.Height(tk.Metric["control"]), s.Radius(tk.Radius["md"]), s.Background(theme.C("hover")))
					for range 2 {
						ui.Row().Style(s.Height(24), s.Padding(0, 12, 0, 12), s.Align(s.Center)).Children(func() { kit.Bar(112, 12) })
					}
				})
			}
		})
	})
	ui.Column().Key("band-skeleton").Style(s.Width(s.Fill)).Role(ui.RoleNone).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C("line")))
		ui.Show(func() bool { return st.pg.Width() < marginAt }, func() {
			ui.Row().Style(s.Height(30), s.Margin(24, 0, 20, 0), s.Align(s.Center)).Children(func() { kit.Bar(176, 20) })
			d.shelvesSkeleton(&st.shelvesSkel, false)
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0), s.Gap(marginGap), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Width(marginWidth), s.NoShrink(true)).Children(func() {
					ui.Row().Style(s.Height(30), s.Align(s.Center)).Children(func() { kit.Bar(176, 20) })
				})
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Margin(6, 0, 0, 0)).Children(func() {
					d.shelvesSkeleton(&st.shelvesSkel, false)
				})
			})
		})
	})
}

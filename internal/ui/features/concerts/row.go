package concerts

import (
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// rowHeight is a concert row's least height.
const rowHeight = 72

// The widths of a row's fixed parts: the clock at the agenda's start of a
// row, the portrait, and the date column of a shelf's row.
const (
	timeWidth = 72
	portrait  = 56
	dateWidth = 44
)

// text is a line of text (a string, or a function, signal or memo of one) in
// a type style and ink colour.
func text[V ui.StringValue](v V, style, ink string) ui.Element {
	return theme.Text(v, style).Style(mygostyle.TextColor(theme.C(ink)))
}

// figures is text in tabular figures.
func figures(s, style, ink string) ui.Element {
	return theme.Figures(s, style).Style(mygostyle.TextColor(theme.C(ink)))
}

// rule is the 1px line of a stub, the day's date on one side and its shows
// on the other: h high, or as high as its row when h is 0.
func rule(h float32) ui.Element {
	e := ui.Box().Style(mygostyle.Width(1), mygostyle.NoShrink(true), mygostyle.Background(theme.C("line"))).Role(ui.RoleNone)
	if h > 0 {
		e.Style(mygostyle.Height(h))
	}
	return e
}

// dateBlock is the day on a shelf's row, which has no day heading above it:
// the weekday over the day number and the month.
func dateBlock(con services.Concert) ui.Element {
	return ui.Column().Style(mygostyle.Width(dateWidth), mygostyle.NoShrink(true)).Children(func() {
		f := factsOf(con)
		figures(f.weekday, "meta", "ink-muted").Style(mygostyle.SingleLine(true))
		figures(f.date, "title", "ink").Style(mygostyle.SingleLine(true))
		figures(f.monthName, "meta", "ink-muted").Style(mygostyle.SingleLine(true))
	})
}

// rowOpts shape a concert row.
type rowOpts struct {
	// date puts the day's date column and its rule first, for lists that
	// don't sit under a day's stub; such a row (a shelf's) is the compact
	// one, its start, distance and mark under the venue.
	date bool
	// artist is a row on an artist's own page: the portrait and the name
	// are left out, since the page is about them; the venue leads, and the
	// line-up only when others play too.
	artist bool
	// facts are the row's words, made once for the listing; nil makes them
	// here.
	facts *showFacts
	// rov and row make the row's controls stops of the agenda's roving
	// focus; nil rov leaves them as Tab stops.
	rov *roving
	row int
}

// wide is the agenda's row: the start leads, and the distance sits by the
// venue. The others are a shelf's.
func (o rowOpts) wide() bool { return !o.date && !o.artist }

// open opens a ticket seller's page in the browser; Go let through only
// https links.
func open(env *module.Env, url string) {
	if env.OpenURL == nil {
		return
	}
	if err := env.OpenURL(url); err != nil && env.Log != nil {
		env.Log.Warn("concerts: open tickets", "err", err)
	}
}

// ticketButton is the tickets control, its arrow after the label (the kit's
// Button puts icons first): outlined on the agenda, where it is every row's
// one action, a ghost button on a shelf.
func ticketButton(label, a11y, icon string, outlined bool) ui.Element {
	e := ui.ButtonBase().Style(mygostyle.Height(32), mygostyle.Gap(6), mygostyle.Padding(0, 12, 0, 12), mygostyle.Radius(theme.Current().Radius["md"]),
		mygostyle.TextColor(theme.C("ink")), mygostyle.Background(mygostyle.Transparent),
		mygostyle.Hover(mygostyle.Background(theme.C("accent-soft")))).Label(a11y)
	if outlined {
		e.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(theme.C("control-line")))
	}
	theme.Fade(e, "feedback")
	e.Children(func() {
		text(label, "label", "ink").Style(mygostyle.SingleLine(true))
		theme.Glyph(icon, 14, theme.GlyphOpts{Color: theme.C("ink"), Inherit: true})
	})
	return e
}

// tickets is the tickets control: one seller is a button, several a menu
// of them, none nothing.
func tickets(env *module.Env, con services.Concert, o rowOpts) {
	sellers := con.Tickets
	if len(sellers) == 0 {
		return
	}
	label := i18n.T("Get tickets")
	if len(sellers) == 1 {
		a11y := i18n.T("Get tickets for {lineup} from {seller}, opens in your browser", "lineup", con.Lineup, "seller", sellers[0].Vendor)
		btn := ticketButton(label, a11y, "arrow-up-right", o.wide()).Key("tickets")
		if o.rov != nil {
			o.rov.stop(btn, o.row)
		}
		btn.OnClick(func() {
			open(env, sellers[0].URL)
		})
		return
	}
	a11y := i18n.T("Get tickets for {lineup}", "lineup", con.Lineup)
	btn := ticketButton(label, a11y, "chevron-down", o.wide()).Key("tickets")
	if o.rov != nil {
		o.rov.stop(btn, o.row)
	}
	menu := &kit.Menu{}
	btn.Role(ui.RoleMenuButton).HasPopup(ui.PopupMenu)
	btn.OnClick(func() {
		if menu.IsOpen() {
			menu.Close()
		} else {
			menu.OpenFrom(btn.FocusVisible())
		}
	})
	items := make([]kit.MenuItem, len(sellers))
	for i, s := range sellers {
		items[i] = kit.MenuItem{
			Key: s.URL, Label: s.Vendor, Icon: "arrow-up-right", Description: i18n.T("Opens in your browser"),
			Run: func() { open(env, s.URL) },
		}
	}
	menu.Show(kit.MenuOpts{ID: "tickets:" + con.ID, Label: a11y}, btn, func() []kit.MenuItem { return items })
	btn.Expanded(menu.IsOpen) // after Show, which makes what IsOpen follows
}

// lineupLink is the line-up as a link to the headliner's page when the page
// exists, else plain text, in the type style named.
func lineupLink(env *module.Env, con services.Concert, lead *services.ConcertArtist, title, style string, o rowOpts) {
	if lead != nil && lead.ID != "" && env.Routed("/artist/"+lead.ID) {
		t := theme.Current().Type[style]
		link := ui.Link(title, "/artist/"+lead.ID).Key("name").Style(mygostyle.FontSize(t.Size), mygostyle.FixedLineHeight(t.LineHeight), mygostyle.FontWeight(mygostyle.Weight(
			int(t.Weight))), mygostyle.TextColor(theme.C("ink")), mygostyle.SingleLine(true), mygostyle.MinWidth(0))
		if o.rov != nil {
			o.rov.stop(link, o.row)
		}
		return
	}
	text(title, style, "ink").Style(mygostyle.SingleLine(true), mygostyle.MinWidth(0))
}

// concertRow is one show. On the agenda it reads left to right as a
// timetable: the start at the venue's clock, the headliner's portrait, the
// line-up (a link to the artist) over the venue and how far it is, and
// tickets at the row's end. A shelf's row (o.date) puts its date and rule
// first and its start and distance under the venue; an artist's own (o.artist)
// leads with the venue.
func concertRow(env *module.Env, con services.Concert, o rowOpts) {
	var lead *services.ConcertArtist
	if len(con.Artists) > 0 {
		lead = &con.Artists[0]
	}
	f := o.facts
	if f == nil {
		v := factsOf(con)
		f = &v
	}
	wide := o.wide()
	title, place, others := con.Lineup, f.place, ""
	if o.artist {
		title, place = con.Lineup, ""
		if con.Venue != nil {
			title, place = con.Venue.Name, con.Venue.City
		}
		if lead != nil && con.Lineup != lead.Name {
			others = con.Lineup
		}
	}

	row := ui.Row().Key(con.ID).Style(mygostyle.MinHeight(rowHeight), mygostyle.Gap(16), mygostyle.Padding(8, 8), mygostyle.Align(mygostyle.Center), mygostyle.Radius(theme.Current().Radius["md"]),
		mygostyle.Hover(mygostyle.Background(theme.C("hover")))).Role(ui.RoleListItem)
	row.Children(func() {
		switch {
		case wide:
			text(f.clock, "label", "ink").Style(mygostyle.Width(timeWidth), mygostyle.NoShrink(true))
		case o.date:
			dateBlock(con)
			rule(48)
		}
		if !o.artist {
			art := ""
			if lead != nil {
				art = lead.Art.Medium
			}
			kit.Artwork(env.Art, art, portrait, kit.ArtOpts{Round: true, Edge: true}).Key("art")
		}
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0)).Children(func() {
			if o.artist {
				text(title, "label", "ink").Style(mygostyle.SingleLine(true), mygostyle.MinWidth(0))
			} else if wide {
				lineupLink(env, con, lead, title, "heading", o)
			} else {
				lineupLink(env, con, lead, title, "label", o)
			}
			switch {
			case wide:
				ui.Row().Style(mygostyle.MinWidth(0), mygostyle.Gap(8)).Children(func() {
					if place != "" {
						text(place, "secondary", "ink-muted").Style(mygostyle.SingleLine(true), mygostyle.MinWidth(0))
					}
					if f.away != "" {
						text(f.away, "meta", "ink-faint").Style(mygostyle.SingleLine(true), mygostyle.NoShrink(true), mygostyle.Margin(1, 0, 0, 0))
					}
				})
				if con.YourArtist {
					text(i18n.T("Your artist"), "meta", "ink-muted").Style(mygostyle.SingleLine(true))
				}
			default:
				if place != "" {
					text(place, "secondary", "ink-muted").Style(mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				}
				if others != "" {
					text(others, "secondary", "ink-muted").Style(mygostyle.SingleLine(true), mygostyle.MinWidth(0))
				}
				meta := f.clock
				if f.away != "" {
					meta += " · " + f.away
				}
				ui.Row().Style(mygostyle.MinWidth(0), mygostyle.Gap(4)).Children(func() {
					text(meta, "meta", "ink-faint").Style(mygostyle.SingleLine(true))
					if con.YourArtist {
						if meta != "" {
							text("·", "meta", "ink-faint").Style(mygostyle.SingleLine(true))
						}
						text(i18n.T("Your artist"), "meta", "ink-muted").Style(mygostyle.SingleLine(true))
					}
				})
			}
		})
		tickets(env, con, o)
	})
}

// skeleton is the agenda's frame while it loads: a month heading, then days
// with their date column, rule and rows at their real height, the first
// holding two shows. A shelf has no days: see shelfSkeleton.
func skeleton() ui.Element {
	e := ui.Column().Key("skeleton").Role(ui.RoleStatus).Label(i18n.T("Loading"))
	e.Children(func() {
		kit.Skeleton(168, 24).Style(mygostyle.Margin(0, 0, 12, 0))
		for i, shows := range []int{2, 1, 2} {
			ui.Row().Key(i).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Stretch), mygostyle.Padding(4, 0)).Children(func() {
				ui.Column().Key("date").Style(mygostyle.Width(stubWidth), mygostyle.NoShrink(true), mygostyle.Padding(10, 0, 0, 0), mygostyle.Gap(4)).Children(func() {
					kit.Skeleton(28, 12)
					kit.Skeleton(40, 36)
				})
				rule(0)
				ui.Column().Key("rows").Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Margin(0, 0, 0, 8)).Children(func() {
					for j := range shows {
						ui.Row().Key(j).Style(mygostyle.MinHeight(rowHeight), mygostyle.Gap(16), mygostyle.Padding(8, 8), mygostyle.Align(mygostyle.Center)).Children(func() {
							kit.Skeleton(56, 14).Style(mygostyle.Margin(0, 24, 0, 0))
							kit.Skeleton(portrait, portrait).Style(mygostyle.Radius(portrait / 2))
							ui.Column().Style(mygostyle.Grow(1), mygostyle.Gap(8)).Children(func() {
								kit.Skeleton(200, 16)
								kit.Skeleton(140, 12)
							})
							kit.Skeleton(112, 32)
						})
					}
				})
			})
		}
	})
	return e
}

// shelfSkeleton is a shelf's rows while they load.
func shelfSkeleton(rows int) ui.Element {
	e := ui.Column().Key("skeleton").Role(ui.RoleStatus).Label(i18n.T("Loading"))
	e.Children(func() {
		for i := range rows {
			ui.Row().Key(i).Style(mygostyle.MinHeight(rowHeight), mygostyle.Gap(16), mygostyle.Padding(8, 8), mygostyle.Align(mygostyle.Center)).Children(func() {
				kit.Skeleton(dateWidth, 40)
				rule(48)
				kit.Skeleton(portrait, portrait).Style(mygostyle.Radius(portrait / 2))
				ui.Column().Style(mygostyle.Grow(1), mygostyle.Gap(8)).Children(func() {
					kit.Skeleton(200, 14)
					kit.Skeleton(140, 12)
				})
				kit.Skeleton(80, 32)
			})
		}
	})
	return e
}

package kit

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ShelfGapTop is the space above a ruled section: the page's rhythm.
const ShelfGapTop = 48

// RuledOpts are the options of RuledHead and RuledShelf.
type RuledOpts struct {
	// Title heads the section and names it for assistive technology.
	Title string
	// First leaves out the room above.
	First bool
	// More is "See all": the section's own page. Nil: no link.
	More func()
	// Actions builds extra controls at the right end of the rule (the
	// "Show all" toggle).
	Actions func()
}

// Hairline is the colour of every rule on a page of ruled sections: ink at
// low alpha, so it reads on the ground and on a cover's wash alike.
func Hairline() ui.Color { return theme.C("ink").Alpha(0.14) }

// Rule is a 1 DIP line that takes the room between a heading and its
// controls.
func Rule(c *ui.Context) ui.Element {
	return ui.Box(c.Key("rule")).Grow(1).Basis(0).Height(1).Background(Hairline())
}

// RuledHead is a section's head: the heading at 16/600, a hairline that runs
// to the right edge, and the section's controls on its end ("See all", "Show
// all"). The line is what gives the page its rhythm (docs/design.md, "Home").
func RuledHead(c *ui.Context, o RuledOpts) {
	h := theme.Current().Type["heading"]
	ui.Row(c.Key("head")).MinHeight(28).Margin(0, 0, 12, 0).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, o.Title).FontSize(h.Size).FixedLineHeight(h.LineHeight).FontWeight(int(h.Weight)).
			TextColor(theme.C("ink")).SingleLine().Shrink(1).MinWidth(0).Role(ui.RoleHeading).Level(2)
		Rule(c)
		if o.Actions == nil && o.More == nil {
			return
		}
		ui.Row(c.Key("controls")).Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
			if o.Actions != nil {
				o.Actions()
			}
			if o.More != nil {
				ShelfSeeAll(c, "see-all", o.More)
			}
		})
	})
}

// RuledShelf is a titled section of a page: a ruled head over its content,
// ShelfGapTop below the one before.
func RuledShelf(c *ui.Context, o RuledOpts, content func()) {
	sec := ui.Column(c.Key("shelf." + o.Title)).Role(ui.RoleGroup).Label(o.Title)
	if !o.First {
		sec.Margin(ShelfGapTop, 0, 0, 0)
	}
	sec.Children(func() {
		RuledHead(c, o)
		content()
	})
}

// ShowAll is the ruled head's "Show all {count}" / "Show fewer" toggle: it
// flips *open when it is pressed.
func ShowAll(c *ui.Context, count int, open *bool) {
	label := i18n.T("Show all {count}", "count", count)
	if *open {
		label = i18n.T("Show fewer")
	}
	if ShelfDisclosure(c, label, *open).Clicked() {
		*open = !*open
	}
}

// LedgerNotice holds the place of a section with a ledger band: a rule above
// and below, the title (with an optional icon) and what it says on the left,
// the one action at the right end. It is the section's size, not a card:
// Home's signed-out and offline leads, Replay's signed-out page.
func LedgerNotice(c *ui.Context, icon, title string, body, action func()) {
	line := Hairline()
	ui.Column(c.Key("notice")).FillWidth().Role(ui.RoleGroup).Label(title).Children(func() {
		ui.Box(c.Key("top")).FillWidth().Height(1).Background(line)
		ui.Row(c.Key("band")).FillWidth().Padding(32, 0).Gap(24).AlignItems(ui.Center).Children(func() {
			ui.Column(c.Key("words")).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Row(c.Key("title")).Gap(8).AlignItems(ui.Center).Children(func() {
					if icon != "" {
						theme.Glyph(c, icon, 20, theme.GlyphOpts{Color: theme.C("ink-muted")})
					}
					theme.Text(c, title, "page").TextColor(theme.C("ink")).Role(ui.RoleHeading).Level(2)
				})
				body()
			})
			if action != nil {
				ui.Row(c.Key("action")).Shrink(0).Children(action)
			}
		})
		ui.Box(c.Key("bottom")).FillWidth().Height(1).Background(line)
	})
}

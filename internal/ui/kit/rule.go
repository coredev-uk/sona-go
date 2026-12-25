package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ShelfGapTop is the space above a ruled section: the page's rhythm.
const ShelfGapTop = 48

// RuledOpts are the options of RuledHead and RuledShelf.
type RuledOpts struct {
	// Title heads the section and names it for assistive technology (a
	// string, or a function, signal or memo giving one).
	Title any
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
func Hairline() s.Color { return theme.C("ink").Alpha(0.14) }

// Rule is a 1 DIP line that takes the room between a heading and its
// controls.
func Rule() ui.Element {
	return ui.Box().Key("rule").Style(s.Grow(1), s.Basis(0), s.Height(1), s.Background(Hairline()))
}

// RuledHead is a section's head: the heading at 16/600, a hairline that runs
// to the right edge, and the section's controls on its end ("See all", "Show
// all"). The line is what gives the page its rhythm (docs/design.md, "Home").
func RuledHead(o RuledOpts) {
	h := theme.Current().Type["heading"]
	ui.Row().Key("head").Style(s.MinHeight(28), s.Margin(0, 0, 12, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
		plainText(o.Title).Style(s.FontSize(h.Size), s.FixedLineHeight(h.LineHeight), s.FontWeight(s.Weight(int(h.Weight))), s.TextColor(theme.C("ink")), s.SingleLine(true), s.Shrink(1), s.MinWidth(0)).Role(ui.RoleHeading).Level(2)
		Rule()
		if o.Actions == nil && o.More == nil {
			return
		}
		ui.Row().Key("controls").Style(s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
			if o.Actions != nil {
				o.Actions()
			}
			if o.More != nil {
				ShelfSeeAll("see-all", o.More)
			}
		})
	})
}

// RuledShelf is a titled section of a page: a ruled head over its content,
// ShelfGapTop below the one before.
func RuledShelf(o RuledOpts, content func()) {
	title, _ := split[string](o.Title)
	sec := ui.Column().Key("shelf." + title).Role(ui.RoleGroup)
	setLabel(sec, o.Title)
	if !o.First {
		sec.Style(s.Margin(ShelfGapTop, 0, 0, 0))
	}
	sec.Children(func() {
		RuledHead(o)
		content()
	})
}

// ShowAll is the ruled head's "Show all {count}" / "Show fewer" toggle: it
// flips open when it is pressed. count is an int, or a function, signal or
// memo giving one.
func ShowAll(count any, open *ui.Signal[bool]) {
	n := getter[int](count)
	ShelfDisclosure(func() string {
		if open.Get() {
			return i18n.T("Show fewer")
		}
		return i18n.T("Show all {count}", "count", n())
	}, open.Get).OnClick(func() {
		open.Set(!open.Peek())
	})
}

// LedgerNotice holds the place of a section with a ledger band: a rule above
// and below, the title (with an optional icon) and what it says on the left,
// the one action at the right end. It is the section's size, not a card:
// Home's signed-out and offline leads, Replay's signed-out page.
func LedgerNotice(icon string, title any, body, action func()) {
	line := Hairline()
	col := ui.Column().Key("notice").Style(s.Width(s.Fill)).Role(ui.RoleGroup)
	setLabel(col, title)
	col.Children(func() {
		ui.Box().Key("top").Style(s.Width(s.Fill), s.Height(1), s.Background(line))
		ui.Row().Key("band").Style(s.Width(s.Fill), s.Padding(32, 0), s.Gap(24), s.Align(s.Center)).Children(func() {
			ui.Column().Key("words").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Row().Key("title").Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					if icon != "" {
						theme.Glyph(icon, 20, theme.GlyphOpts{Color: theme.C("ink-muted")})
					}
					textOf(title, "page").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
				})
				body()
			})
			if action != nil {
				ui.Row().Key("action").Style(s.NoShrink(true)).Children(action)
			}
		})
		ui.Box().Key("bottom").Style(s.Width(s.Fill), s.Height(1), s.Background(line))
	})
}

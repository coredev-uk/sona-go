package library

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// headOpts are what a library page's header says.
type headOpts struct {
	// title is the page's h1.
	title string
	// count is the size of what the page lists, a whole phrase ("24
	// albums"); empty until it is known. Followed.
	count func() string
	// note is one meta line under both, for what the count cannot say
	// (where History's plays come from). Followed; empty shows none.
	note func() string
	// noteAction builds a control at the end of the note's line (History's
	// retry when Apple could not be reached); it makes what comes and goes
	// itself. nil has none.
	noteAction func()
	// actions builds the page's controls into the row at the right edge.
	actions func()
}

// pageHead is the header every library page shares: the title at 24/650 and
// the size of the list on its baseline, the page's controls at the right
// edge on the same line, then one 1px rule that starts the list. The count
// takes no height of its own, so the controls and the rule do not move when
// it arrives.
func (l *library) pageHead(o headOpts) {
	ui.Column().Key("head").Style(s.Width(s.Fill), s.NoShrink(true), s.Margin(0, 0, 24, 0)).Children(func() {
		ui.Row().Key("line").Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
			ui.Column().Key("who").Style(s.MinWidth(0), s.Shrink(1)).Children(func() {
				ui.Row().Key("title").Style(s.Align(s.Baseline), s.Gap(12), s.MinWidth(0)).Children(func() {
					theme.Text(o.title, "page").Style(s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleHeading).Level(1)
					if o.count != nil {
						ui.Show(func() bool { return o.count() != "" }, func() {
							theme.FiguresOf(o.count, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
						})
					}
				})
				switch {
				case o.note != nil && o.noteAction != nil:
					ui.Row().Key("note").Style(s.Align(s.Center), s.Gap(8), s.Wrap(true), s.Margin(4, 0, 0, 0)).Children(func() {
						ui.Show(func() bool { return o.note() != "" }, func() {
							theme.Text(o.note, "meta").Style(s.TextColor(theme.C("ink-faint")))
						})
						o.noteAction()
					})
				case o.note != nil:
					ui.Show(func() bool { return o.note() != "" }, func() {
						theme.Text(o.note, "meta").Style(s.TextColor(theme.C("ink-faint")), s.Margin(4, 0, 0, 0))
					})
				}
			})
			if o.actions != nil {
				ui.Row().Key("actions").Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(o.actions)
			}
		})
		ui.Box().Key("rule").Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C("line")), s.Margin(16, 0, 0, 0))
	})
}

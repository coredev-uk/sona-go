package main

import (
	"cmp"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

func init() {
	register(section{name: "Type scale", build: typeScale})
}

// typeScale is every row of the type scale, largest first, set in its own
// style.
func typeScale(_ *gallery) {
	tk := theme.Current()
	note("The interface font is Schibsted Grotesk. Rows are the type tokens; the CSS aliases (page, ui, sub, caption) show with the row they name.")
	names := make([]string, 0, len(tk.Type))
	for n := range tk.Type {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		if d := cmp.Compare(tk.Type[b].Size, tk.Type[a].Size); d != 0 {
			return d
		}
		return cmp.Compare(a, b)
	})
	ui.Column().Style(s.Gap(4), s.Margin(16, 0, 0)).Children(func() {
		for _, n := range names {
			t := tk.Type[n]
			ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Padding(10, 0)).Children(func() {
				ui.Column().Style(s.Width(200), s.Gap(2)).Children(func() {
					text(n, "label").Style(s.TextColor(theme.C("ink")))
					text(fmt.Sprintf("%g / %g · weight %g · tracking %g", t.Size, t.LineHeight, t.Weight, t.Tracking), "meta").Style(s.TextColor(theme.C("ink-faint")))
				})
				text("Sphinx of black quartz, judge my vow 0123456789", n).Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			})
			ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(theme.C("line")))
		}
	})
}

package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

func init() {
	register(section{name: "Colours", build: colours})
}

// hex is a colour as #rrggbb, with its alpha when it has one.
func hex(c s.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x/%d%%", c.R, c.G, c.B, int(float64(c.A)/255*100+0.5))
}

// colours is every colour token of the current mode as a swatch, over the
// ground and over the surface (translucent tokens depend on what is below).
func colours(g *gallery) {
	tk := theme.Current()
	mode := "light"
	if g.dark.Peek() {
		mode = "dark"
	}
	note(fmt.Sprintf("%d colour tokens, %s mode. Edit internal/ui/theme/tokens.json and they change here on the next frame.", len(tk.Color), mode))
	names := make([]string, 0, len(tk.Color))
	for n := range tk.Color {
		names = append(names, n)
	}
	slices.SortFunc(names, strings.Compare)
	ui.Row().Style(s.Gap(12), s.Wrap(true), s.Margin(16, 0, 0)).Children(func() {
		for _, n := range names {
			swatch(n, tk.Color[n])
		}
	})
}

// swatch shows a colour as a chip on the ground and one on the surface.
func swatch(name string, col s.Color) {
	ui.Column().Style(s.Width(168), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Height(56), s.Radius(theme.Current().Radius["md"]), s.BorderWidth(1), s.BorderColor(theme.C("line")), s.Overflow(s.ClipY)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.Background(theme.C("ground"))).Children(func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(col)) })
			ui.Box().Style(s.Grow(1), s.Height(s.Fill), s.Background(theme.C("surface"))).Children(func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(col)) })
		})
		text(name, "label").Style(s.TextColor(theme.C("ink")), s.SingleLine(true))
		text(hex(col), "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true)).Selectable()
	})
}

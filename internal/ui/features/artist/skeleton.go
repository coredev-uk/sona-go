package artist

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// skeleton is ArtistSkeleton: the page's frame while it loads, at the final
// sizes: the press sheet (name, catalogue line, two lines of biography, the
// actions, the latest release, the portrait at the trailing edge), then top
// songs and the essential albums panel as loading rows of the real lists.
// Nothing moves when the data lands.
func (a *artist) skeleton(geo geometry) {
	tk := theme.Current()
	hover := theme.C("hover")
	lay := geo.layout
	r := tk.Radius["sm"]
	pct := func(p, h float32) ui.Element {
		return ui.Box().Style(s.Width(s.Percent(p)), s.Height(h), s.Radius(r), s.Background(hover))
	}
	ui.Column().Key("loading").Style(s.Width(s.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		ui.Column().Key("head").Style(s.AlignSelf(s.Stretch), bleed(windowGutter(), 32, 28), s.NoShrink(true)).Children(func() {
			ui.Row().Key("row").Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(32)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
					ui.Row().Style(s.Height(36), s.Align(s.Center)).Children(func() { pct(40, 28) })
					ui.Row().Style(s.Height(16), s.Margin(4, 0, 0, 0), s.Align(s.Center)).Children(func() { pct(25, 12) })
					ui.Column().Style(s.MaxWidth(512), s.Margin(16, 0, 0, 0)).Children(func() {
						ui.Row().Style(s.Height(18), s.Align(s.Center)).Children(func() { pct(100, 12) })
						ui.Row().Style(s.Height(18), s.Align(s.Center)).Children(func() { pct(80, 12) })
						ui.Row().Style(s.Height(18), s.Margin(2, 0, 0, 0), s.Align(s.Center)).Children(func() { kit.Bar(64, 12) })
					})
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Margin(20, 0, 0, 0)).Children(func() {
						ui.Box().Style(s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(tk.Radius["full"]), s.Background(hover))
						kit.Bar(96, 32)
						for range 3 {
							kit.Bar(32, 32)
						}
					})
				})
				if lay.slipBeside {
					ui.Column().Key("slip").Style(s.Width(lay.slip), s.NoShrink(true), s.Gap(10)).Children(func() {
						ui.Box().Style(s.Width(lay.slip), s.Height(lay.slip), s.NoShrink(true), s.Radius(r), s.Background(hover))
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Row().Style(s.Height(22), s.Align(s.Center)).Children(func() { pct(90, 14) })
							ui.Row().Style(s.Height(16), s.Align(s.Center)).Children(func() { pct(70, 12) })
							ui.Row().Style(s.Height(16), s.Align(s.Center)).Children(func() { pct(40, 12) })
						})
					})
				}
				ui.Box().Style(s.Width(lay.portrait), s.Height(lay.portrait), s.NoShrink(true), s.Radius(tk.Radius["full"]), s.Background(hover))
			})
			if !lay.slipBeside {
				ui.Column().Key("slip-row").Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0)).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C("line")))
					ui.Row().Style(s.Width(s.Fill), s.Margin(16, 0, 0, 0), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Box().Style(s.Width(lay.slip), s.Height(lay.slip), s.NoShrink(true), s.Radius(r), s.Background(hover))
						ui.Column().Style(s.Width(200), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Height(16), s.Align(s.Center)).Children(func() { pct(70, 12) })
							ui.Row().Style(s.Height(22), s.Align(s.Center)).Children(func() { pct(100, 14) })
							ui.Row().Style(s.Height(16), s.Align(s.Center)).Children(func() { pct(40, 12) })
						})
					})
				})
			}
		})
		if !geo.laid {
			return
		}
		heading := func(w float32) {
			ui.Row().Style(s.Height(28), s.Margin(0, 0, 12, 0), s.Align(s.Center)).Children(func() { kit.Bar(w, 16) })
		}
		tracks := func() {
			heading(96)
			kit.TrackList(&a.page.top.TrackListState, func() int { return topRows }, func(int) *services.Song { return nil }, kit.TrackListOpts{
				Columns: kit.TrackColumns{RowNumbers: true, Artwork: true, Album: true}, Art: a.env.Art,
			})
		}
		essential := func() {
			ui.Column().Key("panel").Style(s.Padding(16, 16, 12, 16), s.Radius(tk.Radius["lg"]), s.Background(theme.C("surface"))).Children(func() {
				heading(128)
				a.releaseList(a.page.list("skeleton"), make([]*services.Album, essentialRows), releaseOpts{columns: map[bool]int{true: 1, false: 2}[lay.wide]})
			})
		}
		if lay.wide {
			ui.Row().Key("lead").Style(s.Width(s.Fill), s.Gap(40), s.Align(s.Start)).Children(func() {
				ui.Column().Key("top").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(16, 0, 0, 0)).Children(tracks)
				ui.Column().Key("ess").Style(s.Width(leadSide), s.NoShrink(true)).Children(essential)
			})
			return
		}
		ui.Column().Key("lead").Style(s.Width(s.Fill)).Children(func() {
			tracks()
			ui.Column().Key("ess").Style(s.Margin(40, 0, 0, 0)).Children(essential)
		})
	})
}

package replay

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// signedOut is the page with no account: the title and, where the period
// would start, a ledger band saying what Replay needs and the one action, as
// Home's recommendations do.
func (r *replay) signedOut() {
	r.titleLine(nil, nil, false)
	kit.LedgerNotice("", i18n.T("Replay needs Apple Music"), func() {
		theme.Text(i18n.T("Sign in to see what you played most this year, in any month and over all time."), "body").
			Style(s.TextColor(theme.C("ink-muted")), s.MaxWidth(60*9), s.Margin(4, 0, 0, 0))
	}, func() {
		kit.Button(i18n.T("Sign in"), kit.ButtonOpts{Size: kit.SizeSM}).Key("signin").OnClick(func() {
			if r.env.Surfaces != nil {
				r.env.Surfaces.OpenAccount()
			}
		})
	})
}

// offline is the page offline with no copy of Replay: nothing to retry, Sona
// reads it when it reconnects.
func (r *replay) offline() {
	kit.LedgerNotice("wifi-off", i18n.T("No Replay while offline"), func() {
		theme.Text(i18n.T("Sona reads it from Apple Music as soon as it reconnects."), "body").
			Style(s.TextColor(theme.C("ink-muted")), s.MaxWidth(60*9), s.Margin(4, 0, 0, 0))
	}, nil)
}

// statementSkeleton is the opening statement while a period loads: the
// cover (a period with a playlist), the minutes, what they were, the
// catalogue line, then the playlist's name, the play disc, Shuffle and the
// menu, all flat --hover bars at the real sizes, so nothing moves when the
// data lands.
func (r *replay) statementSkeleton(cover bool) {
	tk := theme.Current()
	hover, sm := theme.C("hover"), tk.Radius["sm"]
	row := ui.Row().Key("statement-loading").Style(s.Gap(bandGap), s.Align(s.End), s.Margin(20, 0, 0, 0)).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	width := r.band.width.Track(row)
	row.Children(func() {
		if cover {
			ui.DynamicOn(func() float32 { return bandCoverFor(width()) }, func(size float32) {
				kit.Bar(size, size)
			})
		}
		ui.Column().Key("words").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			ui.Box().Style(s.Width(300), s.Shrink(1), s.MinWidth(0), s.Height(30), s.Radius(sm), s.Background(hover), s.Margin(3, 0, 3, 0))
			ui.Box().Style(s.Width(180), s.Height(16), s.Radius(sm), s.Background(hover), s.Margin(3, 0, 3, 0))
			ui.Box().Style(s.Width(320), s.Shrink(1), s.MinWidth(0), s.Height(12), s.Radius(sm), s.Background(hover), s.Margin(10, 0, 2, 0))
			if cover {
				ui.Box().Style(s.Width(220), s.Height(14), s.Radius(sm), s.Background(hover), s.Margin(23, 0, 3, 0))
				ui.Row().Key("controls").Style(s.Gap(8), s.Align(s.Center), s.Margin(12, 0, 0, 0)).Children(func() {
					ui.Box().Style(s.Width(40), s.Height(40), s.Radius(tk.Radius["full"]), s.Background(hover))
					ui.Box().Style(s.Width(90), s.Height(32), s.Radius(tk.Radius["md"]), s.Background(hover))
					ui.Box().Style(s.Width(32), s.Height(32), s.Radius(tk.Radius["md"]), s.Background(hover))
				})
			}
		})
	})
}

// skeleton is the first chart's shape while a period loads: its ruled head,
// the round lead and the running order beside it (under it when narrow).
func (r *replay) skeleton() {
	root := ui.Column().Key("skeleton").Role(ui.RoleStatus).Label(i18n.T("Loading"))
	root.Children(func() {
		ui.Row().Key("head").Style(s.MinHeight(28), s.Margin(kit.ShelfGapTop, 0, 12, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
			kit.Bar(120, 16)
			kit.Rule()
		})
		ui.DynamicOn(func() bool {
			inner := r.inner()
			return inner <= 0 || inner >= leadBeside
		}, func(wide bool) {
			r.skeletonBody(wide)
		})
	})
}

// skeletonBody is the loading chart: the lead beside its running order, or
// over it where it is narrow.
func (r *replay) skeletonBody(wide bool) {
	tk := theme.Current()
	hover, sm := theme.C("hover"), tk.Radius["sm"]
	art := float32(leadArt)
	if !wide {
		art = leadArtNarrow
	}
	body := ui.Column().Key("body").Style(s.Margin(0, -rowPadX, 0, -rowPadX))
	if wide {
		body.Style(s.Direction(s.Horizontal), s.Gap(leadGap), s.Align(s.Start))
	}
	body.Children(func() {
		lead := ui.Column().Key("lead").Style(s.Padding(rowPadX), s.Gap(8), s.NoShrink(true))
		if !wide {
			lead.Style(s.Direction(s.Horizontal), s.Gap(20), s.Align(s.End))
		}
		lead.Children(func() {
			ui.Box().Key("art").Style(s.Width(art), s.Height(art), s.Radius(tk.Radius["full"]), s.Background(hover))
			ui.Column().Key("words").Children(func() {
				ui.Box().Style(s.Width(40), s.Height(12), s.Radius(sm), s.Background(hover), s.Margin(4, 0, 4, 0))
				ui.Box().Style(s.Width(140), s.Height(24), s.Radius(sm), s.Background(hover), s.Margin(7, 0, 3, 0))
				ui.Box().Style(s.Width(110), s.Height(16), s.Radius(sm), s.Background(hover), s.Margin(7, 0, 3, 0))
			})
		})
		ui.Column().Key("rows").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			for i := range chartPlaces - 1 {
				skeletonRow(i, services.ReplayArtists, true)
			}
		})
	})
}

// moreSkeleton stands in for the places of a chart of kind still loading,
// under the ones shown.
func moreSkeleton(kind string) {
	ui.Column().Key("more-loading").Style(s.Margin(0, -rowPadX, 0, -rowPadX)).Role(ui.RoleStatus).Label(i18n.T("Loading more")).Children(func() {
		for i := range 2 {
			skeletonRow(i, kind, kind == services.ReplayArtists)
		}
	})
}

// skeletonRow is a chart row of kind at its height: the rank, the art (round
// for an artist), the name (with a second line for a song or an album), the
// value, and the running order's hairline under it (rule).
func skeletonRow(i int, kind string, rule bool) {
	tk := theme.Current()
	hover := theme.C("hover")
	radius := tk.Radius["sm"]
	if kind == services.ReplayArtists {
		radius = tk.Radius["full"]
	}
	row := ui.Row().Key("row."+strconv.Itoa(i)).Style(s.Height(rowH), s.Padding(0, rowPadX, 0, rowPadX), s.Gap(rowGap), s.Align(s.Center))
	if rule {
		line := kit.Hairline()
		row.Draw(func(p *ui.Painter, rc ui.Rect) {
			p.Fill(ui.Rect{X: rc.X + rowPadX, Y: rc.Y + rc.H - 1, W: rc.W - 2*rowPadX, H: 1}, line, 0)
		})
	}
	row.Children(func() {
		ui.Row().Key("rank").Style(s.Width(rankW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
			kit.Bar(16, 12)
		})
		ui.Box().Key("move").Style(s.Width(moveW), s.Height(1), s.NoShrink(true))
		ui.Box().Key("art").Style(s.Width(rowArt), s.Height(rowArt), s.NoShrink(true), s.Radius(radius), s.Background(hover))
		ui.Column().Key("text").Style(s.Grow(1)).Children(func() {
			ui.Box().Style(s.Width(s.Percent(float32(40+(i%3)*10))), s.Height(14), s.Radius(tk.Radius["sm"]), s.Background(hover))
			if withLine(kind) {
				ui.Box().Style(s.Width(s.Percent(30)), s.Height(12), s.Radius(tk.Radius["sm"]), s.Background(hover), s.Margin(6, 0, 0, 0))
			}
		})
		ui.Row().Key("value").Style(s.Width(valueW), s.NoShrink(true), s.Justify(s.End)).Children(func() {
			kit.Bar(56, 12)
		})
	})
}

package replay

import (
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// signedOut is the page with no account: the title and, where the period
// would start, a ledger band saying what Replay needs and the one action, as
// Home's recommendations do.
func (r *replay) signedOut(c *ui.Context) {
	r.titleLine(c, nil, period{}, false)
	kit.LedgerNotice(c, "", i18n.T("Replay needs Apple Music"), func() {
		theme.Text(c, i18n.T("Sign in to see what you played most this year, in any month and over all time."), "body").
			TextColor(theme.C("ink-muted")).MaxWidth(60*9).Margin(4, 0, 0, 0)
	}, func() {
		if kit.Button(c.Key("signin"), i18n.T("Sign in"), kit.ButtonOpts{Size: kit.SizeSM}).Clicked() && r.env.Surfaces != nil {
			r.env.Surfaces.OpenAccount()
		}
	})
}

// offline is the page offline with no copy of Replay: nothing to retry, Sona
// reads it when it reconnects.
func (r *replay) offline(c *ui.Context) {
	kit.LedgerNotice(c, "wifi-off", i18n.T("No Replay while offline"), func() {
		theme.Text(c, i18n.T("Sona reads it from Apple Music as soon as it reconnects."), "body").
			TextColor(theme.C("ink-muted")).MaxWidth(60*9).Margin(4, 0, 0, 0)
	}, nil)
}

// statementSkeleton is the opening statement while a period loads: the
// cover (a period with a playlist), the minutes, what they were, the
// catalogue line, then the playlist's name, the play disc, Shuffle and the
// menu, all flat --hover bars at the real sizes, so nothing moves when the
// data lands.
func (r *replay) statementSkeleton(c *ui.Context, cover bool) {
	tk := theme.Current()
	hover, sm := theme.C("hover"), tk.Radius["sm"]
	row := ui.Row(c.Key("statement-loading")).Gap(bandGap).AlignItems(ui.End).Margin(20, 0, 0, 0).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	width := r.band.width.Track(c, row)
	size := float32(bandCover)
	if width > 0 && width < bandNarrowUnder {
		size = bandCoverNarrow
	}
	row.Children(func() {
		if cover {
			kit.Bar(c, size, size)
		}
		ui.Column(c.Key("words")).Grow(1).Basis(0).MinWidth(0).Children(func() {
			ui.Box(c).Width(300).Shrink(1).MinWidth(0).Height(30).Radius(sm).Background(hover).Margin(3, 0, 3, 0)
			ui.Box(c).Width(180).Height(16).Radius(sm).Background(hover).Margin(3, 0, 3, 0)
			ui.Box(c).Width(320).Shrink(1).MinWidth(0).Height(12).Radius(sm).Background(hover).Margin(10, 0, 2, 0)
			if cover {
				ui.Box(c).Width(220).Height(14).Radius(sm).Background(hover).Margin(23, 0, 3, 0)
				ui.Row(c.Key("controls")).Gap(8).AlignItems(ui.Center).Margin(12, 0, 0, 0).Children(func() {
					ui.Box(c).Size(40, 40).Radius(tk.Radius["full"]).Background(hover)
					ui.Box(c).Size(90, 32).Radius(tk.Radius["md"]).Background(hover)
					ui.Box(c).Size(32, 32).Radius(tk.Radius["md"]).Background(hover)
				})
			}
		})
	})
}

// skeleton is the first chart's shape while a period loads: its ruled head,
// the round lead and the running order beside it (under it when narrow).
func (r *replay) skeleton(c *ui.Context) {
	tk := theme.Current()
	hover, sm := theme.C("hover"), tk.Radius["sm"]
	inner := r.frame.Inner()
	wide := r.frame.Width <= 0 || inner >= leadBeside
	art := float32(leadArt)
	if !wide {
		art = leadArtNarrow
	}
	root := ui.Column(c.Key("skeleton")).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	root.Children(func() {
		ui.Row(c.Key("head")).MinHeight(28).Margin(kit.ShelfGapTop, 0, 12, 0).Gap(16).AlignItems(ui.Center).Children(func() {
			kit.Bar(c, 120, 16)
			kit.Rule(c)
		})
		body := ui.Column(c.Key("body")).Margin(0, -rowPadX, 0, -rowPadX)
		if wide {
			body.Row().Gap(leadGap).AlignItems(ui.Start)
		}
		body.Children(func() {
			lead := ui.Column(c.Key("lead")).Padding(rowPadX).Gap(8).Shrink(0)
			if !wide {
				lead.Row().Gap(20).AlignItems(ui.End)
			}
			lead.Children(func() {
				ui.Box(c.Key("art")).Size(art, art).Radius(tk.Radius["full"]).Background(hover)
				ui.Column(c.Key("words")).Children(func() {
					ui.Box(c).Width(40).Height(12).Radius(sm).Background(hover).Margin(4, 0, 4, 0)
					ui.Box(c).Width(140).Height(24).Radius(sm).Background(hover).Margin(7, 0, 3, 0)
					ui.Box(c).Width(110).Height(16).Radius(sm).Background(hover).Margin(7, 0, 3, 0)
				})
			})
			ui.Column(c.Key("rows")).Grow(1).Basis(0).MinWidth(0).Children(func() {
				for i := range chartPlaces - 1 {
					skeletonRow(c, i, services.ReplayArtists, true)
				}
			})
		})
	})
}

// moreSkeleton stands in for the places of a chart of kind still loading,
// under the ones shown.
func moreSkeleton(c *ui.Context, kind string) {
	ui.Column(c.Key("more-loading")).Margin(0, -rowPadX, 0, -rowPadX).Role(ui.RoleStatus).Label(i18n.T("Loading more")).Children(func() {
		for i := range 2 {
			skeletonRow(c, i, kind, kind == services.ReplayArtists)
		}
	})
}

// skeletonRow is a chart row of kind at its height: the rank, the art (round
// for an artist), the name (with a second line for a song or an album), the
// value, and the running order's hairline under it (rule).
func skeletonRow(c *ui.Context, i int, kind string, rule bool) {
	tk := theme.Current()
	hover := theme.C("hover")
	radius := tk.Radius["sm"]
	if kind == services.ReplayArtists {
		radius = tk.Radius["full"]
	}
	row := ui.Row(c.Key("row." + strconv.Itoa(i))).Height(rowH).PaddingX(rowPadX).Gap(rowGap).AlignItems(ui.Center)
	if rule {
		line := kit.Hairline()
		row.Draw(func(p *ui.Painter, rc ui.Rect) {
			p.Fill(ui.Rect{X: rc.X + rowPadX, Y: rc.Y + rc.H - 1, W: rc.W - 2*rowPadX, H: 1}, line, 0)
		})
	}
	row.Children(func() {
		ui.Row(c.Key("rank")).Width(rankW).Shrink(0).Justify(ui.End).Children(func() {
			kit.Bar(c, 16, 12)
		})
		ui.Box(c.Key("move")).Size(moveW, 1).Shrink(0)
		ui.Box(c.Key("art")).Size(rowArt, rowArt).Shrink(0).Radius(radius).Background(hover)
		ui.Column(c.Key("text")).Grow(1).Children(func() {
			ui.Box(c).WidthPercent(float32(40 + (i%3)*10)).Height(14).Radius(tk.Radius["sm"]).Background(hover)
			if withLine(kind) {
				ui.Box(c).WidthPercent(30).Height(12).Radius(tk.Radius["sm"]).Background(hover).Margin(6, 0, 0, 0)
			}
		})
		ui.Row(c.Key("value")).Width(valueW).Shrink(0).Justify(ui.End).Children(func() {
			kit.Bar(c, 56, 12)
		})
	})
}

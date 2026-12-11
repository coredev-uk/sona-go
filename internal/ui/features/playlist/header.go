package playlist

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The header's geometry, in DIPs: the cover is the card's front panel, 224
// square (144 when the window is under kit.PageNarrow, 288 from headLargeFrom),
// and the text beside it is as tall as the cover, the title and byline at its
// top and the actions on its bottom edge.
const (
	headCover       = 224
	headCoverNarrow = 144
	headCoverLarge  = 288
	// headLargeFrom is the window width from which the cover takes its
	// large class, so a wide window's header is not a small cover in a
	// wide wash.
	headLargeFrom = 1600
	headBandH     = 40
)

// headArt is the cover's size at a window width: one of three fixed classes,
// so Go serves the exact box.
func headArt(ww float32) float32 {
	switch {
	case ww < kit.PageNarrow:
		return headCoverNarrow
	case ww >= headLargeFrom:
		return headCoverLarge
	}
	return headCover
}

// ledgerCell is one fact of the ledger strip: the text and, for the dated cells ("Created …", "Added …") and
// "Updated …", the exact date and time behind it (the cell is then a tab stop with a
// tooltip).
type ledgerCell struct {
	text, detail string
	// lead marks the cell that names the kind of playlist: ink, not muted.
	lead bool
}

// ledger is the strip under the cover: the kind of playlist, how many songs,
// the running time, and when it was created or added and last changed. Cells with nothing to say are
// left out.
func (p *playlists) ledger(d services.PlaylistDetail, collab *services.PlaylistCollaboration, stamps ...ledgerCell) []ledgerCell {
	kind := i18n.T("Playlist")
	switch {
	case collab != nil:
		kind = i18n.T("Collaborative playlist")
	case d.Kind == "personal-mix":
		kind = i18n.T("Made for you")
	case d.IsChart:
		kind = i18n.T("Chart")
	}
	cells := []ledgerCell{{text: kind, lead: true}}
	if collab != nil && collab.Viewer == services.RoleCollaborator {
		cells = append(cells, ledgerCell{text: i18n.T("You're a collaborator")})
	}
	if n := len(d.Tracks); n > 0 {
		cells = append(cells, ledgerCell{text: i18n.T("{0, plural, one {# song} other {# songs}}", "0", n)})
	}
	if d.DurationMs > 0 {
		cells = append(cells, ledgerCell{text: i18n.FormatRunningTime(time.Duration(d.DurationMs) * time.Millisecond)})
	}
	return append(cells, stamps...)
}

// ledgerStrip makes the cells in one row, a hairline between each; the cells
// follow.
func ledgerStrip(cells func() []ledgerCell) {
	tk := theme.Current()
	sub := tk.Type["sub"]
	ui.Row().Key("ledger").Style(style.Grow(1), style.MinWidth(0), style.Wrap(true), style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			for i, cell := range cells() {
				if i > 0 {
					ui.Box().Key("rule-"+strconv.Itoa(i)).Style(style.Width(1), style.Height(14), style.NoShrink(true), style.Background(theme.C("control-line"))).Role(ui.RoleNone)
				}
				col := theme.C("ink-muted")
				if cell.lead {
					col = theme.C("ink")
				}
				e := theme.Tabular(cell.text, sub.Size).Key("cell-"+strconv.Itoa(i)).Style(style.FontSize(sub.Size), style.FixedLineHeight(sub.LineHeight),
					style.TextColor(col), style.SingleLine(true), style.Shrink(0))
				if cell.lead {
					e.Style(style.FontWeight(600))
				}
				if cell.detail != "" {
					e.Style(style.PaddingX(2), style.Radius(tk.Radius["sm"])).TabStop(true)
					kit.Tooltip(e, cell.detail)
				}
			}
		})
	})
}

// header is the page's head: on a wash of the cover's colour, the cover
// beside the title, byline and description with the actions along the
// cover's bottom edge, and under both the ledger strip, with the song
// finder at its right end while the page has one. It bleeds to the content
// edges by the page's gutter.
func (p *playlists) header(pg *page, menus *kit.ActionMenus) {
	tk := theme.Current()
	win := ui.Current().Size()
	gutter := func() float32 {
		if win.Get().Width < kit.PageNarrow {
			return tk.Metric["gutter-narrow"]
		}
		return tk.Metric["gutter"]
	}
	art := func() float32 { return headArt(win.Get().Width) }
	d := pg.d
	colour := func() string {
		if hd := d.Get().Header; len(hd.Colors) > 0 {
			return hd.Colors[0]
		}
		return ""
	}
	hasDescription := ui.NewMemo(func() bool { return d.Get().Playlist.Description != "" })
	body := func() {
		head := ui.Row().Key("row").Style(style.Width(style.Fill), style.Gap(32), style.Align(style.Stretch))
		head.Children(func() {
			type coverKey struct {
				art, motion string
				size        float32
			}
			ui.DynamicOn(func() coverKey {
				return coverKey{d.Get().Playlist.Art.Large, d.Get().Header.Motion, art()}
			}, func(k coverKey) {
				if k.motion != "" {
					kit.MotionCover(p.env.Motion, p.env.Art, k.art, k.motion, k.size, kit.MotionOpts{VideoSize: headCoverLarge})
				} else {
					kit.Artwork(p.env.Art, k.art, k.size, kit.ArtOpts{Edge: true})
				}
			})
			ui.Column().Key("text").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.SpaceBetween), style.Gap(16)).Children(func() {
				ui.Column().Key("titles").Style(style.MinWidth(0)).Children(func() {
					ui.Text(func() string { return d.Get().Playlist.Name }).Style(theme.Type("display"), style.TextColor(theme.C("ink")), style.MaxLines(2)).Role(ui.RoleHeading).Level(1)
					p.bylineRow(pg)
					ui.Show(hasDescription, func() {
						ui.Text(func() string { return d.Get().Playlist.Description }).Style(theme.Type("secondary"), style.TextColor(theme.C("ink-muted")), style.MaxLines(2), style.MaxWidth(560), style.Margin(10, 0, 0, 0))
					})
				})
				ui.Row().Key("actions").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() { p.headerActions(pg, head, menus) })
			})
		})
		ui.Row().Key("band").Style(style.Width(style.Fill), style.MinHeight(headBandH), style.Margin(24, 0, 0, 0), style.Gap(16), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ledgerStrip(pg.ledgerCells.Get)
			ui.Show(pg.finding, func() { p.songFinder(pg) })
		})
	}
	wash := kit.Backdrop(p.env.Art, kit.BackdropOpts{Src: func() string { return d.Get().Header.Backdrop }, Color: colour, Tone: kit.ToneGround}, func() {
		ui.Column().Style(style.Width(style.Fill), style.Dynamic(func() style.Attr {
			g := gutter()
			return style.Padding(32, g, 4, g)
		})).Children(body)
	})
	wash.Key("wash").Style(style.AlignSelf(style.Stretch), style.NoShrink(true), style.Dynamic(func() style.Attr {
		g := gutter()
		return style.Margin(-28, -g, 4, -g)
	}))
}

// pageSkeleton is the loading page at the real layout: the cover, the title,
// the byline and the actions, the ledger strip, and the rows of the list.
func (p *playlists) pageSkeleton() {
	tk := theme.Current()
	win := ui.Current().Size()
	art := func() float32 { return headArt(win.Get().Width) }
	hover := theme.C("hover")
	r := tk.Radius["sm"]
	bar := func(w, h float32) ui.Element {
		return ui.Box().Style(style.Width(w), style.Height(h), style.NoShrink(true), style.Radius(r), style.Background(hover))
	}
	ui.Column().Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		ui.Row().Key("row").Style(style.Width(style.Fill), style.Gap(32), style.Align(style.Stretch)).Children(func() {
			ui.Box().Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Radius(r), style.Background(hover))
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Column().Children(func() {
					ui.Box().Style(style.Height(32), style.Width(style.Percent(40)), style.Radius(r), style.Background(hover))
					ui.Box().Style(style.Height(16), style.Width(style.Percent(22)), style.Radius(r), style.Background(hover), style.Margin(14, 0, 0, 0))
				})
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(40), style.Height(40), style.Radius(tk.Radius["full"]), style.Background(hover))
					ui.Box().Style(style.Width(96), style.Height(32), style.Radius(tk.Radius["md"]), style.Background(hover))
				})
			})
		})
		ui.Row().Key("band").Style(style.Height(headBandH), style.Margin(24, 0, 12, 0), style.Gap(12), style.Align(style.Center)).Children(func() {
			for _, w := range []float32{72, 56, 56, 112} {
				bar(w, 14)
			}
		})
		for i := range 8 {
			ui.Row().Key("skel-"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Height(kit.TrackRowHeight), style.Padding(0, 8, 0, 8), style.Gap(16), style.Align(style.Center)).Children(func() {
				bar(20, 12)
				ui.Box().Style(style.Height(14), style.Width(style.Percent(float32(30+(i*17)%30))), style.Radius(r), style.Background(hover))
			})
		}
	})
}

// emptyBlock is a list with nothing in it: a title and a sentence, flush
// with the page's left edge.
func emptyBlock(title, text string) {
	ui.Column().Key("empty").Style(style.Width(style.Fill), style.Gap(4), style.Padding(12, 0, 8, 0)).Children(func() {
		theme.Text(title, "heading").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
		theme.Text(text, "body").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(480))
	})
}

// trimmed reports whether s holds more than blanks.
func trimmed(s string) bool { return strings.TrimSpace(s) != "" }

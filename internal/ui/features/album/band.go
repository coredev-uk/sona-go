package album

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// bandAside is the margin column that holds the disc index and the fine
	// print beside the songs, and bandGap the room between it and the songs.
	bandAside = 264
	bandGap   = 48
	// sideShare is how far the band's colour has gone towards its text's
	// opposite at its far end (colours.side).
	sideShare = 0.3
	// dissolveStops is how many colours the dissolve's gradient has: a
	// smootherstep sampled finely enough to show no steps.
	dissolveStops = 24
)

// dissolve is the ground colour laid over the band's foot, whole at its end:
// a gradient of the ground's opacity, built once per theme.
type dissolve struct {
	rev   uint64
	dark  bool
	stops []ui.GradientStop
}

// smootherstep is 6t⁵ − 15t⁴ + 10t³: no slope at either end, so the band
// neither seems to begin to fade abruptly nor to land on the ground.
func smootherstep(t float32) float32 { return t * t * t * (t*(t*6-15) + 10) }

// build makes the gradient for the theme now, unless it is the last's.
func (d *dissolve) build() []ui.GradientStop {
	rev, dark := theme.Revision(), theme.Dark()
	if d.stops != nil && d.rev == rev && d.dark == dark {
		return d.stops
	}
	ground := theme.C("ground")
	d.rev, d.dark = rev, dark
	d.stops = make([]ui.GradientStop, dissolveStops)
	for i := range d.stops {
		t := float32(i) / (dissolveStops - 1)
		d.stops[i] = ui.GradientStop{Color: ground.Alpha(smootherstep(t)), At: t}
	}
	return d.stops
}

// band is the top of the page, in every width: the cover and the head on a
// full-bleed band of the cover's own colour (Apple's background for the cover,
// Go's first dominant colour when Apple gives none) that dissolves into the
// ground below, so the colour has no edge to scroll into, and, wide, deepens
// towards the ground at its far end. Both are gradients of the ground's own
// colour over it, built once per theme, only ever towards the ground, so the
// text's contrast, which the band's colours are chosen for, only improves.
// Reduce effects prints the band solid and ends it square. A cover with no
// colour known keeps the wash of the backdrop under the ground scrim. The
// band's tokens are redeclared (theme.Scope) so everything on it follows it:
// text 4.5:1 on it, whatever the cover.
func (a *album) band(m *model, k *colours, lay layout, now time.Time, account bool) {
	fade := lay.fade
	foot := float32(24)
	if lay.stack {
		foot = 16
	}
	top := float32(padTop)
	if lay.compact {
		top = 20
	}
	gap := float32(20)
	if lay.wide {
		gap = 40
		foot = 12
	}
	if theme.ReduceEffects() {
		// No dissolve: the band ends square, with room under what it holds.
		fade, foot = 0, 28
	}
	content := func() {
		a.onBand(k, func() {
			body := ui.Column().Key("band-body").Style(s.Width(s.Fill))
			body.Children(func() {
				align := s.Start
				if lay.wide {
					align = s.Stretch
				}
				row := ui.Row().Key("band-row").Style(s.Width(s.Fill), s.Padding(top, a.gr, 0, a.gl), s.Gap(gap), s.Align(align))
				row.Children(func() {
					a.cover(m, lay.cover)
					// Wide, the whole head sits on the cover's bottom edge, as a
					// record's header does; a head taller than the cover starts
					// at the top.
					head := ui.Column().Key("head").Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
					if lay.wide {
						head.Style(s.Justify(s.End))
					}
					head.Children(func() { a.head(m, k, now, account, !lay.stack, lay, body) })
				})
				if lay.stack {
					ui.Row().Key("band-actions").Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center), s.Padding(20, a.gr, 0, a.gl)).Children(func() {
						a.actions(m, account, body)
					})
				}
				// The room under the head, and the dissolve's: nothing sits in it.
				ui.Box().Key("room").Style(s.Width(s.Fill), s.Height(foot+fade))
			})
		})
		if fade > 0 {
			if lay.wide && k != nil {
				ui.Box().Key("side").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: k.side})).PassThrough(true)
			}
			ui.Box().Key("dissolve").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(fade), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: a.dissolve.build()})).PassThrough(true)

		}
	}
	if k != nil {
		ui.Box().Key("band").Style(s.Width(s.Fill), s.Background(k.surface)).Children(content)
		return
	}
	colour := ""
	if len(m.header.Colors) > 0 {
		colour = m.header.Colors[0]
	}
	kit.Backdrop(a.env.Art, kit.BackdropOpts{Src: m.header.Backdrop, Color: colour, Tone: kit.ToneGround}, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(theme.C("ink").Alpha(0.04))).PassThrough(true)
		content()
	}).Style(s.Width(s.Fill))
}

// onBand builds children with the band's tokens, when the cover gives colours.
func (a *album) onBand(k *colours, children func()) {
	if k == nil {
		children()
		return
	}
	theme.Scope(k.bandTok, children)
}

// listing is what lies under the band: the songs and the notes, and the disc
// index and the fine print. From 860 of content they take a margin beside the
// songs (the margin first in the tree, so Tab meets the disc index before the
// songs), held at the pane's top while the songs scroll when the pane shows
// all of it; narrower, the fine print follows the songs.
func (a *album) listing(m *model, lay layout, tracks func()) {
	notes := m.notes != "" && m.notes != m.lede
	fine := len(m.facts) > 0 || m.rights != ""
	if !lay.wide {
		ui.Column().Key("listing").Style(s.Width(s.Fill), s.Padding(0, a.gr, 0, a.gl)).Children(func() {
			ui.Column().Key("songs").Style(s.Width(s.Fill)).Children(tracks)
			if fine {
				ui.Column().Key("fine").Style(s.Margin(24, 0, 0, 0)).Children(func() { a.finePrint(m) })
			}
			if notes {
				ui.Column().Key("notes").Children(func() { a.notesShelf(m, false) })
			}
		})
		return
	}
	aside := len(m.discs) > 0 || fine
	cols := s.Columns(s.Tracks(s.Fr(1)))
	if aside {
		cols = s.Columns(s.Tracks(s.Fr(1), s.Fixed(bandGap), s.Fixed(bandAside)))
	}
	grid := ui.Box().Key("listing").Style(s.Width(s.Fill), s.Padding(0, a.gr, 0, a.gl), s.Align(s.Start), s.Rows(s.Tracks(s.Fr(1))), cols)
	grid.Children(func() {
		if aside {
			a.margin(m, fine)
		}
		ui.Column().Key("songs-col").Style(s.ColumnStart(1), s.RowStart(1), s.AlignSelf(s.Start), s.MinWidth(0)).Children(func() {
			ui.Column().Key("songs").Style(s.MinWidth(0), s.Width(s.Fill)).Children(tracks)
			if notes {
				ui.Column().Key("notes").Style(s.Margin(40, 0, 0, 0), s.MinWidth(0)).Children(func() { a.notesShelf(m, true) })
			}
		})
	})
}

// marginTop is how far under the pane's top the held margin stays.
const marginTop = 16

// margin is the disc index and the fine print, one left edge, beside the
// songs.
func (a *album) margin(m *model, fine bool) {
	e := ui.Column().Key("margin").Style(s.ColumnStart(3), s.RowStart(1), s.AlignSelf(s.Start))
	e.Children(func() {
		if len(m.discs) > 0 {
			ui.Column().Key("discs").Style(s.Margin(8, 0, 0, 0)).Children(func() { a.discIndex(m) })
		}
		if fine {
			if len(m.discs) > 0 {
				ui.Box().Key("rule").Style(s.Margin(20, 0, 0, 0), s.Width(s.Fill), s.Height(1), s.Background(theme.C("line")))
			}
			ui.Column().Key("fine").Style(s.Margin(20, 0, 0, 0)).Children(func() { a.finePrint(m) })
		}
	})
	// It holds beside the songs while they scroll when the pane shows all of
	// it.
	size := e.Size()
	e.Style(s.Dynamic(func() s.Attr {
		if h := a.Height(); h > 0 && size.Get().Height+marginTop <= h {
			return s.Of(s.Position(s.Sticky), s.Top(marginTop))
		}
		return s.Of()
	}))
}

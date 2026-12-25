package artist

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// headProps is what the artist's header shows.
type headProps struct {
	artist services.Artist
	header services.Header
	// line is the catalogue line: "Artist · Alternative · Abingdon,
	// Oxfordshire, England".
	line string
	// lead is the biography's first paragraph, with "Read more" to the
	// About band.
	lead   string
	latest *services.Album
	// actions draws the buttons under the biography; text is the column they
	// sit in, the element the artist menu is wired to. It returns what wires
	// the portrait to the same menu, or nil.
	actions func(text ui.Element) (portrait func(ui.Element))
	// lay is how the page lays out at its content width (layoutFor).
	lay layout
}

// hoverOf follows whether the pointer is on el.
func hoverOf(el ui.Element) func() bool {
	on := ui.NewSignal(false)
	el.OnHover(func(in bool) { on.Set(in) })
	return on.Get
}

// latestRelease is the latest release as the header's slip: its cover, title
// and catalogue line linking to the album, with a play control when the album
// plays. Beside the text (beside) it is a column: the cover with the amber
// play disc over its corner, the lines under it; under the text it is a row:
// the cover and lines, the disc at the end.
func (a *artist) latestRelease(al services.Album, size float32, beside bool) {
	tk := theme.Current()
	title, release := kit.ReleaseTitle(al.Name)
	kind := i18n.T("Album")
	switch {
	case release == "ep":
		kind = i18n.T("EP")
	case release == "single" || al.Single:
		kind = i18n.T("Single")
	}
	when := kit.ReleaseBadge(al, a.now())
	if when == "" {
		when = i18n.FormatISODate(al.ReleaseDate, i18n.DateMedium)
	}
	whenLine := i18n.Meta(i18n.T("Latest release"), when)
	path := albumPath(al.ID)
	kindLine := i18n.CatalogueLine(kind, "", al.TrackCount, 0)
	item := services.Item{Kind: services.ItemAlbum, ID: al.ID, Name: al.Name, Subtitle: al.Artist, Art: al.Art, Explicit: al.Explicit, Album: &al}
	canPlay := a.env.Players.CanPlay(item)
	// The link is named by the title; the lines ride in its description, as
	// the one piece MyGo reads the link as holds no more.
	routed := a.env.Routed(path)
	var slip ui.Element
	if routed {
		slip = ui.ButtonBase().Key("latest")
	} else {
		slip = ui.Box().Key("latest") // no album page: not a control, no tab stop, no hover
	}
	slip.Style(s.MinWidth(0), s.Radius(tk.Radius["sm"])).Label(title).Description(i18n.Meta(whenLine, kindLine))
	if beside {
		slip.Style(s.Direction(s.Vertical), s.Width(size), s.NoShrink(true), s.Align(s.Start), s.Gap(10))
	} else {
		slip.Style(s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.Justify(s.Start), s.Align(s.Center), s.Gap(16))
	}
	hovered := func() bool { return false }
	if routed {
		slip.Role(ui.RoleLink)
		hovered = hoverOf(slip)
		slip.OnClick(func() { a.env.Nav.Push(path) })
	}
	slip.Children(func() {
		kit.Artwork(a.env.Art, al.Art.Medium, size, kit.ArtOpts{Edge: true})
		ui.Column().Key("lines").Style(s.MinWidth(0), s.Shrink(1), s.Gap(2)).Children(func() {
			meta := func(str string, lines int) {
				ui.Text(str).Style(s.FontSize(tk.Type["meta"].Size), s.FixedLineHeight(tk.Type["meta"].LineHeight), s.TextColor(theme.C("ink-muted")), s.MaxLines(lines), s.TextAlign(s.Start))
			}
			if !beside {
				meta(whenLine, 1)
			}
			ui.Text(title).Style(s.FontSize(tk.Type["heading"].Size), s.FixedLineHeight(tk.Type["heading"].LineHeight), s.FontWeight(s.Weight(
				int(tk.Type["heading"].Weight))), s.TextColor(theme.C("ink")), s.MaxLines(2), s.TextAlign(s.Start), s.Underline(hovered))
			if beside {
				meta(whenLine, 2)
			}
			meta(kindLine, 1)
		})
	})
	if canPlay {
		disc := kit.Button("", kit.ButtonOpts{
			Variant: kit.Play, Size: kit.SizeLG, Icon: "play", Filled: true,
			A11yLabel: i18n.T("Play {label}", "label", title), Tip: i18n.T("Play"),
		}).Key("play-latest")
		if beside {
			disc.Style(s.Position(s.Absolute), s.Left(8), s.Top(size-48))
		} else {
			disc.Style(s.NoShrink(true))
		}
		disc.OnClick(func() { a.env.Players.PlayItem(item) })
	}
}

// head is the act's press sheet: the name at 32/36 leading, the catalogue
// line, the biography's opening lines and the actions in one column, the
// latest release as a second column (from slipFrom) and the round portrait
// at the trailing edge, on a wash of the portrait's colour (Go's
// pre-blurred backdrop under the ground scrim). Narrower, the latest release
// is a row under the text. It bleeds to the content edges.
func (a *artist) head(pg *pageState, p headProps) {
	tk := theme.Current()
	lay := p.lay
	art := p.artist
	var colour string
	if len(p.header.Colors) > 0 {
		colour = p.header.Colors[0]
	}
	// The wash is the header's parent: an absolutely placed child draws over
	// its siblings, scrim included.
	e := kit.Backdrop(a.env.Art, kit.BackdropOpts{Src: p.header.Backdrop, Color: colour, Tone: kit.ToneGround}, func() {
		row := ui.Row().Key("row").Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(32))
		var wirePortrait func(ui.Element)
		var text ui.Element
		row.Children(func() {
			text = ui.Column().Key("text").Style(s.Grow(1), s.Basis(0), s.MinWidth(0))
			text.Children(func() {
				theme.StyleText(ui.Text(art.Name), "display").
					Style(s.TextColor(theme.C("ink")), s.MaxLines(2)).Role(ui.RoleHeading).Level(1)
				ui.Text(p.line).Style(s.FontSize(tk.Type["meta"].Size), s.FixedLineHeight(tk.Type["meta"].LineHeight), s.TextColor(theme.C("ink-muted")), s.Margin(4, 0, 0, 0))
				if p.lead != "" {
					ui.Column().Key("lead").Style(s.MaxWidth(512), s.Margin(16, 0, 0, 0), s.Align(s.Start)).Children(func() {
						ui.Text(p.lead).Style(s.FontSize(tk.Type["sub"].Size), s.FixedLineHeight(tk.Type["sub"].LineHeight), s.TextColor(theme.C("ink-muted")), s.MaxLines(2))
						more := ui.ButtonBase().Key("more").Style(s.Margin(2, 0, 0, 0), s.Radius(tk.Radius["sm"])).Label(i18n.T("Read more"))
						hovered := hoverOf(more)
						ink, muted := theme.C("ink"), theme.C("ink-muted")
						more.Children(func() {
							ui.Text(i18n.T("Read more")).Style(s.FontSize(tk.Type["sub"].Size), s.FixedLineHeight(tk.Type["sub"].LineHeight), s.FontWeight(500),
								s.TextColor(func() s.Color {
									if hovered() {
										return ink
									}
									return muted
								}), s.Underline(hovered))
						})
						more.OnClick(pg.readMore)
					})
				}
				if p.actions != nil {
					ui.Row().Key("actions").Style(s.Wrap(true), s.Gap(8), s.Align(s.Center), s.Margin(20, 0, 0, 0)).Children(func() { wirePortrait = p.actions(text) })
				}
			})
			if p.latest != nil && lay.slipBeside {
				ui.Column().Key("slip").Style(s.Width(lay.slip), s.NoShrink(true)).Children(func() {
					a.latestRelease(*p.latest, lay.slip, true)
				})
			}
			// The person stays round, at the trailing edge.
			portrait := ui.Column().Key("portrait").Style(s.NoShrink(true))
			portrait.Children(func() {
				if p.header.Motion != "" {
					kit.MotionCover(a.env.Motion, a.env.Art, art.Art.Large, p.header.Motion, lay.portrait, kit.MotionOpts{VideoSize: portraitWide, Round: true})
				} else {
					kit.Artwork(a.env.Art, art.Art.Large, lay.portrait, kit.ArtOpts{Edge: true, Round: true})
				}
			})
			if wirePortrait != nil {
				wirePortrait(portrait)
			}
		})
		if p.latest != nil && !lay.slipBeside {
			ui.Column().Key("slip-row").Style(s.Width(s.Fill), s.Margin(24, 0, 0, 0)).Children(func() {
				ui.Box().Key("rule").Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C("line")))
				ui.Row().Key("slip").Style(s.Width(s.Fill), s.Margin(16, 0, 0, 0), s.Align(s.Center), s.Gap(8)).Children(func() {
					a.latestRelease(*p.latest, lay.slip, false)
				})
			})
		}
	})
	e.Style(s.Direction(s.Vertical), s.AlignSelf(s.Stretch), bleed(windowGutter(), 32, 28), s.NoShrink(true))
}

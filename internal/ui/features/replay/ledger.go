package replay

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Geometry of the ledgers (DIPs).
const (
	// ledgerRowH is a By Month line; ledgerArt the small art in its links;
	// monthHeadH the head that names its columns.
	ledgerRowH = 48
	ledgerArt  = 32
	monthHeadH = 28
	// monthW is the month's name column.
	monthW = 56
	// stackBelow is the width of the list under which By Month's three links
	// and a pair's two stack.
	stackBelow = 640
	// pairArt is the art of a comparison's entry; pairLabelW its kind's column.
	pairArt    = 48
	pairLabelW = 120
	// milestoneMin is the narrowest a milestone's cell gets; milestoneGap the
	// space between cells.
	milestoneMin = 200
	milestoneGap = 24
)

// listState is a list of plain links read with the arrow keys: one Tab stop
// (the roving stop is TabStop), the focus kept in nav, and the list's width.
type listState struct {
	nav   kit.GridNav
	width kit.WidthTracker
}

// begin sets up the list over count links, as it is made.
func (l *listState) begin(count int) {
	l.nav.Count, l.nav.Columns, l.nav.Page, l.nav.Ends, l.nav.ScrollTo = count, 1, 0, true, nil
	if f := ui.Untrack(l.nav.Focus); f >= count {
		l.nav.SetFocus(max(0, count-1))
	}
}

// link is a link i of the list: a quiet button that opens it, named by name
// and described by line. build draws what is in it; it is given whether the
// link is hot (the pointer is on a link that opens).
func (r *replay) link(l *listState, i int, it services.Item, desc string, ctx kit.ItemsCtx, build func(hot func() bool)) {
	tk := theme.Current()
	link := kit.ItemLink(it)
	canOpen := r.opens(link) && (link != "" || it.URL != "" || kit.PlaysWhenOpened(it, ctx.Players))
	hover := theme.C("hover")
	hovered := ui.NewSignal(false)
	src := ui.ButtonBase().Key("link."+strconv.Itoa(i)).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.Start), s.Gap(10),
		s.Padding(0, rowPadX, 0, rowPadX), s.Radius(tk.Radius["md"]), s.Background(hover.Alpha(0)), s.Hover(s.Background(hover))).
		Label(it.Name).Description(desc).OnHover(hovered.Set)
	if link != "" && canOpen {
		src.Role(ui.RoleLink)
	}
	src.Children(func() {
		build(func() bool { return hovered.Get() && canOpen })
	})
	at := func() int { return i }
	l.nav.Claim(src, at)
	kit.ClickOnce(src, func() {
		l.nav.SetFocus(i)
		r.openItem(it, ctx)
	})
	l.nav.Keys(src, at, nil)
	src.OnKey(func(ev ui.KeyEvent) bool { return src.Focused() && ev.Mods == 0 && l.sideways(i, ev.Key) })
}

// sideways moves the focus with Left and Right as Up and Down do: the links of
// a ledger are one list in reading order.
func (l *listState) sideways(i int, key ui.Key) bool {
	d := 0
	switch key {
	case ui.KeyLeft:
		d = -1
	case ui.KeyRight:
		d = 1
	default:
		return false
	}
	if to := i + d; to >= 0 && to < l.nav.Count {
		l.nav.Want(to)
	}
	return true
}

// kindLine says what a ledger's link is, for assistive technology.
func kindLine(kind string) string {
	switch kind {
	case services.ReplayArtists:
		return i18n.T("Top artist")
	case services.ReplaySongs:
		return i18n.T("Top song")
	}
	return i18n.T("Top album")
}

// pairTitle is a comparison's kind, as its line is headed.
func pairTitle(kind string) string {
	switch kind {
	case services.ReplayArtists:
		return i18n.T("Top Artist")
	case services.ReplaySongs:
		return i18n.T("Top Song")
	}
	return i18n.T("Top Album")
}

// itemName is a link's text: the name at 14/500, clipped, with its tooltip.
// It is underlined while underline says so.
func itemName(name string, underline func() bool) {
	tk := theme.Current()
	ui.Text(name).Style(s.FontSize(tk.Type["ui"].Size), s.FixedLineHeight(tk.Type["ui"].LineHeight), s.FontWeight(int(tk.Type["label"].Weight)),
		s.TextColor(theme.C("ink")), s.SingleLine(true), s.MinWidth(0), s.TextAlign(s.Start), s.Underline(underline)).Tooltip(name)
}

// ledgerCell is one link of a ledger: small art, the name and, for a song or
// an album, its artist under it.
func (r *replay) ledgerCell(l *listState, i int, kind string, it services.Item, size float32, ctx kit.ItemsCtx) {
	subtitle := ""
	if withLine(kind) {
		subtitle = kit.ItemSubtitle(it)
	}
	art := it.Art.Small
	if art == "" {
		art = it.Art.Medium
	}
	r.link(l, i, it, i18n.Meta(kindLine(kind), subtitle), ctx, func(hot func() bool) {
		kit.Artwork(r.env.Art, art, size, kit.ArtOpts{Round: kit.ItemRound(it)})
		ui.Column().Key("words").Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Center)).Children(func() {
			itemName(it.Name, hot)
			if subtitle != "" {
				theme.Text(subtitle, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start)).Tooltip(subtitle)
			}
		})
	})
}

// ruled draws the hairline under a ledger row, inset by the row's padding.
func ruled(row ui.Element) {
	line := kit.Hairline()
	row.Draw(func(p *ui.Painter, rc ui.Rect) {
		p.Fill(ui.Rect{X: rc.X + rowPadX, Y: rc.Y + rc.H - 1, W: rc.W - 2*rowPadX, H: 1}, line, 0)
	})
}

// byMonth is the ledger of a year's months: up to twelve lines, each the
// month's short name and then its number one artist, song and album as three
// links with small art, under a head that names the three columns (under 640
// DIPs the three stack, with no head). A month Apple has no pick for in a kind
// leaves that place empty; a month with none is absent.
func (r *replay) byMonth(year int, months []services.ReplayMonthTop, ctx kit.ItemsCtx) {
	l := &r.month
	count := 0
	for _, m := range months {
		for _, it := range [...]*services.Item{m.Artist, m.Song, m.Album} {
			if it != nil {
				count++
			}
		}
	}
	kit.RuledShelf(kit.RuledOpts{Title: i18n.T("By Month")}, func() {
		box := ui.Column().Key("by-month-box")
		width := l.width.Track(box)
		l.begin(count)
		box.Children(func() {
			ui.DynamicOn(func() bool { w := width(); return w > 0 && w < stackBelow }, func(stack bool) {
				if !stack {
					monthHeads()
				}
				r.monthLines(l, year, months, stack, ctx)
			})
		})
	})
}

// monthHeads names By Month's columns, as a track list's header row does: the
// song and the album look alike, both a square cover over an artist. Each
// link says its kind to assistive technology, so the head is not read.
func monthHeads() {
	meta := theme.Current().Type["meta"]
	row := ui.Row().Key("heads").Style(s.Height(monthHeadH), s.Align(s.Center), s.Gap(rowGap), s.Margin(0, -rowPadX, 0, -rowPadX)).Role(ui.RoleNone)
	ruled(row)
	row.Children(func() {
		ui.Box().Key("name").Style(s.Width(monthW+rowPadX), s.NoShrink(true))
		ui.Row().Key("cells").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			for _, kind := range [...]string{i18n.T("Artist"), i18n.T("Song"), i18n.T("Album")} {
				ui.Box().Key("head."+kind).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, rowPadX, 0, rowPadX)).Children(func() {
					ui.Text(kind).Style(s.FontSize(meta.Size), s.FixedLineHeight(meta.LineHeight), s.TextColor(theme.C("ink-faint")), s.SingleLine(true)).Role(ui.RoleNone)
				})
			}
		})
	})
}

// monthLines are By Month's lines, one list of links in reading order.
func (r *replay) monthLines(l *listState, year int, months []services.ReplayMonthTop, stack bool, ctx kit.ItemsCtx) {
	root := ui.Column().Key("by-month").Role(ui.RoleList).Label(i18n.T("By Month"))
	root.Children(func() {
		at := 0
		for _, m := range months {
			cells := [...]struct {
				kind string
				it   *services.Item
			}{{services.ReplayArtists, m.Artist}, {services.ReplaySongs, m.Song}, {services.ReplayAlbums, m.Album}}
			name := i18n.ShortMonth(time.Month(m.Month))
			full := i18n.MonthName(time.Month(m.Month))
			row := ui.Row().Key("month."+strconv.Itoa(m.Month)).Role(ui.RoleListItem).Label(name).
				Description(full+" "+strconv.Itoa(year)).Style(s.Padding(4, 0), s.Align(s.Center), s.Gap(rowGap), s.Margin(0, -rowPadX, 0, -rowPadX))
			ruled(row)
			row.Children(func() {
				ui.Box().Key("name").Style(s.Width(monthW+rowPadX), s.NoShrink(true), s.Padding(0, rowPadX, 0, rowPadX)).Children(func() {
					theme.Text(name, "ui").Style(s.FontWeight(int(theme.Current().Type["label"].Weight)), s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleNone)
				})
				holder := ui.Row().Key("cells").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center))
				if stack {
					holder.Style(s.Direction(s.Vertical), s.Align(s.Stretch))
				}
				holder.Children(func() {
					for _, cell := range cells {
						if cell.it == nil {
							if !stack {
								ui.Box().Key("none."+cell.kind).Style(s.Grow(1), s.Basis(0))
							}
							continue
						}
						ui.Row().Key("cell."+cell.kind).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(ledgerRowH-8)).Children(func() {
							r.ledgerCell(l, at, cell.kind, *cell.it, ledgerArt, ctx)
						})
						at++
					}
				})
			})
		}
	})
}

// comparison is "Remember Last Year?": for each of the top artist, song and
// album, this year's beside the year before's, each with its year. Under 640
// DIPs the kind heads its pair instead of standing beside it.
func (r *replay) comparison(cmp services.ReplayComparison, ctx kit.ItemsCtx) {
	l := &r.pairs
	count := 0
	for _, p := range cmp.Pairs {
		if p.This.Item.Name != "" {
			count++
		}
		if p.Prior.Item.Name != "" {
			count++
		}
	}
	title := i18n.T("Remember Last Year?")
	kit.RuledShelf(kit.RuledOpts{Title: title}, func() {
		root := ui.Column().Key("pairs").Role(ui.RoleList).Label(title)
		width := l.width.Track(root)
		l.begin(count)
		root.Children(func() {
			ui.DynamicOn(func() bool { w := width(); return w <= 0 || w >= stackBelow }, func(wide bool) {
				at := 0
				for _, p := range cmp.Pairs {
					heading := pairTitle(p.Kind)
					row := ui.Row().Key("pair."+p.Kind).Role(ui.RoleListItem).Label(heading).Style(s.Padding(8, 0), s.Gap(rowGap), s.Align(s.Start), s.Margin(0, -rowPadX, 0, -rowPadX))
					ruled(row)
					if !wide {
						row.Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4))
					}
					row.Children(func() {
						label := theme.Text(heading, "ui").Style(s.FontWeight(int(theme.Current().Type["label"].Weight)), s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleNone)
						if wide {
							// Centred on the pair, as By Month's month is on its line.
							label.Style(s.Width(pairLabelW), s.NoShrink(true), s.AlignSelf(s.Center), s.Margin(0, 0, 0, rowPadX))
						} else {
							label.Style(s.Margin(0, 0, 0, rowPadX))
						}
						ui.Row().Key("entries").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(rowGap)).Children(func() {
							for _, side := range [...]struct {
								year  int
								entry services.ReplayEntry
							}{{cmp.Year, p.This}, {cmp.PriorYear, p.Prior}} {
								if side.entry.Item.Name == "" {
									ui.Box().Key("empty."+strconv.Itoa(side.year)).Style(s.Grow(1), s.Basis(0))
									continue
								}
								r.pairCell(l, at, p.Kind, side.year, side.entry.Item, ctx)
								at++
							}
						})
					})
				}
			})
		})
	})
}

// pairCell is one side of a comparison: the year it is for, then the art, the
// name and its artist.
func (r *replay) pairCell(l *listState, i int, kind string, year int, it services.Item, ctx kit.ItemsCtx) {
	subtitle := ""
	if withLine(kind) {
		subtitle = kit.ItemSubtitle(it)
	}
	art := it.Art.Small
	if art == "" {
		art = it.Art.Medium
	}
	y := strconv.Itoa(year)
	r.link(l, i, it, i18n.Meta(y, subtitle), ctx, func(hot func() bool) {
		kit.Artwork(r.env.Art, art, pairArt, kit.ArtOpts{Round: kit.ItemRound(it)})
		ui.Column().Key("words").Style(s.Grow(1), s.MinWidth(0), s.Justify(s.Center)).Children(func() {
			theme.Figures(y, "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
			itemName(it.Name, hot)
			if subtitle != "" {
				theme.Text(subtitle, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start)).Tooltip(subtitle)
			}
		})
	})
}

// milestones are the thresholds of listening reached in the period: compact
// cells under a hairline, each the value with its kind ("10,000 minutes") and
// when it was reached ("Reached Aug 18"). The year still running also shows
// the next one of each kind not reached yet, with what is left of it
// ("7,660 to go"). They are text, not links: Apple's milestone page is not
// part of Sona. Where the last row would hold one cell alone, a row holds one
// fewer (four are two by two, not three and one).
func (r *replay) milestones(sum services.ReplaySummary) {
	title := i18n.T("Milestones")
	list := shownMilestones(sum.Milestones)
	kit.RuledShelf(kit.RuledOpts{Title: title}, func() {
		root := ui.Box().Key("milestones").Role(ui.RoleList).Label(title).Style(s.GapX(milestoneGap))
		width := r.milestoneWidth.Track(root)
		cols := ui.NewMemo(func() int {
			cols := 1
			if w := width(); w > 0 {
				cols = max(1, int((w+milestoneGap)/(milestoneMin+milestoneGap)))
			}
			if n := len(list); cols > 2 && n > cols && n%cols == 1 {
				cols--
			}
			return cols
		})
		root.Style(s.Dynamic(func() s.Attr { return s.Columns(s.Repeat(cols.Get(), s.Fr(1))) }))
		root.Children(func() {
			for i, m := range list {
				r.milestone(i, m, sum.Period, milestoneHave(m, sum))
			}
		})
	})
}

// shownMilestones are the milestones the page shows, in Apple's order: every
// one reached, and of those under way only the next of each kind (the lowest
// value), since the ones beyond it say nothing yet.
func shownMilestones(list []services.ReplayMilestone) []services.ReplayMilestone {
	next := map[string]int{}
	for _, m := range list {
		if v, ok := next[m.Kind]; m.InProgress && (!ok || m.Value < v) {
			next[m.Kind] = m.Value
		}
	}
	out := make([]services.ReplayMilestone, 0, len(list))
	for _, m := range list {
		if !m.InProgress || m.Value == next[m.Kind] {
			out = append(out, m)
		}
	}
	return out
}

// milestoneHave is how far a year has got toward a milestone of m's kind:
// its minutes, songs or artists so far (0 when unknown, and for a month,
// whose totals are its own while a milestone counts the year's).
func milestoneHave(m services.ReplayMilestone, s services.ReplaySummary) int {
	if s.Period.Kind != services.ReplayYear {
		return 0
	}
	switch m.Kind {
	case services.ReplayMilestoneMinutes:
		return s.Minutes
	case services.ReplayMilestoneSongs:
		return s.Songs
	case services.ReplayMilestoneArtists:
		return s.Artists
	}
	return 0
}

// milestoneText is a milestone's value with its kind: "10,000 minutes",
// "250 artists", "1,000 songs".
func milestoneText(m services.ReplayMilestone) string {
	switch m.Kind {
	case services.ReplayMilestoneMinutes:
		return minutesText(m.Value)
	case services.ReplayMilestoneSongs:
		return i18n.SongCount(m.Value)
	case services.ReplayMilestoneArtists:
		return i18n.T("{n, plural, one {# artist} other {# artists}}", "n", m.Value)
	}
	return i18n.FormatNumber(float64(m.Value))
}

// milestoneKind is what a milestone counts, as its cell says it under the
// value: "minutes", "artists", "songs" ("" for a kind Sona does not know).
func milestoneKind(m services.ReplayMilestone) string {
	switch m.Kind {
	case services.ReplayMilestoneMinutes:
		return i18n.T("{n, plural, one {minute} other {minutes}}", "n", m.Value)
	case services.ReplayMilestoneSongs:
		return i18n.T("{n, plural, one {song} other {songs}}", "n", m.Value)
	case services.ReplayMilestoneArtists:
		return i18n.T("{n, plural, one {artist} other {artists}}", "n", m.Value)
	}
	return ""
}

// reachedText is when a milestone was reached, in Sona's date style: the day
// and short month, with the year only where the period spans more than one
// (it is a month or a year's own). Apple's date is a day without a time, kept
// at midnight UTC, so it is read in UTC and no zone moves it to the day
// before. One under way says what is left of it when have, how far the year
// has got, is known ("7,660 to go"), else "In progress".
func reachedText(m services.ReplayMilestone, p services.ReplayPeriod, have int) (text, exact string) {
	if m.InProgress || m.Reached <= 0 {
		if left := m.Value - have; have > 0 && left > 0 {
			return i18n.T("{n} to go", "n", i18n.FormatNumber(float64(left))), ""
		}
		return i18n.T("In progress"), ""
	}
	t := time.UnixMilli(m.Reached).UTC()
	ref := time.Time{}
	if p.Kind != services.ReplayAllTime {
		ref = t // within the period's year: the year says nothing
	}
	return i18n.T("Reached {date}", "date", i18n.ShortReleaseDate(t, ref)), i18n.FormatDate(t, i18n.DateFull)
}

// milestone is one cell: the value at 24/650 over what it counts, then when
// it was reached, or what is left of it. Assistive technology reads the value
// with its kind ("10,000 minutes") and that line as its description.
func (r *replay) milestone(i int, m services.ReplayMilestone, p services.ReplayPeriod, have int) {
	value := milestoneText(m)
	when, exact := reachedText(m, p, have)
	cell := ui.Column().Key("m."+strconv.Itoa(i)).Role(ui.RoleListItem).Label(value).Description(when).Style(s.Padding(12, 0, 16, 0), s.MinWidth(0))
	line := kit.Hairline()
	cell.Draw(func(pt *ui.Painter, rc ui.Rect) {
		pt.Fill(ui.Rect{X: rc.X, Y: rc.Y, W: rc.W, H: 1}, line, 0)
	})
	cell.Children(func() {
		theme.Figures(i18n.FormatNumber(float64(m.Value)), "title").Style(s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleNone)
		if kind := milestoneKind(m); kind != "" {
			theme.Text(kind, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true)).Role(ui.RoleNone)
		}
		t := theme.Text(when, "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Margin(8, 0, 0, 0)).Role(ui.RoleNone)
		if exact != "" {
			t.Tooltip(exact)
		}
	})
}

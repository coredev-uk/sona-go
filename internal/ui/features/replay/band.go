package replay

import (
	"context"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// bandCover is the Replay playlist's cover beside the opening statement, in
// DIPs, and bandCoverNarrow its size under bandNarrowUnder of band: fixed
// classes, so Go serves the exact box (Home's lone hero's sizes).
const (
	bandCover       = 200
	bandCoverNarrow = 128
	bandNarrowUnder = 560
	bandGap         = 32
)

// bandState is the opening statement's width, and the Replay playlist's
// selection and item menu.
type bandState struct {
	width kit.WidthTracker
	sel   kit.Selection
	menus *kit.ActionMenus
}

// bandWash is the band: the head of the page and the opening statement on a
// wash of a cover's pre-blurred backdrop under the ground scrim, full bleed
// as Home's lead is (the plain ground under Reduce effects). The cover is the
// Replay playlist's, or a month's number one album's; without either it is
// the plain head. art and color follow the cover: the band is one element
// that takes the wash when there is one.
func (r *replay) bandWash(art, color func() string, children func()) {
	tk := theme.Current()
	bar := tk.Metric["scrollbar"]
	// The band is the backdrop: what it holds draws over the wash.
	band := kit.Backdrop(r.env.Art, kit.BackdropOpts{Src: art, Color: color, Tone: kit.ToneGround}, children)
	band.Key("head").Style(s.NoShrink(true), s.Dynamic(func() s.Attr {
		if art() == "" && color() == "" {
			return s.Of()
		}
		g := r.gutter()
		return s.Of(s.AlignSelf(s.Stretch), s.Padding(kit.PagePadTop, g+bar, 24, g), s.Margin(-kit.PagePadTop, -(g+bar), 0, -g))
	}))
}

// bandCoverFor is the Replay playlist's cover beside the statement in a
// statement width wide (0 before it is laid out).
func bandCoverFor(width float32) float32 {
	if width > 0 && width < bandNarrowUnder {
		return bandCoverNarrow
	}
	return bandCover
}

// washOf is the cover the band is washed in: the Replay playlist's, else (a
// month has none) the period's number one album's; nil for none.
func washOf(s services.ReplaySummary) *services.Item {
	if s.Playlist != nil {
		return s.Playlist
	}
	for _, ch := range s.Charts {
		if ch.Kind == services.ReplayAlbums && len(ch.Entries) > 0 && ch.Entries[0].Item.Art.Medium+ch.Entries[0].Item.Art.Large != "" {
			return &ch.Entries[0].Item
		}
	}
	return nil
}

// songsIn is how many songs the playlist holds: its own count, else what the
// song chart says.
func songsIn(it services.Item, s services.ReplaySummary) int {
	if it.Playlist != nil && it.Playlist.TrackCount > 0 {
		return it.Playlist.TrackCount
	}
	for _, ch := range s.Charts {
		if ch.Kind == services.ReplaySongs {
			return max(ch.Total, len(ch.Entries))
		}
	}
	return 0
}

// statement is the opening statement: the period's one hard fact set large
// beside the Replay playlist's cover. The minutes at the display size
// ("52,340 minutes"), what they were ("of music in 2025") at the section
// size, the catalogue line under them, then the playlist: its name and how
// many songs, the amber play disc, Shuffle and the item menu. A month has no
// playlist, and its statement stands alone. It is text, not a heading: the
// h1 is "Replay".
func (r *replay) statement(sum services.ReplaySummary, idx services.ReplayIndex, ctx kit.ItemsCtx) {
	st := &r.band
	row := ui.Row().Key("statement").Style(s.Gap(bandGap), s.Align(s.End), s.Margin(20, 0, 0, 0))
	width := st.width.Track(row)
	big, what, line := statementLines(sum, idx)
	if sum.Stale && sum.FetchedAt > 0 {
		line = i18n.Meta(line, i18n.T("Couldn't refresh · from {fetched}", "fetched", i18n.RelativeTime(time.UnixMilli(sum.FetchedAt), r.now())))
	}
	pl := sum.Playlist
	row.Children(func() {
		if pl != nil {
			art := pl.Art.Large
			if art == "" {
				art = pl.Art.Medium
			}
			ui.DynamicOn(func() float32 { return bandCoverFor(width()) }, func(cover float32) {
				kit.Artwork(r.env.Art, art, cover, kit.ArtOpts{Edge: true})
			})
		}
		ui.Column().Key("words").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			// Proportional figures: the number neither updates nor aligns.
			theme.Text(big, "display").Style(s.TextColor(theme.C("ink")), s.MaxLines(2), s.TextAlign(s.Start))
			if what != "" {
				theme.Text(what, "heading").Style(s.TextColor(theme.C("ink")), s.MaxLines(2), s.TextAlign(s.Start))
			}
			if line != "" {
				theme.Figures(line, "meta").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Margin(8, 0, 0, 0)).
					Tooltip(line)
			}
			reel := 0
			if p := sum.Period; p.Kind == services.ReplayYear {
				reel = p.Year
			}
			switch {
			case pl != nil:
				r.playlist(*pl, songsIn(*pl, sum), reel, ctx)
			case reel > 0:
				ui.Row().Key("controls").Style(s.Margin(20, 0, 0, 0)).Children(func() { r.reelButton(reel) })
			}
		})
	})
}

// statementLines are the statement's three lines: the minutes
// ("52,340 minutes"), what they were ("of music in 2025", "in November
// 2025", "since 2017", "in 2026 so far") and the catalogue line ("1,512 songs
// · 402 artists · 118 albums · 30 genres"). A total Apple did not give is
// left out; with no minutes the period's name stands in their place.
func statementLines(s services.ReplaySummary, idx services.ReplayIndex) (big, what, line string) {
	p := s.Period
	line = i18n.Meta(countText(s.Songs, services.ReplaySongs), countText(s.Artists, services.ReplayArtists),
		countText(s.Albums, services.ReplayAlbums), countText(s.Genres, services.ReplayGenres))
	running := p.Kind == services.ReplayYear && inProgress(idx, p.Year)
	if s.Minutes <= 0 {
		big = periodName(p)
		if running {
			big = i18n.T("{year} so far", "year", big)
		}
		return big, "", line
	}
	big = minutesText(s.Minutes)
	switch {
	case p.Kind == services.ReplayAllTime && s.FirstYear > 0:
		what = i18n.T("of music since {year}", "year", strconv.Itoa(s.FirstYear))
	case p.Kind == services.ReplayAllTime:
		what = i18n.T("of music over all time")
	case running:
		what = i18n.T("of music in {period} so far", "period", periodName(p))
	default:
		what = i18n.T("of music in {period}", "period", periodName(p))
	}
	return big, what, line
}

// playlist is the Replay playlist under the statement: its name at 14/500 (a
// link to its page) with how many songs, then the amber play disc with
// Shuffle and the item menu. It plays the playlist, which is the period's top
// songs. A year's (reel, else 0) has the highlight reel's button beside
// Shuffle.
func (r *replay) playlist(it services.Item, songs, reel int, ctx kit.ItemsCtx) {
	st := &r.band
	tk := theme.Current()
	menus := kit.MenusIn(&st.menus, r.env.Actions, &st.sel)
	target, selectable := kit.ActionItemOf(it, ctx.Players)
	key := ""
	if selectable {
		key = "replay:" + it.ID
	}
	st.sel.Hold = func() bool { return menus.IsOpen() || kit.ConfirmPending() }
	st.sel.Rows(kit.RowKeys{key}, func(int) (kit.Item, bool) { return target, selectable })

	link := kit.ItemLink(it)
	canOpen := link != "" && r.opens(link)
	root := ui.Column().Key("playlist").Style(s.Margin(20, 0, 0, 0)).Role(ui.RoleGroup).Label(i18n.T("Replay playlist"))
	root.Children(func() {
		ui.Row().Key("name").Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			if canOpen {
				hovered := ui.NewSignal(false)
				opener := ui.ButtonBase().Key("open").Style(s.Justify(s.Start), s.Radius(tk.Radius["sm"]), s.Shrink(1), s.MinWidth(0)).Label(it.Name).Role(ui.RoleLink).OnHover(hovered.Set)
				opener.Children(func() {
					theme.Text(it.Name, "label").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.TextAlign(s.Start), s.Underline(hovered.Get)).Tooltip(it.Name)
				})
				kit.ClickOnce(opener, func() { r.openItem(it, ctx) })
			} else {
				theme.Text(it.Name, "label").Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.TextAlign(s.Start)).Tooltip(it.Name)
			}
			if songs > 0 {
				theme.Figures(i18n.SongCount(songs), "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.NoShrink(true))
			}
		})
		controls := ui.Row().Key("controls").Style(s.Margin(12, 0, 0, 0), s.Gap(8), s.Align(s.Center))
		controls.Children(func() {
			kit.PlayButtons(kit.PlayButtonsOpts{
				Label: it.Name, Shuffle: true, Disabled: !ctx.Players.CanPlay(it),
				OnPlay:    func() { ctx.Players.PlayItem(it) },
				OnShuffle: func() { r.shuffle(it) },
			})
			if reel > 0 {
				r.reelButton(reel)
			}
			if selectable {
				menus.Trigger(controls, kit.ActionTarget{Item: target, Name: it.Name, Key: key}, kit.TriggerOpts{Header: true, Select: &st.sel})
			}
		})
		st.sel.OutsidePress(root)
		if selectable {
			menus.Popup()
		}
	})
}

// reelButton opens the year's highlight reel over the page.
func (r *replay) reelButton(year int) {
	kit.Button(i18n.T("Highlight reel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Icon: "maximize-2"}).Key("reel").OnClick(func() {
		r.openReel(year)
	})
}

// shuffle reads the playlist's songs off the main thread and plays them in a
// random order, from the playlist itself ({kind, id}, reported with the plays).
// A failure is a toast.
func (r *replay) shuffle(it services.Item) {
	if it.Playlist == nil || r.env.Queue == nil {
		return
	}
	from := services.PlayFrom{Kind: it.Kind, ID: it.ID}
	pl := kit.PlaylistItem(*it.Playlist)
	go func() {
		songs, err := r.tracks(context.Background(), pl)
		r.env.Post(func() {
			if err != nil {
				kit.ToastFailure(i18n.T("Couldn't load the playlist"), err)
				return
			}
			r.env.Queue.ShuffleSongs(songs, from)
		})
	}()
}

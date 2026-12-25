package album

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// body is AlbumBody: the band (cover and head), the songs and the notes in the
// layout of the content's width, then Apple's sections.
//
// The cover's colours (colours.go) are the page's: its accent takes amber's
// place on the whole page, and the band is printed in the cover's own colour
// with its tokens redeclared.
func (a *album) body(m *model, lay layout, highlight string, now time.Time, auth services.AuthStatus) {
	k := a.colours(m)
	k.accentScope(func() {
		acct := account.HasAccount(auth.State)
		a.band(m, k, lay, now, acct)
		tracks := func() { a.songs(m, highlight, now, auth.Restricted) }
		a.listing(m, lay, tracks)
		if m.page != nil {
			ui.Column().Key("sections").Style(style.Padding(48, a.gr, padBottom, a.gl), style.Width(style.Fill)).Children(func() {
				a.sections(m, now, auth.Restricted)
			})
		}
	})
}

// notesShelf is the full notes, after the songs.
func (a *album) notesShelf(m *model, first bool) {
	kit.Shelf(kit.ShelfOpts{Title: i18n.T("Notes"), First: first}, func() {
		kit.Notes(m.notes, 0)
	})
}

// cover is the cover, the band's hero: Apple's motion artwork where there is
// some and motion is allowed, else the still, decorative.
func (a *album) cover(m *model, size float32) {
	art := m.album.Art.Large
	tk := theme.Current()
	// A cover is often the band's own colour at its edge: its shadow, as
	// every floating surface's, sets it off.
	sh := tk.Shadow["float"]
	ui.Column().Key("cover").Style(style.NoShrink(true), style.AlignSelf(style.Start), style.Radius(tk.Radius["sm"]), style.Shadow(style.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color})).Children(func() {
		if m.motion != "" {
			kit.MotionCover(a.env.Motion, a.env.Art, art, m.motion, size, kit.MotionOpts{})
			return
		}
		kit.Artwork(a.env.Art, art, size, kit.ArtOpts{Edge: true})
	})
}

// head is AlbumHead: the title (wrapping as far as it needs, never moving
// the cover), the artist, the catalogue line, the badges, Apple's one-line
// note, the album's state, then its actions.
func (a *album) head(m *model, k *colours, now time.Time, account, withActions bool, lay layout, band ui.Element) {
	tk := theme.Current()
	release := m.upcoming || m.justOut
	// A compact head (a short pane) keeps to what names the record and what
	// plays it: Apple's one-line note is the notes' first lines and waits
	// below, and the actions sit closer.
	compact := lay.compact
	actionsTop := float32(20)
	if compact {
		actionsTop = 14
	}
	// The title grows with the cover, so the head keeps its weight beside it.
	size, line := float32(32), float32(36)
	switch {
	case lay.cover >= 352:
		size, line = 48, 52
	case lay.cover >= 288:
		size, line = 40, 44
	}
	ui.Column().Key("head-body").Style(style.MinWidth(0)).Children(func() {
		theme.Text(m.album.Name, "display").Style(style.FontSize(size), style.FixedLineHeight(line), style.LetterSpacing(-size/50),
			style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(1)
		ui.Row().Key("byline").Style(style.Margin(6, 0, 0, 0), style.MinWidth(0), style.TextColor(theme.C("ink")), style.FontSize(tk.Type["heading"].Size), style.FontWeight(500)).Children(func() { a.byline(m, k) })
		theme.Text(m.meta, "meta").Style(style.TextColor(theme.C("ink-muted")), style.Margin(4, 0, 0, 0))
		// An album not out yet leads with its release and the actions that
		// answer it; Apple's badges and note follow.
		note := func(top float32) {
			if m.album.Explicit || len(kit.TraitLabels(m.album.Traits)) > 0 {
				ui.Row().Key("badges").Style(style.Margin(top, 0, 0, 0)).Children(func() {
					kit.Badges(kit.BadgesOpts{Explicit: m.album.Explicit, Traits: m.album.Traits})
				})
			}
			if m.lede != "" && !compact {
				theme.Text(m.lede, "sub").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(500), style.Margin(12, 0, 0, 0))
			}
		}
		actions := func(top float32) {
			ui.Row().Key("actions").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center), style.Margin(top, 0, 0, 0)).Children(func() {
				a.actions(m, account, band)
			})
		}
		if release {
			ui.Column().Key("status").Role(ui.RoleGroup).Label(i18n.T("Release")).Style(style.Margin(16, 0, 0, 0)).Children(func() {
				a.releaseStatus(m, now, account)
			})
			if withActions {
				actions(max(actionsTop-4, 12))
			}
			note(16)
			return
		}
		note(8)
		if status := a.status(m); status != nil {
			ui.Column().Key("status").Style(style.Margin(16, 0, 0, 0)).Children(status)
		}
		if withActions {
			actions(actionsTop)
		}
	})
}

// byline is the artist: from the catalogue page (every credited artist), else
// the album's own, else a link to its first artist when it knows one, else the
// name. One artist is a link, several a chooser, none the text (kit.ArtistLinks);
// the artist page opens only where it exists.
func (a *album) byline(m *model, k *colours) {
	ink := theme.C("ink")
	if k != nil && k.accent {
		// The artist is the record's link out, in the cover's accent.
		ink = theme.C("play-ink")
	}
	opts := kit.ArtistLinksOpts{Open: a.env.ArtistOpener()}
	artists := m.album.Artists
	switch {
	case m.page != nil:
		// The catalogue page names every credited artist; a compilation
		// under "Various Artists" has none, and is text.
		artists = m.page.Artists
	case len(artists) == 0 && m.album.ArtistID != "":
		artists = []services.Artist{{ID: m.album.ArtistID, Name: m.album.Artist}}
	}
	kit.ArtistLinks(artists, m.album.Artist, ink, opts)
}

// status is how much of the record the library holds; nil when it holds it
// all (an album not out yet has its releaseStatus instead).
func (a *album) status(m *model) func() {
	if m.share == nil {
		return nil
	}
	return func() { a.libraryShare(m) }
}

// releaseStatus is an album not out yet's lead: its release as the page's
// biggest line after the title (the time left to the minute, or the year when
// Apple gives no day), under it the day in full with what the account has
// done about it ("Pre-added", "Reminder set"), and where the album has just
// come out, that it is, while the songs are fetched.
func (a *album) releaseStatus(m *model, now time.Time, account bool) {
	// The countdown follows the clock; the rest of the page is made for its
	// structure.
	var lead, line func() string
	switch {
	case m.justOut:
		lead = func() string { return i18n.T("Out now") }
		line = func() string { return fullReleaseDate(m.album.ReleaseAt) }
	case m.album.ReleaseAt == 0:
		// Apple gave only a year: no countdown to give.
		lead = func() string {
			return i18n.T("Out {releaseDate}", "releaseDate", i18n.FormatISODate(m.album.ReleaseDate, i18n.DateLong))
		}
		line = func() string { return i18n.T("The day hasn't been announced yet") }
	default:
		lead = func() string {
			left := time.UnixMilli(m.album.ReleaseAt).Sub(a.nowOf())
			return i18n.T("Out in {timeLeft}", "timeLeft", i18n.FormatTimeLeft(left))
		}
		line = func() string { return fullReleaseDate(m.album.ReleaseAt) }
	}
	// What the account has done about it follows the library and the
	// reminders.
	parts := func() string {
		out := []string{line()}
		switch {
		case m.justOut:
			out = append(out, i18n.T("Updating the songs"))
		default:
			if account && a.env.ItemStates.InLibrary(kit.StateAlbums, kit.StateOfAlbum(m.album)) {
				out = append(out, i18n.T("Pre-added"))
			}
			if kit.Reminded(a.env.Queries, a.env.Core, m.album) {
				out = append(out, i18n.T("Reminder set"))
			}
		}
		return i18n.Meta(out...)
	}
	theme.Text(lead, "title").Style(style.TextColor(theme.C("ink")))
	theme.Text(parts, "sub").Style(style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0))
}

// libraryShare is "3 of 13 songs in your library · Show complete album".
func (a *album) libraryShare(m *model) {
	sub := theme.Current().Type["sub"]
	ui.RichText(func() {
		ui.Text(libraryShareText(*m.share) + " · ").Key("share")
		ui.Link(i18n.T("Show complete album"), "/album/"+m.album.CatalogID).Key("complete").Style(style.TextColor(theme.C("ink")), style.Underline(true))
	}).Style(style.FontSize(sub.Size), style.TextColor(theme.C("ink")))
}

// actions are the head's buttons: Play (and Shuffle), the library button,
// ratings and the album's menu. An album not out yet plays the songs out
// now (the disc), offers Pre-add to a signed-in account and Remind me where
// the platform can; the first of Play, Pre-add and Remind me that applies
// leads, and only without a Play disc is it ink-filled. band is the band the
// head sits on: a right-click on it (the cover, the title) opens the album's
// menu, as its button does.
func (a *album) actions(m *model, account bool, band ui.Element) {
	al := m.album
	item := kit.StateOfAlbum(al)
	from := services.PlayFrom{Kind: "album", ID: al.ID}
	if m.upcoming {
		disc := m.songsOut > 0
		if disc {
			keepfocus.Mark(kit.PlayButtons(kit.PlayButtonsOpts{PlayLabel: m.playOutLabel(), OnPlay: func() { a.env.Queue.PlaySongs(a.songsNow(), 0, from) }}), "album.play")
		}
		if account {
			a.env.ItemStates.LibraryButtonWith(kit.StateAlbums, item, al.Name, kit.LibraryOpts{
				AddLabel: i18n.T("Pre-add"), DoneLabel: i18n.T("Pre-added"), Lead: !disc,
			})
		}
		kit.RemindButton(a.env.Queries, a.env.Core, al, !disc && !account)
	} else {
		keepfocus.Mark(kit.PlayButtons(kit.PlayButtonsOpts{
			Label: al.Name, Shuffle: true, Disabled: m.songsOut == 0,
			OnPlay:    func() { a.env.Queue.PlaySongs(a.songsNow(), 0, from) },
			OnShuffle: func() { a.env.Queue.ShuffleSongs(a.songsNow(), from) },
		}), "album.play")
		a.env.ItemStates.LibraryButton(kit.StateAlbums, item, al.Name, "")
	}
	a.env.ItemStates.RatingButtons(kit.StateAlbums, item, al.Name)
	a.menus.Trigger(band, kit.ActionTarget{Item: kit.AlbumItem(al), Name: al.Name}, kit.TriggerOpts{Header: true})
}

// songs is the track list: the number column is the track, the Artist column
// only for compilations; a double-click or Enter plays the album from that
// row.
func (a *album) songs(m *model, highlight string, now time.Time, restricted bool) {
	// The songs follow the query; the rest of the list is made for the
	// page's structure.
	cur := a.current(m)
	at := func(i int) *services.Song {
		if l := cur().list; i >= 0 && i < len(l) {
			return &l[i]
		}
		return nil
	}
	count := func() int { return len(cur().list) }
	subline := m.subline(now, restricted)
	// The base links the album's artist only: its songs' own album and
	// "added by" are not links here.
	o := a.env.TrackOpts(a.trackMenus, restricted)
	o.OpenAlbum, o.OpenProfile = nil, nil
	o.Label = i18n.T("Songs on {albumName}", "albumName", m.album.Name)
	o.Columns = kit.TrackColumns{Artist: m.compilation}
	o.Discs = !m.mixed
	o.HideUploadMark = m.uploads == len(m.list)
	o.Highlight = highlight
	o.Popular = func() map[string]bool { return cur().popular }
	o.Subline = func(s *services.Song) string { return subline(*s) }
	o.Container = &kit.ActionContainer{Kind: "album", ID: m.album.ID}
	// An album not out yet has no lengths to give: no row of dashes.
	o.BlankDuration = m.upcoming || m.justOut
	o.Pane = a.pane
	o.OnPlay = func(i int) { a.env.Queue.PlaySongs(cur().list, i, services.PlayFrom{Kind: "album", ID: m.album.ID}) }
	// The heading before a song: its group's on an album not out yet, else
	// (or after it) a classical album's work.
	group := m.groupHeading(now)
	var work func(s, prev *services.Song) string
	if m.classical {
		composers := m.composers
		o.Title = func(s *services.Song) string { return movementTitle(*s) }
		work = func(s, prev *services.Song) string { return workHeading(*s, prev, composers) }
	}
	if group != nil || work != nil {
		o.Heading = func(s, prev *services.Song) string {
			if s == nil {
				return ""
			}
			var g, w string
			if group != nil {
				g = group(s, prev)
			}
			if work != nil {
				// Under a group's heading the work starts over, even when it
				// continues the last group's: its name is said again beside
				// the group's.
				p := prev
				if g != "" {
					p = nil
				}
				w = work(s, p)
			}
			switch {
			case g != "" && w != "":
				return i18n.Meta(g, w)
			case g != "":
				return g
			}
			return w
		}
	}
	a.list = listView{count: len(m.list), at: at}
	kit.TrackList(&a.tracks, count, at, o)
}

// discIndex is the multi-disc album's discs, each with its catalogue line
// ("Disc 2 · 14 songs, 58 min"). Choosing one moves to its first song in the
// list, keyboard focus included.
func (a *album) discIndex(m *model) {
	tk := theme.Current()
	ui.Column().Style(style.Margin(0, -8, 0, -8), style.Gap(2)).Role(ui.RoleList).Label(i18n.T("Discs")).Children(func() {
		for _, d := range m.discs {
			count := i18n.CatalogueLine("", "", d.songs, d.durationMs)
			name := i18n.T("Disc {disc}", "disc", d.number)
			// A list holds items: the button is the item's only child.
			ui.Column().Key("item-" + strconv.Itoa(d.number)).Style(style.Width(style.Fill)).Role(ui.RoleListItem).Children(func() {
				btn := ui.ButtonBase().Key("disc-"+strconv.Itoa(d.number)).Style(
					style.Height(32), style.Width(style.Fill), style.Padding(0, 8, 0, 8), style.Radius(tk.Radius["md"]),
					style.Hover(style.Background(theme.C("ink").Alpha(0.06))),
				).Label(i18n.Meta(name, count))
				btn.OnClick(func() {
					if a.list.at != nil {
						// The disc's heading sits 16 DIPs from the pane's top.
						a.tracks.ScrollToBlock(d.first, 16)
					}
				})
				btn.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center)).Children(func() {
						theme.Text(name, "sub").Style(style.FontWeight(500), style.TextColor(theme.C("ink")), style.Shrink(0), style.SingleLine(true))
						theme.Text("\u00a0· "+count, "sub").Style(style.TextColor(theme.C("ink-muted")), style.Shrink(1), style.MinWidth(0), style.SingleLine(true))
					})
				})
			})
		}
	})
}

// finePrint is the record's facts in meta type, each
// a muted name over its entry, then the ℗ line, which names itself. The
// entries and the ℗ line are one selection (the label, the day, the writers,
// the rights); the names are not (docs/design.md, "Selectable text").
func (a *album) finePrint(m *model) {
	ui.Column().Style(style.Width(style.Fill)).Selectable().Children(func() {
		if len(m.facts) > 0 {
			ui.Column().Key("facts").Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
				for _, f := range m.facts {
					ui.Column().Key(f.label).Style(style.Width(style.Fill)).Children(func() {
						theme.Text(f.label, "meta").Style(style.TextColor(theme.C("ink-muted"))).Unselectable()
						theme.Text(f.value, "meta").Style(style.TextColor(theme.C("ink")))
					})
				}
			})
		}
		if m.rights != "" {
			e := theme.Text(m.rights, "meta").Style(style.TextColor(theme.C("ink-muted")))
			if len(m.facts) > 0 {
				e.Style(style.Margin(12, 0, 0, 0))
			}
		}
	})
}

// songsNow is the album's songs as the last query gave them, for a handler.
func (a *album) songsNow() []services.Song {
	if m := a.view.Peek().m; m != nil {
		return m.list
	}
	return nil
}

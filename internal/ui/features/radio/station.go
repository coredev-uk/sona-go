package radio

import (
	"math"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The station page's geometry, in DIPs: the station's identity in a column of
// its own beside the page's lists once the content is stationSplit wide, over
// them below that. The lists take the rest of the width up to listsMax; past
// that the two columns stay together at the page's left edge. The identity's
// cover has two size classes, chosen by the content's width (identitySize), so
// Go serves exact boxes of a few sizes, not one per window width.
const (
	stationSplit = 800
	identityW    = 264 // the identity's column and cover
	identityWide = 320 // ... from identityWideAt of content
	// identityWideAt is the content width from which the identity takes the
	// larger class.
	identityWideAt = 1500
	identityGap    = 48
	listsMax       = 1100
	whenW          = 96 // the time column of the schedule
	railCol        = 28 // the timeline's rail
	slotArt        = 48
	slotPad        = 12
)

// identitySize is the width of the station identity's column, and its cover's
// edge, in a content area content DIPs wide: 264, 320 from 1500.
func identitySize(content float32) float32 {
	if content >= identityWideAt {
		return identityWide
	}
	return identityW
}

// stationPage is the station page's state: its scroll container, the identity's
// menu and the moment its schedule is read against.
type stationPage struct {
	kit.PageFrame
	menus *kit.ActionMenus
	clock *ui.Signal[int64]
}

// split is true when the identity stands beside the lists. It is followed.
func (pg *stationPage) split() bool {
	if pg.Width() <= 0 {
		return true // the first frame; the next one knows the width
	}
	return pg.Inner() >= stationSplit
}

// identityW is the width of the identity's column at the last frame's width.
// It is followed.
func (pg *stationPage) identityW() float32 { return identitySize(pg.Inner()) }

// stationFace is which face the station page shows.
type stationFace int

const (
	stationWaiting stationFace = iota
	stationErrored
	stationReady
)

// stationView is StationPage: what a station is and who runs it, play, and
// for a live station the schedule from the programme on air. A station Sona
// cannot play says why where the play control would be.
func (r *radio) stationView(rt *ui.Route) {
	pg := &r.stationPg
	id := rt.Param("id")
	kit.MenusIn(&pg.menus, r.env.Actions, nil)
	pg.clock = r.newClock()
	res := ui.NewMemoFunc(func() store.Result[services.StationDetail] { return r.station(id) }, nil)
	face := ui.NewMemo(func() stationFace {
		switch r := res.Get(); {
		case r.Err != nil && !r.HasData:
			return stationErrored
		case !r.HasData:
			return stationWaiting
		}
		return stationReady
	})
	// The station's data, told by what it holds: a refetch that brings the same
	// does not make the page anew.
	detail := ui.NewMemoFunc(func() services.StationDetail { return res.Get().Data }, func(a, b services.StationDetail) bool { return reflect.DeepEqual(a, b) })
	split := ui.NewMemo(pg.split)
	// Whether a programme is still to come: the schedule is left out once the
	// last one has ended.
	alive := ui.NewMemo(func() bool {
		now := pg.clock.Get()
		for _, p := range programmes(detail.Get().Schedule) {
			if p.endMs > now {
				return true
			}
		}
		return false
	})
	pg.Scroll(kit.Const(id), func(*kit.Pane, func() float32) {
		ui.DynamicOn(face.Get, func(f stationFace) {
			switch f {
			case stationErrored:
				kit.QueryError(r.env.Queries, i18n.T("Couldn't load this station"), res.Get, kit.StationKey(id))
			case stationWaiting:
				ui.DynamicOn(split.Get, func(sp bool) { stationSkeleton(sp, ui.Untrack(pg.identityW)) })
			default:
				ui.Dynamic(func() { r.stationBody(detail.Get(), split.Get(), alive.Get()) })
			}
		})
		pg.menus.Popup()
	})
}

// stationSkeleton is the page's frame while the station loads: the identity's
// cover and lines, and the first slots of the timeline. column is the
// identity column's width when it stands beside the lists.
func stationSkeleton(split bool, column float32) {
	tk := theme.Current()
	hover := theme.C("hover")
	bar := func(w, h float32, top float32) {
		kit.Bar(w, h).Style(s.Margin(top, 0, 0, 0))
	}
	identity := func() {
		size := column
		if !split {
			size = 112
		}
		kit.Bar(size, size)
	}
	lines := func() {
		bar(200, 32, 0)
		bar(136, 14, 12)
		bar(96, 12, 12)
		ui.Box().Style(s.Width(40), s.Height(40), s.Margin(20, 0, 0, 0), s.Radius(tk.Radius["full"]), s.Background(hover))
	}
	slots := func() {
		bar(80, 16, 0)
		for i := range 3 {
			ui.Row().Key(i).Style(s.Width(s.Fill), s.Margin(12, 0, 0, 0), s.Align(s.Center)).Children(func() {
				kit.Bar(whenW+railCol, 14)
				ui.Box().Style(s.Width(s.Fill), s.Height(72), s.Radius(tk.Radius["md"]), s.Background(hover))
			})
		}
	}
	root := ui.Box().Key("loading").Style(s.Width(s.Fill))
	if split {
		root.Style(s.Direction(s.Horizontal), s.Gap(identityGap), s.Align(s.Start))
	} else {
		root.Style(s.Direction(s.Vertical), s.Gap(32))
	}
	root.Role(ui.RoleStatus).Label(i18n.T("Loading"))
	root.Children(func() {
		if split {
			ui.Column().Key("identity").Style(s.Width(column), s.NoShrink(true)).Children(func() {
				identity()
				ui.Column().Key("lines").Style(s.Margin(20, 0, 0, 0)).Children(lines)
			})
		} else {
			ui.Row().Key("identity").Style(s.Gap(20), s.Align(s.End)).Children(func() {
				identity()
				ui.Column().Key("lines").Children(lines)
			})
		}
		ui.Column().Key("slots").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxWidth(listsMax)).Children(slots)
	})
}

// link is a link of the page to another, only to a page that is registered;
// plain text where it is not.
func (r *radio) link(label, path string, ink s.Color) {
	if r.env.Routed(path) {
		ui.Link(label, path).Style(s.TextColor(ink))
		return
	}
	ui.Text(label).Style(s.TextColor(ink))
}

// stationBody is the station: its identity, the note of a station Sona can't
// play, a broadcaster's "On air", a live station's schedule and a track
// station's first songs. alive says a programme of the schedule is still to
// come.
func (r *radio) stationBody(d services.StationDetail, split, alive bool) {
	pg := &r.stationPg
	st := d.Station
	lists := func() {
		first := true
		if !st.Playable {
			r.unplayable(st)
		}
		if st.Kind == services.StationBroadcast && st.Playable {
			r.broadcaster(st, !first)
			first = false
		}
		if len(d.Schedule) > 0 && alive {
			r.schedule(st, d.Schedule, !first)
			first = false
		}
		if len(d.Upcoming) > 0 {
			r.upcoming(d.Upcoming, !first)
		}
	}
	if !split {
		head := ui.Column().Key("identity").Style(s.Margin(0, 0, 32, 0))
		head.Children(func() { r.identity(head, d, false) })
		ui.Column().Key("lists").Children(lists)
		return
	}
	ui.Row().Key("page").Style(s.Width(s.Fill), s.Gap(identityGap), s.Align(s.Start)).Children(func() {
		// The identity stays in view while a long schedule scrolls.
		head := ui.Column().Key("identity").Style(s.Width(pg.identityW), s.NoShrink(true), s.Position(s.Sticky), s.Top(16))
		head.Children(func() { r.identity(head, d, true) })
		ui.Column().Key("lists").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MaxWidth(listsMax)).Children(lists)
	})
}

// identity is what the station is: its cover, name, who runs it, the
// catalogue line, notes and the play control with its menu. Beside the lists
// (side) the cover leads a column as wide as the identity's; stacked it is a
// small cover beside the lines. head is the element around it: a right-click
// on the cover or the name opens the station's menu.
func (r *radio) identity(head ui.Element, d services.StationDetail, side bool) {
	pg := &r.stationPg
	tk := theme.Current()
	st := d.Station
	var byline func()
	switch {
	case d.Seed != nil:
		byline = func() { r.seedLine(*d.Seed) }
	case st.ShowID != "":
		path := "/curator/" + url.PathEscape(st.ShowID)
		byline = func() { r.link(st.ShowName, path, theme.C("ink")) }
	case st.HostName != "":
		byline = func() { ui.Text(st.HostName).Style(s.TextColor(theme.C("ink"))) }
	case st.Tagline != "":
		byline = func() { ui.Text(st.Tagline).Style(s.TextColor(theme.C("ink"))) }
	}
	cover := func(size float32) {
		if d.Header.Motion != "" {
			kit.MotionCover(r.env.Motion, r.env.Art, st.Art.Large, d.Header.Motion, size, kit.MotionOpts{VideoSize: identityWide})
			return
		}
		kit.Artwork(r.env.Art, st.Art.Large, size, kit.ArtOpts{Edge: true})
	}
	lines := func() {
		theme.Text(st.Name, "display").Style(s.TextColor(theme.C("ink")), s.MaxLines(3)).Role(ui.RoleHeading).Level(1)
		if byline != nil {
			ui.Row().Key("byline").Style(s.Margin(8, 0, 0, 0), s.MinWidth(0), s.TextColor(theme.C("ink")), s.FontSize(tk.Type["heading"].Size), s.FontWeight(s.Weight(500))).Children(byline)
		}
		theme.Text(stationLine(st), "meta").Style(s.TextColor(theme.C("ink-muted")), s.Margin(4, 0, 0, 0))
		if st.Notes != "" {
			theme.Text(st.Notes, "sub").Style(s.TextColor(theme.C("ink-muted")), s.MaxLines(5), s.Margin(12, 0, 0, 0))
		}
		ui.Row().Key("actions").Style(s.Wrap(true), s.Gap(8), s.Align(s.Center), s.Margin(20, 0, 0, 0)).Children(func() {
			// Playing takes the listed songs; the page then lists the ones
			// after them.
			kit.PlayButtons(kit.PlayButtonsOpts{Label: st.Name, Disabled: !st.Playable, OnPlay: func() {
				r.playStation(st.ID, func(started bool) {
					if started {
						r.env.Queries.Invalidate(kit.StationKey(st.ID))
					}
				})
			}})
			pg.menus.Trigger(head, kit.ActionTarget{Item: kit.StationItem(st), Name: st.Name}, kit.TriggerOpts{Header: true})
		})
	}
	if side {
		// The cover has two size classes: it is made anew as the width crosses
		// from one to the other.
		ui.DynamicOn(pg.identityW, cover)
		ui.Column().Key("lines").Style(s.Margin(20, 0, 0, 0)).Children(lines)
		return
	}
	ui.Row().Key("row").Style(s.Width(s.Fill), s.Gap(20), s.Align(s.End)).Children(func() {
		cover(112)
		ui.Column().Key("lines").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(lines)
	})
}

// unplayable is the dashed note of a station Sona cannot play, which says why
// where the play control would be.
func (r *radio) unplayable(st services.Station) {
	tk := theme.Current()
	ui.Row().Key("note").Style(s.MaxWidth(textMax), s.Margin(0, 0, 32, 0), s.Gap(12), s.Align(s.Start), s.Padding(14, 16), s.Radius(tk.Radius["lg"]), s.BorderWidth(1), s.BorderColor(theme.C("control-line")), s.BorderStyle(s.Dashed)).Role(ui.RoleGroup).Label(i18n.T("Sona can't play this station")).Children(func() {
		ui.Icon(theme.Icon("circle-slash")).Style(s.FontSize(16), s.TextColor(theme.C("ink-muted")), s.Margin(2, 0, 0, 0), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			theme.Text(i18n.T("Sona can't play this station"), "label").Style(s.TextColor(theme.C("ink")))
			theme.Text(kit.StationUnavailableText(st.Unavailable), "sub").Style(s.TextColor(theme.C("ink-muted")), s.Margin(2, 0, 0, 0))
		})
	})
}

// section is a block of the page's lists: a group named by its heading, with
// a rule across the column above it when it is not the first.
func (r *radio) section(key, title string, ruled bool, body func()) {
	col := ui.Column().Key(key).Role(ui.RoleGroup).Label(title)
	if ruled {
		col.Style(s.Margin(40, 0, 0, 0), s.Padding(20, 0, 0, 0))
	}
	col.Children(func() {
		if ruled {
			ui.Box().Key("rule").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(1), s.Background(theme.C("line")))
		}
		theme.Text(title, "heading").Style(s.TextColor(theme.C("ink")), s.Margin(0, 0, 12, 0)).Role(ui.RoleHeading).Level(2)
		body()
	})
}

// broadcaster is a local broadcaster's "On air": it has no schedule, so the
// page (reached by a link; the station's tile plays it instead) says what it
// has on air while it plays, and what is known of it.
func (r *radio) broadcaster(st services.Station, ruled bool) {
	r.section("on-air", i18n.T("On Air"), ruled, func() {
		// A few texts: made anew as the playback changes.
		ui.Dynamic(func() {
			pb := r.env.Play.State()
			tuned := pb.Current != nil && pb.Current.ID == st.ID
			switch {
			case tuned && pb.OnAir != nil:
				theme.Text(kit.OnAirLine(*pb.OnAir), "ui").Style(s.TextColor(theme.C("ink")))
			case tuned:
				theme.Text(i18n.T("This station isn't naming what it is playing."), "sub").Style(s.TextColor(theme.C("ink-muted")))
			default:
				theme.Text(i18n.T("Play the station to see what is on air."), "sub").Style(s.TextColor(theme.C("ink-muted")))
			}
			if tuned && pb.Broadcaster != nil {
				info := pb.Broadcaster
				if meta := i18n.Meta(info.Genre, info.Location); meta != "" {
					theme.Text(meta, "sub").Style(s.TextColor(theme.C("ink-muted")), s.Margin(4, 0, 0, 0))
				}
				if info.Description != "" {
					theme.Text(info.Description, "sub").Style(s.TextColor(theme.C("ink-muted")), s.Margin(8, 0, 0, 0))
				}
			}
		})
	})
}

// upcoming is the songs a track station plays first, in order: the batch Go
// holds for it, so pressing Play starts with exactly these.
func (r *radio) upcoming(songs []services.Song, ruled bool) {
	tk := theme.Current()
	title := i18n.T("Plays First")
	r.section("upcoming", title, ruled, func() {
		ui.Column().Key("songs").Role(ui.RoleList).Label(title).Children(func() {
			for i, song := range songs {
				ui.Row().Key(i).Style(s.Height(tk.Metric["track-row"]), s.Padding(0, 8, 0, 8), s.Gap(16), s.Align(s.Center), s.Radius(tk.Radius["md"])).
					Role(ui.RoleListItem).Children(func() {
					kit.Artwork(r.env.Art, song.Art.Small, tk.Metric["track-art"], kit.ArtOpts{})
					ui.Column().Key("names").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
						ink, muted := theme.C("ink"), theme.C("ink-muted")
						if song.AlbumID != "" {
							r.songLink(song.Name, "/album/"+url.PathEscape(song.AlbumID)+"?song="+url.QueryEscape(song.ID), "ui", ink)
						} else {
							theme.Text(song.Name, "ui").Style(s.TextColor(ink), s.SingleLine(true))
						}
						// AlignSelf on what ArtistLinks returns: with several artists it is a
						// button, which stretched across the column would centre its text.
						kit.ArtistLinks(func() []services.Artist { return r.env.SongArtists.OfSong(song) }, song.Artist, muted, kit.ArtistLinksOpts{
							Open:  r.env.ArtistOpener(),
							Style: func(e ui.Element) { theme.StyleText(e, "sub").Style(s.SingleLine(true)) },
						}).Style(s.AlignSelf(s.Start))
					})
					ui.Row().Key("album").Style(s.Grow(0.8), s.Basis(0), s.MinWidth(0)).Children(func() {
						if song.AlbumID != "" {
							r.songLink(song.Album, "/album/"+url.PathEscape(song.AlbumID), "sub", theme.C("ink-muted"))
						} else {
							theme.Text(song.Album, "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start))
						}
					})
					theme.Text(i18n.FormatDuration(time.Duration(song.DurationMs)*time.Millisecond), "meta").Style(s.TextColor(theme.C("ink-muted")), s.NoShrink(true))
				})
			}
		})
	})
}

// slotItem is one programme of the timeline at the moment now.
type slotItem struct {
	p           programme
	now         int64
	counts      bool
	first, last bool
}

// schedule is the live schedule as a vertical timeline: each programme that
// has not ended is a box on a rail, its start time beside it; the one on air
// has the rail inked up to how far through it is, with a marker there (amber
// only while Sona is playing this station).
func (r *radio) schedule(st services.Station, events []services.StationEvent, ruled bool) {
	pg := &r.stationPg
	now := pg.clock
	pb := r.env.Play
	tuned := ui.NewMemo(func() bool {
		s := pb.State()
		playing := s.State == "playing" || s.State == "loading"
		return s.Current != nil && s.Current.ID == st.ID && playing
	})
	all := programmes(events)
	rows := ui.NewMemoFunc(func() []slotItem {
		n := now.Get()
		var live []programme
		for _, p := range all {
			if p.endMs > n {
				live = append(live, p)
			}
		}
		// Nothing to count down to when the station's own hours run to the end
		// of its schedule.
		_, counts := onAirSpan(st.Name, events, n)
		out := make([]slotItem, len(live))
		for i, p := range live {
			out[i] = slotItem{p: p, now: n, counts: counts, first: i == 0, last: i == len(live)-1}
		}
		return out
	}, nil)
	title := i18n.T("Schedule")
	r.section("schedule", title, ruled, func() {
		ui.Column().Key("slots").Role(ui.RoleList).Label(title).Children(func() {
			ui.For(rows, func(it slotItem) string {
				return it.p.event.ID + "@" + time.UnixMilli(it.p.startMs).String()
			}, func(it slotItem) { r.slot(st, it, tuned) })
		})
	})
}

// slot is one programme of the timeline.
func (r *radio) slot(st services.Station, it slotItem, tuned *ui.Memo[bool]) {
	tk := theme.Current()
	p, now := it.p, it.now
	cur := p.onAir(now)
	named := !same(p.event.Title, st.Name)
	row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Start)).Role(ui.RoleListItem)
	row.Children(func() {
		ui.Column().Key("when").Style(s.Width(whenW), s.NoShrink(true), s.Padding(slotPad-1, 0, 0, 0)).Children(func() {
			at := theme.Figures(startLabel(p.event, now), "sub").Style(s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
			if cur {
				at.Style(s.TextColor(theme.C("ink")), s.FontWeight(s.Weight(600)))
				theme.Text(i18n.T("On air"), "meta").Style(s.TextColor(theme.C("ink-muted")), s.Margin(2, 0, 0, 0))
			}
		})
		r.rail(p, now, tuned, cur, it.first, it.last)

		block := ui.Row().Key("block").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Margin(0, 0, 8, 0), s.Padding(slotPad, 14), s.Gap(14), s.Align(s.Start), s.Radius(tk.Radius["md"]))
		switch {
		case cur:
			block.Style(s.Background(theme.C("active")))
		case named:
			block.Style(s.Background(theme.C("hover")))
		default:
			block.Style(s.BorderWidth(1), s.BorderColor(theme.C("line")))
		}
		block.Children(func() {
			art := p.event.Art.Small
			if art == "" {
				art = st.Art.Small
			}
			kit.Artwork(r.env.Art, art, slotArt, kit.ArtOpts{Edge: true})
			ui.Column().Key("what").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				theme.Text(p.event.Title, "label").Style(s.TextColor(func() s.Color {
					if cur && tuned.Get() {
						return theme.C("play-ink")
					}
					return theme.C("ink")
				}))
				if p.event.Description != "" {
					theme.Text(p.event.Description, "sub").Style(s.TextColor(theme.C("ink-muted")), s.MaxLines(2), s.MaxWidth(textMax), s.Margin(2, 0, 0, 0))
				}
				if cur && it.counts {
					left := i18n.FormatRunningTime(time.Duration(max(60_000, p.endMs-now)) * time.Millisecond)
					theme.Figures(i18n.T("{left} left", "left", left), "meta").Style(s.TextColor(theme.C("ink-muted")), s.Margin(6, 0, 0, 0))
				}
			})
		})
	})
}

// rail is the timeline's line beside a programme: a hairline with a dot at the
// programme's start; for the one on air the line is inked to the moment now
// falls at in the programme and a larger dot marks it, and the rail reads as
// the programme's progress.
func (r *radio) rail(p programme, now int64, tuned *ui.Memo[bool], cur, first, last bool) {
	e := ui.Box().Key("rail").Style(s.Width(railCol), s.NoShrink(true), s.AlignSelf(s.Stretch))
	line, faint, ground := theme.C("line"), theme.C("control-line"), theme.C("ground")
	progress := progressOf(p.span, now)
	if cur {
		pct := float64(int(progress*100 + 0.5))
		e.Role(ui.RoleProgress).Label(i18n.T("Time through this programme")).Range(0, 100, pct).Value(i18n.T("{left} left", "left",
			i18n.FormatRunningTime(time.Duration(max(60_000, p.endMs-now))*time.Millisecond)))
	}
	e.Draw(func(pt *ui.Painter, rc ui.Rect) {
		mark := theme.C("ink")
		if tuned.Peek() {
			mark = theme.C("play")
		}
		x := float32(math.Round(float64(rc.X + rc.W/2)))
		top := rc.Y + slotPad + 10 // the dot: level with the first line of the title
		from, to := rc.Y, rc.Y+rc.H
		if first {
			from = top
		}
		if last {
			to = top
		}
		pt.Fill(ui.Rect{X: x, Y: from, W: 1, H: to - from}, line, 0)
		dot := func(y, d float32, col s.Color) {
			pt.Fill(ui.Rect{X: x + 0.5 - d/2, Y: y - d/2, W: d, H: d}, col, d/2)
		}
		nowY := top
		if cur {
			// The rail is inked from the top of the programme to now.
			nowY = top + float32(progress)*(rc.H-8-(top-rc.Y))
			pt.Fill(ui.Rect{X: x - 0.5, Y: from, W: 2, H: nowY - from}, mark, 0)
		}
		// Where the programme began: a hollow dot.
		dot(top, 9, ground)
		dot(top, 7, faint)
		dot(top, 3, ground)
		if cur {
			dot(nowY, 13, ground)
			dot(nowY, 11, mark)
		}
	})
	if cur {
		ui.Effect(func() {
			tuned.Get()
			e.Repaint()
		})
	}
}

// songLink is a one-line link in a row's text, to a page that exists; plain
// text where it does not.
func (r *radio) songLink(label, path, style string, ink s.Color) {
	t := theme.Current().Type[style]
	if r.env.Routed(path) {
		ui.Link(label, path).Key(path).Style(s.FontSize(t.Size), s.FixedLineHeight(t.LineHeight), s.TextColor(ink), s.SingleLine(true))
		return
	}
	theme.Text(label, style).Style(s.TextColor(ink), s.SingleLine(true))
}

// seedLine is what a track station was made from, as the header's byline:
// "Music like Song by Artist", the song, album and artist linking to their
// pages. The message's words and their order are the language's; its <0>…</0>
// marks the muted parts and the name and the artist are put in where it names
// them.
func (r *radio) seedLine(seed services.StationSeed) {
	const nameMark, byMark = "\ue000", "\ue001"
	var msg string
	switch {
	case seed.Subtitle != "" && seed.Only:
		msg = i18n.T("<0>Only songs by </0>{name}<1> by </1>{by}", "name", nameMark, "by", byMark)
	case seed.Subtitle != "":
		msg = i18n.T("<0>Music like </0>{name}<1> by </1>{by}", "name", nameMark, "by", byMark)
	case seed.Only:
		msg = i18n.T("<0>Only songs by </0>{name}", "name", nameMark)
	default:
		msg = i18n.T("<0>Music like </0>{name}", "name", nameMark)
	}
	page := "/artist/"
	switch seed.Kind {
	case services.SeedSong:
		page = "/song/"
	case services.SeedAlbum:
		page = "/album/"
	}
	ink, muted := theme.C("ink"), theme.C("ink-muted")
	artists := seed.Artists
	if len(artists) == 0 && seed.ArtistID != "" {
		artists = []services.Artist{{ID: seed.ArtistID, Name: seed.Subtitle}}
	}
	// Several artists are a button that opens a menu of them, which text
	// cannot hold: the line is then a row of its parts, wrapping between them.
	line := func(children func()) ui.Element { return ui.RichText(children) }
	if open := r.env.ArtistOpener(); open != nil && len(artists) > 1 {
		line = func(children func()) ui.Element {
			return ui.Row().Style(s.Wrap(true), s.Align(s.Center)).Children(children)
		}
	}
	line(func() {
		for _, part := range seedParts(msg) {
			switch part.mark {
			case nameMark:
				r.link(seed.Name, page+url.PathEscape(seed.ID), ink)
			case byMark:
				if len(artists) > 1 && r.env.ArtistOpener() != nil {
					kit.ArtistLinks(artists, seed.Subtitle, ink, kit.ArtistLinksOpts{Open: r.env.ArtistOpener()})
				} else if seed.ArtistID != "" {
					r.link(seed.Subtitle, "/artist/"+url.PathEscape(seed.ArtistID), ink)
				} else {
					ui.Text(seed.Subtitle).Style(s.TextColor(ink))
				}
			default:
				colour := ink
				if part.muted {
					colour = muted
				}
				ui.Text(part.text).Style(s.TextColor(colour))
			}
		}
	})
}

// part is a piece of a seed line's message: text (muted inside <N>…</N>), or
// the place of the name or of the artist.
type part struct {
	text  string
	muted bool
	mark  string
}

var seedTokens = regexp.MustCompile("</?[0-9]+>|[\ue000\ue001]")

// seedParts splits a seed line's message into its parts, in the message's
// order.
func seedParts(msg string) []part {
	var out []part
	muted := false
	last := 0
	add := func(to int) {
		if to > last {
			out = append(out, part{text: msg[last:to], muted: muted})
		}
	}
	for _, at := range seedTokens.FindAllStringIndex(msg, -1) {
		add(at[0])
		switch tok := msg[at[0]:at[1]]; {
		case tok == "\ue000" || tok == "\ue001":
			out = append(out, part{mark: tok})
		case strings.HasPrefix(tok, "</"):
			muted = false
		default:
			muted = true
		}
		last = at[1]
	}
	add(len(msg))
	return out
}

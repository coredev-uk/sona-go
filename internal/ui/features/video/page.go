package video

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/devstate"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The page's geometry in DIPs.
const (
	padTop    = 24
	padBottom = 48
	narrow    = 960
	// The stage is as wide as the content and as high as the 16:9 picture at
	// that width, up to stageFrac of what the window shows between its bars
	// (never under stageMinH or over stageMaxH high); past that the picture
	// keeps its shape and sits centred in it.
	stageFrac = 0.6
	stageMinH = 360
	stageMaxH = 640
	// stageSliver is the most matte, both sides together, worth a cinema
	// screen: less than this and the picture fills the column instead.
	stageSliver = 16
	// pictureAspect is the video still's shape.
	pictureAspect = 16.0 / 9
	// stackBelow is the content width under which the actions go under the
	// title block instead of beside it.
	stackBelow = 720
	// tileMin is the smallest tile of the shelves of videos.
	tileMin = 296
)

// Format badges: technical names, the same in every language.
const (
	format4K  = "4K"
	formatHDR = "HDR"
)

// yearOf is the year of an ISO date ("" when it has none).
func yearOf(date string) string {
	if len(date) >= 4 {
		if _, err := strconv.Atoi(date[:4]); err == nil {
			return date[:4]
		}
	}
	return ""
}

// longDate is a release date in words ("10 October 2007") for a full ISO
// date, the year for a partial one, "" for none.
func longDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return yearOf(date)
	}
	return i18n.FormatDate(t, i18n.DateLong)
}

// page is the music video's page: a scroll over the screening below.
func (v *video) page(r *ui.Route) {
	id := r.Param("id")
	if v.shown != id {
		v.scroll = ui.NewScrollState() // another video: from its top
		v.shown = id
	}
	c := ui.Current()
	q := v.videoQuery(id)
	plat := v.platform()
	tk := theme.Current()
	win := c.Size()
	pageW := ui.NewSignal(float32(0)) // the scroll's width as laid out: the gutters follow it
	gutter := func() float32 { return kit.PageGutter(pageW.Get()) }
	// w is the page's usable width inside its gutters, and the lead's stage.
	// Before the first layout the content is taken to be the window less the
	// sidebar.
	w := ui.NewMemo(func() widths {
		sz := win.Get()
		width := pageW.Get()
		if width <= 0 {
			width = sz.Width - tk.Metric["sidebar"]
		}
		content := float32(math.Floor(float64(max(width-2*gutter()-tk.Metric["scrollbar"], 0))))
		return stageBox(content, sz.Height-tk.Metric["top-bar"]-tk.Metric["player-bar"])
	})
	// The body is made anew as the video's data changes (a refetch), not as
	// the query's flags do.
	gen := ui.NewSignal(0)
	ui.WatchFunc(func() services.CatalogVideo { return q.Get().Data }, func(_, _ services.CatalogVideo) { gen.Set(gen.Peek() + 1) },
		func(a, b services.CatalogVideo) bool { return reflect.DeepEqual(a, b) })
	type state struct{ kind, gen int }
	kind := ui.NewMemo(func() state {
		r := q.Get()
		switch {
		case r.HasData:
			return state{pageReady, gen.Get()}
		case r.Err != nil:
			return state{pageError, 0}
		}
		return state{pageLoading, 0}
	})

	devstate.Scroll(v.scroll) // dev builds: the offset survives a restart
	sc := ui.ScrollView().TrackScroll(v.scroll).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0))
	sc.Children(func() {
		scrollbar := tk.Metric["scrollbar"]
		ui.Column().Style(style.Dynamic(func() style.Attr {
			g := gutter()
			return style.Padding(padTop, g+scrollbar, padBottom, g)
		})).Children(func() {
			ui.DynamicOn(kind.Get, func(st state) {
				switch st.kind {
				case pageReady:
					v.body(q.Peek().Data, w, plat)
				case pageError:
					back := kit.EmptyAction{}
					if v.env.Routed("/search") {
						back = kit.EmptyAction{Label: i18n.T("Go to Search"), Run: func() { v.env.Nav.Push("/search") }}
					}
					kit.DetailError(kit.NounMusicVideo, q.Peek().Err, kit.DetailErrorOpts{
						Retry:    func() { v.env.Queries.Invalidate(keyVideo(id)) },
						Retrying: func() bool { return q.Get().Fetching },
						Back:     back,
					})
				default:
					ui.DynamicOn(w.Get, v.skeleton)
				}
			})
		})
	})
	size := sc.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(width, _ float32) { pageW.Set(width) })
}

// The page's states.
const (
	pageLoading = iota
	pageError
	pageReady
)

// widths is the lead's stage for a content width: the stage spans the content
// at every width; the picture is the whole 16:9 still in it, never cropped
// (see stageBox).
type widths struct {
	content, stageH, picW, picH float32
}

// stageBox is the stage and picture for a content width and the height the
// window shows between its bars, all whole DIPs so the picture is asked for at
// the box it is drawn in. While the 16:9 picture at the content width is no
// taller than the cap (stageFrac of visible, between stageMinH and stageMaxH)
// the picture is the stage; past it the stage stays full width at the cap and
// the picture, whole, is centred in it.
func stageBox(content, visible float32) widths {
	limit := float32(math.Floor(float64(min(max(visible*stageFrac, stageMinH), stageMaxH))))
	natural := float32(math.Round(float64(content / pictureAspect)))
	// A matte under stageSliver across is a misaligned edge, not a screen:
	// the picture then fills the column a little over the cap.
	if natural <= limit || content-float32(math.Round(float64(limit*pictureAspect))) <= stageSliver {
		return widths{content: content, stageH: natural, picW: content, picH: natural}
	}
	picW := float32(math.Round(float64(limit * pictureAspect)))
	return widths{content: content, stageH: limit, picW: picW, picH: limit}
}

// skeleton is the loaded page at its real sizes: the stage, the caption's
// bars and a row of tiles, as flat --hover shapes. It is a labelled "Loading"
// status.
func (v *video) skeleton(w widths) {
	hover := theme.C("hover")
	sm := theme.Current().Radius["sm"]
	bar := func(width, height float32, margin ...float32) ui.Element {
		e := ui.Box().Style(style.Width(width), style.Height(height), style.Radius(sm), style.Background(hover), style.NoShrink(true))
		if len(margin) == 3 {
			e.Style(style.Margin(margin[0], margin[1], margin[2], 0))
		}
		return e
	}
	ui.Column().Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		ui.Box().Key("picture").Style(style.Width(w.content), style.Height(w.stageH), style.Radius(sm), style.Background(hover), style.NoShrink(true))
		ui.Column().Key("caption").Style(style.Width(w.content), style.Margin(20, 0, 0, 0)).Children(func() {
			bar(w.content*0.4, 36)
			bar(w.content*0.2, 22, 6, 0, 0)
			bar(w.content*0.3, 16, 8, 0, 0)
		})
		bar(120, 22, 48, 0, 12)
		cols, tile := kit.CoverColumns(w.content, tileMin)
		ui.Row().Key("tiles").Style(style.Gap(kit.TileGapX)).Children(func() {
			for i := range cols {
				ui.Column().Key(i).Style(style.Width(tile), style.NoShrink(true)).Children(func() {
					ui.Box().Style(style.Width(tile), style.Height(tile*9/16), style.Radius(sm), style.Background(hover))
					bar(tile*0.6, 14, 8, 0, 0)
					bar(tile*0.3, 12, 6, 0, 0)
				})
			}
		})
	})
}

// body is the loaded page, as a screening: the stage at the full content
// width, its caption row under it, the note on definition, the notes, and
// the shelves of videos.
func (v *video) body(d services.CatalogVideo, w *ui.Memo[widths], plat *ui.Memo[platform]) {
	vid := d.Video
	v.hero(d, plat, w)

	// What the platform plays, before and after Go has said.
	const (
		unknown = iota
		plays
		cannot
	)
	note := ui.NewMemo(func() int {
		switch p := plat.Get(); {
		case !p.known:
			return unknown
		case p.caps.Video:
			return plays
		}
		return cannot
	})
	{
		ui.DynamicOn(note.Get, func(k int) {
			if k == unknown && d.Song == nil { // neither the note nor the play control before Go has answered
				return
			}
			sub := theme.Current().Type["sub"]
			ui.RichText(func() {
				switch k {
				case plays:
					ui.Text(i18n.T("Sona plays music videos in standard definition: Apple allows HD only on players with hardware protection.")).Key("plays")
				case cannot:
					ui.Text(i18n.T("Sona can't play music videos here: the video opens in Apple Music in your browser.")).Key("cannot")
				}
				if d.Song != nil {
					if k != unknown {
						ui.Text(" ").Key("gap")
					}
					v.songLine(*d.Song)
				}
			}).Style(style.MaxWidth(68*8), style.Margin(24, 0, 0, 0), style.TextColor(theme.C("ink-muted")), style.FontSize(sub.Size), style.FixedLineHeight(sub.LineHeight))
		})
	}

	if d.Notes != "" {
		kit.Shelf(kit.ShelfOpts{Title: i18n.T("Notes")}, func() { kit.Notes(d.Notes, 0) })
	}
	var seeAll func()
	if p := "/artist/" + vid.ArtistID + "/view/music-videos"; vid.ArtistID != "" && v.env.Routed(p) {
		seeAll = func() { v.env.Nav.Push(p) }
	}
	by := kit.CoverShelfOpts{CoverOpts: v.coverOpts(), More: seeAll}
	v.shelf(&v.byline, i18n.T("More by {artistName}", "artistName", vid.Artist), d.MoreByArtist, true, plat, by)
	v.shelf(&v.more, i18n.T("More Like This"), d.MoreInGenre, false, plat, kit.CoverShelfOpts{CoverOpts: v.coverOpts()})
	if vid.ReleaseDate != "" {
		date := longDate(vid.ReleaseDate)
		meta := theme.Current().Type["meta"]
		ui.Text(i18n.T("Released {releaseDate}", "releaseDate", date)).Style(style.Margin(32, 0, 0, 0), style.FontSize(meta.Size), style.FixedLineHeight(meta.LineHeight), style.TextColor(theme.C("ink-muted")))
	}
	if v.menus != nil {
		v.menus.Popup()
	}
}

// songLine is "The song is {link} from {album}." (or without the album): the
// song's name links to its page where there is one.
func (v *video) songLine(s services.Song) {
	const mark = "\x00"
	text := i18n.T("The song is {link}.", "link", mark)
	if s.Album != "" {
		text = i18n.T("The song is {link} from {albumName}.", "link", mark, "albumName", s.Album)
	}
	before, after, _ := strings.Cut(text, mark)
	id := s.CatalogID
	if id == "" {
		id = s.ID
	}
	ui.Text(before).Key("song-before")
	if path := "/song/" + id; v.env.Routed(path) {
		ui.Link(s.Name, path).Key("song").Style(style.TextColor(theme.C("ink")))
	} else {
		ui.Text(s.Name).Key("song").Style(style.TextColor(theme.C("ink")))
	}
	ui.Text(after).Key("song-after")
}

// hero is the page's lead: the stage across the content column with the 16:9
// picture in it (the cover is the colour, so there is no wash behind it) and,
// directly under it at the column's width, the caption row: the title block
// at the left, the actions at the right. Under stackBelow the actions go
// under the title block.
func (v *video) hero(d services.CatalogVideo, plat *ui.Memo[platform], w *ui.Memo[widths]) {
	head := ui.Column().Key("hero").Style(style.Width(style.Fill))
	head.Children(func() { v.heroBody(head, d, plat, w) })
}

// heroBody is the hero's picture and caption. head is the box around them: a
// right-click on the picture or the title opens the video's menu, as its button
// does.
func (v *video) heroBody(head ui.Element, d services.CatalogVideo, plat *ui.Memo[platform], w *ui.Memo[widths]) {
	vid := d.Video
	// The picture is asked for at the box it is drawn in: made anew with it.
	ui.DynamicOn(w.Get, func(x widths) {
		picture := func() {
			kit.Artwork(v.env.Art, vid.Art.Large, x.picW, kit.ArtOpts{Aspect: x.picW / x.picH, Edge: true}).Style(style.NoShrink(true))
		}
		if x.picW >= x.content {
			picture()
			return
		}
		// A cinema screen: the picture whole and centred on the stage, which
		// the video's DTO gives no colour for, so it is the surface.
		ui.Box().Key("stage").Style(style.Width(x.content), style.Height(x.stageH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.Current().Radius["sm"]), style.Overflow(style.ClipY), style.Background(theme.C("surface"))).Children(picture)
	})

	title := func() {
		tk := theme.Current()
		d0 := tk.Type["display"]
		ui.Text(vid.Name).Style(style.FontSize(d0.Size), style.FixedLineHeight(d0.LineHeight), style.FontWeight(style.Weight(int(d0.Weight))), style.LetterSpacing(d0.Tracking), style.TextColor(theme.C("ink")), style.MaxLines(2)).Role(ui.RoleHeading).Level(1)
		ui.Row().Key("byline").Style(style.Margin(6, 0, 0, 0), style.MinWidth(0), style.TextColor(theme.C("ink")), style.FontSize(tk.Type["heading"].Size), style.FontWeight(500)).Children(func() {
			kit.ArtistLinks(d.Artists, vid.Artist, style.Color{}, kit.ArtistLinksOpts{Open: v.env.ArtistOpener()})
		})
		ui.Row().Key("meta").Style(style.Wrap(true), style.GapX(10), style.GapY(4), style.Align(style.Center), style.Margin(6, 0, 0, 0)).Children(func() {
			ui.Text(v.catalogueLine(vid)).Style(style.FontSize(tk.Type["meta"].Size), style.FixedLineHeight(tk.Type["meta"].LineHeight), style.FontWeight(style.Weight(
				int(tk.Type["meta"].Weight))), style.TextColor(theme.C("ink-muted")))
			kit.Badges(kit.BadgesOpts{Explicit: vid.Explicit, Extra: formats(vid)})
		})
	}
	plays := ui.NewMemo(func() bool { return plat.Get().plays() })
	actions := func() {
		ui.Show(plays.Get, func() {
			kit.PlayButtons(kit.PlayButtonsOpts{Label: vid.Name, Ref: &v.playBtn, OnPlay: func() {
				v.playVideos([]services.MusicVideo{vid}, 0, v.playBtn)
			}})
		})
		if vid.URL != "" {
			variant := func() kit.ButtonVariant {
				if plays.Get() {
					return kit.Outline
				}
				return kit.Default
			}
			kit.Button(i18n.T("Watch in Apple Music"), kit.ButtonOpts{Variant: variant, Size: kit.SizeSM, Icon: "external-link"}).Key("watch").OnClick(func() {
				v.openInAppleMusic(vid.URL)
			})
		}
		if s := d.Song; s != nil && s.Playable {
			kit.Button(i18n.T("Play the song"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "play"}).Key("song").OnClick(func() {
				v.q.PlaySongs([]services.Song{*s}, 0, services.PlayFrom{ID: s.ID})
			})
		}
		if v.menus != nil {
			ui.Show(plays.Get, func() {
				v.menus.Trigger(head, kit.ActionTarget{Item: kit.MusicVideoItem(vid), Name: vid.Name}, kit.TriggerOpts{Header: true})
			})
		}
	}
	content := func() float32 { return w.Get().content }
	stacked := ui.NewMemo(func() bool { return w.Get().content < stackBelow })
	ui.DynamicOn(stacked.Get, func(stack bool) {
		if stack {
			ui.Column().Key("caption").Style(style.Width(content), style.Margin(20, 0, 0, 0)).Children(func() {
				ui.Column().Key("title").Style(style.MinWidth(0)).Children(title)
				ui.Row().Key("actions").Style(style.Wrap(true), style.Gap(8), style.Align(style.Center), style.Margin(16, 0, 0, 0)).Children(actions)
			})
			return
		}
		ui.Row().Key("caption").Style(style.Width(content), style.Margin(20, 0, 0, 0), style.Gap(32), style.Align(style.Start)).Children(func() {
			ui.Column().Key("title").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(title)
			ui.Row().Key("actions").Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Children(actions)
		})
	})
}

// catalogueLine is "Music video · 2019 · 3:35 · Pop".
func (v *video) catalogueLine(vid services.MusicVideo) string {
	parts := []string{i18n.T("Music video")}
	for _, p := range []string{yearOf(vid.ReleaseDate), i18n.FormatDuration(time.Duration(vid.DurationMs) * time.Millisecond), vid.Genre} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " · ")
}

// formats are the video's format marks.
func formats(vid services.MusicVideo) []string {
	var out []string
	if vid.Has4K {
		out = append(out, format4K)
	}
	if vid.HasHDR {
		out = append(out, formatHDR)
	}
	return out
}

// coverOpts are the shelves' tile options: 16:9 tiles, one menu for the page.
func (v *video) coverOpts() kit.CoverOpts {
	return kit.CoverOpts{Video: true, Min: tileMin, Art: v.env.Art, Motion: v.env.Motion, Menus: v.menus, NoPopup: true}
}

// shelf is one shelf of music video tiles (nothing for an empty list). byYear
// puts the year under a title, as "More by" does, else the artist.
func (v *video) shelf(st *kit.CoverShelfState, title string, videos []services.MusicVideo, byYear bool, plat *ui.Memo[platform], o kit.CoverShelfOpts) {
	if len(videos) == 0 {
		return
	}
	kit.CoverShelf(st, title, func() []kit.CoverItem {
		plays := plat.Get().plays()
		items := make([]kit.CoverItem, len(videos))
		for i, m := range videos {
			items[i] = v.tile(m, byYear, plays)
		}
		return items
	}, o)
}

// tile is a music video's tile (v0.2.0's videoTile): 16:9, linking to its
// page, with a play control and the item menu only where videos play.
func (v *video) tile(m services.MusicVideo, byYear, plays bool) kit.CoverItem {
	id := m.CatalogID
	if id == "" {
		id = m.ID
	}
	sub := m.Artist
	if byYear {
		sub = yearOf(m.ReleaseDate)
	}
	t := kit.CoverItem{
		Key: m.ID, Title: m.Name, Subtitle: sub, Art: m.Art.Medium, Video: true, Explicit: m.Explicit,
		Open: func() { v.env.Nav.Push("/music-video/" + id) },
	}
	if plays {
		t.Play = &kit.CoverPlay{Label: m.Name, RunFrom: func(opener ui.Element) { v.playVideos([]services.MusicVideo{m}, 0, opener) }}
		item := kit.MusicVideoItem(m)
		t.Item = &item
	}
	return t
}

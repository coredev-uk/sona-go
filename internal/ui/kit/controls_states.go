package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ifText calls fn where v, a string given as a constant, or a function,
// signal or memo, is not empty: once for a constant, else in a region that
// follows it.
func ifText(v any, fn func()) {
	str, get := split[string](v)
	if get == nil {
		if str != "" {
			fn()
		}
		return
	}
	ui.Show(func() bool { return get() != "" }, fn)
}

// EmptyAction is the one action of an EmptyState or a DetailError: a labelled
// button that runs Run (navigate somewhere, open the account dialog).
type EmptyAction struct {
	Label string
	Run   func()
}

// EmptyFrame is how an EmptyState marks where the data will appear.
type EmptyFrame int

// The frames.
const (
	// FrameBox is a dashed box (lists, panels).
	FrameBox EmptyFrame = iota
	// FrameCovers is one row of empty cover slots above the text, for pages
	// whose content is a grid of artwork.
	FrameCovers
)

// EmptyOpts are the options of EmptyState.
type EmptyOpts struct {
	// Action is at most one: an outline small button.
	Action *EmptyAction
	Frame  EmptyFrame
}

// EmptyState is the frame for a block with nothing in it yet: where the data
// will appear, one sentence-case title, one sentence, at most one action
// (shared/components/EmptyState.tsx). title and text are strings, or
// functions, signals or memos giving one.
func EmptyState(title, text any, o EmptyOpts) ui.Element {
	e := ui.Column().Style(s.Align(s.Start), s.Gap(4), s.Width(s.Fill))
	body := func() {
		textOf(title, "heading").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
		textOf(text, "body").Style(s.TextColor(theme.C("ink-muted")), s.MaxWidth(480))
		if o.Action != nil && o.Action.Run != nil {
			Button(o.Action.Label, ButtonOpts{Variant: Outline, Size: SizeSM}).Style(s.Margin(16, 0, 0, 0)).OnClick(func() {
				o.Action.Run()
			})
		}
	}
	if o.Frame == FrameCovers {
		e.Children(func() {
			emptyCoverSlots(controlsWatchWidth(e))
			body()
		})
		return e
	}
	e.Style(s.Padding(28, 24), s.Radius(controlsRadius("lg")), s.BorderWidth(1), s.BorderColor(theme.C("control-line")), s.BorderStyle(s.Dashed))
	e.Children(body)
	return e
}

// emptyCoverSlots is one row of dashed square slots at the grid's real tile
// size (160 at least, 24 apart), as many as fit in width. Before the first
// frame has measured the page it is 160 high.
func emptyCoverSlots(width func() float32) {
	const minTile, gap = 160, 24
	slots := func(w float32) (n int, tile float32) {
		n = max(1, int((w+gap)/(minTile+gap)))
		tile = minTile
		if w > 0 {
			tile = (w - float32(n-1)*gap) / float32(n)
		}
		return n, tile
	}
	line := theme.C("control-line")
	r := controlsRadius("sm")
	slot := ui.Box().Style(s.Width(s.Fill), s.Height(func() float32 { _, tile := slots(width()); return tile }), s.Margin(0, 0, 20, 0), s.NoShrink(true)).Role(ui.RoleNone)
	slot.Draw(func(p *ui.Painter, b ui.Rect) {
		n, tile := slots(b.W)
		for i := 0; i < n; i++ {
			p.StrokeDashed(ui.Rect{X: b.X + float32(i)*(tile+gap), Y: b.Y, W: tile, H: tile}, line, r, 1)
		}
	})
}

// errorDetail is Go's failure, worded from its code in the language shown;
// empty for no error. Go's own text never reaches the screen.
func errorDetail(err error) string {
	if err == nil {
		return ""
	}
	return i18n.ErrorText(services.CodeOf(err))
}

// ErrorBlockOpts are the options of ErrorBlock.
type ErrorBlockOpts struct {
	// OnRetry shows a "Try again" text button that calls it; nil shows none.
	OnRetry func()
	// Retrying (a bool) disables that button and words it "Retrying…".
	Retrying any
}

// ErrorBlock is an error inside the block that failed: a dashed box with a
// danger CircleAlert, what failed in the product's words (title, a string, or
// a function, signal or memo giving one), Go's reason worded from err's code
// (an error, or a function giving one; both follow what changes), and a Try
// again button. --danger only on the icon. The title and the reason are an
// alert: assistive technology reads them out when the block appears, and
// again if they change. (shared/components/ErrorBlock.tsx)
func ErrorBlock(title any, err any, o ErrorBlockOpts) ui.Element {
	var fail func() error
	switch x := err.(type) {
	case nil:
	case error:
		fail = func() error { return x }
	case func() error:
		fail = x
	default:
		panic("kit: ErrorBlock's err is an error, or a function giving one")
	}
	detail := func() string {
		if fail == nil {
			return ""
		}
		return errorDetail(fail())
	}
	e := ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(12), s.Padding(16, 20), s.Radius(controlsRadius("lg")), s.BorderWidth(1), s.BorderColor(theme.C("control-line")), s.BorderStyle(s.Dashed))
	e.Children(func() {
		ui.Icon(theme.Icon("circle-alert")).Style(s.FontSize(16), s.TextColor(theme.C("danger")), s.Margin(2, 0, 0, 0), s.NoShrink(true))
		col := ui.Column().Style(s.Grow(1), s.MinWidth(0)).Role(ui.RoleAlert)
		setLabel(col, title)
		col.Children(func() {
			textOf(title, "label").Style(s.TextColor(theme.C("ink")))
			keptShow(func() bool { return detail() != "" }, func() {
				theme.Text(detail, "secondary").Style(s.TextColor(theme.C("ink-muted")), s.Margin(2, 0, 0, 0)).Selectable()
			})
		})
		if o.OnRetry != nil {
			retrying := getter[bool](o.Retrying)
			Button(func() string {
				if retrying() {
					return i18n.T("Retrying…")
				}
				return i18n.T("Try again")
			}, ButtonOpts{Variant: Ghost, Size: SizeSM, Disabled: o.Retrying}).Style(s.Margin(-4, 0, -4, 0)).OnClick(func() {
				o.OnRetry()
			})
		}
	})
	return e
}

// DetailSkeleton is the collection header and track rows at their real sizes
// while a detail page loads: flat --hover bars, a 200px cover (a circle for
// an artist), action discs and 8 rows. It is a labelled "Loading" status
// for assistive technology. (shared/components/DetailStates.tsx)
func DetailSkeleton(round bool) ui.Element {
	hover := theme.C("hover")
	bar := func(w, h float32) ui.Element {
		return ui.Box().Style(s.Width(w), s.Height(h), s.Radius(controlsRadius("sm")), s.Background(hover), s.NoShrink(true))
	}
	e := ui.Column().Style(s.Width(s.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading"))
	e.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(28), s.Padding(4, 0, 28, 0), s.Margin(0, 0, 24, 0)).Children(func() {
			radius := controlsRadius("sm")
			if round {
				radius = controlsRadius("full")
			}
			ui.Box().Style(s.Width(200), s.Height(200), s.Radius(radius), s.Background(hover), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.Padding(0, 0, 4, 0)).Children(func() {
				ui.Box().Style(s.Height(32), s.Width(s.Percent(40)), s.Radius(controlsRadius("sm")), s.Background(hover))
				ui.Box().Style(s.Height(16), s.Width(s.Percent(25)), s.Radius(controlsRadius("sm")), s.Background(hover), s.Margin(12, 0, 0, 0))
				ui.Box().Style(s.Height(12), s.Width(s.Percent(33)), s.Radius(controlsRadius("sm")), s.Background(hover), s.Margin(8, 0, 0, 0))
				ui.Row().Style(s.Gap(8), s.Margin(24, 0, 0, 0)).Children(func() {
					ui.Box().Style(s.Width(40), s.Height(40), s.Radius(controlsRadius("full")), s.Background(hover))
					ui.Box().Style(s.Width(96), s.Height(32), s.Radius(controlsRadius("md")), s.Background(hover))
				})
			})
		})
		for i := 0; i < 8; i++ {
			ui.Row().Key(i).Style(s.Width(s.Fill), s.Height(44), s.Padding(0, 8, 0, 8), s.Gap(16), s.Align(s.Center)).Children(func() {
				bar(20, 12)
				ui.Box().Style(s.Height(14), s.Width(s.Percent(float32(30+(i*17)%30))), s.Radius(controlsRadius("sm")), s.Background(hover))
			})
		}
	})
	return e
}

// DetailNoun is what a detail page shows, in its error words.
type DetailNoun int

// The nouns.
const (
	NounAlbum DetailNoun = iota
	NounArtist
	NounPlaylist
	NounSong
	NounMusicVideo
)

// DetailErrorOpts are the options of DetailError.
type DetailErrorOpts struct {
	// Retry and Retrying (a bool) are those of ErrorBlock, for failures that
	// are neither "not found" nor "not signed in".
	Retry    func()
	Retrying any
	// Back is the link for "not found": a library page (Albums, Artists,
	// Playlists, Songs) or Search.
	Back EmptyAction
	// SignIn opens the account dialog (the "not signed in" button).
	SignIn func()
}

// DetailError is a detail page that failed: "This {noun} isn't available"
// with the explanation and a back link for a not-found error, "Sign in to
// see this" with a Sign in button for a signed-out one, otherwise an
// ErrorBlock "Couldn't load this {noun}" with the reason and Try again.
// err is read once as the page is made: make it in a ui.Show or ui.Dynamic
// of the error to follow it. (shared/components/DetailStates.tsx)
func DetailError(noun DetailNoun, err error, o DetailErrorOpts) ui.Element {
	switch services.CodeOf(err) {
	case services.CodeNotFound:
		var title string
		switch noun {
		case NounAlbum:
			title = i18n.T("This album isn't available")
		case NounArtist:
			title = i18n.T("This artist isn't available")
		case NounPlaylist:
			title = i18n.T("This playlist isn't available")
		case NounSong:
			title = i18n.T("This song isn't available")
		default:
			title = i18n.T("This music video isn't available")
		}
		back := o.Back
		return EmptyState(title,
			i18n.T("It isn't in your library on this computer, and Apple Music didn't return it. It may not be offered in your storefront, or it was removed."),
			EmptyOpts{Action: &back}).Style(s.Margin(8, 0, 0, 0))
	case services.CodeNotSignedIn:
		var body string
		switch noun {
		case NounAlbum:
			body = i18n.T("Apple Music needs a signed-in account to show this album.")
		case NounArtist:
			body = i18n.T("Apple Music needs a signed-in account to show this artist.")
		case NounPlaylist:
			body = i18n.T("Apple Music needs a signed-in account to show this playlist.")
		case NounSong:
			body = i18n.T("Apple Music needs a signed-in account to show this song.")
		default:
			body = i18n.T("Apple Music needs a signed-in account to show this music video.")
		}
		return EmptyState(i18n.T("Sign in to see this"), body,
			EmptyOpts{Action: &EmptyAction{Label: i18n.T("Sign in"), Run: o.SignIn}}).Style(s.Margin(8, 0, 0, 0))
	}
	var title string
	switch noun {
	case NounAlbum:
		title = i18n.T("Couldn't load this album")
	case NounArtist:
		title = i18n.T("Couldn't load this artist")
	case NounPlaylist:
		title = i18n.T("Couldn't load this playlist")
	case NounSong:
		title = i18n.T("Couldn't load this song")
	default:
		title = i18n.T("Couldn't load this music video")
	}
	return ErrorBlock(title, err, ErrorBlockOpts{OnRetry: o.Retry, Retrying: o.Retrying}).Style(s.Margin(8, 0, 0, 0))
}

// PageHeader is the title row of a page: the title at 24/30 (one line, cut
// with an ellipsis), an optional subline under it (one line about the data
// or the object, never about the interface) and the page's actions at the
// end, bottom-aligned (shared/components/PageHeader.tsx). title and subline
// are strings, or functions, signals or memos giving one; actions builds
// into a row; nil for none.
func PageHeader(title, subline any, actions func()) ui.Element {
	return pageHeader(title, subline, false, actions)
}

// PageHeaderCounted is PageHeader for a page whose subline counts its list:
// the line is blank until the count is known (a sort or filter not read yet
// loads its list), and its place is kept, so that the actions beside it do
// not move when the count arrives.
func PageHeaderCounted(title, subline any, actions func()) ui.Element {
	return pageHeader(title, subline, true, actions)
}

func pageHeader(title, subline any, keepSubline bool, actions func()) ui.Element {
	e := ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(24), s.Margin(0, 0, 24, 0), s.NoShrink(true))
	e.Children(func() {
		ui.Column().Style(s.MinWidth(0), s.Shrink(1)).Children(func() {
			titleOf := getter[string](title)
			// A page still loading has no title to read.
			textOf(title, "title").Style(s.TextColor(theme.C("ink")), s.SingleLine(true)).Role(ui.RoleHeading).Level(1).
				AccessHidden(func() bool { return titleOf() == "" })
			sub, subFn := split[string](subline)
			quiet := func() {
				if keepSubline {
					ui.Box().Style(s.Height(4+theme.Current().Type["secondary"].LineHeight), s.NoShrink(true))
				}
			}
			line := func() {
				textOf(subline, "secondary").Style(s.TextColor(theme.C("ink-muted")), s.Margin(4, 0, 0, 0))
			}
			switch {
			case subFn != nil:
				keptShow(func() bool { return subFn() != "" }, line, quiet)
			case sub != "":
				line()
			default:
				quiet()
			}
		})
		if actions != nil {
			ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(actions)
		}
	})
	return e
}

// CollectionHeaderOpts are the options of CollectionHeader. The fields
// marked "any" take a string, or a function, signal or memo giving one.
type CollectionHeaderOpts struct {
	// Title is a string, as are Meta, MetaNote, MetaDetail and Description.
	Title any
	// Art is the cover's art URL, loaded by Loader (a string: a cover that
	// changes is made anew); Round is an artist's circle, Video a music
	// video's 16:9 frame.
	Art    any
	Loader *ArtLoader
	Round  bool
	Video  bool
	// Cover replaces the still cover (a motion cover where motion is
	// allowed): it builds a picture size DIPs wide.
	Cover func(size float32)
	// Wash is the cover's backdrop behind the header: the header sits inside
	// it (an Absolute child would be drawn over the title and swallow the
	// buttons' clicks), and it bleeds to the content edges with it.
	Wash *BackdropOpts
	// Byline is the line under the title (artist links, a curator).
	Byline func()
	// Meta is the catalogue line: "Album · 2008 · 10 songs, 42 min".
	Meta any
	// MetaNote ends the catalogue line after a dot, as an element of its
	// own: a short phrase, as a playlist's "Updated yesterday", that
	// MetaDetail (the exact date and time) explains. The detail is the
	// note's tooltip and its description, and the note takes the keyboard
	// focus, so the detail reaches keyboard and screen-reader users too.
	MetaNote, MetaDetail any
	// Badges are the explicit and audio-quality labels under it.
	Badges func()
	// Description is clamped to two lines.
	Description any
	// Status is a state of the collection above the actions (a release
	// countdown).
	Status func()
	// Actions builds into a wrapping row.
	Actions func()
}

// CollectionHeader is the album, playlist, artist and station header: the
// cover (200, or 136 under 960 DIPs of window), the title at 32/36, the
// byline, catalogue line, badges, description, status and actions, on a
// wash of the cover's colour from Backdrop. It bleeds to the content edges
// by the page's gutter (32, 24 when narrow). The cover and the byline are
// made again where the window crosses 960 DIPs.
// (shared/components/CollectionHeader.tsx)
func CollectionHeader(o CollectionHeaderOpts) ui.Element {
	c := ui.Current()
	tk := theme.Current()
	size := c.Size()
	narrow := ui.NewMemo(func() bool { return size.Get().Width < 960 })
	gutterOf := func(narrow bool) float32 {
		if narrow {
			return tk.Metric["gutter-narrow"]
		}
		return tk.Metric["gutter"]
	}
	body := func(narrow bool) {
		art := float32(200)
		if narrow {
			art = 136
		}
		if o.Video {
			art = 356
			if narrow {
				art = 240
			}
		}
		ui.Row().Key("row").Style(s.Width(s.Fill), s.Align(s.End), s.Gap(28)).Children(func() {
			switch {
			case o.Cover != nil:
				o.Cover(art)
			default:
				ao := ArtOpts{Round: o.Round, Edge: true}
				if o.Video {
					ao.Aspect = 16.0 / 9
				}
				if src, fn := split[string](o.Art); fn != nil {
					keptDynamicOn(fn, func(src string) { Artwork(o.Loader, src, art, ao) })
				} else {
					Artwork(o.Loader, src, art, ao)
				}
			}
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 0, 4, 0)).Children(func() {
				plainText(o.Title).Style(theme.Type("display"), s.TextColor(theme.C("ink")), s.MaxLines(2)).Role(ui.RoleHeading).Level(1)
				if o.Byline != nil {
					ui.Row().Key("byline").Style(s.Margin(6, 0, 0, 0), s.MinWidth(0), s.TextColor(theme.C("ink")), s.FontSize(tk.Type["heading"].Size), s.FontWeight(500)).Children(o.Byline)
				}
				note, noteFn := split[string](o.MetaNote)
				plain := func() {
					ifText(o.Meta, func() {
						textOf(o.Meta, "meta").Style(s.TextColor(theme.C("ink-muted")), s.Margin(4, 0, 0, 0))
					})
				}
				switch {
				case noteFn != nil:
					keptShow(func() bool { return noteFn() != "" }, func() { collectionMeta(o.Meta, o.MetaNote, o.MetaDetail) }, plain)
				case note != "":
					collectionMeta(o.Meta, o.MetaNote, o.MetaDetail)
				default:
					plain()
				}
				if o.Badges != nil {
					ui.Row().Key("badges").Style(s.Margin(8, 0, 0, 0)).Children(o.Badges)
				}
				ifText(o.Description, func() {
					textOf(o.Description, "secondary").Style(s.TextColor(theme.C("ink-muted")), s.MaxLines(2), s.MaxWidth(540), s.Margin(12, 0, 0, 0))
				})
				if o.Status != nil {
					ui.Row().Key("status").Style(s.Margin(16, 0, 0, 0)).Children(o.Status)
				}
				if o.Actions != nil {
					ui.Row().Key("actions").Style(s.Wrap(true), s.Gap(8), s.Align(s.Center), s.Margin(20, 0, 0, 0)).Children(o.Actions)
				}
			})
		})
	}
	made := func() { keptDynamicOn(narrow.Get, body) }
	if o.Wash == nil {
		return ui.Column().Style(s.AlignSelf(s.Stretch), s.NoShrink(true), s.Dynamic(func() s.Attr {
			g := gutterOf(narrow.Get())
			return s.Of(s.Padding(32, g, 28, g), s.Margin(-28, -g, 24, -g))
		})).Children(made)
	}
	return Backdrop(o.Loader, *o.Wash, func() {
		ui.Column().Style(s.Width(s.Fill), s.Dynamic(func() s.Attr {
			g := gutterOf(narrow.Get())
			return s.Of(s.Padding(32, g, 28, g))
		})).Children(made)
	}).Style(s.AlignSelf(s.Stretch), s.NoShrink(true), s.Dynamic(func() s.Attr {
		g := gutterOf(narrow.Get())
		return s.Of(s.Margin(-28, -g, 24, -g))
	}))
}

// collectionMeta is CollectionHeader's catalogue line with its note: meta,
// a dot, then the note, which wraps to the next line as a whole when the
// line is full. The dot is decoration; the note is a tab stop with its
// detail for a tooltip.
func collectionMeta(meta, note, detail any) {
	ui.Row().Key("meta").Style(s.Wrap(true), s.Align(s.Center), s.Margin(4, 0, 0, 0), s.MinWidth(0)).Children(func() {
		muted := theme.C("ink-muted")
		ifText(meta, func() {
			textOf(meta, "meta").Style(s.TextColor(muted), s.Shrink(1), s.MinWidth(0))
			// A space either side, as the line's other dots (a Text trims its
			// own spaces at the ends): the note's padding is the one after it.
			theme.Text("·", "meta").Style(s.TextColor(muted), s.Margin(0, 1, 0, 3)).Role(ui.RoleNone)
		})
		e := textOf(note, "meta").Key("note").Style(s.TextColor(muted), s.SingleLine(true), s.NoShrink(true),
			s.PaddingX(2), s.Radius(controlsRadius("sm"))).TabStop(true)
		Tooltip(e, detail)
	})
}

// Notes shows editorial notes and biographies at a reading measure: plain
// text (a string, or a function, signal or memo giving one) split into
// paragraphs on blank lines (line breaks kept), clamped to lines lines (4
// when 0), with a "Read more" button that appears only when the text runs
// longer and toggles to "Show less". (shared/components/Notes.tsx)
func Notes(text any, lines int) ui.Element {
	if lines <= 0 {
		lines = 4
	}
	e := ui.Column().Style(s.MaxWidth(560), s.Shrink(1))
	open := ui.NewSignal(false)
	width := controlsWatchWidth(e)
	source := getter[string](text)
	type paragraph struct {
		i    int
		text string
	}
	paras := ui.NewMemoFunc(func() []paragraph {
		var out []paragraph
		for i, p := range notesParagraphs(source()) {
			out = append(out, paragraph{i, p})
		}
		return out
	}, nil)
	tk := theme.Current().Type["body"]
	// How many lines each paragraph takes at the width laid out.
	counts := ui.NewMemoFunc(func() []int {
		w, ps := width(), paras.Get()
		out := make([]int, len(ps))
		for i, p := range ps {
			out[i] = notesLines(p.text, w, tk)
		}
		return out
	}, nil)
	overflows := ui.NewMemo(func() bool {
		total := 0
		for _, n := range counts.Get() {
			total += n
		}
		return total > lines
	})
	// left is how many lines are left for paragraph i, closed.
	left := func(i int) int {
		n := lines
		for _, c := range counts.Get()[:min(i, len(counts.Get()))] {
			n -= c
		}
		return n
	}
	e.Children(func() {
		body := ui.Column().Key("text").Role(ui.RoleGroup).Label(i18n.T("Notes")) // a group the toggle points at; MyGo leaves an unlabelled one off the tree
		body.Children(func() {
			keptFor(paras, func(p paragraph) int { return p.i }, func(p paragraph) {
				t := theme.Text(p.text, "body").Style(s.TextColor(theme.C("ink")))
				if p.i > 0 {
					t.Style(s.Margin(12, 0, 0, 0))
				}
				t.Style(s.MaxLines(func() int {
					if open.Get() {
						return 0
					}
					cs := counts.Get()
					if p.i >= len(cs) {
						return 0
					}
					return max(min(cs[p.i], left(p.i)), 1)
				}))
				t.Hidden(func() bool { return !open.Get() && left(p.i) <= 0 })
			})
		})
		keptShow(func() bool { return overflows.Get() || open.Get() }, func() {
			label := func() string {
				if open.Get() {
					return i18n.T("Show less")
				}
				return i18n.T("Read more")
			}
			toggle := ui.ButtonBase().Key("toggle").Group().Style(s.AlignSelf(s.Start), s.Margin(6, 0, 0, 0), s.Height(20), s.Radius(controlsRadius("sm"))).
				Expanded(open).Controls(body).Label(label)
			toggle.Children(func() {
				theme.Text(label, "secondary").Style(s.FontWeight(500), s.TextColor(theme.C("ink-muted")), s.SingleLine(true),
					s.GroupHover(s.TextColor(theme.C("ink")), s.Underline(true)))
			})
			toggle.OnClick(func() { open.Set(!open.Peek()) })
		})
	})
	return e
}

// notesParagraphs splits text on runs of blank lines.
func notesParagraphs(text string) []string {
	var out []string
	var cur []byte
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	nl := 0
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == '\n' {
			nl++
			continue
		}
		if nl >= 2 {
			flush()
		} else if nl == 1 {
			cur = append(cur, '\n')
		}
		nl = 0
		cur = append(cur, ch)
	}
	flush()
	return out
}

// notesLines is how many lines a paragraph takes at width.
func notesLines(p string, width float32, t theme.TypeStyle) int {
	st := s.Of(s.Font(theme.FontFamily), s.FontSize(t.Size), s.FontWeight(s.Weight(int(t.Weight))))
	return max(1, len(ui.ShapeText(p, st, width).Lines))
}

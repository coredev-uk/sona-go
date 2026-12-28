package kit

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// WideRowState is the state of a WideRow: the page showing.
type WideRowState struct {
	width WidthTracker
	ver   store.Version
	page  int
}

// Page is the page showing, from 0; a page beyond the last shows the last. It
// is followed.
func (st *WideRowState) Page() int {
	st.ver.Track()
	return st.page
}

// SetPage turns to page p; call it from a handler.
func (st *WideRowState) SetPage(p int) {
	if st.page != p {
		st.page = p
		st.ver.Bump()
	}
}

// WideRowOpts are the options of WideRow.
type WideRowOpts struct {
	// Title heads the row; empty for Apple's untitled heroes, which are
	// labelled "Featured" and get a heading only when they have pages.
	Title string
	// First leaves out the 40 DIPs above: the first section of a page.
	First bool
	// Min is the smallest card width: 420 for heroes, 240 for category
	// bricks.
	Min float32
	// Ratio is every artwork frame's width over its height. Banners are
	// cropped to it, as Apple's hero shelf and bricks are: its 4:1 art keeps
	// what matters in the centre, and Apple's CDN crops it to the box.
	Ratio float32
}

// wideCard is a card of a WideRow and the width it is laid out at.
type wideCard struct {
	key  string
	it   services.Item
	tile float32
}

// WideRow is wide editorial cards (v0.2.0's WideRow): the banner (never under
// text), the title and the line below. Every frame in a row has one shape,
// Ratio, and each banner is cropped to fill it (Apple's CDN cuts the centre),
// so no card is a small picture between flat bands: Apple draws a banner's
// subject in the centre of 4:1 art, and some banners (Best of Apple Music
// Club) carry black bands of their own either side of a 2:1 picture, which
// only a crop removes. A card with no banner shows its cover whole on its
// background colour. As many cards as fit; the arrows page through the rest.
// items is a slice, or a function, signal or memo of one.
func WideRow[V ui.ListValue[services.Item]](st *WideRowState, items V, ctx ItemsCtx, o WideRowOpts) {
	tk := theme.Current()
	get := listOf[services.Item](items)
	// Apple leaves heroes untitled; a paged one still gets a heading.
	label := o.Title
	if label == "" {
		label = i18n.T("Featured")
	}
	root := ui.Column().Role(ui.RoleGroup).Label(label)
	if !o.First {
		root.Style(s.Margin(40, 0, 0, 0))
	}
	width := st.width.Track(root)
	cols := ui.NewMemo(func() int {
		c, _ := CoverColumns(width(), o.Min)
		return c
	})
	pages := ui.NewMemo(func() int { return max(1, (len(get())+cols.Get()-1)/cols.Get()) })
	at := ui.NewMemo(func() int { return min(st.Page(), pages.Get()-1) })
	shown := ui.NewMemoFunc(func() []wideCard {
		list, c, p := get(), cols.Get(), at.Get()
		_, tile := CoverColumns(width(), o.Min)
		page := list[min(len(list), p*c):min(len(list), p*c+c)]
		out := make([]wideCard, len(page))
		for i, it := range page {
			out[i] = wideCard{strconv.Itoa(p) + ":" + strconv.Itoa(i) + ":" + it.Kind + ":" + it.ID, it, tile}
		}
		return out
	}, nil)
	root.Children(func() {
		// The first frame measures; the next makes the cards.
		keptShow(func() bool { return width() > 0 }, func() {
			keptShow(func() bool { return o.Title != "" || pages.Get() > 1 }, func() {
				st.header(label, at.Get, pages.Get)
			})
			ui.Row().Style(s.Gap(TileGapX), s.Align(s.Start)).Role(ui.RoleList).Label(label).Children(func() {
				keptFor(shown, func(c wideCard) string { return c.key }, func(c wideCard) {
					ui.Column().Style(s.Width(c.tile), s.NoShrink(true)).Role(ui.RoleListItem).Children(func() {
						itemsWideCard(c.it, c.tile, o.Ratio, ctx, tk)
					})
				})
			})
			if ctx.Menus != nil && !ctx.NoPopup {
				ctx.Menus.Popup()
			}
		})
	})
}

// header is the heading row: the title, and with pages "{n} of {pages}" and
// the arrows.
func (st *WideRowState) header(label string, at, pages func() int) {
	meta := theme.Current().Type["meta"]
	ui.Row().Style(s.MinHeight(28), s.Margin(0, 0, 12, 0), s.Gap(16), s.Align(s.Center)).Children(func() {
		theme.StyleText(ui.Text(label), "heading").
			Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).Role(ui.RoleHeading).Level(2)
		keptShow(func() bool { return pages() > 1 }, func() {
			ui.Row().Style(s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {
				// A status, read as the page turns ("2 of 3").
				theme.FiguresOf(func() string {
					return i18n.T("{current} of {pages}", "current", at()+1, "pages", pages())
				}, "meta").Style(s.TextColor(theme.C("ink-faint")), s.SingleLine(true), s.Margin(0, 4, 0, 0)).Role(ui.RoleStatus)
				_ = meta
				prev := Button("", ButtonOpts{
					Variant: Ghost, Size: SizeXS, Icon: "chevron-left", Disabled: func() bool { return at() == 0 },
					A11yLabel: i18n.T("Previous in {label}", "label", label),
				})
				next := Button("", ButtonOpts{
					Variant: Ghost, Size: SizeXS, Icon: "chevron-right", Disabled: func() bool { return at() >= pages()-1 },
					A11yLabel: i18n.T("Next in {label}", "label", label),
				})
				prev.OnClick(func() { st.SetPage(at() - 1) })
				next.OnClick(func() { st.SetPage(at() + 1) })
			})
		})
	})
}

// itemsWideCard is one card: the banner on top, the title and the line below,
// never text over the banner. The whole card opens the item.
func itemsWideCard(it services.Item, width, ratio float32, ctx ItemsCtx, tk *theme.Tokens) {
	link := ItemLink(it)
	banner := it.Wide.Large
	if banner == "" {
		banner = it.Wide.Medium
	}
	// A card without a banner shows its cover, whole, on the same colour.
	src := banner
	if src == "" {
		if src = it.Art.Large; src == "" {
			src = it.Art.Medium
		}
	}
	cover := banner != ""

	// Whole DIPs, so the disc's 12 DIP inset from the frame's bottom is exact.
	fh := float32(math.Round(float64(width / ratio)))
	// The card is a wrapper holding the opener and, beside it, the play
	// control and the more button: a button or a link is a leaf on the
	// accessibility tree, so controls inside it would not be on it.
	w := ui.Box().Style(s.Direction(s.Vertical), s.Width(width), s.NoShrink(true))
	wHover := hoverOf(w)
	hot := func() bool { return wHover() || w.FocusWithin() }
	target, hasTarget := ActionItemOf(it, ctx.Players)
	more := hasTarget && ctx.Menus != nil
	// A station with no page plays when the card is opened: the card is that
	// one button and there is no second disc.
	direct := PlaysWhenOpened(it, ctx.Players)
	canPlay := ctx.Players.CanPlay(it) && !direct
	routed := link == "" || ctx.HasRoute == nil || ctx.HasRoute(link)

	web := OpensInBrowser(it, ctx.Players)
	var card ui.Element
	w.Children(func() {
		if routed {
			card = ui.ButtonBase()
		} else {
			card = ui.Box() // its page is not routed: nothing to open, so no button, tab stop or underline
		}
		card.Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start)).Label(it.Name)
		cardHover := hoverOf(card)
		if link != "" && routed {
			card.Role(ui.RoleLink)
		} else if web {
			card.Role(ui.RoleLink).Label(WebCueLabel(it.Name))
		} else if direct {
			card.Role(ui.RoleButton).Label(func() string { return StationLabel(it, ctx) })
		}
		card.Children(func() {
			bg := theme.C("hover")
			if col, ok := ParseHex(it.Color); ok {
				bg = col
			}
			fr := ui.Row().Style(s.Width(width), s.Height(fh), s.Align(s.Center), s.Justify(s.Center), s.Radius(tk.Radius["sm"]), s.Overflow(s.ClipY), s.Background(bg))
			fr.Children(func() {
				if ctx.Art == nil || src == "" {
					return
				}
				// The frame keeps the item's colour while the picture loads or
				// fails: no placeholder (Fallback). A banner fills the frame, a
				// cover with no banner sits whole inside it.
				Artwork(ctx.Art, src, width, ArtOpts{Aspect: ratio, Contain: !cover, Edge: true, Radius: tk.Radius["sm"], Fallback: func() {}})
			})

			ui.Row().Style(s.Height(20), s.Margin(8, 0, 0, 0), s.Gap(4), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				theme.StyleText(ui.Text(it.Name), "label").
					Style(s.TextColor(theme.C("ink")), s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.TextAlign(s.Start),
						s.Underline(cardHover))
				if web {
					WebCue()
				}
				if direct {
					StationCue(func() bool { return StationPlaying(it, ctx) }, hot)
				}
				if more {
					ui.Box().Style(s.Width(24), s.Height(1), s.NoShrink(true)) // where the more button sits
				}
			})
			sub := ItemSubtitle(it)
			sec := tk.Type["sub"]
			switch {
			case it.Description != "":
				// A hero card: the byline on one line, then Apple's line
				// about the card in ink, as on music.apple.com.
				parts := []string{}
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(sec.Size), s.FixedLineHeight(sec.LineHeight), s.TextColor(theme.C("ink-muted")), s.SingleLine(true), s.TextAlign(s.Start))
					parts = append(parts, sub)
				}
				ui.Text(it.Description).Style(s.FontSize(sec.Size), s.FixedLineHeight(sec.LineHeight), s.TextColor(theme.C("ink")), s.MaxLines(2), s.TextAlign(s.Start), s.Margin(2, 0, 0, 0))
				// Inside the opener, read as one piece named by its label:
				// the lines are its description.
				card.Description(strings.Join(append(parts, it.Description), ". "))
			case sub != "":
				ui.Text(sub).Style(s.FontSize(sec.Size), s.FixedLineHeight(sec.LineHeight), s.TextColor(theme.C("ink-muted")), s.MaxLines(2), s.TextAlign(s.Start))
				// The subtitle is drawn inside the opener, which is read as
				// one piece named by its label: it is its description.
				card.Description(sub)
			default:
				ui.Box().Style(s.Height(18))
			}
		})
		if canPlay {
			play := PlayButton(i18n.T("Play {name}", "name", it.Name), 40).Style(s.Position(s.Absolute), s.Left(12), s.Top(fh-12-40))
			Fade(play, func() bool { return hot() || play.Focused() })
			play.OnClick(func() { ctx.Players.PlayItem(it) })
		}
		if more {
			ctx.Menus.Trigger(card, ActionTarget{Item: target, Name: it.Name}, TriggerOpts{Visible: hot}).
				Style(s.Position(s.Absolute), s.Right(0), s.Top(fh+6))
		}
	})
	if routed {
		ClickOnce(card, func() {
			ctx.opened(it)
			if link != "" {
				ctx.nav(link)
			} else {
				OpenWithoutPage(it, ctx)
			}
		})
	}
}

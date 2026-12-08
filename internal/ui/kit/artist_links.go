package kit

import (
	"net/url"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ArtistLinksOpts are ArtistLinks' options.
type ArtistLinksOpts struct {
	// Open opens an artist's page by the artist's ID. Nil: the artist page
	// is not ported, and the text is not a link.
	Open func(id string)
	// Style sets the text's type (size, line height, weight, one line); it is
	// called on the text element of a link or of the chooser's button.
	Style func(e ui.Element)
	// Hover is the text's colour while the pointer is over it or the chooser
	// is open (zero: it keeps its colour and takes an underline alone).
	Hover s.Color
	// Static: the text is not a tab stop (a track row, whose list is one stop
	// and opens the same choice from the row's menu).
	Static bool
	// Click sees a click first; true takes it (a track row's Shift or Ctrl
	// click selects the row instead of opening the artist).
	Click func(m ClickMods) bool
	// Wire adds what the surroundings need to the element that takes the
	// pointer (the player bar's song menu, which the element takes from the
	// song around it). It is called with the link or
	// the chooser's button, whichever the artists make.
	Wire func(e ui.Element)
}

// ArtistLinks is the artist of a song, album or video as a way to their page.
// text is what Apple calls the credit ("A & B"), the one thing shown. With one
// artist it is a link to their page. With several (artists: every credited
// artist, in Apple's order; a slice, or a function, signal or memo of one,
// which it follows) it is a button that opens a small menu of them, each
// opening their own page: never the first one silently, never a "Various
// Artists" page. Without artists, or where the artist page is not ported (Open
// nil), it is plain text. The button is a menu button (haspopup) opened by a
// click, Enter or Space, its menu moved by the arrows and closed by Escape, as
// every menu of the kit. colour is the text's (--ink when zero). It returns the
// box that holds them, which takes no pointer of its own.
func ArtistLinks[V ui.ListValue[services.Artist]](artists V, text string, color s.Color, o ArtistLinksOpts) ui.Element {
	if color == (s.Color{}) {
		color = theme.C("ink")
	}
	get := listOf[services.Artist](artists)
	opens := func() []services.Artist {
		var open []services.Artist
		if o.Open != nil {
			for _, a := range get() {
				if a.ID != "" {
					open = append(open, a)
				}
			}
		}
		return open
	}
	box := ui.Row().Style(s.MinWidth(0), s.Shrink(1))
	box.Children(func() {
		keptDynamic(func() {
			open := opens()
			styled := func(e ui.Element) {
				e.Style(s.TextColor(color))
				if o.Style != nil {
					o.Style(e)
				}
			}
			switch len(open) {
			case 0:
				t := ui.Text(text)
				styled(t)
				if o.Wire != nil {
					o.Wire(t)
				}
			case 1:
				artistLink(open[0].ID, text, styled, o)
			default:
				artistChooser(open, text, styled, o)
			}
		})
	})
	return box
}

// hoverLook underlines the text the pointer is over, in the hover colour when
// given.
func (o ArtistLinksOpts) hoverLook() s.Attr {
	if o.Hover != (s.Color{}) {
		return s.Hover(s.Underline(true), s.TextColor(o.Hover))
	}
	return s.Hover(s.Underline(true))
}

// artistLink is one artist's name as a link to their page.
func artistLink(id, text string, style func(ui.Element), o ArtistLinksOpts) ui.Element {
	c := ui.Current()
	var l ui.Element
	if o.Static {
		l = ui.Text(text).Role(ui.RoleLink).Style(s.Cursor(s.CursorPointer))
	} else {
		// Outside a page ui.Link would hand its URL to the browser: it has
		// none, and the click opens the page.
		l = ui.Link(text, "").Style(s.Cursor(s.CursorPointer))
	}
	style(l)
	l.Style(o.hoverLook())
	if o.Wire != nil {
		o.Wire(l) // the element that takes the pointer
	}
	ClickOnce(l, func() {
		if o.Click == nil || !o.Click(ModsOf(c.Modifiers())) {
			o.Open(id)
		}
	})
	return l
}

// artistChooser is the credit as a menu button listing every artist.
func artistChooser(artists []services.Artist, text string, style func(ui.Element), o ArtistLinksOpts) ui.Element {
	c := ui.Current()
	choose := i18n.T("Choose an artist")
	key := "artists"
	for _, a := range artists {
		key += ":" + a.ID
	}
	var btn ui.Element
	if o.Static {
		btn = ui.Row().Style(s.MinWidth(0), s.Shrink(1), s.Cursor(s.CursorPointer)).Label(text)
	} else {
		btn = ui.ButtonBase().Style(s.Padding(0), s.MinWidth(0), s.Shrink(1), s.Background(s.Transparent), s.Radius(theme.Current().Radius["sm"]), s.Cursor(s.CursorPointer)).Label(text)
	}
	if o.Wire != nil {
		o.Wire(btn)
	}
	menu := &Menu{}
	menu.init() // its open signal exists before the button follows it
	btn.Role(ui.RoleMenuButton).HasPopup(ui.PopupMenu).Expanded(menu.IsOpen).Description(choose)
	btn.Children(func() {
		t := ui.Text(text)
		style(t)
		t.Style(s.Dynamic(func() s.Attr {
			if menu.IsOpen() {
				return s.Underline(true)
			}
			return s.Attr{}
		}), o.hoverLook())
	})
	items := make([]MenuItem, len(artists))
	for i, a := range artists {
		items[i] = MenuItem{Key: strconv.Itoa(i) + ":" + a.ID, Label: a.Name, Run: func() { o.Open(a.ID) }}
	}
	ClickRun(btn, func(bool) {
		switch m := ModsOf(c.Modifiers()); {
		case o.Click != nil && o.Click(m):
		case menu.IsOpen():
			menu.Close()
		default:
			menu.OpenFrom(btn.FocusVisible())
		}
	})
	menu.Show(MenuOpts{ID: url.QueryEscape(key), Label: choose, Start: true}, btn, func() []MenuItem { return items })
	return btn
}

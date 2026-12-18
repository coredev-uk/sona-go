package settings

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The gallery's cards: one theme each, as a picture of Sona's window drawn
// from the theme's own tokens, its name and a line under it.
const (
	themeCardWidth = 168
	themeCardGap   = 12
	// themeProblemsShown is how many of a refused file's problems the card
	// lists; the rest are counted.
	themeProblemsShown = 2
)

// themeAPI is what the Theme group asks of the themes service: where the
// files go, and opening that folder. Tests replace it (themeSeam).
type themeAPI interface {
	Folder() string
	OpenFolder() error
}

type themeSeamState struct{ api themeAPI }

// themeService is the themes service, or the seam a test installed.
func (s *settings) themeService() themeAPI {
	if st := stateOf[themeSeamState](s, "seam:themes"); st.api != nil {
		return st.api
	}
	return services.Service[services.ThemesService](s.env.Core)
}

// themeName is a theme's name in the user's language where Sona wrote the
// theme (the built-ins are named in the catalogue), else as its file says.
func themeName(t *theme.Theme) string {
	if !t.Builtin {
		return t.Name
	}
	switch t.ID {
	case "sona":
		return i18n.T("Sona")
	case "graphite":
		return i18n.T("Graphite")
	case "oled":
		return i18n.T("OLED")
	case "contrast":
		return i18n.T("High contrast")
	case "paper":
		return i18n.T("Paper")
	}
	return t.Name // the community palettes' own names
}

// sonaThemes are the built-ins Sona made: the board is a neutral grey and the
// cover is the colour. The other built-ins are community palettes, which keep
// their own hues.
var sonaThemes = map[string]bool{"sona": true, "graphite": true, "paper": true, "contrast": true, "oled": true}

// themeHint is the line under a theme's name, what it looks like, and, when
// it has one look only, the line that says so.
func themeHint(t *theme.Theme) (what, only string) {
	if t.Builtin {
		switch t.ID {
		case "sona":
			what = i18n.T("Soft grey, amber")
		case "graphite":
			what = i18n.T("Cool grey, sky blue")
		case "oled":
			what = i18n.T("True black, blue")
		case "contrast":
			what = i18n.T("Text at 7:1, strong lines")
		case "paper":
			what = i18n.T("Warm grey, teal")
		case "catppuccin":
			what = i18n.T("Latte and Mocha, peach")
		case "nord":
			what = i18n.T("Snow Storm and Polar Night, frost")
		case "gruvbox":
			what = i18n.T("Retro groove, yellow")
		case "solarized":
			what = i18n.T("Precision colours, yellow")
		case "dracula":
			what = i18n.T("Purple night, pink")
		case "rose-pine":
			what = i18n.T("Dawn and night, gold")
		case "tokyo-night":
			what = i18n.T("Day and Night, orange")
		}
	} else if t.Author != "" {
		what = i18n.T("By {author}", "author", t.Author)
	} else {
		what = i18n.T("Your theme")
	}
	if dark, pinned := t.Pinned(); pinned {
		only = i18n.T("Light only")
		if dark {
			only = i18n.T("Dark only")
		}
	}
	return what, only
}

// problemText words one problem of a refused theme file.
func problemText(p theme.Problem) string {
	var text string
	switch p.Kind {
	case theme.ProblemSyntax:
		text = i18n.T("Not a valid theme file: {detail}", "detail", p.Detail)
	case theme.ProblemFormat:
		text = i18n.T("Format {format} is not one Sona reads", "format", p.Detail)
	case theme.ProblemID:
		text = i18n.T("The id has to be 1 to 40 of a to z, 0 to 9 and -")
	case theme.ProblemIDTaken:
		text = i18n.T("Another theme already has this id")
	case theme.ProblemName:
		text = i18n.T("The name has to be 1 to 40 characters")
	case theme.ProblemNoVariant:
		text = i18n.T("It needs a light variant, a dark variant or both")
	case theme.ProblemTooLarge:
		text = i18n.T("The file is larger than {size} KiB", "size", services.MaxThemeFileBytes>>10)
	case theme.ProblemUnreadable:
		text = i18n.T("The file can't be read")
	case theme.ProblemUnknownToken:
		text = i18n.T("{token} is not a {group} token", "token", p.Token, "group", p.Detail)
	case theme.ProblemBadValue:
		if p.Token == "" {
			text = p.Detail
		} else {
			text = i18n.T("{token}: {detail}", "token", p.Token, "detail", p.Detail)
		}
	case theme.ProblemContrast:
		text = i18n.T("{token} on {other} has {got}:1, it needs {want}:1",
			"token", p.Token, "other", p.Other, "got", fmt.Sprintf("%.2f", p.Got), "want", fmt.Sprintf("%.1f", p.Want))
	case theme.ProblemRange:
		text = i18n.T("{token} is {got}, it needs to be at least {want}",
			"token", p.Token, "got", fmt.Sprintf("%.2f", p.Got), "want", fmt.Sprintf("%.2f", p.Want))
	case theme.ProblemPlayRole:
		text = i18n.T("{token} has to follow the spot colour", "token", p.Token)
	case theme.ProblemSpotRole:
		text = i18n.T("{token} can't be the spot colour: it only marks what plays", "token", p.Token)
	}
	switch p.Mode {
	case "light":
		return i18n.T("Light: {text}", "text", text)
	case "dark":
		return i18n.T("Dark: {text}", "text", text)
	}
	return text
}

// problemsText is a refused file's first problems in one paragraph, the rest
// counted.
func problemsText(ps []theme.Problem) string {
	var parts []string
	for _, p := range ps[:min(len(ps), themeProblemsShown)] {
		parts = append(parts, problemText(p))
	}
	text := strings.Join(parts, ". ")
	if more := len(ps) - themeProblemsShown; more > 0 {
		text += " " + i18n.T("and {count} more", "count", more)
	}
	return text
}

// galleryItem is one child of the gallery: a heading, a card (a theme, or the
// earlier version of a file whose edit was refused) or the card of a refused
// file. Comparable, so the gallery's list is made again only for what
// changed.
type galleryItem struct {
	Heading     string // set for a heading
	First       bool   // the heading that opens the gallery
	Theme       *theme.Theme
	Hint, Only  string
	Description string // a refused edit's problems
	File        string // a refused file with no earlier version
	Problems    string
}

func (g galleryItem) key() string {
	switch {
	case g.Heading != "":
		return "heading:" + g.Heading
	case g.Theme != nil:
		return "card:" + g.Theme.ID
	}
	return "refused:" + g.File
}

// galleryItems is what the gallery lists now: the built-ins first, then the
// user's files: a valid file as a card of its own, a refused one as a
// disabled card that says why, a refused edit of a good file as the good
// version's card with a note.
func galleryItems() []galleryItem {
	all := theme.Themes()
	entries := theme.UserEntries()
	byFile := map[string]theme.UserEntry{}
	for _, e := range entries {
		byFile[e.File] = e
	}
	items := []galleryItem{{Heading: i18n.T("Sona's Own"), First: true}}
	for _, t := range all {
		if t.Builtin && sonaThemes[t.ID] {
			hint, only := themeHint(t)
			items = append(items, galleryItem{Theme: t, Hint: hint, Only: only})
		}
	}
	items = append(items, galleryItem{Heading: i18n.T("Community Palettes")})
	for _, t := range all {
		if t.Builtin && !sonaThemes[t.ID] {
			hint, only := themeHint(t)
			items = append(items, galleryItem{Theme: t, Hint: hint, Only: only})
		}
	}
	if len(entries) > 0 {
		items = append(items, galleryItem{Heading: i18n.T("Your Themes")})
	}
	for _, t := range all {
		if t.Builtin {
			continue
		}
		hint, only := themeHint(t)
		description := ""
		if e := byFile[t.File]; e.Kept {
			hint = i18n.T("Your last edit was refused. This earlier version stays.")
			description = problemsText(e.Problems)
		}
		items = append(items, galleryItem{Theme: t, Hint: hint, Only: only, Description: description})
	}
	for _, e := range entries {
		if e.Theme == nil {
			items = append(items, galleryItem{File: e.File, Problems: problemsText(e.Problems)})
		}
	}
	return items
}

// activeTheme is the ID of the theme drawn now, followed (the look changes
// with the theme).
func activeTheme() string {
	theme.CurrentLook()
	return theme.Active().ID
}

// themeGallery is the choice of theme as cards, all in view at once: radio
// buttons, so Tab reaches the chosen one and the arrow keys choose (each
// choice saves at once). The cards follow the user's files as they change
// (a card is made again only when its own entry did), and the choice is
// kept in a signal that follows the theme in use, so the focus stays on
// the card chosen. It returns the group, which Find focuses.
func (s *settings) themeGallery(off func() bool) ui.Element {
	items := ui.NewMemoFunc(func() []galleryItem {
		theme.CurrentLook()
		return galleryItems()
	}, slices.Equal)
	sel := bound(activeTheme)
	chosen := func() {
		if next := sel.Peek(); next != theme.Active().ID {
			s.save(func(n *config.Settings) { n.ThemeID = next })
		}
	}
	return ui.RadioGroup(func() {
		ui.For(items, galleryItem.key, func(it galleryItem) {
			switch {
			case it.Heading != "":
				top := float32(12)
				if it.First {
					top = 0
				}
				ui.Column().Style(style.Width(style.Fill), style.Padding(top, 0, 0, 0)).Children(func() {
					theme.Text(it.Heading, "label").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(4)
				})
			case it.Theme != nil:
				s.themeCard(sel, it, off, chosen)
			default:
				s.refusedCard(it.File, it.Problems)
			}
		})
	}).Key("themes").
		Style(style.Direction(style.Horizontal), style.Wrap(true), style.Align(style.Stretch), style.Width(style.Fill), style.Gap(themeCardGap)).Label(i18n.T("Theme"))
}

// themeCard is one theme: its picture, its name (with a check when it is the
// chosen one, which the ring says too: the ring alone would leave the choice
// to colour) and its line. chosen runs when a click or key chose it.
func (s *settings) themeCard(sel *ui.Signal[string], it galleryItem, disabled func() bool, chosen func()) {
	t := it.Theme
	tk := theme.Current()
	checked := func() bool { return sel.Get() == t.ID }
	name := themeName(t)
	spoken := i18n.Meta(it.Hint, it.Only)
	if it.Description != "" {
		spoken += ". " + it.Description
	}
	ring := style.BoxShadow{Spread: 2, Color: theme.C("ink")}
	hover := theme.C("hover")
	r := ui.RadioBase(sel, t.ID).Key("card:"+t.ID).Style(style.Width(themeCardWidth), style.Padding(8), style.Direction(style.Vertical), style.Gap(8), style.Align(style.Stretch), style.Radius(tk.Radius["lg"]), style.Background(theme.C("surface")), style.Cursor(style.CursorPointer),
		style.Dynamic(func() style.Attr {
			var a []style.Attr
			if disabled() {
				a = append(a, style.Opacity(0.5))
			} else {
				a = append(a, style.Hover(style.Background(hover)))
			}
			if checked() {
				a = append(a, style.Shadow(ring))
			}
			return style.Of(a...)
		})).Label(name).Description(spoken).Disabled(disabled).OnChange(chosen)
	keepfocus.Mark(r, "settings.theme."+t.ID)
	r.Children(func() {
		look := theme.Dark()
		if pd, pinned := t.Pinned(); pinned {
			look = pd
		}
		// The picture of the chosen theme shows its accent.
		ui.Show(checked, func() { kit.ThemePreview(t.WithAccent(theme.ActiveAccent()).Tokens(look)) }, func() { kit.ThemePreview(t.Tokens(look)) })
		ui.Column().Key("words").Style(style.Width(style.Fill), style.Padding(0, 2, 2, 2), style.Gap(2)).Children(func() {
			ui.Row().Key("name").Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Show(checked, func() {
					ui.Icon(theme.Icon("check")).Key("check").Style(style.FontSize(14), style.TextColor(theme.C("ink")), style.NoShrink(true))
				})
				theme.Text(name, "ui").Style(style.Dynamic(func() style.Attr {
					if checked() {
						return style.FontWeight(600)
					}
					return style.FontWeight(500)
				}), style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			theme.Text(it.Hint, "secondary").Style(style.TextColor(theme.C("ink-muted")))
			if it.Only != "" {
				theme.Text(it.Only, "secondary").Style(style.TextColor(theme.C("ink-muted")))
			}
			if it.Description != "" {
				theme.Text(it.Description, "secondary").Style(style.TextColor(theme.C("ink-muted")))
			}
		})
	})
}

// refusedCard is a theme file that was refused and has no earlier good
// version: a disabled card with the file's name and why it can't be used.
func (s *settings) refusedCard(file, text string) {
	none := ui.NewSignal("")
	ui.RadioBase(none, "refused:"+file).Key("refused:"+file).Style(style.Width(style.Fill), style.Padding(12), style.Gap(10), style.Align(style.Start), style.Radius(theme.Current().Radius["lg"]), style.Background(theme.C("danger-wash")), style.BorderWidth(1), style.BorderColor(theme.C("danger-line"))).
		Label(file).Description(text).Disabled(true).Children(func() {
		ui.Icon(theme.Icon("triangle-alert")).Key("icon").Style(style.FontSize(16), style.TextColor(theme.C("danger")), style.NoShrink(true), style.Margin(2, 0, 0, 0))
		ui.Column().Key("words").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
			theme.Text(file, "ui").Style(style.FontWeight(500), style.TextColor(theme.C("ink")), style.SingleLine(true))
			theme.Text(text, "secondary").Style(style.TextColor(theme.C("ink")))
		})
	})
}

// themeFallbackNote says that the chosen theme is not there: its file is gone
// or refused, and Sona's own shows until it is back.
func themeFallbackNote() {
	missing := func() bool {
		theme.CurrentLook()
		return theme.Requested() != theme.Active().ID
	}
	ui.Show(missing, func() {
		want := theme.Requested()
		ui.Row().Key("fallback").Style(style.Gap(6), style.Align(style.Start), style.Margin(6, 0, 0, 0), style.MaxWidth(rowTextWidth)).Role(ui.RoleStatus).Children(func() {
			ui.Icon(theme.Icon("circle-alert")).Key("icon").Style(style.FontSize(14), style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0), style.NoShrink(true))
			theme.Text(i18n.T("The theme “{id}” isn't available, so Sona's own is showing. It comes back with its file.", "id", want), "secondary").
				Style(style.TextColor(theme.C("ink-muted")), style.Shrink(1), style.MinWidth(0))
		})
	})
}

// themesFolderRow says where theme files go and opens the folder.
func (s *settings) themesFolderRow() {
	folder := s.themeService().Folder()
	s.row(rowOpts{
		ID: "themes-folder", Title: i18n.T("Your own themes"),
		Desc: i18n.T("Put a theme file, a .json, in {folder}. It shows here, and an edit shows as you save it.", "folder", folder), Ink: folder,
	}, func() ui.Element {
		return kit.Button(i18n.T("Open themes folder"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "folder-open"}).OnClick(s.openThemesFolder)
	})
}

// openThemesFolder opens the themes folder, which the service creates when it
// is not there yet; failure is a toast.
func (s *settings) openThemesFolder() {
	api := s.themeService()
	go func() {
		err := api.OpenFolder()
		s.env.Post(func() {
			if err != nil {
				kit.ToastErrorf(i18n.T("Couldn't open the themes folder"), i18n.ErrorMessage(err))
			}
		})
	}()
}

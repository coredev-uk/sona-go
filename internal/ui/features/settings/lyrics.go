package settings

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// translationLanguages are the languages offered for translations ("" is
// the Apple Music account's).
var translationLanguages = []string{
	"ar", "de", "en", "es", "fr", "he", "hi", "id", "it", "ja", "ko", "nl", "pl", "pt", "pt-BR", "ru", "sv", "th",
	"tr", "uk", "vi", "zh-Hans", "zh-Hant",
}

const accountLanguage = "account"

// moveProvider is the list with the provider at from moved one place up
// (-1) or down (1); unchanged at an end (lyrics-order.ts).
func moveProvider(list []config.LyricsProvider, from, dir int) []config.LyricsProvider {
	next := slices.Clone(list)
	to := from + dir
	if to < 0 || to >= len(list) {
		return next
	}
	next[from], next[to] = next[to], next[from]
	return next
}

// languageName is the language's name in the interface's language; the tag
// when it can't be named.
func languageName(tag string) string {
	t, err := language.Parse(tag)
	if err != nil {
		return tag
	}
	if n := display.Languages(language.Make(i18n.Locale())).Name(t); n != "" {
		return n
	}
	return tag
}

// translationItems are the select's items: the account's language, then
// the languages named in the UI locale and collator-sorted; a saved tag
// outside the list is appended.
func translationItems(saved string) []kit.SelectItem {
	tags := slices.Clone(translationLanguages)
	if saved != "" && !slices.Contains(tags, saved) {
		tags = append(tags, saved)
	}
	type named struct{ tag, name string }
	list := make([]named, len(tags))
	for i, t := range tags {
		list[i] = named{t, languageName(t)}
	}
	col := i18n.Collator()
	slices.SortStableFunc(list, func(a, b named) int { return col.CompareString(a.name, b.name) })
	items := []kit.SelectItem{kit.SelectOption(accountLanguage, i18n.T("Your Apple Music language"))}
	for _, l := range list {
		items = append(items, kit.SelectOption(l.tag, l.name))
	}
	return items
}

// lyricsState is the sources' move buttons made now, by "id:direction", to
// put the focus back on one after a move.
type lyricsState struct{ buttons map[string]ui.Element }

type lyricsAbout struct{ name, about string }

func lyricsSource(id string) lyricsAbout {
	switch id {
	case config.LyricsApple:
		return lyricsAbout{i18n.T("Apple Music"), i18n.T("Word-by-word and line-by-line lyrics, with translations and pronunciation.")}
	case config.LyricsMusixmatch:
		return lyricsAbout{i18n.T("Musixmatch"), i18n.T("Word-by-word and line-by-line lyrics, with translations from its community.")}
	case config.LyricsLRCLIB:
		return lyricsAbout{i18n.T("LRCLIB"), i18n.T("Line-by-line lyrics from an open, shared database.")}
	case config.LyricsNetEase:
		return lyricsAbout{i18n.T("NetEase Cloud Music"), i18n.T("Line-by-line lyrics, strongest for Chinese, Japanese and Korean music.")}
	}
	return lyricsAbout{name: id}
}

// lyricsGroup is Settings → Playback → Lyrics: the sources in order with
// their switches, word-by-word timing, and the translation language.
func (s *settings) lyricsGroup(st func() config.Settings) {
	s.group("playback-lyrics", i18n.T("Lyrics"),
		i18n.T("Sona asks every source that's on and shows the lyrics with the finest timing: word by word, then line by line, then plain text. A source higher in the list wins a tie."),
		func() {
			s.lyricsSources(st)
			s.switchRow(rowOpts{
				ID:    "lyrics-word-timing",
				Title: i18n.T("Prefer word-by-word lyrics"),
				Desc:  i18n.T("Lyrics timed word by word win over line-by-line lyrics from a source higher in the list."),
			}, func() bool { return st().Lyrics.PreferWordTiming }, false, func(on bool) {
				s.save(func(x *config.Settings) { x.Lyrics.PreferWordTiming = on })
			})
			value := func() string {
				if l := st().Lyrics.TranslationLanguage; l != "" {
					return l
				}
				return accountLanguage
			}
			s.selectRow(rowOpts{
				ID:    "lyrics-translation",
				Title: i18n.T("Lyrics translation"),
				Desc:  i18n.T("Shown under each line where a source has a translation into this language."),
			}, value, func() []kit.SelectItem { return translationItems(st().Lyrics.TranslationLanguage) }, false, func(v string) {
				if v == accountLanguage {
					v = ""
				}
				s.save(func(x *config.Settings) { x.Lyrics.TranslationLanguage = v })
			})
		})
}

// lyricsSources is the list labelled Lyrics sources (the find target). Its
// rows are keyed by source, so a move reorders them and the focus stays on
// the button that moved one.
func (s *settings) lyricsSources(st func() config.Settings) {
	const id = "lyrics-sources"
	ls := stateOf[lyricsState](s, "lyrics")
	if ls.buttons == nil {
		ls.buttons = map[string]ui.Element{}
	}
	s.seen[id] = true
	ids := ui.NewMemoFunc(func() []string {
		var ids []string
		for _, p := range st().Lyrics.Providers {
			ids = append(ids, p.ID)
		}
		return ids
	}, slices.Equal)
	// at is where a source stands now, enabled whether it is on.
	at := func(pid string) int {
		return slices.IndexFunc(st().Lyrics.Providers, func(p config.LyricsProvider) bool { return p.ID == pid })
	}
	enabled := func(pid string) bool {
		if i := at(pid); i >= 0 {
			return st().Lyrics.Providers[i].Enabled
		}
		return false
	}
	var first ui.Element
	list := ui.Column().Style(style.Width(style.Fill)).Role(ui.RoleList).Label(i18n.T("Lyrics sources"))
	s.wash(list, id)
	list.Children(func() {
		ui.For(ids, func(pid string) string { return pid }, func(pid string) {
			about := lyricsSource(pid)
			ui.Column().Style(style.Width(style.Fill)).Role(ui.RoleListItem).Children(func() {
				s.line()
				ui.Row().Key("item").Style(style.Width(style.Fill), style.Padding(rowPadY, 0), style.Align(style.Center), style.Gap(24)).Children(func() {
					ui.Column().Key("text").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(rowTextWidth)).Children(func() {
						theme.Text(about.name, "label").Style(style.TextColor(theme.C("ink")))
						if about.about != "" {
							theme.Text(about.about, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0))
						}
					})
					ui.Row().Key("controls").Style(style.NoShrink(true), style.Align(style.Center), style.Gap(4)).Children(func() {
						for _, dir := range []int{-1, 1} {
							icon, label := "chevron-up", i18n.T("Move {name} up", "name", about.name)
							off := func() bool { return at(pid) <= 0 }
							if dir == 1 {
								icon, label = "chevron-down", i18n.T("Move {name} down", "name", about.name)
								off = func() bool { return at(pid) >= len(ids.Get())-1 }
							}
							key := pid + ":" + strconv.Itoa(dir)
							b := kit.IconButton(icon, label, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Disabled: off})
							b.OnClick(func() { s.moveLyrics(ls, pid, dir) })
							ls.buttons[key] = b
							ui.OnCleanup(func() {
								if ls.buttons[key] == b {
									delete(ls.buttons, key)
								}
							})
						}
						on := bound(func() bool { return enabled(pid) })
						sw := kit.Switch(on, kit.SwitchOpts{A11yLabel: about.name}).Style(style.Margin(0, 0, 0, 12)).Description(about.about).OnChange(func() {
							v := on.Peek()
							s.save(func(x *config.Settings) {
								for j := range x.Lyrics.Providers {
									if x.Lyrics.Providers[j].ID == pid {
										x.Lyrics.Providers[j].Enabled = v
									}
								}
							})
						})
						if isNone(first) {
							first = sw
						}
					})
				})
			})
		})
	})
	s.land(id, list, ui.Element{}, &first)
}

// moveLyrics moves a source one place and keeps the focus on the button
// that moved it, or on its other button once the row reaches an end.
func (s *settings) moveLyrics(ls *lyricsState, id string, dir int) {
	var key string
	s.save(func(x *config.Settings) {
		i := slices.IndexFunc(x.Lyrics.Providers, func(p config.LyricsProvider) bool { return p.ID == id })
		if i < 0 {
			return
		}
		to := i + dir
		if to < 0 || to >= len(x.Lyrics.Providers) {
			return
		}
		x.Lyrics.Providers = moveProvider(x.Lyrics.Providers, i, dir)
		d := dir
		if to == 0 || to == len(x.Lyrics.Providers)-1 {
			d = -dir
		}
		key = id + ":" + strconv.Itoa(d)
	})
	if key == "" {
		return
	}
	// The row has moved by the next frame: the button is the one now enabled.
	s.env.Post(func() {
		ui.Flush()
		if b, ok := ls.buttons[key]; ok {
			b.Focus()
		}
	})
}

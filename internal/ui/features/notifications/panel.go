package notifications

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// entriesMax is the most the panel's list grows to before it scrolls.
const entriesMax = 392

// panel is the centre: its title and Clear all, the live rows, the entries
// and the modules' foot lines. With nothing live and no entries it says so
// in one quiet block instead of an empty list. It is made each time the
// popover opens and follows the entries and the statuses.
func (f *feature) panel(acts []module.Activity, statuses *ui.Memo[[]module.ActivityStatus], list *ui.Memo[services.Notifications]) {
	live := func() bool {
		st := statuses.Get()
		for i, a := range acts {
			if st[i].Shown && a.Build != nil {
				return true
			}
		}
		return false
	}
	items := func() []services.Notification { return list.Get().Items }
	has := func() bool { return len(list.Get().Items) > 0 }
	ui.Column().Key("notices:panel").Style(s.Width(s.Fill)).Role(ui.RoleGroup).Label(i18n.T("Notifications")).Children(func() {
		ui.Row().Key("notices:head").Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 4, 0, 8), s.Margin(0, 0, 8, 0), s.Align(s.Center)).Children(func() {
			theme.Text(i18n.T("Notifications"), "heading").Style(s.TextColor(theme.C("ink")), s.Grow(1)).Role(ui.RoleHeading)
			ui.Show(has, func() {
				kit.Button(i18n.T("Clear all"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("notices:clear").OnClick(f.clear)
			})
		})
		ui.Show(live, func() {
			ui.Column().Key("notices:live").Style(s.Width(s.Fill), s.Gap(4), s.Margin(0, 0, 8, 0)).Children(func() {
				for i, a := range acts {
					if a.Build == nil {
						continue
					}
					ui.Show(func() bool { return statuses.Get()[i].Shown }, a.Build)
				}
			})
		})
		ui.Show(has, func() {
			bars := ui.NewScrollState()
			ui.ScrollView().Key("notices:scroll").TrackScroll(bars).Style(s.Width(s.Fill), s.MaxHeight(entriesMax), kit.BarRoom(0, bars)).Children(func() {
				ui.Column().Key("notices:list").Style(s.Width(s.Fill), s.Gap(2)).Role(ui.RoleList).Label(i18n.T("Notifications")).Children(func() {
					now := f.now()
					ui.For(items, func(n services.Notification) int64 { return n.ID }, func(n services.Notification) { f.entry(n, now) })
				})
			})
		}, func() {
			ui.Show(func() bool { return !live() }, func() {
				ui.Column().Key("notices:empty").Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Padding(20, 16, 24)).Children(func() {
					theme.Text(i18n.T("Nothing new"), "label").Style(s.TextColor(theme.C("ink")))
					theme.Text(i18n.T("Releases you asked to hear about, and anything that needs you, show up here."), "sub").
						Style(s.TextColor(theme.C("ink-muted")), s.TextAlign(s.Center), s.Width(s.Fill))
				})
			})
		})
		for _, a := range acts {
			if a.Foot != nil {
				a.Foot()
			}
		}
	})
}

// entry is one entry: its picture (the cover, or the kind's glyph on a
// --hover tile), the words, and at the trailing end when it happened, which
// the Dismiss button replaces while the row is under the pointer or holds
// the focus. Choosing the words opens what the entry is about. A new entry
// has its title at 600 and a dot after its time.
func (f *feature) entry(n services.Notification, now time.Time) {
	w := words(n)
	tk := theme.Current()
	fresh := f.fresh[n.ID] || !n.Read
	row := ui.Row().Key("notice:"+strconv.FormatInt(n.ID, 10)).Style(s.Width(s.Fill), s.Gap(4), s.Radius(tk.Radius["md"]), s.Align(s.Center)).Role(ui.RoleListItem)
	hot := kit.HoverRow(row)
	row.Children(func() {
		openStyle := []s.Attr{s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(8), s.Gap(12), s.Radius(tk.Radius["md"]), s.Align(s.Start), s.Justify(s.Start)}
		if n.Target.Kind != "" {
			openStyle = append(openStyle, s.Cursor(s.CursorPointer))
		}
		open := ui.ButtonBase().Key("open").Style(openStyle...).Label(w.title).Description(w.detail)
		open.Children(func() {
			f.picture(n, w)
			ui.Column().Key("words").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				weight := 500
				if fresh {
					weight = 600
				}
				theme.Text(w.title, "body").Style(s.TextColor(theme.C("ink")), s.Width(s.Fill), s.MaxLines(2), s.FontWeight(weight))
				if w.detail != "" {
					theme.Text(w.detail, "sub").Style(s.TextColor(theme.C("ink-muted")), s.Width(s.Fill), s.MaxLines(2))
				}
			})
		})
		open.OnClick(func() {
			f.follow(n.Target)
		})
		// The time sets the column's width; Remove sits over it at the end.
		ui.Box().Key("end").Style(s.NoShrink(true), s.MinWidth(32), s.AlignSelf(s.Stretch), s.Padding(10, 8, 0, 4)).Children(func() {
			when := ui.Row().Key("when").Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				theme.Figures(i18n.RelativeTime(time.UnixMilli(n.CreatedAt), now), "meta").
					Style(s.TextColor(theme.C("ink-faint")), s.SingleLine(true))
				if fresh {
					ui.Box().Key("new").Style(s.Width(6), s.Height(6), s.Radius(tk.Radius["full"]), s.Background(theme.C("ink")), s.NoShrink(true))
				}
			})
			kit.Fade(when, func() bool { return !hot() })
			// Named by the entry, so no two Remove buttons share a name.
			x := kit.IconButton("x", i18n.T("Remove “{title}”", "title", w.title), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("dismiss")
			x.Style(s.Position(s.Absolute), s.Top(6), s.Right(4))
			kit.Fade(x, hot)
			x.OnClick(func() { f.dismiss(n.ID) })
		})
	})
}

// picture is an entry's 32px leading picture: the cover where it has one,
// else the kind's glyph on a --hover tile.
func (f *feature) picture(n services.Notification, w entryWords) {
	if n.Art.Small != "" {
		kit.Artwork(f.env.Art, n.Art.Small, 32, kit.ArtOpts{Edge: true}).Key("art")
		return
	}
	ui.Box().Key("glyph").Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(theme.Current().Radius["md"]), s.Background(theme.C("hover")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(theme.Icon(w.icon)).Key("icon").Style(s.FontSize(16), s.TextColor(theme.C("ink-muted")))
	})
}

// entryWords is how an entry reads.
type entryWords struct {
	title, detail, icon string
}

// words words an entry in the interface's language. Go keeps only the kind
// and the names.
func words(n services.Notification) entryWords {
	switch n.Kind {
	case services.NoticeReleaseOut:
		return entryWords{
			// translators: Notification: an album the person asked to be reminded of has come out.
			title:  i18n.T("{album} is out", "album", n.Subject),
			detail: n.Artist,
			icon:   "disc-3",
		}
	case services.NoticeNewReleases:
		if n.Count == 1 {
			return entryWords{title: n.Subject, detail: newReleaseLine(n.Variant, n.Artist), icon: "disc-3"}
		}
		return entryWords{
			title:  i18n.T("{n, plural, one {# new release from your artists} other {# new releases from your artists}}", "n", n.Count),
			detail: i18n.T("They're on For You."),
			icon:   "disc-3",
		}
	case services.NoticeAddonOff:
		return entryWords{
			title:  i18n.T("{name} was switched off", "name", n.Subject),
			detail: i18n.T("It stopped several times in a row. Settings → Add-ons has its log."),
			icon:   "puzzle",
		}
	}
	return entryWords{title: n.Subject, detail: n.Artist, icon: "bell"}
}

// newReleaseLine is the line under a new release: what it is and whose.
func newReleaseLine(kind, artist string) string {
	switch kind {
	case services.ReleaseSingle:
		return i18n.T("New single from {artist}", "artist", artist)
	case services.ReleaseEP:
		return i18n.T("New EP from {artist}", "artist", artist)
	}
	return i18n.T("New album from {artist}", "artist", artist)
}

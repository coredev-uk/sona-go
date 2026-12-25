package settings

import (
	"maps"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/devstate"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The page's geometry (Settings.tsx): a 240 DIP index column and content up
// to 800 DIP, below 960 DIP of the page's own width (the window's less the
// sidebar) the index wraps above the content, and the index is held in view
// only where the window is also 700 DIP tall.
const (
	indexWidth   = 240
	contentWidth = 960
	indexGap     = 48
	narrowWidth  = kit.PageNarrow
	stickyHeight = 700
)

// pageLayout is how the page lays out: below 960 DIP of its own width the
// index wraps above the section (narrow), the index is held in view only
// where the window is also 700 DIP tall (sticky), and the section's column
// keeps a left margin for its groups' headings where it has the room (wide).
type pageLayout struct{ narrow, sticky, wide bool }

// page is SettingsPage: the index (title, Find a setting, the section list)
// and the section, in a scroll container. Choosing a section replaces the
// history entry, so Back leaves Settings instead of stepping through the
// sections: the page stays, and follows the route's section. A /settings
// with no section (Ctrl+,, the sidebar, the command palette) opens the
// section shown last in this run.
func (s *settings) page(r *ui.Route) {
	c := ui.Current()
	s.win = c
	s.open()
	sec := ui.NewMemo(func() string {
		section := r.Query("section")
		if !slices.Contains(sections, section) {
			return s.last
		}
		return section
	})
	// The retired Account section: the account lives in the top bar's
	// menu now; an old link opens its dialog over Settings.
	ui.Watch(func() string { return r.Query("section") }, func(q, _ string) {
		if q == "account" {
			s.env.Post(func() {
				s.env.Surfaces.OpenAccount()
				s.env.Nav.Replace(settingsPath)
			})
		}
	})
	ui.Watch(sec.Get, func(section, prev string) {
		s.last = section
		if prev != "" {
			s.pos.ScrollTo(0, 0) // another section: from its top
		}
	})

	// The page's own width is measured on a box that stays: the sidebar
	// takes its share of the window, so the window's width overstates the
	// room the page has.
	outer := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0))
	pageSize, winSize := outer.Size(), c.Size()
	layout := ui.NewMemo(func() pageLayout {
		w := pageSize.Get().Width
		if w == 0 {
			w = winSize.Get().Width // before the first layout
		}
		tk := theme.Current()
		narrow := w <= narrowWidth
		gutter := tk.Metric["gutter"]
		if narrow {
			gutter = tk.Metric["gutter-narrow"]
		}
		// The section's column beside the index: what is left of the page
		// after both gutters, the scrollbar, the index and its gap.
		return pageLayout{
			narrow: narrow,
			sticky: !narrow && winSize.Get().Height >= stickyHeight,
			wide:   !narrow && min(contentWidth, w-2*gutter-tk.Metric["scrollbar"]-indexWidth-indexGap) >= marginRoom,
		}
	})
	sums := ui.NewMemoFunc(s.summaries, maps.Equal)

	devstate.Scroll(s.pos)
	outer.Children(func() {
		ui.DynamicOn(layout.Get, func(l pageLayout) {
			s.wide, s.narrow = l.wide, l.narrow
			tk := theme.Current()
			gutter := tk.Metric["gutter"]
			if l.narrow {
				gutter = tk.Metric["gutter-narrow"]
			}
			scrollbar := tk.Metric["scrollbar"]
			index := func() { s.index(sec, sums, l.narrow) }
			content := func() {
				ui.DynamicOn(sec.Get, func(section string) { s.content(section, l.narrow) })
			}
			switch {
			case l.sticky:
				ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0), style.Padding(kit.PagePadTop, 0, 0, gutter), style.Gap(indexGap)).Children(func() {
					// The index scrolls on its own: Find's results are longer than
					// the column at 700-810 DIP of height.
					bars := ui.NewScrollState()
					ui.ScrollView().Key("index").TrackScroll(bars).Style(style.Width(indexWidth), style.NoShrink(true), style.MinHeight(0), style.Height(style.Fill), kit.BarRoom(0, bars)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, kit.PagePadBottom, 0)).Children(index)
					})
					ui.ScrollView().Key("section").TrackScroll(s.pos).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.MaxWidth(contentWidth+gutter+scrollbar), style.Padding(0, gutter+scrollbar, kit.PagePadBottom, 0)).Children(content)
					})
				})
			case l.narrow:
				ui.ScrollView().TrackScroll(s.pos).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0)).Children(func() {
					ui.Column().Style(style.Padding(kit.PagePadTop, gutter+scrollbar, kit.PagePadBottom, gutter), style.Gap(24)).Children(func() {
						index()
						content()
					})
				})
			default:
				ui.ScrollView().TrackScroll(s.pos).Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0)).Children(func() {
					ui.Row().Style(style.Padding(kit.PagePadTop, gutter+scrollbar, kit.PagePadBottom, gutter), style.Gap(indexGap), style.Align(style.Start)).Children(func() {
						ui.Column().Key("index").Style(style.Width(indexWidth), style.NoShrink(true)).Children(index)
						ui.Column().Key("section").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(contentWidth)).Children(content)
					})
				})
			}
		})
	})
}

// content is the section: a region named by its h2 (the name only a screen
// reader hears below 960 DIP, where the wrapped list names it).
func (s *settings) content(section string, narrow bool) {
	title := sectionTitle(section)
	ui.Column().Key("content:" + section).Style(style.Width(style.Fill)).Role(ui.RoleGroup).Label(title).Children(func() {
		if narrow {
			theme.Text(title, "page").Style(style.Width(0), style.Height(0), ui.LiveOpacity(float32(0))).Role(ui.RoleHeading).Level(2) // sr-only
		} else {
			// The document's masthead: the section's name over one ink rule;
			// the groups' margins and the rows' hairlines hang from it.
			theme.Text(title, "title").Style(style.TextColor(theme.C("ink")), style.Margin(0, 0, 12, 0)).Role(ui.RoleHeading).Level(2)
			// Every section but Shortcuts opens on a row whose own hairline
			// would sit under this rule: that line is skipped (s.line), so
			// the section has one rule and the row's padding is the air.
			s.ruled = section != secShortcuts
			gap := float32(16)
			if s.ruled {
				gap = 0
			}
			ui.Box().Key("masthead").Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(theme.C("ink")), style.Margin(0, 0, gap, 0))
		}
		switch section {
		case secGeneral:
			s.general()
		case secPlayback:
			s.playback()
		case secAppearance:
			s.appearance()
		case secConnections:
			s.connections()
		case secAddons:
			s.addonsSection()
		case secShortcuts:
			s.shortcutsSection()
		case secStorage:
			s.storage()
		case secDiagnostics:
			s.diagnostics()
		}
		s.ruled = false
	})
}

// sectionIcon is each section's 16 DIP Lucide icon in the index (the theme
// has no sliders-horizontal, palette, plug, hard-drive or stethoscope).
var sectionIcon = map[string]string{
	secGeneral:     "sliders-vertical",
	secPlayback:    "play",
	secAppearance:  "moon",
	secConnections: "link-2",
	secAddons:      "square-terminal",
	secShortcuts:   "keyboard",
	secStorage:     "folder-closed",
	secDiagnostics: "badge-check",
}

// index is the page's index column: its title, Find a setting and the
// section list (or, while the field holds a query, what it found).
func (s *settings) index(sec *ui.Memo[string], sums *ui.Memo[map[string]string], narrow bool) {
	s.findPanel(narrow, func() { s.sectionList(sec, sums, narrow) })
}

// sectionList is the nav of sections: each section's name over its state in
// one line (summaries.go). Below 960 DIP it wraps horizontally and the
// summary is for assistive technology only.
func (s *settings) sectionList(sec *ui.Memo[string], sums *ui.Memo[map[string]string], narrow bool) {
	var list ui.Element
	if narrow {
		list = ui.Row().Key("sections").Style(style.Width(style.Fill), style.Gap(2), style.Wrap(true))
	} else {
		list = ui.Column().Key("sections").Style(style.Width(style.Fill), style.Gap(2))
	}
	list.Role(ui.RoleList).Label(i18n.T("Settings sections"))
	list.Children(func() {
		for _, id := range sections {
			// Each link is made again as it turns current or stops being: the
			// current page is a property the link is given as it is made.
			ui.DynamicOn(func() bool { return sec.Get() == id }, func(on bool) { s.sectionLink(id, on, narrow, sums) })
		}
	})
}

// sectionLink is one link of the section list. The click that chose a
// section leaves the focus on the link that is current then.
func (s *settings) sectionLink(id string, on, narrow bool, sums *ui.Memo[map[string]string]) {
	sum := func() string { return sums.Get()[id] }
	title := sectionTitle(id)
	ink, muted := theme.C("ink"), theme.C("ink-muted")
	b := ui.ButtonBase().Key("nav:"+id).Role(ui.RoleLink).Label(title).Description(sum).Style(
		style.Radius(theme.Current().Radius["md"]), style.MinHeight(32), style.Padding(6, 12), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer))
	if on {
		b.Current(ui.CurrentPage).Style(style.Background(theme.C("active")), style.TextColor(ink))
	} else {
		b.Style(style.TextColor(muted), style.Hover(style.Background(theme.C("hover")), style.TextColor(ink)))
	}
	if narrow {
		b.Style(style.PaddingX(10))
	} else {
		b.Style(style.Width(style.Fill))
	}
	keepfocus.Mark(b, "settings.nav."+id)
	if s.navFocus == id {
		s.navFocus = ""
		b.AutoFocus()
	}
	b.OnClick(func() {
		if !on {
			s.navFocus = id
			s.env.Nav.Replace(settingsPath + "?section=" + id)
		}
	})
	b.Children(func() {
		ui.Row().Key("in:"+id).Style(style.Shrink(1), style.MinWidth(0), style.Gap(10), style.Align(style.Start)).Children(func() {
			ui.Icon(theme.Icon(sectionIcon[id])).Key("icon:"+id).Style(style.FontSize(16), style.NoShrink(true), style.Margin(2, 0, 0, 0))
			ui.Column().Key(id).Style(style.Shrink(1), style.MinWidth(0)).Children(func() {
				theme.Text(title, "label")
				if !narrow {
					ui.Show(func() bool { return sum() != "" }, func() {
						theme.Text(sum, "meta").Style(style.TextColor(muted), style.MaxLines(2))
					})
				}
			})
		})
	})
}

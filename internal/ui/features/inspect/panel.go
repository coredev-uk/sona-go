package inspect

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// dialogWidth is the panel's widest: wide enough for a ledger's 200 DIP label
// column beside a long URL.
const dialogWidth = 960

// panel is the dialog: a header with the item, tabs, the tab chosen and a foot.
// It is an Operate surface in the house style: the neutral board, one grotesque
// with tabular figures, structure by 1 DIP rules and indentation guides, no
// colour but the tokens (docs/design.md, "Item inspector"). The dialog is made
// once; its content is made as it opens and follows the report.
func (in *inspector) panel() {
	size := ui.Current().Size()
	kit.DialogFunc(in.open, func() kit.DialogOpts {
		return kit.DialogOpts{
			Title:       i18n.T("Inspect {name}", "name", in.item.Name()),
			Description: i18n.T("What Sona mapped for this item, what Apple sent, and what an add-on receives"),
			HideHeader:  true, MaxWidth: dialogWidth, Top: max(size.Peek().Height*0.04, 12), Padding: 0, Gap: 0, Bare: true,
		}
	}, func() {
		// Ctrl+F gives the filter of the tab shown the focus.
		ui.Shortcut(ui.Ctrl, ui.KeyF, func() {
			if in.filter != nil {
				in.filter()
			}
		})
		// A tab that has nothing falls back to Overview.
		ui.Watch(func() string { return strings.Join(in.reasons(), "\x00") }, func(string, string) {
			if in.reasons()[in.tab.Peek()] != "" {
				in.tab.Set(tabOverview)
			}
		})
		ui.Dynamic(func() { in.header() })
		in.rule("rule-head")
		in.tabBar()
		in.rule("rule-tabs")
		in.body(size)
		in.rule("rule-body")
		in.foot()
	})
}

// bodyHeight is the room the tab's content has: what the window leaves after
// the header, tabs and foot, at least 260 and at most 600.
func bodyHeight(wh float32) float32 { return min(max(wh-300, 260), 600) }

func (in *inspector) rule(key string) {
	ui.Box().Key(key).Style(style.Height(1), style.Width(style.Fill), style.NoShrink(true), style.Background(theme.C("line")))
}

// header is the item: its artwork at 56 DIPs, its name at the dialog title
// size, its kind and subtitle, the IDs as chips, and the link to Apple Music.
// It reads the report: the caller makes it again as that changes.
func (in *inspector) header() {
	in.ver.Track()
	ui.Row().Key("head").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(20, 56, 16, 24), style.Gap(16), style.Align(style.Start)).Children(func() {
		kit.Artwork(in.env.Art, artSource(in.item), 56, kit.ArtOpts{Edge: true, Round: in.item.Kind == kit.KindArtist}).Key("art")
		ui.Column().Key("who").Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			theme.Text(in.item.Name(), "heading").Key("name").Style(style.FontSize(18), style.FixedLineHeight(24), style.FontWeight(600), style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
			theme.Text(metaLine(in.item), "secondary").Key("meta").Style(style.TextColor(theme.C("ink-muted")))
			if chips := in.chipsOf(); len(chips) > 0 {
				ui.Row().Key("chips").Style(style.Wrap(true), style.Gap(6), style.Margin(4, 0, 0, 0)).Role(ui.RoleGroup).Label(i18n.T("IDs")).Children(func() {
					for _, ch := range chips {
						in.chip(ch)
					}
				})
			}
		})
		if link := in.report.URL; link != "" {
			kit.Button(i18n.T("Open in Apple Music"), kit.ButtonOpts{
				Variant: kit.Outline, Size: kit.SizeSM, Icon: "external-link", IconAfter: true,
			}).Key("apple").OnClick(func() { in.openLink(link) })
		}
	})
}

// chip is an ID as a small button: a click copies the value and says so.
func (in *inspector) chip(ch chip) {
	b := ui.ButtonBase().Key("chip:"+ch.label).Style(style.Height(24), style.Padding(0, 8, 0, 8), style.Gap(6), style.Align(style.Center), style.Radius(theme.Current().Radius["md"]), style.BorderWidth(1), style.BorderColor(theme.C("control-line")),
		style.Hover(style.Background(theme.C("hover")))).Label(i18n.T("Copy {label} {id}", "label", ch.label, "id", ch.value))
	b.Children(func() {
		theme.Text(ch.label, "meta").Key("l").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true)).Unselectable()
		theme.Figures(ch.value, "meta").Key("v").Style(style.TextColor(theme.C("ink")), style.SingleLine(true))
	})
	b.OnClick(func() {
		in.copy(ch.value, i18n.T("Copied {id}", "id", ch.value))
	})
}

// tabBar is the tabs, and beside them the choice of ledger or JSON for
// Overview.
func (in *inspector) tabBar() {
	ui.Row().Key("tabbar").Style(style.Width(style.Fill), style.NoShrink(true), style.Height(48), style.Padding(0, 24), style.Gap(12), style.Align(style.Center)).Children(func() {
		// Which tabs are offered is read as the tabs are made: they are made
		// again as that changes.
		ui.DynamicOn(func() string { return strings.Join(in.reasons(), "\x00") }, func(string) {
			kit.Tabs(in.tab, tabLabels(), kit.TabsOpts{
				Line: true, A11yLabel: i18n.T("Inspector sections"), Reasons: in.reasons(),
			}).Key("tabs")
		})
		ui.Box().Key("space").Style(style.Grow(1))
		ui.Show(func() bool {
			in.ver.Track()
			return in.tab.Get() == tabOverview && in.data != nil && in.data.mapped != nil
		}, func() {
			kit.Tabs(in.view, []string{i18n.T("Ledger"), i18n.T("JSON")}, kit.TabsOpts{A11yLabel: i18n.T("Overview as")}).Key("view")
		})
	})
}

// body is the tab's content in a box of a fixed height, so the dialog does not
// change size as tabs and data come and go.
func (in *inspector) body(size ui.Reader[ui.Size]) {
	ui.Column().Key("body").Style(style.Width(style.Fill), style.NoShrink(true),
		style.Height(func() float32 { return bodyHeight(size.Get().Height) })).
		Role(ui.RoleTabPanel).Label(func() string { return tabLabels()[in.tab.Get()] }).Children(func() {
		ui.Dynamic(func() {
			in.ver.Track()
			in.tab.Get()
			in.view.Get()
			switch {
			case in.err != nil:
				in.failure()
			case in.loading || in.data == nil:
				in.skeleton()
			default:
				in.tabBody()
			}
		})
	})
}

func (in *inspector) tabBody() {
	d := in.data
	switch in.tab.Peek() {
	case tabOverview:
		if in.view.Peek() == 1 && d.mapped != nil {
			in.treeView(d.mapped, "", i18n.T("Mapped item"))
			return
		}
		in.ledger(&in.lists[0], d.overview, i18n.T("Mapped item"))
	case tabApple:
		in.treeView(d.apple, i18n.T("{source} · {key}", "source", i18n.T("Go's catalogue cache"), "key", in.report.RawKey), i18n.T("Apple's resource"))
	case tabLibrary:
		in.ledger(&in.lists[1], d.library, i18n.T("Library row"))
	case tabAddon:
		in.treeView(d.addon, i18n.T("Exactly what an add-on is sent for this item. Add-ons never see private listens or previews; this is your own inspection, so it shows the item regardless."), i18n.T("What an add-on gets"))
	}
}

// skeleton is the final layout as flat bars: a ledger's rows.
func (in *inspector) skeleton() {
	ui.Column().Key("loading").Style(style.Width(style.Fill), style.Grow(1), style.Padding(8, 24)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		for i := range 9 {
			ui.Row().Key("sk"+strconv.Itoa(i)).Style(style.Width(style.Fill), style.Height(36), style.Gap(24), style.Align(style.Center)).Children(func() {
				kit.Bar(120, 12)
				kit.Bar(float32(180+(i*53)%260), 12)
			})
		}
	})
}

// failure is the error inside the tab it failed in, with Retry. The words are
// the code's, never Go's own text.
func (in *inspector) failure() {
	ui.Column().Key("failure").Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Role(ui.RoleAlert).Children(func() {
		theme.Glyph("circle-alert", 16, theme.GlyphOpts{Color: theme.C("danger")})
		theme.Text(i18n.T("Couldn't read this item"), "heading").Key("t").Style(style.TextColor(theme.C("ink")))
		theme.Text(i18n.ErrorMessage(in.err), "secondary").Key("d").Style(style.TextColor(theme.C("ink-muted")))
		kit.Button(i18n.T("Retry"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "refresh-cw"}).Key("retry").OnClick(in.load)
	})
}

// foot is the keys of the view and the two copies: the current tab, and
// everything, as JSON.
func (in *inspector) foot() {
	ui.Row().Key("foot").Style(style.Width(style.Fill), style.NoShrink(true), style.Height(52), style.Padding(0, 24), style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Row().Key("hints").Style(style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
			selOK := func() bool { return in.selection().ok() }
			// Each is a button for the row chosen, with its key beside it.
			act := func(key, label, chord string, run func(sel selection)) {
				ui.Row().Key("act:"+key).Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					kit.Button(label, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Disabled: func() bool { return !selOK() }}).Key("b").
						OnClick(func() { run(in.selection()) })
					kit.Keycaps(chord)
				})
			}
			ui.Show(func() bool { return in.selection().link() != "" }, func() {
				ui.Row().Key("act:open").Style(style.NoShrink(true)).Children(func() {
					kit.Button(i18n.T("Open"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Icon: "external-link"}).Key("b").
						OnClick(func() { in.openLink(in.selection().link()) })
				})
			})
			act("value", i18n.T("Copy value"), "Enter", func(sel selection) { in.copy(sel.value(), i18n.T("Copied")) })
			act("path", i18n.T("Copy path"), "Ctrl+Shift+C", func(sel selection) { in.copy(sel.path(), i18n.T("Copied path")) })
			ui.Show(func() bool { return in.treeShown() != nil }, func() {
				ui.Row().Key("hint:find").Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					kit.Keycaps("Ctrl+F")
					theme.Text(i18n.T("Filter"), "meta").Key("l").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
				})
			})
		})
		ready := func() bool { in.ver.Track(); return in.err == nil && !in.loading && in.data != nil }
		kit.Button(i18n.T("Copy"), kit.ButtonOpts{
			Variant: kit.Outline, Size: kit.SizeSM, Icon: "copy",
			Disabled: func() bool { _, ok := in.tabText(); return !ready() || !ok },
			Tip:      i18n.T("Copy this tab as JSON"),
		}).Key("copy").OnClick(func() {
			text, _ := in.tabText()
			in.copy(text, i18n.T("Copied"))
		})
		kit.Button(i18n.T("Copy as JSON"), kit.ButtonOpts{
			Variant: kit.Default, Size: kit.SizeSM, Icon: "copy", Disabled: func() bool { return !ready() },
			Tip: i18n.T("Copy everything as JSON"),
		}).Key("copy-all").OnClick(func() { in.copy(in.asJSON(), i18n.T("Copied")) })
	})
}

// tabText is the current tab as JSON, and whether it has any.
func (in *inspector) tabText() (string, bool) {
	in.ver.Track()
	r := in.report
	var s string
	switch in.tab.Get() {
	case tabOverview:
		s = r.Mapped
	case tabApple:
		s = r.Raw
	case tabLibrary:
		s = r.Row
	case tabAddon:
		s = in.addonJSON()
	}
	return s, s != ""
}

// copy puts text on the clipboard and says so in a toast, or says the
// clipboard would not take it.
func (in *inspector) copy(text, done string) {
	if in.env.Copy != nil && in.env.Copy(text) {
		kit.ShowToast(kit.ToastSpec{Title: done})
		return
	}
	kit.ToastErrorf(i18n.ErrorText(services.CodeClipboard), "")
}

// openLink opens a link the user clicked, if it is one of the web's.
func (in *inspector) openLink(link string) {
	if !isWebLink(link) || in.env.OpenURL == nil {
		return
	}
	if err := in.env.OpenURL(link); err != nil {
		kit.ToastFailure(i18n.T("Couldn't open the link"), err)
	}
}

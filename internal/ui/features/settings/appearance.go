package settings

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// appearance is Settings → Appearance (AppearanceSection.tsx): the colours
// (the mode, the theme gallery, the folder of the user's own themes), then
// Reduce effects, Motion artwork and Keep motion on battery. Each control saves at once; kit's
// UpdateSettings applies the theme, the mode and Reduce effects as it does,
// so the window follows before Go has answered.
func (s *settings) appearance() {
	st := s.st
	// Until the settings are there the rows keep their places, disabled.
	off := func() bool { return !s.cfg().HasData }
	s.stack(func() {
		s.group("appearance-colours", i18n.T("Colours"), "", func() {
			s.modeRow(st, off)
			s.row(rowOpts{
				ID: "theme-gallery", Title: i18n.T("Theme"), Stacked: true,
				Desc:  i18n.T("The colours of the whole window. A theme also picks the colour that marks what plays."),
				Notes: func() { themeFallbackNote() },
			}, func() ui.Element { return s.themeGallery(off) })
			s.accentRow(off)
			s.themesFolderRow()
		})
		s.group("appearance-effects", i18n.T("Effects"), "", func() {
			s.switchRow(rowOpts{
				ID: "reduce-effects", Title: i18n.T("Reduce effects"),
				Desc: i18n.T("Solid surfaces instead of artwork colour washes, and no animation. Smoother on software rendering."),
			}, func() bool { return st().ReduceEffects }, off, func(on bool) {
				s.save(func(n *config.Settings) { n.ReduceEffects = on })
			})
			s.motionArtwork(st, off)
			s.keepMotionOnBattery(st, off)
		})
	})
}

// pinnedLook is the theme in use and whether it has one look only, followed
// (the look changes with the theme).
func pinnedLook() (*theme.Theme, bool, bool) {
	theme.CurrentLook()
	active := theme.Active()
	dark, pinned := active.Pinned()
	return active, dark, pinned
}

// modeRow is the appearance: light, dark, or the desktop's. A theme with one
// look only holds it, and the row says so.
func (s *settings) modeRow(st func() config.Settings, off func() bool) {
	desc := func() string {
		active, dark, pinned := pinnedLook()
		switch {
		case pinned && dark:
			return i18n.T("{theme} has a dark look only, so Sona stays dark with it.", "theme", themeName(active))
		case pinned:
			return i18n.T("{theme} has a light look only, so Sona stays light with it.", "theme", themeName(active))
		}
		return i18n.T("System follows your desktop's light or dark preference.")
	}
	disabled := func() bool { _, _, pinned := pinnedLook(); return off() || pinned }
	s.row(rowOpts{ID: "theme", Title: i18n.T("Mode"), Desc: desc},
		func() ui.Element { return s.themeChoice(func() string { return st().Theme }, disabled) })
}

// themeChoice is the mode as three segments, all in view at once (radio
// buttons: ←/→ move and choose, one Tab stop), instead of a menu that hides
// two of three choices. It returns the group, which Find focuses.
func (s *settings) themeChoice(value func() string, disabled func() bool) ui.Element {
	choices := [...]struct{ value, label string }{
		{config.ThemeSystem, i18n.T("System")},
		{config.ThemeLight, i18n.T("Light")},
		{config.ThemeDark, i18n.T("Dark")},
	}
	tk := theme.Current()
	sel := bound(func() string {
		if v := value(); v != "" {
			return v
		}
		return config.ThemeSystem
	})
	changed := func() {
		next := sel.Peek()
		if cur := value(); next != cur && (cur != "" || next != config.ThemeSystem) {
			s.save(func(n *config.Settings) { n.Theme = next })
		}
	}
	return ui.RadioGroup(func() {
		for _, ch := range choices {
			on := func() bool { return sel.Get() == ch.value }
			ink, muted, active := theme.C("ink"), theme.C("ink-muted"), theme.C("active")
			radio := ui.RadioBase(sel, ch.value).Key(ch.value).Label(ch.label).Disabled(disabled).OnChange(changed).Style(
				style.MinWidth(64), style.Padding(0, 12), style.Justify(style.Center), style.Align(style.Center), style.Radius(4), style.Cursor(style.CursorPointer),
				style.Dynamic(func() style.Attr {
					var a []style.Attr
					if on() {
						a = append(a, style.Background(active), style.TextColor(ink))
					} else {
						a = append(a, style.TextColor(muted), style.Hover(style.TextColor(ink)))
					}
					if disabled() {
						a = append(a, style.Opacity(0.5))
					}
					return style.Of(a...)
				})).Children(func() {
				theme.Text(ch.label, "secondary").Style(style.Dynamic(func() style.Attr {
					if on() {
						return style.FontWeight(500)
					}
					return style.FontWeight(400)
				}), style.SingleLine(true))
			})
			keepfocus.Mark(radio, "settings.mode."+ch.value)
		}
	}).Key("theme").
		Style(style.Direction(style.Horizontal), style.Height(32), style.Padding(2), style.Align(style.Stretch), style.Radius(tk.Radius["md"]), style.BorderWidth(1), style.BorderColor(theme.C("control-line"))).Label(i18n.T("Mode"))
}

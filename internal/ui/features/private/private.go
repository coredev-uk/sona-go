// Package private is private listening: Go's private mode mirrored from
// "private:changed" (the Settings row, the tray and `sona private` change it
// too), the player bar's switch (the Private pill) and a command for the
// palette, bindable in Settings → Shortcuts. It has no default keys: it is a
// deliberate switch, rarely flipped, and a stray key press would change what
// Apple records.
//
// The mirror is a store query (store.UsePrivate) so the account menu and
// Settings read the same state; the switch itself is kit.SetPrivate.
package private

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// controlOrder places the pill first in the player bar's right group
// (v0.2.0: PrivateButton, then the sleep timer, lyrics, the queue).
const controlOrder = 10

// private is the feature's state.
type private struct {
	env *module.Env
}

// New is the private listening module.
func New(env *module.Env) module.Module {
	p := &private{env: env}
	env.PlayerControls.Add(controlOrder, p.pill)
	return module.Module{
		ID:        "private",
		Shortcuts: []module.Shortcut{p.toggleShortcut()},
		Init:      p.init,
	}
}

// init mirrors Go's state: every "private:changed", and a snapshot that only
// fills the mirror while it is still empty, so an event that lands first wins.
func (p *private) init() {
	var snapshot func() services.PrivateState
	if p.env.Core != nil {
		snapshot = services.Service[services.PrivateService](p.env.Core).State
	}
	store.Mirror(p.env.Bus, p.env.Queries, p.env.Post, store.KeyPrivate, snapshot, services.EventPrivateChanged)
}

// state is the mirror, with no fetch: false until Go has answered. It is
// followed (store.Get): read it in a binding or a handler.
func (p *private) state() (services.PrivateState, bool) {
	return store.Get[services.PrivateState](p.env.Queries, store.KeyPrivate)
}

// set switches private listening; Go's "private:changed" follows.
func (p *private) set(on bool) { kit.SetPrivate(p.env.Queries, p.env.Core, on) }

// toggleShortcut is the palette command "Turn on/off private listening"
// (private.toggle): unavailable until Go reports the state and while
// SONA_PRIVATE=1 forces it on.
func (p *private) toggleShortcut() module.Shortcut {
	return module.Shortcut{
		ID: "private.toggle", Group: "playback", Icon: "hat-glasses",
		Label: func() string {
			if s, ok := p.state(); ok && s.On {
				return i18n.T("Turn off private listening")
			}
			return i18n.T("Turn on private listening")
		},
		Keywords: func() string { return i18n.T("private incognito history scrobble discord listening") },
		When: func() bool {
			s, ok := p.state()
			return ok && !store.PrivateForced(s)
		},
		Run: func() {
			if s, ok := store.Peek[services.PrivateState](p.env.Queries, store.KeyPrivate); ok {
				p.set(!s.On)
			}
		},
	}
}

// Window widths, in DIPs, from which the pill shows "Private" (v0.2.0's
// min-[1100px]) and its development-build note (Tailwind's xl).
const (
	wordFrom = 1100
	noteFrom = 1280
)

// pill is the player bar's private listening switch. Off: a muted glyph like
// its neighbours. On: a chip with a 1 DIP dashed control-line outline, the
// glyph and "Private" in ink (never amber, which means "playing"), so it reads
// at a glance; the word drops below 1100 DIPs and the development-build note
// below 1280, where the dashed chip alone carries the state. Forced on by SONA_PRIVATE=1 it is unavailable
// to assistive technology (AccessDisabled) but stays focusable (clicks do
// nothing) so its tooltip can say why, and while Go has not answered it is
// dimmed.
func (p *private) pill() {
	c := ui.Current()
	r := ui.NewMemoFunc(func() store.Result[services.PrivateState] {
		return store.UsePrivate(p.env.Queries, p.env.Core)
	}, nil)
	known := func() bool { return r.Get().HasData }
	on := func() bool { return known() && r.Get().Data.On }
	forced := func() bool { return known() && store.PrivateForced(r.Get().Data) }
	dev := func() bool { return known() && r.Get().Data.Source == "development" }

	// The accessible name is what the switch is and where an unchosen state
	// comes from; the toggle state carries on/off.
	name := func() string {
		switch {
		case forced():
			// translators: No Apple Music web string; Apple's apps offer the inverse, 'Use Listening History'. SONA_PRIVATE=1 is an environment variable, keep as is.
			return i18n.T("Private listening (forced by SONA_PRIVATE=1)")
		case dev():
			// translators: A development build of Sona, not a release
			return i18n.T("Private listening (development build)")
		}
		return i18n.T("Private listening")
	}
	tip := func() string {
		switch {
		case forced():
			return i18n.T("On because Sona was started with SONA_PRIVATE=1")
		case on() && dev():
			return i18n.T("Private listening is on for this development build. Turning it off lasts until Sona quits.")
		case on():
			return i18n.T("Private listening is on: plays stay out of your listening history and recommendations, and aren't scrobbled, shown on Discord or added to History.")
		}
		return i18n.T("Turn on private listening")
	}
	size := c.Size()
	word := ui.NewMemo(func() string {
		w := size.Get().Width
		if !on() || w < wordFrom {
			return ""
		}
		if dev() && w >= noteFrom {
			// translators: Label of the private listening switch while a development build of Sona keeps it on
			return i18n.T("Private (development build)")
		}
		// translators: Short label of the private listening switch while it is on
		return i18n.T("Private")
	})
	wordless := func() bool { return word.Get() == "" }

	// Off: a muted glyph like its neighbours. On: ink, and a hover wash.
	e := ui.ButtonBase().Key("private")
	e.Style(
		style.Height(28), style.MinWidth(28), style.Gap(4), style.PaddingX(6),
		style.Radius(theme.Current().Radius["md"]), style.Align(style.Center), style.Justify(style.Center),
		style.Background(style.Transparent),
		style.TextColor(func() style.Color {
			if on() {
				return theme.C("ink")
			}
			return theme.C("ink-muted")
		}),
		style.Hover(style.Background(theme.C("accent-soft")), style.TextColor(theme.C("ink"))),
		// The glyph alone is a square button, dashed outline included.
		style.When(wordless, style.Width(28), style.PaddingX(0)),
		// "Off the record": a dashed outline, the mark of something that is
		// not being kept. Drawn by the element itself, in ink, never amber.
		style.When(on, style.BorderWidth(1), style.BorderColor(theme.C("control-line")), style.BorderStyle(style.Dashed)),
		style.When(func() bool { return !known() }, style.Opacity(0.4)),
		theme.FadeStyle("feedback"),
	)
	e.Role(ui.RoleToggleButton).Checked(on).Label(name).AccessDisabled(forced)
	e.Children(func() {
		ui.Icon(theme.Icon("hat-glasses")).Style(style.FontSize(16))
		ui.Show(func() bool { return !wordless() }, func() {
			theme.Text(word, "meta").Style(style.FontWeight(500), style.SingleLine(true))
		})
	})
	kit.Tooltip(e, tip)
	e.OnClick(func() {
		if known() && !forced() {
			p.set(!on())
		}
	})
}

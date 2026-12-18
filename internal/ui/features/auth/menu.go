package auth

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// avatarSize is the avatar's diameter (v0.2.0's size-7).
const avatarSize = 28

// stateLine is one line for where the account stands, under "Apple Music" in
// the menu, in the avatar's tooltip and as its description (useStateLine).
func stateLine(s services.AuthStatus) string {
	if account.HasAccount(s.State) {
		if s.Keyring == "waiting" {
			return i18n.T("Saving your sign-in in your keyring; unlock it if it asks.")
		}
		if s.State == "validating" {
			return i18n.T("Checking your sign-in…")
		}
		name := s.StorefrontName
		if name == "" {
			name = strings.ToUpper(s.StorefrontID)
		}
		if name != "" {
			// translators: The account menu's status line: signed in, then the storefront's country
			return i18n.T("Signed in · {store}", "store", name)
		}
		return i18n.T("Signed in to Apple Music")
	}
	switch s.State {
	case "restoring", "signing_in":
		return i18n.T("Signing in…")
	case "needs_reauth":
		return i18n.T("Apple stopped accepting Sona's sign-in")
	case "error":
		return i18n.T("Apple Music isn't accepting Sona's requests")
	}
	if s.Keyring == "unavailable" {
		return i18n.T("Sona couldn't read your sign-in from your keyring")
	}
	// translators: The account menu's status line
	return i18n.T("Not signed in")
}

// topBar is Slots.TopBarAccount: the avatar with its menu, and the account
// dialog the menu and every "Sign in" action open. They sit in a row of their
// own so the dialog's layer takes no room in the top bar.
func (f *feature) topBar() {
	ui.Row().Key("auth:slot").Style(style.Align(style.Center)).Children(func() {
		f.accountMenu()
		f.dialog()
	})
}

// accountMenu is AccountMenu: the avatar opens a menu with where the Apple
// Music account stands (storefront, restricted content, offline, the
// keyring), signing in or the account's settings (the account dialog),
// private listening, and signing out. Enter, Space or a click open it; the
// arrows move; Escape closes it and gives the focus back to the avatar.
func (f *feature) accountMenu() {
	res := account.QueryStatus(f.d)
	priv := ui.NewMemoFunc(func() store.Result[services.PrivateState] {
		return store.UsePrivate(f.env.Queries, f.env.Core)
	}, nil)
	signedIn := func() bool { return account.HasAccount(res.Get().Data.State) }
	attention := func() bool { return account.NeedsAttention(res.Get().Data) }
	// line is where the account stands, "" until Go answers.
	line := func() string {
		if r := res.Get(); r.HasData {
			return stateLine(r.Data)
		}
		return ""
	}
	// The menu is shown before the avatar is dressed: its open state exists
	// from Show on, and the avatar follows it.
	avatar := ui.ButtonBase().Key("auth:avatar")
	f.menu.Show(kit.MenuOpts{ID: "auth:menu", Label: i18n.T("Account"), Width: 288}, avatar, func() []kit.MenuItem {
		r := res.Get()
		return f.menuItems(r.Data, r.HasData, line(), priv.Get())
	})
	f.dressAvatar(avatar, signedIn, attention)
	avatar.OnClick(func() {
		if f.menu.IsOpen() {
			f.menu.Close()
		} else {
			f.menu.OpenFrom(avatar.FocusVisible())
		}
	})
	// The state line is the avatar's description (read after its name) and,
	// with the name, its tooltip. The tooltip would describe the avatar by
	// itself with its first line, the name, read twice: TooltipDescribed
	// describes it by the line.
	kit.TooltipDescribed(avatar, func() string {
		tip := i18n.T("Account")
		if l := line(); l != "" {
			tip += "\n" + l
		}
		return tip
	}, line)
}

// dressAvatar makes btn the round avatar button: the active tone when signed
// in, muted otherwise, a red dot at its top end while the account needs
// attention.
func (f *feature) dressAvatar(btn ui.Element, signedIn, attention func() bool) {
	tk := theme.Current()
	// The avatar the menu hangs from reads as held: the active tone and the
	// ink glyph, signed in or not.
	held := func() bool { return signedIn() || f.menu.IsOpen() }
	tone := style.Dynamic(func() style.Attr {
		if held() {
			return style.Of(style.Background(theme.C("active")), style.TextColor(theme.C("ink")))
		}
		return style.Of(style.Background(theme.C("hover")), style.TextColor(theme.C("ink-muted")))
	})
	btn.Role(ui.RoleMenuButton).Label(i18n.T("Account")).HasPopup(ui.PopupMenu).Expanded(f.menu.IsOpen).
		Style(style.Width(avatarSize), style.Height(avatarSize), style.Radius(tk.Radius["full"]), tone, style.Align(style.Center), style.Justify(style.Center))
	theme.Fade(btn, "feedback")
	btn.Children(func() {
		ui.Icon(theme.Icon("user")).Key("auth:avatar-icon").Style(style.FontSize(16))
		ui.Show(attention, func() {
			ui.Box().Key("auth:attention").Style(style.Position(style.Absolute), style.Top(-2), style.Right(-2), style.Width(10), style.Height(10),
				style.Radius(tk.Radius["full"]), style.Background(theme.C("danger")), style.BorderWidth(2), style.BorderColor(theme.C("surface")))
		})
	})
}

// stateGlyph is the glyph that leads the menu's state line: the avatar's
// state in a drawn form, so the line reads at a glance before its words do.
// destructive colours it --danger, for an account that needs the user.
func stateGlyph(s services.AuthStatus) (icon string, destructive bool) {
	switch {
	case account.HasAccount(s.State):
		if s.Keyring == "waiting" || s.State == "validating" {
			return "clock", false
		}
		return "circle-check", false
	case s.State == "restoring" || s.State == "signing_in":
		return "clock", false
	case account.NeedsAttention(s):
		return "circle-alert", true
	}
	return "circle-user", false
}

// menuItems are the rows of the menu: the header (Apple Music, then each
// fact about the account on a line of its own behind a glyph: where it
// stands, offline, restricted, an unencrypted token), the account's actions,
// private listening and Sign out.
func (f *feature) menuItems(s services.AuthStatus, known bool, line string, priv store.Result[services.PrivateState]) []kit.MenuItem {
	signedIn := account.HasAccount(s.State)
	var items []kit.MenuItem
	// note is one fact under the header, each led by its glyph so the block
	// reads as a list of what is true of the account.
	note := func(icon, text string, destructive bool) {
		items = append(items, kit.MenuItem{Kind: kit.MenuLabel, Note: kit.LabelNote, Label: text, Icon: icon, Destructive: destructive})
	}
	sep := func() { items = append(items, kit.MenuItem{Kind: kit.MenuSeparator}) }

	items = append(items, kit.MenuItem{Kind: kit.MenuLabel, Note: kit.LabelHeader, Label: i18n.T("Apple Music")})
	if line != "" {
		icon, bad := stateGlyph(s)
		note(icon, line, bad)
	}
	if signedIn && s.Offline {
		// translators: In the account menu while Apple can't be reached
		note("wifi-off", i18n.T("Offline. Sona keeps using your saved sign-in."), false)
	}
	if signedIn && s.Restricted {
		note("lock", i18n.T("Explicit content is restricted on this account; Sona hides it."), false)
	}
	if s.Unencrypted {
		text := i18n.T("Signing in now stores your token unencrypted")
		if signedIn {
			text = i18n.T("Your token is stored unencrypted")
		}
		note("shield-alert", text, true)
	}
	sep()

	switch {
	case signedIn:
		items = append(items, kit.MenuItem{Key: "settings", Label: i18n.T("Account settings"), Run: f.env.Surfaces.OpenAccount})
	case known && s.State != "restoring":
		items = append(items, kit.MenuItem{Key: "sign-in", Label: i18n.T("Sign in"), Run: f.env.Surfaces.OpenAccount})
	}
	if signedIn && s.Offline {
		items = append(items, kit.MenuItem{Key: "check", Label: i18n.T("Check now"), Run: f.checkNow})
	}
	if known && !signedIn && s.State != "restoring" && (s.Keyring == "unavailable" || s.Unencrypted) {
		items = append(items, kit.MenuItem{Key: "retry", Label: i18n.T("Try again"), Run: f.retryKeyring})
	}
	sep()

	items = append(items, f.privateItems(priv)...)

	if signedIn {
		sep()
		items = append(items, kit.MenuItem{Key: "sign-out", Label: i18n.T("Sign out"), Destructive: true, Run: f.section.ConfirmSignOut})
	}
	return items
}

// privateItems is the Private listening checkbox and the line under it. It
// is off until Go has said what the state is, and while SONA_PRIVATE=1 keeps
// it on (the line is then the row's reason, which assistive technology reads
// as its description).
func (f *feature) privateItems(priv store.Result[services.PrivateState]) []kit.MenuItem {
	st := priv.Data
	forced := priv.HasData && store.PrivateForced(st)
	row := kit.MenuItem{
		Key: "private", Kind: kit.MenuCheckbox, Label: i18n.T("Private listening"),
		Checked: priv.HasData && st.On, Disabled: !priv.HasData,
		KeepOpen: true,
		Run: func() {
			// What the state is as the row is chosen, not as the menu's rows were last made.
			now, _ := store.Peek[services.PrivateState](f.env.Queries, store.KeyPrivate)
			kit.SetPrivate(f.env.Queries, f.env.Core, !now.On)
		},
	}
	if forced {
		row.Reason = i18n.T("On because Sona was started with SONA_PRIVATE=1")
		return []kit.MenuItem{row}
	}
	// translators: Under the account menu's Private listening switch
	text := i18n.T("Plays stay out of your listening history, scrobbles and Discord.")
	if priv.HasData && st.Source == "development" && st.On {
		text = i18n.T("Private listening is on for this development build. Turning it off lasts until Sona quits.")
	}
	return []kit.MenuItem{row, {Kind: kit.MenuLabel, Note: kit.LabelNote, Label: text}}
}

// checkNow asks Apple to confirm the stored sign-in now; a failure toasts.
func (f *feature) checkNow() {
	api := f.d.API
	go func() {
		if err := api.Revalidate(context.Background()); err != nil {
			kit.ToastErrorf(i18n.T("Couldn't reach Apple"), i18n.ErrorMessage(err))
		}
	}()
}

// retryKeyring reads the stored sign-in from the keyring again; the outcome
// arrives as auth:changed. The read may wait for the keyring, so it is off
// the main thread.
func (f *feature) retryKeyring() {
	go f.d.API.RetryKeyring()
}

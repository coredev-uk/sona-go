// Package notifications is the notification centre: the bell in the top bar
// before the account, and the panel it opens. The panel has what is going on
// now at its top (each module's Activity: the library sync, an update, the
// Widevine download, an add-on waiting for approval), then the entries Go
// keeps (NotificationsService: a release that came out, new releases from
// favourite artists, an add-on switched off), newest first, and the
// library's sync line at its foot. Opening the panel marks the entries read;
// the ones that were new keep their mark while it stays open. Toasts stay
// what they were: quick feedback on something the person just did.
package notifications

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// keyNotices is the centre's entries, mirrored from "notifications:changed".
var keyNotices = store.Key{"notifications"}

// api is what the centre asks of NotificationsService; tests replace it.
type api interface {
	List(ctx context.Context) (services.Notifications, error)
	MarkRead(ctx context.Context) error
	Dismiss(ctx context.Context, id int64) error
	Clear(ctx context.Context) error
}

// feature is the centre's state (main thread).
type feature struct {
	env *module.Env
	api api
	now func() time.Time

	// open is whether the panel is open.
	open *ui.Signal[bool]
	// at is the page the panel opened on: a row's action that opens another
	// (Review, an entry) closes it.
	at string
	// fresh is the entries that were unread when the panel opened: they keep
	// their mark while it is open, though Go has marked them read.
	fresh map[int64]bool
}

// New is the notification centre's module.
func New(env *module.Env) module.Module {
	var a api
	if env.Core != nil {
		a = services.Service[services.NotificationsService](env.Core)
	}
	return newFeature(env, a).module()
}

func newFeature(env *module.Env, a api) *feature {
	return &feature{env: env, api: a, now: time.Now, open: ui.NewSignal(false)}
}

func (f *feature) module() module.Module {
	return module.Module{
		ID:    "notifications",
		Slots: module.Slots{TopBarNotices: f.bell},
		Init: func() {
			store.Mirror[services.Notifications](f.env.Bus, f.env.Queries, f.env.Post, keyNotices, nil, services.EventNotificationsChanged)
		},
	}
}

// entries is the centre's list (no data until Go answers).
func (f *feature) entries() store.Result[services.Notifications] {
	return store.Use(f.env.Queries, keyNotices, func(ctx context.Context) (services.Notifications, error) {
		if f.api == nil {
			return services.Notifications{}, nil
		}
		return f.api.List(ctx)
	}, store.Options{Stale: store.Forever})
}

// bellState is what the bell shows, from the entries and every Activity.
type bellState struct {
	unread int
	// busy is the first Activity with work under way (hasBusy tells).
	busy        module.ActivityStatus
	hasBusy     bool
	news, alert bool
}

func readBell(list services.Notifications, statuses []module.ActivityStatus) bellState {
	b := bellState{unread: list.Unread, news: list.Unread > 0}
	for i := range statuses {
		st := &statuses[i]
		if st.Busy && !b.hasBusy {
			b.busy, b.hasBusy = *st, true
		}
		b.news = b.news || st.News
		b.alert = b.alert || st.Alert
	}
	return b
}

// name is the bell's accessible name: "Notifications", how many are new,
// and the work under way.
func (b bellState) name() string {
	name := i18n.T("Notifications")
	if b.unread > 0 {
		// translators: The notification bell's name with how many entries are unread.
		name = i18n.T("Notifications, {n} new", "n", i18n.FormatNumber(float64(b.unread)))
	}
	if b.hasBusy && b.busy.Label != "" {
		// translators: The notification bell's name while something runs: "Notifications, 2 new" then "Syncing songs, 812 of 2,040".
		name = i18n.T("{notifications}; {activity}", "notifications", name, "activity", b.busy.Label)
	}
	return name
}

// bell is Slots.TopBarNotices: a 32px ghost button with the bell glyph. A
// dot at its top end says there is something to see: --ink for news
// (unread entries, an update), --danger when something failed. Work under
// way draws a short bar at its foot that moves only when the work reports
// progress (nothing loops). The panel hangs from it, end-aligned. It is made
// once: the entries, each Activity's status and the bell's marks follow in
// memos.
func (f *feature) bell(acts []module.Activity) {
	list := ui.NewMemoFunc(func() services.Notifications { return f.entries().Data }, nil)
	statuses := ui.NewMemoFunc(func() []module.ActivityStatus {
		out := make([]module.ActivityStatus, len(acts))
		for i, a := range acts {
			if a.Status != nil {
				out[i] = a.Status()
			}
		}
		return out
	}, slices.Equal[[]module.ActivityStatus])
	bell := ui.NewMemo(func() bellState { return readBell(list.Get(), statuses.Get()) })
	// A page change closes the panel (Location follows the router).
	ui.Watch(f.location, func(loc, _ string) {
		if f.open.Get() && loc != f.at {
			f.open.Set(false)
		}
	})
	tk := theme.Current()
	hot := ui.NewSignal(false)
	lit := func() bool { return f.open.Get() || hot.Get() }
	fg := func() s.Color {
		if lit() {
			return theme.C("ink")
		}
		return theme.C("ink-muted")
	}
	ink, active, hover := theme.C("ink"), theme.C("active"), theme.C("hover")

	btn := ui.ButtonBase().Key("notices:bell").Label(func() string { return bell.Get().name() }).HasPopup(ui.PopupDialog).Expanded(f.open).
		OnHover(func(in bool) { hot.Set(in) }).
		Style(s.Width(32), s.Height(32), s.Radius(tk.Radius["md"]), s.Align(s.Center), s.Justify(s.Center),
			s.TextColor(fg), theme.FadeStyle("feedback"),
			s.Background(func() s.Color {
				switch {
				case f.open.Get():
					return active
				case hot.Get():
					return hover
				}
				return s.Transparent
			}))
	btn.Children(func() {
		theme.Glyph("bell", 16, theme.GlyphOpts{Color: ink, Inherit: true}).Key("notices:glyph")
		ui.Show(func() bool { b := bell.Get(); return b.alert || b.news }, func() {
			ui.Box().Key("notices:dot").Style(s.Width(8), s.Height(8), s.Position(s.Absolute), s.Top(5), s.Right(5), s.Radius(tk.Radius["full"]),
				s.Background(func() s.Color {
					if bell.Get().alert {
						return theme.C("danger")
					}
					return ink
				}), s.BorderWidth(2), s.BorderColor(theme.C("surface")))
		})
		ui.Show(func() bool { return bell.Get().hasBusy }, func() {
			// The work's bar: 14 wide under the glyph, on a faint track.
			progress := func() float64 { return bell.Get().busy.Progress }
			ui.Box().Key("notices:track").Style(s.Width(14), s.Height(2), s.Position(s.Absolute), s.Bottom(5), s.Left(9), s.Radius(1), s.Background(theme.C("ink-faint").Alpha(0.4)), s.Overflow(s.Clip)).Children(func() {
				ui.Show(func() bool { return progress() >= 0 }, func() {
					ui.Box().Key("notices:fill").Style(s.Height(2), s.Background(fg), s.Width(func() float32 { return 14 * float32(min(1, progress())) }))
				})
			})
		})
	})
	btn.OnClick(func() {
		if f.open.Get() {
			f.open.Set(false)
		} else {
			f.show(list.Get())
		}
	})
	// The bell's name starts with the tip, so the tip describes nothing; an
	// open panel has no tip.
	kit.TooltipDescribed(btn, func() string {
		if f.open.Get() {
			return ""
		}
		return i18n.T("Notifications")
	}, "")
	kit.Popover(btn, f.open, kit.PopoverOpts{Width: 360, Padding: 8, End: true}, func() {
		f.panel(acts, statuses, list)
	})
}

// show opens the panel and marks the entries read, keeping which were new.
func (f *feature) show(list services.Notifications) {
	f.at = f.location()
	f.fresh = map[int64]bool{}
	for _, n := range list.Items {
		if !n.Read {
			f.fresh[n.ID] = true
		}
	}
	f.open.Set(true)
	if list.Unread > 0 && f.api != nil {
		go func() {
			if err := f.api.MarkRead(context.Background()); err != nil {
				kit.ToastFailure(i18n.T("Couldn't mark notifications read"), err)
			}
		}()
	}
}

// location is the page shown now ("" without a router).
func (f *feature) location() string {
	if f.env.Nav == nil {
		return ""
	}
	return f.env.Nav.Location()
}

// dismiss drops one entry.
func (f *feature) dismiss(id int64) {
	if f.api == nil {
		return
	}
	go func() {
		if err := f.api.Dismiss(context.Background(), id); err != nil {
			kit.ToastFailure(i18n.T("Couldn't remove the notification"), err)
		}
	}()
}

// clear drops every entry.
func (f *feature) clear() {
	if f.api == nil {
		return
	}
	go func() {
		if err := f.api.Clear(context.Background()); err != nil {
			kit.ToastFailure(i18n.T("Couldn't clear notifications"), err)
		}
	}()
}

// follow opens an entry's page and closes the panel. The shell opens it as
// it opens a link ("app:open").
func (f *feature) follow(t services.OpenTarget) {
	f.open.Set(false)
	if t.Kind == "" {
		return
	}
	f.env.Bus.Emit(services.EventAppOpen, t)
}

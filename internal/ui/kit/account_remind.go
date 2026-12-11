package kit

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// RemindAvailable reports whether an album can have a release reminder: there
// are services, and the album has a catalogue ID and a full release date
// (shared/lib/release.ts and reminders/index.ts's isAvailable; the caller
// decides the album is upcoming). A reminder is an entry of the notification
// centre, so it needs nothing of the platform.
func RemindAvailable(core *services.Core, album services.Album) bool {
	return core != nil && album.CatalogID != "" && album.ReleaseAt != 0
}

// RemindButton is "Remind me" on an upcoming album's page: an outline toggle
// (its name stays the same; pressed means a reminder is set, with the ringing
// bell) for one entry in the notification centre when the album comes out.
// lead makes it the page's one primary action, ink-filled until a reminder is
// set. It builds nothing for an album without a full release date or a
// catalogue ID, and is disabled until the reminders have loaded. It sets or
// removes the reminder itself (SetReminder). The button follows the reminders
// (a store query), so it is made once.
func RemindButton(cl *store.Client, core *services.Core, album services.Album, lead bool) {
	if !RemindAvailable(core, album) {
		return
	}
	reminders := ui.NewMemoFunc(func() store.Result[[]services.Reminder] { return store.UseReminders(cl, core) }, nil)
	remindButton(reminders.Get, album, lead, func(on bool) { SetReminder(core, album, on) })
}

// Reminded reports whether a reminder is set for an album the platform can
// remind of (false where RemindButton builds nothing, and while the reminders
// load). It is followed: read it in a binding.
func Reminded(cl *store.Client, core *services.Core, album services.Album) bool {
	if !RemindAvailable(core, album) {
		return false
	}
	_, on := store.ReminderFor(store.UseReminders(cl, core).Data, album.CatalogID)
	return on
}

// remindButton is RemindButton over what it reads (the reminders, followed)
// and does (set).
func remindButton(reminders func() store.Result[[]services.Reminder], album services.Album, lead bool, set func(on bool)) {
	on := func() bool {
		_, on := store.ReminderFor(reminders().Data, album.CatalogID)
		return on
	}
	Button(i18n.T("Remind me"), ButtonOpts{
		Variant: func() ButtonVariant {
			if lead && !on() {
				return Default
			}
			return Outline
		},
		Size: SizeSM,
		Icon: func() string {
			if on() {
				return "bell-ring"
			}
			return "bell"
		},
		Pressed: on,
		Disabled: func() bool {
			r := reminders()
			return !r.HasData && r.Err == nil
		},
		Tip: func() string {
			if on() {
				return i18n.T("You'll get a notification on {releaseDate}", "releaseDate", i18n.FormatDate(time.UnixMilli(album.ReleaseAt), i18n.DateFull))
			}
			return i18n.T("Get a notification when it's out")
		},
	}).OnClick(func() {
		set(!on())
	})
}

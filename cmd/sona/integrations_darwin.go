//go:build darwin

package main

import (
	"github.com/coredev-uk/sona-go/internal/services"
	uiapp "github.com/coredev-uk/sona-go/internal/ui/app"
)

// desktopIntegrations fills in what macOS offers beyond the window
// (services.Platform): all of it MyGo's.
//
//   - Sleep inhibit (MyGo's Power.KeepAwake), the power source for
//     "on battery" (Power.IsOnBattery, polled), the file chooser (Dialog)
//     and the share sheet (NSSharingServicePicker, share_desktop.go) work
//     from a bare binary as well as from Sona.app.
//   - Power.KeepRunning keeps the app out of App Nap while music plays or
//     loads (keeprunning_darwin.go), whatever the sleep setting says.
//   - Notifications (UNUserNotificationCenter), the login item
//     (SMAppService) and the default app for Apple Music links
//     (NSWorkspace, linkhandler_darwin.go) are tied to the app bundle by
//     macOS: outside Sona.app (a source build, bin/sona) they are absent and
//     NeedsAppBundle says why.
func desktopIntegrations(out *services.Platform, windows *uiapp.Windows) {
	out.Inhibitor = func(why func() string) services.SleepInhibitor { return newDesktopInhibitor(why) }
	out.KeepRunning = func(why func() string) services.RunningKeeper { return newMacKeeper(why) }
	out.Power = openDesktopPower
	out.Files = newDesktopFiles(windows.Main)
	out.Share = shareLink
	if !runsFromAppBundle() {
		out.NeedsAppBundle = true
		return
	}
	out.Notifications = openNotifier
	out.PlainNotifications, out.NotificationButtons = true, true
	out.Autostart = desktopLogin{}
	out.LinkHandler = macLinks{}
}

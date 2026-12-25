package settings

import (
	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// needsAppBundle is why a control macOS ties to Sona.app is unavailable in a
// source build, in place of "not available on macOS yet".
func needsAppBundle() string {
	return i18n.T("Only when Sona runs from Sona.app, not from a source build.")
}

// playingRows are track notifications and the suspend inhibitor, where the
// platform has them.
func (s *settings) playingRows(st func() config.Settings, caps services.Capabilities) {
	status := func() services.IntegrationsStatus { return s.integrationsStatus().Data }

	title := i18n.T("Track notifications")
	if !caps.Notifications {
		reason := ""
		if caps.NeedsAppBundle {
			reason = needsAppBundle()
		}
		s.unavailableRow("track-notifications", title, reason)
	} else {
		s.switchRow(rowOpts{ID: "track-notifications", Title: title, Desc: func() string {
			return s.notificationsDesc(caps, st().Integrations.Notifications, status().Notifications)
		}}, func() bool { return st().Integrations.Notifications }, false, func(v bool) {
			s.save(func(n *config.Settings) { n.Integrations.Notifications = v })
		})
	}

	title = i18n.T("Stay awake while playing")
	if !caps.SleepInhibit {
		s.unavailableRow("inhibit-sleep", title, "")
		return
	}
	desc := func() string {
		d := i18n.T("Stops the computer from suspending on its own while music plays. The screen can still lock and turn off.")
		if st().Integrations.InhibitSleep && status().Inhibit == "unavailable" {
			if caps.OS == "linux" {
				return i18n.T("Stops the computer from suspending on its own while music plays. The screen can still lock and turn off. Neither logind nor the desktop portal answered, so sleep can't be blocked.")
			}
			return i18n.T("Stops the computer from suspending on its own while music plays. The screen can still lock and turn off. {platform} refused the request, so sleep can't be blocked.", "platform", s.platformName())
		}
		return d
	}
	s.switchRow(rowOpts{ID: "inhibit-sleep", Title: title, Desc: desc}, func() bool { return st().Integrations.InhibitSleep }, false, func(v bool) {
		s.save(func(n *config.Settings) { n.Integrations.InhibitSleep = v })
	})
}

// notificationsDesc says what a track notification shows on this platform
// and, once turned on, why none appears.
func (s *settings) notificationsDesc(caps services.Capabilities, enabled bool, status string) string {
	var desc string
	switch {
	case caps.PlainNotifications && caps.NotificationButtons:
		desc = i18n.T("Shows the song and artist when a new track starts, with a Next button; click it to open Sona. Not shown while Sona's window is in front.")
	case caps.PlainNotifications:
		desc = i18n.T("Shows the song and artist when a new track starts; click it to open Sona. Not shown while Sona's window is in front.")
	default:
		desc = i18n.T("Shows the song, artist and artwork when a new track starts, with a Next button. Not shown while Sona's window is in front.")
	}
	switch {
	case enabled && status == services.IntegrationDenied:
		return desc + " " + i18n.T("{platform} isn't letting Sona show notifications: allow them in System Settings → Notifications.", "platform", s.platformName())
	case enabled && status == services.IntegrationUnavailable:
		return desc + " " + i18n.T("No notification service is running on this desktop.")
	}
	return desc
}

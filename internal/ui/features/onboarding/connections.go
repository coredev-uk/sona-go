package onboarding

import (
	"context"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Brand names, never translated.
const (
	nameLastFM       = "Last.fm"
	nameListenBrainz = "ListenBrainz"
)

// errorLine is what went wrong connecting a scrobbler, in a sentence
// (scrobble.ts' errorLine); "" when the user cancelled.
func errorLine(listenBrainz bool, err error) string {
	switch services.CodeOf(err) {
	case services.CodeCancelled:
		return ""
	case services.CodeInvalidCredentials:
		if listenBrainz {
			return i18n.T("ListenBrainz didn't accept that token. Copy it again from your ListenBrainz settings.")
		}
		return i18n.T("Last.fm refused Sona's request. Try connecting again.")
	case services.CodeTimeout:
		return i18n.T("The Last.fm approval expired before it was confirmed. Connect again to get a new one.")
	case services.CodeNetwork:
		name := nameLastFM
		if listenBrainz {
			name = nameListenBrainz
		}
		return i18n.T("Couldn't reach {name}. Check your connection and try again.", "name", name)
	case services.CodeNotConfigured:
		return i18n.T("This build of Sona has no Last.fm API key, so it can't connect to Last.fm.")
	}
	return i18n.ErrorMessage(err)
}

// connectionsStep is Connections, all optional: Last.fm and ListenBrainz
// scrobbling (the same browser approval and token form as Settings →
// Connections) and Discord status. Once connected, a service says so;
// pausing and disconnecting stay in Settings (ConnectionsStep.tsx).
func (o *onboarding) connectionsStep() {
	st, settings, integ, caps, priv := o.scrobbleQ(), o.settingsQ(), o.integrationsQ(), o.capsQ(), o.privateQ()
	cfg := func() config.Settings { return settings.Get().Data }
	known := func() bool { return st.Get().HasData }
	lastfm := func() services.ScrobblerStatus { return st.Get().Data.LastFM }
	lb := func() services.ScrobblerStatus { return st.Get().Data.ListenBrainz }
	lastfmDone := func() bool { return known() && lastfm().Connected && !lastfm().NeedsReconnect }
	lbDone := func() bool { return known() && lb().Connected && !lb().NeedsReconnect }
	lastfmWaiting := func() bool { return lastfm().Connecting || o.lastfmBusy.Get() }
	discordShown := func() bool { r := caps.Get(); return r.HasData && r.Data.DiscordPresence }
	configured := func() bool { r := integ.Get(); return r.HasData && r.Data.Discord.Configured }
	privateOn := func() bool { r := priv.Get(); return r.HasData && r.Data.On }
	// One message for both services: who Sona scrobbles as.
	scrobblingAs := func(name string) string {
		if name != "" {
			return i18n.T("Scrobbling as {name}.", "name", name)
		}
		return i18n.T("Scrobbling.")
	}
	connectLabel := func(s func() services.ScrobblerStatus) func() string {
		return func() string {
			if s().NeedsReconnect {
				return i18n.T("Reconnect")
			}
			return i18n.T("Connect")
		}
	}

	ui.Column().Key("connections").Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		list("connections", []listRow{
			{build: func() {
				line := func() string {
					switch {
					case lastfmDone():
						return scrobblingAs(cfg().Scrobbling.LastFM.Username)
					case known() && !lastfm().Available:
						return i18n.T("This build of Sona can't connect to Last.fm.")
					}
					return i18n.T("Adds each song you play to your Last.fm profile.")
				}
				label := connectLabel(lastfm)
				serviceRow("lastfm", nameLastFM, line, func() {
					ui.Show(lastfmDone, connected, func() {
						kit.Button(label, kit.ButtonOpts{
							Variant: kit.Outline, Size: kit.SizeSM, Icon: "external-link",
							Disabled:  func() bool { return !known() || !lastfm().Available || lastfmWaiting() },
							A11yLabel: func() string { return label() + " " + nameLastFM },
						}).Key("connect").OnClick(o.connectLastFM)
					})
				}, func() {
					ui.Show(lastfmWaiting, o.lastFMWaiting)
				})
			}},
			{build: func() {
				line := func() string {
					if lbDone() {
						return scrobblingAs(cfg().Scrobbling.ListenBrainz.Username)
					}
					return i18n.T("Adds each song you play to your public ListenBrainz history.")
				}
				label := connectLabel(lb)
				serviceRow("listenbrainz", nameListenBrainz, line, func() {
					ui.Show(lbDone, connected, func() {
						ui.Show(func() bool { return !o.lb.Get() }, func() {
							b := kit.Button(label, kit.ButtonOpts{
								Variant: kit.Outline, Size: kit.SizeSM, Disabled: func() bool { return !known() },
								A11yLabel: func() string { return label() + " " + nameListenBrainz },
							}).Key("connect")
							if o.focusConnect {
								// The form's buttons went with it: the focus comes back to Connect.
								o.focusConnect = false
								b.AutoFocus()
							}
							b.OnClick(func() { o.lb.Set(true) })
						})
					})
				}, func() {
					ui.Show(func() bool { return o.lb.Get() && !lbDone() }, o.listenBrainzForm)
				})
			}},
			{when: discordShown, build: func() {
				hint := func() string {
					if integ.Get().HasData && !configured() {
						return i18n.T("Not available in this build of Sona.")
					}
					return i18n.T("Shows the song you're playing as your Discord activity.")
				}
				switchRow("discord", i18n.T("Discord status"), hint,
					func() bool { return configured() && cfg().Integrations.DiscordPresence },
					func() bool { return !settings.Get().HasData || !configured() }, func(on bool) {
						o.save(func(s *config.Settings) { s.Integrations.DiscordPresence = on })
					}, nil)
			}},
		})
		ui.Show(privateOn, func() {
			theme.Text(i18n.T("Nothing is scrobbled or shown on Discord while private listening is on."), "sub").Key("private").
				Style(style.TextColor(theme.C("ink")))
		})
	})
}

// serviceRow is a service: its name and one line on the left (a string, or a
// function giving one), connecting or its state on the right; children sit
// under it.
func serviceRow[V ui.StringValue](id, name string, line V, action, children func()) {
	ui.Column().Key("service:"+id).Style(style.Width(style.Fill), style.Padding(12, 0), style.Gap(12)).Children(func() {
		ui.Row().Key("head").Style(style.Width(style.Fill), style.Gap(24), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			words(name, line)
			ui.Row().Key("action").Style(style.NoShrink(true), style.Align(style.Center)).Children(action)
		})
		children()
	})
}

// connected is the check and "Connected" a connected service shows.
func connected() {
	ui.Row().Key("connected").Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		statusIcon("circle-check", "positive").Style(style.FontSize(14))
		theme.Text(i18n.T("Connected"), "sub").Style(style.TextColor(theme.C("ink")))
	})
}

// connectLastFM starts Last.fm's desktop authorisation (the browser opens,
// Go waits for the approval) and stores the status it ends with. A failure
// other than a cancel is a toast (useConnectLastFM). lastfmBusy covers the
// call; Go's connecting the wait.
func (o *onboarding) connectLastFM() {
	if o.lastfmBusy.Peek() {
		return
	}
	o.lastfmBusy.Set(true)
	api := o.scrobbler
	go func() {
		next, err := api.ConnectLastFM(context.Background())
		o.env.Post(func() {
			o.lastfmBusy.Set(false)
			if err != nil {
				if line := errorLine(false, err); line != "" {
					kit.ToastErrorf(i18n.T("Couldn't connect Last.fm"), line)
				}
				return
			}
			store.Set(o.env.Queries, keyScrobble, next)
		})
	}()
}

// lastFMWaiting is Last.fm's desktop authorisation under way: a spinner,
// what to do in the browser and Cancel (LastFMWaiting).
func (o *onboarding) lastFMWaiting() {
	msg := i18n.T("Allow Sona on the Last.fm page that opened in your browser. Sona continues by itself.")
	ui.Row().Key("waiting").Style(style.Width(style.Fill), style.Gap(12), style.Padding(12, 16), style.Align(style.Center), style.Radius(theme.Current().Radius["md"]), style.Background(theme.C("hover"))).Role(ui.RoleStatus).Label(msg).Children(func() {
		kit.SpinIcon(theme.Icon("loader-circle"), 16, theme.C("ink-muted"), true).Key("icon")
		theme.Text(msg, "sub").Style(style.TextColor(theme.C("ink")), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("cancel").OnClick(func() {
			api := o.scrobbler
			go api.CancelConnect()
		})
	})
}

// closeListenBrainz closes the token form; the focus goes back to Connect.
func (o *onboarding) closeListenBrainz() {
	o.focusConnect = true
	o.resetListenBrainz()
}

// resetListenBrainz closes the token form and forgets what it held.
func (o *onboarding) resetListenBrainz() {
	o.lb.Set(false)
	o.lbToken.Set("")
	o.lbBusy.Set(false)
	o.lbErr.Set("")
}

// submitListenBrainz checks the token with ListenBrainz and stores the new
// status; a failure leaves its sentence in the form.
func (o *onboarding) submitListenBrainz() {
	if o.lbBusy.Peek() {
		return
	}
	o.lbBusy.Set(true)
	o.lbErr.Set("")
	token := o.lbToken.Peek()
	api := o.scrobbler
	go func() {
		next, err := api.ConnectListenBrainz(context.Background(), token)
		o.env.Post(func() {
			o.lbBusy.Set(false)
			if err != nil {
				o.lbErr.Set(errorLine(true, err))
				return
			}
			store.Set(o.env.Queries, keyScrobble, next)
			o.resetListenBrainz()
		})
	}()
}

// listenBrainzForm is the user token form under the ListenBrainz row: a
// password field, Connect (disabled while the token is blank or being
// checked) and Cancel, Escape cancelling, a hint with a link to the token
// page and an alert when the token was refused (ListenBrainzForm).
func (o *onboarding) listenBrainzForm() {
	ready := func() bool { return !o.lbBusy.Get() && strings.TrimSpace(o.lbToken.Get()) != "" }
	form := ui.Column().Key("lb-form").Style(style.Width(style.Fill), style.Gap(8))
	form.Children(func() {
		theme.Text(i18n.T("User token"), "sub").Style(style.FontWeight(500), style.TextColor(theme.C("ink")))
		ui.Row().Key("fields").Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			in := kit.Input(o.lbToken, kit.InputOpts{
				A11yLabel: i18n.T("User token"), Password: true,
				Invalid: func() bool { return o.lbErr.Get() != "" }, Error: o.lbErr,
			})
			in.OnSubmit(func() {
				if o.lbToken.Peek() != "" && strings.TrimSpace(o.lbToken.Peek()) != "" {
					o.submitListenBrainz()
				}
			})
			in.Key("token").AutoFocus()
			in.Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(32))
			label := func() string {
				if o.lbBusy.Get() {
					return i18n.T("Checking…")
				}
				return i18n.T("Connect")
			}
			kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: func() bool { return !ready() }}).Key("submit").OnClick(func() {
				if !o.lbBusy.Peek() && strings.TrimSpace(o.lbToken.Peek()) != "" {
					o.submitListenBrainz()
				}
			})
			kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("cancel").OnClick(o.closeListenBrainz)
		})
		kit.ListenBrainzTokenHint(o.env.OpenURL)
		ui.Show(func() bool { return o.lbErr.Get() != "" }, func() { kit.AlertLine(o.lbErr.Get) })
	})
	form.OnShortcut(0, ui.KeyEscape, o.closeListenBrainz)
}

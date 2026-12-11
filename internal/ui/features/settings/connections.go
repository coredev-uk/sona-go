package settings

import (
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

// connections is Settings → Connections (Connections.tsx): the scrobblers,
// then Discord's status.
func (s *settings) connections() {
	s.section(3, func(caps services.Capabilities) {
		st := s.st
		s.stack(func() {
			s.scrobbling(st)
			s.group("discord", i18n.T("Discord"), "", func() { s.discord(st, caps) })
		})
	})
}

// scrobbling is the Scrobbling group: what counts as a listen, a Last.fm and
// a ListenBrainz row and the notes about the connections.
func (s *settings) scrobbling(cfg func() config.Settings) {
	st := s.scrobbleUIOf()
	res := ui.NewMemoFunc(s.scrobbleStatus, nil)
	status := func() services.ScrobbleStatus { return res.Get().Data }
	private := ui.NewMemoFunc(func() store.Result[services.PrivateState] {
		return store.UsePrivate(s.env.Queries, s.env.Core)
	}, nil)
	s.groupHelped("scrobbling", i18n.T("Scrobbling"), "", i18n.T("How scrobbling counts"),
		i18n.T("A song counts once you've played half of it or four minutes. Radio and songs of 30 seconds or less aren't sent. Songs you play offline are sent when you're back online."),
		func() {
			ui.Show(func() bool { return private.Get().Data.On }, func() {
				theme.Text(i18n.T("Nothing is scrobbled while private listening is on."), "secondary").Style(style.TextColor(theme.C("ink")), style.MaxWidth(rowTextWidth+40))
			})
			s.lastFMRow(st,
				func() config.ScrobbleAccount { return cfg().Scrobbling.LastFM },
				func() services.ScrobblerStatus { return status().LastFM },
				func() bool { return res.Get().HasData })
			s.listenBrainzRow(st,
				func() config.ScrobbleAccount { return cfg().Scrobbling.ListenBrainz },
				func() services.ScrobblerStatus { return status().ListenBrainz },
				func() bool { return res.Get().HasData })
			ui.Show(func() bool { return res.Get().Err != nil }, func() {
				kit.AlertLine(func() string {
					return i18n.T("Couldn't read the scrobbler connections: {statusError}", "statusError", i18n.ErrorMessage(res.Get().Err))
				})
			})
			ui.Show(func() bool { d := status(); return d.Unencrypted && (d.LastFM.Connected || d.ListenBrainz.Connected) }, s.unencryptedNote)
		})
}

// accountLine is what a connected (or broken) account is doing, in one
// sentence.
func accountLine(p provider, st services.ScrobblerStatus, acct config.ScrobbleAccount) string {
	waiting := ""
	if st.Pending > 0 {
		waiting = " " + i18n.T("{pending, plural, one {# song waiting to send.} other {# songs waiting to send.}}", "pending", st.Pending)
	}
	if st.NeedsReconnect {
		return i18n.T("{name} no longer accepts Sona's sign-in. Reconnect to keep scrobbling.", "name", providerName(p)) + waiting
	}
	user := strings.TrimSpace(acct.Username)
	if !acct.Enabled {
		if user != "" {
			return i18n.T("Connected as {user}, paused. Songs you play now aren't sent.", "user", user) + waiting
		}
		return i18n.T("Connected, paused. Songs you play now aren't sent.") + waiting
	}
	if user != "" {
		return i18n.T("Scrobbling as {user}.", "user", user) + waiting
	}
	return i18n.T("Scrobbling.") + waiting
}

// providerRow is one provider: its state on the left; connect (or the pause
// switch and Disconnect) on the right. connect builds the Connect button
// (shown when not connected or needing a reconnect).
func (s *settings) providerRow(st *scrobbleUI, p provider, acct func() config.ScrobbleAccount, ss func() services.ScrobblerStatus,
	desc func() string, connect func(first *ui.Element), toggle func(*config.Settings, bool),
) {
	name := providerName(p)
	id := "scrobble-lastfm"
	if p == services.ScrobblerListenBrainz {
		id = "scrobble-listenbrainz"
	}
	text := func() string {
		if ss().Connected {
			return accountLine(p, ss(), acct())
		}
		return desc()
	}
	busy := func() bool { return st.removing.Get() == p }
	s.tell(text) // the account line is a polite live region
	var first ui.Element
	s.row(rowOpts{ID: id, Title: name, Desc: text, Focus: &first}, func() ui.Element {
		ui.Show(func() bool { return ss().Connected }, func() {
			ui.Show(func() bool { return ss().NeedsReconnect }, func() { connect(&first) }, func() {
				on := bound(func() bool { return acct().Enabled })
				kit.Switch(on, kit.SwitchOpts{A11yLabel: name, Disabled: busy}).Ref(&first).OnChange(func() {
					v := on.Peek()
					s.save(func(x *config.Settings) { toggle(x, v) })
				})
			})
			kit.Button(i18n.T("Disconnect"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM, Disabled: busy, A11yLabel: i18n.T("Disconnect") + " " + name}).OnClick(func() {
				s.askDisconnect(st, p, ss().Pending)
			})
		}, func() { connect(&first) })
		return ui.Element{}
	})
}

// askDisconnect disconnects p, after a confirmation when songs are still
// waiting to be sent.
func (s *settings) askDisconnect(st *scrobbleUI, p provider, pending int) {
	if pending <= 0 {
		s.disconnect(st.removing, p)
		return
	}
	kit.Confirm(kit.ConfirmOptions{
		Title:        i18n.T("Disconnect {confirmName}?", "confirmName", providerName(p)),
		Body:         pendingLine(pending) + " " + i18n.T("Sona discards them and removes its sign-in from your keyring."),
		ConfirmLabel: i18n.T("Disconnect"),
		CancelLabel:  i18n.T("Keep connected"),
		BusyLabel:    i18n.T("Disconnecting…"),
		Destructive:  true,
		Hold:         true,
	}, func(ok bool) {
		if ok {
			s.disconnect(st.removing, p)
		}
	})
}

// lastFMRow is the Last.fm row: Connect, which opens the browser and waits
// (a panel under the row with Cancel) and, once connected, the pause switch.
func (s *settings) lastFMRow(st *scrobbleUI, acct func() config.ScrobbleAccount, ss func() services.ScrobblerStatus, loaded func() bool) {
	desc := func() string {
		if loaded() && !ss().Available {
			return i18n.T("This build of Sona has no Last.fm API key, so it can't connect to Last.fm.")
		}
		return i18n.T("Adds each song you play to your Last.fm profile.")
	}
	connecting := func() bool { return ss().Connecting || st.lastfmBusy.Get() }
	s.providerRow(st, services.ScrobblerLastFM, acct, ss, desc, func(first *ui.Element) {
		label := func() string {
			if ss().NeedsReconnect {
				return i18n.T("Reconnect")
			}
			return i18n.T("Connect")
		}
		kit.Button(label, kit.ButtonOpts{
			Variant: kit.Outline, Size: kit.SizeSM, Icon: "external-link", Disabled: func() bool { return !ss().Available || connecting() },
			A11yLabel: func() string { return label() + " Last.fm" },
		}).Ref(first).OnClick(func() { s.connectLastFM(st.lastfmBusy) })
	}, func(x *config.Settings, on bool) { x.Scrobbling.LastFM.Enabled = on })
	ui.Show(connecting, func() {
		ui.Column().Key("lastfm-below").Style(style.Width(style.Fill), style.Padding(0, 0, rowPadY, 0)).Children(func() {
			s.lastFMWaiting(s.cancelLastFM)
		})
	})
}

// listenBrainzRow is the ListenBrainz row: Connect opens the token form
// under the row; closing it puts the focus back on the row's button.
func (s *settings) listenBrainzRow(st *scrobbleUI, acct func() config.ScrobbleAccount, ss func() services.ScrobblerStatus, loaded func() bool) {
	closeForm := func() {
		st.lb.Set(false)
		// The form's buttons went with it: the focus goes to the row's first
		// control (Connect if cancelled, the switch once connected).
		s.env.Post(func() {
			ui.Flush()
			s.focusSetting("scrobble-listenbrainz")
		})
	}
	s.providerRow(st, services.ScrobblerListenBrainz, acct, ss, func() string { return i18n.T("Adds each song you play to your public ListenBrainz history.") }, func(first *ui.Element) {
		ui.Show(func() bool { return !st.lb.Get() }, func() {
			label := func() string {
				if ss().NeedsReconnect {
					return i18n.T("Reconnect")
				}
				return i18n.T("Connect")
			}
			kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Disabled: func() bool { return !loaded() }, A11yLabel: func() string { return label() + " ListenBrainz" }}).Ref(first).OnClick(func() {
				st.lbForm.reset()
				st.lb.Set(true)
			})
		})
	}, func(x *config.Settings, on bool) { x.Scrobbling.ListenBrainz.Enabled = on })
	ui.Show(st.lb.Get, func() {
		ui.Column().Key("lb-below").Style(style.Width(style.Fill), style.Padding(0, 0, rowPadY, 0)).Children(func() {
			s.listenBrainzForm(st.lbForm,
				func() {
					s.submitListenBrainz(st.lbForm, func(next services.ScrobbleStatus) {
						store.Set(s.env.Queries, keyScrobble, next)
						closeForm()
					})
				}, closeForm)
		})
	})
}

// unencryptedNote warns that no keyring holds the scrobbler sign-ins: an
// alert, read as it appears.
func (s *settings) unencryptedNote() {
	msg := i18n.T("Your scrobbler sign-ins are stored unencrypted")
	ui.Row().Key("unencrypted").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Start), style.Padding(12, 16), style.Radius(theme.Current().Radius["lg"]), style.Background(theme.C("raised")), style.BorderWidth(1), style.BorderColor(theme.C("control-line"))).Role(ui.RoleAlert).Label(msg).Children(func() {
		ui.Icon(theme.Icon("shield-alert")).Key("i").Style(style.FontSize(16), style.TextColor(theme.C("danger")), style.Margin(2, 0, 0, 0), style.NoShrink(true))
		ui.Column().Key("t").Style(style.Shrink(1), style.MinWidth(0)).Children(func() {
			theme.Text(msg, "label").Style(style.TextColor(theme.C("ink")))
			theme.Text(kit.KeyringWords(s.caps().Data.OS).ScrobblerInFile, "secondary").
				Style(style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0))
		})
	})
}

// discord is the Discord status row (IntegrationsConnectionsRows): an opt-in
// switch, off and disabled in a build without a Discord application ID, and
// an unavailable row where Sona can't reach Discord.
func (s *settings) discord(cfg func() config.Settings, caps services.Capabilities) {
	title := i18n.T("Discord status")
	if !caps.DiscordPresence {
		s.unavailableRow("discord-presence", title, "")
		return
	}
	res := ui.NewMemoFunc(s.integrationsStatus, nil)
	private := ui.NewMemoFunc(func() store.Result[services.PrivateState] {
		return store.UsePrivate(s.env.Queries, s.env.Core)
	}, nil)
	configured := func() bool { r := res.Get(); return r.HasData && r.Data.Discord.Configured }
	on := func() bool { return cfg().Integrations.DiscordPresence }
	s.switchRow(rowOpts{ID: "discord-presence", Title: title, Desc: func() string {
		return discordDescription(res.Get().HasData, res.Get().Data.Discord, on(), private.Get().Data.On)
	}}, func() bool { return configured() && on() }, func() bool { return !configured() }, func(v bool) {
		s.save(func(x *config.Settings) { x.Integrations.DiscordPresence = v })
	})
}

// discordDescription says what the switch does and how it is doing.
func discordDescription(loaded bool, d services.DiscordStatus, on, privateOn bool) string {
	if loaded && !d.Configured {
		return i18n.T("Not available in this build: it was made without a Discord application ID.")
	}
	if !on || !loaded {
		return i18n.T("Shows the song you're playing, with its artwork and time, as your Discord activity. Cleared when you pause.")
	}
	if privateOn {
		return i18n.T("Shows the song you're playing, with its artwork and time, as your Discord activity. Nothing is shown while private listening is on.")
	}
	if d.Connected {
		return i18n.T("Shows the song you're playing, with its artwork and time, as your Discord activity. Cleared when you pause. Connected to Discord.")
	}
	return i18n.T("Shows the song you're playing, with its artwork and time, as your Discord activity. Cleared when you pause. Discord isn't reachable yet; Sona keeps trying while music plays.")
}

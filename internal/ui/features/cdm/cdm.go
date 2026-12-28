// Package cdm is the Widevine CDM that Sona downloads from Google and keeps
// up to date by itself: Go's CDMService mirrored from "cdm:status", and the
// player bar's line explaining a song that waits for it (the snapshot's
// NoCDM). Settings → Playback and Diagnostics, the first-run setup and the
// player read the mirror through store.UseCDM and word it with
// store.CDMProgress, store.CDMCanRetry, i18n.CDMProblem, i18n.CDMFailedState
// and i18n.FormatPercent; kit.RetryCDMWith asks Go to try again.
package cdm

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// settingsPlayback is where the download's progress and Retry are.
const settingsPlayback = "/settings?section=playback"

// cdm is the feature's state.
type cdm struct {
	env *module.Env
}

// New is the Widevine CDM module.
func New(env *module.Env) module.Module {
	c := &cdm{env: env}
	env.PlayerNotice.Add(0, c.notice)
	return module.Module{ID: "cdm", Init: c.init, Slots: module.Slots{Activity: &module.Activity{Status: c.status, Build: c.row}}}
}

// status is the notification centre's view of the CDM: busy while the first
// download runs (an update in the background is not news), an alert when
// there is no CDM because it failed, and a row without a dot on a computer
// Google has no CDM for.
func (c *cdm) status() module.ActivityStatus {
	r := store.UseCDM(c.env.Queries, c.env.Core)
	st := r.Data
	switch {
	case !r.HasData:
	case st.State == "downloading" && !st.Updating:
		p, ok := store.CDMProgress(st)
		if !ok {
			p = -1
		}
		return module.ActivityStatus{Shown: true, Busy: true, Progress: p, Label: i18n.T("Downloading Widevine")}
	case st.State == "failed" && st.Code == "unsupported_platform":
		return module.ActivityStatus{Shown: true}
	case st.State == "failed":
		return module.ActivityStatus{Shown: true, Alert: true}
	}
	return module.ActivityStatus{}
}

// row is the centre's row: the first download with its percent and bar, or
// why there is no CDM, with Try again where trying again can help. The row is
// made once; spec follows the mirror.
func (c *cdm) row() {
	kit.ActivityRow("cdm:row", c.spec)
}

// spec is the row's words for the mirror's state (empty while the status
// has no row).
func (c *cdm) spec() kit.ActivitySpec {
	r := store.UseCDM(c.env.Queries, c.env.Core)
	st := r.Data
	if !r.HasData {
		return kit.ActivitySpec{}
	}
	switch {
	case st.State == "downloading" && !st.Updating:
		p, ok := store.CDMProgress(st)
		if !ok {
			p = -1
		}
		return kit.ActivitySpec{
			Icon: "arrow-down", Title: i18n.T("Downloading Widevine"), Count: i18n.CDMPercent(st),
			Detail:   i18n.T("Google's Widevine plays protected songs. Sona downloads it once and keeps it up to date."),
			Progress: &p, ProgressLabel: i18n.T("Widevine download"),
		}
	case st.State == "failed" && st.Code == "unsupported_platform":
		return kit.ActivitySpec{
			Icon: "circle-slash", Title: i18n.T("Songs can't play on this computer"), Detail: i18n.CDMProblem(st.Code),
		}
	case st.State == "failed":
		spec := kit.ActivitySpec{Icon: "circle-alert", Alert: true, Title: i18n.T("Couldn't get Widevine"), Detail: i18n.CDMProblem(st.Code)}
		if store.CDMCanRetry(&st) && c.env.Core != nil {
			spec.Action = i18n.T("Try again")
			spec.OnAction = func() { kit.RetryCDMWith(services.Service[services.CDMService](c.env.Core).Retry, nil) }
		}
		return spec
	}
	return kit.ActivitySpec{}
}

// init mirrors Go's status. Go sends "cdm:status" for every change once the
// handler is bound, so a status event that lands before the snapshot's answer
// is at least as new: the snapshot only fills the mirror while it is still
// empty (a download that fails at once otherwise showed as idle).
func (c *cdm) init() {
	store.On(c.env.Bus, services.EventCDMStatus, c.apply)
	if c.env.Core != nil {
		store.Seed(c.env.Queries, c.env.Post, store.KeyCDM, services.Service[services.CDMService](c.env.Core).Status)
	}
}

// apply replaces the mirror with Go's latest status. A new state, version or
// code changes what the playback probe finds, so the diagnostics are asked
// again; the download's progress alone does not.
func (c *cdm) apply(s services.CDMStatus) {
	prev, had := store.Peek[services.CDMStatus](c.env.Queries, store.KeyCDM)
	store.Set(c.env.Queries, store.KeyCDM, s)
	if !had || prev.State != s.State || prev.Version != s.Version || prev.Code != s.Code {
		c.env.Queries.Invalidate(store.Key{"diagnostics"})
	}
}

// notice is the player bar's line while the song waits for the CDM: still
// downloading, failed, or ready for another press of play. It links to
// Settings → Playback (where the download's progress and Retry are). It is
// made once; the line is made again when the kind of state (or the failure's
// code) changes, and the meter follows the progress.
func (c *cdm) notice() {
	mirror := func() store.Result[services.CDMStatus] { return store.UseCDM(c.env.Queries, c.env.Core) }
	kind := ui.NewMemo(func() string {
		r := mirror()
		switch {
		case r.HasData && r.Data.State == "ready":
			return "ready"
		case r.HasData && r.Data.State == "failed":
			return "failed:" + r.Data.Code
		case r.HasData && r.Data.State == "downloading":
			return "downloading"
		}
		return "waiting"
	})
	ui.DynamicOn(kind.Get, func(k string) {
		switch {
		case k == "ready":
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				ui.Icon(theme.Icon("check")).Style(style.FontSize(14), style.TextColor(theme.C("ink")), style.NoShrink(true))
				line(i18n.T("Widevine is ready. Press play to start."))
			})
		case strings.HasPrefix(k, "failed:"):
			code := strings.TrimPrefix(k, "failed:")
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Tooltip(i18n.CDMProblem(code)).Children(func() {
				// A danger dot: the colour is not the only carrier, the words say it.
				ui.Box().Key("cdm-dot").Style(style.Width(6), style.Height(6), style.NoShrink(true), style.Radius(3), style.Background(theme.C("danger")))
				text := i18n.T("Couldn't get Widevine · Retry in Settings")
				if code == "unsupported_platform" {
					text = i18n.T("Songs can't play on this computer")
				}
				c.link(text, i18n.CDMProblem(code))
			})
		default:
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MinWidth(0)).Children(func() {
				c.link(i18n.T("Waiting for Widevine to download"), "")
				if k != "downloading" {
					return
				}
				// The meter is 48x3 beside the percent: a glance says it is
				// moving. Unknown size: the empty track and no figure.
				progress := func() (float64, bool) { return store.CDMProgress(mirror().Data) }
				label := func() string {
					if mirror().Data.Updating {
						return i18n.T("Widevine update")
					}
					return i18n.T("Widevine download")
				}
				kit.ProgressBar(func() float64 {
					if f, ok := progress(); ok {
						return f
					}
					return -1
				}, kit.ProgressOpts{A11yLabel: label, Width: 48, Height: 3}).Key("cdm-meter")
				ui.Show(func() bool { _, ok := progress(); return ok }, func() {
					theme.Text(func() string { f, _ := progress(); return i18n.FormatPercent(f) }, "sub").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.NoShrink(true)).Role(ui.RoleNone)
				})
			})
		}
	})
}

// link is text that opens Settings → Playback; plain text while that page is
// not ported.
// desc is what the tooltip says, for assistive technology too.
func (c *cdm) link(text, desc string) {
	if !c.env.Routed("/settings") {
		line(text)
		return
	}
	// The bar is built outside the routed pages, where a ui.Link would hand
	// its URL to the browser: the link has none and the click goes to the router.
	l := ui.Link(text, "").Key("cdm-link").Style(theme.Type("sub"), style.TextColor(theme.C("ink")), style.Underline(true), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
	if desc != "" {
		l.Description(desc)
	}
	l.OnClick(func() {
		if c.env.Nav != nil && c.env.Routed("/settings") {
			c.env.Nav.Push(settingsPlayback)
		}
	})
}

// line is a plain line in the bar's sub style.
func line(text string) {
	theme.Text(text, "sub").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
}

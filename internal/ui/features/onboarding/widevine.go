package onboarding

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// widevineInfo is how Widevine's block reads its state: the icon, its
// colour, whether it turns, the state's words, the detail under them and
// whether Try again is offered.
type widevineInfo struct {
	icon, colour string
	spin         bool
	state        string
	detail       string
	retry        bool
}

// widevineInfoOf words Widevine's state (widevineBlock's switch).
func widevineInfoOf(view widevineState, status *services.CDMStatus) widevineInfo {
	version := ""
	if status != nil {
		version = status.Version
	}
	in := widevineInfo{detail: i18n.T("Google's component that plays Apple Music's protected songs. Sona downloads it, checks Google's signature and keeps it up to date.")}
	switch view {
	case viewUnavailable:
		in.icon, in.colour = "circle-slash", "ink-muted"
		in.state = i18n.T("Playback isn't available on this platform yet")
		in.detail = i18n.T("Browsing Apple Music and your library works as usual.")
	case viewUnsupported:
		in.icon, in.colour = "circle-slash", "ink-muted"
		in.state = i18n.T("Playback isn't available on this computer")
		in.detail = i18n.CDMProblem("unsupported_platform")
	case viewWaiting:
		in.icon, in.colour, in.spin = "loader-circle", "ink-muted", true
		in.state = i18n.T("Starting Widevine's download…")
	case viewDownloading:
		in.icon, in.colour, in.spin = "loader-circle", "ink-muted", true
		in.state = i18n.T("Downloading Widevine…")
		in.detail = i18n.T("Songs play once it's ready. The download carries on if you continue.")
	case viewReady:
		in.icon, in.colour = "circle-check", "positive"
		in.state = i18n.T("Widevine is ready")
		if version != "" {
			in.state = i18n.T("Widevine {version} is ready", "version", version)
		}
	case viewFailed:
		in.icon, in.colour = "circle-alert", "danger"
		if status != nil {
			in.state = i18n.CDMFailedState(status.Code)
			in.detail = i18n.CDMProblem(status.Code)
		} else {
			in.detail = ""
		}
	default: // loading
		in.detail = ""
	}
	in.retry = view == viewFailed && store.CDMCanRetry(status)
	if in.retry && in.detail != "" {
		in.detail += " " + i18n.T("Sona also tries again by itself later.")
	}
	return in
}

// widevineBlock is Widevine at the head of the Playback step, in one block:
// its state (a status, so a change is announced once), the download's bar
// while it runs, one line on what it means, and Try again after a failure
// Sona can retry. The download is Sona's own, started after the first paint
// (no consent step). Without playback on this platform it says so; where the
// engine needs no CDM it says nothing (WidevineStatus.tsx).
func (o *onboarding) widevineBlock() {
	view, status := o.widevineOf()
	info := ui.NewMemo(func() widevineInfo { return widevineInfoOf(view(), status()) })
	ui.Show(func() bool { return view() != viewNotNeeded }, func() {
		well().Children(func() {
			ui.Row().Key("head").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				out := ui.Row().Key("state").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).
					Role(ui.RoleStatus).TabStop(false).FocusRing(false)
				out.Label(func() string { return info.Get().state }).Description(func() string { return info.Get().detail })
				out.Ref(&o.stateEl)
				out.Children(func() {
					ui.DynamicOn(func() [3]string {
						i := info.Get()
						spin := ""
						if i.spin {
							spin = "spin"
						}
						return [3]string{i.icon, i.colour, spin}
					}, func(k [3]string) {
						if k[0] != "" {
							kit.SpinIcon(theme.Icon(k[0]), 16, theme.C(k[1]), k[2] == "spin").Key("icon")
						}
					})
					ui.Show(func() bool { return info.Get().state == "" }, func() {
						kit.Skeleton(160, 12)
					}, func() {
						theme.Text(func() string { return info.Get().state }, "ui").Style(style.FontWeight(500), style.TextColor(theme.C("ink")), style.Shrink(1), style.MinWidth(0))
					})
				})
				ui.Show(func() bool { return info.Get().retry }, func() {
					label := func() string {
						if o.retrying.Get() {
							return i18n.T("Retrying…")
						}
						return i18n.T("Try again")
					}
					kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "rotate-cw", Disabled: o.retrying}).Key("retry").OnClick(o.retryCDM)
				})
			})
			ui.Show(func() bool { return view() == viewDownloading && status() != nil }, func() {
				o.downloadBar(func() services.CDMStatus {
					if s := status(); s != nil {
						return *s
					}
					return services.CDMStatus{}
				})
			})
			ui.Show(func() bool { return info.Get().detail != "" }, func() {
				theme.Text(func() string { return info.Get().detail }, "sub").Key("detail").Style(style.TextColor(theme.C("ink-muted")), style.MaxWidth(480), style.Margin(4, 0, 0, 24))
			})
		})
	})
}

// downloadBar is the download's bar: the value is the bar's own, the figures
// beside it decoration.
func (o *onboarding) downloadBar(status func() services.CDMStatus) {
	type figures struct {
		value               float64
		valueText, figureTx string
	}
	of := ui.NewMemo(func() figures {
		s := status()
		fraction, known := store.CDMProgress(s)
		if !known {
			return figures{value: -1, figureTx: i18n.T("Starting…")}
		}
		percent := i18n.CDMPercent(s)
		received, total := i18n.FormatBytes(s.Received), i18n.FormatBytes(s.Total)
		return figures{
			value:     fraction,
			valueText: i18n.T("{percent}, {received} of {total}", "percent", percent, "received", received, "total", total),
			figureTx:  i18n.T("{percent} · {received} of {total}", "percent", percent, "received", received, "total", total),
		}
	})
	ui.Row().Key("bar").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Margin(10, 0, 0, 24)).Children(func() {
		kit.ProgressBar(func() float64 { return of.Get().value }, kit.ProgressOpts{
			A11yLabel: i18n.T("Widevine download"), ValueText: func() string { return of.Get().valueText }, Height: 6,
		}).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
		theme.Text(func() string { return of.Get().figureTx }, "meta").Style(style.TextColor(theme.C("ink-faint")), style.SingleLine(true), style.NoShrink(true))
	})
}

// retryCDM asks Go to download Widevine (or look for an update) now, through
// the shared kit.RetryCDMWith (which toasts a failure): Try again reads
// "Retrying…" and is disabled while the call runs, and the focus moves to the
// state, so it stays put when the button goes.
func (o *onboarding) retryCDM() {
	if o.retrying.Peek() {
		return
	}
	o.retrying.Set(true)
	if o.stateEl.Valid() {
		o.stateEl.Focus()
	}
	kit.RetryCDMWith(o.cdmSvc.Retry, func() { o.env.Post(func() { o.retrying.Set(false) }) })
}

package settings

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The Widevine helpers are v0.2.0's features/cdm (state.ts) with its msgids;
// the shared ones (store.CDMProgress, store.CDMCanRetry, kit.RetryCDMWith,
// i18n.CDMProblem, i18n.FormatBytes…) are used.

// cdmRow is Settings → Playback's Widevine row (CdmRow.tsx): the state in
// a status named by the row's label, a running download's bar, the notes,
// and Try again when a retry can help.
func (s *settings) cdmRow() {
	const id = "cdm"
	r := ui.NewMemoFunc(s.cdmStatus, nil)
	title := i18n.T("Widevine")
	desc := i18n.T("Google's Widevine plays Apple Music's protected songs. Sona downloads it from Google and keeps it up to date by itself; an update applies the next time playback starts.")
	known := func() bool { return r.Get().HasData }
	status := func() services.CDMStatus { return r.Get().Data }
	failed := func() bool { return known() && status().State == "failed" }
	ready := func() bool { return known() && status().State == "ready" }
	retry := func() bool { st := status(); return known() && store.CDMCanRetry(&st) }
	problem := func() string {
		if st := status(); known() && st.Code != "" {
			return i18n.CDMProblem(st.Code)
		}
		return ""
	}

	s.seen[id] = true
	ui.Column().Key("row:" + id).Style(style.Width(style.Fill)).Children(func() {
		s.line()
		in := ui.Row().Key("in").Style(style.Width(style.Fill), style.Margin(0, -rowWashInset), style.Padding(rowPadY, rowWashInset), style.Align(style.Start), style.Gap(rowGap), style.Radius(theme.Current().Radius["md"]))
		s.wash(in, id)
		var out ui.Element
		in.Children(func() {
			ui.Column().Key("text").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(rowTextWidth)).Children(func() {
				theme.Text(title, "label").Style(style.TextColor(theme.C("ink")))
				theme.Text(desc, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0))
				text := func() string {
					p := problem()
					if p != "" && retry() {
						p += " " + i18n.T("Sona also tries again by itself later.")
					}
					return p
				}
				ui.Show(func() bool { return problem() != "" }, func() {
					theme.Text(text, "secondary").Style(style.TextColor(theme.C("ink")), style.Margin(8, 0, 0, 0)).Role(ui.RoleText).Label(text)
				})
			})
			ui.Column().Key("control").Style(style.Width(selectWidth), style.NoShrink(true), style.Align(style.End), style.Gap(6), style.Padding(2, 0, 0, 0)).Children(func() {
				out = ui.Row().Key("state").Style(style.Align(style.Center), style.Gap(6)).Role(ui.RoleStatus).Label(title).Focusable().Description(func() string {
					if p := problem(); p != "" {
						return desc + " " + p
					}
					return desc
				})
				out.Children(func() {
					// What the state says is made again as it changes: a
					// handful of words, nothing to keep the focus on.
					ui.Dynamic(func() {
						st := status()
						switch {
						case failed():
							ui.Icon(theme.Icon("circle-alert")).Style(style.FontSize(16), style.TextColor(theme.C("danger")), style.NoShrink(true))
							theme.Text(i18n.CDMFailedState(st.Code), "secondary").Style(style.TextColor(theme.C("ink")), style.FontWeight(500))
						case ready():
							ui.Icon(theme.Icon("circle-check")).Style(style.FontSize(16), style.TextColor(theme.C("positive")), style.NoShrink(true))
							v := i18n.T("Ready")
							if st.Version != "" {
								v = i18n.T("Version {version}", "version", st.Version)
							}
							theme.Text(v, "secondary").Style(style.TextColor(theme.C("ink")))
						case known() && st.State == "downloading":
							theme.Text(i18n.T("Downloading…"), "secondary").Style(style.TextColor(theme.C("ink")))
						case known():
							theme.Text(i18n.T("Not downloaded yet"), "secondary").Style(style.TextColor(theme.C("ink-muted")))
						default:
							kit.Bar(128, 12)
						}
					})
				})
				note := func() string { return s.cdmNote(status(), ready()) }
				ui.Show(func() bool { return note() != "" }, func() {
					theme.Text(note, "meta").Style(style.TextColor(theme.C("ink-faint")), style.TextAlign(style.End))
				})
				ui.Show(func() bool { st := status(); return known() && (st.State == "downloading" || ready() && st.Updating) }, func() {
					cdmProgressBar(status)
				})
				ui.Show(retry, func() {
					// translators: Reads the sign-in from the system keyring again. Apple's wording: ASE.Web.Music.Error.TryAgain
					kit.Button(i18n.T("Try again"), kit.ButtonOpts{
						Variant: kit.Outline, Size: kit.SizeSM, Icon: "rotate-cw",
					}).Style(style.Margin(4, 0, 0, 0)).Description(problem).OnClick(func() { s.retryCDM(out) })
				})
			})
		})
		s.land(id, in, out, nil)
	})
}

// retryCDM asks Go to download again (kit.RetryCDMWith toasts a failure); the
// focus moves to the state (the button goes away while the download runs).
func (s *settings) retryCDM(state ui.Element) {
	state.Focus()
	kit.RetryCDMWith(s.cdm.Retry, nil)
}

// cdmNote is the line under the state: what happens to an installed copy.
func (s *settings) cdmNote(st services.CDMStatus, ready bool) string {
	switch {
	case ready && st.Updating:
		return i18n.T("Downloading an update…")
	case ready && st.Code != "":
		return i18n.T("Couldn't check for updates")
	case ready && st.CheckedAt > 0:
		return i18n.T("Checked for updates {checked}", "checked", i18n.RelativeTime(stampTime(st.CheckedAt), s.now()))
	}
	return ""
}

// cdmProgressBar is a download's bar: its value is the bar's own, the text
// beside it decoration. Unknown size: an empty bar.
func cdmProgressBar(status func() services.CDMStatus) {
	label := func() string {
		if status().Updating {
			return i18n.T("Widevine update")
		}
		return i18n.T("Widevine download")
	}
	progress := func() (float64, bool) { return store.CDMProgress(status()) }
	ui.Column().Key("progress").Style(style.Width(selectWidth), style.Gap(4)).Children(func() {
		st := status
		kit.ProgressBar(func() float64 {
			if f, ok := progress(); ok {
				return f
			}
			return -1
		}, kit.ProgressOpts{
			A11yLabel: label,
			ValueText: func() string {
				f, ok := progress()
				if !ok {
					return ""
				}
				return i18n.T("{percent}, {received} of {total}", "percent", i18n.FormatPercent(f), "received", i18n.FormatBytes(st().Received), "total", i18n.FormatBytes(st().Total))
			},
		})
		ui.Show(func() bool { _, ok := progress(); return ok }, func() {
			theme.Text(func() string {
				f, _ := progress()
				return i18n.T("{percent} · {received} of {total}", "percent", i18n.FormatPercent(f), "received", i18n.FormatBytes(st().Received), "total", i18n.FormatBytes(st().Total))
			}, "meta").Style(style.TextColor(theme.C("ink-faint")), style.TextAlign(style.End)).Role(ui.RoleNone)
		})
	})
}

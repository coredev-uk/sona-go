package settings

import (
	"context"
	"runtime"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// updateState outlives the section: a manual check in flight and its failure,
// and the running version's release notes being fetched.
type updateState struct {
	checking *ui.Signal[bool]
	failure  *ui.Signal[string]
	notes    *ui.Signal[bool]
}

// updateStateOf is the section's update state, its signals made on first use.
func (s *settings) updateStateOf() *updateState {
	us := stateOf[updateState](s, "updates")
	if us.checking == nil {
		us.checking, us.failure, us.notes = ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(false)
	}
	return us
}

// whyNotSelf explains an install that can't update itself, on the
// platforms that otherwise could (UpdateStatus.Disabled). On Windows the
// update unpacks beside the Sona folder (MyGo's UpdaterModule.Enabled
// probes the folder that holds it), so a folder the user can write but
// whose parent they can't still can't update.
func whyNotSelf(st services.UpdateStatus) string {
	switch st.Disabled {
	case services.UpdatesUnsigned:
		return i18n.T("This build has no update signing key, so it can't update itself.")
	case services.UpdatesNotWritable:
		if runtime.GOOS == "windows" {
			return i18n.T("Sona can't write in the folder that holds the Sona folder, where an update is unpacked, so it can't update itself. Move the Sona folder into a folder you own.")
		}
		return i18n.T("Sona can't write where it is installed, so it can't update itself. Move it to your Applications folder, or to a folder you own.")
	}
	return ""
}

// verdict is what the update check says: a line, a detail under it, and
// whether it is good news (+1), bad (-1) or neither (0).
type verdict struct {
	text, detail string
	ok           int
}

// updateVerdict words an update status (Updates.tsx verdict).
func (s *settings) updateVerdict(st services.UpdateStatus) verdict {
	switch {
	case !st.Checkable:
		if st.Current != "" {
			return verdict{text: i18n.T("Development build ({current}): not checked for updates", "current", st.Current)}
		}
		return verdict{text: i18n.T("Development build (no version): not checked for updates")}
	case st.Available:
		d := i18n.T("Download the new package from the release page, or update it with your package manager.")
		switch {
		case st.SelfUpdate:
			d = i18n.T("Install it now and Sona restarts into it. Your settings, sign-in and queue stay as they are.")
		case st.Disabled != "":
			d = whyNotSelf(st) + " " + i18n.T("Download the new version from the release page.")
		case st.AppImage:
			d = i18n.T("Update this AppImage in place with AppImageUpdate, or download the new one from the release page.")
		}
		v := verdict{text: i18n.T("Sona {latest} is available", "latest", st.Latest), detail: d}
		switch {
		case st.Installed:
			v.text, v.detail = i18n.T("Restarting into Sona {latest}…", "latest", st.Latest), ""
		case st.Installing:
			v.text, v.detail = i18n.T("Downloading Sona {latest}…", "latest", st.Latest), ""
		case st.InstallError != "":
			v.detail, v.ok = i18n.ErrorText(st.InstallError), -1
		}
		return v
	case st.Error == services.CodeRateLimited && st.RetryAt != 0:
		return verdict{text: i18n.T("Couldn't check GitHub for updates"), detail: i18n.RateLimitText(stampTime(st.RetryAt)), ok: -1}
	case st.Error != "":
		return verdict{text: i18n.T("Couldn't check GitHub for updates"), detail: i18n.ErrorText(st.Error), ok: -1}
	case st.Checked == 0:
		return verdict{text: i18n.T("Sona {current} · not checked yet", "current", st.Current)}
	}
	checked := i18n.RelativeTime(stampTime(st.Checked), s.now())
	text := i18n.T("Sona {current} is up to date", "current", st.Current)
	if st.Latest == "" {
		text = i18n.T("Sona {current} · no release published yet", "current", st.Current)
	}
	detail := i18n.T("Checked {checked}.", "checked", checked)
	if why := whyNotSelf(st); why != "" {
		detail += " " + why
	}
	return verdict{text: text, detail: detail, ok: 1}
}

// updatesGroup is the start-up update check and its latest result.
func (s *settings) updatesGroup(st func() config.Settings) {
	s.group("general-updates", i18n.T("Updates"), "", func() {
		s.switchRow(rowOpts{
			ID: "updates-check", Title: i18n.T("Check for updates when Sona starts"),
			Desc: i18n.T("Asks GitHub for the newest Sona release once the window has opened. Nothing about you, your account or your library is sent."),
		}, func() bool { return st().Updates.Check }, false, func(on bool) {
			s.save(func(n *config.Settings) { n.Updates.Check = on })
		})
		s.switchRow(rowOpts{
			ID: "updates-whatsnew", Title: i18n.T("Show what's new after an update"),
			Desc: i18n.T("Opens the release notes the first time Sona starts after an update. Asks GitHub for them once the window has opened."),
		}, func() bool { return st().Updates.WhatsNew }, false, func(on bool) {
			s.save(func(n *config.Settings) { n.Updates.WhatsNew = on })
		})
		us := s.updateStateOf()
		s.row(rowOpts{
			ID: "updates-notes", Title: i18n.T("Release notes"),
			Desc: i18n.T("What changed in the version of Sona you are running."),
		}, func() ui.Element {
			return kit.Button(i18n.T("Show"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "sparkles", Disabled: us.notes}).OnClick(func() {
				s.showCurrentNotes(us)
			})
		})
		ui.Show(func() bool { caps := s.caps(); return caps.HasData && selfUpdating(findContext{caps: &caps.Data}) }, func() {
			s.switchRow(rowOpts{
				ID: "updates-prereleases", Title: i18n.T("Test versions"),
				Desc: i18n.T("Also offers release candidates and other test versions, so a test build updates to the next one."),
			}, func() bool { return st().Updates.Prereleases }, false, func(on bool) {
				s.save(func(n *config.Settings) { n.Updates.Prereleases = on })
			})
		})
		res := ui.NewMemoFunc(s.updateStatus, nil)
		ui.Show(func() bool { return res.Get().HasData }, func() { s.updateStatusRow(func() services.UpdateStatus { return res.Get().Data }) })
	})
}

// updateStatusRow is the verdict with View release and Check now. st is the
// status as a function: the words and buttons follow it.
func (s *settings) updateStatusRow(st func() services.UpdateStatus) {
	us := s.updateStateOf()
	v := func() verdict { return s.updateVerdict(st()) }
	s.line()
	ui.Row().Key("update-status").Style(style.Width(style.Fill), style.Padding(rowPadY, 0), style.Align(style.Start), style.Justify(style.SpaceBetween), style.Gap(rowGap)).Children(func() {
		ui.Column().Key("text").Style(style.Shrink(1), style.MinWidth(0)).Children(func() {
			// The status is the words, not the row: the buttons beside them
			// change with them ("Check now" to "Checking…") and are not news.
			// A status is read when its text changes, whole.
			ui.Column().Key("said").Role(ui.RoleStatus).Label(i18n.T("Updates")).Children(func() {
				ui.Row().Key("line").Style(style.Gap(8), style.Align(style.Start)).Children(func() {
					ui.Show(func() bool { return v().ok > 0 }, func() {
						ui.Icon(theme.Icon("circle-check")).Style(style.FontSize(16), style.TextColor(theme.C("positive")), style.Margin(1, 0, 0, 0), style.NoShrink(true))
					})
					ui.Show(func() bool { return v().ok < 0 || us.failure.Get() != "" }, func() {
						ui.Icon(theme.Icon("circle-alert")).Style(style.FontSize(16), style.TextColor(theme.C("danger")), style.Margin(1, 0, 0, 0), style.NoShrink(true))
					})
					line := func() string {
						if f := us.failure.Get(); f != "" {
							return i18n.T("Couldn't check: {failure}", "failure", f)
						}
						return v().text
					}
					theme.Text(line, "secondary").Style(style.TextColor(theme.C("ink")), style.Shrink(1), style.MinWidth(0),
						style.Dynamic(func() style.Attr {
							if st().Available {
								return style.FontWeight(500)
							}
							return style.Of()
						}))
				})
				ui.Show(func() bool { return v().detail != "" && us.failure.Get() == "" }, func() {
					theme.Text(func() string { return v().detail }, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Margin(4, 0, 0, 0), style.MaxWidth(448))
				})
			})
			ui.Show(func() bool { u := st(); return u.Installing && u.Total > 0 }, func() {
				kit.ProgressBar(func() float64 { u := st(); return float64(u.Downloaded) / max(float64(u.Total), 1) }, kit.ProgressOpts{A11yLabel: i18n.T("Update download")}).
					Style(style.MaxWidth(280), style.Margin(6, 0, 0, 0))
			})
		})
		ui.Row().Key("actions").Style(style.NoShrink(true), style.Gap(8)).Children(func() {
			ui.Show(func() bool { u := st(); return u.Available && u.Notes != "" && !u.Installing }, func() {
				kit.Button(i18n.T("What's new"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "sparkles"}).OnClick(func() { s.env.Surfaces.OpenReleaseNotes() })
			})
			ui.Show(func() bool { u := st(); return u.Available && !u.Installing }, func() {
				kit.Button(i18n.T("View release"), kit.ButtonOpts{Size: kit.SizeSM, Icon: "external-link"}).OnClick(s.openRelease)
			})
			ui.Show(func() bool { u := st(); return u.Available && u.SelfUpdate && !u.Installed }, func() {
				label := func() string {
					if st().Installing {
						return i18n.T("Downloading…")
					}
					return i18n.T("Install and restart")
				}
				kit.Button(label, kit.ButtonOpts{Size: kit.SizeSM, Icon: "arrow-down", Disabled: func() bool { return st().Installing }}).OnClick(s.installNow)
			})
			ui.Show(func() bool { return st().Checkable }, func() {
				label := func() string {
					if us.checking.Get() {
						return i18n.T("Checking…")
					}
					return i18n.T("Check now")
				}
				kit.Button(label, kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Icon: "rotate-cw", Spin: us.checking, Disabled: us.checking}).OnClick(func() { s.checkNow(us) })
			})
		})
	})
}

// openRelease opens the release page; failure toasts.
func (s *settings) openRelease() {
	u := s.updates
	go func() {
		if err := u.OpenRelease(); err != nil {
			s.env.Post(func() { kit.ToastErrorf(i18n.T("Couldn't open the release"), i18n.ErrorMessage(err)) })
		}
	}()
}

// installNow installs the update and restarts; the status events carry the
// progress, and a failure toasts besides showing in the row.
func (s *settings) installNow() {
	u := s.updates
	go func() {
		if _, err := u.Install(context.Background()); err != nil {
			s.env.Post(func() { kit.ToastErrorf(i18n.T("Couldn't install the update"), i18n.ErrorMessage(err)) })
		}
	}()
}

// checkNow runs the check; its result replaces the cached status.
func (s *settings) checkNow(us *updateState) {
	us.checking.Set(true)
	us.failure.Set("")
	u := s.updates
	go func() {
		st, err := u.Check(context.Background())
		s.env.Post(func() {
			us.checking.Set(false)
			if err != nil {
				us.failure.Set(i18n.ErrorMessage(err))
				s.env.Queries.Invalidate(store.KeyUpdates)
				return
			}
			store.Set(s.env.Queries, store.KeyUpdates, st)
		})
	}()
}

// showCurrentNotes fetches the running version's release notes and opens them
// in the What's New dialog; a release with none says so, and a failed fetch
// toasts.
func (s *settings) showCurrentNotes(us *updateState) {
	us.notes.Set(true)
	u := s.updates
	go func() {
		w, err := u.CurrentNotes(context.Background())
		s.env.Post(func() {
			us.notes.Set(false)
			switch {
			case err != nil:
				kit.ToastFailure(i18n.T("Couldn't load the release notes"), err)
			case w.Notes == "":
				kit.ShowToast(kit.ToastSpec{Title: i18n.T("This version has no release notes"), Kind: kit.ToastInfo})
			default:
				s.env.Surfaces.OpenWhatsNew(w)
			}
		})
	}()
}

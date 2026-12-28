package settings

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// keyPrevious is the version the last update kept (UpdatesService.Previous),
// asked again each time Diagnostics opens.
var keyPrevious = store.Key{"diagnostics", "previous"}

// previousAPI is what the row asks of UpdatesService.
type previousAPI interface {
	Previous() services.PreviousVersion
	RestorePrevious() error
}

// previousState outlives the section: a restore in flight and why the last
// one failed.
type previousState struct {
	busy    *ui.Signal[bool]
	failure *ui.Signal[string]
}

// previousVersion is Settings → Diagnostics → Updates → Previous version:
// the version the last update replaced, with "Restore…" to go back to it.
// The group isn't there where Sona doesn't update itself (Linux, a
// development build) or while nothing is kept: UpdatesService.Previous says
// so, and the row is not a stub that fails when pressed. A restore under way
// or a failed one keeps the row up.
func (s *settings) previousVersion() {
	api := s.diagSeams().previous(s)
	if api == nil {
		return
	}
	st := stateOf[previousState](s, "previous-version")
	if st.busy == nil {
		st.busy, st.failure = ui.NewSignal(false), ui.NewSignal("")
	}
	q := ui.NewMemoFunc(func() store.Result[services.PreviousVersion] {
		return store.Use(s.env.Queries, keyPrevious, func(context.Context) (services.PreviousVersion, error) {
			return api.Previous(), nil
		})
	}, nil)
	shown := func() bool {
		r := q.Get()
		return (r.HasData && r.Data.Available) || st.busy.Get() || st.failure.Get() != ""
	}
	version := func() string { return q.Get().Data.Version }
	desc := func() string {
		if v := version(); v != "" {
			return i18n.T("{version} is kept from your last update.", "version", v)
		}
		return i18n.T("The version from your last update is kept.")
	}
	ui.Show(shown, func() {
		s.group("previous-version", i18n.T("Updates"), "", func() {
			s.row(rowOpts{
				ID: "previous-version", Title: i18n.T("Previous version"), Desc: desc,
				Notes: func() {
					ui.Show(func() bool { return st.failure.Get() != "" }, func() {
						ui.Column().Key("failure").Style(style.Width(style.Fill), style.Margin(8, 0, 0, 0)).Children(func() {
							kit.AlertLine(st.failure)
						})
					})
				},
			}, func() ui.Element {
				label := func() string {
					if st.busy.Get() {
						return i18n.T("Restoring…")
					}
					return i18n.T("Restore…")
				}
				return kit.Button(label, kit.ButtonOpts{
					Variant: kit.Outline, Size: kit.SizeSM, Icon: "rotate-ccw", Spin: st.busy, Disabled: st.busy,
				}).OnClick(func() { s.askRestore(st, api, version()) })
			})
		})
	})
}

// askRestore asks before going back: Sona restarts. The question stays up,
// busy, while the restore runs.
func (s *settings) askRestore(st *previousState, api previousAPI, version string) {
	title := i18n.T("Go Back to the Previous Version?")
	body := i18n.T("Sona restarts on the previous version. Your settings, sign-in and library are kept.")
	if version != "" {
		title = i18n.T("Go back to {version}?", "version", version)
		body = i18n.T("Sona restarts on {version}. Your settings, sign-in and library are kept.", "version", version)
	}
	kit.Confirm(kit.ConfirmOptions{
		Title: title, Body: body, ConfirmLabel: i18n.T("Restore and restart"), BusyLabel: i18n.T("Restoring…"), Hold: true,
	}, func(ok bool) {
		if ok {
			s.restorePrevious(st, api)
		}
	})
}

// restorePrevious puts the previous version back; Sona then restarts, so a
// success leaves the question busy until the window closes. A failure closes
// it and says why in the row.
func (s *settings) restorePrevious(st *previousState, api previousAPI) {
	if st.busy.Peek() {
		return
	}
	st.busy.Set(true)
	st.failure.Set("")
	go func() {
		err := api.RestorePrevious()
		s.env.Post(func() {
			if err == nil {
				return
			}
			st.busy.Set(false)
			st.failure.Set(i18n.T("Couldn't restore the previous version. {reason}", "reason", i18n.ErrorMessage(err)))
			kit.ConfirmClose()
			s.env.Queries.Invalidate(keyPrevious)
		})
	}()
}

package updates

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// offered is the update on offer for the notes dialog: a newer release than
// this build, whether or not the notice offers it (Settings → General says
// it is available after the user went back from it, and opens the notes too).
// Followed.
func (u *updates) offered() (services.UpdateStatus, bool) {
	r := store.UseUpdates(u.env.Queries, u.env.Core)
	if !r.HasData || !r.Data.Available {
		return services.UpdateStatus{}, false
	}
	return r.Data, true
}

// dialog is the Layer: the release notes dialog, open while Surfaces says so
// (the row's and Settings' "What's new") and while there is an update to show.
// Where Sona updates itself it ends in "Install and restart", the install the
// row offers (it closes the dialog as the install starts: the row and the bell
// carry its progress), beside "View release"; elsewhere "View release" is its
// one action, which leaves the dialog open behind the browser.
func (u *updates) dialog() {
	s := u.env.Surfaces
	open := ui.NewSignal(false)
	// what the dialog shows of the offer: it is made again (kit reads a
	// dialog's words as it opens) when one of these changes, not on every
	// byte of the download.
	type shown struct {
		on                          bool
		latest, notes               string
		installFailed               services.ErrorCode
		published                   int64
		self, installing, installed bool
	}
	offer := ui.NewMemo(func() shown {
		st, ok := u.offered()
		return shown{ok, st.Latest, st.Notes, st.InstallError, st.Published, st.SelfUpdate, st.Installing, st.Installed}
	})
	ui.Watch(func() bool { return s.ReleaseNotesOpen() && offer.Get().on }, func(want, _ bool) { open.Set(want) })
	// The notes close with no update on offer.
	ui.Watch(func() bool { return s.ReleaseNotesOpen() && !offer.Get().on }, func(orphan, _ bool) {
		if orphan {
			s.CloseReleaseNotes()
		}
	})
	ui.Watch(open.Get, func(now, was bool) {
		if was && !now {
			s.CloseReleaseNotes()
		}
	})
	ui.DynamicOn(offer.Get, func(st shown) {
		u.notes.Show(open, func() kit.ReleaseNotesSpec {
			return u.notesSpec(open, st.latest, st.notes, st.published, st.self, st.installing || st.installed, st.installFailed != "")
		})
	})
}

// notesSpec is the dialog's words and actions for an offer.
func (u *updates) notesSpec(open *ui.Signal[bool], latest, notes string, published int64, self, busy, failed bool) kit.ReleaseNotesSpec {
	spec := kit.ReleaseNotesSpec{Version: latest, Notes: notes}
	if published > 0 {
		spec.Published = time.UnixMilli(published)
	}
	view := kit.ReleaseNotesAction{Label: i18n.T("View release"), Icon: "external-link", IconAfter: true, Run: u.view}
	switch {
	case self && busy:
		spec.Secondary = view
	case self:
		label := i18n.T("Install and restart")
		if failed {
			label = i18n.T("Try again")
		}
		spec.Secondary = view
		spec.Primary = kit.ReleaseNotesAction{Label: label, Icon: "arrow-down", Run: func() {
			open.Set(false)
			u.installAndRestart()
		}}
	default:
		spec.Primary = view
	}
	return spec
}

// openLink opens a link of the notes in the browser (kit.NewMarkdown hands it
// web addresses only); a failure toasts "Couldn't open the link".
func (u *updates) openLink(url string) {
	if u.env.OpenURL == nil {
		return
	}
	if err := u.env.OpenURL(url); err != nil {
		kit.ToastFailure(i18n.T("Couldn't open the link"), err)
	}
}

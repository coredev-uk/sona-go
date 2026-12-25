package updates

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// layers is the module's Layer: the release notes dialog of the update on
// offer and the What's New dialog of the one just installed, and the
// announcement of the update (made here because the layer is always built).
func (u *updates) layers() {
	u.announce()
	u.dialog()
	u.whatsNewDialog()
}

// idle reports whether nothing else holds the window: not the first-run setup
// (a fresh install is not an update, but a computer set up before Sona
// recorded versions may still be in it), the account dialog nor the release
// notes of an update on offer, and no other dialog. Followed: What's New
// opens as the last of them goes.
func (u *updates) idle() bool {
	s := u.env.Surfaces
	if s.SetupOpen() || s.AccountOpen() || s.ReleaseNotesOpen() {
		return false
	}
	shown := u.dialogShown
	if shown == nil {
		shown = kit.DialogShown
	}
	return !shown()
}

// whatsNewDialog is the What's New dialog: the notes of the version just
// installed, with Close as its one action, open while Surfaces says so.
//
// Go fetches the notes after the first start of a new version and sends them
// (store.UseWhatsNew); they wait here until the window is idle, then open the
// dialog and are marked seen (UpdatesService.MarkWhatsNewSeen), so they show
// once. Settings → General → Updates opens the running version's notes the
// same way without waiting.
func (u *updates) whatsNewDialog() {
	s := u.env.Surfaces
	open := ui.NewSignal(false)
	pending := ui.NewMemo(func() bool {
		if _, ok := s.WhatsNew(); ok {
			return false
		}
		r := store.UseWhatsNew(u.env.Queries, u.env.Core)
		return r.HasData && r.Data.Version != ""
	})
	ui.Watch(func() bool { return pending.Get() && u.idle() }, func(ready, _ bool) {
		if !ready {
			return
		}
		w, ok := store.Peek[services.WhatsNew](u.env.Queries, store.KeyWhatsNew)
		if !ok || w.Version == "" {
			return
		}
		s.OpenWhatsNew(w)
		store.Set(u.env.Queries, store.KeyWhatsNew, services.WhatsNew{})
		if u.markSeen != nil {
			u.markSeen(w.Version)
		}
	})
	// The dialog is open while Surfaces says so, and closing it tells Surfaces.
	ui.Watch(func() bool { _, ok := s.WhatsNew(); return ok }, func(shown, _ bool) { open.Set(shown) })
	ui.Watch(open.Get, func(now, was bool) {
		if was && !now {
			s.CloseWhatsNew()
		}
	})
	u.whatsNew.Show(open, func() kit.ReleaseNotesSpec {
		w, _ := s.WhatsNew()
		spec := kit.ReleaseNotesSpec{Version: w.Version, Notes: w.Notes}
		if w.Published > 0 {
			spec.Published = time.UnixMilli(w.Published)
		}
		return spec
	})
}

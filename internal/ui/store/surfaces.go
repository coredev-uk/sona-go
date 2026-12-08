package store

import "github.com/coredev-uk/sona-go/internal/services"

// The first-run setup's steps, in order. A step name is what OpenSetup takes
// and Surfaces.SetupStep returns; an unknown one means SetupWelcome.
const (
	SetupWelcome     = "welcome"
	SetupAccount     = "account"
	SetupPlayback    = "playback"
	SetupConnections = "connections"
	SetupAppearance  = "appearance"
	SetupDesktop     = "desktop"
	SetupDone        = "done"
)

// Surfaces is the open state of the surfaces any feature may ask for: the
// account dialog (features/auth), the first-run setup layer
// (features/onboarding) and the release notes dialog (features/updates).
// v0.2.0's shared/lib/account.ts and setup.ts, so every "Sign in" action,
// Settings → General's "Set up Sona again" and its "What's new" can open
// them without importing the feature that draws them.
//
// Its getters are followed (Version). Main thread only: it is read by
// bindings and written by what the user did (a click, a shortcut), never
// from a goroutine.
type Surfaces struct {
	account  bool
	setup    bool
	step     string
	notes    bool
	whatsNew services.WhatsNew
	ver      Version
}

// OpenWhatsNew shows the What's New dialog with w's release notes (the
// version just installed; Settings → General → Updates opens the running
// version's again). It replaces one that is open.
func (s *Surfaces) OpenWhatsNew(w services.WhatsNew) {
	s.whatsNew = w
	s.ver.Bump()
}

// CloseWhatsNew hides the What's New dialog.
func (s *Surfaces) CloseWhatsNew() {
	s.whatsNew = services.WhatsNew{}
	s.ver.Bump()
}

// WhatsNew is the notes the What's New dialog shows, with ok false while it is
// closed.
func (s *Surfaces) WhatsNew() (w services.WhatsNew, ok bool) {
	s.ver.Track()
	return s.whatsNew, s.whatsNew.Version != ""
}

// NewSurfaces is a Surfaces with all of them closed.
func NewSurfaces() *Surfaces { return &Surfaces{} }

// OpenReleaseNotes shows the release notes dialog (the notes of the update on
// offer).
func (s *Surfaces) OpenReleaseNotes() {
	s.notes = true
	s.ver.Bump()
}

// CloseReleaseNotes hides the release notes dialog.
func (s *Surfaces) CloseReleaseNotes() {
	s.notes = false
	s.ver.Bump()
}

// ReleaseNotesOpen reports whether the release notes dialog is open.
func (s *Surfaces) ReleaseNotesOpen() bool {
	s.ver.Track()
	return s.notes
}

// OpenAccount shows the account dialog. While the setup is open it goes to
// the setup's Apple Music step instead (the account is part of the setup).
func (s *Surfaces) OpenAccount() {
	defer s.ver.Bump()
	if s.setup {
		s.step = SetupAccount
		return
	}
	s.account = true
}

// CloseAccount hides the account dialog.
func (s *Surfaces) CloseAccount() {
	s.account = false
	s.ver.Bump()
}

// AccountOpen reports whether the account dialog is open.
func (s *Surfaces) AccountOpen() bool {
	s.ver.Track()
	return s.account
}

// OpenSetup opens the first-run setup at a step (SetupWelcome… SetupDone; ""
// or an unknown name is the welcome). Opening it while it is open only
// jumps to the step. The account dialog closes: the setup covers the window.
func (s *Surfaces) OpenSetup(step string) {
	defer s.ver.Bump()
	s.setup = true
	s.account = false
	s.step = step
	if !validSetupStep(step) {
		s.step = SetupWelcome
	}
}

// CloseSetup hides the setup.
func (s *Surfaces) CloseSetup() {
	s.setup = false
	s.ver.Bump()
}

// SetupOpen reports whether the setup is open.
func (s *Surfaces) SetupOpen() bool {
	s.ver.Track()
	return s.setup
}

// SetupStep is the step the setup shows (SetupWelcome when it never opened).
func (s *Surfaces) SetupStep() string {
	s.ver.Track()
	if !validSetupStep(s.step) {
		return SetupWelcome
	}
	return s.step
}

// SetSetupStep moves the open setup to a step.
func (s *Surfaces) SetSetupStep(step string) {
	if validSetupStep(step) {
		s.step = step
		s.ver.Bump()
	}
}

func validSetupStep(step string) bool {
	switch step {
	case SetupWelcome, SetupAccount, SetupPlayback, SetupConnections, SetupAppearance, SetupDesktop, SetupDone:
		return true
	}
	return false
}

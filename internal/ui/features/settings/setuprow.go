package settings

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// setupRow opens the first-run setup again over Settings.
func (s *settings) setupRow() {
	s.row(rowOpts{
		ID: "setup-again", Title: i18n.T("First-run setup"),
		Desc: i18n.T("Sign in, then how Sona plays, connects, looks and starts, one step at a time, as on Sona's first start."),
	}, func() ui.Element {
		return kit.Button(i18n.T("Set up Sona again"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).OnClick(func() {
			s.env.Surfaces.OpenSetup(store.SetupWelcome)
		})
	})
}

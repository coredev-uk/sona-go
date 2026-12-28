// Package onboarding is the first-run setup (v0.2.0's features/onboarding): a
// layer over the whole window, opened by Go on a first start (/welcome,
// services.StartRoute), by its /welcome?step= links and by Settings →
// General's "Set up Sona again" (store.Surfaces.OpenSetup), that signs the
// user in and sets how Sona plays, looks and starts, in seven steps that can
// each be skipped: welcome, Apple Music, playback, connections, appearance,
// desktop and done. Every control saves its setting at once through
// kit.UpdateSettings; reaching the last step, or leaving earlier, marks the
// setup completed once.
package onboarding

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// welcomePath is the route that opens the setup.
const welcomePath = "/welcome"

// onboarding is the feature's state. The open setup and its step live in
// env.Surfaces, outside the layer (a language change makes the whole tree
// again and keeps the step); what is here is what one opening of the layer
// keeps while its parts are made again.
type onboarding struct {
	env  *module.Env
	deps account.Deps

	// What the steps ask of Go besides settings and capabilities; tests
	// replace them with fakes.
	scrobbler    scrobbleAPI
	integrations integrationsAPI
	translations translationsAPI
	cdmSvc       cdmAPI

	// shown is the step the layer has arrived at, "" while it is closed.
	shown string
	// sec is the Apple Music step's sign-in section, made for the step it is
	// kept for (secStep).
	sec     *account.Section
	secStep string

	// The Widevine block: Try again is running, and the state it moves the
	// focus to.
	retrying *ui.Signal[bool]
	stateEl  ui.Element

	// Connections: Last.fm's approval call is in flight; the ListenBrainz
	// token form is open, with its token, a check in flight and what the
	// last attempt said, and the focus goes back to Connect once when it
	// closes.
	lastfmBusy, lb, lbBusy *ui.Signal[bool]
	lbToken, lbErr         *ui.Signal[string]
	focusConnect           bool

	// The language asked for, until Go confirms it (settings:changed): then
	// every query is fetched again in it.
	language      string
	languageAsked bool
}

// New is the setup's module.
func New(env *module.Env) module.Module {
	o := newOnboarding(env, account.NewDeps(env),
		services.Service[services.ScrobbleService](env.Core),
		services.Service[services.IntegrationsService](env.Core),
		services.Service[services.TranslationsService](env.Core),
		services.Service[services.CDMService](env.Core))
	return module.Module{
		ID: "onboarding",
		Routes: []module.Route{{
			Pattern: welcomePath,
			Title:   func(*ui.Route) string { return i18n.T("Set Up Sona") },
			Build:   o.welcome,
		}},
		Slots: module.Slots{Layer: o.layer, LayerOpen: env.Surfaces.SetupOpen},
		Init:  o.init,
	}
}

func newOnboarding(env *module.Env, deps account.Deps, sc scrobbleAPI, in integrationsAPI, tr translationsAPI, cdm cdmAPI) *onboarding {
	return &onboarding{
		env: env, deps: deps, scrobbler: sc, integrations: in, translations: tr, cdmSvc: cdm,
		retrying: ui.NewSignal(false), lastfmBusy: ui.NewSignal(false), lb: ui.NewSignal(false), lbBusy: ui.NewSignal(false),
		lbToken: ui.NewSignal(""), lbErr: ui.NewSignal(""),
	}
}

// welcome is /welcome?step=…: it opens the setup over the start page at that
// step and redirects (replace) there; the route itself is never shown. A
// missing or unknown step starts at the beginning. Go opens the main window
// on it on a first start (services.StartRoute). "/" is Home's route.
func (o *onboarding) welcome(r *ui.Route) {
	step := parseStep(r.Query("step"))
	// Opening the setup and the redirect are writes: made as the page is
	// shown, not while it is made.
	ui.Current().Post(func() {
		o.env.Surfaces.OpenSetup(step)
		o.env.Nav.Replace("/")
	})
}

// init follows the saved language: once Go has it, every query is fetched
// again, so Apple's content comes in the new language too (useSetLanguage's
// onSuccess).
func (o *onboarding) init() {
	store.On(o.env.Bus, services.EventSettingsChanged, func(s config.Settings) {
		if o.languageAsked && s.Language == o.language {
			o.languageAsked = false
			o.env.Queries.Invalidate()
		}
	})
}

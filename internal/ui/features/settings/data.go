package settings

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// systemAPI is what the page asks of SystemService.
type systemAPI interface {
	Settings() config.Settings
}

// platformAPI is what the page asks of PlatformService.
type platformAPI interface {
	Capabilities() services.Capabilities
}

// open makes the two queries the page follows; call it as the page is made.
// Everything the page makes reads them through cfg and caps.
func (s *settings) open() {
	s.cfgM = ui.NewMemoFunc(func() store.Result[config.Settings] {
		return store.UseSettings(s.env.Queries, s.env.Core)
	}, nil)
	s.capsM = ui.NewMemoFunc(func() store.Result[services.Capabilities] {
		return store.UseCapabilities(s.env.Queries, s.env.Core)
	}, nil)
}

// cfg is the settings (queries.ts useSettings): Go's, cached under
// ["settings"] and kept current by settings:changed. Followed: read it in a
// binding.
func (s *settings) cfg() store.Result[config.Settings] {
	if s.cfgM != nil {
		return s.cfgM.Get()
	}
	return store.UseSettings(s.env.Queries, s.env.Core)
}

// caps is what this platform supports (capabilities.ts): fixed for the
// process, so fetched once. Followed.
func (s *settings) caps() store.Result[services.Capabilities] {
	if s.capsM != nil {
		return s.capsM.Get()
	}
	return store.UseCapabilities(s.env.Queries, s.env.Core)
}

// st is the settings as a function, for what follows them: the rows read it
// in their bindings. Until they are there it is the zero value (a section
// builds its rows once both have arrived: see section).
func (s *settings) st() config.Settings { return s.cfg().Data }

// cfgNow is the settings in a handler, not followed.
func (s *settings) cfgNow() config.Settings {
	v, _ := store.Peek[config.Settings](s.env.Queries, store.KeySettings)
	return v
}

// ready is both answers, once they are there: what a section needs before
// it builds its rows (until then it shows its skeleton). Followed.
func (s *settings) ready() (config.Settings, services.Capabilities, bool) {
	st, c := s.cfg(), s.caps()
	if !st.HasData || !c.HasData {
		return config.Settings{}, services.Capabilities{}, false
	}
	return st.Data, c.Data, true
}

// isReady is whether both are there: a condition for ui.Show.
func (s *settings) isReady() bool {
	_, _, ok := s.ready()
	return ok
}

// section builds what a section shows: its skeleton (loading rows) until the
// settings and the capabilities are there, a retry block when they failed,
// then build once with the capabilities (fixed for the process). what
// builds the rows; it reads the settings through s.st() in its bindings.
func (s *settings) section(loading int, build func(caps services.Capabilities)) {
	ui.Show(func() bool { return !s.isReady() && s.loadErr() == nil }, func() { s.loading(loading) })
	ui.Show(func() bool { return !s.isReady() && s.loadErr() != nil }, func() {
		kit.ErrorBlock(i18n.T("Couldn't read Sona's settings"), func() error { return s.loadErr() }, kit.ErrorBlockOpts{
			OnRetry: func() { s.env.Queries.Invalidate(store.KeySettings, store.KeyCapabilities) },
		})
	})
	ui.Show(s.isReady, func() {
		build(ui.Untrack(func() services.Capabilities { return s.caps().Data }))
	})
}

// loadErr is the error of the first read that failed, nil while none did.
func (s *settings) loadErr() error {
	st, caps := s.cfg(), s.caps()
	return firstErr(st.HasData, st.Err, caps.HasData, caps.Err)
}

// save applies change to a copy of the settings and saves it (kit.UpdateSettings,
// v0.2.0's useUpdateSettings): the cache and the appearance update at once,
// Go's answer replaces them, and on failure the old value comes back with a
// toast "Couldn't save the setting". Every control of the page saves itself
// with it.
func (s *settings) save(change func(*config.Settings)) {
	kit.UpdateSettings(s.env.Queries, s.env.Core, change)
}

// Query keys of the live state the sections show (scrobble.ts,
// integrations.ts); Go's scrobble:changed and integrations:status replace
// them.
var (
	keyScrobble     = store.Key{"scrobble", "status"}
	keyIntegrations = store.Key{"integrations", "status"}
)

// scrobbleAPI and integrationsAPI are what the sections ask of
// ScrobbleService and IntegrationsService.
type scrobbleAPI interface {
	Status() services.ScrobbleStatus
	ConnectLastFM(ctx context.Context) (services.ScrobbleStatus, error)
	CancelConnect()
	ConnectListenBrainz(ctx context.Context, token string) (services.ScrobbleStatus, error)
	Disconnect(provider string) (services.ScrobbleStatus, error)
}

type integrationsAPI interface {
	Status() services.IntegrationsStatus
}

// scrobbleStatus is the scrobblers' live state (useScrobbleStatus).
func (s *settings) scrobbleStatus() store.Result[services.ScrobbleStatus] {
	return store.Use(s.env.Queries, keyScrobble, func(context.Context) (services.ScrobbleStatus, error) {
		return s.scrobbler.Status(), nil
	})
}

// integrationsStatus is the integrations' live state (useIntegrationsStatus).
func (s *settings) integrationsStatus() store.Result[services.IntegrationsStatus] {
	return store.Use(s.env.Queries, keyIntegrations, func(context.Context) (services.IntegrationsStatus, error) {
		return s.integrations.Status(), nil
	})
}

// cdmAPI and updatesAPI are what the sections ask of CDMService and
// UpdatesService.
type cdmAPI interface {
	Retry() error
}

type updatesAPI interface {
	Check(ctx context.Context) (services.UpdateStatus, error)
	OpenRelease() error
	CurrentNotes(ctx context.Context) (services.WhatsNew, error)
	Install(ctx context.Context) (services.UpdateStatus, error)
	previousAPI
}

// cdmStatus is the Widevine CDM's state: the shared mirror (store.KeyCDM)
// the cdm module keeps current from Go's cdm:status.
func (s *settings) cdmStatus() store.Result[services.CDMStatus] {
	return store.UseCDM(s.env.Queries, s.env.Core)
}

// updateStatus is the update check's latest result: the shared mirror
// (store.KeyUpdates) the updates module keeps current; a manual check writes
// its answer to it too.
func (s *settings) updateStatus() store.Result[services.UpdateStatus] {
	return store.UseUpdates(s.env.Queries, s.env.Core)
}

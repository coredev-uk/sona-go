package onboarding

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// What the steps read and ask of Go. The query keys are v0.2.0's, which
// Settings shares: Go's scrobble:changed and integrations:status events
// (followed by the settings module) replace them.
var (
	keyScrobble     = store.Key{"scrobble", "status"}
	keyIntegrations = store.Key{"integrations", "status"}
	// keyLanguages is the language list asked for with the share the UI
	// needs of Apple's locales (the prefix {"translations","languages"} is
	// what Settings invalidates when Go's locale table arrives).
	keyLanguages = store.Key{"translations", "languages", i18n.SelectableShare}
)

// scrobbleAPI is what the Connections step asks of ScrobbleService.
type scrobbleAPI interface {
	Status() services.ScrobbleStatus
	ConnectLastFM(ctx context.Context) (services.ScrobbleStatus, error)
	CancelConnect()
	ConnectListenBrainz(ctx context.Context, token string) (services.ScrobbleStatus, error)
}

// integrationsAPI is what it asks of IntegrationsService.
type integrationsAPI interface {
	Status() services.IntegrationsStatus
}

// translationsAPI is what the Welcome step's language asks of
// TranslationsService.
type translationsAPI interface {
	Languages(minShare float64) services.AppleLanguages
}

// cdmAPI is what the Widevine block asks of CDMService.
type cdmAPI interface {
	Retry() error
}

// What the steps follow. Each step makes the memos it reads as it is made
// (a memo holds its query while the step lasts), and its controls follow
// them; nothing here is read where a step is only being made.

// memoOf is a query's result in a memo, as store.Query makes of a fetch.
func memoOf[T any](use func() store.Result[T]) *ui.Memo[store.Result[T]] {
	return ui.NewMemoFunc(use, nil)
}

// settingsQ is the settings (queries.ts useSettings): Go's, cached under
// ["settings"] and kept current by settings:changed.
func (o *onboarding) settingsQ() *ui.Memo[store.Result[config.Settings]] {
	return memoOf(func() store.Result[config.Settings] { return store.UseSettings(o.env.Queries, o.env.Core) })
}

// capsQ is what this platform supports (capabilities.ts).
func (o *onboarding) capsQ() *ui.Memo[store.Result[services.Capabilities]] {
	return memoOf(func() store.Result[services.Capabilities] { return store.UseCapabilities(o.env.Queries, o.env.Core) })
}

// privateQ is private listening's state.
func (o *onboarding) privateQ() *ui.Memo[store.Result[services.PrivateState]] {
	return memoOf(func() store.Result[services.PrivateState] { return store.UsePrivate(o.env.Queries, o.env.Core) })
}

// authQ is the sign-in status.
func (o *onboarding) authQ() *ui.Memo[store.Result[services.AuthStatus]] {
	return account.QueryStatus(o.deps)
}

// signedInOf is whether the account is signed in (or being checked), followed.
func signedInOf(auth *ui.Memo[store.Result[services.AuthStatus]]) func() bool {
	return func() bool { return account.HasAccount(auth.Get().Data.State) }
}

// widevineOf follows Widevine's state: the view from the capabilities and the
// download, and the download's status (nil until Go answers).
func (o *onboarding) widevineOf() (view func() widevineState, status func() *services.CDMStatus) {
	caps := o.capsQ()
	cdm := memoOf(func() store.Result[services.CDMStatus] { return store.UseCDM(o.env.Queries, o.env.Core) })
	capsOf := func() *services.Capabilities {
		if r := caps.Get(); r.HasData {
			c := r.Data
			return &c
		}
		return nil
	}
	status = func() *services.CDMStatus {
		if r := cdm.Get(); r.HasData {
			c := r.Data
			return &c
		}
		return nil
	}
	state := ui.NewMemo(func() widevineState { return widevineView(capsOf(), status()) })
	return state.Get, status
}

// scrobbleQ is the scrobblers' live state (useScrobbleStatus).
func (o *onboarding) scrobbleQ() *ui.Memo[store.Result[services.ScrobbleStatus]] {
	api := o.scrobbler
	return memoOf(func() store.Result[services.ScrobbleStatus] {
		return store.Use(o.env.Queries, keyScrobble, func(context.Context) (services.ScrobbleStatus, error) {
			return api.Status(), nil
		})
	})
}

// integrationsQ is the integrations' live state (useIntegrationsStatus).
func (o *onboarding) integrationsQ() *ui.Memo[store.Result[services.IntegrationsStatus]] {
	api := o.integrations
	return memoOf(func() store.Result[services.IntegrationsStatus] {
		return store.Use(o.env.Queries, keyIntegrations, func(context.Context) (services.IntegrationsStatus, error) {
			return api.Status(), nil
		})
	})
}

// languageOptions are the languages the Language setting offers for the
// chosen one, once Go has answered; ok is false until then (language-queries.ts
// useLanguageOptions). Go lists Apple's locales only when they could be
// complete enough (i18n.SelectableShare), so most of the time the answer is
// English alone and the setting stays hidden. Followed.
func (o *onboarding) languageOptions(current string) (options []i18n.LanguageOption, ok bool) {
	api := o.translations
	r := store.Use(o.env.Queries, keyLanguages,
		func(context.Context) (services.AppleLanguages, error) {
			return api.Languages(i18n.SelectableShare), nil
		})
	if !r.HasData {
		return nil, false
	}
	return i18n.LanguageOptions(r.Data, nil, current, i18n.Locale()), true
}

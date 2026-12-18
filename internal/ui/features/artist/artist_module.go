// Package artist is the artist feature: an artist's page (library or
// catalogue) with its see-all lists, and "Go to artist" on song rows. It is
// v0.2.0's features/artist.
package artist

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

const (
	artistPattern = "/artist/{id}"
	viewPattern   = "/artist/{id}/view/{view}"
	// artistsPath is the library's artists page, the error pages' way back.
	artistsPath = "/library/artists"
	// viewPage is the page size of a see-all list.
	viewPage = 50
)

// libraryAPI is what the page asks of LibraryService.
type libraryAPI interface {
	Artist(ctx context.Context, id string) (services.ArtistDetail, error)
}

// catalogAPI is what the page asks of CatalogService.
type catalogAPI interface {
	Artist(ctx context.Context, id string) (services.CatalogArtist, error)
	ArtistView(ctx context.Context, id, view string, offset, limit int) (services.ArtistViewPage, error)
}

// artist is the feature's state.
type artist struct {
	env *module.Env
	lib libraryAPI
	cat catalogAPI
	// now is the clock an upcoming release is compared with.
	now func() time.Time

	// page and view are the state of the artist page and the see-all page
	// last made (the shell makes them again when the look changes; they are
	// kept while it is the same artist).
	page *pageState
	view *viewState
	// rm is the account's restriction as the page showing now follows it: a
	// memo, so a page is made again when the restriction changes and not as
	// its query fetches.
	rm *ui.Memo[bool]
}

// New is the artist module.
func New(env *module.Env) module.Module {
	a := newArtist(env,
		services.Service[services.LibraryService](env.Core),
		services.Service[services.CatalogService](env.Core))
	return module.Module{
		ID: "artist",
		Routes: []module.Route{
			{Pattern: artistPattern, Title: func(*ui.Route) string { return i18n.T("Artist") }, Build: a.artistPage},
			{Pattern: viewPattern, Title: a.viewRouteTitle, Build: a.viewPage},
		},
		Actions: []kit.ActionDef{goToArtist(env)},
	}
}

func newArtist(env *module.Env, lib libraryAPI, cat catalogAPI) *artist {
	return &artist{env: env, lib: lib, cat: cat, now: time.Now}
}

// goToArtist is the song row's "Go to artist" (id artist.go-to, group item,
// order 20), listed only for a song that names its artist. A song with several
// artists makes it a submenu with one entry per artist (never the first
// silently): a library song's are the catalogue copy's, looked up as the menu
// opens (kit.SongArtists), so the row is the plain one until they arrive.
func goToArtist(env *module.Env) kit.ActionDef {
	return kit.ActionDef{
		ID:           "artist.go-to",
		Target:       kit.KindSong,
		NeedsRelease: true,
		Label:        func(*kit.ActionContext) string { return i18n.T("Go to artist") },
		Icon:         "mic-vocal",
		Group:        kit.GroupItem,
		Order:        20,
		Available: func(a *kit.ActionContext) bool {
			return a.Item().Song().ArtistID != ""
		},
		Choices: func(a *kit.ActionContext) []kit.ActionChoice {
			artists := env.SongArtists.OfSong(a.Item().Song())
			choices := make([]kit.ActionChoice, len(artists))
			for i, ar := range artists {
				choices[i] = kit.ActionChoice{
					Key: strconv.Itoa(i) + ":" + ar.ID, Label: ar.Name,
					Run: func(a *kit.ActionContext) { a.Navigate(artistPath(ar.ID)) },
				}
			}
			return choices
		},
		Run: func(a *kit.ActionContext) {
			a.Navigate(artistPath(a.Item().Song().ArtistID))
		},
	}
}

// artistPath is an artist's page.
func artistPath(id string) string { return "/artist/" + url.PathEscape(id) }

// viewPath is an artist view's see-all page.
func viewPath(id, view string) string { return artistPath(id) + "/view/" + url.PathEscape(view) }

// keyArtistView is an artist view's query, under the artist's own key (the
// page appends its offset).
func keyArtistView(id, view string) store.Key {
	return append(store.CatalogArtist(id), "view", view)
}

// isLibraryID: library artist IDs start "r."; anything else is catalogue.
func isLibraryID(id string) bool { return strings.HasPrefix(id, "r.") }

// restricted reports whether the account may not play explicit items. Read it
// in a binding, a memo or a Dynamic: it follows the account's status.
func (a *artist) restricted() bool {
	if a.rm != nil {
		return a.rm.Get()
	}
	return a.restrictedNow()
}

func (a *artist) restrictedNow() bool {
	r := store.UseAuth(a.env.Queries, a.env.Core)
	return r.HasData && r.Data.Restricted
}

// useRestricted makes the page being made follow the account's restriction
// through a memo, for as long as the page lives.
func (a *artist) useRestricted() {
	m := ui.NewMemo(a.restrictedNow)
	a.rm = m
	ui.OnCleanup(func() {
		if a.rm == m {
			a.rm = nil
		}
	})
}

// open opens a page of the app, when it exists.
func (a *artist) open(path string) {
	if a.env.Routed(path) {
		a.env.Nav.Push(path)
	}
}

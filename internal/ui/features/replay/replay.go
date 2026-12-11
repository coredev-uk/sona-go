// Package replay is the Replay page (/replay): what the account played most
// in a year, a month or all time, as Apple's Replay keeps it (ReplayService,
// the web player's "music-summaries"), set as Sona's own page and not as
// Apple's: a numbered chart for each of artists, songs, albums, playlists,
// stations and genres with where each place stood against the period before
// (▲3, ▼2, a dash, NEW), the Replay playlist to play, the month by month
// ledger, last year's top picks beside this year's, and the milestones
// reached. docs/design.md, "Replay", is its look.
//
// The period is in the route (/replay?period=year-2025, or "all-time", or
// "month-2025-11"), so Back returns to the last one; ItemReplay links
// (Home's Replay card, any replay.music.apple.com link shown in the app;
// not one Sona is launched with, which app.ParseURL does not know) open the
// page at theirs. Without a period the page opens the newest year. With reel=1 on a
// year (/replay?period=year-2025&reel=1) the year's highlight reel, a timed
// story of slides, covers the window as the module's Layer (reel.go;
// docs/design.md, "Highlight Reel").
//
// Data is five queries over the service behind api: the index of periods,
// a year's months, one period's summary, for a chart with more than the
// summary carried its further pages (chartState.more), and a year's reel.
package replay

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// path is the page's route; periodQuery its query.
const (
	path        = "/replay"
	periodQuery = "period"
)

// api is what the page asks of ReplayService; tests replace it.
type api interface {
	Index(ctx context.Context) (services.ReplayIndex, error)
	Months(ctx context.Context, year int) ([]services.ReplayPeriod, error)
	Summary(ctx context.Context, id string) (services.ReplaySummary, error)
	More(ctx context.Context, id, view string, offset int) (services.ReplayChartPage, error)
	Reel(ctx context.Context, year int) (services.ReplayReel, error)
}

// sound is what the highlight reel asks of ReelSoundService; tests replace
// it. Every call but State may block: none is made on the main thread.
type sound interface {
	State() services.ReelSoundState
	Start(ctx context.Context, prefetch ...string) error
	Play(ctx context.Context, songID string, next []string) error
	Stop(ctx context.Context) error
	SetMuted(ctx context.Context, muted bool) error
}

// stale is how long a read is fresh: Apple keeps Replay to a weekly rhythm
// (a year in progress is "updated weekly"), so five minutes of cache is
// plenty and a visit a day later reads it again.
const stale = 5 * time.Minute

// Query keys: all under "replay", so a change of account drops them all.
var keyReplay = store.Key{"replay"}

func keyIndex() store.Key            { return store.Key{"replay", "index"} }
func keyMonths(year int) store.Key   { return store.Key{"replay", "months", year} }
func keySummary(id string) store.Key { return store.Key{"replay", "summary", id} }

// replay is the feature's state.
type replay struct {
	env *module.Env
	api api
	now func() time.Time
	// tracks reads a playlist's songs, to shuffle them (kit.TracksOf).
	tracks func(ctx context.Context, it kit.Item) ([]services.Song, error)

	frame kit.PageFrame
	head  headState
	band  bandState
	// charts is the state of each chart of the period shown (its expansion,
	// the pages loaded past the summary, its list); shown is the period it
	// belongs to, and charts start afresh for another.
	charts map[string]*chartState
	shown  string
	month  listState
	pairs  listState
	// pageWidth is the page's content column, whose width (inner, followed)
	// the compositions follow; milestoneWidth is the milestones' grid, for
	// its columns.
	pageWidth      kit.WidthTracker
	inner          func() float32
	milestoneWidth kit.WidthTracker
	// sectionsWidth is the sections' column, for Top Playlists and Top
	// Stations side by side.
	sectionsWidth kit.WidthTracker
	// reel is the highlight reel's state (reel.go).
	reel reelState
	// reelOwner is the reel view that holds the deck now.
	reelOwner *int
	// snd is the reel's sound (nil without a core); heard its state as Go
	// last told it (EventReelSound, or the first State), once told (main
	// thread only; soundVer is what follows them).
	snd      sound
	heard    services.ReelSoundState
	told     bool
	soundVer store.Version
}

// New is the Replay module.
func New(env *module.Env) module.Module {
	var a api
	var s sound
	if env.Core != nil {
		a = services.Service[services.ReplayService](env.Core)
		s = services.Service[services.ReelSoundService](env.Core)
	}
	r := newReplay(env, a)
	r.snd = s
	return r.module()
}

func newReplay(env *module.Env, a api) *replay {
	r := &replay{env: env, api: a, now: time.Now}
	r.reel.init()
	r.tracks = func(ctx context.Context, it kit.Item) ([]services.Song, error) {
		return kit.TracksOf(ctx, env.Core, it)
	}
	return r
}

func (r *replay) module() module.Module {
	return module.Module{
		ID: "replay",
		Routes: []module.Route{{
			Pattern: path,
			Title:   func(*ui.Route) string { return i18n.T("Replay") },
			Build:   r.page,
		}},
		Shortcuts: append([]module.Shortcut{{
			ID: "replay.open", Group: "pages", Icon: "chart-no-axes-column",
			Label:    func() string { return i18n.T("Open Replay") },
			Keywords: func() string { return i18n.T("replay year most played top artists songs albums listening") },
			Run:      func() { r.env.Nav.Push(path) },
		}}, r.reelShortcuts()...),
		Slots: module.Slots{Layer: r.reelLayer, LayerOpen: r.reelOpen},
		Init:  r.init,
	}
}

// init drops what was read for another account, and follows the reel's
// sound for its mute control: every EventReelSound, and State once (off the
// main thread) unless an event came first.
func (r *replay) init() {
	store.On(r.env.Bus, services.EventAuthChanged, func(services.AuthStatus) {
		r.env.Queries.Invalidate(keyReplay)
	})
	if r.snd == nil {
		return
	}
	store.On(r.env.Bus, services.EventReelSound, func(st services.ReelSoundState) {
		r.heard, r.told = st, true
		r.soundVer.Bump()
	})
	snd := r.snd
	go func() {
		st := snd.State()
		r.env.Post(func() {
			if !r.told {
				r.heard, r.told = st, true
				r.soundVer.Bump()
			}
		})
	}()
}

// gutter is the page's side padding at the width the page's content column
// laid out in (kit.PageFrame's own is read from the scroll container, which
// is not there yet as the page is made): the column is the container less
// both gutters and the scroll bar.
func (r *replay) gutter() float32 {
	inner := r.inner()
	if inner <= 0 {
		return kit.PageGutter(0)
	}
	return kit.PageGutter(inner + 2*theme.Current().Metric["gutter"] + theme.Current().Metric["scrollbar"])
}

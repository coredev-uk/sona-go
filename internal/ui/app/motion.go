package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// reportSettle is how long after the first frame the shell waits before it
// starts keeping MotionService's report current: building the report asks the
// policy whether motion is allowed, which starts the decoder probe
// (GStreamer's start-up), and that must not compete with the first paint.
const reportSettle = 3 * time.Second

// newMotion builds the motion policy over what the app has: the motion
// cache's files, the Motion artwork and Keep motion on battery settings (kept
// current by followSettings), the power source, and the art loader's scale.
func (a *App) newMotion(post func(func())) *kit.MotionPolicy {
	o := kit.MotionOptions{
		Files: a.opts.Motion,
		Art:   a.env.Art,
		Log:   func(msg string, args ...any) { a.log.Debug(msg, args...) },
	}
	if a.opts.Settings != nil {
		m := a.opts.Settings.Get().MotionArtwork
		a.motionOn, a.keepOnBattery = m.Enabled, m.KeepOnBattery
		o.Setting = func() bool { return a.motionOn }
		o.KeepOnBattery = func() bool { return a.keepOnBattery }
	}
	if a.opts.Core != nil {
		svc := services.Service[services.MotionService](a.opts.Core)
		o.Power = svc.Power
		a.sendReport = svc.Report
	}
	o.Levels = a.levelsAt
	return kit.NewMotionPolicy(a.opts.Bus, post, o)
}

// levelsGrace is how long a track that has started playing may go without
// levels before the bars stop waiting for them and move on their own: long
// enough for the first windows to cross the pipe, short enough that a lane
// the meter cannot follow (a station whose timeline drifts) does not leave
// the bars standing.
const levelsGrace = 1500 * time.Millisecond

// levelsAt is MotionOptions.Levels: the band loudness of the item playing, at
// the position the playback mirror extrapolates to at now (the one it shows),
// keyed by the ID the engine knows the item by. It reads the mirror's
// snapshot and the engine's holder and nothing else: it runs inside the
// bars' Draw, up to 60 times a second.
//
// Nothing is heard while the track loads (the first play, a seek, a stall),
// nor in its first levelsGrace of playing while its levels are on their way:
// the bars wait instead of moving on their own before there is sound. After
// that, a playing track with no levels (no engine measures, or it cannot
// follow this lane) is unknown and the bars move on their own.
func (a *App) levelsAt(now time.Time) (levels.Levels, kit.Heard) {
	st := a.env.Play.State()
	if st.Current == nil || (st.State != store.StatePlaying && st.State != store.StateLoading) {
		return levels.Levels{}, kit.HeardUnknown
	}
	if st.State != a.heardState || st.Current.ID != a.heardID {
		a.heardState, a.heardID, a.heardSince = st.State, st.Current.ID, now
	}
	if st.State == store.StateLoading {
		return levels.Levels{}, kit.HeardNothing
	}
	if a.opts.Levels == nil || st.Current.PlaybackID == "" {
		return levels.Levels{}, kit.HeardUnknown
	}
	if l, ok := a.opts.Levels.At(st.Current.PlaybackID, store.LivePosition(st, now)); ok {
		return l, kit.HeardLevels
	}
	if now.Sub(a.heardSince) < levelsGrace {
		return levels.Levels{}, kit.HeardNothing
	}
	return levels.Levels{}, kit.HeardUnknown
}

// hasRoute is Env.HasRoute: some module's route pattern matches path.
func (a *App) hasRoute(path string) bool {
	for _, r := range a.routes {
		if routeMatches(r.Pattern, path) {
			return true
		}
	}
	return false
}

// routeMatches is MyGo's Route.Match for a path that is not the router's:
// the parts between slashes are the same, {name} takes any one part and
// {name...}, at the end, the rest of the path, which may be empty. A query
// or fragment and a slash at the end make no difference.
func routeMatches(pattern, path string) bool {
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	parts, segs := splitPath(pattern), splitPath(path)
	for i, p := range parts {
		if len(p) < 2 || p[0] != '{' || p[len(p)-1] != '}' {
			if i >= len(segs) || segs[i] != p {
				return false
			}
			continue
		}
		if strings.HasSuffix(p, "...}") {
			return i == len(parts)-1
		}
		if i >= len(segs) || segs[i] == "" {
			return false
		}
	}
	return len(parts) == len(segs)
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// overlayOpen reports whether a module's overlay covers the page column.
func (a *App) overlayOpen() bool {
	for _, m := range a.mods {
		if o := m.Slots.Overlay; o != nil && o.Open != nil && o.Open() {
			return true
		}
	}
	return false
}

// layerOpen reports whether a module's layer is over the window.
func (a *App) layerOpen() bool {
	for _, m := range a.mods {
		if m.Slots.Layer != nil && m.Slots.LayerOpen != nil && m.Slots.LayerOpen() {
			return true
		}
	}
	return false
}

// reportMotion keeps MotionService's report of the native side of motion
// artwork current for the bug-report bundle (v0.2.0's Diagnostics sent it
// before it built a bundle; there is no such moment here yet, so the shell
// keeps the service's copy current: it sends when the report changed). It
// starts reportSettle after the window opens, and follows what the policy
// follows.
func (a *App) reportMotion(c *ui.Context) {
	if a.sendReport == nil {
		return
	}
	settled := ui.NewSignal(false)
	ui.OnCleanup(c.After(reportSettle, func() { settled.Set(true) }))
	ui.Watch(func() services.MotionReport {
		if !settled.Get() {
			return services.MotionReport{}
		}
		a.env.Motion.Allowed() // the report is made again as the policy changes
		return a.env.Motion.Report()
	}, func(r, _ services.MotionReport) {
		if !settled.Peek() || a.reported && r == a.lastReport {
			return
		}
		a.reported, a.lastReport = true, r
		a.sendReport(r)
	})
}

// coverMotion tells the motion policy whether a layer, an overlay or a
// modal dialog covers the page (the playing videos pause under them, as
// React paused when the page went inert).
func (a *App) coverMotion(st *shellState) {
	ui.Watch(func() bool {
		return st.layerOpen.Get() || st.overlayOpen.Get() || kit.DialogShown()
	}, func(covered, _ bool) {
		if covered == (a.uncover != nil) {
			return
		}
		if covered {
			a.uncover = a.env.Motion.Cover()
		} else {
			a.uncover()
			a.uncover = nil
		}
	})
}

// heardChanged tells the policy's drawings that follow the music when what is
// heard changes: a track begins or ends, a pause, a load.
func (a *App) heardChanged() {
	type heard struct{ state, id string }
	ui.Watch(func() heard {
		st := a.env.Play.State()
		h := heard{state: st.State}
		if st.Current != nil {
			h.id = st.Current.ID
		}
		return h
	}, func(heard, heard) { a.env.Motion.HeardChanged() })
}

// closeOverlayWithPage closes a module's overlay when the page changes while
// it is open: the page that came (back, forward, a swipe, a link) is behind
// it, where nothing shows it. overlayAt is the location the overlay opened
// over ("" while none is open).
func (a *App) closeOverlayWithPage(st *shellState) {
	type at struct {
		open bool
		loc  string
	}
	ui.Watch(func() at {
		// The location, query included: the same path with another query is
		// another entry of the history (a second search, another artist).
		return at{st.overlayOpen.Get(), a.router.Location()}
	}, func(v, _ at) {
		if !v.open {
			a.overlayAt = ""
			return
		}
		if a.overlayAt == "" || a.overlayAt == v.loc {
			a.overlayAt = v.loc
			return
		}
		a.overlayAt = ""
		for _, m := range a.mods {
			if o := m.Slots.Overlay; o != nil && o.Open != nil && o.Open() && o.Close != nil {
				o.Close()
			}
		}
	})
}

// followVisibility tells the motion policy when the window hides or shows
// (minimised, hidden to the tray): playing videos pause meanwhile.
func (a *App) followVisibility(win *mygo.Window) {
	set := func(v bool) func() { return func() { a.env.Motion.SetVisible(v) } }
	win.OnShow(set(true))
	win.OnRestore(set(true))
	win.OnHide(set(false))
	win.OnMinimize(set(false))
}

package replay

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The highlight reel is a year told as a deck of pages over the whole window
// (docs/design.md, "Highlight Reel"): the Replay page's route with reel=1
// (/replay?period=year-2025&reel=1) opens it over the page, as the module's
// Layer. It opens on a welcome and runs once the visitor starts it. Each page
// sounds its song (reelPage.Song) from its chorus through ReelSoundService,
// never the user's player: pageShown asks for it, reelVoice makes the calls
// off the main thread, and the strip's mute (M) silences it.

const (
	// reelQuery is the route's query that asks for the reel.
	reelQuery = "reel"
	// pageFor is how long a page stands before the deck moves on, its
	// transition included; guessFor how long the guess waits while the
	// visitor is idle before it moves on unanswered.
	pageFor  = 9 * time.Second
	guessFor = 10 * time.Second
	// reelIdle is how long the pointer and the keys stay still before the
	// strip goes, while the deck runs.
	reelIdle = 3 * time.Second
	// reelScope is the context of the reel's own keys (reelShortcuts).
	reelScope = "replay-reel"
	// reelHold names the reel's hold on the screen (store.Window).
	reelHold = "replay-reel"
)

// The reel's shortcuts. They go to the view while its focus is in it (the
// view asks for them as an element, before the window's own keys, so Space
// pauses the deck and not the music); the module lists them in their own
// context, so the shortcut list shows them and a binding moves them.
const (
	scReel        = "replay.reel"
	scReelPrev    = "replay.reel-previous"
	scReelNext    = "replay.reel-next"
	scReelPause   = "replay.reel-pause"
	scReelRestart = "replay.reel-restart"
	scReelClose   = "replay.reel-close"
	scReelMute    = "replay.reel-mute"
)

func keyReel(year int) store.Key { return store.Key{"replay", "reel", year} }

// reelState is the reel's: the year the page asked for, and the deck while it
// is open. Main thread only. The plain fields are followed through ver: a
// binding that reads them calls ver.Track, and whatever changes them
// (a handler, a watch, a timer) bumps it.
type reelState struct {
	// year is the year whose reel the route asks for (0: none or the reel
	// does not open), set by the page; followed. idle says the pointer and
	// the keys have been still for reelIdle; followed.
	year *ui.Signal[int]
	idle *ui.Signal[bool]
	ver  store.Version
	// open: the layer is made; deckYear the year the deck belongs to (a reel
	// of another year starts afresh).
	open     bool
	deckYear int
	// bare is the last answer to whether a year's reel has nothing to tell
	// (it is told again only when the reel or the copy changes).
	bare bareKey

	// in is what the pages are told from (nil while the reel loads or
	// failed); failed: the reel could not be read.
	in     *reelInput
	failed bool
	// The deck: its pages (told again when what they are told from
	// changes: told), the one shown and its generation (each arrival of a
	// page is a new one, so it enters afresh), and the page's clock: ran
	// before from, from when it last started (zero while stopped).
	pages   []reelPage
	told    pagesKey
	at      int
	gen     int
	ran     time.Duration
	from    time.Time
	arrived time.Time
	paused  bool
	// started: the visitor left the welcome (the deck waits there); shift:
	// the page shown arrived with a transition; reduced: reduced motion, as
	// the reel was made.
	started, shift, reduced bool
	// guess is the song picked on the guess page ("" for none); song the
	// song due on the page shown (pageShown).
	guess, song string
	// voice is this opening's sound (nil until a page asks for it, and once
	// the reel closed); hidden: the window was hidden, so the page is silent.
	voice  *reelVoice
	hidden bool
	// entered is the generation whose entrance has begun; released the one
	// whose words, held through its transition, have begun to enter; said
	// the one read out; counted says the minutes have counted up since the
	// reel opened.
	entered, released, said int
	counted                 bool
	countAt                 time.Time

	// The strip's idle clock: when the pointer or a key last moved, where
	// the pointer was, and the timers that end the page and the idle wait.
	wake        time.Time
	ptrX, ptrY  float32
	ptrSeen     bool
	idleStop    func()
	advanceStop func()
	// choices are the guess page's buttons as of the last make, for Up and
	// Down.
	choices [3]ui.Element

	menus   *kit.ActionMenus
	count   *countShape
	paras   map[paraKey]*paraShape
	accents map[string]style.Color
}

// init makes the signals the reel keeps for as long as the module lives.
func (d *reelState) init() {
	d.year = ui.NewSignal(0)
}

// bareKey is whether the reel read for a year has no page to tell, and what
// it was read from.
type bareKey struct {
	year int
	at   int64
	rev  uint64
	none bool
	set  bool
}

// pagesKey is what the pages are told from: when it changes they are told
// again.
type pagesKey struct {
	reel, summary int64
	hasSummary    bool
	guess         string
	rev           uint64
}

// kind is the page shown (-1 for none).
func (d *reelState) kind() pageKind {
	if len(d.pages) == 0 {
		return -1
	}
	return d.pages[d.at].Kind
}

// first is the first page of the story, after the welcome.
func (d *reelState) first() int {
	if len(d.pages) > 0 && d.pages[0].Kind == pageWelcome {
		return 1
	}
	return 0
}

// length is how long the page shown stands before the deck moves on: the
// guess waits longer (and only while the visitor is idle).
func (d *reelState) length() time.Duration {
	if d.kind() == pageGuess {
		return guessFor
	}
	return pageFor
}

// elapsed is how long the page has run, at most its length.
func (d *reelState) elapsed(now time.Time) time.Duration {
	e := d.ran
	if !d.from.IsZero() {
		e += now.Sub(d.from)
	}
	return min(max(e, 0), d.length())
}

// run starts or stops the page's clock.
func (d *reelState) run(now time.Time, on bool) {
	switch {
	case on && d.from.IsZero():
		d.from = now
		d.ver.Bump()
	case !on && !d.from.IsZero():
		d.ran += now.Sub(d.from)
		d.from = time.Time{}
		d.ver.Bump()
	}
}

// goTo shows page i from its start, after a transition when shift (and
// motion is allowed).
func (d *reelState) goTo(i int, now time.Time, shift bool) {
	running := !d.from.IsZero()
	d.at, d.gen, d.ran, d.from, d.arrived = min(max(i, 0), max(len(d.pages)-1, 0)), d.gen+1, 0, time.Time{}, now
	d.shift = shift && !d.reduced
	if running {
		d.from = now
	}
	d.ver.Bump()
}

// shifting reports the page's transition is running.
func (d *reelState) shifting(now time.Time) bool {
	return d.shift && now.Sub(d.arrived) < shiftFor
}

// done reports the last page has run out: the deck stands.
func (d *reelState) done(now time.Time) bool {
	return len(d.pages) > 0 && d.at == len(d.pages)-1 && d.elapsed(now) >= d.length()
}

// reset forgets the deck: the next opening starts at the welcome.
func (d *reelState) reset() {
	*d = reelState{year: d.year, idle: d.idle, ver: d.ver, menus: d.menus, bare: d.bare}
}

// start leaves the welcome for the story's first page.
func (d *reelState) start(now time.Time) {
	d.started, d.paused = true, false
	d.goTo(d.first(), now, true)
}

// next, prev, toggle and restart are what the keys, the strip and the stage
// do to the deck. Next on the welcome starts it; during a transition it
// jumps to the page the transition leads to.
func (d *reelState) next(now time.Time) {
	switch {
	case len(d.pages) == 0:
	case !d.started && d.kind() == pageWelcome:
		d.start(now)
	case d.shifting(now):
		d.goTo(d.at, now, false)
	case d.at < len(d.pages)-1:
		d.goTo(d.at+1, now, true)
	}
}

// prev goes back a page, without a transition, never back to the welcome
// once the story started; on the first page it does nothing.
func (d *reelState) prev(now time.Time) {
	lo := 0
	if d.started {
		lo = d.first()
	}
	if d.at > lo {
		d.goTo(d.at-1, now, false)
	}
}

// hold pauses or resumes the deck, the strip's button: unlike toggle it
// never moves on from the guess.
func (d *reelState) hold() {
	d.paused = !d.paused
	d.ver.Bump()
}

// toggle pauses or resumes the deck; on the welcome it starts it, and on the
// guess it moves on without an answer.
func (d *reelState) toggle(now time.Time) {
	switch d.kind() {
	case pageWelcome:
		if !d.started {
			d.start(now)
			return
		}
	case pageGuess:
		d.next(now)
		return
	}
	d.paused = !d.paused
	d.ver.Bump()
}

// restart tells the story again from its first page; the minutes count
// again and the guess is asked again.
func (d *reelState) restart(now time.Time) {
	d.paused, d.counted, d.guess = false, false, ""
	d.started = true
	d.goTo(d.first(), now, true)
}

// pick answers the guess with the song id, and the song page tells whether
// it was right.
func (d *reelState) pick(id string, now time.Time) {
	d.guess = id
	if d.at < len(d.pages)-1 {
		d.goTo(d.at+1, now, true)
	}
}

// reelRoute is loc with the reel asked for (on) or not.
func reelRoute(loc string, on bool) string {
	u, err := url.Parse(loc)
	if err != nil {
		return loc
	}
	q := u.Query()
	if on {
		q.Set(reelQuery, "1")
	} else {
		q.Del(reelQuery)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// asksPath reports whether the route is the Replay page.
func asksPath(loc string) bool {
	u, err := url.Parse(loc)
	return err == nil && u.Path == path
}

// asksReel reports whether the route is the Replay page with the reel.
func asksReel(loc string) bool {
	u, err := url.Parse(loc)
	return err == nil && u.Path == path && u.Query().Get(reelQuery) == "1"
}

func (r *replay) openReel(year int) {
	r.env.Nav.Replace(path + "?" + url.Values{periodQuery: {yearID(year)}, reelQuery: {"1"}}.Encode())
}

// closeReel leaves the reel for the page under it: the route loses reel in
// place, so Back does not open it again.
func (r *replay) closeReel() {
	r.env.Nav.Replace(reelRoute(r.env.Nav.Location(), false))
}

// leaveReelTo closes the reel and opens path (an item's page): Back from it
// returns to the page, not to the reel.
func (r *replay) leaveReelTo(path string) {
	r.closeReel()
	r.env.Nav.Push(path)
}

// asks on every build: it tells the pages again only when the reel changed.
func (r *replay) reelBare(year int, rl services.ReplayReel) bool {
	b := &r.reel.bare
	if rev := i18n.Revision(); !b.set || b.year != year || b.at != rl.FetchedAt || b.rev != rev {
		*b = bareKey{year: year, at: rl.FetchedAt, rev: rev, none: len(reelPages(reelInput{Reel: rl})) == 0, set: true}
	}
	return b.none
}

// reelOpen is the Layer's: the route asks for the reel and the page found one
// to show (or is reading it). Followed.
func (r *replay) reelOpen() bool {
	return r.reel.year.Get() > 0 && r.env.Nav != nil && asksReel(r.env.Nav.Location())
}

// reelWant is what the route and the reel read ask of the layer.
type reelWant struct {
	year  int
	state reelAskState
}

type reelAskState uint8

const (
	askNone    reelAskState = iota // the route does not ask
	askOpen                        // open the reel of year (while it loads too)
	askNoReel                      // Apple has no reel, or one with nothing to tell
	askSignOut                     // not signed in: the page says so
)

// reelWatch follows the page's route for the reel it asks for (the route has
// reel=1 on a year): it reads the reel, and lets the layer open unless there
// is none. A year Apple has no reel for, or one with nothing to tell, leaves
// the page as it is, with a word that there is none.
func (r *replay) reelWatch(d *pageData) {
	ui.Watch(func() reelWant {
		if d.rt.Query(reelQuery) != "1" || d.state.Get() != stPeriod {
			return reelWant{}
		}
		cur := d.cur.Get()
		if cur.kind != services.ReplayYear {
			return reelWant{}
		}
		year := cur.year
		res := store.Use(r.env.Queries, keyReel(year),
			func(ctx context.Context) (services.ReplayReel, error) { return r.api.Reel(ctx, year) },
			store.Options{Stale: stale})
		none := res.HasData && r.reelBare(year, res.Data)
		if res.Err != nil && !res.HasData {
			switch services.CodeOf(res.Err) {
			case services.CodeNotFound:
				none = true
			case services.CodeNotSignedIn:
				return reelWant{year, askSignOut}
			}
		}
		if none {
			return reelWant{year, askNoReel}
		}
		return reelWant{year, askOpen}
	}, func(a, _ reelWant) {
		switch a.state {
		case askOpen:
			r.reel.year.Set(a.year)
		case askNoReel:
			r.reel.year.Set(0)
			r.closeReel()
			kit.ShowToast(kit.ToastSpec{
				ID:    "replay.reel.none",
				Title: i18n.T("No highlight reel for {year}", "year", strconv.Itoa(a.year)),
			})
		case askSignOut:
			// The page says so; there is nothing to open.
			r.reel.year.Set(0)
			r.closeReel()
		default:
			r.reel.year.Set(0)
		}
	})
}

// reelRuns reports whether the deck moves on by itself: started, not
// paused, motion allowed and nothing holding it.
func (r *replay) reelRuns() bool {
	d := &r.reel
	d.ver.Track()
	return d.started && !d.paused && !d.reduced && !r.reelHeld()
}

// reelHeld reports what pauses the deck besides the visitor: the window
// without the focus or not shown, or the item menu open over the reel.
// Followed.
func (r *replay) reelHeld() bool {
	if w := r.env.Window; w != nil && !w.Focused() {
		return true
	}
	if m := r.env.Motion; m != nil && !m.Visible() {
		return true
	}
	return r.reel.menus != nil && r.reel.menus.IsOpen()
}

// keepOn is ui.DynamicOn for a part made inside the reel's colour scope: what
// it makes later is made in the scope too.
func keepOn[K comparable](key func() K, fn func(K)) {
	var cur K
	kept := theme.Keep(func() { fn(cur) })
	ui.DynamicOn(key, func(k K) {
		cur = k
		kept()
	})
}

// reelLayer is the module's Layer: the reel over the whole window while the
// route asks for it, dark in both themes (it is watched across a room and
// left on a TV, as Full-Screen Lyrics is). A reel of another year is made
// anew.
func (r *replay) reelLayer() {
	ui.Show(r.reelOpen, func() {
		ui.DynamicOn(r.reel.year.Get, func(year int) {
			if year > 0 {
				theme.Scope(theme.TokensFor(true).Color, func() { r.reelView(year) })
			}
		})
	})
}

// reelData reads the year's reel and its page summary (the charts and the
// milestones the pages draw on; the reel waits for it, and goes on without it
// when it fails) as memos, and keeps the deck told from them: the pages are
// told again when what they are told from changes.
func (r *replay) reelData(year int, own *int) (res *ui.Memo[store.Result[services.ReplayReel]]) {
	c := ui.Current()
	d := &r.reel
	res = store.Query(r.env.Queries, keyReel(year),
		func(ctx context.Context) (services.ReplayReel, error) { return r.api.Reel(ctx, year) },
		store.Options{Stale: stale})
	id := yearID(year)
	sum := store.Query(r.env.Queries, keySummary(id),
		func(ctx context.Context) (services.ReplaySummary, error) { return r.api.Summary(ctx, id) },
		store.Options{Stale: stale})
	type feed struct {
		ready, failed bool
		reel, summary int64
		hasSummary    bool
	}
	ui.Watch(func() feed {
		rr, ss := res.Get(), sum.Get()
		f := feed{ready: rr.HasData && (ss.HasData || ss.Err != nil), failed: rr.Err != nil && !rr.HasData}
		if f.ready {
			f.reel, f.summary, f.hasSummary = rr.Data.FetchedAt, ss.Data.FetchedAt, ss.HasData
		}
		return f
	}, func(f, _ feed) {
		if r.reelOwner != own {
			return
		}
		d.failed = f.failed
		if !f.ready {
			d.in = nil
			d.ver.Bump()
			return
		}
		in := &reelInput{Reel: res.Peek().Data}
		if ss := sum.Peek(); ss.HasData {
			s := ss.Data
			in.Summary = &s
		}
		d.in = in
		r.reelTell(c.Now())
	})
	return res
}

// reelTell tells the pages from what the deck holds (d.in and the guess) when
// that is not what they were told from. The first time the deck starts at the
// welcome; told again, the visitor stays on the kind of page they were on if
// there is one, else on the nearest index; either way it arrives afresh.
func (r *replay) reelTell(now time.Time) {
	d := &r.reel
	in := d.in
	if in == nil {
		return
	}
	in.Guess = d.guess
	k := pagesKey{reel: in.Reel.FetchedAt, guess: d.guess, rev: i18n.Revision()}
	if in.Summary != nil {
		k.summary, k.hasSummary = in.Summary.FetchedAt, true
	}
	if d.pages != nil && k == d.told {
		d.ver.Bump()
		return
	}
	fresh, was := d.pages == nil, d.kind()
	d.pages, d.told = reelPages(*in), k
	d.at = min(d.at, max(len(d.pages)-1, 0))
	if fresh {
		d.goTo(0, now, false)
		d.started = d.kind() != pageWelcome
	} else if d.kind() != was {
		at := slices.IndexFunc(d.pages, func(p reelPage) bool { return p.Kind == was })
		if at < 0 {
			at = d.at
		}
		d.goTo(at, now, false)
	}
	d.ver.Bump()
}

// reelPick answers the guess with the song id: the pages are told again with
// the answer before the song page arrives.
func (r *replay) reelPick(id string, now time.Time) {
	d := &r.reel
	d.guess = id
	r.reelTell(now)
	d.pick(id, now)
}

// reelRestart tells the story again from its first page, and asks the guess
// again.
func (r *replay) reelRestart(now time.Time) {
	d := &r.reel
	d.guess = ""
	r.reelTell(now)
	d.restart(now)
}

// reelWake is a key or the pointer moving: the strip shows for reelIdle more.
func (r *replay) reelWake(c *ui.Context, now time.Time) {
	d := &r.reel
	d.wake = now
	if d.idle.Peek() {
		d.idle.Set(false)
	}
	if d.idleStop == nil {
		r.reelWaitIdle(c, reelIdle)
	}
}

// reelWaitIdle sets the timer that says the visitor is idle, if nothing has
// moved since.
func (r *replay) reelWaitIdle(c *ui.Context, after time.Duration) {
	d := &r.reel
	d.idleStop = c.After(after, func() {
		d.idleStop = nil
		if since := c.Now().Sub(d.wake); since < reelIdle {
			r.reelWaitIdle(c, reelIdle-since)
			return
		}
		d.idle.Set(true)
	})
}

// reelClock runs the deck's clock: it runs once the visitor started the deck,
// while they have not paused, nothing holds it and motion is allowed; with
// reduced motion a page waits for the visitor. On the guess it runs only while
// the visitor is idle (they are choosing). At its end the deck moves on, and
// stands on the last page; the screen stays on while it runs.
func (r *replay) reelClock(c *ui.Context, own *int) {
	d := &r.reel
	type clock struct {
		running, done bool
		gen           int
	}
	ui.Watch(func() clock {
		d.ver.Track()
		idle := d.idle.Get()
		held := r.reelHeld()
		running := d.in != nil && d.started && !d.paused && !d.reduced && !held && (d.kind() != pageGuess || idle)
		return clock{running: running, done: running && d.done(c.Now()), gen: d.gen}
	}, func(k, _ clock) {
		if r.reelOwner != own {
			return
		}
		now := c.Now()
		d.run(now, k.running)
		if d.advanceStop != nil {
			d.advanceStop()
			d.advanceStop = nil
		}
		if k.running {
			if e := d.elapsed(now); e < d.length() {
				d.advanceStop = c.After(d.length()-e, func() {
					d.advanceStop = nil
					if d.at < len(d.pages)-1 {
						d.goTo(d.at+1, c.Now(), true)
					}
					d.ver.Bump() // the last page has run out: the clock is done
				})
			} else if d.at < len(d.pages)-1 {
				d.goTo(d.at+1, now, true)
			}
		}
		if w := r.env.Window; w != nil {
			w.KeepScreenOn(reelHold, i18n.T("Showing the highlight reel"), k.running && !k.done)
		}
	})
}

// stageKey is what the page's part of the stage is made for: the deck's page
// (anew for each generation and for each telling of the pages), the error, or
// the loading bars.
type stageKey struct {
	mode uint8
	gen  int
	told pagesKey
	g    reelGeom
}

const (
	stageLoading uint8 = iota
	stageFailed
	stageDeck
)

// reelView is the view: the wash, the page (or what stands for it while it
// loads or failed), the progress bars, the strip, and the deck's clock.
func (r *replay) reelView(year int) {
	c := ui.Current()
	d := &r.reel
	now := c.Now()
	// A reel of another year is made before the last one is let go of: it
	// closes it, and what the last one still runs is not the deck's.
	r.reelClose()
	own := new(int)
	r.reelOwner = own
	d.reset()
	d.idle = ui.NewSignal(false)
	d.open, d.deckYear, d.wake = true, year, now
	d.reduced = ui.Untrack(theme.ReducedMotion)
	reduced := d.reduced
	if d.menus == nil {
		d.menus = kit.NewActionMenus(r.env.Actions, nil)
		d.menus.Navigate = r.leaveReelTo
	}
	ui.OnCleanup(func() {
		if r.reelOwner == own {
			r.reelClose()
		}
	})
	size, bar := c.Size(), c.TitleBar()
	rtl := c.Direction() == ui.RightToLeft
	g := ui.NewMemo(func() reelGeom {
		sz := size.Get()
		return newReelGeom(sz.Width, sz.Height, bar.Get(), rtl)
	})
	res := r.reelData(year, own)
	r.reelClock(c, own)
	r.reelWaitIdle(c, reelIdle)
	ctx := ui.Untrack(func() kit.ItemsCtx { return r.env.ItemsCtx(d.menus) })

	// The strip shows for reelIdle after the pointer moved or a key was
	// pressed, and stays while paused, while it holds the keyboard focus,
	// and while there is no deck (loading, failed) or it has not started.
	stripFocus := ui.NewSignal(false)
	shown := func() bool {
		d.ver.Track()
		return d.in == nil || d.paused || !d.idle.Get() || stripFocus.Get() || !d.started
	}

	// The window hidden (closed to the tray, minimised) silences the page;
	// shown again, the page asks for its song again.
	ui.Watch(func() bool { m := r.env.Motion; return m != nil && !m.Visible() }, func(hidden, _ bool) {
		if r.reelOwner != own {
			return
		}
		d.hidden = hidden
		if d.voice != nil {
			r.sound()
		}
	})
	// Each page is read out as it arrives, and asks for its song.
	ui.Watch(func() int {
		d.ver.Track()
		if d.in == nil || len(d.pages) == 0 || d.told.guess != d.guess {
			return -1
		}
		return d.gen
	}, func(gen, _ int) {
		if r.reelOwner != own || gen < 0 || d.said == gen || len(d.pages) == 0 {
			return
		}
		d.said = gen
		r.pageShown(&d.pages[d.at])
		c.Announce(strings.Join(d.pages[d.at].Say(), " "))
	})

	ground := theme.C("ground")
	root := ui.Box().Key("replay-reel").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(ground),
		style.Cursor(func() style.CursorShape {
			if shown() {
				return style.CursorDefault
			}
			return style.CursorNone
		})).Role(ui.RoleRegion).Label(i18n.T("Highlight Reel")).
		Description(func() string {
			if r.muteShown() {
				return i18n.T("Enter starts it, Left and Right go to the previous or next page, Space pauses and resumes, M mutes and unmutes, Home starts again, Escape leaves.")
			}
			return i18n.T("Enter starts it, Left and Right go to the previous or next page, Space pauses and resumes, Home starts again, Escape leaves.")
		}).TabStop(false).FocusRing(false).AutoFocus()
	root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown, ui.InputPointerDown:
			r.reelWake(c, c.Now())
		}
	})
	root.OnPointerMove(func(x, y float32) {
		if d.ptrSeen && (x != d.ptrX || y != d.ptrY) {
			r.reelWake(c, c.Now())
		}
		d.ptrX, d.ptrY, d.ptrSeen = x, y, true
	})
	root.OnKey(func(ev ui.KeyEvent) bool { return r.reelKey(c, ev) })
	root.Children(func() {
		r.reelWash(g)
		// The stage under everything else takes the clicks that reach it: the
		// left third goes back a page, the right third on.
		ui.Box().Key("pad").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).
			OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 || d.in == nil || ev.Kind != ui.PointerRelease {
					return
				}
				x := ev.X / g.Peek().w
				if g.Peek().rtl {
					x = 1 - x
				}
				switch {
				case x < 1.0/3:
					d.prev(c.Now())
				case x > 2.0/3:
					d.next(c.Now())
				}
			})
		keepOn(func() stageKey {
			d.ver.Track()
			k := stageKey{g: g.Get()}
			switch {
			case d.in != nil && len(d.pages) > 0:
				k.mode, k.gen, k.told = stageDeck, d.gen, d.told
			case d.failed:
				k.mode = stageFailed
			}
			return k
		}, func(k stageKey) {
			switch k.mode {
			case stageDeck:
				r.deckPage(*d.in, k.g, ctx, reduced)
			case stageFailed:
				ui.Column().Key("failed").Style(style.Position(style.Absolute), style.Top(k.g.top), style.Bottom(k.g.foot), style.Left(k.g.left),
					style.Width(min(576, k.g.colW)), style.Justify(style.Center)).Children(func() {
					kit.QueryError(r.env.Queries, i18n.T("Couldn't load the highlight reel"), res.Get, keyReel(year))
				})
			default:
				reelLoading(k.g)
			}
			// What had the focus went with the page: the view takes it back,
			// for its keys.
			c.Post(func() {
				if root.Valid() && !root.FocusWithin() {
					root.Focus()
				}
			})
		})
		r.reelTop(g)
		ui.Show(shown, theme.Keep(func() { r.reelStrip(g, ctx, stripFocus, reduced) }))
	})
	r.reelMenus()
}

// reelClose stops what the open reel started: its timers, the screen it kept
// on, its menu and its sound (once, however it closed), and forgets the deck.
func (r *replay) reelClose() {
	d := &r.reel
	if !d.open {
		return
	}
	for _, stop := range []*func(){&d.advanceStop, &d.idleStop} {
		if *stop != nil {
			(*stop)()
			*stop = nil
		}
	}
	if w := r.env.Window; w != nil {
		w.KeepScreenOn(reelHold, "", false)
	}
	if d.menus != nil {
		d.menus.Close()
	}
	r.pageShown(nil)
	d.reset()
}

// reelMenus is the item menu of the strip's item, once.
func (r *replay) reelMenus() {
	if r.reel.menus != nil {
		r.reel.menus.Popup()
	}
}

// pageShown is where the deck notes the page it shows changing: page p
// arrived (and the one before it left), or, with nil, the reel closed. It is
// the one seam the page's song (reelPage.Song) is asked from: the first
// page starts the reel's sound, each one asks for its song, and the reel
// closing stops it (once, however it closed). Pausing the deck asks
// nothing: the song plays on to its end.
func (r *replay) pageShown(p *reelPage) {
	d := &r.reel
	if p == nil {
		d.song = ""
		if d.voice != nil {
			d.voice.close()
			d.voice = nil
		}
		return
	}
	d.song = p.Song
	r.sound()
}

// sound asks the reel's sound for the page shown: its song ("" for a silent
// page, which fades the last one out; nothing while the window is hidden)
// and the songs of the pages after it, in order, to prepare. The first ask
// of an opening starts the sound, with the first song of the deck to
// prepare. Nothing is asked where the reel can't sound.
func (r *replay) sound() {
	d := &r.reel
	if r.snd == nil || len(d.pages) == 0 || r.told && !r.heard.Available {
		return
	}
	song := d.song
	if d.hidden {
		song = ""
	}
	var next []string
	for _, p := range d.pages[d.at+1:] {
		if p.Song != "" {
			next = append(next, p.Song)
		}
	}
	if d.voice == nil {
		first := ""
		for _, p := range d.pages {
			if p.Song != "" {
				first = p.Song
				break
			}
		}
		d.voice = startVoice(r.snd, first)
	}
	d.voice.play(song, next)
}

// muteShown reports whether the reel offers its mute: Go has said the reel
// can sound here (ReelSoundState.Available).

func (r *replay) muteShown() bool {
	r.soundVer.Track()
	return r.snd != nil && r.told && r.heard.Available
}

// toggleMute mutes or unmutes the reel (SetMuted, off the main thread). The
// control follows Go's state (EventReelSound); the change is read out once
// it is saved.
func (r *replay) toggleMute() {
	if !r.muteShown() {
		return
	}
	muted, snd := !r.heard.Muted, r.snd
	c := ui.Current()
	go func() {
		if err := snd.SetMuted(context.Background(), muted); err != nil {
			if l := r.env.Log; l != nil {
				l.Warn("replay: reel mute", "err", err)
			}
			return
		}
		r.env.Post(func() {
			if !r.reel.open {
				return
			}
			if muted {
				c.Announce(i18n.T("Muted"))
			} else {
				c.Announce(i18n.T("Unmuted"))
			}
		})
	}()
}

// reelVoice is one opening's sound: a worker that makes the reel's calls to
// ReelSoundService in order, off the main thread, so none blocks a frame.
// It starts the sound (Start), asks for the latest page's song (Play) and
// stops it (Stop) once, as the reel closes. A page asked for while an
// earlier page's Play waits cancels that wait, and only the latest page is
// asked next, so the pages a visitor skips are never asked for. Errors
// leave the page silent and say nothing: the service tells its state.
type reelVoice struct {
	snd  sound
	wake chan struct{}
	end  context.CancelFunc // ends the opening's calls

	mu     sync.Mutex
	ask    reelAsk
	asked  bool // ask waits for the worker
	closed bool
	cancel context.CancelFunc // ends the Play under way
}

// reelAsk is a page's ask: its song and the songs after it.
type reelAsk struct {
	song string
	next []string
}

// startVoice starts an opening's worker; prefetch ("" for none) is the song
// Start prepares.
func startVoice(snd sound, prefetch string) *reelVoice {
	ctx, end := context.WithCancel(context.Background())
	v := &reelVoice{snd: snd, wake: make(chan struct{}, 1), end: end}
	go v.run(ctx, prefetch)
	return v
}

// play asks for song, replacing any ask before it.
func (v *reelVoice) play(song string, next []string) {
	v.mu.Lock()
	v.ask, v.asked = reelAsk{song: song, next: next}, true
	if v.cancel != nil {
		v.cancel()
	}
	v.mu.Unlock()
	v.poke()
}

// close ends the opening: what waits is cancelled and the worker stops the
// sound.
func (v *reelVoice) close() {
	v.mu.Lock()
	v.closed = true
	v.mu.Unlock()
	v.end()
	v.poke()
}

func (v *reelVoice) poke() {
	select {
	case v.wake <- struct{}{}:
	default:
	}
}

func (v *reelVoice) run(ctx context.Context, prefetch string) {
	var pre []string
	if prefetch != "" {
		pre = []string{prefetch}
	}
	// Each Start that succeeds is matched by one Stop; a failed one holds
	// nothing.
	started := v.snd.Start(ctx, pre...) == nil
	for {
		v.mu.Lock()
		if v.closed {
			v.mu.Unlock()
			// The close carries on to its end whatever else happens.
			if started {
				_ = v.snd.Stop(context.Background())
			}
			return
		}
		if !v.asked {
			v.mu.Unlock()
			<-v.wake
			continue
		}
		ask := v.ask
		v.asked = false
		pctx, cancel := context.WithCancel(ctx)
		v.cancel = cancel
		v.mu.Unlock()
		_ = v.snd.Play(pctx, ask.song, ask.next)
		v.mu.Lock()
		v.cancel = nil
		v.mu.Unlock()
		cancel()
	}
}

// reelKeys are the view's keys, asked for as the root's own, so they come
// before the window's (Space pauses the deck and not the music): the user's
// bindings of the reel's shortcuts, else their defaults. A focused button
// keeps Space and Enter. The deck's keys wait for a deck; Escape always

// reelKey is the view's keys, asked for as the root's own, so they come before
// the window's (Space pauses the deck and not the music): the user's bindings
// of the reel's shortcuts, else their defaults. A focused button keeps Space
// and Enter. The deck's keys wait for a deck; Escape always leaves. A key
// held down only brings the strip back: its auto-repeat does not pause, mute,
// restart or leave again.
func (r *replay) reelKey(c *ui.Context, ev ui.KeyEvent) bool {
	d := &r.reel
	now := c.Now()
	pressed := func(id string, def string) bool {
		keys := r.env.KeysOf(id)
		if r.env.Shortcuts == nil {
			// No registry (a test's Env): the defaults.
			keys = []string{def}
		}
		for _, k := range keys {
			if mods, key, ok := kit.ParseChord(k); ok && ev.Mods == mods && ev.Key == key {
				return true
			}
		}
		return false
	}
	switch {
	case pressed(scReelClose, "Escape"):
		r.reelWake(c, now)
		if !ev.Repeat {
			r.closeReel()
		}
		return true
	case r.muteShown() && pressed(scReelMute, "M"):
		r.reelWake(c, now)
		if !ev.Repeat {
			r.toggleMute()
		}
		return true
	case d.in == nil || len(d.pages) == 0:
		return false
	case pressed(scReelPrev, "ArrowLeft"):
		r.reelWake(c, now)
		d.prev(now)
		return true
	case pressed(scReelNext, "ArrowRight"):
		r.reelWake(c, now)
		d.next(now)
		return true
	case pressed(scReelPause, "Space"):
		r.reelWake(c, now)
		if !ev.Repeat {
			d.toggle(now)
		}
		return true
	case pressed(scReelRestart, "Home"):
		r.reelWake(c, now)
		if !ev.Repeat {
			r.reelRestart(now)
		}
		return true
	}
	if ev.Mods != 0 {
		return false
	}
	switch d.kind() {
	case pageWelcome:
		// Enter starts the deck as Get started does.
		if !d.started && ev.Key == ui.KeyEnter {
			r.reelWake(c, now)
			d.start(now)
			return true
		}
	case pageGuess:
		// 1, 2 and 3 pick a song; Up and Down move between them, and Enter
		// or Space presses the one with the focus.
		choices := d.pages[d.at].Choices
		for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3} {
			if i < len(choices) && ev.Key == k {
				r.reelWake(c, now)
				r.reelPick(choices[i].ID, now)
				return true
			}
		}
		if ev.Key == ui.KeyUp || ev.Key == ui.KeyDown {
			n, at := 0, -1
			for i, ch := range d.choices {
				if ch.Valid() {
					n = i + 1
					if ch.FocusWithin() {
						at = i
					}
				}
			}
			if n == 0 {
				return false
			}
			r.reelWake(c, now)
			switch {
			case ev.Key == ui.KeyDown:
				at = min(at+1, n-1)
			case at < 0:
				at = n - 1
			default:
				at = max(at-1, 0)
			}
			d.choices[at].Focus()
			return true
		}
	}
	return false
}

// reelShortcuts are the reel's keys for the shortcut list and the palette's
// "Play Highlight Reel". The view takes its keys itself (reelKey); these run
// them when the focus is elsewhere in the window while the reel is open.
func (r *replay) reelShortcuts() []module.Shortcut {
	d := &r.reel
	at := func(fn func(now time.Time)) func() {
		return func() { fn(ui.Current().Now()) }
	}
	return []module.Shortcut{
		{
			ID: scReel, Group: "pages", Icon: "maximize-2",
			Label:    func() string { return i18n.T("Play Highlight Reel") },
			Keywords: func() string { return i18n.T("replay year highlights story recap reel") },
			Run: func() {
				// From the Replay page the route is replaced, so Back never
				// reopens a reel; from elsewhere the reel is a page of its own.
				route := path + "?" + reelQuery + "=1"
				if loc := r.env.Nav.Location(); asksPath(loc) {
					r.env.Nav.Replace(route)
					return
				}
				r.env.Nav.Push(route)
			},
		},
		{
			ID: scReelPrev, Group: "view", Keys: []string{"ArrowLeft"}, Icon: "chevron-left", Scope: reelScope, NoPalette: true,
			Label: func() string { return i18n.T("Highlight Reel: previous page") },
			When:  r.reelOpen,
			Run:   at(d.prev),
		},
		{
			ID: scReelNext, Group: "view", Keys: []string{"ArrowRight"}, Icon: "chevron-right", Scope: reelScope, NoPalette: true,
			Label: func() string { return i18n.T("Highlight Reel: next page") },
			When:  r.reelOpen,
			Run:   at(d.next),
		},
		{
			ID: scReelPause, Group: "view", Keys: []string{"Space"}, Icon: "pause", Scope: reelScope, NoPalette: true,
			Label: func() string { return i18n.T("Highlight Reel: pause or resume") },
			When:  r.reelOpen,
			Run:   at(d.toggle),
		},
		{
			ID: scReelRestart, Group: "view", Keys: []string{"Home"}, Icon: "rotate-ccw", Scope: reelScope, NoPalette: true,
			Label: func() string { return i18n.T("Highlight Reel: start again") },
			When:  r.reelOpen,
			Run:   at(r.reelRestart),
		},
		{
			ID: scReelClose, Group: "view", Keys: []string{"Escape"}, Icon: "x", Scope: reelScope, NoPalette: true,
			Label: func() string { return i18n.T("Close the highlight reel") },
			When:  r.reelOpen,
			Run:   r.closeReel,
		},
		{
			ID: scReelMute, Group: "view", Keys: []string{"M"}, Icon: "volume-x", Scope: reelScope, NoPalette: true,
			Label: func() string { return i18n.T("Highlight Reel: mute or unmute") },
			When:  func() bool { return r.reelOpen() && r.muteShown() },
			Run:   r.toggleMute,
		},
	}
}

// reelTop is the strip across the top: the window's own (it keeps clear of
// the window's buttons and drags the window) holding the progress bars, one
// per page of the story (the welcome has none), the current one filling
// over its time. The bars are one element, painted from the clock (no
// build while they fill), read as "Page 3 of 8".
func (r *replay) reelTop(g *ui.Memo[reelGeom]) {
	d := &r.reel
	top := ui.Row().Key("top").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(func() float32 { return g.Get().top }),
		style.PaddingStart(func() float32 { return g.Get().barStart }),
		style.PaddingEnd(func() float32 { return g.Get().barEnd }), style.Align(style.Center))
	if g.Peek().dragBar {
		top.DragWindow()
	}
	track, fill := theme.C("ink").Alpha(0.24), theme.C("ink")
	top.Children(func() {
		type barsKey struct{ n, at int }
		ui.DynamicOn(func() barsKey {
			d.ver.Track()
			first := d.first()
			return barsKey{n: len(d.pages) - first, at: d.at - first}
		}, func(k barsKey) {
			n, at := k.n, k.at
			if n <= 0 {
				return
			}
			bars := ui.Box().Key("bars").Style(style.Width(style.Fill), style.Height(func() float32 { return g.Get().barH }))
			if at >= 0 {
				bars.Role(ui.RoleText).Label(i18n.T("Page {n} of {total}", "n", strconv.Itoa(at+1), "total", strconv.Itoa(n)))
			} else {
				bars.Role(ui.RoleNone)
			}
			bars.Draw(func(p *ui.Painter, rc ui.Rect) {
				gm := g.Peek()
				length := d.length()
				part := float32(1)
				if !d.reduced {
					e := d.ran
					if !d.from.IsZero() {
						e += p.Now().Sub(d.from)
					}
					part = float32(min(max(e, 0), length)) / float32(length)
					if !d.from.IsZero() && part < 1 {
						kit.AmbientFrames(p)
					}
				}
				each := (rc.W - gm.barGap*float32(n-1)) / float32(n)
				for i := range n {
					x := rc.X + float32(i)*(each+gm.barGap)
					if gm.rtl {
						x = rc.X + rc.W - float32(i+1)*each - float32(i)*gm.barGap
					}
					bar := ui.Rect{X: x, Y: rc.Y, W: each, H: rc.H}
					p.Fill(bar, track, rc.H/2)
					f := float32(0)
					switch {
					case i < at:
						f = 1
					case i == at:
						f = part
					}
					if f > 0 {
						w := each * f
						fx := bar.X
						if gm.rtl {
							fx = bar.X + each - w
						}
						p.Fill(ui.Rect{X: fx, Y: bar.Y, W: w, H: bar.H}, fill, rc.H/2)
					}
				}
			})
			// The clock starting or stopping, a page arriving and the window's
			// size repaint the bars.
			ui.Effect(func() {
				d.ver.Track()
				g.Get()
				bars.Repaint()
			})
		})
	})
}

// reelLoading is the stage while the reel loads: flat bars where the lead
// and the body will be, from the anchor line. Nothing moves.
func reelLoading(g reelGeom) {
	bars := [...]struct{ size, wide float32 }{{g.lead, 0.62}, {g.lead, 0.44}, {g.body, 0.56}, {g.body, 0.5}, {g.body, 0.3}}
	ui.Column().Key("loading").Style(style.Position(style.Absolute), style.Top(g.pageTop+g.lift), style.Left(g.left), style.Width(g.colW), style.Gap(round32(16*g.s))).
		IgnoreInput(true).Role(ui.RoleStatus).Label(i18n.T("Loading the highlight reel")).Children(func() {
		for i, b := range bars {
			a := float32(0.1)
			if b.size == g.lead {
				a = 0.16
			}
			ht := round32(b.size * 0.8)
			bar := ui.Box().Key("bar:"+strconv.Itoa(i)).Style(style.Width(round32(g.colW*b.wide)), style.Height(ht), style.Radius(ht/2), style.Background(theme.C("ink").Alpha(a)), style.NoShrink(true))
			if i == 2 {
				bar.Style(style.Margin(round32(0.7*g.body), 0, 0, 0))
			}
		}
	})
}

// reelStrip is the strip at the foot, as Full-Screen Lyrics' is: a 1 DIP rule,
// then three parts on one line, the sides sharing what the middle leaves so
// the middle stays at the centre. At the left, on the pages of the top
// artist, song and album, that item: the play disc (the visitor's to press:
// nothing reaches their player by itself), its name, which opens its page
// and leaves the reel, and its menu. In the middle, once the story started,
// Previous, the deck's own Pause or Resume (a labelled outline button, so it
// is never taken for the item's play disc) and Next with "3 of 8". At the
// right the pages' mute, where the reel can sound (a toggle button, M), then
// Close.
func (r *replay) reelStrip(g *ui.Memo[reelGeom], ctx kit.ItemsCtx, focus *ui.Signal[bool], reduced bool) {
	c := ui.Current()
	d := &r.reel
	ss := g.Peek().ss
	ground := theme.C("ground")
	line := theme.C("line")
	fadeStyles := []style.Attr{
		style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(round32(200 * ss)),
		ui.GradientFill(ui.LinearGradient{From: ground.Alpha(0), To: ground.Alpha(0.85), Angle: 180}),
	}
	stripStyles := []style.Attr{style.Position(style.Absolute), style.Left(func() float32 { return g.Get().left }), style.Right(func() float32 { return g.Get().left }), style.Bottom(0)}
	if !reduced {
		m := theme.Current().Motion["backdrop"]
		anim := ui.Animate(&ui.Transition{Colors: true, Opacity: true, Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}})
		fadeStyles = append(fadeStyles, anim, style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
		stripStyles = append(stripStyles, anim, style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	}
	ui.Box().Key("strip-fade").Style(fadeStyles...).IgnoreInput(true)
	strip := ui.Column().Key("strip").Style(stripStyles...)
	story := func() bool {
		d.ver.Track()
		first := d.first()
		return d.in != nil && len(d.pages)-first > 0 && d.at >= first && d.started
	}
	strip.Role(ui.RoleGroup).Label(i18n.T("Highlight reel controls")).Children(func() {
		ui.Box().Key("rule").Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(line))
		ui.Row().Key("foot").Style(style.Width(style.Fill), style.Height(round32(76*ss)), style.Gap(round32(16*ss)), style.Align(style.Center)).Children(func() {
			ui.Row().Key("item").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(round32(12*ss)), style.Align(style.Center)).Children(func() {
				keepOn(func() int {
					d.ver.Track()
					if story() {
						return d.gen + 1
					}
					return 0
				}, func(int) {
					if ui.Untrack(func() bool { return story() }) {
						if it := d.pages[d.at].Item; it != nil {
							r.stripItem(*it, ss, ctx)
						}
					}
				})
			})
			ui.Show(story, theme.Keep(func() {
				ui.Row().Key("deck").Style(style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Role(ui.RoleGroup).Label(i18n.T("Pages")).Children(func() {
					kit.IconButton("chevron-left", i18n.T("Previous page"), kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeLG, Disabled: func() bool { d.ver.Track(); return d.at <= d.first() }, Keys: r.env.KeysOf(scReelPrev),
					}).Key("prev").OnClick(func() { d.prev(c.Now()) })
					kit.Button(func() string {
						d.ver.Track()
						if d.paused {
							return i18n.T("Resume")
						}
						return i18n.T("Pause")
					}, kit.ButtonOpts{
						Variant: kit.Outline, Size: kit.SizeLG, Keys: r.env.KeysOf(scReelPause),
						Icon: func() string {
							d.ver.Track()
							if d.paused {
								return "play"
							}
							return "pause"
						},
					}).Key("pause").OnClick(d.hold)
					kit.IconButton("chevron-right", i18n.T("Next page"), kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeLG, Disabled: func() bool { d.ver.Track(); return d.at >= len(d.pages)-1 }, Keys: r.env.KeysOf(scReelNext),
					}).Key("next").OnClick(func() { d.next(c.Now()) })
					size := round32(15 * ss)
					count := func() string {
						d.ver.Track()
						return i18n.T("{n} of {total}", "n", strconv.Itoa(d.at-d.first()+1), "total", strconv.Itoa(len(d.pages)-d.first()))
					}
					ui.Spans(func() []ui.Span { return theme.FigureSpans(count(), size) }).Key("count").Style(style.FontFeatures("tnum"), style.FontSize(size),
						style.FixedLineHeight(round32(20*ss)), style.FontWeight(500), style.TextColor(theme.C("ink-muted")), style.SingleLine(true),
						style.Margin(0, 0, 0, round32(8*ss))).Role(ui.RoleNone)
				})
			}))
			// The end: the pages' mute, then Close.
			ui.Row().Key("end").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Justify(style.End), style.Align(style.Center)).Children(func() {
				ui.Show(r.muteShown, theme.Keep(func() {
					muted := func() bool { r.soundVer.Track(); return r.heard.Muted }
					kit.IconButton(func() string {
						if muted() {
							return "volume-x"
						}
						return "volume-2"
					}, func() string {
						if muted() {
							return i18n.T("Unmute")
						}
						return i18n.T("Mute")
					}, kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeLG, Pressed: muted, Quiet: true, Keys: r.env.KeysOf(scReelMute),
					}).Key("mute").OnClick(r.toggleMute)
				}))
				kit.IconButton("x", i18n.T("Close"), kit.ButtonOpts{
					Variant: kit.Ghost, Size: kit.SizeLG, Tip: i18n.T("Close the highlight reel"), Keys: r.env.KeysOf(scReelClose),
				}).Key("close").OnClick(r.closeReel)
			})
		})
	})
	ui.Watch(strip.FocusWithin, func(in, _ bool) { focus.Set(in) })
}

// stripItem is the slide's artist, song or album in the strip: the play disc
// where it plays, its name (opening its page, which leaves the reel) over
// what it is, and its menu.
func (r *replay) stripItem(it services.Item, ss float32, ctx kit.ItemsCtx) {
	d := &r.reel
	tk := theme.Current()
	if ui.Untrack(func() bool { return ctx.Players.CanPlay(it) }) {
		kit.Button("", kit.ButtonOpts{
			Variant: kit.Play, Size: kit.SizeLG, Icon: "play", Filled: true,
			A11yLabel: i18n.T("Play {label}", "label", it.Name), Tip: i18n.T("Play"),
		}).Key("play").OnClick(func() { ctx.Players.PlayItem(it) })
	}
	words := func() {
		theme.StyleText(ui.Text(it.Name).Key("name"), "label").Style(style.FontSize(round32(17*ss)), style.FixedLineHeight(round32(22*ss)), style.FontWeight(600),
			style.TextColor(theme.C("ink")), style.SingleLine(true), style.MinWidth(0), style.TextAlign(style.Start)).Role(ui.RoleNone)
		if it.Subtitle != "" {
			ui.Text(it.Subtitle).Key("by").Style(style.FontSize(round32(15*ss)), style.FixedLineHeight(round32(20*ss)), style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.MinWidth(0), style.TextAlign(style.Start)).Role(ui.RoleNone)
		}
	}
	link := kit.ItemLink(it)
	if link != "" && r.opens(link) {
		open := ui.ButtonBase().Key("open").Style(style.Justify(style.Start), style.Radius(tk.Radius["sm"]), style.Shrink(1), style.MinWidth(0)).Label(it.Name).Role(ui.RoleLink).Tooltip(it.Name)
		open.Children(func() { ui.Column().Key("words").Style(style.MinWidth(0)).Children(words) })
		kit.ClickOnce(open, func() { r.leaveReelTo(link) })
	} else {
		ui.Column().Key("words").Style(style.Shrink(1), style.MinWidth(0)).Children(words)
	}
	type actionItem struct {
		it kit.Item
		ok bool
	}
	act := ui.Untrack(func() actionItem {
		a, ok := kit.ActionItemOf(it, ctx.Players)
		return actionItem{a, ok}
	})
	if target, ok := act.it, act.ok; ok {
		row := ui.Row().Key("menu").Style(style.NoShrink(true))
		row.Children(func() {
			d.menus.Trigger(row, kit.ActionTarget{Item: target, Name: it.Name}, kit.TriggerOpts{Header: true})
		})
	}
}

// calm and plain are the settings that keep motion and effects down, read
// once as a part of the reel is made (the shell makes the window anew when
// they change).
func calm() bool  { return ui.Untrack(theme.ReducedMotion) }
func plain() bool { return ui.Untrack(theme.ReduceEffects) }

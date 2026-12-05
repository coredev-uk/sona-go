package replay

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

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
// sounds the preview of its song (reelPage.Song) through ReelSoundService,
// never the user's player: pageShown asks for it, reelVoice makes the calls
// off the main thread, and the strip's mute (M) silences it.

const (
	// reelQuery is the route's query that asks for the reel.
	reelQuery = "reel"
	// pageFor is how long a page stands before the deck moves on, its
	// transition included (the service picks where each preview starts by
	// it); guessFor how long the guess waits while the visitor is idle
	// before it moves on unanswered.
	pageFor  = services.ReelPage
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
// is open. Main thread only.
type reelState struct {
	// year is the year whose reel the route asks for, set by the page as it
	// builds (0: none, or the reel does not open); asked: the route has
	// reel=1.
	year  int
	asked bool
	// open: the layer was built open last frame; deckYear the year the deck
	// belongs to (a reel of another year starts afresh).
	open     bool
	deckYear int
	// bare is the last answer to whether a year's reel has nothing to tell
	// (it is told again only when the reel or the copy changes).
	bare bareKey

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
	// the last build saw it.
	started, shift, reduced bool
	// guess is the song picked on the guess page ("" for none); song the
	// preview due on the page shown (pageShown).
	guess, song string
	// voice is this opening's sound (nil until a page asks for it, and once
	// the reel closed); hidden: the window was hidden at the last build, so
	// the page is silent; say is the mute's change to read out next build.
	voice  *reelVoice
	hidden bool
	say    string
	// entered is the generation whose entrance has begun; released the one
	// whose words, held through its transition, have begun to enter; said
	// the one read out; counted says the minutes have counted up since the
	// reel opened.
	entered, released, said int
	counted                 bool
	countAt                 time.Time

	// The strip's idle clock.
	wake         time.Time
	ptrX, ptrY   float32
	ptrSeen      bool
	stripFocused bool

	// choices are the guess page's buttons as of the last build (choiceN of
	// them, choiceAt the one holding the focus or -1), for Up and Down;
	// guessHot is the choice under the pointer or the focus, "" for none.
	choices  [3]ui.Handle
	choiceN  int
	choiceAt int
	guessHot string

	menus   *kit.ActionMenus
	count   *countShape
	paras   map[paraKey]*paraShape
	accents map[string]ui.Color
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
	case !on && !d.from.IsZero():
		d.ran += now.Sub(d.from)
		d.from = time.Time{}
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
	year, menus, bare := d.year, d.menus, d.bare
	*d = reelState{year: year, menus: menus, bare: bare}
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
func (d *reelState) hold() { d.paused = !d.paused }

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

// reelOpen is the Layer's: the route asks for the reel and the page found one
// to show (or is reading it).
func (r *replay) reelOpen() bool {
	return r.reel.year > 0 && r.env.Nav != nil && asksReel(r.env.Nav.Location())
}

// openReel opens the reel of year from its page: the route gains reel in
// place, so closing it (which takes reel away again) leaves the history as
// it was.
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

// reelFor is the page asking for year's reel (the route has reel=1 on a
// year): it reads the reel, and lets the layer open unless there is none.
// A year Apple has no reel for, or one with nothing to tell, leaves the page
// as it is, with a word that there is none.
func (r *replay) reelFor(year int) {
	res := store.Use(r.env.Queries, keyReel(year),
		func(ctx context.Context) (services.ReplayReel, error) { return r.api.Reel(ctx, year) },
		store.Options{Stale: stale})
	none := res.HasData && r.reelBare(year, res.Data)
	if res.Err != nil && !res.HasData {
		switch services.CodeOf(res.Err) {
		case services.CodeNotFound:
			none = true
		case services.CodeNotSignedIn:
			// The page says so; there is nothing to open.
			r.closeReel()
			return
		}
	}
	if none {
		r.closeReel()
		kit.ShowToast(kit.ToastSpec{
			ID:    "replay.reel.none",
			Title: i18n.T("No highlight reel for {year}", "year", strconv.Itoa(year)),
		})
		return
	}
	r.reel.year = year
}

// reelBare reports whether the reel has nothing to tell, which the page
// asks on every build: it tells the pages again only when the reel changed.
func (r *replay) reelBare(year int, rl services.ReplayReel) bool {
	b := &r.reel.bare
	if rev := i18n.Revision(); !b.set || b.year != year || b.at != rl.FetchedAt || b.rev != rev {
		*b = bareKey{year: year, at: rl.FetchedAt, rev: rev, none: len(reelPages(reelInput{Reel: rl})) == 0, set: true}
	}
	return b.none
}

// reelRuns reports whether the deck moves on by itself: started, not
// paused, motion allowed and nothing holding it.
func (r *replay) reelRuns() bool {
	d := &r.reel
	return d.started && !d.paused && !d.reduced && !r.reelHeld()
}

// reelHeld reports what pauses the deck besides the visitor: the window
// without the focus or not shown, or the item menu open over the reel.
func (r *replay) reelHeld() bool {
	if w := r.env.Window; w != nil && !w.Focused() {
		return true
	}
	if m := r.env.Motion; m != nil && !m.Visible() {
		return true
	}
	return r.reel.menus != nil && r.reel.menus.IsOpen()
}

// reelLayer is the module's Layer: the reel over the whole window while the
// route asks for it, dark in both themes (it is watched across a room and
// left on a TV, as Full-Screen Lyrics is).
func (r *replay) reelLayer(c *ui.Context) {
	d := &r.reel
	if !r.reelOpen() {
		if d.open {
			if w := r.env.Window; w != nil {
				w.KeepScreenOn(reelHold, "", false)
			}
			if d.menus != nil {
				d.menus.Close()
			}
			r.pageShown(nil)
			d.reset()
		}
		return
	}
	if !d.open || d.deckYear != d.year {
		if d.open {
			// The reel of another year opens over this one: its sound stops.
			r.pageShown(nil)
		}
		d.reset()
		d.open, d.deckYear, d.wake = true, d.year, c.Now()
	}
	if d.menus == nil {
		d.menus = kit.NewActionMenus(r.env.Actions, nil)
		d.menus.Navigate = r.leaveReelTo
	}
	theme.Scope(theme.TokensFor(true).Color, func() { r.reelView(c, d.year) })
}

// reelView is the view: the wash, the page (or what stands for it while it
// loads or failed), the progress bars, the strip, and the deck's clock.
func (r *replay) reelView(c *ui.Context, year int) {
	d := &r.reel
	now := c.Now()
	w, h := c.Size()
	g := newReelGeom(w, h, c.TitleBar(), c.Direction() == ui.RightToLeft)
	reduced := theme.ReducedMotion()
	d.reduced = reduced
	res := store.Use(r.env.Queries, keyReel(year),
		func(ctx context.Context) (services.ReplayReel, error) { return r.api.Reel(ctx, year) },
		store.Options{Stale: stale})
	// The year's page summary, which the page under the reel has read: the
	// charts and the milestones the pages draw on. The reel waits for it,
	// and goes on without it when it fails.
	id := yearID(year)
	sum := store.Use(r.env.Queries, keySummary(id),
		func(ctx context.Context) (services.ReplaySummary, error) { return r.api.Summary(ctx, id) },
		store.Options{Stale: stale})
	var in *reelInput
	if res.HasData && (sum.HasData || sum.Err != nil) {
		in = &reelInput{Reel: res.Data, Guess: d.guess}
		k := pagesKey{reel: res.Data.FetchedAt, guess: d.guess, rev: i18n.Revision()}
		if sum.HasData {
			in.Summary = &sum.Data
			k.summary, k.hasSummary = sum.Data.FetchedAt, true
		}
		if d.pages == nil || k != d.told {
			fresh, was := d.pages == nil, d.kind()
			d.pages, d.told = reelPages(*in), k
			d.at = min(d.at, max(len(d.pages)-1, 0))
			if fresh {
				d.goTo(0, now, false)
				d.started = d.kind() != pageWelcome
			} else if d.kind() != was {
				// The pages changed under the visitor: stay on the same kind
				// of page if there is one, else on the nearest index; either
				// way it arrives afresh.
				at := slices.IndexFunc(d.pages, func(p reelPage) bool { return p.Kind == was })
				if at < 0 {
					at = d.at
				}
				d.goTo(at, now, false)
			}
		}
	}
	gen := d.gen
	rl := (*services.ReplayReel)(nil)
	if in != nil {
		rl = &in.Reel
	}

	// The strip shows for reelIdle after the pointer moved or a key was
	// pressed, and stays while paused, while it holds the keyboard focus,
	// and while there is no deck (loading, failed) or it has not started.
	idle := now.Sub(d.wake) >= reelIdle
	if !idle {
		c.After(reelIdle - now.Sub(d.wake))
	}
	shown := in == nil || d.paused || !idle || d.stripFocused || !d.started

	// The clock: it runs once the visitor started the deck, while they have
	// not paused, nothing holds it and motion is allowed; with reduced
	// motion a page waits for the visitor. On the guess it runs only while
	// the visitor is idle (they are choosing). At its end the deck moves on,
	// and stands on the last page.
	running := in != nil && d.started && !d.paused && !reduced && !r.reelHeld() && (d.kind() != pageGuess || idle)
	d.run(now, running)
	if running {
		if e := d.elapsed(now); e < d.length() {
			c.After(d.length() - e)
		} else if d.at < len(d.pages)-1 {
			d.goTo(d.at+1, now, true)
			gen = d.gen
			c.After(d.length())
		}
	}
	live := running && !d.done(now)
	if win := r.env.Window; win != nil {
		win.KeepScreenOn(reelHold, i18n.T("Showing the highlight reel"), live)
	}

	desc := i18n.T("Enter starts it, Left and Right go to the previous or next page, Space pauses and resumes, Home starts again, Escape leaves.")
	if r.muteShown() {
		desc = i18n.T("Enter starts it, Left and Right go to the previous or next page, Space pauses and resumes, M mutes and unmutes, Home starts again, Escape leaves.")
	}
	root := ui.Box(c.Key("replay-reel")).Fill().Background(theme.C("ground")).Role(ui.RoleRegion).Label(i18n.T("Highlight Reel")).
		Description(desc).TabStop(false).FocusRing(false).AutoFocus()
	if !shown {
		root.Cursor(ui.CursorNone)
	}
	if x, y, over := root.PointerPosition(); over {
		if d.ptrSeen && (x != d.ptrX || y != d.ptrY) {
			d.wake = now
		}
		d.ptrX, d.ptrY, d.ptrSeen = x, y, true
	}
	root.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputKeyDown, ui.InputPointerDown:
			d.wake = ev.Time
		}
	})
	ctx := r.env.ItemsCtx(d.menus)
	root.Children(func() {
		var pg *reelPage
		if in != nil && len(d.pages) > 0 {
			pg = &d.pages[d.at]
		}
		r.reelWash(c, in, pg, g, now, d.shifting(now))
		// The stage under everything else takes the clicks that reach it: the
		// left third goes back a page, the right third on.
		ui.Box(c.Key("pad")).Absolute().Top(0).Left(0).Right(0).Bottom(0).HandleInput(func(ev ui.InputEvent) bool {
			if ev.Button != 0 || in == nil {
				return false
			}
			switch ev.Kind {
			case ui.InputPointerDown:
				return true
			case ui.InputPointerUp:
				if !ev.Canceled {
					x := ev.X / g.w
					if g.rtl {
						x = 1 - x
					}
					switch {
					case x < 1.0/3:
						d.prev(ev.Time)
					case x > 2.0/3:
						d.next(ev.Time)
					}
				}
				return true
			}
			return false
		})
		switch {
		case in != nil:
			r.deckPage(c, *in, g, ctx, reduced)
		case res.Err != nil:
			ui.Column(c.Key("failed")).Absolute().Top(g.top).Bottom(g.foot).Left(g.left).Width(min(576, g.colW)).Justify(ui.Center).Children(func() {
				kit.QueryError(c, r.env.Queries, i18n.T("Couldn't load the highlight reel"), res, keyReel(year))
			})
		default:
			reelLoading(c, g)
		}
		r.reelTop(c, g, running, reduced)
		if shown {
			r.reelStrip(c, rl, g, ctx, reduced)
		}
	})
	if !shown && d.stripFocused {
		// The strip went with the focus on it: the view takes it back.
		d.stripFocused = false
		root.Focus()
	}
	r.reelKeys(c, root, in != nil)
	if d.menus != nil {
		d.menus.Popup(c)
	}
	// The window hidden (closed to the tray, minimised) silences the page;
	// shown again, the page asks for its song again.
	if hidden := r.env.Motion != nil && !r.env.Motion.Visible(); hidden != d.hidden {
		d.hidden = hidden
		if d.voice != nil {
			r.sound()
		}
	}
	if in != nil && len(d.pages) > 0 && d.said != d.gen && d.told.guess == d.guess {
		d.said = d.gen
		r.pageShown(&d.pages[d.at])
		c.Announce(strings.Join(d.pages[d.at].Say(), " "))
	}
	if d.say != "" {
		c.Announce(d.say)
		d.say = ""
	}
	if d.gen != gen {
		// A press moved the deck: build the page it moved to.
		c.Invalidate()
	}
}

// pageShown is where the deck notes the page it shows changing: page p
// arrived (and the one before it left), or, with nil, the reel closed. It is
// the one seam the page's preview (reelPage.Song) is asked from: the first
// page starts the reel's sound, each one asks for its song, and the reel
// closing stops it (once, however it closed). Pausing the deck asks
// nothing: the preview plays on to its end (30 s at most) and the page held
// longer goes quiet.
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
func (r *replay) muteShown() bool { return r.snd != nil && r.told && r.heard.Available }

// toggleMute mutes or unmutes the reel (SetMuted, off the main thread). The
// control follows Go's state (EventReelSound); the change is read out once
// it is saved.
func (r *replay) toggleMute() {
	if !r.muteShown() {
		return
	}
	muted, snd := !r.heard.Muted, r.snd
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
				r.reel.say = i18n.T("Muted")
			} else {
				r.reel.say = i18n.T("Unmuted")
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
// leaves.
func (r *replay) reelKeys(c *ui.Context, root ui.Element, deck bool) {
	d := &r.reel
	now := c.Now()
	pressed := func(id string, def string) bool {
		keys := r.env.KeysOf(id)
		if r.env.Shortcuts == nil {
			// No registry (a test's Env): the defaults.
			keys = []string{def}
		}
		hit := false
		for _, k := range keys {
			if mods, key, ok := kit.ParseChord(k); ok && root.Shortcut(mods, key) {
				hit = true
			}
		}
		if hit {
			d.wake = now
			c.Invalidate()
		}
		return hit
	}
	if pressed(scReelClose, "Escape") {
		r.closeReel()
		return
	}
	if r.muteShown() && pressed(scReelMute, "M") {
		r.toggleMute()
	}
	if !deck {
		return
	}
	if pressed(scReelPrev, "ArrowLeft") {
		d.prev(now)
	}
	if pressed(scReelNext, "ArrowRight") {
		d.next(now)
	}
	if pressed(scReelPause, "Space") {
		d.toggle(now)
	}
	if pressed(scReelRestart, "Home") {
		d.restart(now)
	}
	switch d.kind() {
	case pageWelcome:
		// Enter starts the deck as Get started does.
		if !d.started && root.Shortcut(0, ui.KeyEnter) {
			d.wake = now
			d.start(now)
		}
	case pageGuess:
		// 1, 2 and 3 pick a song; Up and Down move between them, and Enter
		// or Space presses the one with the focus.
		choices := d.pages[d.at].Choices
		for i, k := range []ui.Key{ui.Key1, ui.Key2, ui.Key3} {
			if i < len(choices) && root.Shortcut(0, k) {
				d.wake = now
				d.pick(choices[i].ID, now)
				c.Invalidate()
				return
			}
		}
		up, down := root.Shortcut(0, ui.KeyUp), root.Shortcut(0, ui.KeyDown)
		if (up || down) && d.choiceN > 0 {
			d.wake = now
			at := d.choiceAt
			switch {
			case down:
				at = min(at+1, d.choiceN-1)
			case at < 0:
				at = d.choiceN - 1
			default:
				at = max(at-1, 0)
			}
			d.choices[at].Focus(c)
		}
	}
}

// reelShortcuts are the reel's keys for the shortcut list and the palette's
// "Play Highlight Reel". The view takes its keys itself (reelKeys); these run
// them when the focus is elsewhere in the window while the reel is open.
func (r *replay) reelShortcuts() []module.Shortcut {
	d := &r.reel
	at := func(fn func(now time.Time)) func() {
		return func() {
			fn(time.Now())
			r.env.Post(func() {})
		}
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
			Run:   at(d.restart),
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
func (r *replay) reelTop(c *ui.Context, g reelGeom, running, reduced bool) {
	d := &r.reel
	top := ui.Row(c.Key("top")).Absolute().Top(0).Left(0).Right(0).Height(g.top).PaddingStart(g.barStart).PaddingEnd(g.barEnd).AlignItems(ui.Center)
	if g.dragBar {
		top.DragWindow()
	}
	first := d.first()
	n := len(d.pages) - first
	if n <= 0 {
		return
	}
	at, ran, from, length := d.at-first, d.ran, d.from, d.length()
	track, fill := theme.C("ink").Alpha(0.24), theme.C("ink")
	gap, barH := g.barGap, g.barH
	top.Children(func() {
		bars := ui.Box(c.Key("bars")).FillWidth().Height(barH)
		if at >= 0 {
			bars.Role(ui.RoleText).Label(i18n.T("Page {n} of {total}", "n", strconv.Itoa(at+1), "total", strconv.Itoa(n)))
		} else {
			bars.Role(ui.RoleNone)
		}
		bars.Draw(func(p *ui.Painter, rc ui.Rect) {
			part := float32(1)
			if !reduced {
				e := ran
				if !from.IsZero() {
					e += p.Now().Sub(from)
				}
				part = float32(min(max(e, 0), length)) / float32(length)
				if running && part < 1 {
					kit.AmbientFrames(p)
				}
			}
			each := (rc.W - gap*float32(n-1)) / float32(n)
			for i := range n {
				x := rc.X + float32(i)*(each+gap)
				if g.rtl {
					x = rc.X + rc.W - float32(i+1)*each - float32(i)*gap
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
					if g.rtl {
						fx = bar.X + each - w
					}
					p.Fill(ui.Rect{X: fx, Y: bar.Y, W: w, H: bar.H}, fill, rc.H/2)
				}
			}
		})
	})
}

// reelLoading is the stage while the reel loads: flat bars where the lead
// and the body will be, from the anchor line. Nothing moves.
func reelLoading(c *ui.Context, g reelGeom) {
	bars := [...]struct{ size, wide float32 }{{g.lead, 0.62}, {g.lead, 0.44}, {g.body, 0.56}, {g.body, 0.5}, {g.body, 0.3}}
	ui.Column(c.Key("loading")).Absolute().Top(g.pageTop + g.lift).Left(g.left).Width(g.colW).Gap(round32(16 * g.s)).
		IgnoreInput(true).Role(ui.RoleStatus).Label(i18n.T("Loading the highlight reel")).Children(func() {
		for i, b := range bars {
			a := float32(0.1)
			if b.size == g.lead {
				a = 0.16
			}
			ht := round32(b.size * 0.8)
			bar := ui.Box(c.Key("bar:" + strconv.Itoa(i))).Width(round32(g.colW * b.wide)).Height(ht).Radius(ht / 2).Background(theme.C("ink").Alpha(a)).Shrink(0)
			if i == 2 {
				bar.Margin(round32(0.7*g.body), 0, 0, 0)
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
func (r *replay) reelStrip(c *ui.Context, rl *services.ReplayReel, g reelGeom, ctx kit.ItemsCtx, reduced bool) {
	d := &r.reel
	ss := g.ss
	ground := theme.C("ground")
	fade := ui.Box(c.Key("strip-fade")).Absolute().Left(0).Right(0).Bottom(0).Height(round32(200 * ss)).IgnoreInput(true).
		LinearGradient(ui.LinearGradient{From: ground.Alpha(0), To: ground.Alpha(0.85), Angle: 180})
	strip := ui.Column(c.Key("strip")).Absolute().Left(g.left).Right(g.left).Bottom(0)
	if !reduced {
		m := theme.Current().Motion["backdrop"]
		tr := ui.ElementTransition{Colors: true, Enter: &ui.Motion{}, Exit: &ui.Motion{}, Duration: m.Duration, Ease: m.Ease}
		fade.Transition(tr)
		strip.Transition(tr)
	}
	first := d.first()
	n := len(d.pages) - first
	story := rl != nil && n > 0 && d.at >= first && d.started
	strip.Role(ui.RoleGroup).Label(i18n.T("Highlight reel controls")).Children(func() {
		ui.Box(c.Key("rule")).FillWidth().Height(1).Shrink(0).Background(theme.C("line"))
		ui.Row(c.Key("foot")).FillWidth().Height(round32(76 * ss)).Gap(round32(16 * ss)).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("item")).Grow(1).Basis(0).MinWidth(0).Gap(round32(12 * ss)).AlignItems(ui.Center).Children(func() {
				if story {
					if it := d.pages[d.at].Item; it != nil {
						r.stripItem(c, *it, ss, ctx)
					}
				}
			})
			if story {
				ui.Row(c.Key("deck")).Shrink(0).Gap(8).AlignItems(ui.Center).Role(ui.RoleGroup).Label(i18n.T("Pages")).Children(func() {
					now := c.Now()
					if kit.IconButton(c.Key("prev"), "chevron-left", i18n.T("Previous page"), kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeLG, Disabled: d.at <= first, Keys: r.env.KeysOf(scReelPrev),
					}).Clicked() {
						d.prev(now)
					}
					icon, name := "pause", i18n.T("Pause")
					if d.paused {
						icon, name = "play", i18n.T("Resume")
					}
					if kit.Button(c.Key("pause"), name, kit.ButtonOpts{
						Variant: kit.Outline, Size: kit.SizeLG, Icon: icon, Keys: r.env.KeysOf(scReelPause),
					}).Clicked() {
						d.hold()
					}
					if kit.IconButton(c.Key("next"), "chevron-right", i18n.T("Next page"), kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeLG, Disabled: d.at >= len(d.pages)-1, Keys: r.env.KeysOf(scReelNext),
					}).Clicked() {
						d.next(now)
					}
					count := i18n.T("{n} of {total}", "n", strconv.Itoa(d.at-first+1), "total", strconv.Itoa(n))
					theme.Tabular(c.Key("count"), count).FontSize(round32(15*ss)).FixedLineHeight(round32(20*ss)).FontWeight(500).
						TextColor(theme.C("ink-muted")).SingleLine().Margin(0, 0, 0, round32(8*ss)).Role(ui.RoleNone)
				})
			}
			// The end: the pages' mute, then Close.
			ui.Row(c.Key("end")).Grow(1).Basis(0).MinWidth(0).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if r.muteShown() {
					muted := r.heard.Muted
					icon, name := "volume-2", i18n.T("Mute")
					if muted {
						icon, name = "volume-x", i18n.T("Unmute")
					}
					if kit.IconButton(c.Key("mute"), icon, name, kit.ButtonOpts{
						Variant: kit.Ghost, Size: kit.SizeLG, Pressed: &muted, Quiet: true, Keys: r.env.KeysOf(scReelMute),
					}).Clicked() {
						r.toggleMute()
					}
				}
				if kit.IconButton(c.Key("close"), "x", i18n.T("Close"), kit.ButtonOpts{
					Variant: kit.Ghost, Size: kit.SizeLG, Tip: i18n.T("Close the highlight reel"), Keys: r.env.KeysOf(scReelClose),
				}).Clicked() {
					r.closeReel()
				}
			})
		})
	})
	d.stripFocused = strip.FocusWithin()
}

// stripItem is the slide's artist, song or album in the strip: the play disc
// where it plays, its name (opening its page, which leaves the reel) over
// what it is, and its menu.
func (r *replay) stripItem(c *ui.Context, it services.Item, ss float32, ctx kit.ItemsCtx) {
	d := &r.reel
	tk := theme.Current()
	if ctx.Players.CanPlay(it) {
		if kit.Button(c.Key("play"), "", kit.ButtonOpts{
			Variant: kit.Play, Size: kit.SizeLG, Icon: "play", Filled: true,
			A11yLabel: i18n.T("Play {label}", "label", it.Name), Tip: i18n.T("Play"),
		}).Clicked() {
			ctx.Players.PlayItem(it)
		}
	}
	words := func() {
		theme.StyleText(ui.Text(c.Key("name"), it.Name), "label").FontSize(round32(17 * ss)).FixedLineHeight(round32(22 * ss)).FontWeight(600).
			TextColor(theme.C("ink")).SingleLine().MinWidth(0).TextAlign(ui.Start).Role(ui.RoleNone)
		if it.Subtitle != "" {
			ui.Text(c.Key("by"), it.Subtitle).FontSize(round32(15 * ss)).FixedLineHeight(round32(20 * ss)).TextColor(theme.C("ink-muted")).
				SingleLine().MinWidth(0).TextAlign(ui.Start).Role(ui.RoleNone)
		}
	}
	link := kit.ItemLink(it)
	if link != "" && r.opens(link) {
		open := ui.ButtonBase(c.Key("open")).Justify(ui.Start).Radius(tk.Radius["sm"]).Label(it.Name).Role(ui.RoleLink).Shrink(1).MinWidth(0).Tooltip(it.Name)
		open.Children(func() { ui.Column(c.Key("words")).MinWidth(0).Children(words) })
		if kit.ClickOnce(open) {
			r.leaveReelTo(link)
		}
	} else {
		ui.Column(c.Key("words")).Shrink(1).MinWidth(0).Children(words)
	}
	if target, ok := kit.ActionItemOf(it, ctx.Players); ok {
		row := ui.Row(c.Key("menu")).Shrink(0)
		row.Children(func() {
			d.menus.Trigger(c.Key("more"), row, kit.ActionTarget{Item: target, Name: it.Name}, kit.TriggerOpts{Header: true})
		})
	}
}

package replay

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
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The highlight reel is a year told as a deck of pages over the whole window
// (docs/design.md, "Highlight Reel"): the Replay page's route with reel=1
// (/replay?period=year-2025&reel=1) opens it over the page, as the module's
// Layer. It opens on a welcome and runs once the visitor starts it. It is
// silent and leaves playback alone: only the visitor's own press on a play
// control plays anything.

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
	// open: the layer was built open last frame.
	open bool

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
	// entered is the generation whose entrance has begun; said the one read
	// out; counted says the minutes have counted up since the reel opened.
	entered, said int
	counted       bool
	countAt       time.Time

	// The strip's idle clock.
	wake         time.Time
	ptrX, ptrY   float32
	ptrSeen      bool
	stripFocused bool

	// choices are the guess page's buttons this build, for Up and Down.
	choices []ui.Element

	menus   *kit.ActionMenus
	count   *countShape
	paras   map[paraKey]*paraShape
	accents map[string]ui.Color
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
	year, menus := d.year, d.menus
	*d = reelState{year: year, menus: menus}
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
// once the story started.
func (d *reelState) prev(now time.Time) {
	lo := 0
	if d.started {
		lo = d.first()
	}
	d.goTo(max(d.at-1, lo), now, false)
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
	none := res.HasData && len(reelPages(reelInput{Reel: res.Data})) == 0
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
	if !d.open {
		d.reset()
		d.open, d.wake = true, c.Now()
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
			fresh := d.pages == nil
			d.pages, d.told = reelPages(*in), k
			if fresh {
				d.goTo(0, now, false)
				d.started = d.kind() != pageWelcome
			}
			d.at = min(d.at, max(len(d.pages)-1, 0))
		}
	}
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
			c.After(d.length())
		}
	}
	live := running && !d.done(now)
	if win := r.env.Window; win != nil {
		win.KeepScreenOn(reelHold, i18n.T("Showing the highlight reel"), live)
	}

	root := ui.Box(c.Key("replay-reel")).Fill().Background(theme.C("ground")).Role(ui.RoleRegion).Label(i18n.T("Highlight Reel")).
		Description(i18n.T("Enter starts it, Left and Right go to the previous or next page, Space pauses and resumes, Home starts again, Escape leaves.")).
		TabStop(false).FocusRing(false).AutoFocus()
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
		r.reelWash(c, rl, g)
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
	if in != nil && len(d.pages) > 0 && d.said != d.gen {
		d.said = d.gen
		r.pageShown(&d.pages[d.at])
		c.Announce(strings.Join(d.pages[d.at].Say(), " "))
	}
}

// pageShown is where the deck notes the page it shows changing: page p
// arrived (and the one before it left), or, with nil, the reel closed. It is
// the one seam the page's preview (reelPage.Song) is due from: song is what
// should be heard now.
func (r *replay) pageShown(p *reelPage) {
	if p == nil {
		r.reel.song = ""
		return
	}
	r.reel.song = p.Song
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
		if keys == nil {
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
		if (up || down) && len(d.choices) > 0 {
			d.wake = now
			at := -1
			for i, el := range d.choices {
				if el.FocusWithin() {
					at = i
				}
			}
			switch {
			case down:
				at = min(at+1, len(d.choices)-1)
			case at < 0:
				at = len(d.choices) - 1
			default:
				at = max(at-1, 0)
			}
			d.choices[at].Focus()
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
			Run:      func() { r.env.Nav.Push(path + "?" + reelQuery + "=1") },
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
	}
}

// reelWash is the page's cover as a pre-blurred wash under the dark scrim
// (nothing under Reduce effects): kit.Backdrop crossfades it as the page
// changes.
func (r *replay) reelWash(c *ui.Context, rl *services.ReplayReel, g reelGeom) {
	opts := kit.BackdropOpts{Tone: kit.ToneGround, Scrim: theme.TokensFor(true).Scalar["backdrop-scrim"]}
	if rl != nil && len(r.reel.pages) > 0 {
		it := r.reel.pages[r.reel.at].Wash
		if it == nil || artOf(*it, true) == "" {
			it = rl.Playlist
		}
		if it != nil {
			opts.Src, opts.Color = kit.BackdropURL(artOf(*it, true)), it.Color
		}
	}
	kit.Backdrop(c.Key("wash"), r.env.Art, opts, nil).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true)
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
	ui.Column(c.Key("loading")).Absolute().Top(g.top + g.lift).Left(g.left).Width(g.colW).Gap(round32(16 * g.s)).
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
// nothing plays by itself), its name, which opens its page and leaves the
// reel, and its menu. In the middle, once the story started, Previous, the
// deck's own Pause or Resume (a labelled outline button, so it is never
// taken for the item's play disc) and Next with "3 of 8". At the right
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
						d.toggle(now)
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
			// The end: Close (and, with the pages' previews, their mute).
			ui.Row(c.Key("end")).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Children(func() {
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

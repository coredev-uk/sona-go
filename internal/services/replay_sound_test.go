package services

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/coordinator"
	"github.com/coredev-uk/sona-go/internal/playback/fakeengine"
	"github.com/coredev-uk/sona-go/internal/privatemode"
)

// reelEngine is the reel's fake preview engine: fakeengine, whose Preload
// waits on its song's gate (when the rig has one) and fails for songs
// without a preview, as native.Engine's preview mode does, and which
// measures the previews the rig describes (reelRig.contours).
type reelEngine struct {
	*fakeengine.Engine
	rig *reelRig

	mu       sync.Mutex
	preloads []string
	closed   bool

	// With cache > 0 the engine keeps that many prepared songs, dropping the
	// least recently used one that isn't the current song, as native.Engine
	// does, and counts what it downloads.
	cache     int
	held      []string // least recently used first
	downloads map[string]int
	misses    []string // songs Play found dropped
	starts    []string // "<song>@<start>" of each Play
}

// touch marks id prepared and most recently used, downloading it when it
// wasn't held. It reports whether it was.
func (e *reelEngine) touch(id string) (was bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cache == 0 {
		return true
	}
	if i := slices.Index(e.held, id); i >= 0 {
		e.held = slices.Delete(e.held, i, i+1)
		was = true
	} else {
		if e.downloads == nil {
			e.downloads = map[string]int{}
		}
		e.downloads[id]++
	}
	e.held = append(e.held, id)
	cur := e.Engine.Status().ItemID
	for len(e.held) > e.cache {
		i := slices.IndexFunc(e.held, func(h string) bool { return h != cur && h != id })
		e.held = slices.Delete(e.held, i, i+1)
	}
	return was
}

func (e *reelEngine) Preload(ctx context.Context, id string) error {
	e.mu.Lock()
	e.preloads = append(e.preloads, id)
	e.mu.Unlock()
	_ = e.Engine.Preload(ctx, id)
	e.touch(id)
	e.rig.mu.Lock()
	gate, none := e.rig.gates[id], e.rig.noPreview[id]
	e.rig.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if none {
		return fmt.Errorf("native: preload %s: native: %s has no preview: %w", id, id, applemusic.ErrNotPlayable)
	}
	return nil
}

func (e *reelEngine) Play(ctx context.Context, id string, start time.Duration) error {
	e.rig.mu.Lock()
	none := e.rig.noPreview[id]
	e.rig.mu.Unlock()
	if none {
		return fmt.Errorf("native: %s has no preview: %w", id, applemusic.ErrNotPlayable)
	}
	if !e.touch(id) {
		e.mu.Lock()
		e.misses = append(e.misses, id)
		e.mu.Unlock()
	}
	e.mu.Lock()
	e.starts = append(e.starts, fmt.Sprintf("%s@%v", id, start))
	e.mu.Unlock()
	return e.Engine.Play(ctx, id, start)
}

// Contour measures id's preview as the rig describes it; one it doesn't
// describe fails to be measured.
func (e *reelEngine) Contour(_ context.Context, id string) (playback.Contour, error) {
	e.rig.mu.Lock()
	defer e.rig.mu.Unlock()
	c, ok := e.rig.contours[id]
	if !ok {
		return playback.Contour{}, fmt.Errorf("no contour of %s", id)
	}
	return c, nil
}

func (e *reelEngine) started() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.starts)
}

func (e *reelEngine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	return nil
}

func (e *reelEngine) isClosed() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.closed
}

func (e *reelEngine) preloaded() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.preloads)
}

// volumes are the volumes the engine was set to, in order.
func (e *reelEngine) volumes() []float64 {
	var out []float64
	for _, c := range e.Calls() {
		if v, ok := strings.CutPrefix(c, "volume "); ok {
			f, _ := strconv.ParseFloat(v, 64)
			out = append(out, f)
		}
	}
	return out
}

// reelRig is a ReelSoundService over the fake reel engine, beside a
// coordinator playing the user's own song "u1" on its own fake engine, with
// every path a play is reported through recorded: OnPlayed (History),
// OnActivity (Apple's play activity), ObserveActivity (scrobbles, add-ons,
// Discord) and the coordinator's snapshots (MPRIS, the player bar, add-ons'
// playback topic).
type reelRig struct {
	t     *testing.T
	s     *ReelSoundService
	env   *Env
	user  *fakeengine.Engine
	coord *coordinator.Coordinator
	rec   *recorder

	mu        sync.Mutex
	engines   []*reelEngine
	gates     map[string]chan struct{}
	noPreview map[string]bool
	contours  map[string]playback.Contour // the previews the engine measures
	reported  []string                    // item IDs that reached a reporter or a snapshot

	pausing      chan struct{} // receives once the user's engine is asked to pause
	pauseRelease chan struct{}
	pauseErr     chan error // the ctx error the pause ended with
}

// gatedPause is a user engine whose Pause waits to be released, as a
// coordinator busy loading a track makes a pause wait.
type gatedPause struct {
	*fakeengine.Engine
	r *reelRig
}

func (g *gatedPause) Pause(ctx context.Context) error {
	g.r.pausing <- struct{}{}
	<-g.r.pauseRelease
	g.r.pauseErr <- ctx.Err()
	return g.Engine.Pause(ctx)
}

type reelOpts struct {
	unavailable bool
	muted       bool
	private     bool
	userIdle    bool // the user's music isn't playing
	cache       int  // the reel engine's prepared songs (0: no limit)
	pauseGate   bool // the user's engine's Pause waits for rig.pauseRelease
	settings    *config.Store
}

func newReelRig(t *testing.T, o reelOpts) *reelRig {
	t.Helper()
	r := &reelRig{t: t, rec: &recorder{}, gates: map[string]chan struct{}{}, noPreview: map[string]bool{}, contours: map[string]playback.Contour{}}
	st := o.settings
	if st == nil {
		var err error
		st, err = config.OpenStore(filepath.Join(t.TempDir(), "settings.json"))
		if err != nil {
			t.Fatal(err)
		}
	}
	if o.muted {
		if _, err := st.Update(func(s *config.Settings) { s.Replay.ReelMuted = true }); err != nil {
			t.Fatal(err)
		}
	}
	r.user = fakeengine.New()
	var userEng playback.Engine = r.user
	if o.pauseGate {
		r.pausing, r.pauseRelease, r.pauseErr = make(chan struct{}, 4), make(chan struct{}), make(chan error, 4)
		userEng = &gatedPause{Engine: r.user, r: r}
	}
	note := func(id string) {
		r.mu.Lock()
		r.reported = append(r.reported, id)
		r.mu.Unlock()
	}
	coord, err := coordinator.New(coordinator.Options{
		Engine:     userEng,
		OnPlayed:   func(it coordinator.Item, _ time.Duration, _ bool) { note(it.ID) },
		OnActivity: func(a coordinator.Activity) { note(a.Item.ID) },
	})
	if err != nil {
		t.Fatal(err)
	}
	r.coord = coord
	coord.ObserveActivity(func(a coordinator.Activity) { note(a.Item.ID) })
	snaps, _ := coord.Subscribe() // closed by coord.Close
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for snap := range snaps {
			if snap.Current != nil {
				note(snap.Current.Item.ID)
			}
			for _, e := range snap.Queue {
				note(e.Item.ID)
			}
		}
	}()
	t.Cleanup(func() {
		_ = coord.Close() // ends the subscription
		<-watched
	})
	if !o.userIdle {
		if err := coord.SetQueue(t.Context(), []coordinator.Item{{ID: "u1", Title: "Your song"}}, 0, ""); err != nil {
			t.Fatal(err)
		}
	}

	var newEng func() playback.Engine
	if !o.unavailable {
		newEng = func() playback.Engine {
			e := &reelEngine{Engine: fakeengine.New(), rig: r, cache: o.cache}
			e.Length = 30 * time.Second
			r.mu.Lock()
			r.engines = append(r.engines, e)
			r.mu.Unlock()
			return e
		}
	}
	mode := privatemode.New(privatemode.Options{Saved: o.private})
	r.env = &Env{Deps: Deps{Settings: st, Coord: coord, Logger: discard(), Emit: r.rec, ReelEngine: newEng, Private: mode}}
	r.s = newReelSoundService(r.env)
	r.s.late, r.s.fadeIn, r.s.fadeOut, r.s.step = 300*time.Millisecond, 40*time.Millisecond, 20*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() {
		r.mu.Lock()
		for _, g := range r.gates {
			select {
			case <-g:
			default:
				close(g)
			}
		}
		r.mu.Unlock()
		r.env.close() // the app's quit: the reel's sound closes
	})
	return r
}

// gate makes song's preview wait until the returned release.
func (r *reelRig) gate(song string) (release func()) {
	g := make(chan struct{})
	r.mu.Lock()
	r.gates[song] = g
	r.mu.Unlock()
	return sync.OnceFunc(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		select {
		case <-g:
		default:
			close(g)
		}
	})
}

// engine is the nth reel engine made.
func (r *reelRig) engine(n int) *reelEngine {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if n >= len(r.engines) {
		r.t.Fatalf("%d reel engines made, want engine %d", len(r.engines), n)
	}
	return r.engines[n]
}

func (r *reelRig) nengines() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.engines)
}

func (r *reelRig) start() {
	r.t.Helper()
	if err := r.s.Start(r.t.Context()); err != nil {
		r.t.Fatal(err)
	}
}

func (r *reelRig) play(song string, next ...string) {
	r.t.Helper()
	if err := r.s.Play(r.t.Context(), song, next); err != nil {
		r.t.Fatal(err)
	}
}

func (r *reelRig) userState() playback.State { return r.coord.Snapshot().State }

// userCalls are the user's engine's commands after the queue started,
// volumes left out.
func (r *reelRig) userCalls() []string {
	calls := r.user.Calls()
	if i := slices.Index(calls, "play u1"); i >= 0 {
		calls = calls[i+1:]
	}
	return slices.DeleteFunc(calls, func(c string) bool { return strings.HasPrefix(c, "volume ") })
}

// emitted reports whether event was sent.
func (r *reelRig) emitted(event string) bool {
	r.rec.mu.Lock()
	defer r.rec.mu.Unlock()
	return slices.Contains(r.rec.events, event)
}

// Opening the reel pauses the user's music; the page's preview plays, faded
// in from silence to the user's volume; closing the reel fades it out and
// closes the reel's engine, and the user's music stays paused.
func TestReelSoundStartPausesAndStopDoesNotResume(t *testing.T) {
	r := newReelRig(t, reelOpts{})
	if err := r.coord.SetVolume(t.Context(), 0.5); err != nil {
		t.Fatal(err)
	}
	if r.userState() != playback.StatePlaying {
		t.Fatalf("the user's music is %s before the reel", r.userState())
	}
	r.start()
	if st := r.userState(); st != playback.StatePaused {
		t.Fatalf("the user's music is %s after Start, want paused", st)
	}
	if st := r.s.State(); !st.Available || !st.Open || st.Muted || st.Playing != "" {
		t.Errorf("state after Start = %+v", st)
	}
	r.play("A")
	eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
	e := r.engine(0)
	eventually(t, "A faded in", func() bool {
		v := e.volumes()
		return len(v) > 0 && v[len(v)-1] == 0.5
	})
	if v := e.volumes(); v[0] != 0 || len(v) < 3 {
		t.Errorf("volumes %v, want a fade from 0 to 0.5", v)
	}
	if err := r.s.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !e.isClosed() {
		t.Error("the reel's engine is still open after Stop")
	}
	if v := e.volumes(); v[len(v)-1] != 0 {
		t.Errorf("volumes %v, want a fade out to 0 before closing", v)
	}
	if st := r.s.State(); st.Open || st.Playing != "" {
		t.Errorf("state after Stop = %+v", st)
	}
	if st := r.userState(); st != playback.StatePaused {
		t.Errorf("the user's music is %s after Stop, want still paused", st)
	}
	if calls := r.userCalls(); !slices.Equal(calls, []string{"pause"}) {
		t.Errorf("the user's engine got %v, want one pause", calls)
	}
}

// A second page's song replaces the first's: the first fades out and stops
// before the second starts, so one preview sounds at a time; a page that
// carries the same song on does not restart it.
func TestReelSoundSwapsOnePreviewAtATime(t *testing.T) {
	r := newReelRig(t, reelOpts{userIdle: true})
	r.start()
	r.play("A")
	eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
	r.play("A") // the next page carries A on
	r.play("B")
	eventually(t, "B heard", func() bool { return r.s.State().Playing == "B" })
	e := r.engine(0)
	calls := e.Calls()
	if n := strings.Count(strings.Join(calls, "\n"), "play A"); n != 1 {
		t.Errorf("A played %d times, want once: %v", n, calls)
	}
	a, b := slices.Index(calls, "play A"), slices.Index(calls, "play B")
	stop := slices.Index(calls[a:], "stop") + a
	if a < 0 || b < 0 || stop < a || stop > b {
		t.Fatalf("calls %v: want A stopped before B plays", calls)
	}
	if v := calls[stop-1]; v != "volume 0" {
		t.Errorf("A stopped at %q, want faded to volume 0 first", v)
	}
	if st := e.Status(); st.ItemID != "B" || st.State != playback.StatePlaying {
		t.Errorf("reel engine %+v, want only B playing", st)
	}
	if r.nengines() != 1 {
		t.Errorf("%d reel engines, want the one", r.nengines())
	}
}

// Play prepares the next page's song, so it starts the moment its page asks;
// a song not ready ReelSoundLate after its page asked leaves the page silent
// and never starts later over another page.
func TestReelSoundPrefetchAndLatePreview(t *testing.T) {
	r := newReelRig(t, reelOpts{userIdle: true})
	r.start()
	releaseB := r.gate("B")
	r.play("A", "B")
	e := r.engine(0)
	eventually(t, "B prepared ahead", func() bool { return slices.Contains(e.preloaded(), "B") })
	releaseB()
	time.Sleep(20 * time.Millisecond) // B's preparation finishes on its own goroutine
	t0 := time.Now()
	r.play("B")
	if took := time.Since(t0); took >= r.s.late {
		t.Errorf("a prepared preview took %v to start", took)
	}
	if st := r.s.State(); st.Playing != "B" {
		t.Errorf("state %+v, want B heard at once", st)
	}

	releaseC := r.gate("C")
	t0 = time.Now()
	r.play("C")
	if took := time.Since(t0); took < r.s.late {
		t.Errorf("Play returned after %v, before the late limit", took)
	}
	if st := r.s.State(); st.Playing != "" || st.Error != "" {
		t.Errorf("state %+v, want a silent page and no error", st)
	}
	releaseC() // C is ready now, too late for its page
	r.play("") // a silent page
	time.Sleep(50 * time.Millisecond)
	if slices.Contains(e.Calls(), "play C") {
		t.Errorf("the late preview played: %v", e.Calls())
	}
}

// A song with no preview (an upload, some catalogue songs) leaves its page
// silent, with no error.
func TestReelSoundNoPreviewIsSilent(t *testing.T) {
	r := newReelRig(t, reelOpts{userIdle: true})
	r.mu.Lock()
	r.noPreview["N"] = true
	r.mu.Unlock()
	r.start()
	r.play("N")
	if st := r.s.State(); st.Playing != "" || st.Error != "" {
		t.Errorf("state %+v, want silent and no error", st)
	}
	if slices.Contains(r.engine(0).Calls(), "play N") {
		t.Error("a song with no preview was played")
	}
}

// Mute is saved and holds for the next reel; muting silences the preview
// while the pages go on, and unmuting sounds the page's preview from where
// the page has got to. A reel opened muted leaves the user's music alone.
func TestReelSoundMute(t *testing.T) {
	r := newReelRig(t, reelOpts{userIdle: true})
	r.start()
	r.play("A")
	eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
	if err := r.s.SetMuted(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	e := r.engine(0)
	eventually(t, "A silenced", func() bool { return r.s.State().Playing == "" })
	if st := r.s.State(); !st.Muted || !st.Open {
		t.Errorf("state %+v, want muted and still open", st)
	}
	if v := e.volumes(); v[len(v)-1] != 0 {
		t.Errorf("volumes %v, want faded to 0", v)
	}
	if !r.env.Settings.Get().Replay.ReelMuted {
		t.Error("the mute was not saved")
	}
	if !r.emitted(EventSettingsChanged) || !r.emitted(EventReelSound) {
		t.Error("the saved mute was not announced")
	}
	plays := len(e.Played())
	r.play("B", "C")
	time.Sleep(50 * time.Millisecond)
	if len(e.Played()) != plays || slices.Contains(e.preloaded(), "C") {
		t.Errorf("a muted reel played %v and prepared %v", e.Played(), e.preloaded())
	}
	// The page's clock goes on while muted.
	time.Sleep(100 * time.Millisecond)
	if err := r.s.SetMuted(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	eventually(t, "B heard after unmuting", func() bool { return r.s.State().Playing == "B" })
	if pos := e.Status().Position; pos < 100*time.Millisecond {
		t.Errorf("B started at %v, want where its page had got to", pos)
	}
	if err := r.s.SetMuted(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}

	// The next reel, with the same settings: muted from the start, the
	// user's music plays on.
	next := newReelRig(t, reelOpts{settings: r.env.Settings})
	next.start()
	next.play("A")
	if st := next.s.State(); !st.Muted || st.Playing != "" {
		t.Errorf("next reel state %+v, want muted and silent", st)
	}
	if st := next.userState(); st != playback.StatePlaying {
		t.Errorf("the user's music is %s under a muted reel, want playing", st)
	}
	if n := next.nengines(); n != 0 {
		t.Errorf("a muted reel made %d engines", n)
	}
}

// The user's own playback starting while the reel sounds (the player bar, a
// media key, MPRIS) silences the reel; a page asked while it plays stays
// silent and pauses nothing; once the user pauses, the next page sounds.
func TestReelSoundYieldsToUserPlayback(t *testing.T) {
	r := newReelRig(t, reelOpts{})
	r.start()
	r.play("A")
	eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
	if err := r.coord.Resume(t.Context()); err != nil { // a media key
		t.Fatal(err)
	}
	eventually(t, "the reel silenced", func() bool { st := r.s.State(); return st.Playing == "" && st.Yielded })
	if st := r.engine(0).Status(); st.State == playback.StatePlaying {
		t.Errorf("reel engine %+v, want stopped", st)
	}
	r.play("B")
	if st := r.s.State(); st.Playing != "" {
		t.Errorf("state %+v: a page sounded over the user's music", st)
	}
	if st := r.userState(); st != playback.StatePlaying {
		t.Errorf("the user's music is %s, want left playing", st)
	}
	if err := r.coord.Pause(t.Context()); err != nil { // the user pauses it
		t.Fatal(err)
	}
	r.play("C")
	eventually(t, "C heard", func() bool { return r.s.State().Playing == "C" })
	if calls := r.userCalls(); !slices.Equal(calls, []string{"pause", "resume", "pause"}) {
		t.Errorf("the user's engine got %v, want the reel's one pause and the user's own commands", calls)
	}
}

// A reel preview reaches no reporter: not the coordinator (the queue, the
// player bar, MPRIS, media keys), Apple's play activity, the history, the
// scrobblers, add-ons or Discord, which all hear of plays through the
// coordinator. Private listening changes nothing because there is nothing to
// hide.
func TestReelSoundReportsNothing(t *testing.T) {
	for _, private := range []bool{false, true} {
		t.Run(fmt.Sprintf("private=%v", private), func(t *testing.T) {
			r := newReelRig(t, reelOpts{private: private})
			r.start()
			r.play("A", "B")
			eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
			r.play("B")
			eventually(t, "B heard", func() bool { return r.s.State().Playing == "B" })
			if err := r.s.Stop(t.Context()); err != nil {
				t.Fatal(err)
			}
			r.mu.Lock()
			reported := slices.Clone(r.reported)
			r.mu.Unlock()
			for _, id := range reported {
				if id != "u1" {
					t.Errorf("%q reached a reporter or the coordinator: %v", id, reported)
				}
			}
			if played := r.user.Played(); !slices.Equal(played, []string{"u1"}) {
				t.Errorf("the user's engine played %v", played)
			}
			if q := r.coord.Snapshot().Queue; len(q) != 1 || q[0].Item.ID != "u1" {
				t.Errorf("queue %+v, want the user's own", q)
			}
		})
	}
}

// Where there is no playback host the reel says so and plays nothing; its
// mute is still saved.
func TestReelSoundUnavailable(t *testing.T) {
	r := newReelRig(t, reelOpts{unavailable: true})
	if st := r.s.State(); st.Available || st.Open {
		t.Errorf("state %+v, want unavailable", st)
	}
	if err := r.s.Start(t.Context()); CodeOf(err) != CodeUnsupported || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Start = %v, want unsupported", err)
	}
	if err := r.s.Play(t.Context(), "A", nil); CodeOf(err) != CodeUnsupported {
		t.Errorf("Play = %v, want unsupported", err)
	}
	if st := r.userState(); st != playback.StatePlaying {
		t.Errorf("the user's music is %s, want untouched", st)
	}
	if err := r.s.SetMuted(t.Context(), true); err != nil || !r.s.State().Muted {
		t.Errorf("SetMuted = %v, state %+v", err, r.s.State())
	}
}

// The reel's engine (and its host child) is released when the reel closes,
// while an update replaces Sona's files, and at quit; nothing of a session
// outlives it.
func TestReelSoundReleasesItsHost(t *testing.T) {
	r := newReelRig(t, reelOpts{userIdle: true})
	before := runtime.NumGoroutine()
	r.start()
	r.play("A", "B")
	eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
	if err := r.s.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !r.engine(0).isClosed() {
		t.Error("Stop left the engine open")
	}
	eventually(t, "the session's goroutines to end", func() bool { return runtime.NumGoroutine() <= before })

	// An update holds the host: the engine closes, the reel stays open and
	// silent, and no engine is made until the release.
	r.start()
	r.play("A")
	eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
	release := r.env.holdHosts(t.Context())
	if !r.engine(1).isClosed() {
		t.Error("the hold left the engine open")
	}
	eventually(t, "silent while held", func() bool { return r.s.State().Playing == "" })
	r.play("B")
	if n := r.nengines(); n != 2 || r.s.State().Playing != "" || r.s.State().Error != "" {
		t.Errorf("held: %d engines, state %+v", n, r.s.State())
	}
	release()
	r.play("C")
	eventually(t, "C heard after the release", func() bool { return r.s.State().Playing == "C" })

	// Quit closes it without waiting for the reel.
	r.env.close()
	if !r.engine(2).isClosed() {
		t.Error("quit left the engine open")
	}
	if st := r.s.State(); st.Open {
		t.Errorf("state after quit %+v", st)
	}
	if err := r.s.Start(t.Context()); err == nil {
		t.Error("Start after quit opened a reel")
	}
	eventually(t, "every goroutine to end", func() bool { return runtime.NumGoroutine() <= before })
}

// The engine keeps three prepared songs. Stepping through many pages, each
// asking with two songs ahead, no song is downloaded twice and every page
// finds its song still prepared when it plays.
func TestReelSoundPrefetchFitsTheEnginesCache(t *testing.T) {
	r := newReelRig(t, reelOpts{userIdle: true, cache: 3})
	songs := []string{"A", "B", "C", "D", "E", "F", "G"}
	r.start()
	var e *reelEngine
	for i, song := range songs {
		r.play(song, songs[min(i+1, len(songs)):min(i+3, len(songs))]...)
		e = r.engine(0)
		eventually(t, song+" heard", func() bool { return r.s.State().Playing == song })
		if i+1 < len(songs) {
			next := songs[i+1]
			eventually(t, next+" prepared ahead", func() bool {
				e.mu.Lock()
				defer e.mu.Unlock()
				return slices.Contains(e.held, next)
			})
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.misses) > 0 {
		t.Errorf("Play found %v dropped from the engine's cache", e.misses)
	}
	for _, song := range songs {
		if n := e.downloads[song]; n != 1 {
			t.Errorf("%s downloaded %d times, want once", song, n)
		}
	}
}

// A reel closed while Start waits to pause the user's music still has the
// pause run whole (a cancelled context would leave the engine paused at the
// host but playing here), then gives the user's music back, since the reel
// never sounded. Start holds nothing then and needs no Stop.
func TestReelSoundStartClosedWhilePausing(t *testing.T) {
	r := newReelRig(t, reelOpts{pauseGate: true})
	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() { first <- r.s.Start(ctx) }()
	<-r.pausing
	cancel()
	close(r.pauseRelease)
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("closed Start = %v, want context.Canceled", err)
	}
	if err := <-r.pauseErr; err != nil {
		t.Errorf("the pause ran with %v, want a context that outlives the closed reel", err)
	}
	eventually(t, "the user's music resumed", func() bool { return r.userState() == playback.StatePlaying })
	eventually(t, "the reel closed", func() bool { return !r.s.State().Open })
}

// Openings share the session by reference count: a Start that failed
// because its reel closed drops its own reference, so it cannot end a newer
// opening's session, and the session ends with the last Stop.
func TestReelSoundOpeningsAreCounted(t *testing.T) {
	r := newReelRig(t, reelOpts{pauseGate: true})
	ctx1, cancel1 := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() { first <- r.s.Start(ctx1) }()
	<-r.pausing
	second := make(chan error, 1)
	go func() { second <- r.s.Start(t.Context()) }()
	eventually(t, "the second opening joined", func() bool {
		r.s.mu.Lock()
		defer r.s.mu.Unlock()
		return r.s.sess.openers == 2
	})
	cancel1()
	close(r.pauseRelease)
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("closed Start = %v, want context.Canceled", err)
	}
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if st := r.s.State(); !st.Open {
		t.Fatalf("the newer opening's session ended: %+v", st)
	}
	r.play("A")
	eventually(t, "A heard", func() bool { return r.s.State().Playing == "A" })
	if err := r.s.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := r.s.State(); st.Open {
		t.Errorf("state %+v, want the reel closed by the last Stop", st)
	}
}

// A Start whose reel is already closed pauses nothing.
func TestReelSoundStartClosedPausesNothing(t *testing.T) {
	r := newReelRig(t, reelOpts{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.s.Start(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Start = %v, want context.Canceled", err)
	}
	if calls := r.userCalls(); len(calls) != 0 {
		t.Errorf("the user's engine got %v, want nothing", calls)
	}
}

// liftContour is a preview's contour, a step per 100 ms: quiet power
// for the first until, then loud for the rest of its length.
func liftContour(until time.Duration, quiet float32, length time.Duration, loud float32) playback.Contour {
	c := playback.Contour{Step: 100 * time.Millisecond}
	for i := range int(length / c.Step) {
		p := loud
		if time.Duration(i)*c.Step < until {
			p = quiet
		}
		c.Power = append(c.Power, p)
	}
	return c
}

// measured waits until song's preview was measured.
func (r *reelRig) measured(song string) {
	r.t.Helper()
	r.s.mu.Lock()
	f := r.s.sess.fetches[song]
	r.s.mu.Unlock()
	if f == nil {
		r.t.Fatalf("%s isn't being prepared", song)
	}
	select {
	case <-f.measured:
	case <-time.After(5 * time.Second):
		r.t.Fatalf("%s wasn't measured", song)
	}
}

// Each preview starts where it lifts, measured while it was prepared, so
// its fade-in ends on the beat that ends a quiet build; a preview loud from
// its start, or one not measured, plays from its start.
func TestReelSoundStartsWhereThePreviewLifts(t *testing.T) {
	r := newReelRig(t, reelOpts{userIdle: true})
	r.mu.Lock()
	r.contours["A"] = liftContour(12*time.Second, 0.01, 30*time.Second, 0.1)
	r.contours["B"] = liftContour(0, 0, 30*time.Second, 0.1)
	r.mu.Unlock()
	if err := r.s.Start(t.Context(), "A"); err != nil {
		t.Fatal(err)
	}
	r.measured("A")
	r.play("A", "B")
	r.measured("B")
	r.play("B")
	r.play("C")
	eventually(t, "C heard", func() bool { return r.s.State().Playing == "C" })
	want := []string{fmt.Sprintf("A@%v", 12*time.Second-r.s.fadeIn), "B@0s", "C@0s"}
	if got := r.engine(0).started(); !slices.Equal(got, want) {
		t.Errorf("previews started %v, want %v", got, want)
	}
}

// A preview leaves its start only for a page-long stretch clearly louder
// than its opening, and then starts a fade-in before the lift into it,
// leaving a page of it to hear.
func TestReelLift(t *testing.T) {
	const page, lead = 9 * time.Second, time.Second
	for _, c := range []struct {
		name string
		c    playback.Contour
		lead time.Duration
		want time.Duration
	}{
		{"a quiet build, then the beat", liftContour(12*time.Second, 0.01, 30*time.Second, 0.1), lead, 11 * time.Second},
		{"the beat within the fade-in", liftContour(700*time.Millisecond, 0.01, 30*time.Second, 0.1), lead, 0},
		{"loud from its start", liftContour(0, 0, 30*time.Second, 0.1), lead, 0},
		{"a lift under 3 dB", liftContour(12*time.Second, 0.06, 30*time.Second, 0.1), lead, 0},
		{"silent", liftContour(0, 0, 30*time.Second, 0), lead, 0},
		{"no longer than a page", liftContour(4*time.Second, 0.01, page, 0.1), lead, 0},
		{"a lift too late for a whole page", liftContour(21500*time.Millisecond, 0.01, 30*time.Second, 0.1), 0, 21 * time.Second},
		{"unmeasured", playback.Contour{}, lead, 0},
	} {
		if got := reelLift(c.c, page, c.lead); got != c.want {
			t.Errorf("%s: starts at %v, want %v", c.name, got, c.want)
		}
	}
}

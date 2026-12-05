package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/playback"
)

// ReelSoundService is the Replay highlight reel's sound: each page plays the
// 30-second preview of a song that belongs to it, as Apple's reel does,
// fading in, and fades it out as its page ends. Apple's excerpt can open on
// a quiet build that outlasts a page, so each preview is measured while it
// is prepared (playback.Contourer) and starts where it lifts (reelLift);
// one not measured in time plays from its start.
//
// It plays through an engine of its own (Deps.ReelEngine): a second
// native.Engine in preview mode with its own playback host, made when a reel
// first needs it and closed when the reel closes (Stop) or at quit; its host
// also ends after a short idle while the reel stays open. That engine is
// never handed to the coordinator, so the user's queue, the player bar,
// MPRIS and the media keys, play activity to Apple, the listening history,
// scrobbles, add-ons and the Discord status never hear of a preview, in
// private mode or not: there is nothing to report and nothing to hide. It
// follows the user's volume and output device and nothing else of the
// player's (no equaliser, Sound Check or crossfade).
//
// The user's music: Start pauses it if it is playing (or, for a reel opened
// muted, the first unmute does): at most once a reel. Stop never resumes it.
// Whenever the user's own playback plays while the reel is open (the player
// bar, a media key, MPRIS), the reel falls silent and stays silent for that
// page; a later page sounds only if the user's music is not playing then,
// and pauses nothing. Two songs never play at once.
type ReelSoundService struct {
	o      *Env
	newEng func() playback.Engine // Deps.ReelEngine; nil: not available here
	log    *slog.Logger

	// Timing: ReelSoundLate, ReelSoundFadeIn, ReelSoundFadeOut and the
	// volume step of a fade. Tests shorten them.
	late, fadeIn, fadeOut, step time.Duration

	claimMu sync.Mutex // one pause of the user's music at a time

	mu     sync.Mutex
	closed bool // the app is quitting
	held   int  // update swaps holding the host (Env.OnHoldHost)
	eng    playback.Engine
	sess   *reelSession
	st     ReelSoundState // Open, Playing, Yielded and Error; the rest is filled in by state
	sent   *ReelSoundState
}

// reelSession is one open reel, from Start to Stop. Its worker (run) owns
// the engine's commands; the methods only change what the worker is asked
// for (the page, the mute) and wake it.
type reelSession struct {
	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{} // 1-buffered: something changed
	done   chan struct{} // the worker ended and the engine is closed

	// With ReelSoundService.mu held:
	stopping bool
	openers  int  // successful Starts not yet matched by a Stop
	fade     bool // fade out on stop (not at quit or for an update)
	claimed  bool // the user's music was paused for this reel (or wasn't playing)
	claiming bool // Start or an unmute is about to pause it: pages wait for that
	page     *reelPage
	fetches  map[string]*reelFetch
	ver      uint64 // counts changes that interrupt a fade

	// The worker's own:
	sounding string  // the song heard now
	level    float64 // the fade's position, 0 (silent) to 1
	full     float64 // the user's volume the level was last applied to
}

// reelPage is the reel's current page, as Play announced it.
type reelPage struct {
	song string
	at   time.Time // when the page asked
	// With ReelSoundService.mu held:
	try     time.Time // when the current try began: at, or an unmute's time
	resume  bool      // start at the page's elapsed time (an unmute), not at 0
	expired bool      // the page stays silent from now on

	settled    chan struct{}   // closed when the page sounds, is silent or is gone
	gone       chan struct{}   // closed when a later page or Stop replaced it
	ctx        context.Context // ended with gone
	cancel     context.CancelFunc
	settleOnce sync.Once
	goneOnce   sync.Once
}

func (p *reelPage) settle() { p.settleOnce.Do(func() { close(p.settled) }) }

// leave ends the page: a later one or Stop replaced it.
func (p *reelPage) leave() {
	p.goneOnce.Do(func() { close(p.gone); p.cancel() })
	p.settle()
}

// reelFetch is a preview being prepared (Engine.Preload): looked up,
// downloaded and its host started; then measured, for where it starts.
type reelFetch struct {
	done chan struct{}
	err  error
	// measured is closed once start is known: where the preview lifts
	// (reelLift). Until then it plays from its start.
	measured chan struct{}
	start    time.Duration
}

// errReelHeld: an update is replacing Sona's files, so no host may start.
var errReelHeld = errors.New("services: the reel's sound is held while Sona installs an update")

// ReelHostIdle is how long the reel's playback host lives with nothing
// playing while a reel is open (cmd/sona's engine factory uses it).
const ReelHostIdle = 30 * time.Second

// reelFadeStep is how often a fade sets the volume.
const reelFadeStep = 25 * time.Millisecond

// reelPrefetch is how many of Play's next songs are prepared: the engine
// keeps three prepared items, and while a page starts the old preview (still
// current, fading out), the page's song and the next one fill them.
const reelPrefetch = 1

func newReelSoundService(e *Env) *ReelSoundService {
	s := &ReelSoundService{
		o: e, newEng: e.ReelEngine, log: e.Logger.With("component", "reel sound"),
		late: ReelSoundLate, fadeIn: ReelSoundFadeIn, fadeOut: ReelSoundFadeOut, step: reelFadeStep,
	}
	if s.newEng == nil {
		return s
	}
	e.Settings.OnChange(func(prev, next config.Settings) {
		if prev.Replay.ReelMuted != next.Replay.ReelMuted {
			s.changed()
		}
		if prev.Audio.OutputDevice != next.Audio.OutputDevice {
			s.mu.Lock()
			eng := s.eng
			s.mu.Unlock()
			s.setDevice(eng, next.Audio.OutputDevice)
		}
	})
	e.OnHoldHost(s.hold)
	e.OnClose(s.shutdown)
	e.OnDiagnostics("Replay reel sound", s.bundle)
	return s
}

// State returns the reel's sound as the UI shows it. EventReelSound
// carries every change.
func (s *ReelSoundService) State() ReelSoundState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}

func (s *ReelSoundService) stateLocked() ReelSoundState {
	st := ReelSoundState{Muted: s.o.Settings.Get().Replay.ReelMuted}
	if s.newEng == nil {
		return st
	}
	st.Available, st.Open, st.Playing, st.Yielded, st.Error = true, s.st.Open, s.st.Playing, s.st.Yielded, s.st.Error
	return st
}

// emitLocked sends the state when it changed since the last one sent.
func (s *ReelSoundService) emitLocked() {
	st := s.stateLocked()
	if s.sent != nil && *s.sent == st {
		return
	}
	s.sent = &st
	if s.o.Emit != nil {
		s.o.Emit.Emit(EventReelSound, st)
	}
}

// Start opens the reel's sound when the reel opens. Unless the reel is
// muted it pauses the user's playback if it is playing (Stop never resumes
// it) and prepares the previews of prefetch: the first page's song, so it is
// ready when the page shows. A reel already open keeps its state and only
// prepares prefetch. Each Start that returns nil holds the reel open until
// one Stop; a Start that fails (ctx ended while it waited, or CodeUnsupported
// where the reel can't sound, ReelSoundState.Available) holds nothing and
// needs no Stop.
func (s *ReelSoundService) Start(ctx context.Context, prefetch ...string) error {
	if s.newEng == nil {
		return unsupported("the highlight reel's sound")
	}
	s.mu.Lock()
	for s.sess != nil && s.sess.stopping {
		done := s.sess.done
		s.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
		s.mu.Lock()
	}
	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return err
	}
	if s.closed {
		s.mu.Unlock()
		return errors.New("services: the reel's sound is closed: Sona is quitting")
	}
	ss := s.sess
	if ss == nil {
		ss = s.openLocked()
	}
	ss.openers++
	muted := s.o.Settings.Get().Replay.ReelMuted
	if !muted {
		for _, id := range prefetch {
			s.fetchLocked(ss, id)
		}
		ss.claiming = ss.claiming || !ss.claimed
	}
	s.mu.Unlock()
	if !muted {
		s.claim(ctx, ss)
	}
	if err := ctx.Err(); err != nil {
		// The opening was closed while it waited: it holds no reference.
		s.mu.Lock()
		ss.openers--
		last := ss.openers == 0
		s.mu.Unlock()
		if last {
			s.stop(false)
		}
		return err
	}
	return nil
}

// openLocked starts a session: its worker and its watch on the user's
// playback.
func (s *ReelSoundService) openLocked() *reelSession {
	ctx, cancel := context.WithCancel(context.Background())
	ss := &reelSession{ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1), done: make(chan struct{}), fetches: map[string]*reelFetch{}}
	s.sess = ss
	s.st = ReelSoundState{Open: true}
	s.emitLocked()
	s.o.Go("reel sound", func() { s.run(ss) })
	if s.o.Coord != nil {
		snaps, unsubscribe := s.o.Coord.Subscribe()
		s.o.Go("reel sound: user playback", func() {
			defer unsubscribe()
			playing, vol := false, -1.0
			for {
				select {
				case snap, ok := <-snaps:
					if !ok {
						return
					}
					p := snap.State == playback.StatePlaying || snap.State == playback.StateLoading
					if p != playing || snap.Volume != vol {
						playing, vol = p, snap.Volume
						s.mu.Lock()
						ss.ver++
						s.mu.Unlock()
					}
					ss.poke()
				case <-ss.ctx.Done():
					return
				}
			}
		})
	}
	return ss
}

func (ss *reelSession) poke() {
	select {
	case ss.wake <- struct{}{}:
	default:
	}
}

// changed tells the open reel's worker that what it plays may have changed.
func (s *ReelSoundService) changed() {
	s.mu.Lock()
	ss := s.sess
	if ss != nil {
		ss.ver++
	}
	s.emitLocked()
	s.mu.Unlock()
	if ss != nil {
		ss.poke()
	}
}

// claim pauses the user's playback, once a reel, if it is playing.
func (s *ReelSoundService) claim(ctx context.Context, ss *reelSession) {
	s.claimMu.Lock()
	defer s.claimMu.Unlock()
	s.mu.Lock()
	// A reel closed while this waited (ctx ended, or its session is stopping)
	// pauses nothing.
	done := ss.claimed || ss.stopping || ctx.Err() != nil
	if done {
		ss.claiming = false
	}
	s.mu.Unlock()
	if done {
		return
	}
	wasPlaying := false
	if playing, _ := s.user(); playing {
		wasPlaying = true
		// The pause may wait long for the coordinator (a track loading) and
		// must then run whole: a cancelled ctx would leave the engine paused
		// at the host but still Playing here.
		pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		err := s.o.Coord.Pause(pctx)
		cancel()
		if err != nil {
			s.log.Warn("pausing the user's playback for the reel", "err", err)
			wasPlaying = false
		}
	}
	s.mu.Lock()
	closed := ctx.Err() != nil || ss.stopping
	s.mu.Unlock()
	if wasPlaying && closed {
		// The reel closed while the pause waited for the coordinator, and it
		// never sounded: the user's music goes on.
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		if err := s.o.Coord.Resume(rctx); err != nil {
			s.log.Warn("resuming the user's playback after a closed reel", "err", err)
		}
		cancel()
	}
	s.mu.Lock()
	// A user's music given back is no claim: a later opening pauses it.
	ss.claimed, ss.claiming = !wasPlaying || !closed, false
	ss.ver++
	s.mu.Unlock()
	ss.poke()
}

// user is whether the user's own playback is playing (or loading to play),
// and its volume.
func (s *ReelSoundService) user() (playing bool, volume float64) {
	if s.o.Coord == nil {
		return false, s.o.Settings.Get().Volume
	}
	snap := s.o.Coord.Snapshot()
	return snap.State == playback.StatePlaying || snap.State == playback.StateLoading, snap.Volume
}

// Play says which song this page sounds: songID's preview (a catalog song
// ID; "" for a silent page) replaces what the last page played, and the
// previews of next, the songs of the pages that follow (the next one first;
// only that one is prepared), are prepared so they start the moment their page asks.
// A song that is already playing (a page that carries the last one on) goes
// on without a break. The preview starts only if it is ready within
// ReelSoundLate of this call; else the page stays silent, as it does for a
// song with no preview (a library upload, some catalogue songs), with no
// error. It returns once the page sounds or is known to be silent, or when
// a later Play or Stop replaces it, or ctx ends (that ends only the wait).
// Call it off the UI thread. It fails when the reel's sound isn't started
// (Start), with CodeUnsupported where it isn't available.
func (s *ReelSoundService) Play(ctx context.Context, songID string, next []string) error {
	if s.newEng == nil {
		return unsupported("the highlight reel's sound")
	}
	s.mu.Lock()
	ss := s.sess
	if ss == nil || ss.stopping {
		s.mu.Unlock()
		return errors.New("services: the reel's sound isn't started")
	}
	now := time.Now()
	pctx, pcancel := context.WithCancel(context.Background())
	p := &reelPage{song: songID, at: now, try: now, settled: make(chan struct{}), gone: make(chan struct{}), ctx: pctx, cancel: pcancel}
	if ss.page != nil {
		ss.page.leave()
	}
	ss.page = p
	ss.ver++
	if !s.o.Settings.Get().Replay.ReelMuted {
		if songID != "" {
			s.fetchLocked(ss, songID)
		}
		for _, id := range next[:min(len(next), reelPrefetch)] {
			s.fetchLocked(ss, id)
		}
	}
	s.mu.Unlock()
	ss.poke()
	select {
	case <-p.settled:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stop fades the reel's sound out and closes its player, ending its
// playback host, when the reel closes. The user's music stays paused. It
// returns once the host has ended, or when ctx ends (the close carries on).
// Each successful Start is matched by one Stop; the reel closes with the
// last. Stopping a reel that isn't open does nothing.
func (s *ReelSoundService) Stop(ctx context.Context) error {
	s.mu.Lock()
	if cur := s.sess; cur != nil && cur.openers > 1 {
		// Another opening still holds the session.
		cur.openers--
		s.mu.Unlock()
		return nil
	}
	if cur := s.sess; cur != nil {
		cur.openers = 0
	}
	s.mu.Unlock()
	ss := s.stop(true)
	if ss == nil {
		return nil
	}
	select {
	case <-ss.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// stop asks the open session's worker to end (fading out when fade) and
// returns the session, nil when none is open.
func (s *ReelSoundService) stop(fade bool) *reelSession {
	s.mu.Lock()
	ss := s.sess
	if ss == nil {
		s.mu.Unlock()
		return nil
	}
	if !ss.stopping {
		ss.stopping, ss.fade = true, fade
	} else if !fade {
		ss.fade = false
	}
	ss.ver++
	if ss.page != nil {
		ss.page.leave()
	}
	s.mu.Unlock()
	ss.poke()
	return ss
}

// SetMuted saves the reel's mute (config.Replay.ReelMuted; it holds for the
// next reels too). Muting fades the preview out; the reel's pages go on, and
// nothing plays while it is muted. Unmuting an open reel pauses the user's
// playback if this reel hasn't paused it yet (a reel opened muted), and
// sounds the current page's preview from where the page has got to, if it is
// ready within ReelSoundLate; else the next page sounds. It works where the
// reel can't sound too: the setting is only saved.
func (s *ReelSoundService) SetMuted(ctx context.Context, muted bool) error {
	if _, err := s.o.updateSettings(func(st *config.Settings) { st.Replay.ReelMuted = muted }); err != nil {
		return err
	}
	s.mu.Lock()
	ss := s.sess
	if ss == nil || ss.stopping {
		s.emitLocked()
		s.mu.Unlock()
		return nil
	}
	if p := ss.page; !muted && p != nil {
		p.try, p.resume, p.expired = time.Now(), true, false
		if p.song != "" {
			s.fetchLocked(ss, p.song)
		}
	}
	ss.ver++
	ss.claiming = ss.claiming || (!muted && !ss.claimed)
	s.emitLocked()
	s.mu.Unlock()
	if !muted {
		s.claim(ctx, ss)
	}
	ss.poke()
	return nil
}

// fetchLocked starts preparing song's preview unless it is under way or
// ready.
func (s *ReelSoundService) fetchLocked(ss *reelSession, song string) *reelFetch {
	if f := ss.fetches[song]; f != nil {
		return f
	}
	f := &reelFetch{done: make(chan struct{}), measured: make(chan struct{})}
	eng := s.engineLocked(ss)
	if eng == nil {
		f.err = errReelHeld
		close(f.done)
		return f
	}
	ss.fetches[song] = f
	s.o.Go("reel sound: prepare", func() {
		err := eng.Preload(ss.ctx, song)
		f.err = err
		close(f.done)
		if err == nil {
			f.start = s.lift(ss.ctx, eng, song)
			close(f.measured)
			return
		}
		if !errors.Is(err, applemusic.ErrNotPlayable) {
			// A later page may try again.
			s.mu.Lock()
			if ss.fetches[song] == f {
				delete(ss.fetches, song)
			}
			s.mu.Unlock()
		}
	})
	return f
}

// Where a preview starts (reelLift): it leaves its start only for a
// page-long stretch at least reelLiftGain louder than its opening, and
// then starts at the first stretch within reelLiftNear of the loudest,
// moved to the biggest rise in loudness from one reelLiftRise to the next.
const (
	reelLiftGain = 2.0  // power ratio: 3 dB
	reelLiftNear = 0.89 // power ratio: 0.5 dB
	reelLiftRise = time.Second
)

// lift is where song's preview starts: where it lifts (reelLift), when the
// engine measures previews (playback.Contourer); else at its start.
func (s *ReelSoundService) lift(ctx context.Context, eng playback.Engine, song string) time.Duration {
	m, ok := eng.(playback.Contourer)
	if !ok {
		return 0
	}
	c, err := m.Contour(ctx, song)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Debug("preview not measured; it plays from its start", "err", err)
		}
		return 0
	}
	return reelLift(c, ReelPage, s.fadeIn)
}

// reelLift is where a preview with contour c starts so that a page of span
// hears its best part: lead before the music lifts into its loudest
// span-long stretch, so a fade-in of lead ends on the lift, when that
// stretch is clearly louder than the opening (reelLiftGain); else 0. A
// preview no longer than span, or silent, starts at 0, and the start leaves
// span of it to hear.
func reelLift(c playback.Contour, span, lead time.Duration) time.Duration {
	if c.Step <= 0 {
		return 0
	}
	n, w, k := len(c.Power), int(span/c.Step), int(reelLiftRise/c.Step)
	if w < 1 || k < 1 || n <= w {
		return 0
	}
	sum := make([]float64, n+1) // sum[i]: the power of the first i steps
	for i, p := range c.Power {
		sum[i+1] = sum[i] + float64(p)
	}
	mean := func(a, b int) float64 { return (sum[b] - sum[a]) / float64(b-a) }
	last := n - w // the last start that leaves span to hear
	best := 0
	for s := 1; s <= last; s++ {
		if mean(s, s+w) > mean(best, best+w) {
			best = s
		}
	}
	loud := mean(best, best+w)
	if loud <= 0 || loud < reelLiftGain*mean(0, w) {
		return 0
	}
	first := 0
	for mean(first, first+w) < reelLiftNear*loud {
		first++
	}
	// The lift: the biggest rise from the second before to the second after.
	const floor = 1e-10 // -100 dBFS, so silence before a rise divides
	on, rise := first, 0.0
	for t := max(first-k, k); t <= min(best+k, n-k); t++ {
		if r := (mean(t, t+k) + floor) / (mean(t-k, t) + floor); r > rise {
			on, rise = t, r
		}
	}
	return min(max(time.Duration(on)*c.Step-lead, 0), time.Duration(last)*c.Step)
}

// engineLocked is the reel's engine, made on first use: nil while an update
// holds the host or the app is quitting.
func (s *ReelSoundService) engineLocked(ss *reelSession) playback.Engine {
	if s.eng != nil || s.held > 0 || s.closed || ss.stopping {
		return s.eng
	}
	eng := s.newEng()
	s.eng = eng
	s.setDevice(eng, s.o.Settings.Get().Audio.OutputDevice)
	events := eng.Events()
	s.o.Go("reel sound: engine events", func() {
		for {
			select {
			case _, ok := <-events:
				if !ok {
					return
				}
				ss.poke() // the preview may have played out
			case <-ss.ctx.Done():
				return
			}
		}
	})
	return eng
}

// setDevice sends the output device to eng, when it chooses one.
func (s *ReelSoundService) setDevice(eng playback.Engine, device string) {
	d, ok := eng.(interface {
		SetOutputDevice(ctx context.Context, device string) error
	})
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.SetOutputDevice(ctx, device); err != nil {
		s.log.Warn("reel sound: output device", "err", err)
	}
}

// engine is the reel's engine, nil when there is none now.
func (s *ReelSoundService) engine() playback.Engine {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.eng
}

// step results.
type reelStep int

const (
	reelIdle  reelStep = iota // wait for a change
	reelAgain                 // look again now
	reelExit                  // the session ended
)

// run is a session's worker: it brings what is heard in line with what is
// asked, one engine command at a time.
func (s *ReelSoundService) run(ss *reelSession) {
	defer close(ss.done)
	for {
		switch s.reconcile(ss) {
		case reelExit:
			return
		case reelAgain:
			continue
		}
		<-ss.wake
	}
}

// reconcile takes one step towards what is asked.
func (s *ReelSoundService) reconcile(ss *reelSession) reelStep {
	s.mu.Lock()
	if ss.stopping {
		s.mu.Unlock()
		s.finish(ss)
		return reelExit
	}
	ver, p, claimed, held := ss.ver, ss.page, ss.claimed, s.held > 0
	if ss.claiming {
		// The user's music is being paused: the page waits for that.
		s.mu.Unlock()
		return reelIdle
	}
	s.mu.Unlock()
	muted := s.o.Settings.Get().Replay.ReelMuted
	playing, vol := s.user()

	eng := s.engine()
	if ss.sounding != "" {
		st := playback.Status{}
		if eng != nil {
			st = eng.Status()
		}
		if eng == nil || st.ItemID != ss.sounding || (st.State != playback.StatePlaying && st.State != playback.StateLoading) {
			// Played out, or the engine went (an update's hold).
			s.mu.Lock()
			if p != nil && p.song == ss.sounding {
				p.expired = true
			}
			s.mu.Unlock()
			s.silent(ss, eng, false)
		}
	}

	target := ""
	if p != nil && !muted && claimed && !held {
		s.mu.Lock()
		if playing && !p.expired {
			// The user's own playback started: it wins this page.
			p.expired = true
			s.st.Yielded = true
			s.emitLocked()
		}
		if !p.expired {
			target = p.song
		}
		s.mu.Unlock()
	}
	if ss.sounding != "" && ss.sounding != target {
		s.silent(ss, eng, true)
	}
	if p == nil || target == "" {
		if p != nil {
			p.settle()
		}
		return reelIdle
	}
	if ss.sounding == target {
		p.settle()
		if ss.level < 1 {
			if s.ramp(ss, eng, vol, 1, time.Duration(float64(s.fadeIn)*(1-ss.level)), ver) {
				return reelAgain
			}
		}
		if ss.full != vol {
			s.setLevel(ss, eng, vol, ss.level)
		}
		return reelIdle
	}
	return s.attempt(ss, p)
}

// attempt starts p's preview once it is ready, if that is in time.
func (s *ReelSoundService) attempt(ss *reelSession, p *reelPage) reelStep {
	s.mu.Lock()
	f := s.fetchLocked(ss, p.song)
	deadline, resume := p.try.Add(s.late), p.resume
	s.mu.Unlock()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-f.done:
	case <-timer.C:
		s.log.Debug("preview not ready in time; the page stays silent")
		s.expire(p)
		return reelIdle
	case <-p.gone:
		return reelAgain
	case <-ss.wake:
		return reelAgain // look again: the deadline holds
	}
	if err := f.err; err != nil {
		s.preloadFailed(err, errors.Is(err, errReelHeld))
		s.expire(p)
		return reelIdle
	}
	eng := s.engine()
	if eng == nil {
		s.expire(p)
		return reelIdle
	}
	var start time.Duration
	select {
	case <-f.measured:
		start = f.start
	default: // not measured yet: the page doesn't wait for it
	}
	if resume {
		start += time.Since(p.at)
	}
	ctx, cancel := context.WithCancel(ss.ctx)
	defer cancel()
	defer context.AfterFunc(p.ctx, cancel)()
	// The engine keeps few prepared songs and may have dropped this one since
	// it was fetched: prepare it again (instant while it is held) within the
	// page's time, so Play never downloads it unbounded.
	pctx, pcancel := context.WithDeadline(ctx, deadline)
	err := eng.Preload(pctx, p.song)
	late := pctx.Err() != nil && errors.Is(err, context.DeadlineExceeded)
	pcancel()
	select {
	case <-p.gone:
		return reelAgain
	default:
	}
	if late {
		s.log.Debug("preview not ready in time; the page stays silent")
		s.expire(p)
		return reelIdle
	}
	if err != nil {
		s.preloadFailed(err, false)
		s.expire(p)
		return reelIdle
	}
	vctx, vcancel := context.WithTimeout(ctx, 5*time.Second)
	_ = eng.SetVolume(vctx, 0)
	vcancel()
	ss.level = 0
	err = eng.Play(ctx, p.song, start)
	select {
	case <-p.gone:
		// Replaced while it started: silence what may have begun.
		s.stopEngine(eng)
		return reelAgain
	default:
	}
	if err != nil {
		if !errors.Is(err, applemusic.ErrNotPlayable) && !errors.Is(err, context.Canceled) && !s.isHeld() {
			s.log.Warn("reel preview did not play", "err", err)
			s.o.Report(err)
			s.setError(CodeOf(err))
		}
		s.stopEngine(eng)
		s.expire(p)
		return reelIdle
	}
	ss.sounding = p.song
	s.mu.Lock()
	s.st.Playing, s.st.Error = p.song, ""
	s.emitLocked()
	s.mu.Unlock()
	p.settle()
	return reelAgain // fades in
}

// preloadFailed reports a failed preparation of a preview: to auth triage
// and as the sound's error, unless it is no failure (no preview, a held
// host, a cancel).
func (s *ReelSoundService) preloadFailed(err error, held bool) {
	if errors.Is(err, applemusic.ErrNotPlayable) || held || errors.Is(err, context.Canceled) || s.isHeld() {
		return
	}
	s.log.Warn("reel preview not prepared", "err", err)
	s.o.Report(err)
	s.setError(CodeOf(err))
}

// expire leaves p silent from now on.
func (s *ReelSoundService) expire(p *reelPage) {
	s.mu.Lock()
	p.expired = true
	s.mu.Unlock()
	p.settle()
}

func (s *ReelSoundService) setError(code ErrorCode) {
	s.mu.Lock()
	s.st.Error = code
	s.emitLocked()
	s.mu.Unlock()
}

func (s *ReelSoundService) isHeld() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held > 0
}

// silent ends what is heard: faded out when fade, then stopped.
func (s *ReelSoundService) silent(ss *reelSession, eng playback.Engine, fade bool) {
	if eng != nil {
		if fade && ss.level > 0 {
			s.ramp(ss, eng, ss.full, 0, time.Duration(float64(s.fadeOut)*ss.level), 0)
		}
		s.stopEngine(eng)
	}
	ss.sounding, ss.level = "", 0
	s.mu.Lock()
	s.st.Playing = ""
	s.emitLocked()
	s.mu.Unlock()
}

func (s *ReelSoundService) stopEngine(eng playback.Engine) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := eng.Stop(ctx); err != nil {
		s.log.Debug("reel sound: stop", "err", err)
	}
}

// ramp moves the level to to over d, a step at a time, at the user's volume
// vol. With ver > 0 it stops early, reporting true, when the session changes
// meanwhile.
func (s *ReelSoundService) ramp(ss *reelSession, eng playback.Engine, vol, to float64, d time.Duration, ver uint64) (interrupted bool) {
	from := ss.level
	steps := max(int(d/s.step), 1)
	for i := 1; i < steps; i++ {
		s.setLevel(ss, eng, vol, from+(to-from)*float64(i)/float64(steps))
		time.Sleep(s.step)
		if ver > 0 {
			s.mu.Lock()
			moved := ss.ver != ver
			s.mu.Unlock()
			if moved {
				return true
			}
		}
	}
	s.setLevel(ss, eng, vol, to)
	return false
}

// setLevel sets the engine to level (0 to 1) of the user's volume vol.
func (s *ReelSoundService) setLevel(ss *reelSession, eng playback.Engine, vol, level float64) {
	ss.level, ss.full = level, vol
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = eng.SetVolume(ctx, vol*level)
}

// finish ends a session: the sound fades out (unless quitting or held),
// the engine and its host close, and the session's goroutines end.
func (s *ReelSoundService) finish(ss *reelSession) {
	s.mu.Lock()
	fade := ss.fade
	s.mu.Unlock()
	eng := s.engine()
	if ss.sounding != "" {
		s.silent(ss, eng, fade)
	}
	s.mu.Lock()
	if s.sess == ss {
		eng = s.eng
		s.eng = nil
	} else {
		eng = nil
	}
	s.mu.Unlock()
	ss.cancel()
	if eng != nil {
		if err := eng.Close(); err != nil {
			s.log.Warn("reel sound: close", "err", err)
		}
	}
	s.mu.Lock()
	if s.sess == ss {
		s.sess = nil
		s.st = ReelSoundState{}
		s.emitLocked()
	}
	s.mu.Unlock()
}

// hold is Env.OnHoldHost: it closes the reel's engine, ending its host, and
// starts none until release. An open reel stays open and silent; the next
// page after release sounds again.
func (s *ReelSoundService) hold(context.Context) (release func()) {
	s.mu.Lock()
	s.held++
	eng := s.eng
	s.eng = nil
	ss := s.sess
	if ss != nil {
		ss.ver++
		clear(ss.fetches)
	}
	s.mu.Unlock()
	if eng != nil {
		s.log.Info("ending the reel's playback host: Sona is replacing its files")
		if err := eng.Close(); err != nil {
			s.log.Warn("reel sound: close for the update", "err", err)
		}
	}
	if ss != nil {
		ss.poke()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.held--
			s.mu.Unlock()
		})
	}
}

// shutdown closes the reel's sound at quit, without a fade.
func (s *ReelSoundService) shutdown() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	ss := s.stop(false)
	if ss == nil {
		return
	}
	select {
	case <-ss.done:
	case <-time.After(5 * time.Second):
		s.log.Warn("reel sound: still closing at quit")
	}
}

// reelBundle is the reel's sound in the bug-report bundle: no song IDs.
type reelBundle struct {
	Available bool      `json:"available"`
	Open      bool      `json:"open"`
	Muted     bool      `json:"muted"`
	Sounding  bool      `json:"sounding"`
	Yielded   bool      `json:"yielded"`
	Engine    bool      `json:"engine"` // the reel's engine exists (its host may have ended while idle)
	Error     ErrorCode `json:"error,omitempty"`
}

func (s *ReelSoundService) bundle() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.stateLocked()
	return reelBundle{
		Available: st.Available, Open: st.Open, Muted: st.Muted, Sounding: st.Playing != "",
		Yielded: st.Yielded, Engine: s.eng != nil, Error: st.Error,
	}
}

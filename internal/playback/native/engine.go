//go:build linux || (cgo && (darwin || windows))

// Package native is Sona's CDM host playback engine, the Linux
// implementation of playback.Engine. The parent process (this package)
// does all networking: webPlayback metadata, the Widevine service
// certificate, licences, HLS playlists and encrypted segments. A cdmhost
// child process holds the Widevine CDM, decrypts, and plays the audio
// through GStreamer. The child is started on first use, shut down after an
// idle period, and restarted transparently after a crash. Music videos
// play the same way, their pictures decoded in the child and shown on a
// video.Surface (video.go). In preview mode (Options.Preview, preview.go)
// every song plays as its 30-second preview through a child that loads
// no CDM.
package native

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/broadcast"
	"github.com/coredev-uk/sona-go/internal/playback/cdmhost"
	"github.com/coredev-uk/sona-go/internal/playback/equalizer"
	"github.com/coredev-uk/sona-go/internal/playback/gst"
	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/playback/video"
	"github.com/coredev-uk/sona-go/internal/playback/widevine"
	"github.com/coredev-uk/sona-go/internal/tunein"
)

// CDMSource names the Widevine CDM library each new playback host loads,
// and hears how loading it went (internal/playback/cdm.Manager).
type CDMSource interface {
	// Library returns the library to load now, or an error wrapping
	// playback.ErrNoCDM when none is ready. It may wait, within ctx, for
	// an install moments from finishing.
	Library(ctx context.Context) (string, error)
	// ReportInit reports a host's start with lib: err nil when the CDM
	// loaded, else the CDM's failure (cdmhost.ErrCDMLoad, or the host
	// dying while loading it). Other start failures are not reported.
	ReportInit(lib string, err error)
}

// CDMPath is a fixed CDM library (playspike's -cdm, tests).
type CDMPath string

// Library returns the path.
func (p CDMPath) Library(context.Context) (string, error) { return string(p), nil }

// ReportInit does nothing: there is nothing else to fall back to.
func (CDMPath) ReportInit(string, error) {}

// Options configures an Engine.
type Options struct {
	// Client makes every Apple request (webPlayback, certificate, licence).
	Client *applemusic.Client
	// HTTP fetches playlists and segments from Apple's CDN, which needs no
	// credentials. Nil uses a client with sane timeouts.
	HTTP *http.Client
	// CDM names the Widevine CDM each host loads (required unless
	// Preview).
	CDM    CDMSource
	Logger *slog.Logger
	// IdleTimeout ends the host process after this long idle, paused or
	// ended. Zero means 5 minutes; negative never.
	IdleTimeout time.Duration
	// ReadAhead is how many segments are fetched ahead of the one being
	// fed. Zero means 2.
	ReadAhead int
	// Quality is the AAC bitrate of the Widevine flavor to play; zero
	// means 256 kbps. SetQuality changes it for later items.
	Quality applemusic.Quality
	// Preview plays every song as Apple's 30-second preview (preview.go):
	// no CDM, no licence and no Music User Token, only the developer
	// token. Tests, CI and smoke runs use it (SONA_PREVIEW=1, playspike
	// -preview).
	Preview bool
	// Storefront returns the catalog storefront previews are looked up
	// in (required with Preview).
	Storefront func() string
	// Video is where music video pictures are shown (playback.VideoID
	// items); nil plays no videos (Capabilities.Video is false).
	Video *video.Surface
	// Levels is where the band loudness of what plays goes, for the UI's
	// now-playing bars (internal/playback/levels): set, the host measures
	// the audio it plays and the engine keeps the latest of it here, in
	// memory; nil: nothing is measured.
	Levels *levels.Holder
	// Sink overrides the GStreamer output sink of every host ("fakesink"
	// on a computer with no audio device: CI, playspike -sink); empty
	// picks the platform's.
	Sink string
}

// Defaults for Options.
const (
	DefaultIdleTimeout = 5 * time.Minute
	defaultReadAhead   = 2
	maxCached          = 3                // prepared items kept (current + preloads)
	maxRestarts        = 3                // host crashes tolerated …
	restartWindow      = 2 * time.Minute  // … within this window
	startTimeout       = 20 * time.Second // Play/Resume wait for first audio
	slowStart          = 5 * time.Second  // a start this slow is logged with the stage it spent it in
)

// host is the part of *cdmhost.Host the engine uses.
type host interface {
	Info() cdmhost.Info
	Events() <-chan cdmhost.Event
	Done() <-chan struct{}
	Err() error
	SetServerCertificate(ctx context.Context, cert []byte) error
	CreateSession(ctx context.Context, kid []byte) (string, []byte, error)
	UpdateSession(ctx context.Context, session string, license []byte) error
	CloseSession(ctx context.Context, session string) error
	Load(ctx context.Context, track uint64, m cdmhost.Media, start time.Duration) error
	Next(ctx context.Context, track uint64, m cdmhost.Media, fade time.Duration) error
	Feed(ctx context.Context, track uint64, fragment []byte) error
	FeedStream(ctx context.Context, track uint64, f cdmhost.StreamFragment) error
	EndOfTrack(ctx context.Context, track uint64) error
	Play(ctx context.Context) error
	Pause(ctx context.Context) (time.Duration, bool, error)
	Stop(ctx context.Context, track uint64) error
	SetVolume(ctx context.Context, v float64) error
	SetEqualizer(ctx context.Context, eq equalizer.Curve) error
	SetOutputDevice(ctx context.Context, device string) error
	LoadFile(ctx context.Context, track uint64, size int64, start time.Duration, gain float64) error
	SetTrackGain(ctx context.Context, on bool) error
	FeedFile(ctx context.Context, track uint64, offset int64, data []byte) error
	EndOfFile(ctx context.Context, track uint64) error
	Contour(ctx context.Context, data []byte, span time.Duration) ([]float32, error)
	Close() error
	LoadVideo(ctx context.Context, track uint64, m cdmhost.VideoMedia, start time.Duration) error
	FeedVideo(ctx context.Context, track uint64, fragment []byte) error
	EndOfVideo(ctx context.Context, track uint64) error
}

// Engine implements playback.Engine with the Widevine CDM host.
type Engine struct {
	api  *applemusic.Client
	http *http.Client
	// streamHTTP fetches broadcasters' streams: no overall timeout (a
	// stream lasts for hours) and no dialling of loopback, private or
	// link-local addresses (broadcast.NewClient). Tests that serve a
	// stream from httptest replace it.
	streamHTTP *http.Client
	// tuneIn reads TuneIn's station profiles; tuneInID names the station
	// an asset URL plays there ("" for a station TuneIn does not serve).
	// Tests replace both.
	tuneIn   *tunein.Client
	tuneInID func(assetURL string) string
	// arts remembers the catalog artwork found for on-air songs.
	arts      onAirArts
	log       *slog.Logger
	idle      time.Duration
	readAhead int
	spawn     func(ctx context.Context, lib string) (host, error)
	cdm       CDMSource
	preview   bool          // Options.Preview
	sink      string        // Options.Sink
	sf        func() string // Options.Storefront
	// probe is cdmhost.Probe (Diagnose).
	probe func(ctx context.Context, o cdmhost.Options) (cdmhost.Info, error)
	// surface shows music video pictures; vtok is the track whose
	// pictures it takes (0: none), read by the host's reading goroutine.
	surface *video.Surface
	vtok    atomic.Uint64
	// levels holds the band loudness the host sends; nil: none asked for.
	levels *levels.Holder

	spawnMu sync.Mutex // serialises host starts
	ctl     sync.Mutex // orders control calls to the host (never held across network I/O)

	certMu  sync.Mutex
	cert    []byte // Widevine service certificate, cached for the process
	certURL string
	certGen int // host generation the certificate was installed on

	assetMu sync.Mutex
	assets  map[string]*songAssets // catalogue songs' enhancedHls masters by ID (spatial.go)

	// outputKind reads what the output is (gst.OutputKind: device
	// metadata, nothing of the audio); outPoll is how often it is read
	// while Spatial Audio is Automatic. Tests replace both.
	outputKind func(device string) (playback.OutputKind, error)
	outPoll    time.Duration

	mu         sync.Mutex
	closed     bool
	st         playback.Status
	quality    applemusic.Quality   // flavor for items prepared from now on
	eq         equalizer.Curve      // applied to every host
	device     string               // output device for every host (SetOutputDevice); "" = default
	soundCheck bool                 // apply items' Sound Check gain
	spatial    playback.SpatialMode // Spatial Audio setting (SetSpatial)
	outKind    playback.OutputKind  // what the output is, last read (spatial.go); only read in SpatialAutomatic
	outAt      time.Time            // when outKind was last read
	polling    bool                 // pollOutput is running
	mixGen     int                  // counts changes of the mix wanted, for switchMix
	mixMu      sync.Mutex           // one switchMix at a time (spatial.go)
	h          host
	hostGen    int
	track      uint64        // last track generation handed to the host
	next       playback.Next // armed to follow cur seamlessly
	// warm is the item Preload last prepared and the item that was playing
	// then: the armed next one is prepared at once, not when the current is
	// fed (next.go).
	warm struct {
		it *item
		id string
	}
	crossfade time.Duration // into an armed next that is not Gapless
	cur       *item
	cache     map[string]*media
	sessions  map[string]*media // CDM session → media, for renewals
	idleT     *time.Timer
	restarts  []time.Time
	held      int // HoldHost calls not yet released
	events    chan playback.Event

	retry  []time.Duration // waits between fetch attempts
	bg     context.Context // background work (prefetches); cancelled by Close
	stopBG context.CancelFunc
}

var (
	_ playback.Engine     = (*Engine)(nil)
	_ playback.HostHolder = (*Engine)(nil)
)

// New returns an idle Engine. No process starts until Play or Preload.
func New(o Options) *Engine {
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	hc := o.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	idle := o.IdleTimeout
	if idle == 0 {
		idle = DefaultIdleTimeout
	}
	ra := o.ReadAhead
	if ra <= 0 {
		ra = defaultReadAhead
	}
	q := o.Quality
	if q == 0 {
		q = applemusic.Quality256
	}
	e := &Engine{
		api:        o.Client,
		http:       hc,
		streamHTTP: broadcast.NewClient(),
		tuneIn:     &tunein.Client{HTTP: hc, UserAgent: "Sona"},
		tuneInID:   tunein.StationID,
		log:        log.With("component", "playback"),
		idle:       idle,
		readAhead:  ra,
		quality:    q,
		st:         playback.Status{State: playback.StateIdle, Volume: 1, UpdatedAt: time.Now()},
		cache:      map[string]*media{},
		sessions:   map[string]*media{},
		events:     make(chan playback.Event, 32),
		retry:      retryDelays,
		probe:      cdmhost.Probe,
		cdm:        o.CDM,
		preview:    o.Preview,
		sink:       o.Sink,
		sf:         o.Storefront,
		surface:    o.Video,
		levels:     o.Levels,
		spatial:    playback.SpatialOff,
		outputKind: gst.OutputKind,
		outPoll:    outputPollInterval,
	}
	e.bg, e.stopBG = context.WithCancel(context.Background())
	e.spawn = func(ctx context.Context, lib string) (host, error) {
		e.mu.Lock()
		eq, dev := e.eq, e.device
		e.mu.Unlock()
		return cdmhost.Start(ctx, e.hostOptions(lib, log, eq, dev))
	}
	return e
}

// item is the current item.
type item struct {
	id       string
	tok      uint64 // track generation; changes on seek and host restarts
	m        *media
	wantPlay bool
	loaded   bool // the host has this item loaded
	fed      bool // every segment of tok was handed to the host
	// pending is the armed next item, being prepared for or queued in the
	// host to follow this one (next.go).
	pending *item
	// For a pending item (next.go): ctx is its preparation's; ready says m
	// is prepared and queuing that its Host.Next has started.
	ctx            context.Context
	ready, queuing bool
	cancel         context.CancelFunc
	waiters        []chan error // Play/Resume calls waiting for tok to start, fail or pause
}

// waiter registers a wait for the item's next start; with mu held.
func (it *item) waiter() chan error {
	ch := make(chan error, 1)
	it.waiters = append(it.waiters, ch)
	return ch
}

// signal wakes every waiter; with mu held.
func (it *item) signal(err error) {
	for _, ch := range it.waiters {
		ch <- err
	}
	it.waiters = nil
}

// Host reports the running host process, if any.
func (e *Engine) Host() (cdmhost.Info, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.h == nil {
		return cdmhost.Info{}, false
	}
	return e.h.Info(), true
}

// SetQuality sets the AAC bitrate for the items played from now on. The
// playing item keeps its stream; prepared items of the other bitrate are
// prepared again when they are played.
func (e *Engine) SetQuality(q applemusic.Quality) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.quality = q
}

// Status returns the cached snapshot; it never blocks on the host.
func (e *Engine) Status() playback.Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st
}

// Events delivers state changes until Close.
func (e *Engine) Events() <-chan playback.Event { return e.events }

// emit sends the current status; with mu held. A full channel drops its
// oldest event so the latest is never lost.
func (e *Engine) emit(kind playback.EventKind) {
	if e.closed {
		return
	}
	playback.SendLatest(e.events, playback.Event{Kind: kind, Status: e.st})
}

// setState updates the snapshot and emits; with mu held.
func (e *Engine) setState(s playback.State, pos time.Duration, at time.Time) {
	e.st.State, e.st.Position, e.st.UpdatedAt = s, pos, at
	if s != playback.StateError {
		e.st.Err = ""
	}
	e.emit(playback.EventState)
}

var errClosed = errors.New("native: engine closed")

// ErrHostHeld is what a command that needs a host gets while HoldHost is in
// force: Sona is replacing its own files.
var ErrHostHeld = errors.New("native: playback is paused while Sona installs an update")

// holdWait bounds how long HoldHost waits for the probe children (the audio
// stack's preparation, Diagnostics' probe) that may still hold the install's
// files after the playback host has gone.
const holdWait = 10 * time.Second

// Play loads id and plays it from start, replacing the current item. It
// returns once audio is playing (or the item was paused meanwhile). Errors
// from Apple wrap applemusic.ErrUnauthorized for 401/403.
func (e *Engine) Play(ctx context.Context, id string, start time.Duration) error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errClosed
	}
	e.clearVideo()
	e.replaceCurrent()
	it := &item{id: id, wantPlay: true}
	e.track++
	it.tok = e.track
	e.levels.Name(it.tok, it.id)
	e.cur = it
	e.stopIdle()
	e.st = playback.Status{State: playback.StateLoading, ItemID: id, Position: max(start, 0), Volume: e.st.Volume, UpdatedAt: time.Now(), Preview: e.preview}
	if m := e.cache[id]; m != nil && m.done() && m.err == nil {
		e.st.Duration, e.st.Spatial, e.st.SpatialMiss = m.duration, m.spatial != nil && !e.outdated(m), e.missOf(m)
	}
	e.emit(playback.EventItem)
	e.mu.Unlock()
	return e.start(ctx, it, max(start, 0))
}

// replaceCurrent stops feeding the current item; with mu held.
func (e *Engine) replaceCurrent() {
	e.next = playback.Next{}
	if e.cur != nil {
		e.dropPendingLocked(e.cur, false)
		if e.cur.cancel != nil {
			e.cur.cancel()
		}
		e.cur.signal(context.Canceled)
		e.cur = nil
	}
}

// start prepares it (in parallel with starting the host), loads it at pos
// and, unless paused meanwhile, plays and waits for first audio. When ctx
// ends first, it is parked paused (giveUp).
func (e *Engine) start(ctx context.Context, it *item, pos time.Duration) (err error) {
	t0 := time.Now()
	stage := "prepare" // playback info, host and licence
	defer func() {
		if took := time.Since(t0); took >= slowStart {
			e.log.Warn("slow start", "id", it.id, "stage", stage, "took", took, "err", err)
		}
	}()
	type hostResult struct {
		h   host
		gen int
		err error
	}
	hc := make(chan hostResult, 1)
	go func() {
		h, gen, err := e.ensureHost(ctx)
		hc <- hostResult{h, gen, err}
	}()
	e.prefetchCert()
	m, err := e.media(ctx, it.id, false)
	if err == nil && m.pl != nil {
		// The first segment downloads while the licence is negotiated.
		e.prefetch(m, m.startSegment(pos))
	}
	hr := <-hc
	if err == nil {
		err = hr.err
	}
	if err == nil {
		err = e.license(ctx, m, hr.h, hr.gen)
	}
	if err != nil {
		if ctx.Err() != nil {
			e.giveUp(it)
		}
		return e.fail(it, err)
	}
	prepared := time.Since(t0)
	stage = "load"

	e.mu.Lock()
	if e.cur != it {
		e.mu.Unlock()
		return fmt.Errorf("native: %s superseded: %w", it.id, context.Canceled)
	}
	it.m = m
	tok := it.tok
	e.dropPendingLocked(it, false) // a (re)load drops what the host had queued
	it.fed = false
	e.st.Duration, e.st.Spatial, e.st.SpatialMiss = m.duration, m.spatial != nil, e.missOf(m)
	if m.duration > 0 && pos > m.duration {
		pos = m.duration
	}
	feedCtx, cancel := context.WithCancel(context.Background())
	if it.cancel != nil {
		it.cancel()
	}
	it.cancel = cancel
	var wait chan error
	if it.wantPlay {
		wait = it.waiter()
	}
	e.mu.Unlock()

	e.ctl.Lock()
	err = e.load(ctx, hr.h, tok, m, pos)
	e.mu.Lock()
	current := e.cur == it && it.tok == tok
	if err == nil && current {
		it.loaded = true
	}
	play := it.wantPlay
	e.mu.Unlock()
	if err == nil && current {
		e.startFeed(feedCtx, it, tok, hr.h, hr.gen, m, pos)
		if play {
			err = hr.h.Play(ctx)
		}
	}
	e.ctl.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			e.giveUp(it)
		}
		return e.fail(it, err)
	}
	if !current {
		return fmt.Errorf("native: %s superseded: %w", it.id, context.Canceled)
	}
	if !play {
		return nil
	}
	stage = "first audio"
	select {
	case err := <-wait:
		if err != nil {
			return err
		}
		e.log.Debug("playing", "id", it.id, "at", pos, "prepare", prepared, "first_audio", time.Since(t0))
		return nil
	case <-ctx.Done():
		e.giveUp(it)
		return ctx.Err()
	case <-time.After(startTimeout):
		return e.fail(it, errors.New("native: no audio within "+startTimeout.String()))
	}
}

// giveUp parks it paused after its caller stopped waiting for it to start
// (its context ended), so Resume can pick it up again. The host may have
// been told to play it already, so it is paused there too: nothing else
// would stop that audio once it arrives.
func (e *Engine) giveUp(it *item) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.pause(ctx, it); err != nil {
		e.log.Debug("pause abandoned start", "id", it.id, "err", err)
	}
}

// fail records err for it (if still current) and returns it.
func (e *Engine) fail(it *item, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != it {
		if e.cur != nil && e.cur.pending == it {
			// The next item could not be prepared or fed: the current one
			// ends as usual and the coordinator starts it the slow way.
			e.log.Warn("next item not queued", "id", it.id, "err", err)
			e.dropPendingLocked(e.cur, true)
		}
		return err
	}
	if it.cancel != nil {
		it.cancel()
	}
	now := time.Now()
	e.st.State, e.st.Position, e.st.UpdatedAt, e.st.Err = playback.StateError, e.st.PositionAt(now), now, err.Error()
	e.emit(playback.EventError)
	if errors.Is(err, applemusic.ErrUnauthorized) {
		e.emit(playback.EventAuth)
	}
	it.signal(err)
	e.armIdle()
	e.log.Warn("playback failed", "id", it.id, "err", err)
	return err
}

// feedFailed records err for it, unless the feed was cancelled or the
// host went away (stale or exited), which are not item failures.
func (e *Engine) feedFailed(ctx context.Context, it *item, err error) {
	if ctx.Err() == nil && !errors.Is(err, cdmhost.ErrStale) && !errors.Is(err, cdmhost.ErrExited) {
		_ = e.fail(it, err)
	}
}

// Preload prepares id: playback info, playlist, init segment, first
// segment and licence. It never touches the current item.
func (e *Engine) Preload(ctx context.Context, id string) error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errClosed
	}
	e.mu.Unlock()
	e.prefetchCert()
	m, err := e.media(ctx, id, true)
	if err == nil {
		var h host
		var gen int
		if h, gen, err = e.ensureHost(ctx); err == nil {
			err = e.license(ctx, m, h, gen)
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if err != nil && errors.Is(err, applemusic.ErrUnauthorized) {
		e.emit(playback.EventAuth)
	}
	e.armIdle()
	if err != nil {
		return fmt.Errorf("native: preload %s: %w", id, err)
	}
	e.warm.it, e.warm.id = e.cur, id
	e.armLocked() // when it is the armed next item, prepare it before the current one is fed
	return nil
}

// Pause pauses the current item; the position is exact at UpdatedAt.
func (e *Engine) Pause(ctx context.Context) error { return e.pause(ctx, nil) }

// pause pauses only, or the current item when only is nil; an item that
// is no longer current is left alone.
func (e *Engine) pause(ctx context.Context, only *item) error {
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	it, h := e.cur, e.h
	if it == nil || !it.wantPlay || (only != nil && it != only) {
		e.mu.Unlock()
		return nil
	}
	it.wantPlay = false
	loaded := it.loaded && h != nil
	e.mu.Unlock()

	pos, ok := time.Duration(0), false
	if loaded {
		var err error
		if pos, ok, err = h.Pause(ctx); err != nil && !errors.Is(err, cdmhost.ErrExited) {
			return err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cur != it {
		return nil
	}
	now := time.Now()
	if !ok {
		pos = e.st.PositionAt(now)
	}
	if e.st.State != playback.StateEnded && e.st.State != playback.StateError {
		e.setState(playback.StatePaused, pos, now)
	}
	if it.m != nil && it.m.broadcast != nil {
		// A broadcast is not held while paused: Resume joins it live
		// again (restart), as a radio does.
		if it.cancel != nil {
			it.cancel()
		}
		it.loaded = false
	}
	it.signal(nil)
	e.armIdle()
	return nil
}

// Resume continues the current item, restarting the host first if it was
// shut down while idle.
func (e *Engine) Resume(ctx context.Context) error {
	e.mu.Lock()
	it, h := e.cur, e.h
	if it == nil {
		e.mu.Unlock()
		return errors.New("native: nothing to resume")
	}
	if it.wantPlay && e.st.State != playback.StateEnded {
		e.mu.Unlock()
		return nil
	}
	if e.st.State == playback.StateEnded || e.st.State == playback.StateError {
		// Replay from the start / retry, like a fresh Play of the item.
		pos := time.Duration(0)
		if e.st.State == playback.StateError {
			pos = e.st.Position
		}
		e.mu.Unlock()
		return e.Play(ctx, it.id, pos)
	}
	it.wantPlay = true
	e.stopIdle()
	if h == nil || !it.loaded {
		return e.restart(ctx, it)
	}
	wait := it.waiter()
	e.mu.Unlock()

	e.ctl.Lock()
	err := h.Play(ctx)
	e.ctl.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			e.giveUp(it)
		}
		return e.fail(it, err)
	}
	select {
	case err := <-wait:
		return err
	case <-ctx.Done():
		e.giveUp(it)
		return ctx.Err()
	case <-time.After(startTimeout):
		return e.fail(it, errors.New("native: no audio within "+startTimeout.String()))
	}
}

// restart reloads it at its last position on a (new) host; with mu held,
// released before returning.
func (e *Engine) restart(ctx context.Context, it *item) error {
	pos := e.st.PositionAt(time.Now())
	e.track++
	it.tok, it.loaded = e.track, false
	e.levels.Name(it.tok, it.id)
	if it.wantPlay {
		e.st.State, e.st.UpdatedAt = playback.StateLoading, time.Now()
		e.st.Position = pos
		e.emit(playback.EventState)
	}
	e.mu.Unlock()
	return e.start(ctx, it, pos)
}

// Seek moves the current item to pos, feeding from the segment that
// contains it; samples before pos are clipped by the pipeline.
func (e *Engine) Seek(ctx context.Context, pos time.Duration) error {
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	it, h := e.cur, e.h
	if it == nil || it.m == nil {
		e.mu.Unlock()
		return errors.New("native: nothing to seek")
	}
	m := it.m
	if m.live() {
		e.mu.Unlock()
		return nil // live radio cannot seek
	}
	pos = max(pos, 0)
	if m.duration > 0 {
		pos = min(pos, m.duration)
	}
	gen := e.hostGen
	now := time.Now()
	if e.st.State == playback.StateEnded || e.st.State == playback.StateError {
		it.wantPlay = true
	}
	e.track++
	tok := e.track
	it.tok = tok
	e.levels.Name(tok, it.id)
	// The host's Load drops the queued next item; it is queued again once
	// this item is fed to the end.
	e.dropPendingLocked(it, false)
	it.fed = false
	feedCtx, cancel := context.Background(), context.CancelFunc(func() {})
	if m.file == nil { // an upload's bytes keep flowing: the child seeks within them
		if it.cancel != nil {
			it.cancel()
		}
		feedCtx, cancel = context.WithCancel(context.Background())
		it.cancel = cancel
	}
	// Playing resumes with EventStarted once audio at pos is out.
	state := playback.StatePaused
	if it.wantPlay {
		state = playback.StateLoading
		e.stopIdle()
	}
	e.setState(state, pos, now)
	if h == nil || !it.loaded {
		// The host is gone: Resume (or crash recovery) reloads at pos.
		it.loaded = false
		play := it.wantPlay
		if play {
			e.ctl.Unlock()
			err := e.restart(ctx, it)
			e.ctl.Lock()
			return err
		}
		e.mu.Unlock()
		return nil
	}
	e.mu.Unlock()

	if err := h.Load(ctx, tok, m.hostMedia(nil), pos); err != nil {
		cancel()
		return e.fail(it, err)
	}
	if err := e.loadVideo(ctx, h, tok, m, pos); err != nil {
		cancel()
		return e.fail(it, err)
	}
	if m.file == nil {
		e.startFeed(feedCtx, it, tok, h, gen, m, pos)
	}
	if it.wantPlay {
		return h.Play(ctx)
	}
	return nil
}

// startFeed streams m from pos to the host for track tok.
func (e *Engine) startFeed(ctx context.Context, it *item, tok uint64, h host, gen int, m *media, pos time.Duration) {
	if m.file != nil {
		go e.feedFile(ctx, it, tok, h, m)
		return
	}
	if m.broadcast != nil {
		go e.feedBroadcast(ctx, it, tok, h, m)
		return
	}
	if m.stream != nil {
		go e.feedStream(ctx, it, tok, h, gen, m, pos)
		return
	}
	go e.feed(ctx, it, tok, h, m, m.pl.SegmentAt(pos))
	if m.video != nil {
		go e.feedVideo(ctx, it, tok, h, m, m.video.pl.SegmentAt(pos))
	}
}

// SetVolume sets the output volume (0..1, the slider position); the host
// applies playback.VolumeGain of it (up to +6 dB, which its output limiter
// keeps from clipping).
func (e *Engine) SetVolume(ctx context.Context, v float64) error {
	v = playback.ClampVolume(v)
	e.mu.Lock()
	e.st.Volume = v
	e.emit(playback.EventState)
	h := e.h
	e.mu.Unlock()
	if h != nil {
		return h.SetVolume(ctx, playback.VolumeGain(v))
	}
	return nil
}

// Stop unloads the current item.
func (e *Engine) Stop(ctx context.Context) error {
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	e.replaceCurrent()
	e.clearVideo()
	e.levels.Reset()
	e.track++
	tok := e.track
	h := e.h
	e.st = playback.Status{State: playback.StateIdle, Volume: e.st.Volume, UpdatedAt: time.Now()}
	e.emit(playback.EventState)
	e.armIdle()
	e.mu.Unlock()
	if h != nil {
		if err := h.Stop(ctx, tok); err != nil && !errors.Is(err, cdmhost.ErrExited) {
			return err
		}
	}
	return nil
}

// Close stops playback, ends the host process and closes Events.
func (e *Engine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.replaceCurrent()
	e.levels.Reset()
	e.closed = true
	e.stopBG()
	h := e.h
	e.h = nil
	if e.idleT != nil {
		e.idleT.Stop()
	}
	close(e.events)
	e.mu.Unlock()
	if h != nil {
		return h.Close()
	}
	return nil
}

// HoldHost is playback.HostHolder: it pauses the current item, ends the host
// now (as the idle shutdown would later) and waits for it and the probe
// children to exit, and keeps ensureHost from starting another until
// release. The item stays current and paused, so Resume after release starts a
// host at its position (TestIdleShutdownAndTransparentResume's path).
func (e *Engine) HoldHost(ctx context.Context) (func(), error) {
	// A host that can't be paused is ended all the same.
	if err := e.pause(ctx, nil); err != nil {
		e.log.Warn("pausing before the host is held failed", "err", err)
	}
	// Behind a host start that is under way, so that its host is the one
	// ended here and none starts after the hold is in place.
	e.spawnMu.Lock()
	defer e.spawnMu.Unlock()
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return func() {}, nil
	}
	e.held++
	h := e.h
	e.h = nil
	e.stopIdle()
	if h != nil && e.cur != nil {
		if e.cur.cancel != nil {
			e.cur.cancel()
		}
		e.cur.loaded = false
	}
	e.mu.Unlock()
	if h != nil {
		e.log.Info("ending the playback host: Sona is replacing its files", "pid", h.Info().PID)
		_ = h.Close()
	}
	wctx, cancel := context.WithTimeout(ctx, holdWait)
	defer cancel()
	if err := cdmhost.WaitIdle(wctx); err != nil {
		e.log.Warn("a playback child process is still running; replacing the files anyway", "err", err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			e.mu.Lock()
			e.held--
			e.mu.Unlock()
		})
	}, nil
}

// stopIdle cancels the idle shutdown; with mu held.
func (e *Engine) stopIdle() {
	if e.idleT != nil {
		e.idleT.Stop()
		e.idleT = nil
	}
}

// armIdle schedules the host's shutdown if nothing is playing; with mu held.
func (e *Engine) armIdle() {
	e.stopIdle()
	if e.idle < 0 || e.h == nil || e.closed {
		return
	}
	if e.cur != nil && e.cur.wantPlay && e.st.State != playback.StateEnded && e.st.State != playback.StateError {
		return
	}
	e.idleT = time.AfterFunc(e.idle, e.idleShutdown)
}

func (e *Engine) idleShutdown() {
	e.mu.Lock()
	h := e.h
	if h == nil || e.closed || (e.cur != nil && e.cur.wantPlay && e.st.State != playback.StateEnded && e.st.State != playback.StateError) {
		e.mu.Unlock()
		return
	}
	e.h = nil
	if e.cur != nil {
		if e.cur.cancel != nil {
			e.cur.cancel()
		}
		e.cur.loaded = false
	}
	e.mu.Unlock()
	e.log.Debug("ending idle playback host", "pid", h.Info().PID)
	_ = h.Close()
}

// ensureHost returns the running host, starting one if needed.
func (e *Engine) ensureHost(ctx context.Context) (host, int, error) {
	e.spawnMu.Lock()
	defer e.spawnMu.Unlock()
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil, 0, errClosed
	}
	if e.h != nil {
		h, gen := e.h, e.hostGen
		e.mu.Unlock()
		return h, gen, nil
	}
	if e.held > 0 {
		e.mu.Unlock()
		return nil, 0, ErrHostHeld
	}
	e.mu.Unlock()
	// The CDM is chosen per host: a version installed since the last one
	// started applies now, never to a running host. Previews need none.
	var lib string
	if !e.preview {
		var err error
		if lib, err = e.cdm.Library(ctx); err != nil {
			return nil, 0, fmt.Errorf("native: start playback host: %w", err)
		}
	}
	t0 := time.Now()
	h, err := e.spawn(ctx, lib)
	switch {
	case e.preview:
	case err == nil:
		e.cdm.ReportInit(lib, nil)
	case ctx.Err() == nil && (errors.Is(err, cdmhost.ErrCDMLoad) || errors.Is(err, cdmhost.ErrExited)):
		e.cdm.ReportInit(lib, err)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("native: start playback host: %w", err)
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		_ = h.Close()
		return nil, 0, errClosed
	}
	e.hostGen++
	e.h = h
	gen, vol, eq, dev, sc := e.hostGen, e.st.Volume, e.eq, e.device, e.soundCheck
	e.mu.Unlock()
	info := h.Info()
	e.log.Info("playback host started", "pid", info.PID, "cdm", info.CDMVersion, "cdm_path", info.CDMPath,
		"preview", e.preview, "sink", info.Sink, "decoder", info.Decoder, "took", time.Since(t0))
	go e.watch(h, gen)
	// The host starts at unity gain, which is the slider's 80%, not its top.
	_ = h.SetVolume(ctx, playback.VolumeGain(vol))
	// The host started with the equaliser and device of when it was
	// spawned; re-send them in case they changed meanwhile (no-ops if not).
	if eq != (equalizer.Curve{}) {
		_ = h.SetEqualizer(ctx, eq)
	}
	if dev != "" {
		_ = h.SetOutputDevice(ctx, dev)
	}
	if sc {
		_ = h.SetTrackGain(ctx, true)
	}
	return h, gen, nil
}

// watch handles one host's events until it exits.
func (e *Engine) watch(h host, gen int) {
	rq := newRenewals()
	go rq.run(func(ev cdmhost.Event) { e.renew(h, gen, ev) })
	for ev := range h.Events() {
		if ev.Kind == cdmhost.EventMessage {
			e.queueRenewal(rq, ev)
			continue
		}
		e.handle(h, gen, ev)
	}
	rq.close()
	<-h.Done()
	e.hostExited(h, h.Err())
}

// queueRenewal hands a CDM message to rq, unless it names a session that
// is not ours: that costs no work and no memory.
func (e *Engine) queueRenewal(rq *renewals, ev cdmhost.Event) {
	e.mu.Lock()
	m := e.sessions[ev.Session]
	e.mu.Unlock()
	if m == nil {
		e.log.Debug("CDM message for an unknown session", "session", ev.Session, "type", widevine.MessageType(ev.Type))
		return
	}
	rq.add(ev)
}

func (e *Engine) handle(h host, gen int, ev cdmhost.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	it := e.cur
	if e.h != h || it == nil {
		return
	}
	if p := it.pending; p != nil && p.loaded && p.tok == ev.Track {
		switch ev.Kind {
		case cdmhost.EventAdvance:
			e.advanceLocked(it, ev)
		case cdmhost.EventError:
			e.log.Warn("next item failed in the host", "id", p.id, "err", ev.Err)
			e.dropPendingLocked(it, false) // the host dropped it already
		}
		return
	}
	if it.tok != ev.Track {
		return
	}
	if ev.Duration > 0 && it.m != nil && it.m.file != nil && !it.m.clip && ev.Duration != e.st.Duration {
		// An upload's length comes from the host's demuxer (a preview's
		// from its movie header: see media.clip).
		it.m.duration, e.st.Duration = ev.Duration, ev.Duration
		if ev.Kind == cdmhost.EventPosition {
			e.emit(playback.EventState)
		}
	}
	switch ev.Kind {
	case cdmhost.EventStarted:
		if it.wantPlay {
			e.setState(playback.StatePlaying, ev.Position, ev.At)
		}
		it.signal(nil)
	case cdmhost.EventPosition:
		if e.st.State == playback.StateLoading && it.wantPlay && ev.Position > e.st.Position {
			// The host reports a position only while audio is heard, so one
			// past where loading began (a seek's target, an underrun's stall)
			// is audio playing that its EventStarted has not announced:
			// loading is over. One that did not move is a stall, and stays
			// loading.
			e.setState(playback.StatePlaying, ev.Position, ev.At)
			it.signal(nil)
			return
		}
		if e.st.State != playback.StatePlaying {
			return
		}
		drift := ev.Position - (e.st.Position + ev.At.Sub(e.st.UpdatedAt))
		e.st.Position, e.st.UpdatedAt = ev.Position, ev.At
		if drift > 250*time.Millisecond || drift < -250*time.Millisecond {
			e.emit(playback.EventState)
		}
	case cdmhost.EventBuffering:
		// A pause has been asked for: an underrun the host reported just
		// before it must not show loading over a paused item.
		if it.wantPlay {
			state := playback.StatePlaying
			if ev.Buffering {
				state = playback.StateLoading
			}
			e.setState(state, ev.Position, ev.At)
		}
	case cdmhost.EventEnded:
		e.setState(playback.StateEnded, e.st.Duration, ev.At)
		// A start past the end ends at once: Play and Resume return then
		// rather than waiting for audio that never comes.
		it.signal(nil)
		e.armIdle()
	case cdmhost.EventError:
		// The child drops a failed pipeline and builds a new one on the next
		// Load (e.g. the PipeWire node went away), so reload like a crash.
		it.loaded = false
		if it.cancel != nil {
			it.cancel()
		}
		if !it.wantPlay {
			return // paused: Resume reloads
		}
		if e.recoverLocked(it) {
			e.log.Warn("playback pipeline failed; reloading", "item", it.id, "err", ev.Err)
			return
		}
		go func() { _ = e.fail(it, errors.New("native: "+ev.Err)) }() // fail records and logs the error
	}
}

// hostExited handles the end of a host process. An unexpected exit while
// an item is playing or loading restarts the host and resumes the item at
// its last position, at most maxRestarts times per restartWindow.
func (e *Engine) hostExited(h host, cause error) {
	e.mu.Lock()
	if e.h != h {
		e.mu.Unlock()
		return // closed on purpose
	}
	e.h = nil
	it := e.cur
	if it == nil {
		e.mu.Unlock()
		return
	}
	if it.cancel != nil {
		it.cancel()
	}
	it.loaded = false
	e.log.Warn("playback host exited", "err", cause, "item", it.id)
	if !it.wantPlay || e.st.State == playback.StateEnded || e.st.State == playback.StateError {
		e.mu.Unlock() // Resume or Play restarts it on demand
		return
	}
	if !e.recoverLocked(it) {
		now := time.Now()
		e.st.Err = fmt.Sprintf("playback host crashed %d times in %v: %v", maxRestarts+1, restartWindow, cause)
		e.setState(playback.StateError, e.st.PositionAt(now), now)
		e.emit(playback.EventError)
	}
	e.mu.Unlock()
}

// recoverLocked reloads it at its last position after a host crash or a
// pipeline failure, at most maxRestarts times per restartWindow; it reports
// false once that budget is spent. With mu held.
func (e *Engine) recoverLocked(it *item) bool {
	now := time.Now()
	recent := e.restarts[:0]
	for _, t := range e.restarts {
		if now.Sub(t) < restartWindow {
			recent = append(recent, t)
		}
	}
	e.restarts = recent
	if len(e.restarts) >= maxRestarts {
		return false
	}
	e.restarts = append(e.restarts, now)
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	go func() {
		defer cancel()
		e.mu.Lock()
		if e.cur != it || e.closed {
			e.mu.Unlock()
			return
		}
		_ = e.restart(ctx, it)
	}()
	return true
}

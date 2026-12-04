//go:build linux || (cgo && (darwin || windows))

// Package gst is Sona's audio output. Two decode lanes and a mixer feed one
// output pipeline:
//
//	lane ×2: appsrc (AAC access units) ! avdec_aac ! audioconvert ! audioresample ! appsink
//	mixer:   joins the lanes' decoded tracks gaplessly or with a crossfade that lands on the music
//	output:  appsrc (PCM) ! tail (equaliser, volume, limiter; tail.c) ! sink
//
// The sink is pipewiresink on Linux, osxaudiosink on macOS and wasapi2sink
// on Windows (Sinks, output_<os>.go).
//
// A track is loaded into a lane with Load (which flushes everything: play,
// seek) or Queue (which follows the current track without a gap). Each
// lane's segment clips the track to its audio: the encoder's priming at the
// start and its padding at the end are never decoded into the output, so
// consecutive tracks join sample-exact. Pushes block while a lane's queue is
// full (backpressure); a generation number per track makes superseded data
// harmless. The output is rebuilt in place when its sink fails or the device
// changes, and on macOS and Windows when the device it should play to does
// (routeEpoch: the system default output while it is followed, or the chosen
// one plugged in or removed); PipeWire relinking the stream is not a
// failure.
package gst

/*
#cgo pkg-config: gstreamer-1.0 gstreamer-app-1.0
#cgo LDFLAGS: -lm
#include <stdlib.h>
#include "gst.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/playback/limiter"
)

// Decoders tried in order when Options leaves Decoder empty.
var Decoders = []string{"avdec_aac", "fdkaacdec", "faad"}

// Push errors.
var (
	ErrStale    = errors.New("gst: buffer belongs to a flushed generation")
	ErrFlushing = errors.New("gst: flushed while pushing")
	ErrEOS      = errors.New("gst: pipeline is at end of stream")
	ErrFlow     = errors.New("gst: pipeline refused buffer")
	// ErrEnded reports a Queue after the current track has played out (or
	// is already crossfading): the queued track cannot follow it any more.
	ErrEnded = errors.New("gst: the current track has ended")
)

var (
	initOnce sync.Once
	initErr  error
)

// Init initialises GStreamer once per process.
func Init() error {
	initOnce.Do(func() {
		var buf [256]C.char
		if C.sona_gst_init(&buf[0], C.size_t(len(buf))) != 0 {
			initErr = fmt.Errorf("gst: init: %s", C.GoString(&buf[0]))
		}
	})
	return initErr
}

// Version returns the GStreamer version string.
func Version() string {
	if Init() != nil {
		return ""
	}
	v := C.sona_gst_version()
	defer C.sona_gst_free(unsafe.Pointer(v))
	return C.GoString(v)
}

// Have reports whether an element factory is installed.
func Have(factory string) bool {
	if Init() != nil {
		return false
	}
	c := C.CString(factory)
	defer C.free(unsafe.Pointer(c))
	return C.sona_gst_have(c) != 0
}

// Options configures a Pipeline.
type Options struct {
	Decoder string // "" picks the first installed of Decoders
	Sink    string // "" picks the first of Sinks that reaches READY
	AppName string // client/application name, default "Sona"
	// MaxQueue is the per-lane queue of access units before Push blocks,
	// default 30 s: a crossfade of the longest setting, the silence its
	// start may skip and the margin the mixer reads ahead by (scan.go) must
	// all be queued by the time the feed of the track is done, which is
	// when the next track is queued behind it.
	MaxQueue time.Duration
	// Log receives the mixer's debug notes (how each crossfade was placed
	// and whether it was shortened); nil logs nothing.
	Log *slog.Logger
	// Device is the output to play to; "" follows the default. A
	// PipeWire node.name (pipewiresink), a Core Audio device UID
	// (osxaudiosink) or a WASAPI endpoint ID (wasapi2sink); one that is
	// gone plays to the default until it is back.
	Device string
	// Levels measures the audio that plays into bands of loudness for the
	// bars of the now-playing mark (Pipeline.Levels, FilePipeline.Levels).
	// Off, nothing is measured.
	Levels bool
}

// Device is an audio output.
type Device struct {
	Name        string // PipeWire node.name; Core Audio device UID; WASAPI endpoint ID (Options.Device)
	Description string // human-readable name
	Default     bool   // the system's default output
	// Kind is what the system says the output is (headphones, speakers),
	// OutputUnknown when it says nothing. Device metadata only.
	Kind playback.OutputKind
}

// State is a GstState.
type State int

const (
	StateNull    State = 1
	StateReady   State = 2
	StatePaused  State = 3
	StatePlaying State = 4
)

// EventKind classifies a bus event.
type EventKind int

const (
	EventEOS       EventKind = iota + 1 // the last track has been rendered
	EventError                          // fatal error of track Event.Gen (0: the output)
	EventWarning                        //
	EventState                          // output state changed to Event.State
	EventAsyncDone                      // preroll after a state change or flush finished
)

// Event is a bus message.
type Event struct {
	Kind  EventKind
	State State
	Gen   uint64 // EventError: the track whose lane failed; 0 for the output
	Err   error
}

// Caps describes an AAC stream.
type Caps struct {
	AudioConfig []byte // AudioSpecificConfig (codec_data)
	Rate        int
	Channels    int
}

// Track is a track to play. Times are on the track's timeline: position 0
// is its first audible sample, Priming earlier in the access units' media
// time.
type Track struct {
	Gen   uint64 // generation its pushes carry
	Caps  Caps
	Start time.Duration // where to start in the track
	// Priming is the encoder delay ahead of the audio (media time of
	// position 0); Duration the track's length, 0 if unknown. Audio
	// outside [0, Duration) is dropped by the decoder.
	Priming  time.Duration
	Duration time.Duration
	Gain     float64 // Sound Check gain (linear), applied while SetTrackGain is on; 0 = unity
	// Match is a gain (linear; 0 = unity) that levels a rendition standing in
	// for the stereo one with it, applied while SetTrackGain is off (Sound
	// Check's Gain levels it on its own).
	Match float64
}

// Pipeline is the output with its lanes and mixer.
type Pipeline struct {
	p       *C.sona_gst
	lanes   [2]*lane
	decoder string
	sink    string
	opts    Options
	events  chan Event
	quit    chan struct{}
	// meter measures the mixer's output (Options.Levels; nil when off, and
	// only the mixer goroutine uses it) and hands each batch to levels.
	meter  *levels.Meter
	levels chan levels.Batch
	wg     sync.WaitGroup
	once   sync.Once
	lifecycle

	// mu guards the mixer and what it plays; the mixer goroutine holds it
	// while it fills a buffer (lane reads wait at most pullWait).
	mu      sync.Mutex
	cond    *sync.Cond
	mix     mixer
	epoch   uint64
	want    State
	stopped bool
	build   atomic.Uint64 // the output build whose messages count
	// played: the current output has been PLAYING. Until then a pause
	// keeps it in READY: pipewiresink 1.6 deadlocks its PipeWire loop
	// when it prerolls (PAUSED) without ever having rendered, and any
	// later flush or teardown hangs on that loop.
	played atomic.Bool
	// Output failures, for the rebuild budget.
	rebuilds []time.Time
	// The stall watchdog's last output position and when it last moved
	// (watch goroutine only).
	stallPos time.Duration
	stallAt  time.Time
	// The race check's last output position, when it was read (zero when
	// unknown) and the output build it came from (watch goroutine only).
	lastPos   time.Duration
	lastAt    time.Time
	lastBuild uint64
	// route is what the output was built for (streamProps); routeSeen the
	// routeEpoch it saw last (watch goroutine only).
	route     string
	routeSeen uint64
}

// ErrClosed reports a call on a closed Pipeline.
var ErrClosed = errors.New("gst: pipeline closed")

const (
	chunkFrames   = 1024                  // frames per output buffer
	levelsBacklog = 64                    // batches of levels that wait for the receiver before the newest are dropped: about two seconds
	pullWait      = 10 * time.Millisecond // a lane read's wait for decoded audio
	scanWait      = time.Millisecond      // a read-ahead's: the audio is not due
	// Output rebuilds tolerated in rebuildWindow before an output failure
	// is reported as fatal.
	maxRebuilds   = 3
	rebuildWindow = 30 * time.Second
	// stallAfter is how long the output may stand still while it should
	// play and has audio queued before it is rebuilt.
	stallAfter = 3 * time.Second
	// raceSlack is how far the output may run ahead of real time between
	// two checks before it counts as skipping.
	raceSlack = 500 * time.Millisecond
)

// lifecycle keeps a C pipeline alive while calls are in flight: methods
// hold life shared (use ... life.RUnlock), Close takes it exclusively
// before freeing.
type lifecycle struct {
	life   sync.RWMutex
	closed bool
}

// use pins the pipeline for one call; release with life.RUnlock.
func (l *lifecycle) use() bool {
	l.life.RLock()
	if l.closed {
		l.life.RUnlock()
		return false
	}
	return true
}

// firstSink builds with the first sink that works: o.Sink alone when set,
// else each of Sinks that is installed.
func firstSink[T any](o Options, build func(sink string) (T, error)) (T, error) {
	var zero T
	sinks := Sinks
	if o.Sink != "" {
		sinks = []string{o.Sink}
	}
	var errs []error
	for _, s := range sinks {
		if o.Sink == "" && !Have(s) {
			continue
		}
		p, err := build(s)
		if err == nil {
			return p, nil
		}
		errs = append(errs, err)
	}
	if len(errs) == 0 {
		return zero, fmt.Errorf("gst: no audio sink installed (tried %s)", strings.Join(sinks, ", "))
	}
	return zero, errors.Join(errs...)
}

// streamCfg is what a pipeline build hands the C side for one sink: the
// C strings (free when done) and the route the output is set up for.
type streamCfg struct {
	sink, app, props *C.char
	route            string
	seen             uint64 // routeEpoch before the route was read
}

func newStreamCfg(sink string, o Options) streamCfg {
	seen := routeEpoch()
	route := streamProps(sink, o.AppName, o.Device)
	return streamCfg{C.CString(sink), C.CString(o.AppName), C.CString(route), route, seen}
}

func (c streamCfg) free() {
	for _, s := range []*C.char{c.sink, c.app, c.props} {
		C.free(unsafe.Pointer(s))
	}
}

// New builds the lanes and the output and brings the output to READY (so
// the sink has connected to the sound server).
func New(o Options) (*Pipeline, error) {
	if err := Init(); err != nil {
		return nil, err
	}
	if o.AppName == "" {
		o.AppName = "Sona"
	}
	if o.MaxQueue <= 0 {
		o.MaxQueue = 30 * time.Second
	}
	dec := o.Decoder
	if dec == "" {
		for _, d := range Decoders {
			if Have(d) {
				dec = d
				break
			}
		}
		if dec == "" {
			return nil, fmt.Errorf("gst: no AAC decoder installed (tried %s)", strings.Join(Decoders, ", "))
		}
	}
	o.Decoder = dec
	return firstSink(o, func(sink string) (*Pipeline, error) { return build(sink, o) })
}

func build(sink string, o Options) (*Pipeline, error) {
	cfg := newStreamCfg(sink, o)
	defer cfg.free()
	var buf [256]C.char
	cp := C.sona_gst_new(cfg.sink, cfg.app, cfg.props, &buf[0], C.size_t(len(buf)))
	if cp == nil {
		return nil, fmt.Errorf("gst: %s: %s", sink, C.GoString(&buf[0]))
	}
	p := &Pipeline{p: cp, decoder: o.Decoder, sink: sink, opts: o, events: make(chan Event, 64), quit: make(chan struct{}), want: StateReady, route: cfg.route, routeSeen: cfg.seen}
	p.cond = sync.NewCond(&p.mu)
	p.build.Store(1)
	cdec := C.CString(o.Decoder)
	defer C.free(unsafe.Pointer(cdec))
	for i := range p.lanes {
		l := C.sona_lane_new(cp, C.int(i), cdec, C.uint64_t(o.MaxQueue.Nanoseconds()), &buf[0], C.size_t(len(buf)))
		if l == nil {
			for _, ln := range p.lanes[:i] {
				C.sona_lane_free(ln.l)
			}
			C.sona_gst_free_pipeline(cp)
			return nil, fmt.Errorf("gst: %s", C.GoString(&buf[0]))
		}
		p.lanes[i] = &lane{l: l}
	}
	p.meter, p.levels = newMeter(o.Levels)
	p.wg.Add(2)
	go p.watch()
	go p.run()
	return p, nil
}

// Decoder and Sink name the elements in use.
func (p *Pipeline) Decoder() string { return p.decoder }
func (p *Pipeline) Sink() string    { return p.sink }

// Events delivers bus events until Close. Warnings are dropped when the
// receiver lags; other events are never dropped while capacity remains.
func (p *Pipeline) Events() <-chan Event { return p.events }

// Levels delivers the batches of band loudness of the audio the mixer
// produces (Options.Levels), stamped with the track and its position, until
// Close closes it. A batch is dropped when the receiver lags. Nil when
// Options.Levels was off.
func (p *Pipeline) Levels() <-chan levels.Batch { return p.levels }

func (p *Pipeline) send(ev Event) { sendEvent(p.events, p.quit, ev) }

// sendEvent delivers ev to events. A warning is dropped when the receiver
// lags; anything else waits (until quit) rather than lose an EOS or error.
func sendEvent(events chan<- Event, quit <-chan struct{}, ev Event) {
	select {
	case events <- ev:
	default:
		if ev.Kind != EventWarning {
			select {
			case events <- ev:
			case <-quit:
			}
		}
	}
}

func (p *Pipeline) watch() {
	defer p.wg.Done()
	defer close(p.events)
	for {
		select {
		case <-p.quit:
			return
		default:
		}
		if e := routeEpoch(); e != p.routeSeen {
			p.routeSeen = e
			p.followRoute()
		}
		var m C.sona_msg
		kind := C.sona_gst_pop(p.p, C.int64_t(200*time.Millisecond), &m)
		var text string
		if m.text != nil {
			text = C.GoString(m.text)
			if m.debug != nil {
				text += " (" + C.GoString(m.debug) + ")"
			}
			C.sona_gst_free(unsafe.Pointer(m.text))
			C.sona_gst_free(unsafe.Pointer(m.debug))
		}
		if m.lane >= 0 {
			p.laneMessage(int(m.lane), kind, text)
			continue
		}
		if kind != C.SONA_MSG_NONE && kind != C.SONA_MSG_WAKE && uint64(m.build) < p.build.Load() {
			continue // from an output that was replaced
		}
		switch kind {
		case C.SONA_MSG_NONE, C.SONA_MSG_WAKE:
			p.checkStall()
		case C.SONA_MSG_EOS:
			p.send(Event{Kind: EventEOS})
		case C.SONA_MSG_ERROR:
			p.outputFailed(errors.New("gst: " + text))
		case C.SONA_MSG_WARNING:
			p.send(Event{Kind: EventWarning, Err: errors.New("gst: " + text)})
		case C.SONA_MSG_RELINK:
			// PipeWire took the stream's buffers away to relink it (default
			// device change, its sink removed). pipewiresink reports that as
			// fatal; it is not, but its clock may then jump, which makes it
			// drop audio. A new output links afresh at the same position.
			p.send(Event{Kind: EventWarning, Err: errors.New("gst: the sound server relinked the output stream; reconnecting")})
			if err := p.rebuild(); err != nil {
				p.outputFailed(err)
			}
		case C.SONA_MSG_STATE:
			if State(m.b) == StatePlaying {
				p.played.Store(true)
			}
			p.send(Event{Kind: EventState, State: State(m.b)})
		case C.SONA_MSG_ASYNC_DONE:
			p.send(Event{Kind: EventAsyncDone})
		case C.SONA_MSG_LATENCY:
			if p.use() {
				C.sona_gst_out_recalc_latency(p.p)
				p.life.RUnlock()
			}
		case C.SONA_MSG_CLOCK_LOST:
			if p.use() {
				C.sona_gst_out_clock_lost(p.p)
				p.life.RUnlock()
			}
		}
	}
}

// laneMessage handles a message of lane i.
func (p *Pipeline) laneMessage(i int, kind C.int, text string) {
	l := p.lanes[i]
	switch kind {
	case C.SONA_MSG_ERROR:
		gen := l.gen.Load()
		if p.use() {
			C.sona_lane_reset(l.l)
			p.life.RUnlock()
		}
		p.send(Event{Kind: EventError, Gen: gen, Err: errors.New("gst: " + text)})
	case C.SONA_MSG_WARNING:
		p.send(Event{Kind: EventWarning, Err: errors.New("gst: " + text)})
	}
}

// outputFailed rebuilds the output after a sink error; repeated failures
// are reported as fatal.
func (p *Pipeline) outputFailed(cause error) {
	now := time.Now()
	p.mu.Lock()
	recent := p.rebuilds[:0]
	for _, t := range p.rebuilds {
		if now.Sub(t) < rebuildWindow {
			recent = append(recent, t)
		}
	}
	p.rebuilds = recent
	spent := len(recent) >= maxRebuilds
	if !spent {
		p.rebuilds = append(p.rebuilds, now)
	}
	p.mu.Unlock()
	if !spent {
		p.send(Event{Kind: EventWarning, Err: fmt.Errorf("%w; rebuilding the output", cause)})
		if err := p.rebuild(); err == nil {
			return
		} else {
			cause = errors.Join(cause, err)
		}
	}
	p.send(Event{Kind: EventError, Err: cause})
}

// checkStall rebuilds the output when it should play and has audio
// queued but its position has not moved for stallAfter (a sink that lost
// its device and never got one back), or when it races ahead of real time
// (a sink whose clock jumped, dropping audio). The race is measured
// between two known positions of the same output build: a rebuilt output
// starts past the audio the old one still held. Called from watch, at
// least every 200 ms.
func (p *Pipeline) checkStall() {
	p.mu.Lock()
	want := p.want
	p.mu.Unlock()
	now := time.Now()
	build := p.build.Load()
	pos, ok := p.outPosition()
	if p.build.Load() != build {
		ok = false // rebuilt meanwhile: the position may be either output's
	}
	queued := time.Duration(0)
	if p.use() {
		queued = time.Duration(C.sona_gst_out_queued_ns(p.p))
		p.life.RUnlock()
	}
	prevPos, prevAt := p.lastPos, p.lastAt
	if build != p.lastBuild {
		// A rebuilt output carries on from the end of the audio the old
		// one had queued, ahead of the position the old one last
		// reported: that jump is no race.
		p.lastBuild, prevAt = build, time.Time{}
	}
	p.lastPos, p.lastAt = pos, now
	if !ok {
		p.lastAt = time.Time{} // nothing to measure the next position from
	}
	if want == StatePlaying && ok && !prevAt.IsZero() && pos-prevPos > now.Sub(prevAt)+raceSlack {
		p.stallPos, p.stallAt = pos, now
		p.outputFailed(fmt.Errorf("gst: the output skipped %v", (pos - prevPos - now.Sub(prevAt)).Round(time.Millisecond)))
		return
	}
	if want != StatePlaying || !ok || pos != p.stallPos || queued == 0 || p.stallAt.IsZero() {
		p.stallPos, p.stallAt = pos, now
		return
	}
	if now.Sub(p.stallAt) >= stallAfter {
		p.stallAt = now
		p.outputFailed(errors.New("gst: the output stopped playing"))
	}
}

// followRoute rebuilds the output when the device it should play to is not
// the one it was built for (macOS, Windows): the default output changed
// while it is followed, or the chosen device was plugged in or removed.
func (p *Pipeline) followRoute() {
	p.mu.Lock()
	moved := streamProps(p.sink, p.opts.AppName, p.opts.Device) != p.route
	p.mu.Unlock()
	if !moved {
		return
	}
	if err := p.rebuild(); err != nil {
		p.outputFailed(err)
	}
}

// rebuild replaces the output with one for the device to play to now
// (streamProps) and restores the wanted state; the mixer carries on into
// the new one.
func (p *Pipeline) rebuild() error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	props := streamProps(p.sink, p.opts.AppName, p.opts.Device)
	cprops := C.CString(props)
	defer C.free(unsafe.Pointer(cprops))
	p.played.Store(false)
	var buf [256]C.char
	b := C.sona_gst_out_rebuild(p.p, cprops, C.int(p.outState(p.want)), &buf[0], C.size_t(len(buf)))
	if b == 0 {
		return fmt.Errorf("gst: rebuild output: %s", C.GoString(&buf[0]))
	}
	p.build.Store(uint64(b))
	p.route = props
	return nil
}

// SetDevice moves the output to device (Options.Device; "" follows the
// default) by rebuilding the output in place: playback continues at its
// position.
func (p *Pipeline) SetDevice(device string) error {
	p.mu.Lock()
	p.opts.Device = device
	p.mu.Unlock()
	return p.rebuild()
}

// outState is the state the output is set to for the wanted state s.
func (p *Pipeline) outState(s State) State {
	if s == StatePaused && !p.played.Load() {
		return StateReady // see played
	}
	return s
}

func (p *Pipeline) setState(s State) error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	p.want = s
	out := p.outState(s)
	p.mu.Unlock()
	if r := C.sona_gst_set_state(p.p, C.int(out)); r == 0 /* GST_STATE_CHANGE_FAILURE */ {
		return fmt.Errorf("state change to %d failed", int(s))
	}
	return nil
}

// Play and Pause change the output state. Both complete
// asynchronously once the sink has prerolled.
func (p *Pipeline) Play() error  { return p.setState(StatePlaying) }
func (p *Pipeline) Pause() error { return p.setState(StatePaused) }

// frames converts a duration to the nearest frame at Rate.
func frames(d time.Duration) int64 {
	return (int64(d)*Rate + int64(time.Second)/2) / int64(time.Second)
}

// startTime and stopTime are segment bounds that GStreamer's sample
// clipping turns into exactly frame f: it drops whole frames before the
// start and after the stop, with buffer times rounded down to nanoseconds,
// so the start is rounded up and the stop moved half a frame early.
func startTime(f int64) C.int64_t { return C.int64_t((f*int64(time.Second) + Rate - 1) / Rate) }

func stopTime(f int64) C.int64_t {
	return C.int64_t((f*int64(time.Second) - int64(time.Second)/2) / Rate)
}

// duration converts frames at Rate to a duration.
func duration(f int64) time.Duration { return time.Duration(f * int64(time.Second) / Rate) }

// laneOf returns the lane fed with track gen.
func (p *Pipeline) laneOf(gen uint64) *lane {
	for _, l := range p.lanes {
		if l.gen.Load() == gen {
			return l
		}
	}
	return nil
}

// flushLane points l at track t (gen 0: idle); with mu held.
func (p *Pipeline) flushLane(l *lane, t *Track) {
	l.release()
	if t == nil {
		l.gen.Store(0)
		C.sona_lane_flush(l.l, 0, 0, -1, nil, 0, 0, 0)
		return
	}
	l.gen.Store(t.Gen)
	l.expect = t.Gen
	var asc *C.uint8_t
	if len(t.Caps.AudioConfig) > 0 {
		asc = (*C.uint8_t)(unsafe.Pointer(&t.Caps.AudioConfig[0]))
	}
	stop := C.int64_t(-1)
	if t.Duration > 0 {
		stop = stopTime(frames(t.Priming) + frames(t.Duration))
	}
	C.sona_lane_flush(l.l, C.uint64_t(t.Gen), startTime(frames(t.Priming)+frames(t.Start)), stop,
		asc, C.size_t(len(t.Caps.AudioConfig)), C.int(t.Caps.Rate), C.int(t.Caps.Channels))
}

func newTrack(t *Track, l *lane) *track {
	tr := &track{gen: t.Gen, r: l, gain: float32(t.Gain), match: float32(t.Match), start: frames(t.Start)}
	if t.Duration > 0 {
		tr.length = max(frames(t.Duration)-tr.start, 0)
	}
	return tr
}

// Load drops everything queued or playing and starts track t: its
// generation becomes current and audio before t.Start is clipped.
func (p *Pipeline) Load(t Track) {
	if !p.use() {
		return
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.epoch++
	C.sona_gst_out_flush(p.p, C.uint64_t(p.epoch))
	p.flushLane(p.lanes[1], nil)
	p.flushLane(p.lanes[0], &t)
	p.mix.load(newTrack(&t, p.lanes[0]))
	p.cond.Broadcast()
}

// Queue makes t follow the current track: sample-exact when fade is 0,
// else crossfading over fade. A track queued earlier is replaced. It fails
// with ErrEnded once the current track has played out or started fading.
func (p *Pipeline) Queue(t Track, fade time.Duration) error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mix.cur == nil || p.mix.drained || p.mix.fading {
		return ErrEnded
	}
	l := p.lanes[0]
	if p.mix.cur.r == l {
		l = p.lanes[1]
	}
	p.mix.unqueue()
	p.flushLane(l, &t)
	if !p.mix.queue(newTrack(&t, l), frames(fade)) {
		p.flushLane(l, nil)
		return ErrEnded
	}
	p.cond.Broadcast()
	return nil
}

// Unqueue drops the queued track, unless it is already fading in.
func (p *Pipeline) Unqueue() {
	if !p.use() {
		return
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := p.mix.next; n != nil && !p.mix.fading {
		p.mix.unqueue()
		p.flushLane(n.r.(*lane), nil)
	}
}

// Stop drops everything and makes gen current with nothing to play.
func (p *Pipeline) Stop(gen uint64) {
	if !p.use() {
		return
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stop(gen)
}

// stop is Stop with mu held.
func (p *Pipeline) stop(gen uint64) {
	p.epoch++
	C.sona_gst_out_flush(p.p, C.uint64_t(p.epoch))
	p.flushLane(p.lanes[1], nil)
	l := p.lanes[0]
	l.release()
	l.gen.Store(gen)
	C.sona_lane_flush(l.l, C.uint64_t(gen), 0, -1, nil, 0, 0, 0)
	p.mix = mixer{trackGain: p.mix.trackGain}
}

// SetTrackGain turns the tracks' Sound Check gain on or off; the change
// ramps in over one buffer.
func (p *Pipeline) SetTrackGain(on bool) {
	p.mu.Lock()
	p.mix.trackGain = on
	p.mu.Unlock()
}

// TrackGain reports the current track's Sound Check gain (0 = unity) and
// whether it is applied.
func (p *Pipeline) TrackGain() (gain float64, on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mix.cur != nil {
		gain = float64(p.mix.cur.gain)
	}
	return gain, p.mix.trackGain
}

// run is the mixer: it fills output buffers from the lanes and pushes them,
// blocking while the output queue is full.
func (p *Pipeline) run() {
	defer p.wg.Done()
	for {
		p.mu.Lock()
		for !p.stopped && (p.mix.cur == nil || p.mix.drained) {
			p.cond.Wait()
		}
		if p.stopped {
			p.mu.Unlock()
			return
		}
		epoch := p.epoch
		var out C.sona_pcm
		C.sona_gst_out_alloc(p.p, chunkFrames, &out)
		dst := unsafe.Slice((*float32)(unsafe.Pointer(out.data)), chunkFrames*Channels)
		out0 := p.mix.out
		n, done := p.mix.fill(dst)
		began := p.mix.began
		p.mix.began = nil
		pts := duration(out0)
		var spans [4]span
		var heard []span
		if p.meter != nil && n > 0 {
			heard = p.mix.spans(spans[:0], out0, n)
		}
		p.mix.commit(n)
		p.mu.Unlock()
		if began != nil {
			p.logFade(began)
		}
		if p.meter != nil {
			// What the mixer produced, as it goes to the output (before the
			// volume and the equaliser, which belong to the listener, not the
			// track) and by the position of the track it plays, so that the
			// bars can pick the window of what is heard whenever it is.
			for _, s := range heard {
				p.meter.Write(s.gen, duration(s.pos), dst[s.off*Channels:(s.off+s.n)*Channels], Channels, Rate)
			}
			if n == 0 || done {
				p.meter.Flush()
			}
		}
		if n > 0 {
			C.sona_gst_out_push(p.p, C.uint64_t(epoch), &out, C.size_t(n), C.int64_t(pts.Nanoseconds()))
		} else {
			C.sona_pcm_release(&out)
		}
		if done {
			C.sona_gst_out_eos(p.p, C.uint64_t(epoch))
		}
	}
}

// lane is one decode lane and the mixer's reader of it.
type lane struct {
	l   *C.sona_lane
	gen atomic.Uint64 // the track generation pushes go to (0: idle)
	// Reader state, used with Pipeline.mu held.
	expect uint64 // the generation the mixer reads
	pcm    C.sona_pcm
	held   bool
	off    int // frames of pcm consumed
}

func (l *lane) release() {
	if l.held {
		C.sona_pcm_release(&l.pcm)
		l.held = false
	}
}

func (l *lane) peek(max int) ([]float32, bool) { return l.read(max, pullWait) }

func (l *lane) poll(max int) ([]float32, bool) { return l.read(max, scanWait) }

// read returns up to max frames of the lane's decoded audio, waiting at
// most wait for each buffer.
func (l *lane) read(max int, wait time.Duration) ([]float32, bool) {
	for tries := 0; ; tries++ {
		if l.held && l.off < int(l.pcm.frames) {
			n := min(max, int(l.pcm.frames)-l.off)
			all := unsafe.Slice((*float32)(unsafe.Pointer(l.pcm.data)), int(l.pcm.frames)*Channels)
			return all[l.off*Channels : (l.off+n)*Channels], false
		}
		l.release()
		if tries > 8 {
			return nil, false
		}
		switch C.sona_lane_pull(l.l, C.int64_t(wait.Nanoseconds()), &l.pcm) {
		case C.SONA_PULL_OK:
			if uint64(l.pcm.gen) != l.expect {
				C.sona_pcm_release(&l.pcm) // decoded before the flush that made expect current
				continue
			}
			l.held, l.off = true, 0
		case C.SONA_PULL_EOS:
			return nil, uint64(l.pcm.gen) == l.expect
		default:
			return nil, false
		}
	}
}

func (l *lane) advance(n int) { l.off += n }

// Push queues the first n bytes of b as an access unit of track gen,
// blocking while its lane's queue is full. It always takes ownership of b.
func (p *Pipeline) Push(gen uint64, b Buffer, n int, pts, dur time.Duration) error {
	if n < 0 || n > len(b.Data) {
		b.Free()
		return fmt.Errorf("gst: push %d of %d bytes", n, len(b.Data))
	}
	if !p.use() {
		b.Free()
		return ErrClosed
	}
	defer p.life.RUnlock()
	l := p.laneOf(gen)
	if l == nil || gen == 0 {
		b.Free()
		return ErrStale
	}
	return pushErr(C.sona_lane_push(l.l, C.uint64_t(gen), b.ptr, C.size_t(n), C.int64_t(pts.Nanoseconds()), C.int64_t(dur.Nanoseconds())))
}

// EndOfStream marks the end of track gen's data. EventEOS follows once it
// has played out, unless another track follows it.
func (p *Pipeline) EndOfStream(gen uint64) error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	l := p.laneOf(gen)
	if l == nil || gen == 0 {
		return ErrStale
	}
	return pushErr(C.sona_lane_eos(l.l, C.uint64_t(gen)))
}

func pushErr(r C.int) error {
	switch r {
	case C.SONA_PUSH_OK:
		return nil
	case C.SONA_PUSH_STALE:
		return ErrStale
	case C.SONA_PUSH_FLUSHING:
		return ErrFlushing
	case C.SONA_PUSH_EOS:
		return ErrEOS
	}
	return ErrFlow
}

// Buffer is C memory for one access unit. Fill Data, then hand it to Push
// (which takes ownership) or Free it.
type Buffer struct {
	ptr  *C.uint8_t
	Data []byte
}

// Alloc returns an n-byte Buffer.
func Alloc(n int) Buffer {
	ptr := C.sona_gst_alloc(C.size_t(n))
	return Buffer{ptr: ptr, Data: unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n)}
}

// Free releases a Buffer that was not pushed.
func (b Buffer) Free() { C.sona_gst_free(unsafe.Pointer(b.ptr)) }

// outPosition is the output's stream time.
func (p *Pipeline) outPosition() (time.Duration, bool) {
	if !p.use() {
		return 0, false
	}
	defer p.life.RUnlock()
	var ns C.int64_t
	if C.sona_gst_position(p.p, &ns) == 0 {
		return 0, false
	}
	return time.Duration(ns), true
}

// Position returns the track being heard and its position, if known.
func (p *Pipeline) Position() (gen uint64, pos time.Duration, ok bool) {
	t, ok := p.outPosition()
	if !ok {
		return 0, 0, false
	}
	// What the sink plays now left the mixer as long ago as the output's
	// limiter delays it (and the last of it is drained after the mixer's
	// end).
	f := max(frames(t)-int64(limiter.Latency(Rate)), 0)
	p.mu.Lock()
	defer p.mu.Unlock()
	if f > p.mix.out {
		// Not played yet: a position the output reports from before the
		// last Load, until the new audio reaches it.
		return 0, 0, false
	}
	gen, at, ok := p.mix.at(f)
	if !ok {
		return 0, 0, false
	}
	p.mix.prune(f)
	return gen, duration(at), true
}

// Queued returns the duration of track gen's audio waiting to play: its
// access units in the lane and the decoded audio the mixer holds ahead
// (scan.go).
func (p *Pipeline) Queued(gen uint64) time.Duration {
	if !p.use() {
		return 0
	}
	defer p.life.RUnlock()
	l := p.laneOf(gen)
	if l == nil {
		return 0
	}
	q := time.Duration(C.sona_lane_queued_ns(l.l))
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range [...]*track{p.mix.cur, p.mix.next} {
		if t != nil && t.gen == gen {
			q += duration(int64(t.ahead.frames()))
		}
	}
	return q
}

// logFade notes at debug how a crossfade was placed: the fade asked for
// and played, how late its start was and what the measurements of the
// tracks' silence cut (scan.go). A fade shorter than asked for says so.
func (p *Pipeline) logFade(f *fadeLog) {
	log := p.opts.Log
	if log == nil || !log.Enabled(context.Background(), slog.LevelDebug) {
		return
	}
	msg := "gst: crossfade"
	if f.got < f.planned {
		msg = "gst: crossfade shortened"
	}
	log.Debug(msg, "planned", duration(f.planned), "played", duration(f.got), "late", duration(f.late),
		"endTrimmed", duration(f.trimmed), "startSkipped", duration(f.skipped), "endMeasured", f.tail, "startMeasured", f.head)
}

// Close stops and frees the pipeline. It waits for calls in flight, first
// waking pushes blocked on a full queue; later calls return ErrClosed.
func (p *Pipeline) Close() {
	p.once.Do(func() {
		p.mu.Lock()
		p.stopped = true
		p.stop(0) // no track is current: pushes return
		p.cond.Broadcast()
		p.mu.Unlock()
		p.life.Lock()
		p.closed = true
		p.life.Unlock()
		close(p.quit)
		C.sona_gst_wake(p.p)
		go func() {
			for range p.events {
			}
		}()
		p.wg.Wait()
		for _, l := range p.lanes {
			l.release()
			C.sona_lane_free(l.l)
		}
		C.sona_gst_free_pipeline(p.p)
		if p.levels != nil {
			close(p.levels)
		}
	})
}

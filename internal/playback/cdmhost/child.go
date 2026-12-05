//go:build linux || (cgo && (darwin || windows))

package cdmhost

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/cdm"
	"github.com/coredev-uk/sona-go/internal/playback/equalizer"
	"github.com/coredev-uk/sona-go/internal/playback/fmp4"
	"github.com/coredev-uk/sona-go/internal/playback/gst"
	"github.com/coredev-uk/sona-go/internal/playback/widevine"
)

// ChildMain turns the process into the CDM host when EnvChild is set: it
// enters the sandbox (on Linux this re-executes the process once, see
// enterSandbox), serves the parent on stdin/stdout and exits when stdin
// closes. Otherwise it returns immediately. Call it first thing in main.
func ChildMain() {
	if os.Getenv(EnvChild) != "1" {
		return
	}
	// Before the CDM or GStreamer load.
	sb := enterSandbox()
	os.Exit(runChild(sb))
}

func runChild(sb Sandbox) int {
	// The protocol owns the original stdout; anything else writing to it
	// (GStreamer, the CDM) is redirected to stderr so it cannot corrupt it.
	out, err := redirectStdout()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cdmhost:", err)
		return 1
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(os.Getenv(envLogLevel)))
	s := &server{
		log:        slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})),
		enc:        gob.NewEncoder(out),
		feeds:      make(chan request, 8),
		vfeeds:     make(chan request, 8),
		video:      newVideoState(),
		volume:     1,
		quit:       make(chan struct{}),
		sandbox:    sb,
		cdmOnly:    os.Getenv(envCDMOnly) == "1",
		rtReported: map[int]bool{},
	}
	if s.sandbox.Reason != "" {
		s.log.Warn("cdmhost: sandbox incomplete", "reason", s.sandbox.Reason)
	}
	go s.feeder()
	go s.monitor()
	go s.videoFeeder()
	go s.videoDecoder()
	go s.videoPresenter()
	dec := gob.NewDecoder(os.Stdin)
	for {
		var r request
		if err := dec.Decode(&r); err != nil {
			if !errors.Is(err, io.EOF) {
				s.log.Error("cdmhost: read request", "err", err)
			}
			break
		}
		switch r.Op {
		case opFeed:
			s.feeds <- r
			continue
		case opVideoFeed:
			s.vfeeds <- r
			continue
		case opContour:
			// Decoding a file takes a moment: the transport's requests
			// don't wait for it.
			go func() { s.reply(s.contour(r)) }()
			continue
		}
		s.reply(s.handle(r))
	}
	close(s.quit)
	s.shutdown()
	return 0
}

// server is the child's state. mu guards the playback fields; the CDM and
// pipeline are safe for concurrent use.
type server struct {
	log   *slog.Logger
	encMu sync.Mutex
	enc   *gob.Encoder
	feeds chan request
	// vfeeds and video: the current music video (child_video.go).
	vfeeds chan request
	video  *videoState
	quit   chan struct{}

	cdm     *widevine.CDM
	info    Info
	sandbox Sandbox // the child's part of the sandbox (sandbox_<os>.go)
	cdmOnly bool    // loads the CDM and nothing else (envCDMOnly)
	// levels: the parent asked for the band loudness of what plays (request.Levels).
	levels bool
	// clear: opInit made a clear host, which loads no CDM (request.Clear);
	// guarded by mu.
	clear bool

	rtMu       sync.Mutex
	rtReported map[int]bool // audio threads reported to the parent (reportAudioThreads)

	mu        sync.Mutex
	sink      string
	pipe      *gst.Pipeline
	sur       *gst.Surround     // plays the current track while it is Dolby Atmos E-AC-3 (child_surround.go)
	file      *gst.FilePipeline // the current library upload, if one plays (child_file.go)
	fs        fileState
	track     uint64
	init      *fmp4.Init
	start     time.Duration // media time feeding starts from (priming + position)
	duration  time.Duration // the current track's duration (Media.Duration)
	next      nextTrack     // the track queued to follow (opNext)
	volume    float64
	eq        equalizer.Curve // applied to every pipeline
	device    string          // output device for every pipeline (Options.Device); "" = default
	trackGain bool            // apply the track's Sound Check gain
	gain      float64         // the current track's Sound Check gain (0 = unity)
	match     float64         // the current track's loudness match (0 = unity)
	playing   bool            // wanted state
	started   bool            // audio advancing since the last Load/Play
	prev      time.Duration
	havePrev  bool
	ended     bool // EndOfTrack received for track
	buffering bool
	underrun  time.Time
	lastPos   time.Time
}

// nextTrack is the track queued to follow the current one; gen 0 for none.
type nextTrack struct {
	gen   uint64
	init  *fmp4.Init
	start time.Duration // media time feeding starts from (its priming)
	dur   time.Duration
	gain  float64
	match float64
	ended bool // EndOfTrack received
}

func (s *server) send(f frame) {
	s.encMu.Lock()
	defer s.encMu.Unlock()
	if err := s.enc.Encode(f); err != nil {
		s.log.Error("cdmhost: write", "err", err)
	}
}

func (s *server) reply(r reply) { s.send(frame{Reply: &r}) }
func (s *server) emit(ev Event) { s.send(frame{Event: &ev}) }

// reportAudioThreads sends the parent the audio threads (audioThreadIDs)
// not reported before, so it can ask for realtime scheduling for them (or,
// on Windows, read the scheduling they got), with the outcome of the
// child's own attempt (schedProbe): called whenever an output starts
// playing, which a rebuilt output may do with new threads.
func (s *server) reportAudioThreads() {
	tids := audioThreadIDs()
	s.rtMu.Lock()
	var fresh []int
	for _, tid := range tids {
		if !s.rtReported[tid] {
			s.rtReported[tid] = true
			fresh = append(fresh, tid)
		}
	}
	s.rtMu.Unlock()
	if len(fresh) > 0 {
		s.send(frame{Threads: &threadReport{TIDs: fresh, Probe: schedProbe()}})
	}
}

func fail(id uint64, err error) reply {
	r := reply{ID: id, Err: err.Error()}
	switch {
	case errors.Is(err, ErrStale), errors.Is(err, gst.ErrStale), errors.Is(err, gst.ErrFlushing), errors.Is(err, gst.ErrClosed):
		r.Code = codeStale
	case errors.Is(err, widevine.ErrNoUsable):
		r.Code = codeNoUsableKey
	case errors.Is(err, ErrEnded), errors.Is(err, gst.ErrEnded):
		r.Code = codeEnded
	case errors.Is(err, ErrSandbox):
		r.Code = codeSandbox
	case errors.Is(err, ErrCDMLoad):
		r.Code = codeCDMLoad
	}
	return r
}

func (s *server) handle(r request) reply {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ok := reply{ID: r.ID}
	var err error // of the requests that only succeed or fail
	switch r.Op {
	case opInit:
		s.sink, s.device, s.levels = r.Sink, r.Device, r.Levels
		if r.EQ != nil {
			s.eq = *r.EQ
		}
		info, err := s.open(r.CDMPath, r.Clear)
		if err != nil {
			rep := fail(r.ID, err)
			rep.Info = &info
			return rep
		}
		ok.Info = &info
		s.mu.Lock()
		s.clear = r.Clear && s.cdm == nil && !s.cdmOnly
		s.mu.Unlock()
	case opAudio:
		if err := gst.Init(); err != nil {
			return fail(r.ID, err)
		}
		ok.Info = &Info{PID: os.Getpid(), GStreamer: gst.Version(), Sandbox: s.sandbox}
	case opCert:
		err = s.cdmDo(func(c *widevine.CDM) error { return c.SetServerCertificate(ctx, r.Data) })
	case opSession:
		err = s.cdmDo(func(c *widevine.CDM) error {
			pssh, err := widevine.InitData(r.KID)
			if err != nil {
				return err
			}
			ok.Session, ok.Challenge, err = c.CreateSession(ctx, pssh)
			return err
		})
	case opUpdate:
		err = s.installLicense(ctx, r)
	case opCloseSession:
		err = s.cdmDo(func(c *widevine.CDM) error { return c.CloseSession(ctx, r.Session) })
	case opLoad:
		err = s.load(r)
	case opLoadFile:
		err = s.loadFile(r)
	case opFileData:
		err = s.feedFile(r)
	case opFileEnd:
		err = s.endFile(r)
	case opNext:
		err = s.queueNext(r)
	case opVideoLoad:
		err = s.loadVideo(ctx, r)
	case opVideoEnd:
		err = s.endVideo(r)
	case opEnd:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.surroundLocked() {
			if r.Track != s.track {
				return fail(r.ID, ErrStale)
			}
			s.ended = true
			if err := s.sur.EndOfStream(r.Track); err != nil {
				return fail(r.ID, err)
			}
			break
		}
		switch {
		case s.pipe == nil:
			return fail(r.ID, ErrStale)
		case r.Track == s.track:
			s.ended = true
		case r.Track == s.next.gen && r.Track != 0:
			s.next.ended = true
		default:
			return fail(r.ID, ErrStale)
		}
		if err := s.pipe.EndOfStream(r.Track); err != nil {
			return fail(r.ID, err)
		}
	case opPlay:
		s.mu.Lock()
		defer s.mu.Unlock()
		o := s.outLocked()
		if o == nil {
			return fail(r.ID, errors.New("cdmhost: nothing loaded"))
		}
		s.playing, s.started, s.havePrev, s.buffering = true, false, false, false
		if s.file != nil && !s.fs.prerolled {
			break // watchFile plays once prerolled
		}
		if err := o.Play(); err != nil {
			return fail(r.ID, err)
		}
	case opPause:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.playing, s.buffering = false, false
		if o := s.outLocked(); o != nil {
			if err := o.Pause(); err != nil {
				return fail(r.ID, err)
			}
			ok.Position, ok.HasPos = s.positionLocked()
		}
	case opStop:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.track, s.playing, s.started, s.ended, s.buffering = r.Track, false, false, false, false
		s.next = nextTrack{}
		s.stopVideo()
		s.closeFileLocked()
		s.stopSurroundLocked()
		if s.pipe != nil {
			s.pipe.Stop(r.Track)
			if err := s.pipe.Pause(); err != nil {
				return fail(r.ID, err)
			}
		}
	case opVolume:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.volume = r.Volume
		s.applyVolumeLocked()
	case opPosition:
		s.mu.Lock()
		defer s.mu.Unlock()
		ok.Position, ok.HasPos = s.positionLocked()
	case opEqualizer:
		if r.EQ == nil {
			return fail(r.ID, errors.New("cdmhost: equalizer request without settings"))
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.eq = *r.EQ
		if s.pipe != nil {
			s.pipe.SetEqualizer(s.eq.Pregain, s.eq.Gains)
		}
		if s.file != nil {
			s.file.SetEqualizer(s.eq.Pregain, s.eq.Gains)
		}
	case opTrackGain:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.trackGain = r.Enabled
		if s.pipe != nil {
			s.pipe.SetTrackGain(r.Enabled)
		}
		s.applyVolumeLocked()
	case opDevice:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.device = r.Device // later pipelines play there too
		if s.pipe != nil {
			// The output moves at once; decoding and the position carry on.
			if err := s.pipe.SetDevice(r.Device); err != nil {
				return fail(r.ID, err)
			}
		}
		if s.file != nil {
			if err := s.file.SetDevice(r.Device); err != nil {
				return fail(r.ID, err)
			}
		}
		if s.sur != nil {
			if err := s.sur.SetDevice(r.Device); err != nil {
				return fail(r.ID, err)
			}
		}
	default:
		return fail(r.ID, fmt.Errorf("cdmhost: unknown op %q", r.Op))
	}
	if err != nil {
		return fail(r.ID, err)
	}
	return ok
}

// cdmDo runs f on the CDM, which a clear host does not have.
func (s *server) cdmDo(f func(*widevine.CDM) error) error {
	if s.cdm == nil {
		return errors.New("cdmhost: CDM not initialised")
	}
	return f(s.cdm)
}

// installLicense passes a licence (or renewal) response to its session.
func (s *server) installLicense(ctx context.Context, r request) error {
	return s.cdmDo(func(c *widevine.CDM) error {
		if err := c.UpdateSession(ctx, r.Session, r.Data); err != nil {
			return err
		}
		// The expiry is the licence's duration as the CDM enforces it, for
		// checking Apple's renewal policy.
		exp := "none"
		if t := c.Expiry(r.Session); !t.IsZero() {
			exp = t.Format(time.RFC3339)
		}
		s.log.Debug("cdmhost: licence installed", "session", r.Session, "expiry", exp)
		return nil
	})
}

// open loads the CDM library at lib (the parent chose it: the downloaded
// CDM, internal/playback/cdm) and builds the output pipeline, unless the
// child only loads the CDM (cdmOnly). A clear host loads no CDM: it plays
// plain audio only (previews, uploads), and every CDM request fails. On
// Linux the CDM is loaded only under the seccomp filter that keeps it off
// the network (ErrSandbox; Sandbox.loadsCDM). A library that is missing
// or fails to load or initialise is ErrCDMLoad.
func (s *server) open(lib string, clear bool) (Info, error) {
	info := Info{PID: os.Getpid(), Sandbox: s.sandbox}
	if !s.cdmOnly {
		info.GStreamer = gst.Version()
	}
	if s.cdm != nil {
		return s.info, nil
	}
	if !clear {
		if lib == "" {
			return info, fmt.Errorf("%w: no CDM library given", ErrCDMLoad)
		}
		if st, err := os.Stat(lib); err != nil || !st.Mode().IsRegular() {
			return info, fmt.Errorf("%w: %s is not a readable file", ErrCDMLoad, lib)
		}
		info.CDMPath, info.CDMVersion = lib, cdm.LibraryVersion(lib)
		if !s.sandbox.loadsCDM() {
			return info, fmt.Errorf("%w: %s", ErrSandbox, s.sandbox.Reason)
		}
		c, err := widevine.Open(lib, s.log)
		if err != nil {
			return info, fmt.Errorf("%w: %w", ErrCDMLoad, err)
		}
		s.cdm = c
		info.CDMVersion, info.CDMInterface, info.HostInterface = c.Version(), c.Interface(), c.HostInterface()
		go func() {
			for m := range c.Messages() {
				s.emit(Event{Kind: EventMessage, Session: m.SessionID, Type: int(m.Type), Data: m.Data})
			}
		}()
		if s.cdmOnly {
			s.info = info
			return info, nil
		}
	}
	s.mu.Lock()
	err := s.ensurePipeline()
	if s.pipe != nil {
		info.Decoder, info.Sink = s.pipe.Decoder(), s.pipe.Sink()
	}
	s.mu.Unlock()
	s.info = info
	return info, err
}

// ensurePipeline builds the pipeline if there is none. Call with mu held.
func (s *server) ensurePipeline() error {
	if s.pipe != nil {
		return nil
	}
	if s.cdmOnly {
		return errors.New("cdmhost: this child only loads the CDM; it has no audio pipeline")
	}
	p, err := gst.New(gst.Options{Sink: s.sink, Device: s.device, Levels: s.levels, Log: s.log})
	if err != nil {
		return err
	}
	p.SetEqualizer(s.eq.Pregain, s.eq.Gains)
	p.SetTrackGain(s.trackGain)
	s.pipe = p
	s.applyVolumeLocked()
	go s.watch(p)
	if s.levels {
		go s.forwardLevels(p.Levels(), nil)
	}
	return nil
}

// applyVolumeLocked sets the output level: the user's volume, times the
// upload's Sound Check gain while that is on (the CDM pipeline's mixer
// applies each track's gain itself). Call with mu held.
func (s *server) applyVolumeLocked() {
	if s.pipe != nil {
		s.pipe.SetVolume(s.volume)
	}
	if s.file != nil || s.sur != nil {
		v := s.volume
		if s.trackGain && s.gain > 0 {
			v *= s.gain
		}
		if s.file != nil {
			s.file.SetVolume(v)
		}
		if s.sur != nil {
			s.sur.SetVolume(v) // the renderer's volume stops at 1: Sound Check turns down only
		}
	}
}

// positionLocked is the current track's position. Call with mu held.
func (s *server) positionLocked() (time.Duration, bool) {
	if s.file != nil {
		return s.file.Position()
	}
	if s.surroundLocked() {
		gen, pos, ok := s.sur.Position()
		if !ok || gen != s.track {
			return 0, false
		}
		return max(pos-s.init.Priming(), 0), true
	}
	if s.pipe == nil {
		return 0, false
	}
	gen, pos, ok := s.pipe.Position()
	if !ok || (gen != s.track && gen != s.next.gen) {
		return 0, false
	}
	return pos, true
}

// watch forwards pipeline events for p's lifetime.
func (s *server) watch(p *gst.Pipeline) {
	for ev := range p.Events() {
		switch ev.Kind {
		case gst.EventEOS:
			s.mu.Lock()
			track, ended := s.track, s.ended && s.pipe == p
			pos, _ := s.positionLocked()
			s.mu.Unlock()
			if ended {
				s.emit(Event{Kind: EventEnded, Track: track, Position: pos, At: time.Now()})
			}
		case gst.EventError:
			s.log.Error("cdmhost: pipeline error", "err", ev.Err, "track", ev.Gen)
			s.mu.Lock()
			track := s.track
			switch {
			case s.pipe != p:
			case ev.Gen != 0 && ev.Gen == s.next.gen:
				// The queued track failed to decode: the current one ends
				// as if nothing followed, and the parent plays on.
				track = ev.Gen
				s.next = nextTrack{}
				p.Unqueue()
			case ev.Gen == 0:
				// The output failed for good: rebuilt on the next Load.
				s.pipe, s.init = nil, nil
				go p.Close()
			}
			s.mu.Unlock()
			s.emit(Event{Kind: EventError, Track: track, Err: ev.Err.Error()})
		case gst.EventState:
			if ev.State == gst.StatePlaying {
				s.reportAudioThreads()
			}
		case gst.EventWarning:
			s.log.Warn("cdmhost: pipeline warning", "err", ev.Err)
		}
	}
}

// load starts a new track generation at r.Start, flushing whatever played
// or was queued.
func (s *server) load(r request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file != nil {
		if len(r.Data) == 0 {
			return s.seekFileLocked(r)
		}
		s.closeFileLocked()
	}
	in, dur, gain, match := s.init, s.duration, s.gain, s.match
	if len(r.Data) > 0 { // a new track; a seek keeps the track's
		var err error
		if in, err = fmp4.ParseInit(r.Data); err != nil {
			return err
		}
		dur, gain, match = r.Duration, r.Gain, r.Match
	}
	if in == nil {
		return errors.New("cdmhost: load without init segment")
	}
	if err := checkScheme(in); err != nil {
		return err
	}
	if isSurround(in) {
		return s.loadSurround(r, in, dur, gain)
	}
	s.stopSurroundLocked()
	if err := s.ensurePipeline(); err != nil {
		return err
	}
	t := gstTrack(r.Track, in, dur, gain, match)
	t.Start = r.Start
	s.track, s.init, s.start, s.duration, s.gain, s.match = r.Track, in, t.Priming+r.Start, dur, gain, match
	s.stopVideo() // a video's LoadVideo follows its Load
	s.next = nextTrack{}
	s.started, s.havePrev, s.ended, s.buffering = false, false, false, false
	s.pipe.Load(t)
	if s.playing {
		return s.pipe.Play()
	}
	return s.pipe.Pause()
}

// gstTrack describes a track to the pipeline. Its priming is trimmed only
// with a known duration (a VOD track; live streams play every sample).
func gstTrack(gen uint64, in *fmp4.Init, dur time.Duration, gain, match float64) gst.Track {
	t := gst.Track{
		Gen:      gen,
		Caps:     gst.Caps{AudioConfig: in.AudioConfig, Rate: in.SampleRate, Channels: in.Channels},
		Duration: dur,
		Gain:     gain,
		Match:    match,
	}
	if dur > 0 {
		t.Priming = in.Priming()
	}
	return t
}

// queueNext queues r.Track to follow the current track (track 0: drop
// the queued one).
func (s *server) queueNext(r request) error {
	var in *fmp4.Init
	if r.Track != 0 {
		var err error
		if in, err = fmp4.ParseInit(r.Data); err != nil {
			return err
		}
		if err := checkScheme(in); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.surroundLocked() || isSurround(in) {
		// The system's renderer joins nothing: no gapless, no crossfade.
		// The parent plays the next track when this one ends.
		if r.Track == 0 && s.pipe != nil {
			s.next = nextTrack{}
			s.pipe.Unqueue()
			return nil
		}
		return ErrEnded
	}
	if s.pipe == nil || s.file != nil {
		return ErrEnded
	}
	if r.Track == 0 {
		s.next = nextTrack{}
		s.pipe.Unqueue()
		return nil
	}
	t := gstTrack(r.Track, in, r.Duration, r.Gain, r.Match)
	if err := s.pipe.Queue(t, r.Fade); err != nil {
		s.next = nextTrack{}
		return err
	}
	s.next = nextTrack{gen: r.Track, init: in, start: t.Priming, dur: r.Duration, gain: r.Gain, match: r.Match}
	return nil
}

// feeder decrypts and queues fragments in arrival order.
func (s *server) feeder() {
	var scratch feedScratch
	for {
		select {
		case r := <-s.feeds:
			if err := s.feed(r, &scratch); err != nil {
				s.reply(fail(r.ID, err))
			} else {
				s.reply(reply{ID: r.ID})
			}
		case <-s.quit:
			return
		}
	}
}

// feedScratch is reused between fragments to avoid per-sample allocation.
type feedScratch struct {
	bufs []widevine.Buffer
	out  []pending
	ivs  [][16]byte
}

// pending is one access unit on its way to the pipeline.
type pending struct {
	buf      gst.Buffer
	pts, dur time.Duration
	dec      int // index into feedScratch.bufs, -1 when the sample is clear
}

// preroll is how much audio before the segment start is decoded and then
// clipped, so the decoder's overlap state is primed at the target.
const preroll = 50 * time.Millisecond

// cbcsPattern is the scheme in's samples are encrypted with: whether it is
// cbcs and, if so, its crypt:skip pattern. A cbcs track with no pattern
// (tenc v0, typical for audio) encrypts every block.
func cbcsPattern(in *fmp4.Init) (cbcs bool, crypt, skip uint8) {
	cbcs = in.Scheme == "cbcs"
	crypt, skip = in.CryptByte, in.SkipByte
	if cbcs && crypt == 0 && skip == 0 {
		crypt = 1
	}
	return cbcs, crypt, skip
}

// checkScheme rejects encryption the feeder cannot decrypt.
func checkScheme(in *fmp4.Init) error {
	if in.Protected && in.Scheme != "cenc" && in.Scheme != "cbcs" {
		return fmt.Errorf("cdmhost: unsupported encryption scheme %q", in.Scheme)
	}
	return nil
}

// switchInit adopts a stream's new init segment (a live programme
// boundary) for the following fragments of the same track, without
// flushing what is queued. The audio configuration must not change.
func (s *server) switchInit(r request) error {
	in, err := fmp4.ParseInit(r.Init)
	if err != nil {
		return err
	}
	if err := checkScheme(in); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Track != s.track || s.init == nil {
		return ErrStale
	}
	if !bytes.Equal(in.AudioConfig, s.init.AudioConfig) {
		return errors.New("cdmhost: audio configuration changed mid-stream")
	}
	s.init = in
	return nil
}

// feed decrypts one fragment with the CDM straight into GStreamer buffers
// and pushes them, blocking while the pipeline queue is full. A stream
// fragment may carry a new init segment (applied first) and a Shift
// subtracted from its timestamps, which maps them onto the track timeline.
func (s *server) feed(r request, sc *feedScratch) error {
	if len(r.Init) > 0 {
		if err := s.switchInit(r); err != nil {
			return err
		}
	}
	s.mu.Lock()
	in, start, pipe, sur := s.init, s.start, s.pipe, s.sur
	switch {
	case r.Track == s.track:
	case r.Track == s.next.gen && r.Track != 0:
		in, start = s.next.init, s.next.start
	default:
		in = nil
	}
	s.mu.Unlock()
	if in == nil {
		return ErrStale
	}
	// An Atmos track goes to the system's renderer, the rest to the mixer.
	var push func(gen uint64, b gst.Buffer, n int, pts, dur time.Duration) error
	switch {
	case isSurround(in) && sur != nil:
		push = sur.Push
	case !isSurround(in) && pipe != nil:
		push = pipe.Push
	default:
		return ErrStale
	}
	samples, err := fmp4.ParseFragment(r.Data, in)
	if err != nil {
		return err
	}
	toDur := func(units int64) time.Duration { return fmp4.Time(units, in.Timescale) }
	cbcs, crypt, skip := cbcsPattern(in)
	kid := in.KID
	if len(r.KID) == 16 {
		kid = r.KID
	}
	sc.bufs, sc.out = sc.bufs[:0], sc.out[:0]
	if cap(sc.ivs) < len(samples) {
		sc.ivs = make([][16]byte, len(samples))
	}
	for i := range samples {
		smp := &samples[i]
		pts, dur := toDur(smp.PTS())-r.Shift, toDur(int64(smp.Duration))
		if pts+dur < start-preroll || len(smp.Data) == 0 {
			continue
		}
		p := pending{buf: gst.Alloc(len(smp.Data)), pts: pts, dur: dur, dec: -1}
		if !smp.Encrypted() {
			copy(p.buf.Data, smp.Data)
		} else {
			p.dec = len(sc.bufs)
			sc.bufs = append(sc.bufs, widevine.Buffer{
				KeyID:       kid,
				IV:          fmp4.PaddedIV(&sc.ivs[i], smp.IV),
				Subsamples:  smp.Subsamples,
				Data:        smp.Data,
				Out:         p.buf.Data,
				Timestamp:   pts,
				CBCS:        cbcs,
				CryptBlocks: crypt,
				SkipBlocks:  skip,
			})
		}
		sc.out = append(sc.out, p)
	}
	freeFrom := func(i int) {
		for _, p := range sc.out[i:] {
			p.buf.Free()
		}
	}
	if len(sc.bufs) > 0 {
		if s.cdm == nil {
			freeFrom(0)
			return errors.New("cdmhost: CDM not initialised")
		}
		if err := s.cdm.Decrypt(sc.bufs); err != nil {
			freeFrom(0)
			return err
		}
	}
	for i, p := range sc.out {
		n := len(p.buf.Data)
		if p.dec >= 0 {
			n = sc.bufs[p.dec].N
		}
		if err := push(r.Track, p.buf, n, p.pts, p.dur); err != nil {
			freeFrom(i + 1)
			return err
		}
	}
	return nil
}

// monitor detects first audio, periodic position, and underruns.
func (s *server) monitor() {
	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-s.quit:
			return
		case <-t.C:
			if ev, ok := s.tick(); ok {
				s.emit(ev)
			}
		}
	}
}

const (
	positionEvery  = 5 * time.Second
	underrunAfter  = 100 * time.Millisecond
	resumeBuffered = 2 * time.Second
)

// tick samples the playback state. Events carry the time the position was
// read, not the tick's: under load the monitor runs late, and the parent
// takes Position as exact at At.
func (s *server) tick() (Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.outLocked()
	if !s.playing || o == nil {
		return Event{}, false
	}
	if s.file == nil && s.next.gen != 0 {
		if gen, pos, ok := s.pipe.Position(); ok && gen == s.next.gen {
			now := time.Now()
			// The queued track is heard: it is current from here on.
			n := s.next
			s.track, s.init, s.start, s.duration, s.gain, s.match, s.ended = n.gen, n.init, n.start, n.dur, n.gain, n.match, n.ended
			s.next = nextTrack{}
			s.started, s.lastPos, s.underrun = true, now, time.Time{}
			return Event{Kind: EventAdvance, Track: n.gen, Position: pos, At: now}, true
		}
	}
	pos, ok := s.positionLocked()
	now := time.Now()
	if !s.started {
		if !ok {
			return Event{}, false
		}
		if !s.havePrev {
			s.prev, s.havePrev = pos, true
			return Event{}, false
		}
		if pos <= s.prev {
			return Event{}, false
		}
		s.started, s.lastPos = true, now
		ev := Event{Kind: EventStarted, Track: s.track, Position: pos, At: now}
		if s.file != nil {
			ev.Duration, _ = s.file.Duration()
			s.fs.durSent = ev.Duration > 0
		}
		return ev, true
	}
	if s.file != nil && !s.fs.durSent && ok {
		// Some formats (MP3 without a header) know their length only
		// after a while: report it as soon as it is.
		if d, known := s.file.Duration(); known {
			s.fs.durSent, s.lastPos = true, now
			return Event{Kind: EventPosition, Track: s.track, Position: pos, At: now, Duration: d}, true
		}
	}
	var queued time.Duration
	switch {
	case s.file != nil:
		queued = s.fileQueuedLocked()
	case s.surroundLocked():
		queued = s.sur.Queued(s.track)
	default:
		queued = s.pipe.Queued(s.track)
	}
	switch {
	case s.buffering && (queued >= resumeBuffered || s.ended):
		s.buffering = false
		_ = o.Play()
		s.started, s.havePrev = false, false // re-anchor with EventStarted
		return Event{Kind: EventBuffering, Track: s.track, Position: pos, At: now}, true
	case !s.buffering && !s.ended && queued == 0:
		if s.underrun.IsZero() {
			s.underrun = now
		}
		if now.Sub(s.underrun) >= underrunAfter {
			s.buffering, s.underrun = true, time.Time{}
			_ = o.Pause()
			return Event{Kind: EventBuffering, Track: s.track, Position: pos, At: now, Buffering: true}, true
		}
	default:
		s.underrun = time.Time{}
	}
	if !s.buffering && ok && now.Sub(s.lastPos) >= positionEvery {
		s.lastPos = now
		return Event{Kind: EventPosition, Track: s.track, Position: pos, At: now}, true
	}
	return Event{}, false
}

func (s *server) shutdown() {
	s.mu.Lock()
	p, sur := s.pipe, s.sur
	s.pipe, s.sur = nil, nil
	if s.file != nil {
		s.file.Close()
		s.file = nil
	}
	s.mu.Unlock()
	s.closeVideo()
	if p != nil {
		p.Close()
	}
	if sur != nil {
		sur.Close()
	}
	if s.cdm != nil {
		_ = s.cdm.Close()
	}
}

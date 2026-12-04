//go:build linux || (cgo && (darwin || windows))

package cdmhost

import (
	"errors"
	"fmt"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/fmp4"
	"github.com/coredev-uk/sona-go/internal/playback/gst"
)

// A Dolby Atmos track (Apple's E-AC-3 rendition) is not decoded here: its
// decrypted access units go, still compressed, to the system's own renderer
// (gst.Surround: macOS's AVSampleBufferAudioRenderer, which decodes the
// objects and spatialises them for the output in use). It is the child that
// hands them over, like every other sample: the audio never leaves this
// process but through the operating system's audio output. What the mixer
// gives the AAC tracks is not available to it: no gapless join or crossfade
// (a queued next track is refused, and the parent plays it when this one
// ends), no equaliser, and Sound Check only turns it down.

// isSurround reports whether in is a stream gst.Surround plays.
func isSurround(in *fmp4.Init) bool { return in != nil && in.Codec == fmp4.CodecEAC3 }

// surroundLocked reports whether the current track plays through the system's
// renderer. Call with mu held.
func (s *server) surroundLocked() bool { return s.sur != nil && s.file == nil && isSurround(s.init) }

// ensureSurround builds the renderer if there is none. Call with mu held.
func (s *server) ensureSurround() error {
	if s.sur != nil {
		return nil
	}
	if s.cdmOnly {
		return errors.New("cdmhost: this child only loads the CDM; it has no audio output")
	}
	if s.sink != "" && !gst.IsSystemSink(s.sink) {
		// A test or a tool asked for a null or file sink to keep the audio
		// out of the room: the renderer plays to the system output only.
		return fmt.Errorf("cdmhost: the Atmos path plays only through the system's renderer, not %s: %w", s.sink, errors.ErrUnsupported)
	}
	p, err := gst.NewSurround(gst.Options{Device: s.device, Levels: s.levels})
	if err != nil {
		return err
	}
	s.sur = p
	s.applyVolumeLocked()
	go s.watchSurround(p)
	if s.levels {
		go s.forwardLevels(p.Levels(), func() (uint64, bool) {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.track, s.sur == p && s.surroundLocked()
		})
	}
	return nil
}

// loadSurround starts the Atmos track r at r.Start in the system's renderer,
// silencing the mixer. Call with mu held.
func (s *server) loadSurround(r request, in *fmp4.Init, dur time.Duration, gain float64) error {
	if err := s.ensureSurround(); err != nil {
		return err
	}
	start := in.Priming() + r.Start
	st := gst.SurroundStream{Config: in.AudioConfig, Rate: in.SampleRate, Channels: in.Channels}
	if err := s.sur.Load(r.Track, st, start); err != nil {
		return err
	}
	if s.pipe != nil { // what the mixer had queued must not sound over it
		s.pipe.Stop(r.Track)
		if err := s.pipe.Pause(); err != nil {
			return err
		}
	}
	s.track, s.init, s.start, s.duration, s.gain = r.Track, in, start, dur, gain
	s.stopVideo()
	s.next = nextTrack{}
	s.started, s.havePrev, s.ended, s.buffering = false, false, false, false
	s.applyVolumeLocked()
	if s.playing {
		return s.sur.Play()
	}
	return s.sur.Pause()
}

// stopSurroundLocked silences the system's renderer, if it plays.
func (s *server) stopSurroundLocked() {
	if s.sur != nil {
		s.sur.Stop()
	}
}

// watchSurround forwards the renderer's events for p's lifetime: the end of
// the track, and a failure of the renderer.
func (s *server) watchSurround(p *gst.Surround) {
	for ev := range p.Events() {
		switch ev.Kind {
		case gst.EventEOS:
			s.mu.Lock()
			track, ended := s.track, s.ended && s.sur == p && s.surroundLocked()
			pos, _ := s.positionLocked()
			s.mu.Unlock()
			if ended {
				s.emit(Event{Kind: EventEnded, Track: track, Position: pos, At: time.Now()})
			}
		case gst.EventError:
			s.log.Error("cdmhost: Atmos renderer error", "err", ev.Err, "track", ev.Gen)
			s.mu.Lock()
			track := s.track
			s.mu.Unlock()
			s.emit(Event{Kind: EventError, Track: track, Err: ev.Err.Error()})
		}
	}
}

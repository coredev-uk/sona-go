//go:build linux || (cgo && (darwin || windows))

package cdmhost

import (
	"errors"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/gst"
	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// Library uploads are plain files (MP3, AAC, ALAC) the parent streams to
// the child as they download (LoadFile, FeedFile, EndOfFile). They play
// through their own gst.FilePipeline, which decodes with decodebin and
// shares the output processing (equaliser, volume) with the CDM pipeline;
// one of the two plays at a time. A Load without an init segment while a
// file is current seeks within it. A live broadcaster's stream (LoadFile
// with size gst.Live) takes the same path, without length or seeking.

// output is what the transport controls drive: the CDM pipeline or the
// file pipeline, whichever plays the current track.
type output interface {
	Play() error
	Pause() error
	SetVolume(v float64)
	SetEqualizer(pregain float64, bands [gst.EQBands]float64)
}

// outLocked returns the current output, or nil. Call with mu held.
func (s *server) outLocked() output {
	if s.file != nil {
		return s.file
	}
	if s.surroundLocked() {
		return s.sur
	}
	if s.pipe != nil {
		return s.pipe
	}
	return nil
}

// fileState is the current upload's progress; guarded by server.mu.
type fileState struct {
	track     uint64        // generation its bytes are fed under (LoadFile's)
	prerolled bool          // the pipeline reached PAUSED: seeks are possible
	seek      time.Duration // seek to make once prerolled; -1 for none
	complete  bool          // every byte was fed
	durSent   bool          // the parent was told the duration
	live      bool          // a live stream (gst.Live)
}

// fileLowWater is how many bytes past the demuxer's read position count
// as buffered audio for the underrun detector.
const fileLowWater = 64 << 10

// loadFile makes r.Track a plain file of r.Size bytes (gst.Live: a live
// stream) played from r.Start.
func (s *server) loadFile(r request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeFileLocked()
	s.next = nextTrack{}
	if s.pipe != nil { // silence the CDM pipeline; the next Load reuses it
		s.pipe.Stop(r.Track)
		_ = s.pipe.Pause()
	}
	f, err := gst.NewFile(gst.Options{Sink: s.sink, Device: s.device, Levels: s.levels}, r.Size)
	if err != nil {
		return err
	}
	f.SetEqualizer(s.eq.Pregain, s.eq.Gains)
	s.file = f
	s.fs = fileState{track: r.Track, seek: -1, live: r.Size == gst.Live}
	if r.Start > 0 {
		s.fs.seek = r.Start
	}
	s.track, s.start, s.init, s.gain = r.Track, r.Start, nil, r.Gain
	s.stopVideo()
	s.started, s.havePrev, s.ended, s.buffering = false, false, false, false
	s.applyVolumeLocked()
	go s.watchFile(f)
	if s.levels {
		go s.forwardLevels(f.Levels(), func() (uint64, bool) {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.track, s.file == f
		})
	}
	return f.Pause() // prerolls; watchFile seeks and plays from there
}

// seekFileLocked handles a Load without init segment while a file plays:
// a seek within it as generation r.Track. Call with mu held.
func (s *server) seekFileLocked(r request) error {
	s.track, s.start = r.Track, r.Start
	s.started, s.havePrev, s.ended, s.buffering = false, false, false, false
	if !s.fs.prerolled {
		s.fs.seek = r.Start
		return nil
	}
	if err := s.file.Seek(r.Start); err != nil {
		return err
	}
	if s.playing {
		return s.file.Play()
	}
	return nil
}

func (s *server) feedFile(r request) error {
	s.mu.Lock()
	f, track := s.file, s.fs.track
	s.mu.Unlock()
	if f == nil || r.Track != track {
		return ErrStale
	}
	if err := f.Feed(r.Offset, r.Data); err != nil {
		if errors.Is(err, gst.ErrClosed) {
			return ErrStale
		}
		return err
	}
	return nil
}

func (s *server) endFile(r request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil || r.Track != s.fs.track {
		return ErrStale
	}
	s.fs.complete = true
	s.file.Complete()
	return nil
}

// contourTimeout bounds the decoding of a file whose contour is asked for:
// a 30-second preview decodes in a fraction of a second.
const contourTimeout = 10 * time.Second

// contour answers opContour: how loud the whole plain file r.Data is over
// time, for at most r.Duration of it (gst.Contour). Only a clear host
// measures: it holds no CDM, so nothing it decodes was ever protected.
func (s *server) contour(r request) reply {
	s.mu.Lock()
	clear := s.clear
	s.mu.Unlock()
	if !clear {
		return fail(r.ID, errors.New("cdmhost: only a clear host measures a file's loudness"))
	}
	c, err := gst.Contour(r.Data, r.Duration, contourTimeout)
	if err != nil {
		return fail(r.ID, err)
	}
	return reply{ID: r.ID, Contour: c}
}

// closeFileLocked drops the file pipeline. Call with mu held.
func (s *server) closeFileLocked() {
	if s.file != nil {
		go s.file.Close()
		s.file = nil
	}
}

// fileQueuedLocked estimates the audio buffered ahead in a file for the
// underrun detector: plenty once it is complete or well ahead of the
// demuxer, none when the demuxer has caught up with the download. A live
// stream's unread bytes are timed at the rate of the part played so far.
func (s *server) fileQueuedLocked() time.Duration {
	if s.fs.complete {
		return resumeBuffered
	}
	have, _, pos := s.file.Level()
	if s.fs.live {
		if have <= pos {
			return 0
		}
		played, ok := s.file.Position()
		if !ok || pos <= 0 || played < time.Second {
			return resumeBuffered // too early to know the rate
		}
		return time.Duration(float64(have-pos) / float64(pos) * float64(played))
	}
	if have-pos > fileLowWater {
		return resumeBuffered
	}
	return 0
}

// watchFile forwards file pipeline events for f's lifetime.
func (s *server) watchFile(f *gst.FilePipeline) {
	for ev := range f.Events() {
		switch ev.Kind {
		case gst.EventAsyncDone:
			s.mu.Lock()
			if s.file == f && !s.fs.prerolled {
				s.fs.prerolled = true
				if pos := s.fs.seek; pos >= 0 {
					s.fs.seek = -1
					if err := f.Seek(pos); err != nil {
						s.log.Warn("cdmhost: file seek", "err", err)
					}
				}
				if s.playing && !s.buffering {
					_ = f.Play()
				}
			}
			s.mu.Unlock()
		case gst.EventEOS:
			s.mu.Lock()
			// The source never ends before every byte arrived, so an end
			// with bytes still missing is the demuxer's own (a seek past
			// the end): the track has ended either way.
			track, ended := s.track, s.file == f
			pos, _ := f.Position()
			s.mu.Unlock()
			if ended {
				s.emit(Event{Kind: EventEnded, Track: track, Position: pos, At: time.Now()})
			}
		case gst.EventError:
			s.log.Error("cdmhost: file pipeline error", "err", ev.Err)
			s.mu.Lock()
			track, current := s.track, s.file == f
			if current {
				s.closeFileLocked()
			}
			s.mu.Unlock()
			if current {
				s.emit(Event{Kind: EventError, Track: track, Err: ev.Err.Error()})
			}
		case gst.EventState:
			if ev.State == gst.StatePlaying {
				s.reportAudioThreads()
			}
		case gst.EventWarning:
			s.log.Warn("cdmhost: file pipeline warning", "err", ev.Err)
		}
	}
}

// forwardLevels sends the parent each batch of band loudness ch delivers
// until it closes: three bytes per 20 ms of what plays, and nothing else of
// the audio. A file's or an Atmos stream's batches (own non-nil) are of that
// player's own timeline and carry no track: own says the one current while the
// player is, and whether it is, and they are dropped once it is not (a later
// upload's levels must not be taken for its predecessor's). The CDM
// pipeline's carry the generation of the track they measured.
func (s *server) forwardLevels(ch <-chan levels.Batch, own func() (track uint64, current bool)) {
	for b := range ch {
		if own != nil {
			track, current := own()
			if !current {
				continue
			}
			b.Track = track
		}
		s.send(frame{Levels: &b})
	}
}

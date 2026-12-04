// Package playback defines the contract between Sona's playback coordinator
// and an engine that renders one Apple Music track at a time.
//
// The coordinator owns the queue; an engine only loads, plays, pauses, seeks
// and reports on the current item. The engine on Linux is
// internal/playback/native (Widevine CDM host + GStreamer); a platform or
// build without one runs Unsupported, whose every command fails with
// ErrUnsupported.
package playback

import (
	"context"
	"math"
	"time"
)

// State is an engine's playback state.
type State string

const (
	StateIdle    State = "idle"    // nothing loaded
	StateLoading State = "loading" // fetching playback info, licence or first segment
	StatePlaying State = "playing"
	StatePaused  State = "paused"
	StateEnded   State = "ended" // current item played to the end
	StateError   State = "error" // current item failed; see Status.Err
)

// Status is a snapshot of the engine. Position is exact at UpdatedAt; while
// State is StatePlaying, callers extrapolate (Position + time.Since(UpdatedAt))
// instead of polling.
type Status struct {
	State     State
	ItemID    string // Apple catalog song ID ("1440..."), or library ID ("i....")
	Position  time.Duration
	Duration  time.Duration
	Volume    float64 // 0..1, the slider position (see VolumeGain)
	UpdatedAt time.Time
	Err       string // set with StateError
	// Preview: the item plays as Apple's 30-second preview of the song
	// (plain AAC, no DRM, no licence), not the full track. A preview is
	// not a play: nothing reports it (play activity, history, scrobbles).
	Preview bool
	// Spatial: the item plays as its Spatial Audio rendition (Apple's
	// binaural headphone mix of the Dolby Atmos master), not the stereo
	// stream.
	Spatial bool
	// SpatialMiss says why a song that Apple lists with a Spatial Audio or
	// Atmos trait plays the stereo stream although Spatial Audio is on: one
	// of the Spatial* codes below. It is "" while the song plays spatial,
	// when the setting is off, for a song with neither trait, for anything
	// that is not a song, and when the lookup of the traits failed (nothing
	// is known then).
	SpatialMiss string
	// OnAir is what a live broadcaster says is on air now (its stream's
	// metadata, as heard: ICY titles, ID3 tags, playlist titles); zero
	// when it says nothing.
	OnAir OnAir
	// Info is what is known about the live broadcaster being heard, beyond
	// what it names on air (TuneIn's profile of a TuneIn station); zero
	// when nothing is.
	Info StationInfo
}

// Status.SpatialMiss codes.
const (
	// SpatialNoMix: Apple lists the song with a Spatial Audio mix but
	// publishes none Sona can play.
	SpatialNoMix = "no_mix"
	// SpatialAppleOnly: Apple keeps the song's mix for its own apps
	// (FairPlay-only keys, or its licence server refused the licence).
	SpatialAppleOnly = "apple_only"
	// SpatialUnavailable: anything else went wrong, a network or catalogue
	// failure for one.
	SpatialUnavailable = "unavailable"
)

// PositionAt extrapolates Position to now: while playing it advances by
// the time since UpdatedAt, clamped to Duration (when known) and never
// negative.
func (s Status) PositionAt(now time.Time) time.Duration {
	p := s.Position
	if s.State == StatePlaying {
		p += now.Sub(s.UpdatedAt)
	}
	if s.Duration > 0 {
		p = min(p, s.Duration)
	}
	return max(p, 0)
}

// OnAir is a live broadcaster's now-playing metadata, as the stream gives
// it (or, for a station whose stream carries none, as TuneIn does). Artist
// is set when the source names it separately or the ICY line is "Artist -
// Title"; otherwise Title is the whole line. Art is Apple's artwork
// template ({w}x{h}) for the song when the catalog has it, else "".
type OnAir struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Art    string `json:"art"`
}

// StationInfo is what TuneIn says about a broadcaster it serves.
type StationInfo struct {
	Description string `json:"description"`
	Genre       string `json:"genre"`
	Location    string `json:"location"`
	Website     string `json:"website"` // an http(s) URL, or ""
}

// ClampVolume clamps a volume to [0, 1]. NaN, which min and max pass
// through and which a D-Bus or webview caller can send, becomes 0.
func ClampVolume(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return min(max(v, 0), 1)
}

// The volume curve (VolumeGain). The slider is linear in decibels: unity
// (0 dB, the decoded audio untouched) at UnitySlider, rising to MaxBoostDB
// at the top, falling at SlopeDB per unit of slider below. A boosted signal
// is made safe by the limiter at the end of the output (internal/playback/
// limiter), so loud masters are limited rather than clipped.
const (
	// UnitySlider is the slider position (and the default volume) that
	// plays the decoded audio at its own level.
	UnitySlider = 0.8
	// MaxBoostDB is the gain at slider position 1, in dB.
	MaxBoostDB = 6.0
	// SlopeDB is dB per unit of slider below UnitySlider: half way (0.5)
	// is −18 dB, as the cubic curve it replaced; the bottom, −48 dB.
	SlopeDB = 60.0
	// fadeSlider is the slider position below which the gain also falls
	// linearly to silence, so that the lowest position before zero is not
	// a step from −45 dB to nothing.
	fadeSlider = 0.05
)

// VolumeDB is the gain VolumeGain applies at slider position v, in dB
// (−Inf at 0). Out-of-range and NaN volumes are clamped (ClampVolume).
func VolumeDB(v float64) float64 {
	return 20 * math.Log10(VolumeGain(v))
}

// VolumeGain maps a volume (the slider position, 0..1, as shown in the UI,
// stored in the settings and exposed as MPRIS Volume) to the linear
// amplitude gain an engine applies: dB-linear, so equal slider steps are
// equal loudness steps, with 0 dB at UnitySlider (80%) and +MaxBoostDB (6 dB,
// ×1.995) at 1:
//
//	slider   5%    25%    50%    75%    80%   90%    100%
//	dB      −45    −33    −18    −3     0     +3     +6
//
// 0 is silent. Out-of-range and NaN volumes are clamped (ClampVolume).
func VolumeGain(v float64) float64 {
	v = ClampVolume(v)
	if v == 0 {
		return 0
	}
	if math.Abs(v-UnitySlider) < 1e-6 {
		return 1 // exactly: no multiplication of the samples
	}
	db := MaxBoostDB * (v - UnitySlider) / (1 - UnitySlider)
	if v < UnitySlider {
		db = SlopeDB * (v - UnitySlider)
	}
	g := math.Pow(10, db/20)
	if v < fadeSlider {
		g *= v / fadeSlider
	}
	return g
}

// EventKind classifies an Event.
type EventKind string

const (
	EventState EventKind = "state" // State, Position or Volume changed
	EventItem  EventKind = "item"  // a new item became current
	EventError EventKind = "error" // playback failed; Status.Err has details
	EventAuth  EventKind = "auth"  // Apple rejected the credentials (401/403)
	// EventAdvance: the current item played out and the engine continued
	// with the armed Next by itself (gapless or crossfading). Status is the
	// new item's; no StateEnded is reported for the previous one.
	EventAdvance EventKind = "advance"
)

// Next is the item an engine continues with, without a gap, when the
// current one plays out.
type Next struct {
	ID string
	// Gapless forbids a crossfade into this item: it joins sample-exact
	// (the following track of the same album).
	Gapless bool
}

// Event is emitted on Engine.Events. Status is the snapshot after the change.
type Event struct {
	Kind   EventKind
	Status Status
}

// SendLatest sends ev on ch, dropping the oldest unread event when ch is
// full so the latest is never lost. Call it from one sender at a time
// (under the sender's lock).
func SendLatest(ch chan Event, ev Event) {
	for {
		select {
		case ch <- ev:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
	}
}

// Engine renders one track at a time.
type Engine interface {
	// Play loads id and starts it at start, replacing the current item.
	Play(ctx context.Context, id string, start time.Duration) error
	// Preload prepares id (playback info, licence, first segment) so a later
	// Play starts without network round-trips. It never interrupts playback.
	Preload(ctx context.Context, id string) error
	// SetNext arms next to follow the current item seamlessly (EventAdvance
	// reports the switch); a zero Next disarms. Play and Stop disarm; Seek,
	// Pause and Resume keep the arm. It never blocks on the host or the
	// network and never calls back into the caller.
	SetNext(next Next)
	Pause(ctx context.Context) error
	Resume(ctx context.Context) error
	Seek(ctx context.Context, pos time.Duration) error
	SetVolume(ctx context.Context, v float64) error
	// Stop unloads the current item and returns to StateIdle.
	Stop(ctx context.Context) error
	Status() Status
	// Events delivers changes until Close. Slow receivers miss
	// intermediate state events, never the latest one.
	Events() <-chan Event
	// Capabilities reports what the engine supports beyond playing; it
	// never changes over the engine's life and never blocks.
	Capabilities() Capabilities
	Close() error
}

// HostHolder is an Engine that plays in a process of its own (the CDM host)
// and can be made to let go of it. Sona holds the host while an update or a
// restore replaces the install's files on Windows: a host that outlived the
// swap would load the other version's plugins from lib\ as it needs them.
type HostHolder interface {
	// HoldHost pauses the current item and ends the host process, and any
	// other child the engine runs, now rather than after the idle timeout,
	// returning once they have exited. Until release is called no host is
	// started: a command that needs one fails with an error. The item stays
	// current, paused where it was, so that after release a Resume or Play
	// starts a new host as it does after an idle shutdown. release may be
	// called more than once. Where there is no host it only holds.
	HoldHost(ctx context.Context) (release func(), err error)
}

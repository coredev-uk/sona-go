package config

import (
	"math"
	"slices"
	"strings"

	"github.com/coredev-uk/sona-go/internal/playback/equalizer"
)

// Audio is output processing and routing in the playback host.
type Audio struct {
	// Equalizer is the 10-band equaliser.
	Equalizer Equalizer `json:"equalizer"`
	// OutputDevice is the output to play to: a PipeWire sink's node.name
	// on Linux, a Core Audio device UID on macOS; empty follows the system
	// default.
	OutputDevice string `json:"outputDevice"`
	// SoundCheck plays every track at about the same loudness, from the
	// loudness Apple measured for it (or an upload's own Sound Check tag).
	SoundCheck bool `json:"soundCheck"`
	// SpatialAudio plays a song's Spatial Audio mix (Apple's render of its
	// Dolby Atmos master) where Apple licenses it for Sona, and the stereo
	// stream otherwise. Off by default. Which mix is SpatialOutput's; the
	// two together are the one choice Settings shows (SpatialMode).
	SpatialAudio bool `json:"spatialAudio"`
	// SpatialOutput is the mix SpatialAudio plays: Apple's binaural
	// headphone render, its stereo fold-down for speakers, or whichever
	// suits the output in use. A separate key, so that a settings file
	// written before it keeps its meaning (a true spatialAudio is
	// Automatic) and an older Sona reading a newer file still finds a bool.
	SpatialOutput SpatialOutput `json:"spatialOutput"`
}

// SpatialOutput says which of a song's Spatial Audio mixes plays.
type SpatialOutput string

// The SpatialOutput values.
const (
	// SpatialOutputAutomatic plays the binaural mix on headphones and the
	// stereo fold-down on speakers and on an output of unknown kind (the
	// default).
	SpatialOutputAutomatic SpatialOutput = "automatic"
	// SpatialOutputHeadphones always plays the binaural mix.
	SpatialOutputHeadphones SpatialOutput = "headphones"
	// SpatialOutputSpeakers always plays the stereo fold-down.
	SpatialOutputSpeakers SpatialOutput = "speakers"
	// SpatialOutputAtmos plays the Dolby Atmos E-AC-3 stream for the
	// system's own spatial renderer, where it has one (macOS); elsewhere
	// it is Automatic.
	SpatialOutputAtmos SpatialOutput = "atmos"
)

// SpatialMode is the Spatial Audio choice as Settings shows it.
type SpatialMode string

// The SpatialMode values: off, then the SpatialOutput values.
const (
	SpatialOff        SpatialMode = "off"
	SpatialAutomatic  SpatialMode = SpatialMode(SpatialOutputAutomatic)
	SpatialHeadphones SpatialMode = SpatialMode(SpatialOutputHeadphones)
	SpatialSpeakers   SpatialMode = SpatialMode(SpatialOutputSpeakers)
	SpatialAtmos      SpatialMode = SpatialMode(SpatialOutputAtmos)
)

// SpatialModes are the choices, in the order Settings lists them.
var SpatialModes = []SpatialMode{SpatialOff, SpatialAutomatic, SpatialHeadphones, SpatialSpeakers, SpatialAtmos}

// SpatialMode is the choice the two settings make together: Off while
// SpatialAudio is off, else the mix SpatialOutput asks for.
func (a Audio) SpatialMode() SpatialMode {
	if !a.SpatialAudio {
		return SpatialOff
	}
	return SpatialMode(a.SpatialOutput.normalized())
}

// SetSpatialMode makes the choice m. Off leaves SpatialOutput as it is, so
// that turning Spatial Audio on again remembers the output it was set to;
// an unknown m is Automatic.
func (a *Audio) SetSpatialMode(m SpatialMode) {
	if m == SpatialOff {
		a.SpatialAudio = false
		return
	}
	a.SpatialAudio = true
	a.SpatialOutput = SpatialOutput(m).normalized()
}

// normalized replaces an unset or unknown output with Automatic.
func (o SpatialOutput) normalized() SpatialOutput {
	switch o {
	case SpatialOutputHeadphones, SpatialOutputSpeakers, SpatialOutputAtmos:
		return o
	}
	return SpatialOutputAutomatic
}

// Equalizer is the equaliser state: the selected preset, the user's own
// curve (kept while a preset is selected) and a preamp trim.
type Equalizer struct {
	Enabled bool `json:"enabled"`
	// Preset is a built-in preset ID (equalizer.Presets) or "custom" for
	// Custom.
	Preset string `json:"preset"`
	// Custom is the user's curve: one gain in dB per band.
	Custom []float64 `json:"custom"`
	// Preamp is a trim in dB (−12..0) on top of the automatic headroom
	// that keeps boosts from clipping.
	Preamp float64 `json:"preamp"`
}

func defaultAudio() Audio {
	return Audio{Equalizer: Equalizer{Preset: equalizer.Flat, Custom: make([]float64, equalizer.Bands)}, SpatialOutput: SpatialOutputAutomatic}
}

func (a Audio) normalized() Audio {
	a.Equalizer = a.Equalizer.normalized()
	a.OutputDevice = strings.TrimSpace(a.OutputDevice)
	a.SpatialOutput = a.SpatialOutput.normalized()
	return a
}

// normalized makes Custom exactly one finite, in-range gain per band,
// clamps the preamp and replaces an unknown preset with flat.
func (e Equalizer) normalized() Equalizer {
	custom := make([]float64, equalizer.Bands)
	for i := range min(len(e.Custom), equalizer.Bands) {
		custom[i] = equalizer.Clamp(e.Custom[i])
	}
	e.Custom = custom
	if math.IsNaN(e.Preamp) {
		e.Preamp = 0
	}
	e.Preamp = min(max(e.Preamp, equalizer.MinPreamp), equalizer.MaxPreamp)
	if _, ok := equalizer.Find(e.Preset); !ok && e.Preset != equalizer.Custom {
		e.Preset = equalizer.Flat
	}
	return e
}

// Gains returns the curve in effect: the preset's or the custom one, all
// zero when the equaliser is off.
func (e Equalizer) Gains() [equalizer.Bands]float64 {
	var g [equalizer.Bands]float64
	if !e.Enabled {
		return g
	}
	if p, ok := equalizer.Find(e.Preset); ok {
		return p.Gains
	}
	for i := range min(len(e.Custom), equalizer.Bands) {
		g[i] = equalizer.Clamp(e.Custom[i])
	}
	return g
}

// Pregain returns the level change in dB applied ahead of the filters:
// the curve's headroom plus the preamp trim (0 when the equaliser is off).
func (e Equalizer) Pregain() float64 {
	if !e.Enabled {
		return 0
	}
	preamp := e.Preamp
	if math.IsNaN(preamp) {
		preamp = 0
	}
	return equalizer.Headroom(e.Gains()) + min(max(preamp, equalizer.MinPreamp), equalizer.MaxPreamp)
}

// Equal reports whether e and o configure the same equaliser.
func (e Equalizer) Equal(o Equalizer) bool {
	return e.Enabled == o.Enabled && e.Preset == o.Preset && e.Preamp == o.Preamp && slices.Equal(e.Custom, o.Custom)
}

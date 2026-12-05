package services

import (
	"context"
	"math"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/coordinator"
	"github.com/coredev-uk/sona-go/internal/playback/equalizer"
)

// audioEng is a playEngine that records output settings and, like the
// native engine, turns the volume into playback.VolumeGain for its output.
type audioEng struct {
	playEngine
	mu      sync.Mutex
	gains   []float64
	eqs     []equalizer.Curve
	devices []string
	checks  []bool
	spatial []playback.SpatialMode
}

func (e *audioEng) SetVolume(_ context.Context, v float64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.gains = append(e.gains, playback.VolumeGain(v))
	return nil
}

func (e *audioEng) SetEqualizer(_ context.Context, eq equalizer.Curve) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.eqs = append(e.eqs, eq)
	return nil
}

func (e *audioEng) SetOutputDevice(_ context.Context, d string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.devices = append(e.devices, d)
	return nil
}
func (e *audioEng) SetCrossfade(time.Duration) {}
func (e *audioEng) OutputDevices() ([]playback.OutputDevice, error) {
	return []playback.OutputDevice{{Name: "alsa_output.usb", Description: "USB DAC", Default: true}}, nil
}

func (e *audioEng) SetSoundCheck(_ context.Context, on bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.checks = append(e.checks, on)
	return nil
}

func (e *audioEng) SetSpatial(mode playback.SpatialMode) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.spatial = append(e.spatial, mode)
}

// MPRIS Volume is the slider value both ways; the engine alone applies
// the dB-linear curve to it.
func TestMPRISVolumeIsTheSliderValue(t *testing.T) {
	eng := &audioEng{playEngine: playEngine{events: make(chan playback.Event)}}
	coord, err := coordinator.New(coordinator.Options{Engine: eng})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Close() })
	p := NewMPRISPlayer(coord, func() {}, func() {}, discard())
	if err := p.SetVolume(t.Context(), 0.5); err != nil {
		t.Fatal(err)
	}
	if v := p.Snapshot().Volume; v != 0.5 {
		t.Errorf("MPRIS Volume reads %v after setting 0.5", v)
	}
	eng.mu.Lock()
	defer eng.mu.Unlock()
	if want := playback.VolumeGain(0.5); len(eng.gains) != 1 || eng.gains[0] != want || math.Abs(playback.VolumeDB(0.5)+18) > 1e-9 {
		t.Errorf("output gains %v, want [%v] (−18 dB)", eng.gains, want)
	}
}

// The saved equaliser, device and Sound Check reach the engine when the
// app starts (a restart), and changes reach it as they are saved.
func TestAudioSettingsApplyAtStartAndOnChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	first, err := config.OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Update(func(s *config.Settings) {
		s.Audio.Equalizer.Enabled, s.Audio.Equalizer.Preset, s.Audio.Equalizer.Preamp = true, "bass-boost", -2
		s.Audio.OutputDevice, s.Audio.SoundCheck, s.Audio.SpatialAudio = "alsa_output.usb", true, true
	}); err != nil {
		t.Fatal(err)
	}

	settings, err := config.OpenStore(path) // the next start
	if err != nil {
		t.Fatal(err)
	}
	eng := &audioEng{}
	newAudioService(&Env{Deps: Deps{Settings: settings, Engine: eng, Logger: discard()}})
	want := equalizer.Curve{Pregain: -8, Gains: [10]float64{6, 5, 4, 2.5, 1}}
	if len(eng.eqs) != 1 || eng.eqs[0] != want || len(eng.devices) != 1 || eng.devices[0] != "alsa_output.usb" ||
		len(eng.checks) != 1 || !eng.checks[0] || len(eng.spatial) != 1 || eng.spatial[0] != playback.SpatialAutomatic {
		t.Fatalf("at start: eqs %v devices %q sound check %v spatial %v", eng.eqs, eng.devices, eng.checks, eng.spatial)
	}

	if _, err := settings.Update(func(s *config.Settings) { s.Audio.Equalizer.Enabled = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Update(func(s *config.Settings) { s.Theme = config.ThemeDark }); err != nil {
		t.Fatal(err)
	}
	if len(eng.eqs) != 2 || eng.eqs[1] != (equalizer.Curve{}) || len(eng.devices) != 1 || len(eng.checks) != 1 || len(eng.spatial) != 1 {
		t.Errorf("after turning the equaliser off and an unrelated change: eqs %v devices %q checks %v spatial %v", eng.eqs, eng.devices, eng.checks, eng.spatial)
	}
	if _, err := settings.Update(func(s *config.Settings) { s.Audio.SpatialAudio = false }); err != nil {
		t.Fatal(err)
	}
	if len(eng.spatial) != 2 || eng.spatial[1] != playback.SpatialOff {
		t.Errorf("after turning Spatial Audio off: %v", eng.spatial)
	}
	// The output matters while it is on, not while it is off.
	if _, err := settings.Update(func(s *config.Settings) { s.Audio.SpatialOutput = config.SpatialOutputSpeakers }); err != nil {
		t.Fatal(err)
	}
	if len(eng.spatial) != 2 {
		t.Errorf("choosing the output while Spatial Audio is off told the engine: %v", eng.spatial)
	}
	for i, tc := range []struct {
		set  func(*config.Audio)
		want playback.SpatialMode
	}{
		{func(a *config.Audio) { a.SetSpatialMode(config.SpatialHeadphones) }, playback.SpatialHeadphones},
		{func(a *config.Audio) { a.SetSpatialMode(config.SpatialAutomatic) }, playback.SpatialAutomatic},
		{func(a *config.Audio) { a.SetSpatialMode(config.SpatialSpeakers) }, playback.SpatialSpeakers},
	} {
		if _, err := settings.Update(func(s *config.Settings) { tc.set(&s.Audio) }); err != nil {
			t.Fatal(err)
		}
		if got := eng.spatial[len(eng.spatial)-1]; got != tc.want || len(eng.spatial) != 3+i {
			t.Errorf("choice %d: engine heard %v, want %v last", i, eng.spatial, tc.want)
		}
	}
}

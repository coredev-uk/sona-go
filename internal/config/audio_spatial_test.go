package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadAudio(t *testing.T, json string) Audio {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(json), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	return s.Audio
}

// A settings file from before the output choice keeps its meaning: Spatial
// Audio on is Automatic, off stays off.
func TestSpatialAudioBoolMigratesToTheChoice(t *testing.T) {
	for _, tc := range []struct {
		name, json string
		want       SpatialMode
	}{
		{"on", `{"audio":{"spatialAudio":true}}`, SpatialAutomatic},
		{"off", `{"audio":{"spatialAudio":false}}`, SpatialOff},
		{"never set", `{"audio":{}}`, SpatialOff},
		{"no audio at all", `{}`, SpatialOff},
		{"on, with the other audio settings", `{"audio":{"soundCheck":true,"spatialAudio":true,"outputDevice":"x"}}`, SpatialAutomatic},
		{"on, headphones", `{"audio":{"spatialAudio":true,"spatialOutput":"headphones"}}`, SpatialHeadphones},
		{"on, speakers", `{"audio":{"spatialAudio":true,"spatialOutput":"speakers"}}`, SpatialSpeakers},
		{"on, atmos", `{"audio":{"spatialAudio":true,"spatialOutput":"atmos"}}`, SpatialAtmos},
		{"on, an output that doesn't exist", `{"audio":{"spatialAudio":true,"spatialOutput":"surround"}}`, SpatialAutomatic},
		{"on, an empty output", `{"audio":{"spatialAudio":true,"spatialOutput":""}}`, SpatialAutomatic},
		{"off remembers nothing but is off", `{"audio":{"spatialAudio":false,"spatialOutput":"speakers"}}`, SpatialOff},
	} {
		if got := loadAudio(t, tc.json).SpatialMode(); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	if d := Defaults().Audio; d.SpatialAudio || d.SpatialMode() != SpatialOff || d.SpatialOutput != SpatialOutputAutomatic {
		t.Errorf("defaults: %+v (Spatial Audio is off, and Automatic once on)", d)
	}
}

// The choice is stored under the existing key (a bool) and a new one, so an
// older Sona reading the file still finds a bool where it expects one.
func TestSpatialChoiceKeepsTheOldKeyABool(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := Defaults()
	s.Audio.SetSpatialMode(SpatialSpeakers)
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"spatialAudio": true`, `"spatialOutput": "speakers"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the file lacks %s:\n%s", want, b)
		}
	}
	got, err := LoadSettings(path)
	if err != nil || got.Audio.SpatialMode() != SpatialSpeakers {
		t.Errorf("read back: %q, %v", got.Audio.SpatialMode(), err)
	}
}

func TestSetSpatialMode(t *testing.T) {
	var a Audio
	for _, step := range []struct {
		set      SpatialMode
		on       bool
		out      SpatialOutput
		wantMode SpatialMode
	}{
		{SpatialHeadphones, true, SpatialOutputHeadphones, SpatialHeadphones},
		{SpatialOff, false, SpatialOutputHeadphones, SpatialOff}, // keeps the output it was set to
		{SpatialAutomatic, true, SpatialOutputAutomatic, SpatialAutomatic},
		{SpatialSpeakers, true, SpatialOutputSpeakers, SpatialSpeakers},
		{"nonsense", true, SpatialOutputAutomatic, SpatialAutomatic},
	} {
		a.SetSpatialMode(step.set)
		if a.SpatialAudio != step.on || a.SpatialOutput != step.out || a.SpatialMode() != step.wantMode {
			t.Errorf("set %q: %+v (mode %q)", step.set, a, a.SpatialMode())
		}
	}
	// Off, then on again by the old switch alone: the output chosen before.
	a.SetSpatialMode(SpatialSpeakers)
	a.SetSpatialMode(SpatialOff)
	a.SpatialAudio = true
	if a.SpatialMode() != SpatialSpeakers {
		t.Errorf("back on: %q", a.SpatialMode())
	}
	if len(SpatialModes) != 5 || SpatialModes[0] != SpatialOff {
		t.Errorf("SpatialModes %v: Off first, then the three outputs", SpatialModes)
	}
}

func TestNormalizedSpatialOutput(t *testing.T) {
	a := Audio{SpatialOutput: "  weird "}
	if got := a.normalized().SpatialOutput; got != SpatialOutputAutomatic {
		t.Errorf("an unknown output normalizes to %q", got)
	}
}

// A settings export from before the choice imports as Automatic where it had
// Spatial Audio on, and the choice exports under its own key.
func TestSpatialChoiceInSettingsExports(t *testing.T) {
	doc := `{"format":"sona-settings","version":1,"settings":{"audio":{"spatialAudio":true}}}`
	im, err := ParseExport([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	s := Defaults()
	im.Apply(&s)
	if got := s.Normalized().Audio.SpatialMode(); got != SpatialAutomatic {
		t.Errorf("imported: %q", got)
	}
	a, b := Defaults(), Defaults()
	b.Audio.SetSpatialMode(SpatialHeadphones)
	if got := strings.Join(Changes(a, b), ","); got != "audio.spatialAudio,audio.spatialOutput" {
		t.Errorf("changes %q", got)
	}
}

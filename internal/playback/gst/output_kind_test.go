//go:build linux || (cgo && (darwin || windows))

package gst

import (
	"errors"
	"testing"

	"github.com/coredev-uk/sona-go/internal/playback"
)

// OutputKind plays to the chosen output while it is listed, and to the
// system default otherwise (a device that is gone, or none chosen); with no
// output at all it says so rather than guessing.
func TestOutputKindPicksTheOutputPlaybackUses(t *testing.T) {
	devs := []Device{
		{Name: "speakers", Default: true, Kind: playback.OutputSpeakers},
		{Name: "buds", Kind: playback.OutputHeadphones},
		{Name: "dac", Kind: playback.OutputUnknown},
	}
	for _, tc := range []struct {
		name   string
		devs   []Device
		device string
		want   playback.OutputKind
		err    error
	}{
		{"follows the default", devs, "", playback.OutputSpeakers, nil},
		{"the chosen headphones", devs, "buds", playback.OutputHeadphones, nil},
		{"the chosen output of unknown kind", devs, "dac", playback.OutputUnknown, nil},
		{"a chosen output that is gone plays to the default", devs, "gone", playback.OutputSpeakers, nil},
		{"no default and none chosen", devs[1:], "", playback.OutputUnknown, errNoOutput},
		{"no output", nil, "", playback.OutputUnknown, errNoOutput},
	} {
		got, err := outputKindOf(tc.devs, tc.device)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s: %v, %v; want %v, %v", tc.name, got, err, tc.want, tc.err)
		}
	}
}

// The platform's own sinks are the ones the Atmos renderer is part of; a null
// or file sink is not.
func TestIsSystemSink(t *testing.T) {
	for _, s := range Sinks {
		if !IsSystemSink(s) {
			t.Errorf("%s is the platform's own sink", s)
		}
	}
	for _, s := range []string{"fakesink", "filesink", "wavenc", "nullsink"} {
		if IsSystemSink(s) {
			t.Errorf("%s is not", s)
		}
	}
}

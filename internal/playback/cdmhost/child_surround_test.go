//go:build linux || (cgo && (darwin || windows))

package cdmhost

import (
	"errors"
	"testing"

	"github.com/coredev-uk/sona-go/internal/playback/fmp4"
)

// Only an E-AC-3 stream goes to the system's renderer.
func TestIsSurround(t *testing.T) {
	for codec, want := range map[string]bool{"ec-3": true, "mp4a": false, "avc1": false, "": false} {
		if got := isSurround(&fmp4.Init{Codec: codec}); got != want {
			t.Errorf("%q: %v, want %v", codec, got, want)
		}
	}
	if isSurround(nil) {
		t.Error("no init is not Atmos")
	}
}

// A tool that chose a null sink to keep the sound out of the room must not
// get the renderer, which plays to the system output whatever the sink says:
// the Atmos path refuses instead.
func TestSurroundRefusesANullSink(t *testing.T) {
	s := &server{sink: "fakesink"}
	err := s.ensureSurround()
	if !errors.Is(err, errors.ErrUnsupported) || s.sur != nil {
		t.Fatalf("ensureSurround under fakesink: %v, renderer %v", err, s.sur)
	}
	s = &server{cdmOnly: true}
	if err := s.ensureSurround(); err == nil {
		t.Error("a CDM-only child built a renderer")
	}
}

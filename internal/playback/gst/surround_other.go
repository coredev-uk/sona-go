//go:build linux || (cgo && windows)

package gst

import (
	"errors"
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// The Atmos path hands Apple's E-AC-3 stream to macOS's own spatial renderer
// (surround_darwin.go). No other system has one this can use yet, so
// Surround reports errors.ErrUnsupported and AtmosSupported says so.

// AtmosSupported reports whether Surround can play Dolby Atmos on this system.
func AtmosSupported() bool { return false }

// Surround plays an E-AC-3 stream for the system's spatial renderer.
type Surround struct{}

// NewSurround always fails: errors.ErrUnsupported.
func NewSurround(Options) (*Surround, error) { return nil, errors.ErrUnsupported }

func (*Surround) Events() <-chan Event                             { return nil }
func (*Surround) Levels() <-chan levels.Batch                      { return nil }
func (*Surround) Load(uint64, SurroundStream, time.Duration) error { return errors.ErrUnsupported }

func (*Surround) Push(uint64, Buffer, int, time.Duration, time.Duration) error {
	return errors.ErrUnsupported
}

func (*Surround) EndOfStream(uint64) error { return errors.ErrUnsupported }

func (*Surround) Play() error { return errors.ErrUnsupported }

func (*Surround) Pause() error                            { return errors.ErrUnsupported }
func (*Surround) Stop()                                   {}
func (*Surround) Position() (uint64, time.Duration, bool) { return 0, 0, false }
func (*Surround) Queued(uint64) time.Duration             { return 0 }
func (*Surround) SetVolume(float64)                       {}
func (*Surround) SetEqualizer(float64, [EQBands]float64)  {}
func (*Surround) SetDevice(string) error                  { return errors.ErrUnsupported }
func (*Surround) Close()                                  {}

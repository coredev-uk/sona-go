// Package levels turns the audio that plays into the three numbers the
// now-playing equaliser bars show: how loud its bass, its mids and its
// highs are, a fifty times a second, and gets them from the playback host's
// child to the window.
//
// The child measures (Meter) the PCM it is about to play, in memory, and
// sends the parent nothing but the result: per 20 ms window, three bytes
// (bass, mids, highs; 0 is quiet, 255 loud), stamped with the track's
// position. That is a smoothed loudness contour of three broad bands, not
// samples, not a spectrum and not a waveform: it carries no phase and no
// detail finer than 20 ms or than a few octaves, and cannot be turned back
// into sound (docs/architecture.md, "Band levels leave the CDM host"). The
// parent keeps the latest few seconds of it per track (Holder) and the UI
// reads, while it paints, the window of the position the track is at.
//
// Bands. Two fourth-order Linkwitz–Riley crossovers split the mono mix:
// bass below 250 Hz, mids from 250 Hz to 4 kHz, highs above 4 kHz.
//
// Loudness. The RMS of each band over a window, in dBFS, read against the
// band's own recent range and against the loudest band (meter.go, "How a
// band's loudness becomes a bar"): a fixed scale left the bars almost still
// on mastered music, whose bands swing only a few decibels.
//
// Smoothing. A bar rises at once (a 10 ms time constant) and falls quickly
// (90 ms): a drum hit is on the bar within a window and gone within a few.
package levels

import "time"

// NBands is the number of bands, and the order they are sent and drawn in:
// Bass, Mid and High.
const NBands = 3

// The bands, as indices into a window's levels.
const (
	Bass = iota
	Mid
	High
)

// Levels are the three bands' loudness, each 0 (quiet) to 1 (loud).
type Levels [NBands]float32

const (
	// Window is the span one set of levels covers, and the distance between
	// consecutive sets.
	Window = 20 * time.Millisecond

	// BassHz is where the bass ends and the mids begin; HighHz where the
	// mids end and the highs begin.
	BassHz = 250.0
	HighHz = 4000.0

	// maxWindows bounds a batch: a child that sent more would be asking the
	// parent to hold more than a few seconds at once.
	maxWindows = 64
)

// Batch is consecutive windows of one track, as the child sends them. Window
// i covers [Start+i·Step, Start+(i+1)·Step) of the track's timeline, the
// same one the position the child reports is on (0 is the first audible
// sample).
type Batch struct {
	Track uint64
	Start time.Duration
	Step  time.Duration
	// Levels holds NBands bytes per window: bass, mids, highs.
	Levels []byte
}

// Windows is how many windows the batch holds.
func (b Batch) Windows() int { return len(b.Levels) / NBands }

// End is the position the batch's last window ends at.
func (b Batch) End() time.Duration { return b.Start + time.Duration(b.Windows())*b.Step }

// Valid reports whether b is a batch the parent may keep: whole windows, not
// more than a few, at a step of a few milliseconds to a quarter second, from
// a track position that is not negative.
func (b Batch) Valid() bool {
	n := b.Windows()
	return n > 0 && n <= maxWindows && len(b.Levels)%NBands == 0 &&
		b.Step >= 5*time.Millisecond && b.Step <= 250*time.Millisecond && b.Start >= 0
}

//go:build linux || (cgo && (darwin || windows))

package gst

/*
#include "gst.h"
#include "tail.h"
*/
import "C"

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// EQBands is the equaliser's band count (equalizer-10bands).
const EQBands = C.SONA_EQ_BANDS

// SetVolume sets the linear volume (0..1; values up to 10 amplify).
func (p *Pipeline) SetVolume(v float64) {
	if p.use() {
		C.sona_tail_set_volume(C.sona_gst_tail(p.p), C.double(v))
		p.life.RUnlock()
	}
}

// SetEqualizer sets the level change ahead of the equaliser (pregain, dB)
// and its band gains (dB). It applies to the next buffer the output
// processes, and to every rebuilt output.
func (p *Pipeline) SetEqualizer(pregain float64, bands [EQBands]float64) {
	var cb [EQBands]C.double
	for i, b := range bands {
		cb[i] = C.double(b)
	}
	if p.use() {
		C.sona_tail_set_eq(C.sona_gst_tail(p.p), C.double(pregain), &cb[0])
		p.life.RUnlock()
	}
}

// OutputSettings is what the live output applies, read back from its
// elements.
type OutputSettings struct {
	Volume  float64 // linear
	Pregain float64 // dB
	Bands   [EQBands]float64
	HasEQ   bool // the equaliser element is installed and in the output
}

// Output reads the live output's settings back from its elements.
func (p *Pipeline) Output() (OutputSettings, bool) {
	if !p.use() {
		return OutputSettings{}, false
	}
	defer p.life.RUnlock()
	return readTail(C.sona_gst_tail(p.p))
}

func readTail(t *C.sona_tail) (OutputSettings, bool) {
	var vol, pre C.double = -1, -1
	var cb [EQBands]C.double
	eq := C.sona_tail_read(t, &vol, &pre, (*C.double)(unsafe.Pointer(&cb[0])))
	if vol < 0 {
		return OutputSettings{}, false
	}
	out := OutputSettings{Volume: float64(vol), Pregain: 20 * math.Log10(float64(pre)), HasEQ: eq != 0}
	for i, b := range cb {
		out.Bands[i] = float64(b)
	}
	return out, true
}

// newMeter returns the meter and the channel its batches go to (Options.
// Levels): nil, nil when off. A batch is dropped when the receiver lags (the
// bars then fall back to their own motion), never waited for: a meter is fed
// from the mixer goroutine and a streaming thread, which must not stall.
func newMeter(on bool) (*levels.Meter, chan levels.Batch) {
	if !on {
		return nil, nil
	}
	ch := make(chan levels.Batch, levelsBacklog)
	return levels.NewMeter(func(b levels.Batch) {
		select {
		case ch <- b:
		default:
		}
	}), ch
}

// meters are the file pipelines' meters by the handle sona_tail_meter was
// given, for sonaMeter.
var (
	meters   sync.Map // uintptr → *levels.Meter
	meterSeq atomic.Uintptr
)

// registerMeter makes m the meter of a new handle.
func registerMeter(m *levels.Meter) uintptr {
	h := meterSeq.Add(1)
	meters.Store(h, m)
	return h
}

// sonaMeter is called by the file pipeline's streaming thread (tail.c) with
// each buffer's audio. The batches it makes carry track 0: the child gives
// them the track the file is.
//
//export sonaMeter
func sonaMeter(h C.uintptr_t, samples *C.float, frames C.size_t, channels, rate C.int, pos C.int64_t) {
	v, ok := meters.Load(uintptr(h))
	if !ok || samples == nil || frames == 0 {
		return
	}
	v.(*levels.Meter).Write(0, time.Duration(pos), unsafe.Slice((*float32)(unsafe.Pointer(samples)), int(frames)*int(channels)), int(channels), int(rate))
}

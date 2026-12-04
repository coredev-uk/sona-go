//go:build linux || (cgo && (darwin || windows))

package gst

/*
#include "gst.h"
#include "tail.h"
#include "filehead.h"
*/
import "C"

import (
	"sync"
	"sync/atomic"
	"unsafe"
)

// The tap lets a test see what the tail gives the sink: the audio of the
// whole output after every gain stage and the limiter. Nothing but tests
// installs one.

var (
	taps   sync.Map // uintptr → func([]float32, int)
	tapSeq atomic.Uintptr
)

func installTap(t *C.sona_tail, fn func(samples []float32, channels int)) {
	h := tapSeq.Add(1)
	taps.Store(h, fn)
	C.sona_tail_tap(t, C.uintptr_t(h))
}

// tapOutput calls fn with each buffer of interleaved float audio the output
// pipeline's tail hands the sink, from its streaming thread. Call it before
// the output plays; a rebuilt output has no tap.
func (p *Pipeline) tapOutput(fn func(samples []float32, channels int)) {
	if p.use() {
		installTap(C.sona_gst_tail(p.p), fn)
		p.life.RUnlock()
	}
}

// tapOutput is Pipeline.tapOutput for the file pipeline.
func (p *FilePipeline) tapOutput(fn func(samples []float32, channels int)) {
	if p.use() {
		installTap(C.sona_file_tail(p.f), fn)
		p.life.RUnlock()
	}
}

//export sonaTap
func sonaTap(h C.uintptr_t, samples *C.float, frames C.size_t, channels C.int) {
	if fn, ok := taps.Load(uintptr(h)); ok && samples != nil {
		fn.(func([]float32, int))(unsafe.Slice((*float32)(unsafe.Pointer(samples)), int(frames)*int(channels)), int(channels))
	}
}

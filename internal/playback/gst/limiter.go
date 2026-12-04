//go:build linux || (cgo && (darwin || windows))

package gst

/*
#include "tail.h"
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"

	"github.com/coredev-uk/sona-go/internal/playback/limiter"
)

// The limiter element (limiter.c) is the last stage of the tail; its signal
// processing is internal/playback/limiter's. These are the element's calls
// into Go: the handle is a cgo.Handle of the *limiter.Limiter of one stream,
// made when the element's caps are known and deleted when it stops. They run
// on the pipeline's streaming thread, one buffer at a time.

//export sonaLimiterNew
func sonaLimiterNew(rate, channels C.int) C.uintptr_t {
	return C.uintptr_t(cgo.NewHandle(limiter.New(int(rate), int(channels))))
}

//export sonaLimiterLatency
func sonaLimiterLatency(h C.uintptr_t) C.int {
	return C.int(cgo.Handle(h).Value().(*limiter.Limiter).Latency())
}

//export sonaLimiterProcess
func sonaLimiterProcess(h C.uintptr_t, samples *C.float, frames C.size_t) {
	l := cgo.Handle(h).Value().(*limiter.Limiter)
	l.Process(unsafe.Slice((*float32)(unsafe.Pointer(samples)), int(frames)*l.Channels()))
}

//export sonaLimiterReset
func sonaLimiterReset(h C.uintptr_t) {
	cgo.Handle(h).Value().(*limiter.Limiter).Reset()
}

//export sonaLimiterFree
func sonaLimiterFree(h C.uintptr_t) {
	cgo.Handle(h).Delete()
}

//go:build linux || (cgo && (darwin || windows))

package gst

/*
#include "filehead.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"time"
	"unsafe"
)

// ContourStep is the span of one value of a Contour.
const ContourStep = 100 * time.Millisecond

// Contour decodes the complete plain audio file data (MP3, AAC or ALAC; a
// song's preview) in memory, as fast as it decodes and without playing it,
// and returns how loud it is over time: the mean power (full scale 1) of
// its mono mix over each ContourStep from its start, for at most span of
// it. A last part shorter than a step is left out. It fails when the file
// does not decode within timeout.
func Contour(data []byte, span, timeout time.Duration) ([]float32, error) {
	if err := Init(); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("gst: empty file")
	}
	out := make([]float32, span/ContourStep)
	if len(out) == 0 {
		return out, nil
	}
	var n C.size_t
	var buf [256]C.char
	if C.sona_file_contour((*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), C.int(Rate), C.int(Rate*ContourStep/time.Second),
		(*C.float)(unsafe.Pointer(&out[0])), C.size_t(len(out)), &n, C.int64_t(timeout), &buf[0], C.size_t(len(buf))) != 0 {
		return nil, fmt.Errorf("gst: contour: %s", C.GoString(&buf[0]))
	}
	return out[:n], nil
}

//go:build cgo && darwin

package gst

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AVFoundation -framework AudioToolbox -framework CoreMedia -framework Foundation
#include <stdlib.h>
#include "surround_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// AtmosSupported reports whether Surround can play Dolby Atmos on this
// system: macOS has the renderer (AVFoundation's AVSampleBufferAudioRenderer).
func AtmosSupported() bool { return true }

// Surround plays Apple's Dolby Atmos E-AC-3 stream still compressed: the
// access units go to an AVSampleBufferAudioRenderer, which decodes them,
// objects and all, and gives the result to macOS's spatial renderer (head
// tracking and room on AirPods, speaker virtualisation, the LFE kept), as it
// does for Music. There is no mixer: no crossfade or gapless join, no
// equaliser, and Sound Check can only turn a track down (the renderer's
// volume stops at 1). The band loudness for the now-playing bars comes from
// a second, silent decode of the same access units (surround_meter_darwin.c).
//
// One track plays at a time; Load starts the next, flushing the last.
type Surround struct {
	s      *C.sona_sur
	events chan Event
	quit   chan struct{}
	wg     sync.WaitGroup
	once   sync.Once
	lifecycle

	mu      sync.Mutex // guards gen and the meter decoder
	gen     uint64
	playing bool

	// The meter and its decoder (Options.Levels): mdMu is held shared while
	// access units are pushed to md, exclusively while it is replaced.
	levels  chan levels.Batch
	meter   *levels.Meter
	meterID uintptr
	mdMu    sync.RWMutex
	md      *meterDecoder
}

// NewSurround builds the renderer on o.Device (a Core Audio UID; "" or one
// that is gone follows the system default).
func NewSurround(o Options) (*Surround, error) {
	var buf [256]C.char
	var dev *C.char // unset follows the system default, including a later change of it
	if o.Device != "" {
		if t := resolveDevice(o.Device); t != "" {
			dev = C.CString(t)
			defer C.free(unsafe.Pointer(dev))
		}
	}
	s := C.sona_sur_new(dev, &buf[0], C.size_t(len(buf)))
	if s == nil {
		return nil, fmt.Errorf("gst: surround: %s", C.GoString(&buf[0]))
	}
	p := &Surround{s: s, events: make(chan Event, 16), quit: make(chan struct{})}
	if m, ch := newMeter(o.Levels); m != nil {
		p.meter, p.levels, p.meterID = m, ch, registerMeter(m)
	}
	p.wg.Add(1)
	go p.watch()
	return p, nil
}

// resolveDevice is the UID of the device to play to: device while Core Audio
// can play to it, else the system default's ("" with no output at all).
func resolveDevice(device string) string {
	return streamProps("osxaudiosink", "", device)
}

// Events delivers EventEOS once the track has played out and EventError
// (Gen: the track) if the renderer fails.
func (p *Surround) Events() <-chan Event { return p.events }

// Levels delivers the batches of band loudness; nil when Options.Levels was
// off. Their track is 0: the child gives them the one playing.
func (p *Surround) Levels() <-chan levels.Batch { return p.levels }

func (p *Surround) watch() {
	defer p.wg.Done()
	t := time.NewTicker(25 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-p.quit:
			return
		case <-t.C:
		}
		if !p.use() {
			return
		}
		var buf [256]C.char
		r := C.sona_sur_poll(p.s, &buf[0], C.size_t(len(buf)))
		msg := C.GoString(&buf[0])
		p.life.RUnlock()
		p.mu.Lock()
		gen := p.gen
		p.mu.Unlock()
		switch r {
		case 1:
			sendEvent(p.events, p.quit, Event{Kind: EventEOS})
		case 2:
			sendEvent(p.events, p.quit, Event{Kind: EventError, Gen: gen, Err: errors.New("surround: " + msg)})
		}
	}
}

// Load starts track gen from start (media time), paused: it flushes what
// was queued and makes the renderer ready for st's access units.
func (p *Surround) Load(gen uint64, st SurroundStream, start time.Duration) error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	var cookie *C.uint8_t
	if len(st.Config) > 0 {
		cookie = (*C.uint8_t)(unsafe.Pointer(&st.Config[0]))
	}
	var buf [256]C.char
	if C.sona_sur_load(p.s, C.uint64_t(gen), cookie, C.size_t(len(st.Config)), C.int(st.Rate), C.int(st.Channels), C.int64_t(start.Nanoseconds()), &buf[0], C.size_t(len(buf))) != 0 {
		return fmt.Errorf("gst: surround: %s", C.GoString(&buf[0]))
	}
	p.gen, p.playing = gen, false
	p.replaceMeterDecoder(st, start)
	return nil
}

// replaceMeterDecoder makes a decoder for the new track (a seek is a new
// track), or none when the meter is off or GStreamer can't decode E-AC-3.
func (p *Surround) replaceMeterDecoder(st SurroundStream, start time.Duration) {
	if p.meter == nil {
		return
	}
	md, _ := newMeterDecoder(p.meterID, st, start) // none: the bars find their own motion
	p.mdMu.Lock()
	old := p.md
	p.md = md
	p.mdMu.Unlock()
	old.free()
	p.meter.Flush()
}

// meterDecoder decodes E-AC-3 access units to mono and hands the loudness to
// the meter under its handle (surround_meter_darwin.c).
type meterDecoder struct{ m *C.sona_mdec }

// newMeterDecoder builds a paused decoder whose positions start at start.
func newMeterDecoder(handle uintptr, st SurroundStream, start time.Duration) (*meterDecoder, error) {
	if err := Init(); err != nil {
		return nil, err
	}
	var buf [256]C.char
	m := C.sona_mdec_new(C.uintptr_t(handle), C.int(st.Rate), C.int(st.Channels), C.int64_t(start.Nanoseconds()), &buf[0], C.size_t(len(buf)))
	if m == nil {
		return nil, fmt.Errorf("gst: surround meter: %s", C.GoString(&buf[0]))
	}
	return &meterDecoder{m}, nil
}

// push copies one access unit in; it never waits.
func (d *meterDecoder) push(data []byte, pts, dur time.Duration) {
	if d == nil || len(data) == 0 {
		return
	}
	C.sona_mdec_push(d.m, (*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), C.int64_t(pts.Nanoseconds()), C.int64_t(dur.Nanoseconds()))
}

func (d *meterDecoder) end() {
	if d != nil {
		C.sona_mdec_end(d.m)
	}
}

// run plays or pauses the decoder's clock.
func (d *meterDecoder) run(playing bool) {
	if d != nil {
		C.sona_mdec_run(d.m, boolInt(playing))
	}
}

func (d *meterDecoder) free() {
	if d != nil {
		C.sona_mdec_free(d.m)
	}
}

// Push queues the first n bytes of b as an access unit of track gen,
// blocking while the renderer has enough queued. It always takes ownership
// of b.
func (p *Surround) Push(gen uint64, b Buffer, n int, pts, dur time.Duration) error {
	defer b.Free()
	if n < 0 || n > len(b.Data) {
		return fmt.Errorf("gst: push %d of %d bytes", n, len(b.Data))
	}
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	current := gen != 0 && gen == p.gen
	p.mu.Unlock()
	if !current {
		return ErrStale
	}
	p.mdMu.RLock()
	p.md.push(b.Data[:n], pts, dur)
	p.mdMu.RUnlock()
	switch C.sona_sur_push(p.s, C.uint64_t(gen), b.ptr, C.size_t(n), C.int64_t(pts.Nanoseconds()), C.int64_t(dur.Nanoseconds())) {
	case C.SONA_SUR_OK:
		return nil
	case C.SONA_SUR_STALE:
		return ErrStale
	}
	return ErrFlow
}

// EndOfStream says track gen has no more access units; EventEOS follows
// once it has played out.
func (p *Surround) EndOfStream(gen uint64) error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	current := gen != 0 && gen == p.gen
	p.mu.Unlock()
	if !current {
		return ErrStale
	}
	C.sona_sur_end(p.s, C.uint64_t(gen))
	p.mdMu.RLock()
	p.md.end()
	p.mdMu.RUnlock()
	return nil
}

func (p *Surround) run(playing bool) error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	if playing {
		C.sona_sur_play(p.s)
	} else {
		C.sona_sur_pause(p.s)
	}
	p.mdMu.RLock()
	p.md.run(playing)
	p.mdMu.RUnlock()
	return nil
}

func boolInt(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// Play runs the clock (once enough is queued); Pause stops it.
func (p *Surround) Play() error  { return p.run(true) }
func (p *Surround) Pause() error { return p.run(false) }

// Stop drops what is queued; the next Load starts a track again.
func (p *Surround) Stop() {
	if !p.use() {
		return
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	p.gen = 0
	p.mu.Unlock()
	C.sona_sur_stop(p.s)
	p.mdMu.Lock()
	old := p.md
	p.md = nil
	p.mdMu.Unlock()
	old.free()
}

// Position is the track being heard and its position (media time), if one
// is loaded.
func (p *Surround) Position() (gen uint64, pos time.Duration, ok bool) {
	if !p.use() {
		return 0, 0, false
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	gen = p.gen
	p.mu.Unlock()
	var ns C.int64_t
	if gen == 0 || C.sona_sur_position(p.s, &ns) == 0 {
		return 0, 0, false
	}
	return gen, time.Duration(ns), true
}

// Queued is the duration of track gen's access units waiting ahead of the
// clock.
func (p *Surround) Queued(gen uint64) time.Duration {
	if !p.use() {
		return 0
	}
	defer p.life.RUnlock()
	p.mu.Lock()
	current := gen != 0 && gen == p.gen
	p.mu.Unlock()
	if !current {
		return 0
	}
	return time.Duration(C.sona_sur_queued_ns(p.s))
}

// SetVolume sets the output level, 0..1 (the renderer takes no more).
func (p *Surround) SetVolume(v float64) {
	if !p.use() {
		return
	}
	defer p.life.RUnlock()
	C.sona_sur_volume(p.s, C.double(v))
}

// SetEqualizer does nothing: the renderer's audio is not ours to filter.
func (p *Surround) SetEqualizer(float64, [EQBands]float64) {}

// SetDevice moves the output to a Core Audio UID ("" or one that is gone:
// the system default now), without interrupting the clock.
func (p *Surround) SetDevice(device string) error {
	if !p.use() {
		return ErrClosed
	}
	defer p.life.RUnlock()
	c := C.CString(resolveDevice(device))
	defer C.free(unsafe.Pointer(c))
	C.sona_sur_device(p.s, c)
	return nil
}

// Close stops and frees the renderer; later calls return ErrClosed.
func (p *Surround) Close() {
	p.once.Do(func() {
		C.sona_sur_stop(p.s) // pushes waiting for room return stale
		p.life.Lock()
		p.closed = true
		p.life.Unlock()
		close(p.quit)
		p.wg.Wait()
		p.mdMu.Lock()
		old := p.md
		p.md = nil
		p.mdMu.Unlock()
		old.free()
		C.sona_sur_free(p.s)
		if p.meterID != 0 {
			meters.Delete(p.meterID)
		}
		if p.levels != nil {
			close(p.levels)
		}
	})
}

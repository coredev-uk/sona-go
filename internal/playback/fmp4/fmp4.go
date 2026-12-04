// Package fmp4 parses the fragmented MP4 audio Apple serves for Widevine
// HLS: the init segment (AAC configuration, timescale, CENC defaults) and
// media fragments (moof + mdat) into samples with timing and per-sample
// encryption data. Sample, IV and subsample data alias the parsed buffer.
package fmp4

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
)

// Init describes the media track of an init segment: audio, or video.
type Init struct {
	TrackID   uint32
	Timescale uint32 // media timescale (mdhd)
	Codec     string // sample entry format before encryption, e.g. "mp4a", "avc1"

	ObjectType  uint8  // esds objectTypeIndication (0x40 MPEG-4 audio)
	AudioConfig []byte // AudioSpecificConfig (esds DecoderSpecificInfo); E-AC-3: the dec3 box body
	AudioObject int    // AAC audio object type from AudioConfig (2 = LC)
	// JOC: an E-AC-3 stream (Codec CodecEAC3) that carries Dolby Atmos's
	// Joint Object Coding extension; its AudioConfig is the dec3 box body.
	JOC        bool
	SampleRate int // from AudioConfig, else the sample entry
	Channels   int // from AudioConfig, else the sample entry

	// Video: the picture size of the sample entry and the codec's decoder
	// configuration record (the avcC or hvcC box body); nil for audio.
	Width, Height int
	VideoConfig   []byte

	Protected  bool   // tenc default_isProtected
	Scheme     string // "cenc", "cbcs", …; "" when unencrypted
	KID        []byte // tenc default key ID
	IVSize     int    // tenc default per-sample IV size (0 means ConstantIV)
	ConstantIV []byte
	CryptByte  uint8 // pattern encryption (tenc v1)
	SkipByte   uint8

	// trex defaults for fragments.
	DefaultSampleDuration uint32
	DefaultSampleSize     uint32

	// HasEdit: the track has an edit list starting the presentation at
	// EditStart (media timescale units); see Priming.
	HasEdit   bool
	EditStart int64

	// alts are the track's further sample entries (stsd entries 2, 3, …),
	// as parsed over this one. A fragment picks its entry with its sample
	// description index (tfhd, else trex's default): Apple's enhancedHls
	// renditions move to the second entry, with its own constant IV, where
	// the key changes after the first segment.
	alts []Init
	// defaultEntry is trex's default_sample_description_index (from 1;
	// 0 when there is no trex for the track).
	defaultEntry uint32
}

// entry is in as fragments of sample description index i (from 1) are
// read: in itself for the first entry, or an index it doesn't have.
func (in *Init) entry(i uint32) *Init {
	if i >= 2 && int(i-2) < len(in.alts) {
		return &in.alts[i-2]
	}
	return in
}

// Subsample is a clear/encrypted byte run within a sample (senc order).
// Its layout (two uint32, Clear then Cipher) is part of the widevine cgo
// ABI: Buffer.Subsamples is handed to the CDM shim as a
// cdm::SubsampleEntry array, so do not add, reorder or resize fields.
type Subsample struct {
	Clear  uint32
	Cipher uint32
}

// Sample is one access unit of a fragment.
type Sample struct {
	DecodeTime uint64 // in Init.Timescale units
	CTO        int32  // composition offset; PTS = DecodeTime + CTO
	Duration   uint32 // in Init.Timescale units
	Data       []byte
	// IV is the per-sample IV (8 or 16 bytes), or Init.ConstantIV. It is nil
	// for unencrypted samples.
	IV []byte
	// Subsamples is nil when the whole sample is encrypted.
	Subsamples []Subsample
}

// Encrypted reports whether s needs decryption.
func (s *Sample) Encrypted() bool { return s.IV != nil }

// PTS returns the presentation time in Init.Timescale units.
func (s *Sample) PTS() int64 { return int64(s.DecodeTime) + int64(s.CTO) }

// Time converts units of timescale to a duration without overflowing for
// the large decode times of live streams. A time beyond what a Duration
// holds (292 years, from a damaged or hostile header) saturates at its
// largest or smallest value instead of wrapping to the other sign.
func Time(units int64, timescale uint32) time.Duration {
	ts := int64(timescale)
	secs := units / ts
	const limit = math.MaxInt64 / int64(time.Second)
	switch {
	case secs >= limit:
		return math.MaxInt64
	case secs <= -limit:
		return math.MinInt64
	}
	return time.Duration(secs)*time.Second + time.Duration(units%ts)*time.Second/time.Duration(ts)
}

// ErrTruncated reports a box that runs past its container.
var ErrTruncated = errors.New("fmp4: truncated box")

type box struct {
	typ    string
	start  int    // offset of the box header in the parsed buffer
	bodyAt int    // offset of body in the parsed buffer
	body   []byte // payload after the header
}

// boxes splits b into boxes; base is b's offset in the outer buffer.
func boxes(b []byte, base int) ([]box, error) {
	var out []box
	for off := 0; off < len(b); {
		if len(b)-off < 8 {
			return nil, ErrTruncated
		}
		size := uint64(binary.BigEndian.Uint32(b[off:]))
		typ := string(b[off+4 : off+8])
		hdr := uint64(8)
		switch size {
		case 0:
			size = uint64(len(b) - off)
		case 1:
			if len(b)-off < 16 {
				return nil, ErrTruncated
			}
			size, hdr = binary.BigEndian.Uint64(b[off+8:]), 16
		}
		if size < hdr || size > uint64(len(b)-off) {
			return nil, fmt.Errorf("%w: %q size %d at %d", ErrTruncated, typ, size, base+off)
		}
		out = append(out, box{typ: typ, start: base + off, bodyAt: base + off + int(hdr), body: b[off+int(hdr) : off+int(size)]})
		off += int(size)
	}
	return out, nil
}

func children(b box) ([]box, error) { return boxes(b.body, b.bodyAt) }

func find(bs []box, typ string) (box, bool) {
	for _, b := range bs {
		if b.typ == typ {
			return b, true
		}
	}
	return box{}, false
}

// reader is a bounds-checked big-endian cursor.
type reader struct {
	b   []byte
	off int
	err error
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || len(r.b)-r.off < n {
		r.err = ErrTruncated
		return nil
	}
	p := r.b[r.off : r.off+n]
	r.off += n
	return p
}

func (r *reader) u8() uint8 {
	if p := r.take(1); p != nil {
		return p[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if p := r.take(2); p != nil {
		return binary.BigEndian.Uint16(p)
	}
	return 0
}

func (r *reader) u32() uint32 {
	if p := r.take(4); p != nil {
		return binary.BigEndian.Uint32(p)
	}
	return 0
}

func (r *reader) u64() uint64 {
	if p := r.take(8); p != nil {
		return binary.BigEndian.Uint64(p)
	}
	return 0
}

// full reads a FullBox version and flags.
func (r *reader) full() (version uint8, flags uint32) {
	v := r.u32()
	return uint8(v >> 24), v & 0xffffff
}

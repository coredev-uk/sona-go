package fmp4

import (
	"bytes"
	"testing"
)

// bits packs (value, width) pairs, most significant bit first, padding the
// last byte with zeros.
func bits(fields ...[2]int) []byte {
	var out []byte
	n := 0
	for _, f := range fields {
		for i := f[1] - 1; i >= 0; i-- {
			if n%8 == 0 {
				out = append(out, 0)
			}
			out[n/8] |= byte(f[0]>>i&1) << (7 - n%8)
			n++
		}
	}
	return out
}

// dec3 is an EC3SpecificBox body: one independent substream of 768 kbit/s at
// 48 kHz with the given audio coding mode and LFE, and, for an Atmos stream,
// the JOC extension (complexity index 16).
func dec3(acmod, lfe int, joc bool) []byte {
	f := [][2]int{{768, 13}, {0, 3}, {0, 2}, {16, 5}, {0, 1}, {0, 1}, {0, 3}, {acmod, 3}, {lfe, 1}, {0, 3}, {0, 4}, {0, 1}}
	if joc {
		f = append(f, [2]int{0, 7}, [2]int{1, 1}, [2]int{16, 8})
	}
	return bits(f...)
}

// mkEAC3Init builds an init segment of an E-AC-3 track, encrypted (cbcs,
// constant IV) or not.
func mkEAC3Init(encrypted bool, dec []byte) []byte {
	entryHdr := cat(make([]byte, 6), be16(1), make([]byte, 8), be16(6), be16(16), be16(0), be16(0), be32(48000<<16))
	var entry []byte
	if encrypted {
		tenc := mkfull("tenc", 1, 0, []byte{0, 0x19}, []byte{1, 0}, testKID, []byte{16}, bytes.Repeat([]byte{7}, 16))
		sinf := mkbox("sinf", mkbox("frma", []byte("ec-3")), mkfull("schm", 0, 0, []byte("cbcs"), be32(0x10000)), mkbox("schi", tenc))
		entry = mkbox("enca", entryHdr, mkbox("dec3", dec), sinf)
	} else {
		entry = mkbox("ec-3", entryHdr, mkbox("dec3", dec))
	}
	stsd := mkfull("stsd", 0, 0, be32(1), entry)
	mdhd := mkfull("mdhd", 0, 0, be32(0), be32(0), be32(48000), be32(0), be16(0x55c4), be16(0))
	tkhd := mkfull("tkhd", 0, 7, be32(0), be32(0), be32(1), make([]byte, 68))
	trak := mkbox("trak", tkhd, mkbox("mdia", mdhd, mkfull("hdlr", 0, 0, be32(0), []byte("soun"), make([]byte, 13)),
		mkbox("minf", mkbox("stbl", stsd, mkfull("stts", 0, 0, be32(0))))))
	return cat(mkbox("ftyp", []byte("iso8"), be32(0)), mkbox("moov", mkfull("mvhd", 0, 0, make([]byte, 96)), trak,
		mkbox("mvex", mkfull("trex", 0, 0, be32(1), be32(1), be32(1536), be32(0), be32(0)))))
}

// An E-AC-3 init segment: the codec, the 5.1 bed's channels (five full
// channels and the LFE), the rate, the JOC flag, the dec3 body as the codec
// configuration, no encoder delay, and the encryption of the enca entry.
func TestParseInitEAC3(t *testing.T) {
	dec := dec3(7, 1, true)
	in, err := ParseInit(mkEAC3Init(true, dec))
	if err != nil {
		t.Fatal(err)
	}
	if in.Codec != CodecEAC3 || in.Channels != 6 || in.SampleRate != 48000 || !in.JOC || !bytes.Equal(in.AudioConfig, dec) {
		t.Fatalf("audio: %+v", in)
	}
	if !in.Protected || in.Scheme != "cbcs" || in.CryptByte != 1 || in.SkipByte != 9 || !bytes.Equal(in.KID, testKID) || len(in.ConstantIV) != 16 {
		t.Fatalf("encryption: %+v", in)
	}
	if got := in.Priming(); got != 0 {
		t.Errorf("priming %v, want none for E-AC-3", got)
	}
}

func TestParseInitEAC3Layouts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		acmod    int
		lfe      int
		joc      bool
		channels int
	}{
		{"stereo", 2, 0, false, 2},
		{"3/2 without LFE", 7, 0, false, 5},
		{"5.1", 7, 1, false, 6},
		{"5.1 with JOC", 7, 1, true, 6},
		{"mono", 1, 0, false, 1},
	} {
		in, err := ParseInit(mkEAC3Init(false, dec3(tc.acmod, tc.lfe, tc.joc)))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if in.Channels != tc.channels || in.JOC != tc.joc || in.Protected {
			t.Errorf("%s: %d channels, JOC %v, protected %v", tc.name, in.Channels, in.JOC, in.Protected)
		}
	}
	// A truncated box is refused.
	if _, err := ParseInit(mkEAC3Init(false, []byte{0x30})); err == nil {
		t.Error("a truncated dec3 was accepted")
	}
}

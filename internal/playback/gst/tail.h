// The output tail (tail.c): Sona's audio processing between the decoded
// PCM and the sink, rebuilt with every output pipeline:
//
//   audioconvert ! volume name=pregain ! equalizer-10bands name=eq
//     ! audioconvert ! audioresample ! volume name=vol ! limiter ! audioconvert
//
// pregain is the equaliser's preamp (headroom for its boosts), vol the
// user's volume (up to its boost above unity, playback.VolumeGain) and
// limiter the true-peak limiter (limiter.c) that makes whatever gain is
// left over safe, whichever lane fed the tail. A sona_tail keeps the settings across rebuilds and
// applies changes to the live bin at once (the next buffer through it).
#ifndef SONA_TAIL_H_
#define SONA_TAIL_H_

#include <gst/gst.h>
#include <stddef.h>
#include <stdint.h>

#define SONA_EQ_BANDS 10

typedef struct sona_tail sona_tail;

// sona_tail_create returns a tail at unity volume with a flat equaliser.
sona_tail* sona_tail_create(void);
void sona_tail_destroy(sona_tail* t);

// sona_tail_build makes a new bin with ghost "sink" and "src" pads, set to
// t's settings, and makes it the bin t's setters change (until it is
// finalized). Without equalizer-10bands installed the bin has no
// equaliser. Returns NULL with err set on failure.
GstElement* sona_tail_build(sona_tail* t, char* err, size_t errlen);

void sona_tail_set_volume(sona_tail* t, double linear);
// sona_tail_set_eq sets the preamp (dB) and the band gains (dB).
void sona_tail_set_eq(sona_tail* t, double pregain_db, const double bands_db[SONA_EQ_BANDS]);

// sona_tail_meter has the audio in bin (made by sona_tail_build) measured:
// every buffer leaving the first audioconvert (so interleaved, in the format
// the decoder produced or one the pregain accepts), before the pregain, the
// equaliser and the volume (the track's own loudness, not the listener's
// settings), is handed to the Go function sonaMeter (tail.go) as interleaved
// float samples with the stream time of its first frame. handle says whose it
// is. A format it cannot read (not raw integer or float audio of 16 or 32
// bits, or 64-bit float) is skipped. Call it once, before the bin plays.
void sona_tail_meter(GstElement* bin, uintptr_t handle);

// sona_tail_read reads the live bin's settings back from its elements
// (volume and pregain linear, bands in dB). Returns 0 when no bin is live
// or it has no equaliser (bands then untouched).
int sona_tail_read(sona_tail* t, double* volume, double* pregain, double bands_db[SONA_EQ_BANDS]);

// sona_tail_tap has every buffer leaving t's live bin (the audio the sink
// is given, when it is float) handed to the Go function sonaTap (tap.go).
// It exists for the tests, which watch what the whole tail did.
void sona_tail_tap(sona_tail* t, uintptr_t handle);

#endif  // SONA_TAIL_H_

// The output limiter element (limiter.c): the last stage of the tail, a
// true-peak look-ahead limiter on interleaved F32LE audio of any rate and
// channel count. The signal processing is Go's (internal/playback/limiter);
// the element is its home in the pipeline: it delays the audio by the
// limiter's look-ahead, drains what is delayed when the stream ends, and
// reports the delay as latency.
#ifndef SONA_LIMITER_H_
#define SONA_LIMITER_H_

#include <gst/gst.h>

// sona_limiter_make returns a new limiter element named name, which is
// not an installed plugin: it is part of Sona.
GstElement* sona_limiter_make(const char* name);

#endif  // SONA_LIMITER_H_

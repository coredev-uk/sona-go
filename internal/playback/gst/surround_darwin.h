// The Dolby Atmos path on macOS (surround_darwin.m): Apple's E-AC-3 stream,
// decrypted in the child, is handed still compressed to an
// AVSampleBufferAudioRenderer, which decodes it and gives it to macOS's own
// spatial renderer (head tracking and room on AirPods, speaker
// virtualisation, the LFE kept). Nothing is decoded in Sona; a second,
// quiet GStreamer pipeline (surround_meter_darwin.c) decodes the same
// access units only to measure the band loudness (levels), as the mixer's
// meter does for the AAC lanes.
#ifndef SONA_SURROUND_H_
#define SONA_SURROUND_H_

#include <stddef.h>
#include <stdint.h>

typedef struct sona_sur sona_sur;

// sona_sur_new builds the renderer and its synchroniser, paused. device_uid
// is a Core Audio device UID, or NULL/"" to follow the system default.
sona_sur* sona_sur_new(const char* device_uid, char* err, size_t errlen);
void sona_sur_free(sona_sur* s);

// sona_sur_load starts track gen: it flushes what was queued, describes the
// stream (cookie is the dec3 box body, may be empty) and parks the clock at
// start_ns, paused. Returns 0 or -1 with err set.
int sona_sur_load(sona_sur* s, uint64_t gen, const uint8_t* cookie, size_t cookie_len, int rate, int channels,
                  int64_t start_ns, char* err, size_t errlen);

enum { SONA_SUR_OK = 0, SONA_SUR_STALE = 1, SONA_SUR_FAILED = 2 };
// sona_sur_push queues one access unit (a copy is made), waiting while more
// than the lead is queued. STALE when gen is no longer the loaded track.
int sona_sur_push(sona_sur* s, uint64_t gen, const uint8_t* data, size_t n, int64_t pts_ns, int64_t dur_ns);
// sona_sur_end says gen has no more access units.
void sona_sur_end(sona_sur* s, uint64_t gen);

// sona_sur_play and sona_sur_pause run and stop the clock. A play before
// the first access units have queued waits for them (the renderer would
// otherwise drop the audio the clock has passed).
int sona_sur_play(sona_sur* s);
int sona_sur_pause(sona_sur* s);
// sona_sur_stop drops what is queued and pauses.
void sona_sur_stop(sona_sur* s);
// sona_sur_position is the clock's media time; 0 before a track is loaded.
int sona_sur_position(sona_sur* s, int64_t* ns);
// sona_sur_queued_ns is the audio queued ahead of the clock.
int64_t sona_sur_queued_ns(sona_sur* s);
// sona_sur_volume sets the renderer's volume, 0..1.
void sona_sur_volume(sona_sur* s, double v);
// sona_sur_device moves the output to a device UID (NULL or "": nothing).
void sona_sur_device(sona_sur* s, const char* uid);
// sona_sur_poll: 1 once the track has played out, 2 if the renderer failed
// (err says why), else 0.
int sona_sur_poll(sona_sur* s, char* err, size_t errlen);

// The meter's decoder: E-AC-3 access units in, mono loudness out, through
// sonaMeter (tail.go) under handle. Positions are media time.
typedef struct sona_mdec sona_mdec;
sona_mdec* sona_mdec_new(uintptr_t handle, int rate, int channels, int64_t start_ns, char* err, size_t errlen);
void sona_mdec_free(sona_mdec* m);
int sona_mdec_push(sona_mdec* m, const uint8_t* data, size_t n, int64_t pts_ns, int64_t dur_ns);
void sona_mdec_end(sona_mdec* m);
// sona_mdec_run plays (1) or pauses (0) the decoder's clock.
int sona_mdec_run(sona_mdec* m, int playing);

#endif  // SONA_SURROUND_H_

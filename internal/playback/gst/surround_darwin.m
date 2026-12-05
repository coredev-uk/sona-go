#import <AVFoundation/AVFoundation.h>
#import <AudioToolbox/AudioToolbox.h>
#import <CoreMedia/CoreMedia.h>
#import <Foundation/Foundation.h>

#include <stdio.h>
#include <string.h>

#include "surround_darwin.h"

// The renderer is fed at most this far ahead of the clock: a segment or two,
// so a seek or a pause drops little, and the parent's read-ahead is the rest.
static const double kLead = 10.0;
// The clock starts once this much is queued (or the track has ended).
static const double kStartAfter = 0.4;

@interface SonaSur : NSObject {
 @public
  AVSampleBufferAudioRenderer* renderer;
  AVSampleBufferRenderSynchronizer* sync;
  CMAudioFormatDescriptionRef fmt;
  NSCondition* cond;
  uint64_t gen;
  BOOL loaded, ended, wantPlay, running, closed, reported;
  int64_t queuedEnd;  // ns of media time the queued access units reach
  int64_t endAt;      // ns where the track ends, once it has
  NSString* failure;
}
@end

@implementation SonaSur
@end

static void seterr(char* err, size_t n, NSString* msg) {
  if (err && n) snprintf(err, n, "%s", msg.UTF8String);
}

static CMTime ns2time(int64_t ns) { return CMTimeMake(ns, 1000000000); }
static int64_t time2ns(CMTime t) {
  if (!CMTIME_IS_NUMERIC(t)) return 0;
  return (int64_t)(CMTimeGetSeconds(t) * 1e9);
}

// nowNS is the clock's media time. With the lock held.
static int64_t nowNS(SonaSur* s) { return time2ns(s->sync.currentTime); }

// startIfDueLocked runs the clock once play was asked for and enough is queued.
static void startIfDueLocked(SonaSur* s) {
  if (!s->wantPlay || s->running || !s->loaded) return;
  if (s->ended || (double)(s->queuedEnd - nowNS(s)) >= kStartAfter * 1e9) {
    s->running = YES;
    s->sync.rate = 1.0;
  }
}

sona_sur* sona_sur_new(const char* uid, char* err, size_t errlen) {
  @autoreleasepool {
    SonaSur* s = [SonaSur new];
    s->renderer = [AVSampleBufferAudioRenderer new];
    s->sync = [AVSampleBufferRenderSynchronizer new];
    if (!s->renderer || !s->sync) {
      seterr(err, errlen, @"AVSampleBufferAudioRenderer is not available");
      return NULL;
    }
    s->cond = [NSCondition new];
    // Multichannel content is spatialised by the system whatever this says;
    // asking for stereo too lets the system's setting apply to a stereo
    // Atmos downmix as it does to Music's.
    if (@available(macOS 12.0, *)) {
      s->renderer.allowedAudioSpatializationFormats = AVAudioSpatializationFormatMonoStereoAndMultichannel;
    }
    [s->sync addRenderer:s->renderer];
    sona_sur_device((sona_sur*)(__bridge void*)s, uid);
    return (sona_sur*)CFBridgingRetain(s);
  }
}

#define SUR(p) ((__bridge SonaSur*)(void*)(p))

void sona_sur_free(sona_sur* p) {
  if (!p) return;
  SonaSur* s = (SonaSur*)CFBridgingRelease((void*)p);
  [s->cond lock];
  s->closed = YES;
  [s->cond broadcast];
  [s->cond unlock];
  s->sync.rate = 0;
  [s->renderer flush];
  [s->sync removeRenderer:s->renderer atTime:kCMTimeZero completionHandler:nil];
  if (s->fmt) CFRelease(s->fmt);
  s->fmt = NULL;
}

void sona_sur_device(sona_sur* p, const char* uid) {
  SonaSur* s = SUR(p);
  if (!uid || !*uid) return;  // the renderer has no "default" to set: unset follows it
  s->renderer.audioOutputDeviceUniqueID = [NSString stringWithUTF8String:uid];
}

int sona_sur_load(sona_sur* p, uint64_t gen, const uint8_t* cookie, size_t cookie_len, int rate, int channels,
                  int64_t start_ns, char* err, size_t errlen) {
  SonaSur* s = SUR(p);
  @autoreleasepool {
    AudioStreamBasicDescription asbd = {0};
    asbd.mSampleRate = rate;
    asbd.mFormatID = kAudioFormatEnhancedAC3;
    asbd.mFramesPerPacket = 1536;
    asbd.mChannelsPerFrame = channels;
    CMAudioFormatDescriptionRef fmt = NULL;
    OSStatus st = CMAudioFormatDescriptionCreate(kCFAllocatorDefault, &asbd, 0, NULL, cookie_len, cookie_len ? cookie : NULL,
                                                 NULL, &fmt);
    if (st != noErr || !fmt) {
      seterr(err, errlen, [NSString stringWithFormat:@"E-AC-3 format description: OSStatus %d", (int)st]);
      return -1;
    }
    [s->cond lock];
    s->gen = gen;
    s->loaded = YES;
    s->ended = s->wantPlay = s->running = s->reported = NO;
    s->failure = nil;
    s->queuedEnd = start_ns;
    s->endAt = 0;
    if (s->fmt) CFRelease(s->fmt);
    s->fmt = fmt;
    s->sync.rate = 0;
    [s->renderer flush];
    [s->sync setRate:0 time:ns2time(start_ns)];
    [s->cond broadcast];
    [s->cond unlock];
    return 0;
  }
}

int sona_sur_push(sona_sur* p, uint64_t gen, const uint8_t* data, size_t n, int64_t pts_ns, int64_t dur_ns) {
  SonaSur* s = SUR(p);
  @autoreleasepool {
    [s->cond lock];
    for (;;) {
      if (s->closed || s->gen != gen) {
        [s->cond unlock];
        return SONA_SUR_STALE;
      }
      if (s->failure) {
        [s->cond unlock];
        return SONA_SUR_FAILED;
      }
      if ((double)(s->queuedEnd - nowNS(s)) < kLead * 1e9 && s->renderer.isReadyForMoreMediaData) break;
      [s->cond waitUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.02]];
    }
    CMBlockBufferRef bb = NULL;
    OSStatus st = CMBlockBufferCreateWithMemoryBlock(kCFAllocatorDefault, NULL, n, kCFAllocatorDefault, NULL, 0, n,
                                                     kCMBlockBufferAssureMemoryNowFlag, &bb);
    if (st == noErr) st = CMBlockBufferReplaceDataBytes(data, bb, 0, n);
    CMSampleBufferRef sb = NULL;
    if (st == noErr) {
      AudioStreamPacketDescription desc = {0, 0, (UInt32)n};
      st = CMAudioSampleBufferCreateReadyWithPacketDescriptions(kCFAllocatorDefault, bb, s->fmt, 1, ns2time(pts_ns), &desc, &sb);
    }
    if (bb) CFRelease(bb);
    if (st != noErr || !sb) {
      s->failure = [NSString stringWithFormat:@"building an E-AC-3 sample buffer: OSStatus %d", (int)st];
      [s->cond unlock];
      return SONA_SUR_FAILED;
    }
    [s->renderer enqueueSampleBuffer:sb];
    CFRelease(sb);
    if (pts_ns + dur_ns > s->queuedEnd) s->queuedEnd = pts_ns + dur_ns;
    startIfDueLocked(s);
    [s->cond unlock];
    return SONA_SUR_OK;
  }
}

void sona_sur_end(sona_sur* p, uint64_t gen) {
  SonaSur* s = SUR(p);
  [s->cond lock];
  if (s->gen == gen) {
    s->ended = YES;
    s->endAt = s->queuedEnd;
    startIfDueLocked(s);
  }
  [s->cond unlock];
}

int sona_sur_play(sona_sur* p) {
  SonaSur* s = SUR(p);
  [s->cond lock];
  s->wantPlay = YES;
  startIfDueLocked(s);
  [s->cond unlock];
  return 0;
}

int sona_sur_pause(sona_sur* p) {
  SonaSur* s = SUR(p);
  [s->cond lock];
  s->wantPlay = s->running = NO;
  s->sync.rate = 0;
  [s->cond unlock];
  return 0;
}

void sona_sur_stop(sona_sur* p) {
  SonaSur* s = SUR(p);
  [s->cond lock];
  s->gen++;
  s->loaded = s->wantPlay = s->running = s->ended = NO;
  s->sync.rate = 0;
  [s->renderer flush];
  [s->cond broadcast];
  [s->cond unlock];
}

int sona_sur_position(sona_sur* p, int64_t* ns) {
  SonaSur* s = SUR(p);
  [s->cond lock];
  BOOL ok = s->loaded;
  *ns = ok ? nowNS(s) : 0;
  [s->cond unlock];
  return ok;
}

int64_t sona_sur_queued_ns(sona_sur* p) {
  SonaSur* s = SUR(p);
  [s->cond lock];
  int64_t q = s->loaded ? s->queuedEnd - nowNS(s) : 0;
  [s->cond unlock];
  return q > 0 ? q : 0;
}

void sona_sur_volume(sona_sur* p, double v) {
  SonaSur* s = SUR(p);
  s->renderer.volume = (float)(v < 0 ? 0 : v > 1 ? 1 : v);
}

int sona_sur_poll(sona_sur* p, char* err, size_t errlen) {
  SonaSur* s = SUR(p);
  int r = 0;
  [s->cond lock];
  if (s->loaded && !s->reported) {
    if (!s->failure && s->renderer.status == AVQueuedSampleBufferRenderingStatusFailed) {
      NSError* e = s->renderer.error;
      s->failure = e ? e.localizedDescription : @"the audio renderer failed";
    }
    if (s->failure) {
      seterr(err, errlen, s->failure);
      s->reported = YES;
      r = 2;
    } else if (s->ended && s->running && nowNS(s) >= s->endAt - 20000000) {
      s->reported = YES;
      r = 1;
    }
  }
  [s->cond unlock];
  return r;
}

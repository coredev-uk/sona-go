#include "tail.h"

#include "limiter.h"

#include <math.h>
#include <stdio.h>
#include <string.h>

struct sona_tail {
  GMutex mu;
  double volume;
  double pregain_db;
  double bands_db[SONA_EQ_BANDS];
  GWeakRef bin;  // the live bin, if any
};

sona_tail* sona_tail_create(void) {
  sona_tail* t = g_new0(sona_tail, 1);
  g_mutex_init(&t->mu);
  g_weak_ref_init(&t->bin, NULL);
  t->volume = 1;
  return t;
}

void sona_tail_destroy(sona_tail* t) {
  if (!t) return;
  g_weak_ref_clear(&t->bin);
  g_mutex_clear(&t->mu);
  g_free(t);
}

static GstElement* child(GstElement* bin, const char* name) {
  return gst_bin_get_by_name(GST_BIN(bin), name);  // ref'd or NULL
}

// apply_locked sets bin's elements to t's settings; with mu held.
static void apply_locked(sona_tail* t, GstElement* bin) {
  GstElement* e;
  if ((e = child(bin, "vol"))) {
    g_object_set(e, "volume", t->volume, NULL);
    gst_object_unref(e);
  }
  if ((e = child(bin, "pregain"))) {
    g_object_set(e, "volume", pow(10, t->pregain_db / 20), NULL);
    gst_object_unref(e);
  }
  if ((e = child(bin, "eq"))) {
    char prop[8];
    for (int i = 0; i < SONA_EQ_BANDS; i++) {
      snprintf(prop, sizeof prop, "band%d", i);
      g_object_set(e, prop, t->bands_db[i], NULL);
    }
    gst_object_unref(e);
  }
}

GstElement* sona_tail_build(sona_tail* t, char* err, size_t errlen) {
  GstElement* bin = gst_bin_new("tail");
  // The limiter (limiter.c, Sona's own element) is last, so that it sees the
  // signal as it will leave: after the equaliser and the volume, which may
  // both add gain. It works on float, so the volume runs on float too and a
  // converter after it hands the sink the format it wants.
  const char* factories[] = {"audioconvert", "volume", "equalizer-10bands", "audioconvert", "audioresample", "volume", NULL, "audioconvert"};
  const char* names[] = {"conv-in", "pregain", "eq", "conv-out", "resample", "vol", "limiter", "conv-sink"};
  GstElement* prev = NULL;
  GstElement* first = NULL;
  for (int i = 0; i < 8; i++) {
    GstElement* el = factories[i] ? gst_element_factory_make(factories[i], names[i]) : sona_limiter_make(names[i]);
    if (!el) {
      if (i == 2) continue;  // no equaliser: play without one
      snprintf(err, errlen, "GStreamer element %s is not installed", factories[i]);
      gst_object_unref(bin);
      return NULL;
    }
    gst_bin_add(GST_BIN(bin), el);
    if (prev && !gst_element_link(prev, el)) {
      snprintf(err, errlen, "cannot link %s ! %s", GST_ELEMENT_NAME(prev), names[i]);
      gst_object_unref(bin);
      return NULL;
    }
    if (!first) first = el;
    prev = el;
  }
  GstPad* sink = gst_element_get_static_pad(first, "sink");
  GstPad* src = gst_element_get_static_pad(prev, "src");
  gst_element_add_pad(bin, gst_ghost_pad_new("sink", sink));
  gst_element_add_pad(bin, gst_ghost_pad_new("src", src));
  gst_object_unref(sink);
  gst_object_unref(src);
  g_mutex_lock(&t->mu);
  apply_locked(t, bin);
  g_weak_ref_set(&t->bin, bin);
  g_mutex_unlock(&t->mu);
  return bin;
}

// update applies t's settings to the live bin; with mu held.
static void update_locked(sona_tail* t) {
  GstElement* bin = g_weak_ref_get(&t->bin);
  if (!bin) return;
  apply_locked(t, bin);
  gst_object_unref(bin);
}

void sona_tail_set_volume(sona_tail* t, double linear) {
  g_mutex_lock(&t->mu);
  t->volume = linear;
  update_locked(t);
  g_mutex_unlock(&t->mu);
}

void sona_tail_set_eq(sona_tail* t, double pregain_db, const double bands_db[SONA_EQ_BANDS]) {
  g_mutex_lock(&t->mu);
  t->pregain_db = pregain_db;
  for (int i = 0; i < SONA_EQ_BANDS; i++) t->bands_db[i] = bands_db[i];
  update_locked(t);
  g_mutex_unlock(&t->mu);
}

int sona_tail_read(sona_tail* t, double* volume, double* pregain, double bands_db[SONA_EQ_BANDS]) {
  GstElement* bin = g_weak_ref_get(&t->bin);
  if (!bin) return 0;
  int ok = 0;
  GstElement* e;
  if ((e = child(bin, "vol"))) {
    g_object_get(e, "volume", volume, NULL);
    gst_object_unref(e);
  }
  if ((e = child(bin, "pregain"))) {
    g_object_get(e, "volume", pregain, NULL);
    gst_object_unref(e);
  }
  if ((e = child(bin, "eq"))) {
    char prop[8];
    for (int i = 0; i < SONA_EQ_BANDS; i++) {
      snprintf(prop, sizeof prop, "band%d", i);
      g_object_get(e, prop, &bands_db[i], NULL);
    }
    gst_object_unref(e);
    ok = 1;
  }
  gst_object_unref(bin);
  return ok;
}

// sonaMeter is implemented in Go (tail.go): it measures frames frames of
// interleaved float audio whose first frame is at stream time pos_ns.
extern void sonaMeter(uintptr_t handle, float* samples, size_t frames, int channels, int rate, int64_t pos_ns);

typedef struct {
  uintptr_t handle;
  float* scratch;
  size_t cap;  // floats in scratch
} meter;

static void meter_free(gpointer p) {
  meter* m = p;
  g_free(m->scratch);
  g_free(m);
}

enum { METER_NONE, METER_F32, METER_F64, METER_S16, METER_S32, METER_S24_32 };

// meter_format classifies a raw audio format the meter reads: interleaved
// native-endian (little) float or integer samples.
static int meter_format(const char* f) {
#if G_BYTE_ORDER == G_LITTLE_ENDIAN
  if (!f) return METER_NONE;
  if (!strcmp(f, "F32LE")) return METER_F32;
  if (!strcmp(f, "F64LE")) return METER_F64;
  if (!strcmp(f, "S16LE")) return METER_S16;
  if (!strcmp(f, "S32LE")) return METER_S32;
  if (!strcmp(f, "S24_32LE")) return METER_S24_32;
#endif
  return METER_NONE;
}

static GstPadProbeReturn meter_probe(GstPad* pad, GstPadProbeInfo* info, gpointer user) {
  meter* m = user;
  GstBuffer* buf = GST_PAD_PROBE_INFO_BUFFER(info);
  if (!buf || !GST_BUFFER_PTS_IS_VALID(buf) || GST_BUFFER_FLAG_IS_SET(buf, GST_BUFFER_FLAG_GAP)) return GST_PAD_PROBE_OK;
  GstCaps* caps = gst_pad_get_current_caps(pad);
  if (!caps) return GST_PAD_PROBE_OK;
  const GstStructure* s = gst_caps_get_structure(caps, 0);
  int rate = 0, channels = 0, kind = METER_NONE;
  const char* layout = gst_structure_get_string(s, "layout");
  if (gst_structure_has_name(s, "audio/x-raw") && (!layout || !strcmp(layout, "interleaved")) &&
      gst_structure_get_int(s, "rate", &rate) && gst_structure_get_int(s, "channels", &channels)) {
    kind = meter_format(gst_structure_get_string(s, "format"));
  }
  gst_caps_unref(caps);
  if (kind == METER_NONE || rate <= 0 || channels <= 0) return GST_PAD_PROBE_OK;
  // The stream time of the buffer: the position in the file, the one the
  // pipeline's position query reports.
  GstEvent* ev = gst_pad_get_sticky_event(pad, GST_EVENT_SEGMENT, 0);
  if (!ev) return GST_PAD_PROBE_OK;
  const GstSegment* seg = NULL;
  gst_event_parse_segment(ev, &seg);
  guint64 at = seg && seg->format == GST_FORMAT_TIME ? gst_segment_to_stream_time(seg, GST_FORMAT_TIME, GST_BUFFER_PTS(buf))
                                                     : GST_CLOCK_TIME_NONE;
  gst_event_unref(ev);
  if (at == GST_CLOCK_TIME_NONE) return GST_PAD_PROBE_OK;
  GstMapInfo map;
  if (!gst_buffer_map(buf, &map, GST_MAP_READ)) return GST_PAD_PROBE_OK;
  size_t width = kind == METER_F64 ? 8 : kind == METER_S16 ? 2 : 4;
  size_t frames = map.size / (width * (size_t)channels);
  size_t n = frames * (size_t)channels;
  if (n > 0) {
    if (m->cap < n) {
      g_free(m->scratch);
      m->scratch = g_new(float, n);
      m->cap = n;
    }
    switch (kind) {
      case METER_F32:
        memcpy(m->scratch, map.data, n * sizeof(float));
        break;
      case METER_F64:
        for (size_t i = 0; i < n; i++) {
          double v;
          memcpy(&v, map.data + i * 8, sizeof v);
          m->scratch[i] = (float)v;
        }
        break;
      case METER_S16:
        for (size_t i = 0; i < n; i++) {
          gint16 v;
          memcpy(&v, map.data + i * 2, sizeof v);
          m->scratch[i] = (float)v / 32768.0f;
        }
        break;
      default: {
        float scale = kind == METER_S32 ? 1.0f / 2147483648.0f : 1.0f / 8388608.0f;
        for (size_t i = 0; i < n; i++) {
          gint32 v;
          memcpy(&v, map.data + i * 4, sizeof v);
          m->scratch[i] = (float)v * scale;
        }
      }
    }
  }
  gst_buffer_unmap(buf, &map);
  if (n > 0) sonaMeter(m->handle, m->scratch, frames, channels, rate, (int64_t)at);
  return GST_PAD_PROBE_OK;
}

void sona_tail_meter(GstElement* bin, uintptr_t handle) {
  GstElement* e = child(bin, "conv-in");
  if (!e) return;
  // After the conversion: decoders hand on planar audio (avdec_aac), which
  // audioconvert interleaves for the volume and equaliser that follow.
  GstPad* pad = gst_element_get_static_pad(e, "src");
  meter* m = g_new0(meter, 1);
  m->handle = handle;
  gst_pad_add_probe(pad, GST_PAD_PROBE_TYPE_BUFFER, meter_probe, m, meter_free);
  gst_object_unref(pad);
  gst_object_unref(e);
}

// sonaTap is implemented in Go (tap.go): it is handed each buffer's
// interleaved float audio.
extern void sonaTap(uintptr_t handle, float* samples, size_t frames, int channels);

static GstPadProbeReturn tap_probe(GstPad* pad, GstPadProbeInfo* info, gpointer user) {
  GstBuffer* buf = GST_PAD_PROBE_INFO_BUFFER(info);
  GstCaps* caps = gst_pad_get_current_caps(pad);
  if (!buf || !caps) {
    if (caps) gst_caps_unref(caps);
    return GST_PAD_PROBE_OK;
  }
  const GstStructure* s = gst_caps_get_structure(caps, 0);
  const char* format = gst_structure_get_string(s, "format");
  int channels = 0;
  gst_structure_get_int(s, "channels", &channels);
  gboolean f32 = format && !strcmp(format, "F32LE");
  gst_caps_unref(caps);
  GstMapInfo map;
  if (!f32 || channels <= 0 || !gst_buffer_map(buf, &map, GST_MAP_READ)) return GST_PAD_PROBE_OK;
  sonaTap((uintptr_t)user, (float*)map.data, map.size / (sizeof(float) * (size_t)channels), channels);
  gst_buffer_unmap(buf, &map);
  return GST_PAD_PROBE_OK;
}

void sona_tail_tap(sona_tail* t, uintptr_t handle) {
  GstElement* bin = g_weak_ref_get(&t->bin);
  if (!bin) return;
  GstPad* pad = gst_element_get_static_pad(bin, "src");
  gst_pad_add_probe(pad, GST_PAD_PROBE_TYPE_BUFFER, tap_probe, (gpointer)handle, NULL);
  gst_object_unref(pad);
  gst_object_unref(bin);
}

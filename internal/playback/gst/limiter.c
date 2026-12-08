#include "limiter.h"

#include <gst/base/gstbasetransform.h>
#include <stdint.h>
#include <string.h>

// The limiter's signal processing is in Go (limiter.go exports these, with
// the *limiter.Limiter of a handle): sonaLimiterNew makes one for a stream
// of the given rate and channels, sonaLimiterLatency is the frames it
// delays the audio by, sonaLimiterProcess limits frames of interleaved
// float audio in place (its output is the audio of that many frames
// earlier), sonaLimiterReset forgets the stream and sonaLimiterFree ends it.
extern uintptr_t sonaLimiterNew(int rate, int channels);
extern int sonaLimiterLatency(uintptr_t handle);
extern void sonaLimiterProcess(uintptr_t handle, float* samples, size_t frames);
extern void sonaLimiterReset(uintptr_t handle);
extern void sonaLimiterFree(uintptr_t handle);

typedef struct {
  GstBaseTransform parent;
  uintptr_t handle;  // 0 until the caps are known
  int rate, channels, latency;
  GstClockTime end;  // the end of the last buffer's time; none before the first
} SonaLimiter;

typedef struct {
  GstBaseTransformClass parent_class;
} SonaLimiterClass;

G_DEFINE_TYPE(SonaLimiter, sona_limiter, GST_TYPE_BASE_TRANSFORM)

static GstStaticPadTemplate limiter_sink = GST_STATIC_PAD_TEMPLATE(
    "sink", GST_PAD_SINK, GST_PAD_ALWAYS,
    GST_STATIC_CAPS("audio/x-raw, format=(string)F32LE, layout=(string)interleaved, rate=(int)[1, 2147483647], "
                    "channels=(int)[1, 2147483647]"));
static GstStaticPadTemplate limiter_src = GST_STATIC_PAD_TEMPLATE(
    "src", GST_PAD_SRC, GST_PAD_ALWAYS,
    GST_STATIC_CAPS("audio/x-raw, format=(string)F32LE, layout=(string)interleaved, rate=(int)[1, 2147483647], "
                    "channels=(int)[1, 2147483647]"));

static void limiter_end(SonaLimiter* l) {
  if (l->handle) sonaLimiterFree(l->handle);
  l->handle = 0;
}

static gboolean limiter_set_caps(GstBaseTransform* t, GstCaps* in, GstCaps* out) {
  SonaLimiter* l = (SonaLimiter*)t;
  const GstStructure* s = gst_caps_get_structure(in, 0);
  int rate = 0, channels = 0;
  if (!gst_structure_get_int(s, "rate", &rate) || !gst_structure_get_int(s, "channels", &channels)) return FALSE;
  if (l->handle && l->rate == rate && l->channels == channels) return TRUE;
  limiter_end(l);
  l->rate = rate;
  l->channels = channels;
  l->handle = sonaLimiterNew(rate, channels);
  l->latency = sonaLimiterLatency(l->handle);
  return TRUE;
}

static gboolean limiter_stop(GstBaseTransform* t) {
  SonaLimiter* l = (SonaLimiter*)t;
  limiter_end(l);
  l->end = GST_CLOCK_TIME_NONE;
  return TRUE;
}

static GstFlowReturn limiter_transform_ip(GstBaseTransform* t, GstBuffer* buf) {
  SonaLimiter* l = (SonaLimiter*)t;
  if (!l->handle) return GST_FLOW_NOT_NEGOTIATED;
  GstMapInfo map;
  if (!gst_buffer_map(buf, &map, GST_MAP_READWRITE)) return GST_FLOW_ERROR;
  size_t frames = map.size / (sizeof(float) * (size_t)l->channels);
  if (frames > 0) sonaLimiterProcess(l->handle, (float*)map.data, frames);
  gst_buffer_unmap(buf, &map);
  if (GST_BUFFER_PTS_IS_VALID(buf)) {
    GstClockTime d = GST_BUFFER_DURATION_IS_VALID(buf) ? GST_BUFFER_DURATION(buf)
                                                       : gst_util_uint64_scale(frames, GST_SECOND, l->rate);
    l->end = GST_BUFFER_PTS(buf) + d;
  }
  return GST_FLOW_OK;
}

// limiter_drain pushes the audio still in the delay (the last look-ahead's
// worth) downstream, by feeding the limiter as much silence.
static void limiter_drain(SonaLimiter* l) {
  if (!l->handle || l->latency <= 0) return;
  size_t size = (size_t)l->latency * (size_t)l->channels * sizeof(float);
  GstBuffer* buf = gst_buffer_new_allocate(NULL, size, NULL);
  GstMapInfo map;
  if (!buf || !gst_buffer_map(buf, &map, GST_MAP_WRITE)) {
    if (buf) gst_buffer_unref(buf);
    return;
  }
  memset(map.data, 0, size);
  sonaLimiterProcess(l->handle, (float*)map.data, (size_t)l->latency);
  gst_buffer_unmap(buf, &map);
  if (l->end != GST_CLOCK_TIME_NONE) {
    GST_BUFFER_PTS(buf) = l->end;
    GST_BUFFER_DURATION(buf) = gst_util_uint64_scale(l->latency, GST_SECOND, l->rate);
  }
  gst_pad_push(GST_BASE_TRANSFORM_SRC_PAD(l), buf);  // a flush or a refusal drops it
}

static gboolean limiter_sink_event(GstBaseTransform* t, GstEvent* ev) {
  SonaLimiter* l = (SonaLimiter*)t;
  switch (GST_EVENT_TYPE(ev)) {
    case GST_EVENT_EOS:
      limiter_drain(l);
      break;
    case GST_EVENT_FLUSH_STOP:
      // What a flush left in the delay belongs to a stream that is gone.
      if (l->handle) sonaLimiterReset(l->handle);
      l->end = GST_CLOCK_TIME_NONE;
      break;
    default:
      break;
  }
  return GST_BASE_TRANSFORM_CLASS(sona_limiter_parent_class)->sink_event(t, ev);
}

// limiter_query adds the look-ahead to the latency of the stream.
static gboolean limiter_query(GstBaseTransform* t, GstPadDirection dir, GstQuery* q) {
  SonaLimiter* l = (SonaLimiter*)t;
  gboolean ok = GST_BASE_TRANSFORM_CLASS(sona_limiter_parent_class)->query(t, dir, q);
  if (ok && dir == GST_PAD_SRC && GST_QUERY_TYPE(q) == GST_QUERY_LATENCY && l->handle) {
    gboolean live;
    GstClockTime min, max;
    gst_query_parse_latency(q, &live, &min, &max);
    GstClockTime own = gst_util_uint64_scale(l->latency, GST_SECOND, l->rate);
    gst_query_set_latency(q, live, min + own, max == GST_CLOCK_TIME_NONE ? max : max + own);
  }
  return ok;
}

static void limiter_finalize(GObject* o) {
  limiter_end((SonaLimiter*)o);
  G_OBJECT_CLASS(sona_limiter_parent_class)->finalize(o);
}

static void sona_limiter_class_init(SonaLimiterClass* klass) {
  G_OBJECT_CLASS(klass)->finalize = limiter_finalize;
  GstElementClass* ec = GST_ELEMENT_CLASS(klass);
  gst_element_class_add_static_pad_template(ec, &limiter_sink);
  gst_element_class_add_static_pad_template(ec, &limiter_src);
  gst_element_class_set_static_metadata(ec, "Sona limiter", "Filter/Effect/Audio",
                                        "True-peak look-ahead limiter (processing in Go)", "Sona");
  GstBaseTransformClass* bc = GST_BASE_TRANSFORM_CLASS(klass);
  bc->set_caps = limiter_set_caps;
  bc->stop = limiter_stop;
  bc->transform_ip = limiter_transform_ip;
  bc->sink_event = limiter_sink_event;
  bc->query = limiter_query;
}

static void sona_limiter_init(SonaLimiter* l) {
  l->end = GST_CLOCK_TIME_NONE;
  gst_base_transform_set_in_place(GST_BASE_TRANSFORM(l), TRUE);
}

GstElement* sona_limiter_make(const char* name) { return g_object_new(sona_limiter_get_type(), "name", name, NULL); }

// The Atmos path's meter (surround_darwin.h): the renderer decodes the
// E-AC-3 for the ears, and nothing of its output is reachable, so the band
// loudness the now-playing bars need comes from a second, silent decode of
// the same access units: appsrc ! avdec_eac3 ! mono ! appsink, paced by the
// pipeline's clock (it runs only while the renderer's does) and measured by
// sonaMeter (tail.go) as the file pipeline's tail is. The mono fold is
// GStreamer's own (the LFE is not in it); the bars read bass, mids and
// highs, so the bed's front channels carry them. Nothing reaches any sink.
#include <gst/app/gstappsrc.h>
#include <gst/app/gstappsink.h>
#include <gst/gst.h>
#include <stdio.h>
#include <string.h>

#include "surround_darwin.h"

extern void sonaMeter(uintptr_t handle, float* samples, size_t frames, int channels, int rate, int64_t pos_ns);

struct sona_mdec {
  GstElement* pipe;
  GstElement* src;
  uintptr_t handle;
  int64_t start_ns;
  int rate;
};

static GstFlowReturn on_sample(GstAppSink* sink, gpointer user) {
  sona_mdec* m = user;
  GstSample* sample = gst_app_sink_pull_sample(sink);
  if (!sample) return GST_FLOW_OK;
  GstBuffer* buf = gst_sample_get_buffer(sample);
  if (buf && GST_BUFFER_PTS_IS_VALID(buf)) {
    GstMapInfo map;
    if (gst_buffer_map(buf, &map, GST_MAP_READ)) {
      size_t frames = map.size / sizeof(float);
      if (frames > 0) {
        // The buffer's time is running time from the decoder's start; the
        // meter wants the track position.
        sonaMeter(m->handle, (float*)map.data, frames, 1, m->rate, (int64_t)GST_BUFFER_PTS(buf) + m->start_ns);
      }
      gst_buffer_unmap(buf, &map);
    }
  }
  gst_sample_unref(sample);
  return GST_FLOW_OK;
}

sona_mdec* sona_mdec_new(uintptr_t handle, int rate, int channels, int64_t start_ns, char* err, size_t errlen) {
  GError* gerr = NULL;
  GstElement* pipe = gst_parse_launch(
      "appsrc name=src format=time block=false max-bytes=0 is-live=false"
      " ! avdec_eac3 ! audioconvert ! audioresample"
      " ! audio/x-raw,format=F32LE,layout=interleaved,channels=1,rate=48000"
      " ! appsink name=sink sync=true max-buffers=8 drop=false",
      &gerr);
  if (!pipe) {
    snprintf(err, errlen, "%s", gerr ? gerr->message : "the meter's pipeline");
    if (gerr) g_error_free(gerr);
    return NULL;
  }
  if (gerr) g_error_free(gerr);
  sona_mdec* m = g_new0(sona_mdec, 1);
  m->pipe = pipe;
  m->handle = handle;
  m->start_ns = start_ns;
  m->rate = 48000;
  m->src = gst_bin_get_by_name(GST_BIN(pipe), "src");
  GstCaps* caps = gst_caps_new_simple("audio/x-eac3", "framed", G_TYPE_BOOLEAN, TRUE, "alignment", G_TYPE_STRING, "frame",
                                      "rate", G_TYPE_INT, rate, "channels", G_TYPE_INT, channels, NULL);
  gst_app_src_set_caps(GST_APP_SRC(m->src), caps);
  gst_caps_unref(caps);
  GstElement* sink = gst_bin_get_by_name(GST_BIN(pipe), "sink");
  GstAppSinkCallbacks cb = {0};
  cb.new_sample = on_sample;
  gst_app_sink_set_callbacks(GST_APP_SINK(sink), &cb, m, NULL);
  gst_object_unref(sink);
  if (gst_element_set_state(pipe, GST_STATE_PAUSED) == GST_STATE_CHANGE_FAILURE) {
    snprintf(err, errlen, "the meter's pipeline would not start");
    sona_mdec_free(m);
    return NULL;
  }
  return m;
}

void sona_mdec_free(sona_mdec* m) {
  if (!m) return;
  gst_element_set_state(m->pipe, GST_STATE_NULL);
  if (m->src) gst_object_unref(m->src);
  gst_object_unref(m->pipe);
  g_free(m);
}

int sona_mdec_push(sona_mdec* m, const uint8_t* data, size_t n, int64_t pts_ns, int64_t dur_ns) {
  GstBuffer* buf = gst_buffer_new_memdup(data, n);
  GST_BUFFER_PTS(buf) = GST_BUFFER_DTS(buf) = (guint64)(pts_ns - m->start_ns > 0 ? pts_ns - m->start_ns : 0);
  GST_BUFFER_DURATION(buf) = (guint64)dur_ns;
  return gst_app_src_push_buffer(GST_APP_SRC(m->src), buf) == GST_FLOW_OK ? 0 : -1;
}

void sona_mdec_end(sona_mdec* m) { gst_app_src_end_of_stream(GST_APP_SRC(m->src)); }

int sona_mdec_run(sona_mdec* m, int playing) {
  return gst_element_set_state(m->pipe, playing ? GST_STATE_PLAYING : GST_STATE_PAUSED) == GST_STATE_CHANGE_FAILURE ? -1 : 0;
}

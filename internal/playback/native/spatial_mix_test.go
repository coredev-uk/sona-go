//go:build linux || (cgo && (darwin || windows))

package native

import (
	"bytes"
	"errors"
	"log/slog"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/gst"
	"github.com/coredev-uk/sona-go/internal/playback/soundcheck"
)

// fakeOutput stands in for the system's output: what it is now (the engine
// reads it through Engine.outputKind), or that it can't be read.
type fakeOutput struct {
	kind atomic.Int32
	fail atomic.Bool
}

func (o *fakeOutput) set(k playback.OutputKind) { o.kind.Store(int32(k)) }

func (o *fakeOutput) read(string) (playback.OutputKind, error) {
	if o.fail.Load() {
		return playback.OutputUnknown, errors.New("no output")
	}
	return playback.OutputKind(o.kind.Load()), nil
}

// mixHarness is a harness whose output is of kind k and whose Spatial Audio
// is set to mode. The output is read every 10 ms.
func mixHarness(t *testing.T, mode playback.SpatialMode, k playback.OutputKind) (*harness, *fakeOutput) {
	t.Helper()
	h := newHarness(t, -1, false)
	out := &fakeOutput{}
	out.set(k)
	h.e.outputKind, h.e.outPoll = out.read, 10*time.Millisecond
	h.e.SetSpatial(mode)
	return h, out
}

func playlistRequests(h *harness, id, rendition string) int {
	return h.fx.requests("/"+id+"/spatial/"+rendition+".m3u8", "")
}

// The setting and the output decide the rendition a Spatial Audio song
// plays: Apple's binaural render for headphones, its stereo fold-down for
// speakers, and for an output the system can't classify the fold-down too.
func TestSpatialPlaysTheRenditionTheSettingAndOutputChoose(t *testing.T) {
	const (
		binaural = "audio-stereo-256-binaural"
		downmix  = "audio-stereo-256-downmix"
	)
	for _, tc := range []struct {
		mode playback.SpatialMode
		out  playback.OutputKind
		want string // "" plays the stereo stream
	}{
		{playback.SpatialAutomatic, playback.OutputHeadphones, binaural},
		{playback.SpatialAutomatic, playback.OutputSpeakers, downmix},
		{playback.SpatialAutomatic, playback.OutputUnknown, downmix},
		{playback.SpatialHeadphones, playback.OutputHeadphones, binaural},
		{playback.SpatialHeadphones, playback.OutputSpeakers, binaural},
		{playback.SpatialHeadphones, playback.OutputUnknown, binaural},
		{playback.SpatialSpeakers, playback.OutputHeadphones, downmix},
		{playback.SpatialSpeakers, playback.OutputSpeakers, downmix},
		{playback.SpatialSpeakers, playback.OutputUnknown, downmix},
		{playback.SpatialOff, playback.OutputHeadphones, ""},
		{playback.SpatialOff, playback.OutputSpeakers, ""},
	} {
		t.Run(string(tc.mode)+"/"+tc.out.String(), func(t *testing.T) {
			h, _ := mixHarness(t, tc.mode, tc.out)
			if err := h.e.Play(ctx(t), "S1", 0); err != nil {
				t.Fatal(err)
			}
			if st := h.e.Status(); st.Spatial != (tc.want != "") || st.State != playback.StatePlaying {
				t.Fatalf("status %+v, want spatial %v", st, tc.want != "")
			}
			for _, r := range []string{binaural, downmix} {
				want := 0
				if r == tc.want {
					want = 1
				}
				if n := playlistRequests(h, "S1", r); n != want {
					t.Errorf("%s fetched %d times, want %d", r, n, want)
				}
			}
			if stereo := h.fx.requests("/S1/list.m3u8", ""); (stereo == 1) != (tc.want == "") {
				t.Errorf("the stereo playlist was fetched %d times", stereo)
			}
		})
	}
}

// Whether the output can be read at all is no matter: where the system says
// nothing, Automatic plays the fold-down, which suits every output.
func TestSpatialAutomaticWithoutAnOutputReadingPlaysTheDownmix(t *testing.T) {
	h, out := mixHarness(t, playback.SpatialOff, playback.OutputHeadphones)
	out.fail.Store(true)
	h.e.SetSpatial(playback.SpatialAutomatic)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	if !h.e.Status().Spatial || playlistRequests(h, "S1", "audio-stereo-256-downmix") != 1 || playlistRequests(h, "S1", "audio-stereo-256-binaural") != 0 {
		t.Fatalf("status %+v", h.e.Status())
	}
}

func TestSpatialDownmixAtLowQualityPlaysTheHERendition(t *testing.T) {
	h, _ := mixHarness(t, playback.SpatialAutomatic, playback.OutputSpeakers)
	h.e.SetQuality(applemusic.Quality64)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	if !h.e.Status().Spatial || playlistRequests(h, "S1", "audio-HE-stereo-64-downmix") != 1 {
		t.Fatalf("status %+v; HE downmix fetched %d times", h.e.Status(), playlistRequests(h, "S1", "audio-HE-stereo-64-downmix"))
	}
}

// A master without the rendition the output asks for plays the stereo
// stream, and says Apple has no such mix; it does not fall back to the other
// spatial rendition, which is the wrong one for the output.
func TestSpatialMissingRenditionPlaysStereo(t *testing.T) {
	for _, tc := range []struct {
		id   string
		mode playback.SpatialMode
		out  playback.OutputKind
		mix  bool
	}{
		{"SD", playback.SpatialAutomatic, playback.OutputSpeakers, false},
		{"SD", playback.SpatialAutomatic, playback.OutputHeadphones, true}, // has its binaural render
		{"SM", playback.SpatialAutomatic, playback.OutputHeadphones, false},
		{"SM", playback.SpatialAutomatic, playback.OutputSpeakers, true}, // has its downmix
	} {
		h, _ := mixHarness(t, tc.mode, tc.out)
		if err := h.e.Play(ctx(t), tc.id, 0); err != nil {
			t.Fatal(err)
		}
		st := h.e.Status()
		if st.Spatial != tc.mix || (!tc.mix && st.SpatialMiss != playback.SpatialNoMix) || st.State != playback.StatePlaying {
			t.Errorf("%s on %v: status %+v, want spatial %v", tc.id, tc.out, st, tc.mix)
		}
	}
}

// Plugging in headphones, or switching to speakers, changes the mix of the
// song playing under Automatic: it is prepared again and reloaded at its
// position, as a change of the setting does.
func TestSpatialAutomaticFollowsTheOutputWhilePlaying(t *testing.T) {
	h, out := mixHarness(t, playback.SpatialAutomatic, playback.OutputHeadphones)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	f := h.host(0)
	eventually(t, "played as binaural", func() bool { _, feeds, _ := f.snapshot(); return len(feeds) == 3 })
	if playlistRequests(h, "S1", "audio-stereo-256-binaural") != 1 {
		t.Fatal("not the binaural render")
	}

	out.set(playback.OutputSpeakers)
	eventually(t, "reloaded as the downmix", func() bool {
		loads, _, _ := f.snapshot()
		return len(loads) == 2 && playlistRequests(h, "S1", "audio-stereo-256-downmix") == 1
	})
	// The reload goes through loading: the song plays again once the host has
	// the new mix.
	eventually(t, "the downmix playing", func() bool {
		st := h.e.Status()
		return st.Spatial && st.State == playback.StatePlaying
	})

	out.set(playback.OutputHeadphones)
	eventually(t, "reloaded as the binaural render again", func() bool {
		loads, _, _ := f.snapshot()
		return len(loads) == 3 && playlistRequests(h, "S1", "audio-stereo-256-binaural") == 2
	})
	// The first mix's sessions and the second's are forgotten: one mix holds its two.
	eventually(t, "only the mix playing holds sessions", func() bool {
		h.e.mu.Lock()
		defer h.e.mu.Unlock()
		return len(h.e.sessions) == 2
	})
}

// An output that changes to another of the same mix reloads nothing, and
// neither does any change under a setting that doesn't look at the output.
func TestSpatialOnlyAMixChangeReloads(t *testing.T) {
	h, out := mixHarness(t, playback.SpatialAutomatic, playback.OutputSpeakers)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	f := h.host(0)
	eventually(t, "played", func() bool { _, feeds, _ := f.snapshot(); return len(feeds) == 3 })
	out.set(playback.OutputUnknown) // the fold-down, still
	time.Sleep(100 * time.Millisecond)
	h.e.SetSpatial(playback.SpatialHeadphones)
	eventually(t, "the binaural render", func() bool { loads, _, _ := f.snapshot(); return len(loads) == 2 })
	out.set(playback.OutputSpeakers) // not read under Headphones
	time.Sleep(100 * time.Millisecond)
	if loads, _, _ := f.snapshot(); len(loads) != 2 {
		t.Fatalf("%d loads: a change of output moved a setting that ignores it", len(loads))
	}
}

// The armed next item is prepared again for the new output.
func TestSpatialOutputChangeRearmsTheNextItem(t *testing.T) {
	h, out := mixHarness(t, playback.SpatialAutomatic, playback.OutputSpeakers)
	if err := h.e.Play(ctx(t), "SN", 0); err != nil {
		t.Fatal(err)
	}
	h.e.SetNext(playback.Next{ID: "S1"})
	f := h.host(0)
	eventually(t, "the next item queued as the downmix", func() bool {
		return playlistRequests(h, "S1", "audio-stereo-256-downmix") == 1 && f.queued() == 1
	})
	out.set(playback.OutputHeadphones)
	eventually(t, "queued again as the binaural render", func() bool {
		return playlistRequests(h, "S1", "audio-stereo-256-binaural") == 1 && f.queued() == 2
	})
}

// A song prepared after the output changed (nothing was playing to notice)
// gets the mix for the output now: it is read again when a song is prepared.
func TestSpatialReadsTheOutputWhenPreparingASong(t *testing.T) {
	h, out := mixHarness(t, playback.SpatialAutomatic, playback.OutputSpeakers)
	h.e.mu.Lock()
	h.e.outAt = time.Now().Add(-time.Hour)
	h.e.mu.Unlock()
	out.set(playback.OutputHeadphones)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	if playlistRequests(h, "S1", "audio-stereo-256-binaural") != 1 {
		t.Fatalf("not the binaural render; log of requests: downmix %d", playlistRequests(h, "S1", "audio-stereo-256-downmix"))
	}
}

// Sound Check plays each rendition with the gain of its own loudness: the
// Atmos renders are measured separately and are not as loud as the stereo
// master, so the stereo stream's gain would leave them quieter.
func TestSpatialSoundCheckUsesTheRenditionsOwnLoudness(t *testing.T) {
	db := func(g float64) float64 { return 20 * math.Log10(g) }
	for _, tc := range []struct {
		mode   playback.SpatialMode
		q      applemusic.Quality
		wantDB float64 // soundcheck.Target − the rendition's LUFS
		name   string
	}{
		{playback.SpatialHeadphones, applemusic.Quality256, soundcheck.Target + 19, "audio-stereo-256-binaural"},
		{playback.SpatialSpeakers, applemusic.Quality256, soundcheck.Target + 15, "audio-stereo-256-downmix"},
		{playback.SpatialHeadphones, applemusic.Quality64, soundcheck.Target + 19.5, "audio-HE-stereo-64-binaural"},
		{playback.SpatialSpeakers, applemusic.Quality64, soundcheck.Target + 15.5, "audio-HE-stereo-64-downmix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := mixHarness(t, tc.mode, playback.OutputUnknown)
			h.e.SetQuality(tc.q)
			if err := h.e.Play(ctx(t), "SL", 0); err != nil {
				t.Fatal(err)
			}
			if !h.e.Status().Spatial {
				t.Fatalf("status %+v", h.e.Status())
			}
			gains := h.host(0).audioSnapshot().gains
			if len(gains) != 1 || math.Abs(db(gains[0])-tc.wantDB) > 0.01 {
				t.Fatalf("%s loaded with gain %v (%.2f dB), want %+.2f dB", tc.name, gains, db(gains[0]), tc.wantDB)
			}
		})
	}
}

// A rendition whose init segment has no loudness plays as it is, and the log
// says Sound Check leaves it.
func TestSpatialRenditionWithoutLoudnessIsLeftAlone(t *testing.T) {
	h, log := spatialHarness(t, true)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	if gains := h.host(0).audioSnapshot().gains; len(gains) != 1 || gains[0] != 0 {
		t.Fatalf("gains %v, want none applied", gains)
	}
	if !strings.Contains(log.String(), "carries no loudness") {
		t.Errorf("the log doesn't say so:\n%s", log)
	}
}

// The Atmos setting plays the E-AC-3 rendition for the system to render,
// whatever the output is: its own init segment (E-AC-3, the 5.1 bed with
// JOC) is what the host is loaded with, each segment is fed with its key
// ID, as the AAC renditions are, and the loudness Sound Check uses is the
// E-AC-3 stream's own.
func TestSpatialAtmosPlaysTheEAC3Rendition(t *testing.T) {
	if !gst.AtmosSupported() {
		t.Skip("no system renderer for Atmos on this OS")
	}
	for _, tc := range []struct {
		q      applemusic.Quality
		name   string
		wantDB float64
	}{
		{applemusic.Quality256, "audio-atmos-2768", soundcheck.Target + 17.5},
		{applemusic.Quality64, "audio-atmos-2448", soundcheck.Target + 18},
	} {
		for _, out := range []playback.OutputKind{playback.OutputHeadphones, playback.OutputSpeakers, playback.OutputUnknown} {
			h, _ := mixHarness(t, playback.SpatialAtmos, out)
			h.e.SetQuality(tc.q)
			if err := h.e.Play(ctx(t), "SL", 0); err != nil {
				t.Fatal(err)
			}
			st := h.e.Status()
			if !st.Spatial || st.State != playback.StatePlaying {
				t.Fatalf("%s on %v: status %+v", tc.name, out, st)
			}
			f := h.host(0)
			eventually(t, "every segment fed", func() bool { _, feeds, _ := f.snapshot(); return len(feeds) == 3 })
			loads, feeds, _ := f.snapshot()
			l := renditionLoudness[tc.name]
			if len(loads) != 1 || !bytes.Equal(loads[0].init, atmosInit(&l)) {
				t.Fatalf("%s on %v: loaded %+v, want the E-AC-3 init segment", tc.name, out, loads)
			}
			wantKIDs(t, feeds, spatialKID1, spatialKID2, spatialKID2)
			if n := playlistRequests(h, "SL", tc.name); n != 1 {
				t.Errorf("%s fetched %d times", tc.name, n)
			}
			for _, other := range []string{"audio-stereo-256-binaural", "audio-stereo-256-downmix"} {
				if n := playlistRequests(h, "SL", other); n != 0 {
					t.Errorf("%s fetched %d times under Atmos", other, n)
				}
			}
			gains := f.audioSnapshot().gains
			if len(gains) != 1 || math.Abs(20*math.Log10(gains[0])-tc.wantDB) > 0.01 {
				t.Errorf("%s: gains %v, want %+.2f dB (the stream's own loudness)", tc.name, gains, tc.wantDB)
			}
		}
	}
}

// A master without the Atmos rendition plays the stereo stream and says why;
// it does not fall back to a stereo mix of the other kind.
func TestSpatialAtmosWithoutTheRenditionPlaysStereo(t *testing.T) {
	if !gst.AtmosSupported() {
		t.Skip("no system renderer for Atmos on this OS")
	}
	h, _ := mixHarness(t, playback.SpatialAtmos, playback.OutputHeadphones)
	if err := h.e.Play(ctx(t), "SA", 0); err != nil {
		t.Fatal(err)
	}
	st := h.e.Status()
	if st.Spatial || st.SpatialMiss != playback.SpatialNoMix || st.State != playback.StatePlaying {
		t.Fatalf("status %+v", st)
	}
	if n := playlistRequests(h, "SA", "audio-stereo-256-binaural") + playlistRequests(h, "SA", "audio-stereo-256-downmix"); n != 0 {
		t.Errorf("another mix was fetched %d times", n)
	}
}

// Where the system has no renderer for the Atmos stream, the setting is
// Automatic: the mix for the output in use.
func TestSpatialAtmosWithoutASystemRendererIsAutomatic(t *testing.T) {
	if gst.AtmosSupported() {
		t.Skip("this OS renders Atmos")
	}
	h, _ := mixHarness(t, playback.SpatialAtmos, playback.OutputSpeakers)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	if !h.e.Status().Spatial || playlistRequests(h, "S1", "audio-stereo-256-downmix") != 1 || playlistRequests(h, "S1", "audio-atmos-2768") != 0 {
		t.Fatalf("status %+v", h.e.Status())
	}
	if h.e.Capabilities().SpatialAtmos {
		t.Error("the engine claims Atmos")
	}
}

func TestEngineCapabilitiesSaySystemAtmos(t *testing.T) {
	h := newHarness(t, -1, false)
	if got := h.e.Capabilities().SpatialAtmos; got != gst.AtmosSupported() {
		t.Errorf("SpatialAtmos %v, the platform says %v", got, gst.AtmosSupported())
	}
}

// A binaural or downmix rendition stands in for the stereo stream, and Apple
// measures it quieter: with Sound Check off (the default) it plays with the
// stereo rendition's loudness minus its own as a gain, so that switching to
// Spatial Audio doesn't make the song quieter; with Sound Check on it is
// normalised to the target on its own, as before.
func TestSpatialMatchesTheStereoLoudness(t *testing.T) {
	db := func(g float64) float64 { return 20 * math.Log10(g) }
	for _, tc := range []struct {
		mode   playback.SpatialMode
		q      applemusic.Quality
		name   string
		wantDB float64 // stereo −14 minus the rendition's
	}{
		{playback.SpatialHeadphones, applemusic.Quality256, "audio-stereo-256-binaural", -14 + 19},
		{playback.SpatialSpeakers, applemusic.Quality256, "audio-stereo-256-downmix", -14 + 15},
		{playback.SpatialHeadphones, applemusic.Quality64, "audio-HE-stereo-64-binaural", -14 + 19.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := mixHarness(t, tc.mode, playback.OutputUnknown)
			log := &logBuffer{}
			h.e.log = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
			h.e.SetQuality(tc.q)
			if err := h.e.Play(ctx(t), "SL", 0); err != nil {
				t.Fatal(err)
			}
			a := h.host(0).audioSnapshot()
			if len(a.matches) != 1 || math.Abs(db(a.matches[0])-tc.wantDB) > 0.01 {
				t.Fatalf("%s: loaded with match %v, want %+.2f dB", tc.name, a.matches, tc.wantDB)
			}
			// Sound Check's own gain is the rendition's, to the target.
			own := soundcheck.Target - renditionLoudness[tc.name]
			if len(a.gains) != 1 || math.Abs(db(a.gains[0])-own) > 0.01 {
				t.Errorf("%s: Sound Check gain %v, want %+.2f dB", tc.name, a.gains, own)
			}
			if !strings.Contains(log.String(), "loudness match") || !strings.Contains(log.String(), "gainDB=") {
				t.Errorf("the log doesn't say what match was applied:\n%s", log)
			}
		})
	}
	// One stereo reading serves every later mix of the song.
	h, _ := mixHarness(t, playback.SpatialHeadphones, playback.OutputUnknown)
	if err := h.e.Play(ctx(t), "SL", 0); err != nil {
		t.Fatal(err)
	}
	h.e.SetSpatial(playback.SpatialSpeakers)
	eventually(t, "the downmix", func() bool { loads, _, _ := h.host(0).snapshot(); return len(loads) == 2 })
	if n := playlistRequests(h, "SL", "audio-stereo-256"); n != 1 {
		t.Errorf("the stereo rendition's playlist was read %d times, want once", n)
	}
	if m := h.host(0).audioSnapshot().matches; len(m) != 2 || math.Abs(db(m[1])-1) > 0.01 {
		t.Errorf("matches %v, want +5 dB then +1 dB", m)
	}
}

// Where the match can't be known it is left out: a rendition without
// loudness, or a stereo rendition without any (S1's inits carry none), plays
// at its own level, and a master with no stereo rendition is no reason to
// fail.
func TestSpatialMatchNeedsBothLoudnesses(t *testing.T) {
	h, _ := spatialHarness(t, true)
	if err := h.e.Play(ctx(t), "S1", 0); err != nil {
		t.Fatal(err)
	}
	if m := h.host(0).audioSnapshot().matches; len(m) != 1 || m[0] != 0 {
		t.Errorf("matches %v, want none applied", m)
	}
}

// The Atmos stream is not matched: the system's renderer takes no gain above
// 1, so it plays at its own level, which is the one Music plays it at.
func TestSpatialAtmosIsNotMatched(t *testing.T) {
	if !gst.AtmosSupported() {
		t.Skip("no system renderer for Atmos on this OS")
	}
	h, _ := mixHarness(t, playback.SpatialAtmos, playback.OutputUnknown)
	if err := h.e.Play(ctx(t), "SL", 0); err != nil {
		t.Fatal(err)
	}
	if m := h.host(0).audioSnapshot().matches; len(m) != 1 || m[0] != 0 {
		t.Errorf("matches %v", m)
	}
	if n := playlistRequests(h, "SL", "audio-stereo-256"); n != 0 {
		t.Errorf("the stereo rendition was read %d times for an Atmos song", n)
	}
}

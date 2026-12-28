package player

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// blobArt is a cover whose backdrop, as Go pre-blurs it, is a warm light
// patch and a cool dark one on a mid ground: the pictures of real covers are
// a few colours and nothing finer (64 px, JPEG at 80: artwork.DefaultBackdrop).
type blobArt struct{ backdropArt }

func (blobArt) Backdrop(context.Context, string) ([]byte, error) {
	const n = 64
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	blob := func(x, y, cx, cy, r float64) float64 {
		d := math.Hypot(x-cx, y-cy) / r
		return math.Exp(-d * d)
	}
	mix := func(a, b [3]float64, k float64) [3]float64 {
		return [3]float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
	}
	for y := range n {
		for x := range n {
			c := [3]float64{90, 70, 110}
			c = mix(c, [3]float64{240, 150, 60}, blob(float64(x), float64(y), 16, 18, 16))
			c = mix(c, [3]float64{20, 90, 120}, blob(float64(x), float64(y), 48, 46, 18))
			img.SetRGBA(x, y, color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255})
		}
	}
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 80})
	return b.Bytes(), err
}

func lum(c color.RGBA) float64 {
	return (0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)) / 255
}

// lumDiff is the mean and the largest absolute difference of luminance (0 to
// 1) between a and b over r.
func lumDiff(a, b *image.RGBA, r image.Rectangle) (mean, peak float64) {
	var sum float64
	var n int
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			d := math.Abs(lum(a.RGBAAt(x, y)) - lum(b.RGBAAt(x, y)))
			sum, n, peak = sum+d, n+1, math.Max(peak, d)
		}
	}
	return sum / float64(n), peak
}

// beatShot is one view's wash at rest, after a second more with nothing
// heard (the drift's own change, the control) and after a full kick held
// until the envelopes have arrived.
type beatShot struct {
	rest, control, kick *image.RGBA
	sheet               ui.Rect // Now Playing's lyric sheet, where there is one
}

func shootBeat(t *testing.T, screen string, dark bool) beatShot {
	t.Helper()
	_, stop := kit.ProbeFrames(true)
	t.Cleanup(stop)
	heard, lv := kit.HeardUnknown, levels.Levels{}
	var opts []uitest.Option
	if dark {
		opts = append(opts, uitest.Dark())
	}
	r := newNPRigWith(t, opts, func(r *npRig) { r.width, r.height = 1280, 720 })
	pol := kit.NewMotionPolicy(nil, r.h.Main.Post, kit.MotionOptions{Levels: func(time.Time) (levels.Levels, kit.Heard) { return lv, heard }})
	t.Cleanup(pol.Close)
	r.h.Env.Motion = pol
	loader := kit.NewArtLoaderFrom(blobArt{}, r.h.Main.Post)
	t.Cleanup(loader.Close)
	r.h.Env.Art = loader
	var sheet ui.Rect
	r.inspect = func() {
		if sh := r.p.np.sheet; sh != nil && screen == "pane" {
			sheet = sh.box.Bounds()
		}
	}
	r.lyr.set(services.Lyrics{Timing: "Line", Lines: timedLines(30, false)}, nil)
	// Paused, so that the words stand still and every pixel that changes is the wash's.
	r.play(5000, func(s *services.PlaybackState) {
		s.State = store.StatePaused
		s.Current.Backdrop = "/art/k1/backdrop.jpg"
	})
	if screen == "room" {
		r.p.ui.openRoom()
	} else {
		r.open("")
	}
	r.tt.Until("the lyrics", r.tt.Shows("Line 1 sung words"))
	r.tt.Until("the backdrop to load", func() bool { return loader.Pending() == 0 })
	r.settle()
	r.advance(300 * time.Millisecond)
	r.advance(300 * time.Millisecond)
	frames := func(d time.Duration) {
		for at := time.Duration(0); at < d; at += time.Second / 60 {
			r.h.Clock.Advance(time.Second / 60)
			r.tt.Advance(time.Second / 60)
		}
	}
	copyOf := func() *image.RGBA {
		src := r.tt.Image()
		return &image.RGBA{Pix: append([]byte(nil), src.Pix...), Stride: src.Stride, Rect: src.Rect}
	}
	var s beatShot
	s.rest = copyOf()
	frames(time.Second)
	s.control = copyOf()
	heard, lv = kit.HeardLevels, levels.Levels{1, 0.7, 0.7}
	pol.HeardChanged() // the shell does this as the playback state changes
	r.h.Main.Drain()
	r.advance(time.Second / 60)
	frames(3 * time.Second)
	s.kick = copyOf()
	s.sheet = sheet
	return s
}

func savePNG(t *testing.T, name string, img *image.RGBA) {
	t.Helper()
	dir := os.Getenv("SONA_MEASURE_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A full kick (bass 1, mids and highs .7, held for the envelopes to arrive)
// is clearly seen in the wash of both views, in both themes, on a cover of a
// few colours: the picture under the scrim changes in luminance by a couple
// of percent of the whole range over the window (the scrim passes only 14%
// of the wash in dark, 8% in light, so a 2% change is a wash that is a third
// brighter), never by so much that it flashes (no pixel changes by a tenth).
// Where a sheet fades into the wash its fade follows it. SONA_MEASURE_DIR
// names a folder to leave the pictures at rest and at the kick in.
func TestAKickIsSeenInTheWash(t *testing.T) {
	for _, c := range []struct {
		screen   string
		dark     bool
		wantMean float64 // least mean change over the whole window, in luminance (0 to 1)
	}{{"room", true, 0.020}, {"room", false, 0.020}, {"pane", true, 0.020}, {"pane", false, 0.010}} {
		mode := map[bool]string{true: "dark", false: "light"}[c.dark]
		t.Run(c.screen+"/"+mode, func(t *testing.T) {
			s := shootBeat(t, c.screen, c.dark)
			name := c.screen + "-" + mode + ".png"
			savePNG(t, "before-"+name, s.rest)
			savePNG(t, "kick-"+name, s.kick)
			b := s.rest.Bounds()
			mean, peak := lumDiff(s.rest, s.kick, b)
			still, _ := lumDiff(s.rest, s.control, b)
			t.Logf("a kick changes luminance by mean %.2f%% (max %.1f%%); a second with nothing heard by %.2f%%", mean*100, peak*100, still*100)
			if mean < c.wantMean {
				t.Errorf("a kick changes the window's luminance by %.2f%% on average, want at least %.1f%%: it is not seen", mean*100, c.wantMean*100)
			}
			if peak >= 0.1 {
				t.Errorf("a kick changes a pixel's luminance by %.1f%%: it flashes", peak*100)
			}
			if still > 0.001 {
				t.Errorf("with nothing heard the wash changes by %.2f%% in a second", still*100)
			}
			if c.screen == "pane" {
				worst := func(img *image.RGBA) (w float64) {
					for _, at := range []float32{0.1, 0.5, 0.9} {
						x, bottom := int(s.sheet.X+at*s.sheet.W), int(s.sheet.Y+s.sheet.H)
						w = math.Max(w, math.Abs(lum(img.RGBAAt(x, bottom-2))-lum(img.RGBAAt(x, bottom+3))))
					}
					return w
				}
				if rest, kick := worst(s.rest), worst(s.kick); kick > rest+0.005 {
					t.Errorf("the sheet's fade is %.2f%% off the wash at the kick (%.2f%% at rest): its edge shows", kick*100, rest*100)
				}
			}
		})
	}
}

package kit

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// fakeArt stands in for the artwork cache: "/art/k…" paths name a template;
// Get answers with a solid red JPEG at the box asked for.
type fakeArt struct {
	mu      sync.Mutex
	gets    [][2]int
	cancels int           // Gets that ended because their context did
	fail    int           // answer this many Gets with an error
	gate    chan struct{} // when set, Get waits for it (a send lets one through, a close all)
	// entered, when set, gets a value as each Get begins to wait.
	entered chan struct{}
}

// wait is what Get and Backdrop do before they answer: say a request has
// begun, wait for the gate, and give up when the context ends.
func (f *fakeArt) wait(ctx context.Context) error {
	if f.entered != nil {
		f.entered <- struct{}{}
	}
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
		}
	}
	if err := ctx.Err(); err != nil {
		f.mu.Lock()
		f.cancels++
		f.mu.Unlock()
		return err
	}
	return nil
}

func (f *fakeArt) Template(p string) (string, bool) {
	if strings.HasPrefix(p, "/art/k") {
		return "https://is1-ssl.mzstatic.com/image/thumb/Music/x/{w}x{h}bb.jpg", true
	}
	return "", false
}

func (f *fakeArt) Get(ctx context.Context, _ string, w, h int) ([]byte, error) {
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.gets = append(f.gets, [2]int{w, h})
	failing := f.fail > 0
	f.fail--
	f.mu.Unlock()
	if failing {
		return nil, errors.New("artwork unavailable")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 220, 30, 30, 255
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Backdrop answers with a 16×16 blue JPEG, and counts as a request of 0×0.
func (f *fakeArt) Backdrop(ctx context.Context, _ string) ([]byte, error) {
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.gets = append(f.gets, [2]int{0, 0})
	failing := f.fail > 0
	f.fail--
	f.mu.Unlock()
	if failing {
		return nil, errors.New("backdrop unavailable")
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 30, 60, 200, 255
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (f *fakeArt) requests() [][2]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][2]int(nil), f.gets...)
}

// mainThread is a Poster whose funcs run where the test says, as the app's
// runs them on the main thread.
type mainThread struct{ q chan func() }

func newMainThread() *mainThread { return &mainThread{q: make(chan func(), 1<<16)} } // roomy: windows of earlier tests, still alive, post to theirs

func (m *mainThread) post(fn func()) { m.q <- fn }

// run runs what has been posted, waiting for at least n funcs when n > 0.
func (m *mainThread) run(t testing.TB, n int) {
	t.Helper()
	deadline := time.After(hangGuard)
	for ran := 0; ; {
		if ran >= n {
			select {
			case fn := <-m.q:
				fn()
				ran++
				continue
			default:
				return
			}
		}
		select {
		case fn := <-m.q:
			fn()
			ran++
		case <-deadline:
			t.Fatalf("waited for %d posts, got %d", n, ran)
		}
	}
}

// settle runs what the workers post until none of l's covers is queued or in
// flight: it waits on their answers, which are posts, not on a time.
func (m *mainThread) settle(t testing.TB, l *ArtLoader) {
	t.Helper()
	deadline := time.After(hangGuard)
	for {
		m.run(t, 0)
		if l.Pending() == 0 {
			return
		}
		select {
		case fn := <-m.q:
			fn()
		case <-deadline:
			t.Fatalf("%d covers still queued or in flight", l.Pending())
		}
	}
}

type artApp struct {
	l    *ArtLoader
	src  string
	size float32
	opts ArtOpts
	// again makes the cover anew: Artwork runs once, so a test that changes
	// its arguments bumps it, as a page does by keying the cover on them.
	again *ui.Signal[int]
}

func (a *artApp) view() {
	theme.Apply()
	a.again = ui.NewSignal(0)
	ui.Column().Style(style.Padding(10)).Children(func() {
		ui.Dynamic(func() {
			a.again.Get()
			Artwork(a.l, a.src, a.size, a.opts)
		})
	})
}

// remake shows the cover again with the app's current arguments.
func (a *artApp) remake() { a.again.Update(func(n int) int { return n + 1 }) }

func newArtApp(t *testing.T, src *fakeArt, art *artApp) (*ui.Tester, *mainThread) {
	t.Helper()
	theme.SetMode(theme.ModeLight)
	t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	mt := newMainThread()
	art.l = newArtLoader(src, mt.post, 2)
	t.Cleanup(art.l.Close)
	return ui.NewTester(art.view, 200, 200), mt
}

// at is the pixel DIPs from the window's corner (scale 1).
func at(tt *ui.Tester, x, y int) color.RGBA { return tt.Image().RGBAAt(x, y) }

func near(a, b color.RGBA) bool {
	d := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return d(a.R, b.R) < 12 && d(a.G, b.G) < 12 && d(a.B, b.B) < 12
}

func TestArtworkShowsThePlaceholderThenTheImage(t *testing.T) {
	src := &fakeArt{gate: make(chan struct{})}
	a := &artApp{src: "/art/k1/300x300.jpg", size: 100}
	tt, mt := newArtApp(t, src, a)
	tt.Frame()
	hover := theme.C("hover")
	// The corner of the box is the --hover square; the glyph sits in the middle.
	if got := at(tt, 14, 14); !near(got, color.RGBA{hover.R, hover.G, hover.B, 255}) {
		t.Errorf("placeholder corner %v, want %v", got, hover)
	}
	glyph := 0
	for y := 30; y < 100; y++ {
		for x := 30; x < 100; x++ {
			if !near(at(tt, x, y), color.RGBA{hover.R, hover.G, hover.B, 255}) {
				glyph++
			}
		}
	}
	if glyph < 20 {
		t.Errorf("no glyph drawn in the middle: %d pixels differ from the square", glyph)
	}

	close(src.gate) // the loader's worker finishes and posts
	mt.run(t, 1)
	tt.Frame()
	if got := at(tt, 60, 60); !near(got, color.RGBA{220, 30, 30, 255}) {
		t.Errorf("image not shown: centre %v", got)
	}
	if got := at(tt, 14, 14); !near(got, color.RGBA{220, 30, 30, 255}) {
		t.Errorf("image does not fill the box: corner %v", got)
	}
	// Exactly one request, at the box's pixels.
	if got := src.requests(); len(got) != 1 || got[0] != [2]int{100, 100} {
		t.Errorf("requests %v, want one of 100×100", got)
	}
}

func TestArtworkDecodesAtTheExactDevicePixels(t *testing.T) {
	src := &fakeArt{}
	a := &artApp{src: "/art/k1/300x300.jpg", size: 100}
	tt, mt := newArtApp(t, src, a)
	tt.SetScale(2)
	for range 3 { // paint learns the scale, the redraw asks, the worker answers
		tt.Frame()
		mt.settle(t, a.l)
	}
	tt.Frame()
	cv := a.l.covers[artKey{"/art/k1/300x300.jpg", 200, 200}]
	if cv == nil || cv.bitmap() == nil {
		t.Fatalf("no 200×200 bitmap for a 100 DIP box at scale 2; requests %v", src.requests())
	}
	// The window is 400×400 device pixels: the cover fills its 200.
	if got := tt.Image().RGBAAt(2*10+100, 2*10+100); !near(got, color.RGBA{220, 30, 30, 255}) {
		t.Errorf("centre of the cover %v", got)
	}
}

// TestArtworkLearnsTheScaleFromPainting checks what the user sees: the first
// frame asks at scale 1, learns the real scale from the painter and asks again
// at it, and the scale-1 cover that nobody asks for any more is called off
// before it is fetched: only the exact 150×150 one is requested and painted.
func TestArtworkLearnsTheScaleFromPainting(t *testing.T) {
	src := &fakeArt{gate: make(chan struct{})}
	a := &artApp{src: "/art/k1/300x300.jpg", size: 100}
	tt, mt := newArtApp(t, src, a)
	tt.SetScale(1.5)
	tt.Frame() // asks at scale 1, learns 1.5 from the painter and posts a redraw
	mt.run(t, 1)
	tt.Frame() // asks at 1.5; its paint ends a pass that did not ask at scale 1
	stale := a.l.covers[artKey{"/art/k1/300x300.jpg", 100, 100}]
	exact := a.l.covers[artKey{"/art/k1/300x300.jpg", 150, 150}]
	if stale == nil || exact == nil {
		t.Fatalf("covers %v: want one asked at scale 1 (100×100) and one at 1.5 (150×150)", a.l.covers)
	}
	if stale.state != coverIdle {
		t.Errorf("the cover at scale 1 is %v after a pass that did not ask for it, want called off (idle)", stale.state)
	}
	close(src.gate) // the exact cover's worker finishes and posts
	for exact.bitmap() == nil {
		mt.run(t, 1)
	}
	tt.Frame()

	if w, h := exact.bitmap().Size(); w != 150 || h != 150 {
		t.Errorf("the cover at the learned scale is %d×%d, want 150×150", w, h)
	}
	if exact.shown == 0 {
		t.Error("the exact 150×150 cover was not painted")
	}
	if stale.shown != 0 || stale.bitmap() != nil {
		t.Errorf("the stale 100×100 cover was kept: painted %d times", stale.shown)
	}
	// The window is 300×300 device pixels: the cover fills its 150 from the
	// 10 DIP padding on.
	if got := tt.Image().RGBAAt(15+75, 15+75); !near(got, color.RGBA{220, 30, 30, 255}) {
		t.Errorf("centre of the cover %v: the picture is not shown", got)
	}
	if got := tt.Image().RGBAAt(15+20, 15+20); !near(got, color.RGBA{220, 30, 30, 255}) {
		t.Errorf("near the cover's corner %v: the picture does not fill the box", got)
	}
	if got := src.requests(); len(got) != 1 || got[0] != [2]int{150, 150} {
		t.Errorf("requests %v, want one of 150×150", got)
	}
}

func TestArtworkEdgeIsALineOverTheEdgeOfThePicture(t *testing.T) {
	src := &fakeArt{}
	for _, edge := range []bool{false, true} {
		a := &artApp{src: "/art/k1/300x300.jpg", size: 100, opts: ArtOpts{Edge: edge}}
		tt, mt := newArtApp(t, src, a)
		tt.Frame()
		mt.run(t, 1)
		tt.Frame()
		red := color.RGBA{220, 30, 30, 255}
		if got := at(tt, 11, 60); !near(got, red) {
			t.Errorf("edge %v: the picture is inset: pixel 1 in is %v", edge, got)
		}
		got, want := at(tt, 10, 60), color.RGBA{220, 30, 30, 255}
		ink := theme.C("ink")
		if edge {
			// 6% ink over the picture's outermost pixel.
			want = color.RGBA{uint8(0.94*220 + 0.06*float64(ink.R)), uint8(0.94*30 + 0.06*float64(ink.G)), uint8(0.94*30 + 0.06*float64(ink.B)), 255}
		}
		if !near(got, want) {
			t.Errorf("edge %v: outermost pixel %v, want %v", edge, got, want)
		}
	}
}

func TestArtworkRequestsOnceForTwoViewsOfTheSameCover(t *testing.T) {
	src := &fakeArt{}
	theme.SetMode(theme.ModeLight)
	defer theme.SetMode(theme.ModeSystem)
	mt := newMainThread()
	l := newArtLoader(src, mt.post, 2)
	defer l.Close()
	tt := ui.NewTester(func() {
		theme.Apply()
		ui.Row().Style(style.Gap(4)).Children(func() {
			Artwork(l, "/art/k1/64x64.jpg", 64, ArtOpts{Edge: true})
			Artwork(l, "/art/k1/64x64.jpg", 64, ArtOpts{})
			Artwork(l, "/art/k1/64x64.jpg", 32, ArtOpts{}) // another size: another decode
		})
	}, 300, 100)
	tt.Frame()
	mt.run(t, 2)
	tt.Frame()
	if got := len(src.requests()); got != 2 {
		t.Errorf("%d requests for two sizes of one cover: %v", got, src.requests())
	}
}

func TestArtworkKeepsThePlaceholderForNothingToLoad(t *testing.T) {
	src := &fakeArt{}
	for _, s := range []string{"", "/other/path.jpg", "not a url"} {
		a := &artApp{src: s, size: 50}
		tt, _ := newArtApp(t, src, a)
		tt.Frame()
		tt.Frame()
		hover := theme.C("hover")
		if got := at(tt, 12, 12); !near(got, color.RGBA{hover.R, hover.G, hover.B, 255}) {
			t.Errorf("src %q: corner %v", s, got)
		}
	}
	if got := src.requests(); len(got) != 0 {
		t.Errorf("requests for nothing: %v", got)
	}
}

func TestArtworkAcceptsATemplate(t *testing.T) {
	src := &fakeArt{}
	a := &artApp{src: "https://is1-ssl.mzstatic.com/image/thumb/Music/y/{w}x{h}bb.jpg", size: 40}
	tt, mt := newArtApp(t, src, a)
	tt.Frame()
	mt.run(t, 1)
	tt.Frame()
	if got := src.requests(); len(got) != 1 || got[0] != [2]int{40, 40} {
		t.Errorf("requests %v", got)
	}
}

func TestArtworkRetriesAFailedCoverTwiceThenLeavesIt(t *testing.T) {
	src := &fakeArt{fail: 100}
	a := &artApp{src: "/art/k1/300x300.jpg", size: 50}
	tt, mt := newArtApp(t, src, a)

	step := func() {
		tt.Frame()
		mt.settle(t, a.l) // the worker's Get and its answer
		tt.Frame()
	}
	step()
	if n := len(src.requests()); n != 1 {
		t.Fatalf("first attempt: %d requests", n)
	}
	tt.Advance(4 * time.Second) // the window's clock times the retries
	step()
	if n := len(src.requests()); n != 1 {
		t.Errorf("asked again after 4 s: %d requests", n)
	}
	tt.Advance(2 * time.Second) // 6 s after the failure
	step()
	if n := len(src.requests()); n != 2 {
		t.Errorf("first retry: %d requests", n)
	}
	tt.Advance(31 * time.Second)
	step()
	if n := len(src.requests()); n != 3 {
		t.Errorf("second retry: %d requests", n)
	}
	tt.Advance(time.Hour)
	step()
	if n := len(src.requests()); n != 3 {
		t.Errorf("left alone after two retries: %d requests", n)
	}
	// The placeholder stayed throughout.
	hover := theme.C("hover")
	if got := at(tt, 12, 12); !near(got, color.RGBA{hover.R, hover.G, hover.B, 255}) {
		t.Errorf("corner %v", got)
	}
}

func TestArtworkRecoversWhenARetrySucceeds(t *testing.T) {
	src := &fakeArt{fail: 1}
	a := &artApp{src: "/art/k1/300x300.jpg", size: 50}
	tt, mt := newArtApp(t, src, a)
	tt.Frame()
	mt.run(t, 1)
	tt.Advance(6 * time.Second)
	tt.Frame()
	mt.run(t, 1)
	tt.Frame()
	if got := at(tt, 35, 35); !near(got, color.RGBA{220, 30, 30, 255}) {
		t.Errorf("after the retry: %v", got)
	}
}

func TestArtworkIsNamedOnlyWhenItMatters(t *testing.T) {
	src := &fakeArt{}
	a := &artApp{src: "", size: 50, opts: ArtOpts{A11yLabel: "Album cover"}}
	tt, _ := newArtApp(t, src, a)
	tt.Frame()
	r, ok := tt.Find("Album cover")
	if !ok || r.W != 50 || r.H != 50 {
		t.Errorf("labelled cover %v, %v", r, ok)
	}
	a.opts.A11yLabel = ""
	a.remake()
	tt.Frame()
	if _, ok := tt.Find("Album cover"); ok {
		t.Error("a decoration is named")
	}
}

func TestArtworkAspectAndShapes(t *testing.T) {
	src := &fakeArt{}
	a := &artApp{src: "/art/k1/x.jpg", size: 160, opts: ArtOpts{Aspect: 16.0 / 9, Edge: true, Placeholder: "list-music", A11yLabel: "Video"}}
	tt, mt := newArtApp(t, src, a)
	tt.Frame()
	if r, _ := tt.Find("Video"); r.W != 160 || r.H != 90 {
		t.Errorf("16:9 box %v", r)
	}
	mt.run(t, 1)
	if got := src.requests(); len(got) != 1 || got[0] != [2]int{160, 90} {
		t.Errorf("requests %v, want 160×90", got)
	}
	a.opts = ArtOpts{Round: true, A11yLabel: "Artist"}
	a.src = ""
	a.remake()
	tt.Frame() // the round placeholder (user glyph) builds
	if r, _ := tt.Find("Artist"); r.W != 160 || r.H != 160 {
		t.Errorf("round box %v", r)
	}
}

func TestLoaderDropsTheLeastRecentlyAskedFor(t *testing.T) {
	l := newArtLoader(&fakeArt{}, nil, 0)
	defer l.Close()
	for i := range 20 {
		cv := &cover{key: artKey{src: "/art/k", pw: i + 1, ph: i + 1}, used: uint64(i + 1), state: coverReady}
		if i == 0 {
			cv.state = coverQueued // in flight: never dropped
		}
		l.covers[cv.key] = cv
	}
	l.evict()
	if len(l.covers) != 20-4 { // a quarter of the 19 that may go
		t.Errorf("%d covers left", len(l.covers))
	}
	if l.covers[artKey{"/art/k", 1, 1}] == nil {
		t.Error("a cover in flight was dropped")
	}
	if l.covers[artKey{"/art/k", 2, 2}] != nil || l.covers[artKey{"/art/k", 5, 5}] != nil {
		t.Error("the oldest were kept")
	}
	if l.covers[artKey{"/art/k", 6, 6}] == nil {
		t.Error("a newer cover was dropped")
	}
}

func TestCoverReleasesPixelsOnceDrawn(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, nil)
	bmp, err := ui.DecodeBitmap(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	cv := &cover{bmp: bmp, state: coverReady}
	for range 5 {
		cv.drawn()
	}
	if cv.shown != 5 {
		t.Errorf("counted %d frames", cv.shown)
	}
	var none *cover
	if none.bitmap() != nil || (&cover{state: coverQueued}).bitmap() != nil || cv.bitmap() != bmp {
		t.Error("bitmap() answers")
	}
}

func TestCoverKeepsItselfWhenTheLoaderIsFull(t *testing.T) {
	l := newArtLoader(&fakeArt{}, nil, 1)
	defer l.Close()
	fill := func(state coverState) {
		clear(l.covers)
		for i := range maxArt {
			k := artKey{src: "old", pw: i, ph: 1}
			l.covers[k] = &cover{key: k, state: state, used: uint64(i)}
		}
	}
	// Full of covers in flight: nothing can go, and the new one stays.
	fill(coverQueued)
	cv := l.cover(nil, rankBuilt, "new", 10, 10)
	if l.covers[cv.key] != cv {
		t.Fatal("a cover asked for was dropped as it was inserted")
	}
	// Full of idle covers: the oldest quarter goes, never the new one.
	fill(coverFailed)
	cv = l.cover(nil, rankBuilt, "new", 10, 10)
	if l.covers[cv.key] != cv {
		t.Fatal("the new cover evicted itself")
	}
	if n := len(l.covers); n > maxArt-maxArt/4+1 {
		t.Errorf("%d covers kept after eviction", n)
	}
	if _, old := l.covers[artKey{src: "old", pw: 0, ph: 1}]; old {
		t.Error("the least recently used cover survived")
	}
}

// ringArt answers with a PNG of the box asked for: red, with a one pixel white
// ring round it, so a cover that was decoded for another size than it is
// drawn at shows as a ring that is not one device pixel wide.
type ringArt struct {
	mu   sync.Mutex
	gets [][2]int
}

func (r *ringArt) Template(p string) (string, bool) {
	return "https://is1-ssl.mzstatic.com/image/thumb/Music/x/{w}x{h}bb.jpg", strings.HasPrefix(p, "/art/k")
}

func (r *ringArt) Get(_ context.Context, _ string, w, h int) ([]byte, error) {
	r.mu.Lock()
	r.gets = append(r.gets, [2]int{w, h})
	r.mu.Unlock()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{220, 30, 30, 255}
			if x == 0 || y == 0 || x == w-1 || y == h-1 {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (r *ringArt) Backdrop(context.Context, string) ([]byte, error) { return nil, errors.New("none") }

// Two windows share the loader, as the main window and the mini player do, and
// may be drawn at different densities (the mini player on an external screen).
// Each is asked for, and shows, covers at its own scale: with one scale for
// both, every frame of either window asked for the other's size and drew the
// cover at its own, so one of them always showed a cover enlarged or shrunk.
func TestArtworkIsDecodedForEachWindowsOwnScale(t *testing.T) {
	theme.SetMode(theme.ModeLight)
	t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
	src := &ringArt{}
	mt := newMainThread()
	l := newArtLoader(src, mt.post, 2)
	t.Cleanup(l.Close)
	view := func() {
		theme.Apply()
		ui.Column().Style(style.Padding(10)).Children(func() {
			Artwork(l, "/art/k1/300x300.jpg", 100, ArtOpts{})
		})
	}
	windows := []struct {
		tt    *ui.Tester
		scale int
	}{{ui.NewTester(view, 200, 200), 1}, {ui.NewTester(view, 200, 200), 2}}
	for _, w := range windows {
		w.tt.SetScale(float32(w.scale))
	}
	draw := func() {
		for _, w := range windows {
			w.tt.Frame()
			w.tt.Advance(time.Millisecond) // paints: the scale is learned from it
			mt.run(t, 0)
		}
	}
	for range 3 { // each window asks, learns its scale from painting, asks again, and every answer is waited for
		draw()
		mt.settle(t, l)
	}
	draw()
	draw()

	// One cover per window's own size, asked for once.
	got := src.gets
	slices.SortFunc(got, func(a, b [2]int) int { return a[0] - b[0] })
	if len(got) != 2 || got[0] != [2]int{100, 100} || got[1] != [2]int{200, 200} {
		t.Errorf("covers asked for %v, want one at 100×100 (scale 1) and one at 200×200 (scale 2)", got)
	}
	// And drawn at their own size: the ring is exactly one device pixel wide.
	red, white := color.RGBA{220, 30, 30, 255}, color.RGBA{255, 255, 255, 255}
	for _, w := range windows {
		img := w.tt.Image()
		left, right, mid := 10*w.scale, 110*w.scale-1, 60*w.scale
		for _, p := range []struct {
			x    int
			want color.RGBA
		}{{left, white}, {left + 1, red}, {right, white}, {right - 1, red}} {
			if got := img.RGBAAt(p.x, mid); !near(got, p.want) {
				t.Errorf("scale %d: pixel %d of the cover's row is %v, want %v: the cover is not drawn at the size it was decoded for", w.scale, p.x, got, p.want)
			}
		}
	}
}

// TestArtworkBoxIsWholePixels: a raw ratio (Apple's 1060×608 hero crop) gives
// a box whole DIPs high, for Artwork and FluidArtwork alike, so the picture's
// last row is solid and nothing is left half-covered under it.
func TestArtworkBoxIsWholePixels(t *testing.T) {
	const hero = 1060.0 / 608
	for _, tc := range []struct {
		name  string
		fluid bool
		size  float32
		h     int // size / hero, rounded: 88.9 and 95.8
	}{{"fixed", false, 155, 89}, {"fluid", true, 167, 96}} {
		t.Run(tc.name, func(t *testing.T) {
			if _, h := ArtBox(tc.size, hero); h != float32(tc.h) {
				t.Fatalf("ArtBox(%v, 1060/608) is %v high, want %d", tc.size, h, tc.h)
			}
			src := &fakeArt{}
			theme.SetMode(theme.ModeLight)
			t.Cleanup(func() { theme.SetMode(theme.ModeSystem) })
			mt := newMainThread()
			l := newArtLoader(src, mt.post, 2)
			t.Cleanup(l.Close)
			o := ArtOpts{Aspect: hero}
			tt := ui.NewTester(func() {
				theme.Apply()
				ui.Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
					if tc.fluid {
						ui.Column().Key("w").Style(style.Width(tc.size)).Children(func() {
							FluidArtwork(l, "/art/k1/1060x608.jpg", tc.size, o)
						})
						return
					}
					Artwork(l, "/art/k1/1060x608.jpg", tc.size, o)
				})
			}, 200, 200)
			tt.Frame()
			mt.run(t, 1)
			tt.Frame()
			if got := src.requests(); len(got) != 1 || got[0] != [2]int{int(tc.size), tc.h} {
				t.Errorf("requests %v, want one of %v×%d", got, tc.size, tc.h)
			}
			red := color.RGBA{220, 30, 30, 255}
			x := 10 + int(tc.size)/2
			if got := at(tt, x, 10+tc.h-1); !near(got, red) {
				t.Errorf("the picture's last row is %v, want it solid %v", got, red)
			}
			if got := at(tt, x, 10+tc.h); near(got, red) {
				t.Errorf("the row under the box is %v, want the ground", got)
			}
		})
	}
}

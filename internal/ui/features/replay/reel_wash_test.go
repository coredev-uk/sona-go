package replay

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest"
)

// The windows the backgrounds are checked in: the reel's goldens', a TV's,
// a narrow one, a tall one (letterboxed) and an ultra-wide one.
var washSizes = [][2]float32{{1280, 720}, {1920, 1080}, {900, 600}, {1000, 1600}, {2560, 1080}}

// washPages is every page of 2025's full reel.
func washPages() (reelInput, []reelPage) {
	in := fullInput()
	return in, reelPages(in)
}

// Each page takes the treatment chosen for what it is about.
func TestReelWashTreatmentPerPage(t *testing.T) {
	want := map[pageKind]washKind{
		pageWelcome:    washBleed,
		pageYear:       washWall,
		pageArtist:     washBleed,
		pageMonths:     washFields,
		pageGuess:      washFields,
		pageSong:       washStrip,
		pageAlbum:      washEcho,
		pageMilestones: washSheet,
		pageThree:      washFields,
	}
	in, pages := washPages()
	g := newReelGeom(1280, 720, ui.TitleBar{}, false)
	seen := map[washKind]bool{}
	for i := range pages {
		pg := &pages[i]
		s := washSceneOf(&in, pg, g)
		if s.Kind != want[pg.Kind] {
			t.Errorf("page %v: treatment %v, want %v", pg.Kind, s.Kind, want[pg.Kind])
		}
		if s.Key == "" || s.count() == 0 {
			t.Errorf("page %v: no pictures (%d) or no key %q", pg.Kind, s.count(), s.Key)
		}
		seen[s.Kind] = true
	}
	if len(seen) < 4 {
		t.Errorf("only %d treatments across the deck", len(seen))
	}
}

// The same page in another window is the same scene (no crossfade as the
// window resizes); another page is another.
func TestReelWashKeyFollowsThePicturesNotTheWindow(t *testing.T) {
	in, pages := washPages()
	keys := map[string]pageKind{}
	for i := range pages {
		pg := &pages[i]
		k := washSceneOf(&in, pg, newReelGeom(1280, 720, ui.TitleBar{}, false)).Key
		for _, sz := range washSizes {
			if got := washSceneOf(&in, pg, newReelGeom(sz[0], sz[1], ui.TitleBar{}, true)).Key; got != k {
				t.Errorf("page %v: key %q at %v, %q at 1280×720", pg.Kind, got, sz, k)
			}
		}
		if other, ok := keys[k]; ok {
			t.Errorf("pages %v and %v share a key", other, pg.Kind)
		}
		keys[k] = pg.Kind
	}
}

// No page's background draws more than washCap pictures, in any window.
func TestReelWashStaysUnderTheCap(t *testing.T) {
	in, pages := washPages()
	for _, sz := range washSizes {
		for _, rtl := range []bool{false, true} {
			g := newReelGeom(sz[0], sz[1], ui.TitleBar{}, rtl)
			for i := range pages {
				if n := washSceneOf(&in, &pages[i], g).count(); n > washCap {
					t.Errorf("%v rtl %v page %v: %d pictures", sz, rtl, pages[i].Kind, n)
				}
			}
		}
	}
}

// Behind the words, the bars and the strip no picture shows at all: the
// pictures stand past the words' end, gone at its edge (so every word sits
// on the wash alone, at least as dark as the scrim makes it); where the
// words run across the stage only pre-blurred colours stand behind them,
// under the wash's own scrim.
func TestReelWashKeepsArtOutOfTheWords(t *testing.T) {
	in, pages := washPages()
	scrim := theme.TokensFor(true).Scalar["backdrop-scrim"]
	for _, sz := range washSizes {
		for _, rtl := range []bool{false, true} {
			g := newReelGeom(sz[0], sz[1], ui.TitleBar{}, rtl)
			for i := range pages {
				pg := &pages[i]
				s := washSceneOf(&in, pg, g)
				at := fmt.Sprintf("%v rtl %v page %v", sz, rtl, pg.Kind)
				if s.Kind == washFields {
					if len(s.Plates) > 0 || s.Scrim < scrim {
						t.Errorf("%s: %d pictures over the fields, scrim %v < %v", at, len(s.Plates), s.Scrim, scrim)
					}
					for _, f := range s.Fields {
						if !f.Plate.Blur {
							t.Errorf("%s: a field is a sharp picture: %+v", at, f.Plate)
						}
					}
					continue
				}
				if s.Text.W <= 0 || s.Text.H <= 0 {
					t.Errorf("%s: no words' box %+v", at, s.Text)
				}
				for name, r := range map[string]ui.Rect{
					"the words": s.Text,
					"the bars":  {W: g.w, H: g.top},
					"the strip": {Y: g.h - g.foot, W: g.w, H: g.foot},
				} {
					if a := s.mostIn(r); a > 0 {
						t.Errorf("%s: a picture shows at %v behind %s", at, a, name)
					}
				}
				if a := s.mostIn(s.Zone); a <= 0 {
					t.Errorf("%s: no picture shows where they stand", at)
				}
				for _, p := range s.Plates {
					if p.Alpha > washArt || p.Blur {
						t.Errorf("%s: plate %+v over the ceiling or blurred", at, p)
					}
				}
			}
		}
	}
}

// A page with nothing to draw from stands on its wash alone, and with no
// reel or no page there is no scene.
func TestReelWashFallsBackWithoutArt(t *testing.T) {
	g := newReelGeom(1280, 720, ui.TitleBar{}, false)
	if s := washSceneOf(nil, nil, g); s.Key != "" || s.count() > 0 {
		t.Fatalf("no reel: %+v", s)
	}
	in := fullInput()
	in.Summary = nil
	in.Reel.Months, in.Reel.Album, in.Reel.Song, in.Reel.Playlist = nil, nil, nil, nil
	for _, pg := range []reelPage{
		{Kind: pageWelcome},
		{Kind: pageYear},
		{Kind: pageArtist},
		{Kind: pageMonths},
		{Kind: pageGuess},
		{Kind: pageSong},
		{Kind: pageAlbum},
		{Kind: pageMilestones},
		{Kind: pageThree},
	} {
		if s := washSceneOf(&in, &pg, g); s.Kind != washPlain || s.Key != "" || s.count() > 0 {
			t.Errorf("page %v with no art: %v with %d pictures", pg.Kind, s.Kind, s.count())
		}
	}
	// Without the summary, the reel's own months stand in for the charts.
	in = fullInput()
	in.Summary = nil
	if s := washSceneOf(&in, &reelPage{Kind: pageYear}, g); s.Kind != washWall || s.count() == 0 {
		t.Errorf("the year without its summary: %v with %d pictures", s.Kind, s.count())
	}
}

// washRig builds the stage's background alone, as the deck would for page
// at, over the dark ground.
type washRig struct {
	h  *uitest.Harness
	r  *replay
	tt *uitest.Session
	in reelInput
}

func newWashRig(t *testing.T, w, hgt int, pages func(reelInput) []reelPage) *washRig {
	t.Helper()
	h := uitest.New(t, uitest.Empty())
	wr := &washRig{h: h, in: fullInput()}
	wr.r = newReplay(h.Env, newFake())
	wr.r.reel.pages = pages(wr.in)
	wr.r.reel.in = &wr.in
	wr.tt = h.Tester(t, func() {
		g := ui.NewMemo(func() reelGeom { return newReelGeom(float32(w), float32(hgt), ui.TitleBar{}, false) })
		theme.Scope(theme.TokensFor(true).Color, func() {
			ui.Box().Key("stage").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.C("ground"))).Children(func() {
				wr.r.reelWash(g)
			})
		})
	}, w, hgt)
	wr.tt.Frame()
	return wr
}

// show moves the deck to the page of kind k.
func (wr *washRig) show(t *testing.T, k pageKind) {
	t.Helper()
	for i, p := range wr.r.reel.pages {
		if p.Kind == k {
			wr.r.reel.at = i
			wr.r.reel.ver.Bump()
			wr.tt.Frame()
			return
		}
	}
	t.Fatalf("no page %v", k)
}

// settle waits for every picture asked for to arrive.
func (wr *washRig) settle() {
	wr.tt.Until("the background's pictures", func() bool {
		return wr.h.Covers.Hits() > 0 && wr.h.Env.Art.Pending() == 0 && !wr.h.Main.Pending()
	})
	wr.tt.Settle()
}

// Reduce effects leaves the plain ground: no wash, no pictures.
func TestReelWashReduceEffectsIsThePlainGround(t *testing.T) {
	theme.SetReduceEffects(true)
	t.Cleanup(func() { theme.SetReduceEffects(false) })
	wr := newWashRig(t, 640, 360, reelPages)
	for _, k := range []pageKind{pageArtist, pageYear, pageMonths} {
		wr.show(t, k)
		wr.tt.Settle()
		img := wr.tt.Image()
		ground := theme.TokensFor(true).Color["ground"]
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y += 7 {
			for x := img.Rect.Min.X; x < img.Rect.Max.X; x += 7 {
				if c := img.RGBAAt(x, y); !nearRGB(c, ground) {
					t.Fatalf("page %v: (%d, %d) is %v, not the ground %v", k, x, y, c, ground)
				}
			}
		}
	}
}

// The next page's pictures are asked for a page ahead, once: showing it
// asks for nothing more.
func TestReelWashPrefetchAsksOnce(t *testing.T) {
	reducedMotion(t)
	// The year, then the artist: nothing after it to prefetch.
	wr := newWashRig(t, 1280, 720, func(in reelInput) []reelPage {
		var out []reelPage
		for _, p := range reelPages(in) {
			if p.Kind == pageYear || p.Kind == pageArtist {
				out = append(out, p)
			}
		}
		return out
	})
	wr.show(t, pageYear)
	wr.settle()
	for range 5 {
		wr.tt.Drain()
	}
	asked := wr.h.Covers.Hits()
	if asked == 0 {
		t.Fatal("nothing was asked for")
	}
	wr.show(t, pageArtist)
	wr.tt.Settle()
	wr.h.Main.Drain()
	wr.tt.Settle()
	if got := wr.h.Covers.Hits(); got != asked {
		t.Fatalf("showing the prefetched page asked for %d more pictures", got-asked)
	}
}

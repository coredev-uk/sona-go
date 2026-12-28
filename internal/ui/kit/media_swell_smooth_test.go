package kit

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/lyrics"
)

// smoothPad is the room round the text in the smoothness tests' window, in
// DIPs: a swollen letter rises and grows past its box.
const smoothPad = 40

// smoothShot is a tester showing s in base and fill at clock *at, over a white
// ground, at scale.
func smoothShot(s *SweepText, base, fill style.Color, scale float32, at *time.Duration) *shotTester {
	var sbox ui.Element
	tt := newShot(&sbox, func() {
		ui.Box().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(smoothPad)).Children(func() {
			ui.Box().Key("s").Style(style.Width(s.Width()), style.Height(s.Height())).Ref(&sbox).Draw(func(p *ui.Painter, r ui.Rect) {
				s.Paint(p, r.X, r.Y, base, fill, SweepClock{T: *at, Sung: 1}, false)
			})
		})
	}, float32(int(s.Width())+2*smoothPad), float32(int(math.Ceil(float64(s.Height())))+2*smoothPad))
	tt.SetScale(scale)
	return tt
}

// A swelling letter grows smoothly. Its glyphs are shaped at a few sizes of
// the swell (swellStep apart: 2%, a pixel or two at the sizes of the stage),
// and a letter drawn at the nearest of them alone would grow in steps while
// the word sings. The stem of the l (the middle letter of "hold", which the
// swell spreads nowhere) is one column of ink: its coverage down the column
// is its height in device pixels. That height follows the swell's scale to
// within 0.7 of a pixel (Linux, whose glyphs are not fitted to whole pixels,
// is up to 0.65 off at 72 and 2×) and never moves by half a pixel from one
// frame to the next, at 60 frames a second, at 1× and at 2× and at both sizes
// of text.
func TestASwellingLettersHeightGrowsWithoutSteps(t *testing.T) {
	useAppFont(t)
	ink := style.RGB(0, 0, 0)
	for _, size := range []float32{48, 72} {
		s := NewSweepText([]lyrics.Word{{Begin: 0, End: 3 * time.Second, Text: "hold"}}, "", size, 700, size*1.25, 500)
		w := &s.words[0]
		if w.emp == nil {
			t.Fatal("a word held for 3 s does not swell")
		}
		const letter = 2 // the l
		l := &w.letters[letter]
		for _, scale := range []float32{1, 2} {
			var at time.Duration
			tt := smoothShot(s, ink, style.Color{}, scale, &at)
			// The ink of the stem's middle column, in device pixels.
			col := int(math.Round(float64((smoothPad + l.x + l.w/2) * scale)))
			height := func() float64 {
				img := tt.Image()
				sum := 0.0
				for y := range img.Bounds().Dy() {
					sum += float64(255-img.RGBAAt(col, y).R) / 255
				}
				return sum
			}
			at = -time.Second
			tt.Frame()
			rest := height()
			if rest < float64(size*scale)*0.5 {
				t.Fatalf("size %v at %v×: the l's column holds %.1f px of ink: it is not on the stem", size, scale, rest)
			}
			prev, biggest, worst := rest, rest, 0.0
			step := time.Second / 60
			for at = 0; at <= w.emp.total()+200*ms; at += step {
				tt.Frame()
				h := height()
				if d := math.Abs(h - prev); d >= 0.5 {
					t.Errorf("size %v at %v×, %v: the l's height moved %.2f px in a frame (%.2f to %.2f)", size, scale, at, d, prev, h)
				}
				if f := at - w.begin; f >= 0 && f < w.emp.run {
					pose := w.emp.pose(letter, f)
					if d := math.Abs(h - rest*float64(pose.scale)); d > 0.7 {
						t.Errorf("size %v at %v×, %v: the l is %.2f px tall, the swell's scale %.4f says %.2f", size, scale, at, h, pose.scale, rest*float64(pose.scale))
					}
				}
				worst = math.Max(worst, math.Abs(h-prev))
				prev, biggest = h, math.Max(biggest, h)
			}
			if biggest < rest*1.03 {
				t.Errorf("size %v at %v×: the l grew from %.1f to %.1f px at the most: the swell did not show", size, scale, rest, biggest)
			}
			t.Logf("size %v at %v×: the l grows from %.1f to %.1f px, %.2f px a frame at the most", size, scale, rest, biggest, worst)
		}
	}
}

// The fill's front moves by parts of a pixel. The stretches of colour are
// clips, and a clip's edges snap to whole device pixels, so a soft edge cut
// into slices that travel with the front would step by a pixel at a time and
// judder across a slow word. The slices stay where they are and change colour
// as the front passes: the red ink of the word, counted in pixels of coverage
// (red less blue, over 255), grows in every 4 ms step of a word that takes
// 4 s to cross 300 DIPs, by about the same each time (at 1× the front moves
// 0.3 px in a step, at 2× 0.6).
func TestTheFillFrontMovesByPartsOfAPixel(t *testing.T) {
	useAppFont(t)
	base, fill := style.RGB(0, 0, 0), style.RGB(255, 0, 0)
	// Eight letters and more do not swell: only the fill and the lift move.
	s := NewSweepText([]lyrics.Word{{Begin: 0, End: 4 * time.Second, Text: "breakwater"}}, "", 48, 700, 60, 600)
	if s.words[0].emp != nil {
		t.Fatal("the word swells")
	}
	for _, scale := range []float32{1, 2} {
		var at time.Duration
		tt := smoothShot(s, base, fill, scale, &at)
		red := func() float64 {
			img := tt.Image()
			sum := 0.0
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					c := img.RGBAAt(x, y)
					sum += float64(int(c.R)-int(c.B)) / 255
				}
			}
			return sum
		}
		at = 800 * ms
		tt.Frame()
		prev := red()
		var steps []float64
		for at = 800*ms + 4*ms; at <= 3200*ms; at += 4 * ms {
			tt.Frame()
			now := red()
			steps = append(steps, now-prev)
			prev = now
		}
		sorted := slices.Clone(steps)
		slices.Sort(sorted)
		median := sorted[len(sorted)/2]
		if median <= 0 {
			t.Fatalf("%v×: the red ink grows by %.3f px of coverage in a step: the fill does not move", scale, median)
		}
		stalled, jumped := 0, 0
		for _, d := range steps {
			switch {
			case d < 0.25*median:
				stalled++
			case d > 3*median:
				jumped++
			}
		}
		t.Logf("%v×: %d steps of 4 ms, the red ink grows %.3f px of coverage in a step at the median, from %.3f to %.3f", scale, len(steps), median, sorted[0], sorted[len(sorted)-1])
		if stalled > 0 || jumped > 0 {
			t.Errorf("%v×: of %d steps %d stood still and %d jumped (the median step is %.3f px of coverage): the front moves by whole pixels", scale, len(steps), stalled, jumped, median)
		}
	}
}

// A column of ink that is not the glyph's: the stretches of colour are clips,
// each painting the same glyphs, and two clips whose shared edge is not on a
// whole device pixel both cover that pixel in part: the glyph is painted twice
// at partial coverage, one over the other, and a thin line of the ground shows
// through it (conflation). The soft edge's slices meet every edge/8 DIPs along
// a word, so a word mid-sweep shows a row of such lines, through letters lit
// and unlit alike. The test paints a word with a fill one shade from its base
// (so that the colours of the slices cannot show) and compares it with the
// same letters painted once, unclipped, in the colour between them: the
// difference of the two, column by column over the rows of ink, is smooth
// (the glow's halo, a few shades), and a seam is a column that stands out of
// it against both neighbours.
func TestTheFillsSlicesLeaveNoSeamsInTheLetters(t *testing.T) {
	useAppFont(t)
	base, fill, mid := style.RGB(0, 0, 0), style.RGB(10, 10, 10), style.RGB(5, 5, 5)
	for _, c := range []struct {
		name  string
		text  string
		held  time.Duration
		at    time.Duration
		still bool
	}{
		{"still word", "breakwater", 4 * time.Second, 2400 * ms, true},
		{"lifted letters", "breakwater", 4 * time.Second, 2400 * ms, false},
		{"swelling letters", "you", 3 * time.Second, 1500 * ms, false},
		{"swelling letters, early", "you", 3 * time.Second, 700 * ms, false},
	} {
		s := NewSweepText([]lyrics.Word{{Begin: 0, End: c.held, Text: c.text}}, "", 72, 700, 90, 700)
		for _, scale := range []float32{1, 2} {
			at := c.at
			tt := smoothShot(s, base, fill, scale, &at)
			if c.still {
				var sbox ui.Element
				tt = newShot(&sbox, func() {
					ui.Box().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(smoothPad)).Children(func() {
						ui.Box().Key("s").Style(style.Width(s.Width()), style.Height(s.Height())).Ref(&sbox).Draw(func(p *ui.Painter, r ui.Rect) {
							s.Paint(p, r.X, r.Y, base, fill, SweepClock{T: c.at, Sung: 1, Still: true}, false)
						})
					})
				}, float32(int(s.Width())+2*smoothPad), float32(int(math.Ceil(float64(s.Height())))+2*smoothPad))
				tt.SetScale(scale)
			}
			tt.Frame()
			got := tt.Image()
			var want *image.RGBA
			if c.still {
				want = smoothRef(s, scale, func(p *ui.Painter, x, y float32) { s.shape.paint(p, x, y, mid) })
			} else {
				want = smoothRef(s, scale, func(p *ui.Painter, x, y float32) { glyphPass(s, p, x, y, mid, fill, c.at) })
			}
			w, h := got.Bounds().Dx(), got.Bounds().Dy()
			diff := make([]float64, w)
			for x := range w {
				for y := range h {
					diff[x] += float64(int(want.RGBAAt(x, y).R)-int(got.RGBAAt(x, y).R)) / 255
				}
			}
			worst, at0 := 0.0, 0
			for x := 1; x < w-1; x++ {
				if d := math.Abs(diff[x] - (diff[x-1]+diff[x+1])/2); d > worst {
					worst, at0 = d, x
				}
			}
			t.Logf("%s at %v×: the worst column (%d) stands %.2f px of coverage out of its neighbours", c.name, scale, at0, worst)
			if worst > 1.5*float64(scale) {
				t.Errorf("%s at %v×: column %d of the word stands %.2f px of coverage out of its neighbours: a seam between two clips", c.name, scale, at0, worst)
			}
		}
	}
}

// smoothRef is a frame of s's window with draw's painting, over a white ground.
func smoothRef(s *SweepText, scale float32, draw func(p *ui.Painter, x, y float32)) *image.RGBA {
	var sbox ui.Element
	tt := newShot(&sbox, func() {
		ui.Box().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(smoothPad)).Children(func() {
			ui.Box().Key("s").Style(style.Width(s.Width()), style.Height(s.Height())).Ref(&sbox).Draw(func(p *ui.Painter, r ui.Rect) { draw(p, r.X, r.Y) })
		})
	}, float32(int(s.Width())+2*smoothPad), float32(int(math.Ceil(float64(s.Height())))+2*smoothPad))
	tt.SetScale(scale)
	tt.Frame()
	img := tt.Image()
	out := image.NewRGBA(img.Rect)
	copy(out.Pix, img.Pix)
	return out
}

// glyphPass paints every letter of s once, unclipped, in ink, as the sweep
// poses it at t, with the glow in fill.
func glyphPass(s *SweepText, p *ui.Painter, x, y float32, ink, fill style.Color, t time.Duration) {
	size, edge := s.size, s.size*0.5
	for k := range s.words {
		w := &s.words[k]
		f := t - w.begin
		for i := range w.letters {
			l := &w.letters[i]
			lift, _ := w.lift(l, t, edge, false)
			pose := letterPose{scale: 1}
			if w.emp != nil && f >= 0 && f < w.emp.run {
				pose = w.emp.pose(i, f)
			}
			c0, cy := x+l.x+l.w/2, y+l.centre
			p.Transform(ui.Translation(0, (pose.dy-lift)*size).Around(0, 0), func() {
				p.Transform(ui.Scaling(pose.scale, pose.scale).Then(ui.Translation(pose.dx*size, 0)).Around(c0, cy), func() {
					if pose.glow > 0.01 {
						mediaGlow(p, l.glyphs, x+l.x, y+l.baseline, w.emp.glowEm()*size, fill, pose.glow)
					}
					p.Glyphs(l.glyphs, x+l.x, y+l.baseline, ink)
				})
			})
		}
	}
}

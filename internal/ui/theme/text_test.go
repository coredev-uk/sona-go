package theme

import (
	"bytes"
	"testing"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTextIsTheTypeStylesChain(t *testing.T) {
	shoot := func(build func()) *ui.Tester {
		tt := ui.NewTester(func() {
			Apply()
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Background(C("ground")), mygostyle.Padding(8)).Children(func() { build() })
		}, 240, 80)
		tt.Frame()
		return tt
	}
	for _, style := range []string{"display", "title", "label", "meta"} {
		ty := Current().Type[style]
		want := shoot(func() {
			ui.Text("Sona").Style(mygostyle.FontSize(ty.Size), mygostyle.FixedLineHeight(ty.LineHeight), mygostyle.FontWeight(mygostyle.Weight(int(ty.Weight))), mygostyle.LetterSpacing(ty.Tracking), mygostyle.TextColor(C("ink")))
		})
		got := shoot(func() { Text("Sona", style).Style(mygostyle.TextColor(C("ink"))) })
		styled := shoot(func() { StyleText(ui.Text("Sona"), style).Style(mygostyle.TextColor(C("ink"))) })
		if !bytes.Equal(want.Image().Pix, got.Image().Pix) {
			t.Errorf("%s: Text differs from the chain it replaces", style)
		}
		if !bytes.Equal(want.Image().Pix, styled.Image().Pix) {
			t.Errorf("%s: StyleText differs from the chain it replaces", style)
		}
	}
}

func TestHairlineIsOnePixelOfLine(t *testing.T) {
	tt := ui.NewTester(func() {
		Apply()
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Background(C("ground"))).Children(func() { Hairline() })
	}, 40, 10)
	tt.Frame()
	img := tt.Image()
	line, ground := C("line"), C("ground")
	if got := img.RGBAAt(20, 0); got.R != line.R || got.G != line.G || got.B != line.B {
		t.Errorf("row 0 is %v, want the line colour %v", got, line)
	}
	if got := img.RGBAAt(20, 5); got.R != ground.R || got.G != ground.G || got.B != ground.B {
		t.Errorf("row 5 is %v, want the ground %v", got, ground)
	}
}

// On macOS the transport draws SF Symbols, which are solid already: the
// test is about Lucide's outlines, so it draws Lucide everywhere.
func TestSolidOnlyFilledLeavesIconsWithoutASolidFormOutlined(t *testing.T) {
	withSymbols(t, false)
	if HasSolid("skip-back") || !HasSolid("play") || !HasSolid("star") || !HasSolid("moon") {
		t.Fatal("HasSolid: skip-back has no solid form; play, star and moon do")
	}
	shoot := func(name string, o GlyphOpts) []byte {
		tt := ui.NewTester(func() {
			Apply()
			o.Color = C("ink")
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Background(C("ground")), mygostyle.Padding(8)).Children(func() { Glyph(name, 32, o) })
		}, 60, 60)
		tt.Frame()
		return tt.Image().Pix
	}
	outline := shoot("skip-back", GlyphOpts{})
	if !bytes.Equal(outline, shoot("skip-back", GlyphOpts{Filled: true, SolidOnly: true})) {
		t.Error("Filled with SolidOnly drew an icon with no solid form filled")
	}
	if bytes.Equal(outline, shoot("skip-back", GlyphOpts{Filled: true})) {
		t.Error("Filled alone should fill any icon")
	}
	if bytes.Equal(shoot("play", GlyphOpts{}), shoot("play", GlyphOpts{Filled: true, SolidOnly: true})) {
		t.Error("Filled with SolidOnly left the play icon outlined")
	}
}

// Figures keeps the digits one width but the comma its own: "1,512" is
// narrower than in tnum throughout, and any two numbers of one shape are as
// wide as each other.
func TestFiguresAreTabularDigitsWithTheirOwnComma(t *testing.T) {
	if err := RegisterFonts(); err != nil {
		t.Fatal(err)
	}
	width := func(build func(s string), s string) float32 {
		tt := ui.NewTester(func() {
			Apply()
			ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Background(C("ground")), mygostyle.Padding(8), mygostyle.Align(mygostyle.Start)).Children(func() { build(s) })
		}, 240, 80)
		tt.Frame()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("%q is not shown", s)
		}
		return r.W
	}
	figures := func(s string) { Figures(s, "meta") }
	tabular := func(s string) { Text(s, "meta").Style(mygostyle.FontFeatures("tnum")) }
	if f, tn := width(figures, "1,512"), width(tabular, "1,512"); f >= tn {
		t.Errorf("Figures(1,512) is %v wide, tnum %v: the comma is still a figure wide", f, tn)
	}
	if a, b := width(figures, "1,111 min"), width(figures, "8,888 min"); a != b {
		t.Errorf("Figures(1,111 min) is %v wide, Figures(8,888 min) %v: the digits are not tabular", a, b)
	}
}

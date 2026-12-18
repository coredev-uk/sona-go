package theme

import (
	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// symbolOf maps the Lucide icons of the transport and the common controls,
// by canonical name, to the SF Symbol drawn for each on macOS (docs/design.md,
// "Icons"). The transport and the speaker are solid, as macOS draws them;
// what has a solid form for "on" (the favourite star) takes it with
// GlyphOpts.Filled. Sona's own glyphs (hat-glasses, disc-3, the brand mark)
// and every other icon stay Lucide everywhere.
var symbolOf = map[string]string{
	"play":          "play.fill",
	"pause":         "pause.fill",
	"skip-back":     "backward.fill",
	"skip-forward":  "forward.fill",
	"shuffle":       "shuffle",
	"repeat":        "repeat",
	"repeat-1":      "repeat.1",
	"volume-1":      "speaker.wave.1.fill",
	"volume-2":      "speaker.wave.2.fill",
	"volume-x":      "speaker.slash.fill",
	"list-music":    "music.note.list",
	"search":        "magnifyingglass",
	"x":             "xmark",
	"ellipsis":      "ellipsis",
	"plus":          "plus",
	"trash":         "trash",
	"star":          "star",
	"chevron-down":  "chevron.down",
	"chevron-up":    "chevron.up",
	"chevron-left":  "chevron.left",
	"chevron-right": "chevron.right",
}

// symbolTuning is what a symbol's ink needs, beyond symbolScale, to sit in
// the glyph's box as the Lucide icon does there.
type symbolTuning struct {
	// shift moves the symbol right, as a fraction of the glyph's size.
	shift float32
	// scale multiplies the size the symbol is drawn at (0 is 1).
	scale float32
}

// symbolTune holds the tunings of the symbols that need one. The play
// triangle's mass sits left of its box's middle by a third of its width, more
// than Lucide's glyph, which carries a little offset of its own: measured on
// macOS 26 the mass lay 1.0 to 2.4 px left of the Play disc's middle, so the
// triangle moves right, and is drawn a little smaller, which brings both the
// middle of its box and its mass to where Lucide's lie.
var symbolTune = map[string]symbolTuning{
	"play.fill": {shift: 0.044, scale: 0.945},
}

// symbolWeight is the symbols' stroke: Regular is the 1.5 DIP stroke of the
// 16 DIP Lucide icons beside them.
const symbolWeight = sfsymbols.Regular

// symbolScale is how much larger than the Lucide icon's box a symbol is
// drawn: at its natural scale a symbol's ink is about a fifth smaller than
// the Lucide icon's in the same box (measured on macOS 26: search 10 DIPs
// against 13, the star 12 against 14), and the two sit side by side.
const symbolScale = 1.2

// symbols reports whether Glyph draws SF Symbols: on macOS only
// (symbols_darwin.go), and tests may turn it on elsewhere, where every
// symbol draws its Lucide fallback.
var symbols = symbolsOS

// SymbolName returns the SF Symbol Glyph draws on macOS for the icon name
// (any name Icon takes), and false for an icon that stays Lucide.
func SymbolName(name string) (string, bool) {
	canon, ok := IconName(name)
	if !ok {
		return "", false
	}
	s, ok := symbolOf[canon]
	return s, ok
}

// GlyphOpts are the options of Glyph.
type GlyphOpts struct {
	// Color is the glyph's colour. An SF Symbol is drawn in it, as it does
	// not take the text colour around it.
	Color style.Color
	// Inherit leaves the Lucide icon in the text colour around it, which
	// Color then only repeats for the symbol: a button's icon keeps easing
	// with its face.
	Inherit bool
	// Filled draws the solid form: the symbol's .fill variant, and
	// IconFilled for Lucide.
	Filled bool
	// SolidOnly makes Filled draw the Lucide icon solid only when it has a
	// solid form (HasSolid), as a button's Filled does; the symbol is filled
	// either way.
	SolidOnly bool
}

// Glyph shows the icon name, size DIPs square: on macOS the SF Symbol
// SymbolName gives where there is one, and the Lucide icon (Icon) for every
// other name and on every other system. Like an icon it is decoration that
// assistive technology does not see; name one that means something with
// Role(ui.RoleImage).Label(…).
//
//	theme.Glyph("search", 16, theme.GlyphOpts{Color: theme.C("ink-faint")})
func Glyph(name string, size float32, o GlyphOpts) ui.Element {
	svg := Icon(name)
	if o.Filled && (!o.SolidOnly || HasSolid(name)) {
		svg = IconFilled(name)
	}
	if symbols {
		if sym, ok := SymbolName(name); ok {
			// The glyph keeps the Lucide icon's box; the symbol is drawn over
			// symbolScale of it, centred, so that its ink is as large.
			box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true))
			box.Children(func() {
				tune := symbolTune[sym]
				side := size * symbolScale
				if tune.scale != 0 {
					side *= tune.scale
				}
				sy := sfsymbols.Symbol(sym).Size(side).Color(o.Color).Weight(symbolWeight).Natural().Fallback(svg)
				if o.Filled {
					sy = sy.Fill()
				}
				// A symbol names itself ("play.fill") as an image, which a
				// button with a label would read out with it ("plus Add"): it is
				// cleared, so the symbol is the decoration a Lucide icon is.
				sy.Label("").Style(style.Position(style.Absolute), style.Left((size-side)/2+size*tune.shift), style.Top((size-side)/2))
			})
			return box
		}
	}
	e := ui.Icon(svg).Style(style.FontSize(size))
	if !o.Inherit {
		e.Style(style.TextColor(o.Color))
	}
	return e
}

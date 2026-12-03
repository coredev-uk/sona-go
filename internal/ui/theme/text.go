package theme

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// Text is a Text in one of the type styles of the current theme ("body",
// "meta", …): its size, line height, weight and tracking.
func Text(c *ui.Context, s, style string) ui.Element {
	return StyleText(ui.Text(c, s), style)
}

// StyleText gives text, an element built by ui.Text, a type style's size,
// line height, weight and tracking. Text is it for the common case.
func StyleText(text ui.Element, style string) ui.Element {
	t := Current().Type[style]
	return text.FontSize(t.Size).FixedLineHeight(t.LineHeight).FontWeight(int(t.Weight)).LetterSpacing(t.Tracking)
}

// Figures is Text in tabular figures, for a number that updates or aligns
// ("1,512 songs", "4,120 min", "3:20"): its digits are one width. It is the
// one way to ask for them on a text (an input, which is no text element,
// keeps FontFeatures("tnum")). The grotesque's tnum also sets the comma and
// the point a figure wide, with the glyph at the cell's left, which opens a
// gap after the comma of "1,512"; Figures keeps those two at their own width.
// A column of them, right-aligned, still lines up, since the digits after
// the separator do. The colon keeps its tabular form, centred in its cell as
// a clock's is.
func Figures(c *ui.Context, s, style string) ui.Element {
	return StyleText(Tabular(c, s), style)
}

// Tabular is Figures for a text styled by hand, in place of ui.Text: a plain
// Text when s has no separator, else a RichText of the runs between them.
func Tabular(c *ui.Context, s string) ui.Element {
	if !strings.ContainsAny(s, figureSeparators) {
		return ui.Text(c, s).FontFeatures("tnum")
	}
	return ui.RichText(c, FigureSpans(s)...)
}

// figureSeparators are the separators the grotesque's tnum sets a figure wide
// at the cell's left: the comma and the point of grouped and decimal numbers.
const figureSeparators = ",."

// FigureSpans splits s into the runs between its separators, in tabular
// figures, and the separators, as they are: Tabular's text, for one shaped
// by hand (ui.ShapeRichTextWith) that must match it.
func FigureSpans(s string) []ui.Span {
	spans := make([]ui.Span, 0, 2*strings.Count(s, ",")+2*strings.Count(s, ".")+1)
	for s != "" {
		i := strings.IndexAny(s, figureSeparators)
		if i < 0 {
			return append(spans, ui.Span{Text: s, Features: "tnum"})
		}
		if i > 0 {
			spans = append(spans, ui.Span{Text: s[:i], Features: "tnum"})
		}
		spans = append(spans, ui.Span{Text: s[i : i+1]})
		s = s[i+1:]
	}
	return spans
}

// Fade makes e's colours (background, border, text) change over the duration
// of the motion token ("feedback", "press"), unless motion is reduced.
func Fade(e ui.Element, token string) {
	if ReducedMotion() {
		return
	}
	m := Current().Motion[token]
	e.Transition(ui.ElementTransition{Colors: true, Duration: m.Duration, Ease: m.Ease})
}

// Hairline is a 1px rule across its parent in the line colour.
func Hairline(c *ui.Context) ui.Element {
	return ui.Box(c).Height(1).FillWidth().Background(C("line"))
}

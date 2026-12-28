package theme

import (
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Type is the attributes of one of the type styles of the current theme
// ("body", "meta", …): its size, line height, weight and tracking, read as
// the element is made (the shell makes its content again when the theme
// changes: Look).
func Type(style string) s.Attr {
	t := Current().Type[style]
	return s.Of(s.FontSize(t.Size), s.FixedLineHeight(t.LineHeight), s.FontWeight(int(t.Weight)), s.LetterSpacing(t.Tracking))
}

// Text is a Text in one of the type styles of the current theme. v is the
// text, or a function, signal or memo giving it, which the text follows.
func Text[V ui.StringValue](v V, style string) ui.Element {
	return ui.Text(v).Style(Type(style))
}

// StyleText gives text, an element built by ui.Text, a type style's size,
// line height, weight and tracking. Text is it for the common case.
func StyleText(text ui.Element, style string) ui.Element {
	return text.Style(Type(style))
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
func Figures(str, style string) ui.Element {
	return StyleText(Tabular(str, Current().Type[style].Size), style)
}

// FiguresOf is Figures of a text that changes: fn runs in a binding, and
// the runs between the separators follow it.
func FiguresOf(fn func() string, style string) ui.Element {
	size := Current().Type[style].Size
	return ui.Spans(func() []ui.Span { return FigureSpans(fn(), size) }).Style(tnum, Type(style))
}

// Tabular is Figures for a text styled by hand, in place of ui.Text: a plain
// Text when str has no separator, else a RichText of the runs between them.
// size is the font size the text is given (the separators are set back by an
// amount that depends on it).
func Tabular(str string, size float32) ui.Element {
	if !strings.ContainsAny(str, figureSeparators) {
		return ui.Text(str).Style(tnum)
	}
	return ui.Spans(FigureSpans(str, size)).Style(tnum)
}

// tnum is the tabular figures' feature.
var tnum = s.FontFeatures("tnum")

// figureSeparators are the separators the grotesque's tnum sets a figure wide
// at the cell's left: the comma and the point of grouped and decimal numbers.
const figureSeparators = ",."

// FigureSpans splits str into the runs between its separators and the
// separators, for a text of font size size whose own style says tnum (a
// span's style carries no font features in MyGo 1.0, so the whole text is
// tabular). Each separator is pulled back by the room tnum opens after it,
// so that it keeps its natural width. Tabular's text, for one shaped by hand
// (ui.ShapeRichTextWith, with tnum in its base style) that must match it.
func FigureSpans(str string, size float32) []ui.Span {
	spans := make([]ui.Span, 0, 2*strings.Count(str, ",")+2*strings.Count(str, ".")+1)
	for str != "" {
		i := strings.IndexAny(str, figureSeparators)
		if i < 0 {
			return append(spans, ui.Span{Text: str})
		}
		if i > 0 {
			spans = append(spans, ui.Span{Text: str[:i]})
		}
		sep := str[i : i+1]
		spans = append(spans, ui.Span{Text: sep, Style: s.Of(s.LetterSpacing(-separatorGap(sep) * size))})
		str = str[i+1:]
	}
	return spans
}

// separatorGaps caches separatorGap per separator; RegisterFonts empties
// it, as what was measured before the font was there is the fallback's.
var separatorGaps struct {
	sync.Mutex
	em map[string]float32
}

// separatorGap is how much wider, per em, tnum sets the separator sep than
// the grotesque does by default: the room it opens after the glyph.
func separatorGap(sep string) float32 {
	separatorGaps.Lock()
	defer separatorGaps.Unlock()
	if g, ok := separatorGaps.em[sep]; ok {
		return g
	}
	const em = 100
	width := func(attrs ...s.Attr) float32 {
		return ui.ShapeText(sep, s.Of(append([]s.Attr{s.Font(FontFamily), s.FontSize(em)}, attrs...)...), 0).Width
	}
	g := max(width(tnum)-width(), 0) / em
	if separatorGaps.em == nil {
		separatorGaps.em = map[string]float32{}
	}
	separatorGaps.em[sep] = g
	return g
}

// FadeStyle makes an element's colours (background, border, text) change
// over the duration of the motion token ("feedback", "press"), unless motion
// is reduced: an attribute for Style.
func FadeStyle(token string) s.Attr {
	if ReducedMotion() {
		return s.Of()
	}
	m := Current().Motion[token]
	return ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}})
}

// Fade gives e FadeStyle(token).
func Fade(e ui.Element, token string) { e.Style(FadeStyle(token)) }

// Hairline is a 1px rule across its parent in the line colour.
func Hairline() ui.Element {
	return ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(C("line")))
}

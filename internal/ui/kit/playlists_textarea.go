package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// TextAreaOpts are the options of TextArea. The fields marked "any" take a
// value, or a function, signal or memo giving one (see controls_common.go).
type TextAreaOpts struct {
	// Placeholder (a string).
	Placeholder any
	// A11yLabel (a string) names the field for assistive technology and
	// tests.
	A11yLabel any
	// Rows is how many lines it shows (3 when zero); longer text scrolls.
	Rows int
	// Invalid and Disabled are bools.
	Invalid  any
	Disabled any
}

// TextArea is a multi-line text field editing value: Input's face (control-line
// border, ring-coloured while focused) over MyGo's text area, Rows lines high
// and filling its parent's width. Enter inserts a line break; read the text
// from value.
func TextArea(value *ui.Signal[string], o TextAreaOpts) *ui.TextAreaElement {
	rows := o.Rows
	if rows <= 0 {
		rows = 3
	}
	e := ui.TextAreaBase(value).Lines(rows, rows)
	if str, fn := split[string](o.Placeholder); fn != nil {
		e.Placeholder(fn)
	} else if str != "" {
		e.Placeholder(str)
	}
	t := theme.Current().Type["body"]
	e.Style(s.Width(s.Fill), s.Padding(8, 12), s.FontSize(t.Size), s.FixedLineHeight(t.LineHeight),
		s.PlaceholderColor(theme.C("muted-foreground")), s.TextColor(theme.C("foreground")))
	setLabel(e.Element, o.A11yLabel)
	fieldFace(e.Element, false, o.Disabled)
	setError(e.Element, o.Invalid, nil)
	return e
}

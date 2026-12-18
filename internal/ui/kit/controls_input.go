package kit

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// InputOpts are the options of Input. The fields marked "any" take a value,
// or a function, signal or memo giving one (see controls_common.go).
type InputOpts struct {
	// Placeholder is a string.
	Placeholder any
	// A11yLabel (a string) names the field for assistive technology and
	// tests.
	A11yLabel any
	// Invalid (a bool) draws the destructive border and ring and tells
	// assistive technology the value is not valid (aria-invalid).
	Invalid any
	// Error (a string) is the message assistive technology reads with an
	// invalid value (aria-describedby on the error text): the one the page
	// shows. "Invalid" when empty.
	Error any
	// Disabled is a bool.
	Disabled any
	// Password hides what is typed.
	Password bool
}

// setError tells assistive technology e is not valid while invalid (a bool)
// holds, reading msg (a string, "Invalid" when empty).
func setError(e ui.Element, invalid, msg any) {
	on, onFn := split[bool](invalid)
	text, textFn := split[string](msg)
	if onFn == nil && textFn == nil {
		if !on {
			return
		}
		if text == "" {
			text = i18n.T("Invalid")
		}
		e.Error(text)
		return
	}
	isOn, message := getter[bool](invalid), getter[string](msg)
	e.Error(func() string {
		if !isOn() {
			return ""
		}
		if m := message(); m != "" {
			return m
		}
		return i18n.T("Invalid")
	})
}

// setPlaceholder gives a text input its placeholder.
func setPlaceholder(e *ui.TextInputElement, v any) {
	if str, fn := split[string](v); fn != nil {
		e.Placeholder(fn)
	} else if str != "" {
		e.Placeholder(str)
	}
}

// controlsFieldHeight is the height of Input, Select and the like
// (shared/ui/input.tsx's h-9).
const controlsFieldHeight = 36

// fieldFace styles the box of a field: control-line border, transparent fill
// (a faint control-line wash in dark), the ring colour on the border while
// focused (or while the focus is inside it, within), danger when invalid
// (the Error given to the element), 120 ms colour ease.
func fieldFace(e ui.Element, within bool, disabled any) {
	focus := s.Focused(s.BorderColor(theme.C("ring")))
	if within {
		focus = s.FocusWithin(s.BorderColor(theme.C("ring")))
	}
	e.Style(s.Radius(controlsRadius("md")), s.Background(theme.C("input-bg")), s.BorderWidth(1), s.BorderColor(theme.C("input")),
		focus, s.Invalid(s.BorderColor(theme.C("destructive")), s.Shadow(s.BoxShadow{Spread: 2, Color: theme.C("invalid-ring")})))
	theme.Fade(e, "feedback")
	setDisabled(e, disabled)
}

// Input is a single-line text field editing value: 36px high, a
// control-line border, a 2px ring and ring-coloured border while focused
// (shared/ui/input.tsx). Read the text from value, take Enter with OnSubmit;
// call the element's own methods before Style.
func Input(value *ui.Signal[string], o InputOpts) *ui.TextInputElement {
	e := ui.TextInputBase(value)
	if o.Password {
		e.Password(true)
	}
	setPlaceholder(e, o.Placeholder)
	t := theme.Current().Type["body"]
	e.Style(s.Height(controlsFieldHeight), s.MinWidth(200), s.Padding(7, 12), s.FontSize(t.Size), s.FixedLineHeight(t.LineHeight),
		s.PlaceholderColor(theme.C("muted-foreground")), s.TextColor(theme.C("foreground")))
	setLabel(e.Element, o.A11yLabel)
	fieldFace(e.Element, false, o.Disabled)
	setError(e.Element, o.Invalid, o.Error)
	return e
}

// SearchFieldOpts are the options of SearchField.
type SearchFieldOpts struct {
	// Placeholder says what is searched; "Search" when empty.
	Placeholder string
	// A11yLabel names the field; the placeholder when empty.
	A11yLabel string
	// Disabled is a bool.
	Disabled any
	// Width fixes the field's width; 0 fills the parent.
	Width float32
}

// SearchField is a field for searching, editing query: a magnifying glass,
// the text, and a button clearing it while it holds any, as Escape does
// then. It returns the text field inside: take Enter with OnSubmit and
// read the text from query.
func SearchField(query *ui.Signal[string], o SearchFieldOpts) *ui.TextInputElement {
	placeholder := o.Placeholder
	if placeholder == "" {
		placeholder = i18n.T("Search")
	}
	box := ui.Row().Style(s.Height(32), s.Padding(0, 12, 0, 12), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorText))
	if o.Width > 0 {
		box.Style(s.Width(o.Width), s.NoShrink(true))
	} else {
		box.Style(s.Width(s.Fill))
	}
	var in *ui.TextInputElement
	box.Children(func() {
		theme.Glyph("search", 16, theme.GlyphOpts{Color: theme.C("ink-faint")})
		t := theme.Current().Type["body"]
		in = ui.TextInputBase(query).Placeholder(placeholder)
		in.Key("text")
		in.Style(s.Grow(1), s.MinWidth(0), s.FontSize(t.Size), s.FixedLineHeight(t.LineHeight), s.PlaceholderColor(theme.C("muted-foreground")), s.TextColor(theme.C("foreground")))
		name := o.A11yLabel
		if name == "" {
			name = placeholder
		}
		in.Label(name)
		keptShow(func() bool { return query.Get() != "" }, func() {
			ui.ButtonBase().Key("clear").Style(s.Width(20), s.Height(20), s.Radius(controlsRadius("full")), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(theme.C("hover")))).KeepFocus().Label(i18n.T("Clear search")).
				Children(func() {
					theme.Glyph("x", 12, theme.GlyphOpts{Color: theme.C("muted-foreground")})
				}).OnClick(func() {
				query.Set("")
				in.Focus()
			})
		})
		in.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyEscape && ev.Mods == 0 && query.Peek() != "" {
				query.Set("")
				return true
			}
			return false
		})
	})
	box.OnClick(func() { in.Focus() })
	fieldFace(box, true, o.Disabled)
	return in
}

// ComboboxOpts are the options of Combobox.
type ComboboxOpts struct {
	Placeholder string
	A11yLabel   string
	// Disabled is a bool.
	Disabled any
	// Width fixes the field's width; 0 fills the parent.
	Width float32
}

// Combobox chooses selected among options (a []string, or a function,
// signal or memo giving one): a field showing the choice, whose text filters
// the options below it as the user types (those containing it, those
// starting with it first), while a click or Down shows them all. Up and Down
// move among them, Enter or a click chooses, Escape closes, and the text
// goes back to the choice when the field loses the focus. Read the choice
// from selected.
func Combobox(selected *ui.Signal[string], options any, o ComboboxOpts) ui.Element {
	opts := optionsOf(options)
	box := ui.Row().Style(s.Height(controlsFieldHeight), s.Padding(0, 12, 0, 12), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorText))
	if o.Width > 0 {
		box.Style(s.Width(o.Width), s.NoShrink(true))
	} else {
		box.Style(s.Width(s.Fill))
	}
	text := ui.NewSignal(selected.Peek())
	// The field shows what the app sets the choice to.
	ui.Watch(selected.Get, func(v, _ string) {
		if text.Peek() != v {
			text.Set(v)
		}
	})
	var in *ui.TextInputElement
	var cb *ui.ComboboxParts
	commit := func(v string) {
		if selected.Peek() != v {
			selected.Set(v)
		}
		text.Set(v)
	}
	shown := ui.NewMemoFunc(func() []string { return controlsMatching(opts(), cb.Filter()) }, nil)
	box.Children(func() {
		cb = ui.ComboboxBase(text)
		in = cb.Input
		in.Key("input")
		t := theme.Current().Type["body"]
		if o.Placeholder != "" {
			in.Placeholder(o.Placeholder)
		}
		in.Style(s.Grow(1), s.MinWidth(0), s.FontSize(t.Size), s.FixedLineHeight(t.LineHeight),
			s.PlaceholderColor(theme.C("muted-foreground")), s.TextColor(theme.C("foreground")))
		if o.A11yLabel != "" {
			in.Label(o.A11yLabel)
		}
		// Not a button: it is no stop of Tab and no element to assistive
		// technology (the field is the combo box); the pointer still opens it.
		ui.Row().Key("toggle").Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).KeepFocus().
			Children(func() {
				theme.Glyph("chevron-down", 16, theme.GlyphOpts{Color: theme.C("foreground"), Inherit: true}).Style(ui.LiveOpacity(0.5))
			}).OnClick(func() {
			if on, _ := split[bool](o.Disabled); on {
				return
			}
			cb.SetOpen(!cb.Open())
			in.Focus()
		})
	})
	box.OnClick(func() { in.Focus() })
	in.OnSubmit(func() {
		if m := shown.Peek(); cb.Filtering() && len(m) > 0 {
			commit(m[0])
			cb.Close()
		}
	})
	in.OnFocus(func(on bool) {
		// What was typed matched no choice: the field goes back to it.
		if !on && !cb.Open() && text.Peek() != selected.Peek() {
			text.Set(selected.Peek())
		}
	})
	cb.Popup(func(panel ui.Element) {
		// The panel is placed under the text field; it reaches the field's box.
		bb, ib := box.Bounds(), in.Bounds()
		controlsPopupPanel(panel).Style(s.MinWidth(bb.W), s.X(bb.X-ib.X), s.Y(bb.Y+bb.H-(ib.Y+ib.H)))
		bars := ui.NewScrollState()
		ui.ScrollView().TrackScroll(bars).Style(s.Shrink(1), BarRoom(0, bars)).Children(func() {
			ui.For(shown, func(opt string) string { return opt }, func(opt string) {
				item := cb.Item(opt).OnClick(func() { commit(opt) }).FocusRing(false)
				// While filtering, the first match is the one Enter chooses.
				highlighted := func() bool {
					if v, ok := cb.Highlighted(); ok {
						return v == opt
					}
					m := shown.Get()
					return cb.Filtering() && len(m) > 0 && m[0] == opt
				}
				controlsOption(item, opt, highlighted, func() bool { return opt == selected.Get() }, false)
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 2})
	fieldFace(box, true, o.Disabled)
	return box
}

// optionsOf is a list of strings given as a []string, or a function, signal
// or memo of one, as a function.
func optionsOf(v any) func() []string {
	switch x := v.(type) {
	case []string:
		return func() []string { return x }
	case func() []string:
		return x
	case *ui.Signal[[]string]:
		return x.Get
	case *ui.Memo[[]string]:
		return x.Get
	}
	panic("kit: options are a []string, or a function, signal or memo giving one")
}

// controlsMatching are the options containing query, ignoring case, those
// starting with it first; all of them for a blank query.
func controlsMatching(options []string, query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return options
	}
	var prefix, rest []string
	for _, o := range options {
		switch l := strings.ToLower(o); {
		case strings.HasPrefix(l, q):
			prefix = append(prefix, o)
		case strings.Contains(l, q):
			rest = append(rest, o)
		}
	}
	return append(prefix, rest...)
}

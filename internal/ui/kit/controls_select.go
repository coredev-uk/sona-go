package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// controlsPopupPanel styles the panel of a Select's or Combobox's options: a
// popover with 4px inside, a border and the floating shadow. MyGo places it
// 4px off its field and caps its height to the room there is.
func controlsPopupPanel(panel ui.Element) ui.Element {
	sh := theme.Current().Shadow["float"]
	return panel.Style(style.Padding(4), style.Radius(controlsRadius("md")), style.Background(theme.C("popover")),
		style.BorderWidth(1), style.BorderColor(theme.C("border")),
		style.Shadow(style.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}))
}

// controlsOption styles an option row of a popup (SelectItem's classes): 8px
// left, 32 right for the check at its end, 4px radius, accent tint while
// highlighted, 50% when disabled. It builds its label and the check.
// label is a string, or a function, signal or memo giving one; highlighted
// and chosen follow state.
func controlsOption(item ui.Element, label any, highlighted, chosen func() bool, disabled bool) {
	item.Style(style.Padding(6, 8, 6, 8), style.Gap(8), style.Radius(controlsRadius("sm")), style.Align(style.Center), style.Width(style.Fill))
	if !disabled {
		// The tint alone is about 1.1:1 on the popover: the inset ring is the
		// keyboard highlight (site/src/content/docs/contributing/accessibility.md, "Focus").
		item.Style(style.When(highlighted,
			style.Background(theme.C("accent")), style.TextColor(theme.C("accent-foreground")),
			style.Shadow(style.BoxShadow{Spread: 2, Color: theme.C("ring"), Inset: true})))
	} else {
		item.Disabled(true)
	}
	item.Children(func() {
		textOf(label, "body").Style(style.SingleLine(true), style.Grow(1))
		ui.Icon(theme.Icon("check")).Style(style.FontSize(16), style.NoShrink(true), style.Opacity(func() float32 {
			if chosen() {
				return 1
			}
			return 0
		}))
	})
}

// SelectItem is one row of a Select's list: an option, a group label or a
// separator.
type SelectItem struct {
	Value, Label string
	// Lang is the language of Label as a BCP 47 tag when it is not the
	// app's (a language named in itself); "" is the app's.
	Lang     string
	Disabled bool
	kind     selectKind
}

type selectKind int

const (
	selectOption selectKind = iota
	selectLabel
	selectSeparator
)

// SelectOption is a choosable row: Value is what value gets, Label what
// shows.
func SelectOption(value, label string) SelectItem { return SelectItem{Value: value, Label: label} }

// SelectOptionLang is SelectOption whose label is in the language lang, so
// that the text stack draws its glyphs and a screen reader speaks it so.
func SelectOptionLang(value, label, lang string) SelectItem {
	return SelectItem{Value: value, Label: label, Lang: lang}
}

// SelectLabel is a muted heading for the options after it.
func SelectLabel(label string) SelectItem { return SelectItem{Label: label, kind: selectLabel} }

// SelectSeparator is a line between groups of options.
func SelectSeparator() SelectItem { return SelectItem{kind: selectSeparator} }

// SelectOpts are the options of Select. The fields marked "any" take a
// value, or a function, signal or memo giving one (see controls_common.go).
type SelectOpts struct {
	// Small makes the trigger 32 high instead of 36.
	Small bool
	// Placeholder (a string) shows (muted) while the value is none of the
	// options.
	Placeholder any
	// A11yLabel (a string) names the select for assistive technology and
	// tests.
	A11yLabel any
	// Disabled is a bool.
	Disabled any
	// Invalid (a bool) draws the destructive border and tells assistive
	// technology the choice is not valid, reading Error (a string; "Invalid"
	// when empty).
	Invalid any
	Error   any
	// Width fixes the trigger's width; 0 fits its text.
	Width float32
}

// selectItemsOf is a Select's items, given as a []SelectItem, or a function,
// signal or memo giving one, as a function.
func selectItemsOf(v any) func() []SelectItem {
	switch x := v.(type) {
	case []SelectItem:
		return func() []SelectItem { return x }
	case func() []SelectItem:
		return x
	case *ui.Signal[[]SelectItem]:
		return x.Get
	case *ui.Memo[[]SelectItem]:
		return x.Get
	}
	panic("kit: Select's items are a []SelectItem, or a function, signal or memo giving one")
}

// selectShown is what a Select's trigger shows: the chosen option's label,
// or the placeholder.
type selectShown struct {
	label, lang string
	placeholder bool
}

// Select is a drop-down choosing the Value of one of items (a
// []SelectItem, or a function, signal or memo giving one, read as the list
// opens) into value: the trigger shows the choice and a chevron; a click, or
// Enter, Space or an arrow with the focus on it, opens the list, where the
// arrows, Home and End move, Enter, Space or a click chooses, and Escape
// closes and returns the focus to the trigger. A long list scrolls. The
// chosen row ends with a check. Read the choice from value.
// (shared/ui/select.tsx)
func Select(value *ui.Signal[string], items any, o SelectOpts) ui.Element {
	list := selectItemsOf(items)
	sel := ui.SelectBase(value)
	h := float32(controlsFieldHeight)
	if o.Small {
		h = 32
	}
	trigger := sel.Trigger
	trigger.Style(style.Height(h), style.PaddingX(12), style.Gap(8), style.Justify(style.SpaceBetween), style.Align(style.Center),
		style.Hover(style.Background(theme.C("select-hover"))))
	if o.Width > 0 {
		trigger.Style(style.Width(o.Width))
	}
	setLabel(trigger, o.A11yLabel)
	placeholder := getter[string](o.Placeholder)
	shown := ui.NewMemo(func() selectShown {
		v := value.Get()
		for _, it := range list() {
			if it.kind == selectOption && it.Value == v {
				return selectShown{label: it.Label, lang: it.Lang}
			}
		}
		return selectShown{label: placeholder(), placeholder: true}
	})
	trigger.Value(func() string { return shown.Get().label }).Lang(func() string { return shown.Get().lang })
	fieldFace(trigger, false, o.Disabled)
	setError(trigger, o.Invalid, o.Error)
	trigger.Children(func() {
		theme.Text(func() string { return shown.Get().label }, "body").Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0),
			style.When(func() bool { return shown.Get().placeholder }, style.TextColor(theme.C("muted-foreground"))))
		theme.Glyph("chevron-down", 16, theme.GlyphOpts{Color: theme.C("foreground"), Inherit: true}).Style(ui.LiveOpacity(0.5), style.NoShrink(true))
	})
	var seat *selectSeat
	sel.Popup(func(panel ui.Element) {
		width := trigger.Bounds().W
		name, _ := split[string](o.A11yLabel)
		controlsPopupPanel(panel).Style(style.MinWidth(max(width, 128))).Label(name)
		// Tab (and Shift+Tab) keeps the keyboard in the list: only Escape, a
		// choice or a press outside close it.
		panel.OnKey(func(ev ui.KeyEvent) bool { return ev.Key == ui.KeyTab })
		// shadcn's item-aligned popup: the chosen option sits over the
		// trigger, so that the list reaches above it and below.
		seat = newSelectSeat(panel, trigger, shown.Peek().placeholder)
		bars := ui.NewScrollState()
		ui.ScrollView().TrackScroll(bars).Style(BarRoom(0, bars)).Children(func() {
			for i, it := range list() {
				switch it.kind {
				case selectLabel:
					theme.Text(it.Label, "meta").Style(style.TextColor(theme.C("muted-foreground")), style.Padding(6, 8)).Key(i)
				case selectSeparator:
					ui.Box().Key(i).Style(style.Height(1), style.Width(style.Fill), style.Margin(4, -4, 4, -4), style.Background(theme.C("border")))
				case selectOption:
					chosen := func() bool { return value.Get() == it.Value }
					if it.Disabled {
						// Not an Item: the arrows and Enter pass it by.
						row := ui.Row().Key(i).Role(ui.RoleOption).Label(it.Label)
						controlsOption(row, it.Label, nil, chosen, true)
						continue
					}
					item := sel.Item(it.Value).Lang(it.Lang).Key(i).Label(it.Label).FocusRing(false)
					controlsOption(item, it.Label, item.Focused, chosen, false)
					if it.Value == value.Peek() {
						seat.option = item
					}
				}
			}
		})
		seat.start()
	}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: -h})
	return trigger
}

// SegmentOption is one segment of a Segmented control.
type SegmentOption[V comparable] struct {
	Value V
	Label string
}

// Segmented is a short row of exclusive choices shown together (two to
// four): the chosen one is raised, the others muted. For longer lists use
// Select. label names the group for assistive technology (a string, or a
// function, signal or memo giving one). As in v0.2.0 it is a group of toggle
// buttons, each its own stop of Tab and pressed while chosen; Enter or Space
// or a click chooses, the arrows do not move the choice. on, if given, is
// told the value of every click on a segment, the chosen one too, as
// v0.2.0's onChange was. (shared/components/Segmented.tsx)
func Segmented[V comparable](value *ui.Signal[V], options []SegmentOption[V], label any, on ...func(V)) ui.Element {
	track := ui.Row().Style(style.Height(32), style.Padding(2), style.Radius(controlsRadius("md")), style.Background(theme.C("hover")), style.Align(style.Center), style.NoShrink(true)).Role(ui.RoleGroup)
	setLabel(track, label)
	track.Children(func() {
		for i, o := range options {
			ui.ButtonBase().Key(i).Style(style.Height(28), style.Padding(0, 12, 0, 12), style.Radius(5), style.Align(style.Center),
				style.TextColor(theme.C("ink-muted")), style.Hover(style.TextColor(theme.C("ink"))),
				style.Checked(style.Background(theme.C("raised")), style.TextColor(theme.C("ink")))).
				Role(ui.RoleToggleButton).Checked(func() bool { return value.Get() == o.Value }).Label(o.Label).
				Children(func() { theme.Text(o.Label, "secondary").Style(style.FontWeight(500), style.SingleLine(true)) }).
				OnClick(func() {
					value.Set(o.Value)
					for _, fn := range on {
						fn(o.Value)
					}
				}).Style(theme.FadeStyle("press"))
		}
	})
	return track
}

// selectSeat seats a Select's popup as shadcn's item-aligned one: the chosen
// option over the trigger, the list reaching above and below it (the window's
// edge moves it back in). The popup is placed over the trigger and moved by
// what the layout of the frames before says: the chosen option's place in the
// panel once the list has scrolled it into view, kept from the second frame
// that agrees, so that scrolling the list afterwards does not move the panel.
// Until then it is not shown, so that the list never shows (or takes a press)
// where it is not going to stay. For a Select showing its placeholder the
// popup stays below the trigger.
type selectSeat struct {
	panel, trigger, option ui.Element
	dy                     *ui.Signal[float32] // how far the panel moves from over the trigger
	shown                  *ui.Signal[bool]
	placeholder            bool
	frames                 int
	last                   float32
	seen                   bool
}

// newSelectSeat starts seating panel, which is placed over trigger.
func newSelectSeat(panel, trigger ui.Element, placeholder bool) *selectSeat {
	a := &selectSeat{panel: panel, trigger: trigger, placeholder: placeholder, dy: ui.NewSignal[float32](0), shown: ui.NewSignal(placeholder)}
	panel.Style(style.Y(a.dy), ui.LiveOpacity(func() float32 {
		if a.shown.Get() {
			return 1
		}
		return 0
	}))
	return a
}

// start runs the seating, a frame at a time, as the popup is made.
func (a *selectSeat) start() {
	if a.placeholder {
		return
	}
	c := ui.Current()
	size := c.Size()
	ui.OnFrame(func(ui.Frame) bool {
		pb, ob, tb := a.panel.Bounds(), a.option.Bounds(), a.trigger.Bounds()
		if a.frames++; a.frames > 8 {
			a.shown.Set(true) // a layout that never agrees shows where it is
			return false
		}
		if pb.H == 0 || ob.H == 0 || tb.H == 0 {
			return true
		}
		// Where the panel's top has to be, for the option's middle to be the
		// trigger's; the window's edge moves it back in.
		const edge = 4
		top := tb.Y + (tb.H-ob.H)/2 - (ob.Y - pb.Y)
		top = min(max(top, edge), max(size.Peek().Height-pb.H-edge, edge))
		dy := a.dy.Peek() + (top - pb.Y)
		agreed := a.seen && dy == a.last
		a.last, a.seen = dy, true
		a.dy.Set(dy)
		if agreed {
			a.shown.Set(true)
			return false
		}
		return true
	})
}

package kit

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// eased follows target over d, as the theme's reduced motion allows: at
// once when motion is reduced.
func eased(target func() float32, d time.Duration, ease ui.Easing) func() float32 {
	if theme.ReducedMotion() {
		return ui.NewMemo(target).Get
	}
	return ui.AnimateTo(target, ui.Animation{Duration: d, Ease: ease}).Get
}

// peek reads a number given as a number, or a function, signal or memo of
// one, once and untracked.
func peek(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case func() float64:
		return ui.Untrack(x)
	case *ui.Signal[float64]:
		return x.Peek()
	case *ui.Memo[float64]:
		return x.Peek()
	}
	panic(fmt.Sprintf("kit: %T is not a number, or a function, signal or memo of one", v))
}

// SwitchOpts are the options of Switch.
type SwitchOpts struct {
	// Small is 24×14 instead of 32×18.
	Small bool
	// A11yLabel (a string) names the switch for assistive technology and
	// tests.
	A11yLabel any
	// Disabled is a bool.
	Disabled any
}

// Switch turns on on and off for a setting that applies at once: a click,
// or Space with the focus on it, toggles it, and the thumb slides over
// 140 ms (not when motion is reduced). Checked it is ink-filled, unchecked
// control-line. Read the setting from on. (shared/ui/switch.tsx)
func Switch(on *ui.Signal[bool], o SwitchOpts) ui.Element {
	c := ui.Current()
	w, h, thumb := float32(32), float32(18.4), float32(16)
	if o.Small {
		w, h, thumb = 24, 14, 12
	}
	e := ui.SwitchBase(on).Style(style.Width(w), style.Height(h), style.Radius(controlsRadius("full")), style.BorderWidth(1), style.BorderColor(style.Transparent), style.Cursor(style.CursorPointer))
	setLabel(e, o.A11yLabel)
	pos := eased(func() float32 {
		if on.Get() {
			return 1
		}
		return 0
	}, 140*time.Millisecond, ui.EaseInOut)
	off, primary := theme.C("switch-off"), theme.C("primary")
	e.Style(style.Background(func() style.Color { return off.Mix(primary, pos()) }))
	thumbOff, thumbOn := theme.C("switch-thumb"), theme.C("switch-thumb-on")
	rtl := ui.Untrack(c.Direction) == ui.RightToLeft // the shell remakes the content when the language changes
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		at := pos()
		if rtl {
			at = 1 - at
		}
		inner := r.W - 2
		k := ui.Rect{X: r.X + 1 + at*(inner-thumb), Y: r.Y + (r.H-thumb)/2, W: thumb, H: thumb}
		p.Fill(k, thumbOff.Mix(thumbOn, pos()), thumb/2)
	})
	ui.Effect(func() { pos(); e.Repaint() })
	setDisabled(e, o.Disabled)
	return e
}

// SliderOpts are the options of Slider. The fields marked "any" take a
// value, or a function, signal or memo giving one (see controls_common.go).
type SliderOpts struct {
	// A11yLabel names the slider; ValueText is what assistive technology
	// reads as its value ("50%", "1:20 / 3:40") instead of the number (both
	// strings).
	A11yLabel any
	ValueText any
	// Disabled is a bool.
	Disabled any
	// Step snaps the value to lo and multiples of it; 0 is continuous (a
	// hundredth of the range per arrow).
	Step float64
	// Range is the colour of the filled part; --primary (ink) when zero.
	Range style.Color
	// Vertical goes up from lo at the bottom, 176 high at least.
	Vertical bool
	// Width fixes a horizontal slider's width; 0 fills the parent.
	Width float32
	// Playhead moves a horizontal slider's fill and thumb with the clock, as
	// a song's seek bar does: the value is where it was last set, the
	// drawing is the playhead's in every frame. The zero value does not
	// move (SeekDrag.Slider fills it in).
	Playhead Playhead
}

// sliderBase makes the slider element of Slider and OriginSlider: the base,
// sized and named, and its drawing from draw, repainted as the value, the
// range, the focus or the playhead change.
func sliderBase[L, H ui.FloatValue](value *ui.Signal[float64], lo L, hi H, o SliderOpts, draw func(p *ui.Painter, r ui.Rect, f sliderFrame)) ui.Element {
	c := ui.Current()
	const thumb = 12
	opt := ui.SliderOptions{Step: o.Step}
	if o.Vertical {
		opt.Orientation = ui.Vertical
	}
	e := ui.SliderBase(value, lo, hi, opt).FocusRing(false).Style(style.Cursor(style.CursorPointer))
	if o.Vertical {
		e.Style(style.Width(16), style.MinHeight(176), style.PaddingY(thumb/2), style.NoShrink(true))
	} else {
		e.Style(style.Height(16), style.PaddingX(thumb/2))
		if o.Width > 0 {
			e.Style(style.Width(o.Width), style.NoShrink(true))
		} else {
			e.Style(style.Width(style.Fill), style.Shrink(1))
		}
	}
	setLabel(e, o.A11yLabel)
	setDescription(e, o.ValueText)
	setDisabled(e, o.Disabled)

	rtl := ui.Untrack(c.Direction) == ui.RightToLeft // the shell remakes the content when the language changes && !o.Vertical
	hovered := false
	e.OnHover(func(in bool) { hovered = in; e.Repaint() })
	e.OnFocus(func(bool) { e.Repaint() })
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		l, h := peek(lo), peek(hi)
		at := float32(0)
		if h > l {
			at = float32((value.Peek() - l) / (h - l))
		}
		draw(p, r, sliderFrame{at: min(max(at, 0), 1), rtl: rtl, focus: e.FocusVisible(), hover: hovered})
	})
	ui.Effect(func() {
		value.Get()
		peekFollow(lo)
		peekFollow(hi)
		o.Playhead.follow()
		e.Repaint()
	})
	return e
}

// sliderFrame is what a slider's drawing is told of it as it paints: how far
// along it is (0 to 1), whether it runs right to left, whether it has the
// keyboard focus and whether the pointer is on it.
type sliderFrame struct {
	at           float32
	rtl          bool
	focus, hover bool
}

// peekFollow reads v, a number given as a number, function, signal or memo,
// tracked: the slider repaints as its range moves.
func peekFollow(v any) {
	switch x := v.(type) {
	case func() float64:
		x()
	case *ui.Signal[float64]:
		x.Get()
	case *ui.Memo[float64]:
		x.Get()
	}
}

// Slider sets value between lo and hi (numbers, or functions, signals or
// memos giving them: a seek bar's length): dragging the thumb or pressing the
// track sets it; the arrows, Page Up/Down, Home and End move it while it has
// the focus. A 4px track at 40% of --ink-faint, the range in o.Range, a 12px
// ink thumb that is always drawn, with a 4px ring while keyboard-focused.
// Its name and value text go on the slider itself. Read the value from
// value. (shared/ui/slider.tsx)
func Slider[L, H ui.FloatValue](value *ui.Signal[float64], lo L, hi H, o SliderOpts) ui.Element {
	const thumb = 12
	track, ink, ring := theme.C("ink-faint").Alpha(0.4), theme.C("ink"), theme.C("ring")
	rng := o.Range
	if rng == (style.Color{}) {
		rng = theme.C("primary")
	}
	vertical, head := o.Vertical, o.Playhead
	return sliderBase(value, lo, hi, o, func(p *ui.Painter, r ui.Rect, f sliderFrame) {
		if vertical {
			x := r.X + (r.W-4)/2
			y0, hgt := r.Y+thumb/2, r.H-thumb
			p.Fill(ui.Rect{X: x, Y: y0, W: 4, H: hgt}, track, 2)
			fh := hgt * f.at
			if fh > 0 {
				p.Fill(ui.Rect{X: x, Y: y0 + hgt - fh, W: 4, H: fh}, rng, 2)
			}
			k := ui.Rect{X: r.X + (r.W-thumb)/2, Y: y0 + hgt - fh - thumb/2, W: thumb, H: thumb}
			if f.focus {
				p.Fill(ui.Rect{X: k.X - 4, Y: k.Y - 4, W: k.W + 8, H: k.H + 8}, ring, thumb/2+4)
			}
			p.Fill(k, ink, thumb/2)
			return
		}
		fr := head.Frac(p, f.at) // how far along: the playhead's, or the value's
		y := r.Y + (r.H-4)/2
		x0, w := r.X+thumb/2, r.W-thumb
		p.Fill(ui.Rect{X: x0, Y: y, W: w, H: 4}, track, 2)
		head.Fill(p, ui.Rect{X: x0, Y: y, W: w, H: 4}, fr, f.rtl, rng, 2)
		if f.rtl {
			fr = 1 - fr
		}
		head.Travel(p, w*fr, func(off float32) {
			k := ui.Rect{X: x0 - thumb/2 + off, Y: r.Y + (r.H-thumb)/2, W: thumb, H: thumb}
			if f.focus {
				p.Fill(ui.Rect{X: k.X - 4, Y: k.Y - 4, W: k.W + 8, H: k.H + 8}, ring, thumb/2+4)
			}
			p.Fill(k, ink, thumb/2)
		})
	})
}

// ProgressOpts are the options of ProgressBar.
type ProgressOpts struct {
	// A11yLabel names the bar (the figures beside it are decoration).
	// ValueText is what assistive technology reads as its value ("45%,
	// 3 MB of 7 MB"); the percentage when empty. Both are strings, or
	// functions, signals or memos giving one.
	A11yLabel any
	ValueText any
	// Height is the track's height: 4 when zero.
	Height float32
	// Width fixes the width; 0 fills the parent.
	Width float32
	// Fill is the fill's colour: --ink-muted when zero (amber, on the bar
	// full-screen lyrics show where the music is).
	Fill style.Color
}

// ProgressBar shows a value from 0 to 1 (a float64, or a function, signal or
// memo giving one) as a track at 40% of --ink-faint with an --ink-muted fill
// that eases over 120 ms. A negative value is progress of unknown length:
// the empty track, which does not move. It is a progress indicator, never a
// live region.
func ProgressBar(value any, o ProgressOpts) ui.Element {
	h := o.Height
	if h == 0 {
		h = 4
	}
	e := ui.Box().Style(style.Height(h), style.NoShrink(true), style.Radius(controlsRadius("full")), style.Background(theme.C("ink-faint").Alpha(0.4)), style.Overflow(style.Clip))
	if o.Width > 0 {
		e.Style(style.Width(o.Width))
	} else {
		e.Style(style.Width(style.Fill))
	}
	e.Role(ui.RoleProgress)
	setLabel(e, o.A11yLabel)
	get := getter[float64](value)
	pct := func() int { return int(min(get(), 1)*100 + 0.5) }
	e.Range(0, 100, func() float64 {
		if v := get(); v >= 0 {
			return float64(pct())
		}
		return 0
	})
	text, textFn := split[string](o.ValueText)
	e.Value(func() string {
		switch {
		case get() < 0:
			return ""
		case textFn != nil:
			return textFn()
		case text != "":
			return text
		}
		return fmt.Sprintf("%d%%", pct())
	})
	feedback := theme.Current().Motion["feedback"]
	shown := eased(func() float32 { return float32(min(max(get(), 0), 1)) }, feedback.Duration, feedback.Ease)
	fill := theme.C("ink-muted")
	if o.Fill != (style.Color{}) {
		fill = o.Fill
	}
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if w := r.W * shown(); w > 0 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, fill, r.H/2)
		}
	})
	ui.Effect(func() { shown(); e.Repaint() })
	return e
}

// TabsOpts are the options of Tabs.
type TabsOpts struct {
	// Line is the "line" variant: no background, the chosen tab marked by a
	// 2px ink rule instead of a raised fill.
	Line bool
	// Vertical stacks the tabs; the arrows still move among them.
	Vertical bool
	// A11yLabel names the tab list.
	A11yLabel string
	// Reasons say why a tab has nothing to show, by index ("" for a tab that
	// has): it is drawn at half strength, assistive technology sees it
	// disabled, a click and the arrows pass it by, and a tooltip says why.
	// Chosen all the same (a link opened it), it keeps the chosen tab's mark.
	Reasons []string
}

// Tabs is a row (or column) of tabs showing labels (a []string, or a function
// giving one, read once as the tabs are made), selected the index of the one
// chosen: a click chooses a tab, and the arrows, Home and End move the
// choice and the focus. One stop of Tab, which goes to the tab chosen. Read
// the choice from selected. Build the page of the tab chosen with TabPanel.
// (shared/ui/tabs.tsx)
func Tabs(selected *ui.Signal[int], labels any, o TabsOpts) ui.Element {
	names := ui.Untrack(optionsOf(labels))
	tabs := ui.TabsBase(selected)
	list := tabs.List
	list.Style(style.Padding(3), style.Radius(controlsRadius("lg")), style.Align(style.Center))
	if o.Vertical {
		list.Style(style.Direction(style.Vertical), style.Align(style.Stretch))
	} else {
		list.Style(style.Height(36))
	}
	if o.A11yLabel != "" {
		list.Label(o.A11yLabel)
	}
	if o.Line {
		list.Style(style.Gap(4), style.Radius(0))
	} else {
		list.Style(style.Background(theme.C("muted")))
	}
	list.Children(func() {
		for i, label := range names {
			reason := ""
			if i < len(o.Reasons) {
				reason = o.Reasons[i]
			}
			tabsTab(tabs, selected, i, label, reason, o)
		}
	})
	return list
}

// tabsTab builds tab i of Tabs.
func tabsTab(tabs *ui.TabsParts, selected *ui.Signal[int], i int, label, reason string, o TabsOpts) {
	on := func() bool { return selected.Get() == i }
	tab := tabs.Tab()
	tab.Style(style.Padding(4, 8), style.Radius(controlsRadius("md")), style.BorderWidth(1), style.BorderColor(style.Transparent))
	if reason != "" {
		tab.Disabled(true)
	}
	if o.Vertical {
		tab.Style(style.Justify(style.Start))
	} else {
		tab.Style(style.Height(29))
	}
	fg := theme.C("foreground")
	switch {
	case reason != "":
		tab.Style(style.TextColor(fg.Alpha(0.4)))
	default:
		tab.Style(style.TextColor(fg.Alpha(0.6)), style.Hover(style.TextColor(fg)))
	}
	// The chosen tab, one a link opened too (it has a reason and is chosen
	// all the same), keeps the chosen tab's mark.
	var chosen []style.Attr
	if reason == "" {
		chosen = append(chosen, style.TextColor(fg))
	}
	if !o.Line {
		sh := theme.Current().Shadow["sm"]
		chosen = append(chosen, style.BorderColor(theme.C("tab-active-border")), style.Background(theme.C("tab-active-bg")),
			style.Shadow(style.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}))
	}
	if len(chosen) > 0 {
		tab.Style(style.When(on, chosen...))
	}
	tab.Children(func() { theme.Text(label, "label").Style(style.SingleLine(true)) })
	// A disabled tab shows its tip: why it is disabled.
	Tooltip(tab, reason)
	if o.Line {
		bar := theme.C("foreground")
		tab.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if !on() {
				return
			}
			if o.Vertical {
				p.Fill(ui.Rect{X: r.X + r.W + 2, Y: r.Y, W: 2, H: r.H}, bar, 0)
				return
			}
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H + 3, W: r.W, H: 2}, bar, 0)
		})
		ui.Effect(func() { on(); tab.Repaint() })
	}
}

// TabPanel is the page of a tab: a tab panel named by label (the tab's)
// that fills the space under the tab list. Build only the chosen tab's.
func TabPanel(label string) ui.Element {
	return ui.Column().Style(style.Grow(1)).Role(ui.RoleTabPanel).Label(label)
}

package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// Tooltip shows text beside anchor once the pointer rests on it or the
// keyboard focus comes to it, and describes anchor to assistive technology
// (shared/ui/tooltip.tsx): an ink bubble with 12px text and an arrow,
// above the anchor or below it where there is no room above. Escape hides
// it first, before it closes anything around, and the next tip shows at once
// within 0.4 s of the last (MyGo's TooltipBase does both, and shows it on a
// disabled anchor too). text is a string, or a function, signal or memo of
// one; "" shows no tip. It returns anchor; build anchor first, and give it
// children before this call.
//
//	kit.Tooltip(kit.Button("", opts), i18n.T("Play"))
//
// The theme sets the delay and that 0.4 s (the "tooltip" motion token:
// Theme.TooltipDelay and TooltipWarm).
func Tooltip(anchor ui.Element, text any) ui.Element {
	return tooltipOf(anchor, text, nil, nil)
}

// TooltipDescribed is Tooltip for an anchor whose tip starts with its own
// name, as the account button's ("Account", then where the account stands):
// assistive technology reads description after the name instead of the tip,
// which would say the name twice (the tip when description is empty).
func TooltipDescribed(anchor ui.Element, text, description any) ui.Element {
	return tooltipOf(anchor, text, description, nil)
}

// tooltipOf is Tooltip with what assistive technology reads as the anchor's
// description (spoken: the tip when nil or empty), and the keys the control
// answers to after the text as keycaps (v0.2.0's ChordKeys in a tooltip):
// only the first of keys, a []string or a function giving one, is drawn, and
// the description says it too. No keys (a shortcut the user unbound) is a
// plain Tooltip. MyGo shows a tip only where the description is not empty,
// and describes the anchor with the text it is given.
func tooltipOf(anchor ui.Element, tip, spoken, keys any) ui.Element {
	tipText, tipFn := split[string](tip)
	if tipFn == nil && tipText == "" {
		return anchor
	}
	tipGet := getter[string](tip)
	spokenGet := getter[string](spoken)
	var chords func() []string
	switch k := keys.(type) {
	case nil:
	case []string:
		chords = func() []string { return k }
	case func() []string:
		chords = k
	default:
		panic("kit: tooltip keys are a []string or a function giving one")
	}
	first := func() string {
		if chords == nil {
			return ""
		}
		if c := chords(); len(c) > 0 {
			return c[0]
		}
		return ""
	}
	describe := func() string {
		text := spokenGet()
		if text == "" {
			text = tipGet()
		}
		if text == "" {
			return ""
		}
		if chord := first(); chord != "" {
			text += ", " + ChordText(chord)
		}
		return text
	}
	var said any = describe
	if _, fn := split[string](spoken); fn == nil && tipFn == nil && chords == nil {
		said = describe() // all of it is constant: no binding
	}
	look := func(tipEl ui.Element) {
		tk := theme.Current()
		fill := theme.C("foreground")
		tipEl.Style(s.MaxWidth(320), s.Padding(6, 12), s.Radius(tk.Radius["md"]), s.Background(fill), s.TextColor(theme.C("background")))
		tipEl.Draw(func(p *ui.Painter, r ui.Rect) {
			// Where the anchor is now places the arrow.
			at := anchor.Bounds()
			const half, tall = 5, 5
			x := min(max(at.X+at.W/2, r.X+tk.Radius["md"]+half), r.X+r.W-tk.Radius["md"]-half)
			var path ui.Path
			if r.Y+r.H <= at.Y+at.H/2 { // above its anchor: the arrow points down
				y := r.Y + r.H
				path.MoveTo(x-half, y-0.5).LineTo(x+half, y-0.5).LineTo(x, y+tall).Close()
			} else {
				y := r.Y
				path.MoveTo(x-half, y+0.5).LineTo(x+half, y+0.5).LineTo(x, y-tall).Close()
			}
			p.FillPath(&path, fill)
		})
		tipEl.Children(func() {
			chord := first()
			if chord == "" {
				textOf(tip, "meta").Style(s.TextAlign(s.Center))
				return
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				textOf(tip, "meta").Style(s.TextAlign(s.Center))
				ui.Row().Key("keys").Style(s.Gap(2), s.Align(s.Center)).Role(ui.RoleNone).Children(func() {
					for j, part := range ChordParts(chord) {
						ui.Row().Key("cap:"+string(rune('0'+j))).Style(s.Height(20), s.MinWidth(20), s.Padding(0, 4, 0, 4), s.Align(s.Center), s.Justify(s.Center), s.Radius(tk.Radius["sm"]), s.BorderWidth(1), s.BorderColor(theme.C("ink-faint"))).Role(ui.RoleNone).
							Children(func() {
								theme.Figures(part, "meta").Style(s.FontWeight(500)).Role(ui.RoleNone)
							})
					}
				})
			})
		})
	}
	switch d := said.(type) {
	case string:
		ui.TooltipBase(anchor, d, look)
	case func() string:
		ui.TooltipBase(anchor, d, look)
	}
	return anchor
}

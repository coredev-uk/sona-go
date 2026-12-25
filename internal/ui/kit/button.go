// Package kit is Sona's component kit (docs/ui-architecture.md, "The kit"):
// MyGo widgets and elements in Sona's look, built from the theme's tokens:
// controls, overlays, collections (track lists, cover grids, shelves), media,
// the player bar's and the queue's pieces, and the ArtLoader that feeds the
// artwork.
package kit

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ButtonVariant is a button's look (v0.2.0's shared/ui/button.tsx).
type ButtonVariant int

const (
	// Default is ink-filled: near-black on light, near-white on dark.
	Default ButtonVariant = iota
	// Ghost has no face until hovered.
	Ghost
	// Outline has a control-line border and no fill.
	Outline
	// Play is the round amber button: "where the music is".
	Play
	// Destructive is an outline in --danger, never a red fill.
	Destructive
	// Secondary is a --secondary (hover-toned) fill.
	Secondary
	// Link is ink text that underlines under the pointer, with no face.
	Link
)

// ButtonSize is a button's size; one with no label is a square.
type ButtonSize int

const (
	// SizeMD is 36 high (shadcn's default).
	SizeMD ButtonSize = iota
	// SizeSM is 32 high.
	SizeSM
	// SizeXS is 24 high with small type.
	SizeXS
	// SizeLG is 40 high (button.tsx's lg and icon-lg).
	SizeLG
)

// ButtonOpts are the options of Button. The fields marked "any" take a
// value, or a function, *ui.Signal or *ui.Memo giving it, which the button
// then follows (see controls_common.go).
type ButtonOpts struct {
	// Variant is a ButtonVariant: the look, which may change (a lead
	// button that turns to an outline once its action is done).
	Variant any
	Size    ButtonSize
	// Icon is a Lucide name (theme.Icon, a string), shown before the label.
	Icon any
	// IconAfter puts the icon after the label (the external-link mark of a
	// button that leaves the app).
	IconAfter bool
	// Pressed (a bool) makes a toggle button: it shows the active tone while
	// true and tells assistive technology its state. The caller flips it in
	// OnClick. Nil is no toggle.
	Pressed any
	// Disabled (a bool) grays the button out: it takes no click and no
	// focus, and still shows its tooltip.
	Disabled any
	// A11yLabel (a string) names an icon-only button (no label) for
	// assistive technology and tests; it is also its tooltip unless Tip
	// says another.
	A11yLabel any
	// Reason (a string) makes the button one that does not apply right now
	// while it is not empty (aria-disabled): it is unavailable to assistive
	// technology (AccessDisabled) but stays enabled, so that it keeps its
	// place in the Tab order and can say why, drawn at half strength, with
	// the reason as its description and the tooltip's second line. The
	// caller ignores its click.
	Reason any
	// Tip (a string) is the tooltip when it should differ from A11yLabel
	// ("Play" for a button named "Play OK Computer"). A button with a label
	// has none unless it is given one.
	Tip any
	// Keys ([]string, or a function giving one) are the chords the control
	// answers to (Env.KeysOf): the first is drawn in the tooltip as keycaps
	// and read in the description.
	Keys any
	// Filled (a bool) draws the icon solid, as the play glyph of the amber
	// disc and a favourite star are: only icons with a solid form (play,
	// pause, star, thumbs-down) change.
	Filled any
	// Muted (a bool) makes a ghost button's ink --ink-muted until the
	// pointer is on it (the rating buttons of a header).
	Muted any
	// Quiet keeps a pressed toggle's colours: Pressed only tells assistive
	// technology and the Filled icon says it (the Favourite star), with no
	// active fill.
	Quiet bool
	// Spin (a bool) turns the icon once a second while the button is busy
	// (a "loader-circle"); reduced motion leaves it still.
	Spin any
}

// sizing is a ButtonSize's metrics, in DIPs (button.tsx's h-9, h-8, h-6).
type sizing struct {
	height, padX, padXIcon, gap, font, icon float32
}

var sizes = [...]sizing{
	SizeMD: {height: 36, padX: 16, padXIcon: 12, gap: 8, font: 14, icon: 16},
	SizeSM: {height: 32, padX: 12, padXIcon: 10, gap: 6, font: 14, icon: 16},
	SizeXS: {height: 24, padX: 8, padXIcon: 6, gap: 4, font: 12, icon: 12},
	SizeLG: {height: 40, padX: 24, padXIcon: 16, gap: 8, font: 14, icon: 16},
}

// playGlyph is the size of the solid play glyph of a Play button at SizeLG
// (PlayButtons.tsx's size-[18px]).
const playGlyph = 18

// Button is a push button in Sona's look. Click it as MyGo's:
//
//	kit.Button("", kit.ButtonOpts{Icon: "ellipsis", Variant: kit.Ghost, Size: kit.SizeSM, A11yLabel: i18n.T("More")}).OnClick(func() {…})
//
// label is a string, or a function, signal or memo giving one. The face
// changes over 120 ms (the theme's "feedback" motion) unless motion is
// reduced; hovering and pressing are styles of it. With no label the button
// is a square showing only its icon: give it an A11yLabel. IconButton and
// PlayButton are the common cases.
func Button(label any, o ButtonOpts) ui.Element {
	sz := sizes[o.Size]
	e := ui.ButtonBase()
	labelText, labelFn := split[string](label)
	iconOnly := labelFn == nil && labelText == ""
	iconName, iconFn := split[string](o.Icon)
	hasIcon := iconFn != nil || iconName != ""
	padX := sz.padX
	if hasIcon {
		padX = sz.padXIcon
	}
	if iconOnly {
		padX = 0
	}

	variantOf, variantFn := split[ButtonVariant](o.Variant)
	toggle := o.Pressed != nil
	pressedOf, pressedFn := split[bool](o.Pressed)
	e.Style(s.Height(sz.height), s.Gap(sz.gap), s.PaddingX(padX), s.Align(s.Center), s.Justify(s.Center))
	if iconOnly {
		e.Style(s.Width(sz.height))
	}
	mutedOf, mutedFn := split[bool](o.Muted)
	switch {
	case variantFn == nil && pressedFn == nil && mutedFn == nil:
		e.Style(buttonFace(o, variantOf, pressedOf, mutedOf))
	default:
		variant, pressed, muted := getter[ButtonVariant](o.Variant), getter[bool](o.Pressed), getter[bool](o.Muted)
		e.Style(s.Dynamic(theme.Within(func() s.Attr { return buttonFace(o, variant(), pressed(), muted()) })))
	}
	theme.Fade(e, "feedback")
	keepOverlay := disableKeepingFocus(e, o.Disabled)
	if variantFn == nil && variantOf == Play {
		e.DimDisabled(false) // MyGo paints a disabled element at 50%, but for the Play disc
	}
	if toggle {
		e.Role(ui.RoleToggleButton)
		setChecked(e, o.Pressed)
	}

	a11yText, a11yFn := split[string](o.A11yLabel)
	labelGet, a11yGet := getter[string](label), getter[string](o.A11yLabel)
	name := func() string {
		if a := a11yGet(); a != "" {
			return a
		}
		return labelGet()
	}
	switch {
	case a11yFn != nil || labelFn != nil && a11yText != "":
		e.Label(name)
	case a11yText != "":
		e.Label(a11yText)
	case iconOnly && labelText != "":
		e.Label(labelText)
	}

	// The icon's colour for the symbol and the spinner, which do not take the
	// text colour around them: the face's, as it is made.
	_, _, fg, _, _ := variantColors(o, variantOf, pressedOf, mutedOf)
	e.Children(func() {
		icon := func() {
			name := iconName
			if iconFn != nil {
				name = iconFn()
			}
			filled, spin := getter[bool](o.Filled)(), getter[bool](o.Spin)()
			if name == "" {
				return
			}
			size := sz.icon
			if variantFn == nil && variantOf == Play && o.Size == SizeLG {
				size = playGlyph
			}
			if spin {
				SpinIcon(theme.Icon(name), size, fg, true)
				return
			}
			theme.Glyph(name, size, theme.GlyphOpts{Color: fg, Inherit: true, Filled: filled, SolidOnly: true})
		}
		if hasIcon && !o.IconAfter {
			buttonIcon(icon, iconFn, o)
		}
		if !iconOnly {
			t := textOf(label, "label").Style(s.FontSize(sz.font), s.SingleLine(true))
			if variantFn == nil && variantOf == Link {
				t.Style(s.GroupHover(s.Underline(true)))
			}
		}
		if hasIcon && o.IconAfter {
			buttonIcon(icon, iconFn, o)
		}
		keepOverlay()
	})
	e.Group()

	// The tooltip: Tip, or the name of an icon-only button; with a Reason,
	// the name and the reason, and the reason is the description.
	reasonText, reasonFn := split[string](o.Reason)
	tipText, tipFn := split[string](o.Tip)
	hasTip := iconOnly || tipFn != nil || tipText != ""
	hasReason := reasonFn != nil || reasonText != ""
	if !hasTip && !hasReason {
		return e
	}
	tipGet, reasonGet := getter[string](o.Tip), getter[string](o.Reason)
	tip := func() string {
		if r := reasonGet(); r != "" {
			return name() + "\n" + r
		}
		if t := tipGet(); t != "" {
			return t
		}
		if iconOnly {
			return name()
		}
		return ""
	}
	keys := keysOf(o.Keys)
	if hasReason {
		unavailable := func() bool { return reasonGet() != "" }
		e.AccessDisabled(unavailable)
		e.Style(ui.LiveOpacity(func() float32 {
			if unavailable() {
				return 0.5
			}
			return 1
		}))
		keyless := keys
		keys = func() []string {
			if unavailable() || keyless == nil {
				return nil
			}
			return keyless()
		}
	}
	// What assistive technology reads after the name: the reason, else the
	// tip ("", which stands for it), but for one the name already says ("Play"
	// of "Play OK Computer"), which would be heard twice: the name itself,
	// which MyGo leaves out as a repeat while the tip still shows.
	said := func() string {
		if r := reasonGet(); r != "" {
			return r
		}
		if t, n := tip(), name(); t != "" && strings.Contains(n, t) && (keys == nil || len(keys()) == 0) {
			return n
		}
		return ""
	}
	var tipArg, spoken any = tip, said
	if !hasReason && tipFn == nil && a11yFn == nil && labelFn == nil && keys == nil {
		tipArg, spoken = tip(), said() // all constant
	}
	var keysArg any
	if keys != nil {
		keysArg = keys
	}
	tooltipOf(e, tipArg, spoken, keysArg)
	return e
}

// disableKeepingFocus disables e as disabled says, and returns what makes a
// press on it leave the keyboard focus where it is (in the field the user
// was typing in) while it is disabled: MyGo takes the focus off whatever has
// it for a press on a control that cannot take it, unless something the press
// is on (or inside) keeps it (KeepFocus, which holds for an element's life).
// A button disabled for good keeps it itself. For one whose Disabled follows
// state, keepOverlay, called at the end of its children, makes an invisible
// layer over it that keeps the focus, present only while it is disabled, so
// that an enabled button takes the focus on a press as ever.
func disableKeepingFocus(e ui.Element, disabled any) (keepOverlay func()) {
	off, follow := split[bool](disabled)
	switch {
	case follow != nil:
		e.Disabled(follow)
		return func() {
			ui.Show(follow, func() {
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill)).Role(ui.RoleNone).AccessHidden(true).KeepFocus().OnHover(func(bool) {})
			})
		}
	case off:
		e.KeepFocus()
		e.Disabled(true)
	}
	return func() {}
}

// keysOf is a Keys option as a function, nil for none.
func keysOf(v any) func() []string {
	switch k := v.(type) {
	case nil:
		return nil
	case []string:
		return func() []string { return k }
	case func() []string:
		return k
	}
	panic("kit: Keys is a []string or a function giving one")
}

// buttonIcon makes a button's icon: once when its icon, fill and spin do not
// change, else in a region made again as they do.
func buttonIcon(icon func(), iconFn func() string, o ButtonOpts) {
	if iconFn == nil && !changing(o.Filled) && !changing(o.Spin) {
		icon()
		return
	}
	ui.Dynamic(icon)
}

// changing reports whether v, a bool option, follows state.
func changing(v any) bool {
	_, fn := split[bool](v)
	return fn != nil
}

// buttonFace is a button's look for a variant and a toggle: its fill, border
// and ink, with the hover, press and disabled states.
func buttonFace(o ButtonOpts, v ButtonVariant, pressed, muted bool) s.Attr {
	bg, border, fg, hoverBg, hoverFg := variantColors(o, v, pressed, muted)
	radius := controlsRadius("md")
	if v == Play {
		radius = controlsRadius("full")
	}
	face := []s.Attr{
		s.Radius(radius), s.Background(bg), s.TextColor(fg),
		s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)),
	}
	if border.A > 0 {
		face = append(face, s.BorderWidth(1), s.BorderColor(border))
	}
	if v == Play {
		// button.tsx keeps the disc at full opacity: --hover with faint
		// ink. Button turns MyGo's dimming of a disabled element off for
		// it (DimDisabled), so these are the colours that show, over the
		// page's ground and over a cover wash alike.
		face = append(face, s.Disabled(s.Background(theme.C("hover")), s.TextColor(theme.C("ink-faint"))))
	}
	return s.Of(face...)
}

// variantColors are a button's face: its fill, its border (transparent for
// none) and the colour of its text and icon, and the fill and ink while the
// pointer is on it, given a toggle.
func variantColors(o ButtonOpts, v ButtonVariant, pressed, muted bool) (bg, border, fg, hoverBg, hoverFg s.Color) {
	clear := s.Transparent
	c := theme.C
	switch v {
	case Ghost:
		bg, border, fg = clear, clear, c("ink")
		hoverBg = c("accent-soft")
		hoverFg = fg
		if muted && !pressed {
			fg = c("ink-muted")
		}
	case Outline:
		bg, border, fg = clear, c("control-line"), c("ink")
		hoverBg, hoverFg = c("hover"), fg
	case Play:
		bg, border, fg = c("play"), clear, c("on-play")
		hoverBg, hoverFg = c("play").Alpha(0.9), fg
	case Destructive:
		bg, border, fg = clear, c("danger-line"), c("danger")
		hoverBg, hoverFg = c("danger-wash"), fg
	case Secondary:
		bg, border, fg = c("secondary"), clear, c("secondary-foreground")
		hoverBg, hoverFg = c("secondary").Alpha(0.8), fg
	case Link:
		bg, border, fg = clear, clear, c("primary")
		hoverBg, hoverFg = bg, fg
	default:
		bg, border, fg = c("primary"), clear, c("primary-foreground")
		hoverBg, hoverFg = c("primary").Alpha(0.9), fg
	}
	if pressed && !o.Quiet {
		bg = c("active")
		hoverBg = bg
		if v == Default || v == Play {
			fg = c("ink")
			hoverFg = fg
		}
	}
	return bg, border, fg, hoverBg, hoverFg
}

// IconButton is an icon-only Button: icon is a Lucide name, label names it
// for assistive technology and is its tooltip (each a string, or a function,
// signal or memo giving one). The size is o.Size's square (SizeXS 24, SizeSM
// 32, SizeMD 36, SizeLG 40).
func IconButton(icon, label any, o ButtonOpts) ui.Element {
	o.Icon, o.A11yLabel = icon, label
	return Button("", o)
}

// PlayGlyph is the solid play triangle, size DIPs, drawn centred in a control
// (a Play disc, a hover button): the one optical rule for it. Lucide's
// triangle already sits right in its viewBox (its tip at 21 of 24, its base
// at 5): centred as it is, its box is size/24 right of the control's middle
// and its mass about as far left, so it reads centred. A nudge on top, as
// the discs once had, pushes it right: add none.
func PlayGlyph(size float32, o theme.GlyphOpts) ui.Element {
	o.Filled = true
	return theme.Glyph("play", size, o)
}

// PlayButton is the round amber disc that starts playback ("amber means
// playing"): size DIPs across with a solid play triangle, named by label
// ("Play OK Computer"; a string, or a function, signal or memo giving one).
// Click it with OnClick. The caller decides when it shows (a tile reveals it
// on hover or focus).
func PlayButton(label any, size float32) ui.Element {
	e := ui.ButtonBase().Style(s.Width(size), s.Height(size), s.Radius(controlsRadius("full")), s.Align(s.Center), s.Justify(s.Center),
		s.Background(theme.C("play")), s.TextColor(theme.C("on-play")), s.Hover(s.Background(theme.C("play").Alpha(0.9))))
	setLabel(e, label)
	theme.Fade(e, "feedback")
	e.Children(func() {
		PlayGlyph(max(size*0.45, 12), theme.GlyphOpts{Color: theme.C("on-play"), Inherit: true})
	})
	return e
}

// PlayButtonsOpts are the options of PlayButtons.
type PlayButtonsOpts struct {
	// Label is what plays, by name: the Play button reads "Play {label}".
	Label string
	// PlayLabel is the Play button's whole accessible name when what plays
	// is not a name ("Play your songs"); it wins over Label.
	PlayLabel string
	// ShuffleLabel is the Shuffle button's whole accessible name when what
	// shuffles is not a name; its visible text stays "Shuffle".
	ShuffleLabel string
	// Shuffle offers the Shuffle button; leave it off for a single item
	// (a song).
	Shuffle bool
	// Disabled (a bool) disables both.
	Disabled any
	// OnPlay and OnShuffle run when the Play and the Shuffle button are
	// clicked.
	OnPlay, OnShuffle func()
	// Ref, when set, is given the Play button (Element.Ref), for what opens
	// a view over the page from it to give the focus back on closing
	// (store.VideoView.OpenFrom).
	Ref *ui.Element
}

// PlayButtons is a collection's play control: the 40px amber Play disc
// (tooltip "Play") and, when offered, an outline Shuffle button beside it,
// built into the current parent. It returns the Play disc. Disabled, the
// disc turns --hover with faint ink. (shared/components/PlayButtons.tsx)
func PlayButtons(o PlayButtonsOpts) ui.Element {
	name := o.PlayLabel
	if name == "" {
		name = i18n.T("Play {label}", "label", o.Label)
	}
	play := Button("", ButtonOpts{
		Variant: Play, Size: SizeLG, Icon: "play", Filled: true, Disabled: o.Disabled,
		A11yLabel: name, Tip: i18n.T("Play"),
	})
	if o.Ref != nil {
		play.Ref(o.Ref)
	}
	if o.OnPlay != nil {
		play.OnClick(o.OnPlay)
	}
	if o.Shuffle {
		shuffle := Button(i18n.T("Shuffle"), ButtonOpts{
			Variant: Outline, Size: SizeSM, Icon: "shuffle", Disabled: o.Disabled, A11yLabel: o.ShuffleLabel,
		})
		if o.OnShuffle != nil {
			shuffle.OnClick(o.OnShuffle)
		}
	}
	return play
}

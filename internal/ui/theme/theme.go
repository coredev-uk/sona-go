// Package theme is Sona's look in code: the design tokens of docs/design.md
// (colours for light and dark, the type scale, radii, spacing, motion),
// their application to MyGo's theme, the Lucide icons and the interface
// font (docs/ui-architecture.md, "Theme tokens"). Pages never hard-code a
// colour or a size: theme.C("ink"), theme.Current().Type["title"].
package theme

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Mode is the appearance the user chose (config.Settings.Theme).
type Mode int

// The modes. (Dark is taken by the func Dark, so they carry the type name.)
const (
	// ModeSystem follows the desktop's light or dark appearance.
	ModeSystem Mode = iota
	ModeLight
	ModeDark
)

// FontFamily is the interface font's family name, as RegisterFonts
// registers it.
const FontFamily = "Schibsted Grotesk"

// state is everything the package keeps; main thread, but guarded so that a
// settings goroutine can set the modes.
var state struct {
	mu   sync.Mutex
	base *Document // Sona's own tokens (tokens.json)
	doc  *Document // the active theme laid over base: what frames draw from
	mode Mode

	// The themes (registry.go): the one the settings ask for and the one
	// in use, which is Sona's own when no theme has the asked-for ID.
	wantID   string
	accentID string // the accent asked for; the active theme may not offer it
	active   *Theme
	all      []*Theme // built-ins, then the user's
	user     []*Theme
	entries  []UserEntry
	lastGood map[string]*Theme // by file name
	rev      uint64            // changes with every new tokens

	// What the last frame saw: the desktop's appearance.
	systemDark bool

	// The motion flags are read for every row of a list, so they are atomic
	// and take no lock.
	reduceEffects atomic.Bool // the setting
	reduceMotion  atomic.Bool // the setting
	prefsMotion   atomic.Bool // the window's preference, as the last Apply saw it (the desktop's, or the settings' through SetMotion)

	tokens [2]*Tokens // light, dark; nil until used after a (re)load
	themes map[themeKey]*ui.Theme
}

type themeKey struct {
	dark, fixed  bool
	rev          uint64
	textScale    float32
	highContrast bool
}

func init() {
	d, err := Parse(embeddedTokens)
	if err != nil {
		panic(err) // tokens.json is part of the binary: a test keeps it valid
	}
	state.base = d
	builtinThemes = builtins(d)
	state.wantID = DefaultThemeID
	resolveLocked()
}

// strict says an unknown token or icon is a bug: it panics in tests and in
// development builds, and shows a placeholder in production.
func strict() bool { return devBuild || testing.Testing() }

// SetDocument replaces Sona's own tokens (dev builds reload tokens.json;
// tests load variants); the chosen theme stays laid over them. Frames after
// it use the new values.
func SetDocument(d *Document) {
	state.mu.Lock()
	state.base = d
	resolveLocked()
	state.mu.Unlock()
	changed()
}

// Reload reads a tokens.json from path and uses it; on an error the
// current tokens stay.
func Reload(path string) error {
	d, err := LoadFile(path)
	if err != nil {
		return err
	}
	SetDocument(d)
	return nil
}

// ReloadEmbedded goes back to the tokens built into the binary.
func ReloadEmbedded() {
	d, err := Parse(embeddedTokens)
	if err != nil {
		panic(err)
	}
	SetDocument(d)
}

// SourceFile is tokens.json's path relative to the repository root: dev
// builds watch it and call Reload.
const SourceFile = "internal/ui/theme/tokens.json"

// SetMode sets the appearance: ModeSystem follows the desktop.
func SetMode(m Mode) {
	state.mu.Lock()
	was := state.mode
	state.mode = m
	state.mu.Unlock()
	if was != m {
		changed()
	}
}

// Dark reports whether frames draw dark now: the polarity a one-variant
// theme pins, else the chosen mode, or the desktop's appearance (as the last
// Apply saw it) under ModeSystem.
func Dark() bool {
	state.mu.Lock()
	defer state.mu.Unlock()
	return darkLocked()
}

// Fixed reports the polarity frames draw in whatever the desktop's
// appearance: the one a one-variant theme pins, else the chosen light or
// dark mode. Under ModeSystem with a theme of both, fixed is false: frames
// follow the desktop.
func Fixed() (dark, fixed bool) {
	state.mu.Lock()
	defer state.mu.Unlock()
	return fixedLocked()
}

func fixedLocked() (dark, fixed bool) {
	if state.active != nil {
		if dark, pinned := state.active.pinned(); pinned {
			return dark, true
		}
	}
	switch state.mode {
	case ModeLight:
		return false, true
	case ModeDark:
		return true, true
	}
	return false, false
}

func darkLocked() bool {
	if dark, fixed := fixedLocked(); fixed {
		return dark
	}
	return state.systemDark
}

// Current returns the tokens for the current mode.
func Current() *Tokens {
	state.mu.Lock()
	defer state.mu.Unlock()
	return currentLocked()
}

func currentLocked() *Tokens {
	i := 0
	if darkLocked() {
		i = 1
	}
	if t := state.tokens[i]; t != nil {
		return t
	}
	t, err := state.doc.Tokens(i == 1)
	if err != nil {
		panic(err) // Parse resolved both modes
	}
	state.tokens[i] = t
	return t
}

// C returns a colour token of the current mode. An unknown name is a bug:
// it panics in tests and development builds, and in production is magenta
// so it shows.
func C(name string) s.Color {
	state.mu.Lock() // one lock for the scopes and the tokens: C runs thousands of times a frame
	c, ok := scopedLocked(name)
	if !ok {
		c, ok = currentLocked().Color[name]
	}
	state.mu.Unlock()
	if ok {
		return c
	}
	if strict() {
		panic(fmt.Sprintf("theme: no colour token %q", name))
	}
	return s.RGB(255, 0, 255)
}

// SetReduceEffects is the Reduce effects setting (Settings → Appearance):
// no backdrops, solid surfaces, no motion.
func SetReduceEffects(on bool) {
	if state.reduceEffects.Swap(on) != on {
		changed()
	}
}

// SetReducedMotion is the setting that keeps motion to a minimum besides
// the desktop's own preference; Reduce effects implies it.
func SetReducedMotion(on bool) {
	if state.reduceMotion.Swap(on) != on {
		changed()
	}
}

// ReduceEffects reports that surfaces are solid: no backdrops, no blur
// (v0.2.0's .reduce-effects, set by the setting).
func ReduceEffects() bool { return state.reduceEffects.Load() }

// ReducedMotion reports that nothing should move: the settings or the
// desktop's preference (as Apply last saw it).
func ReducedMotion() bool {
	return state.reduceEffects.Load() || state.reduceMotion.Load() || state.prefsMotion.Load()
}

// Look is what Sona's views are made from: the tokens in use (Rev), the
// polarity they draw in, and the effects and motion settings. Views read
// colours, type and radii as plain values when they are made (C, Current),
// so the shell makes its windows' content again when the Look changes
// (ui.DynamicOn(theme.CurrentLook, …)): a theme, accent or mode chosen, the
// desktop turning dark, a reloaded token file. Those are rare, and a view
// keeps its state in signals and stores outside that content.
type Look struct {
	Rev                         uint64
	Dark                        bool
	ReduceEffects, ReduceMotion bool
}

// lookSig is what CurrentLook's readers follow; changed wakes them. Main
// thread, as every signal.
var lookSig = ui.NewSignal[uint64](0)

// changed tells what follows CurrentLook that the look may have changed.
// Main thread, as every setter is called (the settings apply in handlers
// and posted functions); state.mu is not held.
func changed() { lookSig.Update(func(n uint64) uint64 { return n + 1 }) }

// CurrentLook is the look now, followed: a binding, memo or DynamicOn that
// reads it runs again when it changes. Main thread.
func CurrentLook() Look {
	lookSig.Get()
	state.mu.Lock()
	defer state.mu.Unlock()
	return Look{Rev: state.rev, Dark: darkLocked(), ReduceEffects: state.reduceEffects.Load(), ReduceMotion: ReducedMotion()}
}

// appearance is what Apply follows of the window: its theme's polarity
// (the desktop's, under ModeSystem) and the desktop's preferences.
type appearance struct {
	dark         bool
	reduceMotion bool
	textScale    float32
	highContrast bool
}

// Apply gives the window of the view being made Sona's ui.Themes, as
// MyGo's widgets take them: Sona's colours and type, whatever the
// desktop's own look. Call it once at the top of every window's view. It
// follows the desktop's appearance and preferences, which CurrentLook then
// reports, and gives the window new themes when the look or the
// preferences change.
func Apply() {
	c := ui.Current()
	ui.Watch(func() appearance {
		th, pr := c.Theme(), c.Preferences()
		return appearance{dark: th.Dark, reduceMotion: pr.ReduceMotion, textScale: pr.TextScale, highContrast: pr.HighContrast}
	}, func(a, _ appearance) {
		state.mu.Lock()
		_, fixed := fixedLocked()
		was := state.systemDark
		if !fixed {
			// Under a fixed mode the window's theme is Sona's choice, not
			// the desktop's: what it says is not the desktop's appearance.
			state.systemDark = a.dark
		}
		now := state.systemDark
		motion := state.prefsMotion.Swap(a.reduceMotion)
		state.mu.Unlock()
		if was != now || motion != a.reduceMotion {
			changed()
		}
	})
	// The settings that stop Sona's motion stop MyGo's own too (router
	// transitions, lists' moves, smooth scrolls): the window then moves as
	// the desktop's Reduce Motion asks.
	ui.Watch(func() bool {
		lookSig.Get()
		return state.reduceEffects.Load() || state.reduceMotion.Load()
	}, func(reduce, _ bool) {
		if reduce {
			c.SetMotion(ui.MotionReduced)
		} else {
			c.SetMotion(ui.MotionSystem)
		}
	})
	ui.Watch(func() themeKey {
		CurrentLook()
		pr := c.Preferences()
		state.mu.Lock()
		defer state.mu.Unlock()
		_, fixed := fixedLocked()
		return themeKey{dark: darkLocked(), fixed: fixed, rev: state.rev, textScale: pr.TextScale, highContrast: pr.HighContrast}
	}, func(k, _ themeKey) {
		pr := ui.Preferences{TextScale: k.textScale, HighContrast: k.highContrast}
		if k.fixed {
			t := themeFor(k.dark, pr)
			c.SetThemes(t, t)
			return
		}
		c.SetThemes(themeFor(false, pr), themeFor(true, pr))
	})
}

// themeFor is the ui.Theme of the tokens of one polarity under the
// desktop's preferences, made once per tokens.
func themeFor(dark bool, prefs ui.Preferences) *ui.Theme {
	state.mu.Lock()
	defer state.mu.Unlock()
	key := themeKey{dark: dark, rev: state.rev, textScale: prefs.TextScale, highContrast: prefs.HighContrast}
	if t := state.themes[key]; t != nil {
		return t
	}
	i := 0
	if dark {
		i = 1
	}
	if state.tokens[i] == nil {
		tk, err := state.doc.Tokens(dark)
		if err != nil {
			panic(err) // Parse resolved both modes
		}
		state.tokens[i] = tk
	}
	t := build(state.tokens[i], prefs)
	if state.themes == nil {
		state.themes = map[themeKey]*ui.Theme{}
	}
	state.themes[key] = t
	return t
}

// build maps the tokens onto a ui.Theme, which the widgets (inputs,
// selects, sliders, switches, scroll bars, tooltips, toasts) draw from.
func build(tk *Tokens, prefs ui.Preferences) *ui.Theme {
	t := ui.LightTheme()
	if tk.Dark {
		t = ui.DarkTheme()
	}
	col := func(name string) s.Color { return tk.Color[name] }
	t.Dark = tk.Dark
	t.Background = col("ground")
	t.Surface, t.SurfaceHover, t.SurfacePressed = col("hover"), col("line"), col("active")
	t.Border = col("line")
	t.Text, t.TextMuted = col("ink"), col("ink-muted")
	// Sliders, switches and the choice in Sona's play colour; the focus
	// ring in ink (docs/design.md, "Colour").
	t.Accent, t.AccentHover, t.AccentPressed = col("amber"), col("amber"), col("amber")
	t.AccentText = col("on-amber")
	t.Focus = col("ring")
	t.Danger, t.Success, t.Warning = col("danger"), col("positive"), col("amber-ink")
	t.Selection = col("selection")
	t.Scrollbar = col("scrollbar")
	t.ScrollbarStyle.Hover = col("scrollbar-hover") // the thumb while the pointer is over the bar
	// Tooltips and toasts are the theme turned over.
	t.Inverse, t.InverseText = col("ink"), col("ground")
	t.Radius = tk.Radius["md"]
	// How long the pointer rests on an anchor before its tooltip shows
	// (the "tooltip" motion token; MyGo's own default is 0.6 s).
	t.TooltipDelay = tk.Motion["tooltip"].Duration
	// For as long again after a tooltip goes, the next shows at once (MyGo
	// keeps two thirds of the delay).
	t.TooltipWarm = t.TooltipDelay
	t.Font = FontFamily
	body := tk.Type["body"]
	t.FontSize = body.Size
	// The desktop's text size and contrast, as MyGo's own widgets follow
	// them: a larger font, and under high contrast stronger borders and muted
	// text, an opaque focus ring and bolder scroll bars. The accent is left
	// zero: amber is Sona's, not the desktop's.
	t = t.WithPreferences(ui.Preferences{HighContrast: prefs.HighContrast, TextScale: prefs.TextScale})
	if prefs.HighContrast {
		// MyGo bolds the thumb at rest, not the hover colour Sona gives it.
		t.ScrollbarStyle.Hover = t.ScrollbarStyle.Hover.Alpha(1.6)
	}
	return t
}

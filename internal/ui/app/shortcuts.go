package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// A chord is a key with exact modifiers, written as v0.2.0 wrote them
// ("Ctrl+K", "Shift+ArrowRight", "Alt+1", "Space", "["). The dispatcher
// follows v0.2.0's app/shortcuts.ts: one handler for every registered
// shortcut, the user's bindings (config.Settings.Shortcuts) over the
// defaults, and for a key the first shortcut bound to it whose scope and
// When allow it takes it.
//
// What the browser's rules left to the page, MyGo's input handling does: a
// focused text input keeps the keys it types, and a focused button or
// slider keeps Enter, Space and the arrows it operates with (a shortcut
// only sees what no focused element took), so a page-scoped key never
// fires from a text field, and Space on a focused button presses it.

// chord is one parsed key chord.
type chord struct {
	mods ui.Modifiers
	key  ui.Key
}

// parseChord reads one chord (kit.ParseChord's spelling); ok is false for
// anything that is not one.
func parseChord(s string) (chord, bool) {
	mods, key, ok := kit.ParseChord(s)
	return chord{mods, key}, ok
}

// parseBinding reads a binding: chords separated by spaces, or "none" (no
// keys). ok is false when it is empty or any part is not a chord.
func parseBinding(s string) (chords []chord, ok bool) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return nil, false
	}
	if len(fields) == 1 && strings.EqualFold(fields[0], "none") {
		return nil, true
	}
	for _, f := range fields {
		c, ok := parseChord(f)
		if !ok {
			return nil, false
		}
		chords = append(chords, c)
	}
	return chords, true
}

// chordsOf is a shortcut's keys: the user's binding when it parses, else
// its defaults (a blank or invalid override keeps them).
func chordsOf(s module.Shortcut, overrides config.Shortcuts) []chord {
	if b, ok := overrides[s.ID]; ok {
		if chords, ok := parseBinding(b); ok {
			return chords
		}
	}
	var out []chord
	for _, k := range s.Keys {
		if c, ok := parseChord(k); ok {
			out = append(out, c)
		}
	}
	return out
}

// keysOf is a shortcut's keys as strings: the user's binding when it
// parses ("none" is no keys), else its defaults.
func keysOf(s module.Shortcut, overrides config.Shortcuts) []string {
	if b, ok := overrides[s.ID]; ok {
		if _, ok := parseBinding(b); ok {
			if strings.EqualFold(strings.TrimSpace(b), "none") {
				return nil
			}
			return strings.Fields(b)
		}
	}
	return s.Keys
}

// bound is a shortcut with the chords it answers to.
type bound struct {
	module.Shortcut
	chords []chord
}

// dispatcher is the window's one key handler.
type dispatcher struct {
	shortcuts []module.Shortcut
	overrides config.Shortcuts
	list      []bound
	listed    []module.BoundShortcut // what Env.Shortcuts returns, built on rebind
	chords    []chord                // distinct, in registration order
	// rev counts the rebindings and ver wakes attach, which makes the
	// window's shortcuts again for the chords now bound.
	rev uint64
	ver store.Version
	// slash is "?" where MyGo gives it no Key (GTK, AppKit): the elements
	// the dispatcher runs for observe their input with it (view), and a
	// press it saw is the chord Shift+/.
	slash kit.ShiftSlash
}

// shiftSlash is the chord "?".
var shiftSlash = chord{ui.Shift, ui.KeySlash}

func newDispatcher(list []module.Shortcut, overrides config.Shortcuts) *dispatcher {
	d := &dispatcher{shortcuts: list}
	d.slash.Do = func() { d.run(shiftSlash) }
	d.set(overrides)
	return d
}

// rebind applies the user's bindings (a settings change applies at once).
// Main thread, in a handler or a posted function.
func (d *dispatcher) rebind(overrides config.Shortcuts) {
	d.set(overrides)
	d.rev++
	d.ver.Bump()
}

func (d *dispatcher) set(overrides config.Shortcuts) {
	d.overrides = overrides
	d.list, d.chords = d.list[:0], d.chords[:0]
	d.listed = make([]module.BoundShortcut, 0, len(d.shortcuts))
	for _, s := range d.shortcuts {
		d.listed = append(d.listed, module.BoundShortcut{Shortcut: s, Keys: keysOf(s, overrides)})
		b := bound{Shortcut: s, chords: chordsOf(s, overrides)}
		d.list = append(d.list, b)
		for _, c := range b.chords {
			if !slices.Contains(d.chords, c) {
				d.chords = append(d.chords, c)
			}
		}
	}
}

// bindings is every registered shortcut with the keys it answers to now
// (Env.Shortcuts).
func (d *dispatcher) bindings() []module.BoundShortcut { return d.listed }

// revision is the count of rebindings, followed.
func (d *dispatcher) revision() uint64 {
	d.ver.Track()
	return d.rev
}

// attach makes the window's shortcuts: one for every chord bound, for as
// long as the component making them lasts, and again when a rebinding
// changes the chords. A modal layer holds the shortcuts made outside it, so
// it makes them again inside (view).
func (d *dispatcher) attach() {
	ui.DynamicOn(d.revision, func(uint64) {
		for _, ch := range d.chords {
			ui.Shortcut(ch.mods, ch.key, func() { d.run(ch) })
		}
	})
}

// run runs the first shortcut allowed for a chord that was pressed. A
// shortcut that is Unavailable takes the key too, but only says why. A "?"
// that came with no Key (kit.ShiftSlash) is Shift+/ pressed, unless a text
// field has the focus or the focused element took it. A key held down sends
// its auto-repeat on: only a shortcut with Repeat steps with it (seek,
// volume); for the others the key is taken and nothing runs, so holding
// Space does not pause and resume playback in turn.
func (d *dispatcher) run(ch chord) {
	if typesText(ch) && ui.Current().FocusTakesText() {
		return // a letter, a digit or a mark is the field's text, not a command
	}
	for i := range d.list {
		s := &d.list[i]
		if !slices.Contains(s.chords, ch) || !allowed(s.Shortcut) {
			continue
		}
		if s.Repeat || !ui.Current().ShortcutRepeated() {
			invoke(s.Shortcut)
		}
		return
	}
}

// typesText reports whether a chord is a key that types a character (a
// letter, a digit, a mark or Space, with Shift at most): where a text field
// has the focus it is the field's, and the web's guard of single-key
// shortcuts holds it back.
func typesText(ch chord) bool {
	if ch.mods&^ui.Shift != 0 {
		return false
	}
	switch ch.key {
	case ui.KeySpace, ui.KeyMinus, ui.KeyEqual, ui.KeyComma, ui.KeyPeriod, ui.KeySlash, ui.KeySemicolon, ui.KeyQuote,
		ui.KeyBracketLeft, ui.KeyBracketRight, ui.KeyBackslash, ui.KeyBackquote:
		return true
	}
	return ch.key >= ui.Key0 && ch.key <= ui.Key9 || ch.key >= ui.KeyA && ch.key <= ui.KeyZ
}

// invoke runs a shortcut that is allowed, as a key and the menu bar do
// (the palette is the same): one that is Unavailable only says why.
func invoke(s module.Shortcut) {
	if s.Unavailable != nil {
		if why := s.Unavailable(); why != "" {
			kit.Unavailable(why)
			return
		}
	}
	if s.Run != nil {
		s.Run()
	}
}

// allowed reports whether a shortcut may take a key now: its When holds.
// (A scope other than page and global names a context that When checks;
// v0.2.0's dispatcher did not match it against anything else.)
func allowed(s module.Shortcut) bool { return s.When == nil || s.When() }

// platformKeys writes a shortcut's default Ctrl chords for the platform's
// command key: on macOS (cmd is ui.Super) "Ctrl+K" is "Meta+K", because a
// focused AppKit text field takes Ctrl+B/F/P/N/H/D/A/E/K as emacs editing
// keys and a Ctrl chord would never reach the shell from one. The commands
// whose only keys are ones a menu may not own (macKeys) gain a Command chord
// after them, so the menu bar has a key equivalent to show. A user's saved
// binding is never rewritten (keysOf and chordsOf read it as written), and
// elsewhere (cmd is ui.Ctrl) the defaults stay as they are.
func platformKeys(list []module.Shortcut, cmd ui.Modifiers) []module.Shortcut {
	if cmd != ui.Super {
		return list
	}
	out := make([]module.Shortcut, len(list))
	for i, s := range list {
		out[i] = s
		extra := macKeys[s.ID]
		if len(s.Keys) == 0 && len(extra) == 0 {
			continue
		}
		out[i].Keys = make([]string, len(s.Keys), len(s.Keys)+len(extra))
		for j, k := range s.Keys {
			out[i].Keys[j] = macChord(k)
		}
		out[i].Keys = append(out[i].Keys, extra...)
	}
	return out
}

// macKeys are the macOS defaults of commands whose keys everywhere else are
// lone letters (a menu may not own those: macAccelerator). Each is a Command
// chord on a letter that no text field edits with, so the Controls and View
// menus show a key for it.
var macKeys = map[string][]string{
	"player.shuffle":     {"Meta+Alt+S"},
	"player.repeat":      {"Meta+Alt+R"},
	"player.now-playing": {"Meta+L"},
	"player.lyrics":      {"Meta+Alt+L"},
	"player.queue":       {"Meta+Alt+U"},
}

// macChord is chord with a Ctrl modifier written Meta.
func macChord(chord string) string {
	key := ""
	switch {
	case strings.HasSuffix(chord, "++"): // the plus key: "Ctrl++"
		chord, key = strings.TrimSuffix(chord, "++"), "+"
	case chord == "+":
		return chord
	default:
		i := strings.LastIndex(chord, "+")
		if i < 0 {
			return chord
		}
		chord, key = chord[:i], chord[i+1:]
	}
	mods := strings.Split(chord, "+")
	for i, m := range mods {
		if strings.EqualFold(m, "ctrl") || strings.EqualFold(m, "control") {
			mods[i] = "Meta"
		}
	}
	return strings.Join(mods, "+") + "+" + key
}

// navShortcuts is the "go to" shortcut of each sidebar link: "nav.<path>",
// Ctrl+1…9 for the primary section and Alt+1…9 for the library's, by
// position, unless the item names its own keys (v0.2.0's compose.ts).
func navShortcuts(items [3][]module.NavItem, push func(string)) []module.Shortcut {
	var out []module.Shortcut
	for section, list := range items {
		mod := ""
		switch module.NavSection(section) {
		case module.NavPrimary:
			mod = "Ctrl"
		case module.NavLibrary:
			mod = "Alt"
		}
		for i, item := range list {
			keys := item.Keys
			if keys == nil && mod != "" && i < 9 {
				keys = []string{mod + "+" + string(rune('1'+i))}
			}
			s := module.Shortcut{
				ID:    "nav." + navID(item.To),
				Label: item.Label,
				Group: "pages",
				Keys:  keys,
				Scope: "global",
				Icon:  item.Icon,
				Run:   func() { push(item.To) },
			}
			if module.NavSection(section) == module.NavLibrary {
				label := item.Label
				s.Label = func() string { return i18n.T("Library · {page}", "page", label()) }
				s.Keywords = func() string { return i18n.T("library") }
			}
			out = append(out, s)
		}
	}
	return out
}

// navID is a path as an ID: "/library/albums" is "library.albums", "/" is
// "home".
func navID(to string) string {
	id := strings.Join(strings.FieldsFunc(to, func(r rune) bool { return r == '/' }), ".")
	if id == "" {
		return "home"
	}
	return id
}

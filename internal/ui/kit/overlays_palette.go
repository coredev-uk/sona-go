package kit

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ChordParts is a chord in v0.2.0's spelling ("Ctrl+ArrowLeft") as the
// keycaps show it: ["Ctrl", "←"].
func ChordParts(chord string) []string {
	parts := strings.Split(chord, "+")
	out := make([]string, len(parts))
	for i, p := range parts {
		switch p {
		case "ArrowUp":
			out[i] = "↑"
		case "ArrowDown":
			out[i] = "↓"
		case "ArrowLeft":
			out[i] = "←"
		case "ArrowRight":
			out[i] = "→"
		case "Plus":
			out[i] = "+"
		case "Escape":
			out[i] = i18n.TC("keyboard key", "Esc")
		default:
			out[i] = keyName(p, false)
		}
	}
	return out
}

// ChordText is a chord in words for assistive technology: "Ctrl+Left Arrow".
func ChordText(chord string) string {
	parts := strings.Split(chord, "+")
	for i, p := range parts {
		switch p {
		case "ArrowUp":
			parts[i] = i18n.TC("keyboard key", "Up Arrow")
		case "ArrowDown":
			parts[i] = i18n.TC("keyboard key", "Down Arrow")
		case "ArrowLeft":
			parts[i] = i18n.TC("keyboard key", "Left Arrow")
		case "ArrowRight":
			parts[i] = i18n.TC("keyboard key", "Right Arrow")
		case ",":
			parts[i] = i18n.TC("keyboard key", "Comma")
		case ".":
			parts[i] = i18n.TC("keyboard key", "Period")
		case "/":
			parts[i] = i18n.TC("keyboard key", "Slash")
		case "?":
			parts[i] = i18n.TC("keyboard key", "Question mark")
		default:
			parts[i] = keyName(p, true)
		}
	}
	return strings.Join(parts, "+")
}

// metaIsCommand is whether Meta is the Command key (macOS), drawn ⌘ and
// spoken "Command".
var metaIsCommand = ui.Cmd == ui.Super

// keyName is the translated name of a modifier or named key; other keys are
// themselves.
func keyName(p string, spoken bool) string {
	switch p {
	case "Ctrl":
		return i18n.TC("keyboard key", "Ctrl")
	case "Alt":
		return i18n.TC("keyboard key", "Alt")
	case "Shift":
		return i18n.TC("keyboard key", "Shift")
	case "Meta":
		if metaIsCommand {
			if spoken {
				return i18n.TC("keyboard key", "Command")
			}
			return "⌘"
		}
		return i18n.TC("keyboard key", "Super")
	case "Space":
		return i18n.TC("keyboard key", "Space")
	case "Enter":
		return i18n.TC("keyboard key", "Enter")
	case "Escape":
		return i18n.TC("keyboard key", "Escape")
	case "Tab":
		return i18n.TC("keyboard key", "Tab")
	case "Backspace":
		return i18n.TC("keyboard key", "Backspace")
	case "Delete":
		return i18n.TC("keyboard key", "Delete")
	case "Insert":
		return i18n.TC("keyboard key", "Insert")
	case "Home":
		return i18n.TC("keyboard key", "Home")
	case "End":
		return i18n.TC("keyboard key", "End")
	case "PageUp":
		return i18n.TC("keyboard key", "Page Up")
	case "PageDown":
		return i18n.TC("keyboard key", "Page Down")
	case "Plus":
		return i18n.TC("keyboard key", "Plus")
	}
	return p
}

// Keycaps draws chords as keycaps side by side (a 20 DIP tall bordered cap
// per key, tabular figures). Assistive technology reads each chord once, as
// words ("Ctrl+Left Arrow"), with "or" between chords; the caps themselves
// are left out of the tree. The shortcut help and the palette share it.
func Keycaps(chords ...string) {
	spoken := make([]string, len(chords))
	for i, chord := range chords {
		spoken[i] = ChordText(chord)
	}
	radius := theme.Current().Radius["sm"]
	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.NoShrink(true)).Role(ui.RoleGroup).Label(strings.Join(spoken, " "+i18n.T("or")+" ")).Children(func() {
		for _, chord := range chords {
			ui.Row().Key("chord:"+chord).Style(style.Gap(2), style.Align(style.Center)).Role(ui.RoleNone).Children(func() {
				for j, part := range ChordParts(chord) {
					ui.Row().Key("cap:"+string(rune('0'+j))).Style(style.Height(20), style.MinWidth(20), style.Padding(0, 4, 0, 4), style.Align(style.Center), style.Justify(style.Center), style.Radius(radius), style.BorderWidth(1), style.BorderColor(theme.C("control-line"))).Role(ui.RoleNone).
						Children(func() {
							theme.Figures(part, "meta").Style(style.FontWeight(500), style.TextColor(theme.C("ink-muted"))).Role(ui.RoleNone)
						})
				}
			})
		}
	})
}

// PaletteEntry is one row of the palette.
type PaletteEntry struct {
	// Key is stable across queries (tests, the active row follows it).
	Key   string
	Label string
	// Detail is a muted second line (a library item's artist · album).
	Detail string
	// Icon is a Lucide name shown muted in a 16 DIP cell; "" for none.
	Icon string
	// Leading draws something in place of the icon (an item's cover).
	Leading func()
	// Keys are the chords shown at the end (at most two are drawn).
	Keys []string
	// Cue is the Lucide glyph on the active row that says what Enter does:
	// "chevron-right" opens, "play" plays; "" for none (a command shows its keys).
	Cue string
	Run func()
	// Alt runs on Shift+Enter; nil for none. The foot names it
	// ("Play") while the entry is active, so no key does what nothing hints at.
	Alt func()
}

// PaletteSection is a titled group of entries ("Commands", "In your
// library").
type PaletteSection struct {
	Title   string
	Entries []PaletteEntry
}

// PaletteSource gives the palette its sections for a query. The commands
// feature supplies it: with nothing typed, every available command by group;
// with a query, the ranked commands, then library items, then a search of
// Apple Music for the text. It is read in a memo of the query: what else it
// reads (a library query) it follows.
type PaletteSource func(query string) []PaletteSection

// Palette is the command palette's frame (v0.2.0's CommandPalette.tsx, UI
// only): a modal dialog 14 % from the top, 600 wide, with one search field
// that is an ARIA combobox over a grouped list. Up and Down move (and wrap),
// Enter runs the active row, Escape closes and the focus goes back where it
// was; the chosen entry runs once the dialog has closed and the focus is
// back, since it may move the focus itself. Moving the pointer onto a row makes it active.
// The zero Palette is ready; it must not be copied.
type Palette struct {
	// Chords are the palette's own keys (the shortcut that opens it): they
	// close it again. The window's shortcut handler cannot see a key while
	// the dialog is open, and on macOS the search field keeps Control+K (kill
	// the line) and the other Control letters for editing, so the field hands
	// them to the palette itself (OnTextKey).
	Chords []string

	open   *ui.Signal[bool]
	query  *ui.Signal[string]
	active *ui.Signal[string]
	c      *ui.Context
	// steered: the user moved the highlight (arrow keys or pointer) since
	// the query last changed. Until then the first entry is the active one,
	// whatever arrives above it, so Enter runs what the list shows first.
	steered bool
	// altKey: the Enter that submits the field came with Shift.
	altKey bool
	// lastQuery is the query the active entry was last chosen for.
	lastQuery string
	// flat is the entries of the open list, in order.
	flat *ui.Memo[[]PaletteEntry]
	rows map[string]ui.Element
}

func (p *Palette) init() {
	if p.open != nil {
		return
	}
	p.open = ui.NewSignal(false)
	p.query = ui.NewSignal("")
	p.active = ui.NewSignal("")
}

// IsOpen reports whether the palette shows. Followed.
func (p *Palette) IsOpen() bool { return p.open != nil && p.open.Get() }

// Open shows the palette with an empty query.
func (p *Palette) Open() {
	p.init()
	p.query.Set("")
	p.active.Set("")
	p.steered, p.lastQuery = false, ""
	p.open.Set(true)
}

// Close hides it.
func (p *Palette) Close() {
	if p.open != nil {
		p.open.Set(false)
	}
}

// Query is what is typed. Followed.
func (p *Palette) Query() string {
	if p.query == nil {
		return ""
	}
	return p.query.Get()
}

// Show makes the palette; call it once. It is a dialog while open, and runs
// a chosen entry once it has closed.
func (p *Palette) Show(src PaletteSource) {
	p.init()
	p.c = ui.Current()
	size := p.c.Size()
	DialogFunc(p.open, func() DialogOpts {
		sz := size.Peek()
		return DialogOpts{
			Title: i18n.T("Command Palette"), HideHeader: true, HideClose: true, Bare: true, Raised: true,
			MaxWidth: min(600, max(sz.Width-32, 0)), Top: sz.Height * 0.14,
			Panel: func(panel ui.Element) { panel.OnKey(p.takesKey) },
		}
	}, func() { p.body(src, size.Peek().Height) })
}

// takesKey is the dialog's key: the palette's own chord closes it wherever
// the focus is inside.
func (p *Palette) takesKey(k ui.KeyEvent) bool {
	for _, s := range p.Chords {
		if mods, key, ok := ParseChord(s); ok && mods == k.Mods && key == k.Key {
			p.open.Set(false)
			return true
		}
	}
	return false
}

// takesChord is the field's OnTextKey: the palette's own chord closes it
// even where the text field would keep the key (macOS's Control+K).
func (p *Palette) takesChord(k ui.TextKey) bool {
	p.altKey = k.Key == ui.KeyEnter && k.Mods&ui.Shift != 0
	for _, s := range p.Chords {
		if mods, key, ok := ParseChord(s); ok && mods == k.Mods && key == k.Key {
			p.open.Set(false)
			return true
		}
	}
	return false
}

// pick closes the palette and runs e once it has gone and the focus is
// back, since it may move the focus itself.
func (p *Palette) pick(e PaletteEntry) {
	p.open.Set(false)
	if e.Run != nil {
		p.c.After(0, e.Run)
	}
}

func (p *Palette) body(src PaletteSource, windowH float32) {
	sections := ui.NewMemoFunc(func() []PaletteSection { return src(p.query.Get()) }, nil)
	p.flat = ui.NewMemoFunc(func() []PaletteEntry {
		var flat []PaletteEntry
		for _, s := range sections.Get() {
			flat = append(flat, s.Entries...)
		}
		return flat
	}, nil)
	flat := p.flat
	// The active entry follows the list: the first while the user has not
	// steered since the query changed, else the one it was on while it is
	// still listed.
	type state struct {
		query string
		first string
		n     int
	}
	ui.WatchFunc(func() state {
		st := state{query: p.query.Get()}
		if f := flat.Get(); len(f) > 0 {
			st.first, st.n = f[0].Key, len(f)
		}
		return st
	}, func(st, _ state) {
		if st.query != p.lastQuery {
			p.lastQuery, p.steered = st.query, false
		}
		cur := p.active.Peek()
		listed := false
		for _, e := range flat.Peek() {
			listed = listed || e.Key == cur
		}
		if st.n > 0 && (!p.steered || !listed) && st.first != cur {
			p.active.Set(st.first)
		}
	}, func(a, b state) bool { return a == b })

	// The field.
	var field *ui.TextInputElement
	ui.Row().Key("palette:field").Style(style.Height(48), style.Width(style.Fill), style.Padding(0, 16), style.Gap(12), style.Align(style.Center)).Children(func() {
		theme.Glyph("search", 16, theme.GlyphOpts{Color: theme.C("ink-faint")}).Key("search").Style(style.NoShrink(true))
		field = ui.TextInputBase(p.query).
			Placeholder(i18n.T("Go to a page, run an action, find music in your library")).
			OnTextKey(p.takesChord)
		field.Key("palette:input").Role(ui.RoleComboBox).Style(style.Grow(1), style.MinWidth(0), style.Height(48), style.PlaceholderColor(theme.C("ink-faint")), style.TextColor(theme.C("ink")), style.FontSize(theme.Current().Type["body"].Size)).Label(i18n.T("Find a page, action or music in your library"))
		field.AutoFocus()
		step := func(d int) {
			f := flat.Peek()
			n := len(f)
			if n == 0 {
				return
			}
			at := slices.IndexFunc(f, func(e PaletteEntry) bool { return e.Key == p.active.Peek() })
			p.active.Set(f[((at+d)%n+n)%n].Key)
			p.steered = true
		}
		field.OnShortcut(0, ui.KeyDown, func() { step(1) })
		field.OnShortcut(0, ui.KeyUp, func() { step(-1) })
		field.OnSubmit(func() {
			f := flat.Peek()
			at := slices.IndexFunc(f, func(e PaletteEntry) bool { return e.Key == p.active.Peek() })
			if at < 0 {
				return
			}
			e := f[at]
			if p.altKey && e.Alt != nil {
				e.Run = e.Alt
			}
			p.altKey = false
			p.pick(e)
		})
	})
	theme.Hairline().Key("palette:sep")

	// The results.
	maxH := min(windowH*0.56, 440)
	bars := ui.NewScrollState()
	list := ui.ScrollView().Key("palette:list").TrackScroll(bars).Role(ui.RoleListBox).Label(i18n.T("Results")).Style(style.Width(style.Fill), style.MaxHeight(maxH), style.Padding(6), BarRoom(6, bars))
	list.Children(func() {
		ui.Dynamic(func() {
			rows := map[string]ui.Element{}
			for _, sec := range sections.Get() {
				ui.Column().Key("palette:g:" + sec.Title).Role(ui.RoleGroup).Label(sec.Title).Style(style.Width(style.Fill)).Children(func() {
					theme.Text(sec.Title, "meta").Style(style.TextColor(theme.C("ink-faint")), style.Padding(10, 10, 4)).Role(ui.RoleHeading)
					for _, e := range sec.Entries {
						rows[e.Key] = p.option(e)
					}
				})
			}
			p.rows = rows
			// The active row is shown in the list and named by the field, as it
			// moves and as the list is made.
			ui.Watch(p.active.Get, func(k, _ string) {
				if el, ok := rows[k]; ok {
					field.ActiveDescendant(el)
					el.ScrollIntoView(ui.ScrollIntoViewOptions{})
				}
			})
		})
	})

	// The hints.
	theme.Hairline().Key("palette:sep2")
	ui.Row().Key("palette:hints").Style(style.Height(36), style.Width(style.Fill), style.Padding(0, 16), style.Gap(16), style.Align(style.Center)).Children(func() {
		hint := func(key string, label string, chords ...string) {
			ui.Row().Key("hint:"+key).Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				Keycaps(chords...)
				theme.Text(label, "meta").Style(style.TextColor(theme.C("ink-faint")))
			})
		}
		hint("move", i18n.T("Move"), "ArrowUp", "ArrowDown")
		hint("run", i18n.T("Run"), "Enter")
		hasAlt := ui.NewMemo(func() bool {
			cur := p.active.Get()
			for _, e := range flat.Get() {
				if e.Key == cur {
					return e.Alt != nil
				}
			}
			return false
		})
		ui.Show(hasAlt.Get, func() { hint("alt", i18n.T("Play"), "Shift+Enter") })
		hint("close", i18n.T("Close"), "Escape")
	})
}

// option makes one entry: min 36 tall, radius 6, the active one on the
// active tone with an inset ring (the field keeps the focus, so the row
// carries it).
func (p *Palette) option(e PaletteEntry) ui.Element {
	key := e.Key
	active := func() bool { return p.active.Get() == key }
	row := ui.Row().Key("opt:"+e.Key).Style(style.MinHeight(36), style.Width(style.Fill), style.Padding(4, 10), style.Gap(12), style.Align(style.Center),
		style.Radius(theme.Current().Radius["md"]), style.Cursor(style.CursorPointer), style.BorderWidth(2),
		style.Background(func() style.Color {
			if active() {
				return theme.C("active")
			}
			return style.Transparent
		}),
		style.BorderColor(func() style.Color {
			if active() {
				return theme.C("ring")
			}
			return style.Transparent
		})).Role(ui.RoleOption).Label(e.Label).AccessSelected(active)
	row.OnClick(func() { p.pick(e) })
	// Only a real move over a row makes it active: a pointer resting under a
	// re-laid-out list must not take the choice from the keys.
	row.OnPointerMove(func(float32, float32) {
		p.active.Set(key)
		p.steered = true
	})
	row.Children(func() {
		switch {
		case e.Leading != nil:
			e.Leading()
		case e.Icon != "":
			ui.Row().Key("ic").Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				theme.Glyph(e.Icon, 16, theme.GlyphOpts{Color: theme.C("ink-muted")})
			})
		default:
			ui.Box().Key("ic").Style(style.Width(16), style.Height(16), style.NoShrink(true))
		}
		if e.Detail != "" {
			ui.Column().Key("txt").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				theme.Text(e.Label, "body").Style(style.TextColor(theme.C("ink")), style.SingleLine(true))
				theme.Text(e.Detail, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
			})
		} else {
			theme.Text(e.Label, "body").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		}
		if len(e.Keys) > 0 {
			Keycaps(e.Keys[:min(len(e.Keys), 2)]...)
		}
		if e.Cue != "" {
			cue := theme.Glyph(e.Cue, 16, theme.GlyphOpts{Color: theme.C("ink-muted")}).Style(style.NoShrink(true), style.Margin(0, 4, 0, 0))
			cue.Hidden(func() bool { return !active() })
		}
	})
	return row
}

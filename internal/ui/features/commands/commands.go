// Package commands is Ctrl+K and "?": the command palette over every
// registered shortcut (and, as you type, the local library and a search of
// Apple Music), and the sheet listing every shortcut by group with the keys
// it answers to now. Both are built from Env.Shortcuts, so a rebinding or a
// new module's shortcut shows up at once; only one of them is open at a
// time.
package commands

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
)

// library is what the palette asks of the search service
// (*services.SearchService).
type library interface {
	Library(ctx context.Context, term string, perKind int) (services.LibrarySearch, error)
}

// commands is the feature's state.
type commands struct {
	env *module.Env
	lib library // nil without services

	pal  kit.Palette
	help helpSheet

	// The library lookup follows the typing after a pause: rest follows the
	// trimmed query and its Text is the one it settled on and searched.
	rest *kit.Debounce
	// shown keeps the last answer while the next one loads.
	shown []kit.PaletteEntry
}

// New is the commands module.
func New(env *module.Env) module.Module {
	m := newCommands(env)
	if env.Core != nil {
		m.lib = services.Service[services.SearchService](env.Core)
	}
	return module.Module{
		ID: "commands",
		Shortcuts: []module.Shortcut{
			{
				ID:    "commands.palette",
				Label: func() string { return i18n.T("Open the command palette") },
				Group: "general", Keys: []string{"Ctrl+K"}, Scope: "global", Icon: "command", NoPalette: true,
				Run: m.togglePalette,
			},
			{
				ID:       "commands.help",
				Label:    func() string { return helpLabel(env) },
				Group:    "general",
				Keys:     []string{"?"},
				Keywords: func() string { return i18n.T("help keys bindings") },
				Icon:     "keyboard",
				Run:      m.toggleHelp,
			},
		},
		// Layer only: no LayerOpen on purpose, the palette and help render in
		// MyGo's own overlay above everything, so the layer takes no input itself.
		Slots: module.Slots{Layer: m.layer},
	}
}

func newCommands(env *module.Env) *commands {
	return &commands{env: env, help: newHelpSheet()}
}

// helpLabel is the help's command: where "?" comes by its position
// (kit.SlashByPosition) and the help answers to it, the label says which key
// that is, as on another layout it is a key labelled otherwise.
func helpLabel(env *module.Env) string {
	if kit.SlashByPosition && slices.ContainsFunc(env.KeysOf("commands.help"), kit.IsShiftSlashChord) {
		// translators: Command in the command palette, the shortcut help and Settings → Shortcuts. Its key "?" is read by its place on the keyboard: where US and UK layouts have "?". Say so as plainly as you can.
		return i18n.T("Keyboard shortcuts (? where US and UK keyboards have it)")
	}
	return i18n.T("Keyboard shortcuts")
}

// togglePalette is the palette's own chord: it opens the palette, and closes
// it again.
func (m *commands) togglePalette() {
	if m.pal.IsOpen() {
		m.pal.Close()
		return
	}
	m.help.close()
	m.shown = nil // nothing of the last search carries over
	m.pal.Open()
}

// toggleHelp is the help's own chord.
func (m *commands) toggleHelp() {
	if m.help.open.Get() {
		m.help.close()
		return
	}
	m.pal.Close()
	m.help.open.Set(true)
}

// layer is the Layer slot: both surfaces, made once.
func (m *commands) layer() {
	m.pal.Show(m.sections())
	// The palette is made now, so its query and open state can be followed.
	m.rest = kit.NewDebounce(func() string {
		if !m.pal.IsOpen() {
			return ""
		}
		return strings.TrimSpace(m.pal.Query())
	}, nil)
	// Its own chord closes it again.
	ui.Watch(func() string { return strings.Join(m.env.KeysOf("commands.palette"), " ") }, func(string, string) {
		m.pal.Chords = m.env.KeysOf("commands.palette")
	})
	m.help.show(m.env)
}

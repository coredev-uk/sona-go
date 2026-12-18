// Package miniplayer is the mini player: a small always-on-top window with
// the cover, the song, the line being sung, the transport and a seek bar,
// for keeping music in reach while the main window is out of the way
// (v0.2.0's features/miniplayer). The shell owns the window (Slots.Mini is
// its whole content); this package builds that content, the player bar's
// Mini player button (Env.PlayerControls) and the shortcut that opens it.
//
// The mini player mirrors store.Playback like the player bar and sends the
// same commands through services.PlaybackService off the main thread. It has
// no room for toasts, so a command that fails is said on the line under the
// song for a few seconds, and announced once.
package miniplayer

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// controlOrder is the Mini player button's place among the player bar's
// other modules' controls: the first after the queue button (private
// listening is 10, before the sleep timer).
const controlOrder = module.ControlsAfterQueue + 10

// desktop is what it asks of the desktop service
// (*services.DesktopService): the windows.
type desktop interface {
	ShowMainWindow()
	CloseMiniPlayer()
	ToggleMiniPlayer()
}

// mini is the feature's state.
type mini struct {
	env   *module.Env
	tr    kit.Transport
	desk  desktop
	lyr   store.LyricsSource
	now   func() time.Time
	spans lyricsync.SpanCache // the sung line's lines

	// seek is the seek bar while the user drags it: the position shown,
	// committed when the pointer lets go (made with the window's content).
	seek     *kit.SeekDrag
	announce kit.TrackAnnouncer
	// win is the window the content is made in (for what a failed command says).
	win *ui.Context
	// tick wakes the third line at the next sung line or word, and when the
	// lyrics' timing offset moves.
	tick *ui.Signal[int]
	// menus is the playing song's action menu (playing_menu.go); parts are
	// the elements of the window that show the playing item, by name.
	menus *kit.ActionMenus
	parts map[string]ui.Element
	// notice is the failed command's message on the third line ("" for
	// none), noticeID counts them and cancelNotice calls off the timer that
	// clears it.
	notice       *ui.Signal[string]
	noticeID     int
	cancelNotice func()
}

// New is the mini player's module.
func New(env *module.Env) module.Module {
	m := newMini(env)
	if env.Core != nil {
		m.tr.Svc = services.Service[services.PlaybackService](env.Core)
		m.desk = services.Service[services.DesktopService](env.Core)
		m.lyr = services.Service[services.LyricsService](env.Core)
	}
	env.PlayerControls.Add(controlOrder, m.button)
	return module.Module{
		ID: "miniplayer",
		Shortcuts: []module.Shortcut{{
			ID: "miniplayer.toggle",
			// translators: Command in the command palette and the shortcut help.
			Label:    func() string { return i18n.T("Show the mini player") },
			Group:    "view",
			Keys:     []string{"Ctrl+Shift+M"},
			Keywords: func() string { return i18n.T("compact small window") },
			Icon:     "picture-in-picture-2",
			Run:      m.toggle,
		}},
		Slots: module.Slots{Mini: m.content},
	}
}

func newMini(env *module.Env) *mini {
	m := &mini{env: env, now: time.Now, parts: map[string]ui.Element{}, notice: ui.NewSignal(""), tick: ui.NewSignal(0)}
	m.tr = kit.Transport{Play: env.Play, Fail: m.failed}
	return m
}

// button is the player bar's Mini player button, among its controls.
func (m *mini) button() {
	kit.Button("", kit.ButtonOpts{
		Variant: kit.Ghost, Size: kit.SizeSM, Icon: "picture-in-picture-2", A11yLabel: i18n.T("Mini player"), Keys: m.env.KeysOf("miniplayer.toggle"),
	}).Key("mini").OnClick(m.toggle)
}

// toggle opens the mini player in place of the main window, or returns from
// it.
func (m *mini) toggle() { go m.desk.ToggleMiniPlayer() }

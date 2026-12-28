package player

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// nowPlayingState is Now Playing's and the full-screen lyrics' own state (the
// panels' shared state, which the bar and the queue read too, is view.go's).
// The zero value works. Main thread only.
type nowPlayingState struct {
	// prefs are the Translation and Pronunciation choices (the settings', set
	// up on first use unless prefsInit says a test did).
	prefs     lyricsPrefs
	prefsInit bool
	// lyrics and motion stand in for the services (a test's); nil: the core's.
	lyrics store.LyricsSource
	motion motionSource

	// sheet is the lyrics pane's sheet and stage the full-screen one; each
	// belongs to a song and starts again with the next.
	sheet *lyricsSheet
	stage *stage

	// roomFull: full-screen lyrics put the window in full screen, so leaving
	// takes it out again.
	roomFull, roomEntered bool

	// queueView builds Up next's body: the queue list, then its foot strip (the
	// summary, which calls leave when the user leaves the view, and the queue
	// tools). The queue code sets it; nil (no queue panel) leaves the pane empty.
	queueView func(leave func())
	// rating builds Favourite and Suggest Less for the playing song; nil: none.
	rating func(cur *services.QueueItem)

	// layout is how the view is laid out in its box (made as it opens).
	layout *ui.Signal[nowPlayingLayout]
	// focusFirst: the view has just opened and the focus goes to its first
	// stop (the shown pane's tab, Close, or Full screen when coming back).
	focusFirst bool
	// root is the view's box (Now Playing), closeBtn, roomToggle, roomExit
	// and tabs the controls the focus goes to.
	root, closeBtn, roomToggle, roomExit ui.Element
	tabs                                 [2]ui.Element
	// timingSong and timingWords: the timing words last announced for the
	// song (timingSaid: set).
	timingSong, timingWords string
	timingSaid              bool
}

// nowPlayingLayout is how the view is laid out in its box.
type nowPlayingLayout struct {
	stacked bool
	cover   float32
}

// prefsFor returns the lyrics view's choices, set up on first use.
func (p *player) prefsFor() *lyricsPrefs {
	if !p.np.prefsInit {
		p.np.prefsInit = true
		p.np.prefs.read, p.np.prefs.write = p.settingsPrefs()
	}
	return &p.np.prefs
}

// overlay is the Now Playing view for the shell's Overlay slot: open while it
// is the shown panel (full-screen lyrics are the Layer's).
func (p *player) overlaySlot() *module.Overlay {
	return &module.Overlay{
		Open:  func() bool { return p.ui.overlay.Get() == overlayNowPlaying },
		Build: p.nowPlaying,
		Close: func() { p.ui.closeOverlay() },
	}
}

// toggleLyrics is the bar's Lyrics button and the L key: Now Playing opens on
// Lyrics, or closes when Lyrics is already showing.
func (p *player) toggleLyrics() {
	if p.ui.overlay.Peek() == overlayNowPlaying && p.ui.pane.Peek() == paneLyrics {
		p.ui.closeOverlay()
		return
	}
	if p.env.Play.State().Current != nil {
		p.ui.openNowPlaying(paneLyrics)
	}
}

// toggleNowPlaying is the N key: Now Playing opens on its last pane, or
// closes.
func (p *player) toggleNowPlaying() {
	if p.ui.overlay.Peek() == overlayNowPlaying {
		p.ui.closeOverlay()
		return
	}
	if p.env.Play.State().Current != nil {
		p.ui.openNowPlaying("")
	}
}

// toggleVideo is the V key: the music video view, or hides it (the bar's
// button opens it from itself, so the focus returns to it).
func (p *player) toggleVideo() { p.env.Video.Toggle() }

// toggleRoom is Shift+L: full-screen lyrics, or back out of them.
func (p *player) toggleRoom() {
	if p.ui.overlay.Peek() == overlayRoom {
		p.ui.closeOverlay()
		return
	}
	p.ui.openRoom()
}

// videoPlaying reports a music video as the playing item (followed).
func (p *player) videoPlaying() bool {
	cur := p.curM.Get()
	return cur != nil && cur.Video
}

// lyricsShown reports lyrics on screen: Now Playing's lyrics pane or
// full-screen lyrics, for a song that has some.
func (p *player) lyricsShown() bool {
	if lyricsync.SongID(p.curM.Get()) == "" {
		return false
	}
	switch p.ui.overlay.Get() {
	case overlayRoom:
		return true
	case overlayNowPlaying:
		return p.ui.pane.Get() == paneLyrics
	}
	return false
}

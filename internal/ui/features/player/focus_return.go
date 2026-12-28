package player

import "github.com/egoist/mygo/ui"

// opened runs open with the bar control el as the one opening a panel, so
// closing the panel returns the focus to it (v0.2.0's useReturnFocus): the
// cover, or Lyrics. Only when the focus was inside the view as it closes
// (someone who went on to a sidebar link keeps it there); a view a key
// opened has no opener, and a control that is not built (the cover with
// nothing playing is disabled, Lyrics gives way to Show video) is not asked.
//
// Full-screen lyrics close into Now Playing, which puts the focus on its Full
// screen button (view.fromRoom); the queue beside the page returns its own
// (queueAside); the video view's opener is the video view's (store.VideoView).
func (p *player) opened(el ui.Element, open func()) {
	p.ui.opening = el
	open()
	p.ui.opening = ui.Element{}
}

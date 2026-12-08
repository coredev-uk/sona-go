package player

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// queueAside is the queue beside the page (QueuePanel): 320 wide on the
// ground with a line at its left, a 48 high header (the heading, the queue's
// tools and Close) over the running order (queueList: Now playing, Next, then
// AutoPlay's or the station's part). It is the shell's Aside slot and builds
// nothing while the queue is closed or Now Playing covers the page. Escape
// anywhere in it closes it, back on the bar's queue toggle. The whole panel
// is the queue's drop target.
func (p *player) queueAside() {
	shown := func() bool { return p.ui.queueOpen.Get() && p.ui.overlay.Get() == overlayNone }
	ui.Show(shown, func() { p.queuePanel() })
}

// closeQueue closes the panel beside the page; the focus goes back to the
// bar's Queue button when it was inside.
func (p *player) closeQueue() {
	back := p.queue.focusIn != nil && p.queue.focusIn()
	p.ui.queueOpen.Set(false)
	if back {
		p.queue.toggle.Focus()
	}
}

// queuePanel is the panel, made while it shows.
func (p *player) queuePanel() {
	aside := ui.Row().Key("queue-aside").Style(s.Width(320), s.Height(s.Fill), s.NoShrink(true), s.Background(theme.C("ground"))).
		// A group, not a region: Orca reads a group's text on entry ("Queue
		// 2 songs after this one") and nothing on entering a region.
		Role(ui.RoleGroup).Label(i18n.T("Queue"))
	p.queue.over = kit.DropOn(aside, queueDropID, p.queueTarget(p.queue.lists[0]))
	p.queue.focusIn = aside.FocusWithin
	ui.OnCleanup(func() {
		p.queue.focusIn, p.queue.over = nil, nil
		if p.queue.menu.IsOpen() {
			p.queue.menu.Close()
		}
	})
	aside.Children(func() {
		ui.Box().Key("edge").Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(theme.C("line")))
		ui.Column().Key("panel").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.Row().Key("header").Style(s.Height(48), s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(0, 8, 0, 16)).Children(func() {
				label(i18n.T("Queue"), "heading").Key("heading").Style(s.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
				ui.Row().Key("actions").Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					p.queueTools()
					kit.IconButton("x", i18n.T("Close queue"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("close").OnClick(p.closeQueue)
				})
			})
			p.queueList(false)
		})
	})
	aside.OnShortcut(0, ui.KeyEscape, p.closeQueue)
}

package player

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// queueTools is the queue's own controls (QueueTools): Clear, while the user
// has songs queued, and the AutoPlay toggle.
func (p *player) queueTools() {
	ui.Row().Key("queue-tools").Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		ui.Show(func() bool { return p.queueNow().parts.mine > 0 }, func() {
			kit.Button(i18n.T("Clear"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("clear").OnClick(p.clearQueue)
		})
		p.autoPlayToggle()
	})
}

// clearQueue empties the user's part of the queue.
func (p *player) clearQueue() {
	p.run(func() string { return i18n.T("Couldn't clear the queue") }, func(context.Context) error {
		p.svc.Clear()
		return nil
	})
}

// autoPlayToggle is the AutoPlay button: pressed while it is on (a dot
// under the glyph), dimmed when it doesn't apply to what plays (a live
// station never ends), where its tip says why and a click does nothing.
func (p *player) autoPlayToggle() {
	reason := func() string { return unavailable(p.state(), ctlAutoPlay) }
	on := func() bool { return p.state().AutoPlay && reason() == "" }
	tip := func() string {
		switch {
		case reason() != "":
			return reason()
		case p.state().AutoPlay:
			return i18n.T("AutoPlay on: similar music plays when the queue ends")
		}
		return i18n.T("AutoPlay off")
	}
	ui.Box().Key("autoplay-box").Style(style.Width(32), style.Height(32), style.NoShrink(true)).Children(func() {
		kit.Button("", kit.ButtonOpts{
			Variant: kit.Ghost, Size: kit.SizeSM, Icon: "infinity", Pressed: on, Quiet: true, Muted: true,
			A11yLabel: i18n.T("AutoPlay"), Tip: tip, Reason: reason,
		}).Key("autoplay").Style(style.Opacity(func() float32 { // v0.2.0's opacity-40
			if reason() != "" {
				return 0.4
			}
			return 1
		})).OnClick(func() {
			if reason() != "" {
				return
			}
			next := !p.state().AutoPlay
			p.env.Play.Patch(func(s *services.PlaybackState) { s.AutoPlay = next })
			p.run(func() string { return i18n.T("Couldn't change AutoPlay") }, func(context.Context) error { return p.svc.SetAutoPlay(next) })
		})
		ui.Show(on, func() {
			ui.Box().Key("dot").Style(style.Position(style.Absolute), style.Left(14), style.Top(26), style.Radius(2), style.Background(theme.C("ink")), style.Width(4), style.Height(4)).IgnoreInput(true)
		})
	})
}

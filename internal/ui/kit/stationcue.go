package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// StationOn is true for a station with no page that the queue is on, playing
// or paused.
func StationOn(it services.Item, ctx ItemsCtx) bool {
	cur := ctx.current()
	return it.Station != nil && cur != nil && cur.ID == it.Station.ID && PlaysWhenOpened(it, ctx.Players)
}

// StationPlaying is true for a station with no page that is playing now: its
// one control reads "Pause" and a press pauses it.
func StationPlaying(it services.Item, ctx ItemsCtx) bool {
	return ctx.playing() && StationOn(it, ctx)
}

// StationLabel is the accessible name of the one control of a station with no
// page: its text, then what a press does ("Play", "Pause").
func StationLabel(it services.Item, ctx ItemsCtx) string {
	return it.Name + " " + StationAction(StationPlaying(it, ctx))
}

// StationAction is the word a station's control ends its name with.
func StationAction(playing bool) string {
	if playing {
		return i18n.T("Pause")
	}
	return i18n.T("Play")
}

// StationCue is the mark of the one control of a station with no page: the
// play triangle (the pause bars while it plays), 16 DIPs, shown on hover or
// focus. It takes no input; the control it sits in is named by StationLabel.
// playing and show are a bool, or a function, signal or memo of one (the cue
// follows them): the opener's hover and focus change while it shows.
func StationCue(playing, show any) ui.Element {
	playingNow, showNow := getter[bool](playing), getter[bool](show)
	opacity := func() float32 {
		if showNow() {
			return 1
		}
		return 0
	}
	attrs := []s.Attr{s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.TextColor(theme.C("ink-muted")), s.Opacity(opacity)}
	if !theme.ReducedMotion() {
		m := theme.Current().Motion["press"]
		attrs = append(attrs, ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: m.Duration, Ease: m.Ease}}))
	}
	return ui.Row().Key("cue").Style(attrs...).IgnoreInput(true).Role(ui.RoleNone).Children(func() {
		keptDynamic(func() {
			icon := "play"
			if playingNow() {
				icon = "pause"
			}
			theme.Glyph(icon, 16, theme.GlyphOpts{Color: theme.C("ink-muted"), Inherit: true, Filled: true})
		})
	})
}

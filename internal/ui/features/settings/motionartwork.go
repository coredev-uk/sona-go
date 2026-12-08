package settings

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// motionArtwork is the Motion artwork row (MotionArtworkRows.tsx): Apple's
// looping covers. It is forced off, and disabled, while Reduce effects is
// on; without the power state it can't pause on battery, so it doesn't say
// it does, and neither does it once Keep motion on battery is on.
func (s *settings) motionArtwork(st func() config.Settings, off func() bool) {
	desc := func() string {
		d := st()
		// Without the power state, motion artwork can't pause on battery.
		caps := s.caps()
		followsBattery := (!caps.HasData || caps.Data.PowerState) && !d.MotionArtwork.KeepOnBattery
		switch {
		case d.ReduceEffects:
			return i18n.T("Off while Reduce effects is on.")
		case followsBattery:
			return i18n.T("Plays the looping covers some albums and playlists have, in their headers and in Now Playing. Paused on battery power.")
		}
		return i18n.T("Plays the looping covers some albums and playlists have, in their headers and in Now Playing.")
	}
	s.switchRow(rowOpts{ID: "motion-artwork", Title: i18n.T("Motion artwork"), Desc: desc},
		func() bool { d := st(); return d.MotionArtwork.Enabled && !d.ReduceEffects },
		func() bool { return off() || st().ReduceEffects }, func(on bool) {
			s.save(func(n *config.Settings) { n.MotionArtwork.Enabled = on })
		})
}

// keepMotionOnBattery is the Keep motion on battery row: motion artwork and
// the ambient motion of the washes (kit.MotionPolicy.Ambient) stop on battery
// power unless it is on. It is there only where the platform reports the
// power state: without it nothing ever pauses, so there is nothing to keep.
// Like Motion artwork it is off, and disabled, while Reduce effects is on.
func (s *settings) keepMotionOnBattery(st func() config.Settings, off func() bool) {
	ui.Show(func() bool { caps := s.caps(); return caps.HasData && caps.Data.PowerState }, func() {
		desc := func() string {
			if st().ReduceEffects {
				return i18n.T("Off while Reduce effects is on.")
			}
			return i18n.T("Keeps motion artwork and the moving backgrounds, like the one behind Full-Screen Lyrics, going on battery power. Uses more battery.")
		}
		s.switchRow(rowOpts{ID: "motion-on-battery", Title: i18n.T("Keep motion on battery"), Desc: desc},
			func() bool { d := st(); return d.MotionArtwork.KeepOnBattery && !d.ReduceEffects },
			func() bool { return off() || st().ReduceEffects }, func(on bool) {
				s.save(func(n *config.Settings) { n.MotionArtwork.KeepOnBattery = on })
			})
	})
}

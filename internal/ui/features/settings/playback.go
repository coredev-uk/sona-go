package settings

import (
	"slices"
	"strconv"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
)

var idleChoices = []int{5, 10, 15, 30, 60}

// playback is Settings → Playback (Playback.tsx): Widevine's state first,
// then Sound, Listening, Lyrics and Advanced. Rows for what this
// platform's playback can't do say so in their place; without any
// playback one line says so and the lyrics stay. The volume is the player
// bar's, never a row here.
func (s *settings) playback() {
	s.section(5, func(caps services.Capabilities) {
		st := s.st
		pb := caps.Playback
		if !pb.Available {
			s.stack(func() {
				s.bare(func() {
					s.unavailableRow("playback", i18n.T("Playback isn't available on this platform yet"),
						i18n.T("Browsing Apple Music and your library works as usual."))
				})
				s.lyricsGroup(st)
			})
			return
		}
		cdm := pb.Engine == "cdm"
		s.stack(func() {
			if cdm {
				s.bare(func() { s.cdmRow() })
			}
			s.group("playback-sound", i18n.T("Sound"), "", func() {
				s.qualityRow(st)
				s.audioRows(st, caps)
				s.crossfadeRows(st, caps)
			})
			s.group("playback-listening", i18n.T("Listening"), "", func() {
				if pb.PrivateListening {
					s.privateRow()
				} else {
					// translators: Apple Music's own name for the mode: plays aren't reported to Apple, so they don't shape recommendations or Replay.
					// translators: Setting name. No Apple Music web string; Apple's apps offer the inverse, 'Use Listening History'.
					// translators: Switch name. No Apple Music web string; Apple's apps offer the inverse, 'Use Listening History'.
					s.unavailableRow("private-listening", i18n.T("Private listening"),
						i18n.T("This platform's player reports plays to Apple itself, so Sona can't hold them back."))
				}
				s.queueRow(st)
			})
			s.lyricsGroup(st)
			if cdm {
				s.group("playback-advanced", i18n.T("Advanced"), "", func() { s.idleRow(st) })
			}
		})
	})
}

// idleRow is Free memory when idle: how long the playback host stays
// alive with nothing queued.
func (s *settings) idleRow(st func() config.Settings) {
	items := func() []kit.SelectItem {
		choices := slices.Clone(idleChoices)
		if now := st().EngineIdleMinutes; !slices.Contains(choices, now) {
			choices = append(choices, now)
			slices.Sort(choices)
		}
		items := make([]kit.SelectItem, len(choices))
		for i, m := range choices {
			items[i] = kit.SelectOption(strconv.Itoa(m), i18n.T("After {m, plural, one {# minute} other {# minutes}}", "m", m))
		}
		return items
	}
	s.selectRow(rowOpts{
		ID:    "idle",
		Title: i18n.T("Free memory when idle"),
		Desc:  i18n.T("With nothing queued, Sona stops its playback host (Widevine and the audio pipeline) after this long. The next song then takes a few seconds longer to start. Applies the next time the host starts."),
	}, func() string { return strconv.Itoa(st().EngineIdleMinutes) }, items, false, func(v string) {
		n, _ := strconv.Atoi(v)
		s.save(func(x *config.Settings) { x.EngineIdleMinutes = n })
	})
}

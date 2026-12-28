package player

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
)

// describeOffset is the offset in words: "0.5 s earlier", "1 s later", ""
// when there is none (lyrics.ts describeOffset, one decimal at most).
func describeOffset(offsetMs int64) string {
	if offsetMs == 0 {
		return ""
	}
	s := i18n.FormatNumber(math.Round(math.Abs(float64(offsetMs))/100) / 10)
	if offsetMs < 0 {
		return i18n.T("{s} s earlier", "s", s)
	}
	return i18n.T("{s} s later", "s", s)
}

// lyricsOffset follows the timing offset of songID (ms), which the session
// keeps and any window may change: make it where it is read; call the result
// in a binding.
func (p *player) lyricsOffset(songID string) func() int64 {
	c := ui.Current()
	ver := ui.NewSignal(0)
	stop := lyricsync.Session().OnChange(func() { c.Post(func() { ver.Set(ver.Peek() + 1) }) })
	ui.OnCleanup(stop)
	return func() int64 {
		ver.Get()
		return lyricsync.Session().Get(songID)
	}
}

// lyricsTiming is the timing nudge of one song (LyricsTiming.tsx): earlier
// and later by half a second, and the offset in words between them (pressing
// it puts the lyrics back on Apple's timing). Kept per song for the session.
func (p *player) lyricsTiming(songID string) {
	c := ui.Current()
	offset := p.lyricsOffset(songID)
	words := func() string { return describeOffset(offset()) }
	step := i18n.FormatNumber(float64(lyricsync.OffsetStepMs) / 1000)
	text := func() string {
		if w := words(); w != "" {
			return i18n.T("Lyrics {words}", "words", w)
		}
		return i18n.T("Lyrics on time")
	}
	// Said when it changes (not when the song's own is first shown), so a
	// nudge from the keyboard is heard whoever has the focus. The button is
	// not a status: that would read it again as its label changes, and on
	// every song whose offset differs from the last one's, and would no
	// longer be a button.
	ui.Watch(text, func(now, _ string) {
		if np := &p.np; np.timingSaid && np.timingSong == songID && np.timingWords != now {
			c.Announce(now)
		}
		p.np.timingSong, p.np.timingWords, p.np.timingSaid = songID, now, true
	})
	ui.Row().Key("lyrics-timing").Style(style.Align(style.Center)).Role(ui.RoleGroup).Label(i18n.T("Lyrics timing")).Children(func() {
		earlier := i18n.T("Show lyrics {step} s earlier", "step", step)
		kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Icon: "minus", Muted: true, A11yLabel: earlier, Keys: p.keysOf("player.lyrics-earlier")}).Key("earlier").
			OnClick(func() { lyricsync.Session().Nudge(songID, -1) })
		kit.Button(text, kit.ButtonOpts{
			Variant: kit.Ghost, Size: kit.SizeXS, Muted: true, Disabled: func() bool { return words() == "" },
			Tip: func() string {
				if words() == "" {
					return ""
				}
				return i18n.T("Back to the original timing")
			}, Keys: p.keysOf("player.lyrics-reset"),
		}).Key("offset").Style(style.MinWidth(120)).
			OnClick(func() { lyricsync.Session().Reset(songID) })
		later := i18n.T("Show lyrics {step} s later", "step", step)
		kit.Button("", kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Icon: "plus", Muted: true, A11yLabel: later, Keys: p.keysOf("player.lyrics-later")}).Key("later").
			OnClick(func() { lyricsync.Session().Nudge(songID, 1) })
	})
}

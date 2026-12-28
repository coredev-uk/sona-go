package onboarding

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// playbackStep is Playback: Widevine first, then the sound (quality as two
// cards, Sound Check, crossfade) and private listening, each only where the
// platform's playback can do it. Settings → Playback has these and more
// (PlaybackStep.tsx).
func (o *onboarding) playbackStep() {
	settings, caps := o.settingsQ(), o.capsQ()
	priv := o.privateQ()
	phase := phaseOf(settings, caps)
	ui.Column().Key("playback").Style(style.Width(style.Fill), style.Gap(20)).Children(func() {
		o.widevineBlock()
		ui.DynamicOn(phase.Get, func(k phaseKey) {
			switch {
			case k.phase == phaseFailed:
				o.settingsError(settings)
			case k.phase == phaseLoading:
				loading(256)
			case caps.Peek().Data.Playback.Available:
				o.soundControls(caps.Peek().Data.Playback, settings, priv)
			}
		})
	})
}

// settingsError is ErrorBlock "Couldn't read Sona's settings" with its retry.
func (o *onboarding) settingsError(r *ui.Memo[store.Result[config.Settings]]) {
	kit.ErrorBlock(i18n.T("Couldn't read Sona's settings"), func() error { return r.Get().Err }, kit.ErrorBlockOpts{
		OnRetry:  func() { o.env.Queries.Invalidate(store.KeySettings) },
		Retrying: func() bool { return r.Get().Fetching },
	})
}

func (o *onboarding) soundControls(pb services.PlaybackCapabilities, settings *ui.Memo[store.Result[config.Settings]], priv *ui.Memo[store.Result[services.PrivateState]]) {
	cfg := func() config.Settings { return settings.Get().Data }
	forced := func() bool { r := priv.Get(); return r.HasData && store.PrivateForced(r.Data) }
	privateHint := func() string {
		switch r := priv.Get(); {
		case forced():
			return i18n.T("On because Sona was started with SONA_PRIVATE=1.")
		case r.HasData && r.Data.Source == "development":
			return i18n.T("On in development builds; switching it here lasts until Sona quits.")
		}
		return i18n.T("Plays stay out of your Apple Music history and recommendations, and aren't scrobbled.")
	}

	stepGroup("quality", i18n.T("Audio Quality"), func() {
		choiceCards("quality", i18n.T("Audio Quality"), func() string { return strconv.Itoa(cfg().AudioQuality) }, []choice{
			{value: "256", label: i18n.T("High quality"), hint: i18n.T("AAC at 256 kbps")},
			{value: "64", label: i18n.T("Data saver"), hint: i18n.T("AAC at 64 kbps, for metered connections")},
		}, no, func(v string) {
			kbps, _ := strconv.Atoi(v)
			o.save(func(s *config.Settings) { s.AudioQuality = kbps })
		})
	})

	var rows []listRow
	if pb.SoundCheck {
		rows = append(rows, listRow{build: func() {
			switchRow("sound-check", i18n.T("Sound Check"), i18n.T("Plays every song at about the same loudness."),
				func() bool { return cfg().Audio.SoundCheck }, no, func(on bool) {
					o.save(func(s *config.Settings) { s.Audio.SoundCheck = on })
				}, nil)
		}})
	}
	if pb.Spatial {
		rows = append(rows, listRow{build: func() {
			switchRow("spatial-audio", i18n.T("Spatial Audio"), i18n.T("Plays Apple's mix of songs made in Dolby Atmos, where Apple offers one."),
				func() bool { return cfg().Audio.SpatialAudio }, no, func(on bool) {
					o.save(func(s *config.Settings) { s.Audio.SpatialAudio = on })
				}, nil)
		}})
	}
	if pb.Crossfade {
		rows = append(rows, listRow{build: func() {
			switchRow("crossfade", i18n.T("Crossfade"), i18n.T("Fades each song into the next. Songs of one album still play without a gap."),
				func() bool { return cfg().Crossfade.Enabled }, no, func(on bool) {
					o.save(func(s *config.Settings) { s.Crossfade.Enabled = on })
				}, func() {
					ui.Show(func() bool { return cfg().Crossfade.Enabled }, func() { o.crossfadeLength(cfg) })
				})
		}})
	}
	if pb.PrivateListening {
		rows = append(rows, listRow{build: func() {
			switchRow("private", i18n.T("Private listening"), privateHint,
				func() bool { r := priv.Get(); return r.HasData && r.Data.On },
				func() bool { return !priv.Get().HasData || forced() }, func(on bool) {
					kit.SetPrivate(o.env.Queries, o.env.Core, on)
				}, nil)
		}})
	}
	list("sound", rows)
}

// crossfadeLength is crossfade's length under its switch while it is on;
// saved when the thumb is let go (CrossfadeLength).
func (o *onboarding) crossfadeLength(cfg func() config.Settings) {
	seconds := ui.NewSignal(0.0)
	// While the thumb is held the value is the thumb's: a setting arriving
	// meanwhile does not move it.
	held := false
	ui.WatchFunc(func() float64 { return float64(cfg().Crossfade.Seconds) }, func(v, _ float64) {
		if !held {
			seconds.Set(v)
		}
	}, nil)
	ui.Row().Key("fade").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Margin(8, 0, 0, 0)).Children(func() {
		theme.Text(i18n.T("Length"), "sub").Style(style.TextColor(theme.C("ink-muted")))
		sl := kit.Slider(seconds, float64(config.MinCrossfadeSeconds), float64(config.MaxCrossfadeSeconds), kit.SliderOpts{
			A11yLabel: i18n.T("Length"),
			ValueText: func() string {
				return i18n.T("{seconds, plural, one {# second} other {# seconds}}", "seconds", int(seconds.Get()))
			},
			Step:  1,
			Range: theme.C("ink-muted"),
			Width: 224,
		}).Key("length")
		sl.OnChange(func() { held = true })
		kit.SliderCommitted(sl, func() {
			held = false
			if n := int(seconds.Peek()); n != cfg().Crossfade.Seconds {
				o.save(func(s *config.Settings) { s.Crossfade.Seconds = n })
			}
		})
		theme.Text(func() string { return i18n.T("{seconds} s", "seconds", int(seconds.Get())) }, "meta").Style(style.TextColor(theme.C("ink-muted")), style.Width(36))
	})
}

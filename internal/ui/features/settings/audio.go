package settings

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// systemDefault is the select value standing for "follow the system".
const systemDefault = "system-default"

var keyOutputs = store.Key{"audio", "outputs"}

// outputDevices lists the output devices (AudioService.OutputDevices); tests
// override it (seam:outputs).
func (s *settings) outputDevices() ([]services.OutputDevice, error) {
	if f := *stateOf[func() ([]services.OutputDevice, error)](s, "seam:outputs"); f != nil {
		return f()
	}
	return services.Service[services.AudioService](s.env.Core).OutputDevices()
}

// hasRoute reports whether a page exists; tests override it
// (seam:hasRoute). The Env hook (HasRoute) replaces this once it is merged.
func (s *settings) hasRoute(path string) bool {
	if f := *stateOf[func(string) bool](s, "seam:hasRoute"); f != nil {
		return f(path)
	}
	return s.env.Routed(path)
}

// focusState remembers whether the output select had the focus, to refetch
// the list when it gets it.
type outputState struct {
	focused bool
	blurred bool // the window lost the keyboard focus: coming back refetches the devices
}

// outputRow is the Output select: system default, then each device; the
// list is refetched when the select is used and when the window
// gets the keyboard focus back (a device plugged in meanwhile).
func (s *settings) outputRow(c *ui.Context, st config.Settings) {
	title := i18n.T("Output")
	r := store.Use(s.env.Queries, keyOutputs, func(context.Context) ([]services.OutputDevice, error) {
		return s.outputDevices()
	})
	list := r.Data
	chosen := st.Audio.OutputDevice
	var fallback *services.OutputDevice
	missing := chosen != ""
	for i := range list {
		if list[i].Default && fallback == nil {
			fallback = &list[i]
		}
		if list[i].Name == chosen {
			missing = false
		}
	}
	desc := i18n.T("Where Sona plays. Switching moves the music that's playing without a pause.")
	if missing {
		desc = i18n.T("The output Sona was set to isn't connected; it plays to the system default until it's back.")
	}
	def := i18n.T("System default")
	if fallback != nil {
		def = i18n.T("System default · {fallbackName}", "fallbackName", fallback.Description)
	}
	items := []kit.SelectItem{kit.SelectOption(systemDefault, def)}
	for _, d := range list {
		items = append(items, kit.SelectOption(d.Name, d.Description))
	}
	if missing {
		items = append(items, kit.SelectItem{Value: chosen, Label: i18n.T("{chosen} · not connected", "chosen", chosen), Disabled: true})
	}
	value := chosen
	if value == "" {
		value = systemDefault
	}
	os := stateOf[outputState](s, "output")
	if win := s.env.Window; win != nil {
		if !win.Focused() {
			os.blurred = true
		} else if os.blurred {
			os.blurred = false
			s.env.Queries.Invalidate(keyOutputs)
		}
	}
	s.row(c, rowOpts{ID: "output", Title: title, Desc: desc, Labels: true}, func() ui.Element {
		v := value
		sel := kit.Select(c, &v, items, kit.SelectOpts{Small: true, A11yLabel: title, Width: selectWidthFor(items, value)})
		if f := sel.Focused(); f != os.focused || sel.Clicked() {
			os.focused = f
			if f {
				s.env.Queries.Invalidate(keyOutputs)
			}
		}
		if sel.Changed() && v != value {
			dev := v
			if dev == systemDefault {
				dev = ""
			}
			s.save(func(x *config.Settings) { x.Audio.OutputDevice = dev })
		}
		return sel
	})
}

// soundCheckRow is the Sound Check switch.
func (s *settings) soundCheckRow(c *ui.Context, st config.Settings, caps services.Capabilities) {
	title := i18n.T("Sound Check")
	if !caps.Playback.SoundCheck {
		s.unavailableRow(c, "sound-check", title, "")
		return
	}
	s.switchRow(c, rowOpts{
		ID:    "sound-check",
		Title: title,
		Desc:  i18n.T("Plays every song at about the same loudness, using the loudness Apple measured for it. Uploaded songs use their own Sound Check tag, if iTunes or Music wrote one."),
	}, st.Audio.SoundCheck, false, func(on bool) {
		s.save(func(x *config.Settings) { x.Audio.SoundCheck = on })
	})
}

// spatialAudioRow is the Spatial Audio choice: Off, Automatic (the mix for the
// output in use), Headphones (always Apple's binaural headphone mix) or
// Speakers (always its stereo fold-down).
func (s *settings) spatialAudioRow(c *ui.Context, st config.Settings, caps services.Capabilities) {
	title := i18n.T("Spatial Audio")
	if !caps.Playback.Spatial {
		s.unavailableRow(c, "spatial-audio", title, "")
		return
	}
	mode := st.Audio.SpatialMode()
	items := []kit.SelectItem{
		kit.SelectOption(string(config.SpatialOff), i18n.T("Off")),
		kit.SelectOption(string(config.SpatialAutomatic), i18n.T("Automatic")),
		kit.SelectOption(string(config.SpatialHeadphones), i18n.T("Headphones")),
		kit.SelectOption(string(config.SpatialSpeakers), i18n.T("Speakers")),
	}
	switch {
	case caps.Playback.SpatialAtmos:
		items = append(items, kit.SelectOption(string(config.SpatialAtmos), i18n.T("Dolby Atmos (system spatializer)")))
	case mode == config.SpatialAtmos: // a setting from another computer: kept, and said
		items = append(items, kit.SelectItem{Value: string(config.SpatialAtmos), Label: i18n.T("Dolby Atmos (not available here)"), Disabled: true})
	}
	desc := i18n.T("Plays Apple's own mix of songs made in Dolby Atmos: a headphone mix for headphones, a stereo mix made for speakers. It works for many songs but not all, because Apple keeps some for its own apps; the Spatial tag beside the title shows when it's playing.")
	var note string
	switch mode {
	case config.SpatialAutomatic:
		note = s.spatialOutputNote(c, st, caps)
	case config.SpatialHeadphones:
		note = i18n.T("Always the headphone mix, whatever the output.")
	case config.SpatialSpeakers:
		note = i18n.T("Always the speaker mix, whatever the output.")
	case config.SpatialAtmos:
		if caps.Playback.SpatialAtmos {
			note = i18n.T("Plays the Dolby Atmos stream itself and lets the system render it, as Music does. It's mastered about 10 dB quieter than the stereo mix and can't be raised past the volume's 80%, so Sound Check can only turn it down; there's no crossfade or equaliser.")
		} else {
			note = i18n.T("This system can't render Dolby Atmos itself, so it plays as Automatic does.")
		}
	}
	o := rowOpts{ID: "spatial-audio", Title: title, Desc: desc}
	if note != "" {
		o.Notes = func() { descText(c.Key("spatial-note"), note, "") }
	}
	s.selectRow(c, o, string(mode), items, false, func(v string) {
		s.save(func(x *config.Settings) { x.Audio.SetSpatialMode(config.SpatialMode(v)) })
	})
}

// spatialOutputNote says which mix Automatic plays to the output in use:
// the chosen output, or the system default's, as the platform classified it
// (headphones, speakers, or not at all); "" until the outputs are listed.
func (s *settings) spatialOutputNote(c *ui.Context, st config.Settings, caps services.Capabilities) string {
	if !caps.Playback.OutputDevice {
		return i18n.T("Automatic can't tell what the output is on this system, so it plays the stereo mix made for speakers.")
	}
	r := store.Use(s.env.Queries, keyOutputs, func(context.Context) ([]services.OutputDevice, error) {
		return s.outputDevices()
	})
	if r.Data == nil {
		return ""
	}
	kind := ""
	for _, d := range r.Data {
		if d.Name == st.Audio.OutputDevice && st.Audio.OutputDevice != "" {
			kind = d.Kind
			break
		}
		if d.Default && kind == "" {
			kind = d.Kind
		}
	}
	switch kind {
	case "headphones":
		return i18n.T("Playing to headphones now, so it uses the headphone mix.")
	case "speakers":
		return i18n.T("Playing to speakers now, so it uses the stereo mix.")
	}
	return i18n.T("Sona can't tell what this output is, so it uses the stereo mix made for speakers.")
}

// equalizerRow is the way to the equaliser: a link where its page exists,
// otherwise just the state.
func (s *settings) equalizerRow(c *ui.Context, st config.Settings, caps services.Capabilities) {
	title := i18n.T("Equaliser")
	if !caps.Playback.Equalizer {
		s.unavailableRow(c, "equalizer", title, "")
		return
	}
	desc := i18n.T("Ten bands, presets and a preamp, heard as you move them. Off now.")
	if st.Audio.Equalizer.Enabled {
		desc = i18n.T("Ten bands, presets and a preamp, heard as you move them. On now.")
	}
	s.row(c, rowOpts{ID: "equalizer", Title: title, Desc: desc}, func() ui.Element {
		if !s.hasRoute("/equalizer") {
			return ui.Element{}
		}
		b := kit.Button(c.Key("open"), i18n.T("Open equaliser"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Role(ui.RoleLink)
		if b.Clicked() {
			s.env.Nav.Push("/equalizer")
		}
		return b
	})
}

// audioRows are Output, Sound Check and Equaliser, each where the
// platform's playback supports it.
func (s *settings) audioRows(c *ui.Context, st config.Settings, caps services.Capabilities) {
	if caps.Playback.OutputDevice {
		s.outputRow(c, st)
	} else {
		s.unavailableRow(c, "output", i18n.T("Output"), "")
	}
	s.soundCheckRow(c, st, caps)
	s.spatialAudioRow(c, st, caps)
	s.equalizerRow(c, st, caps)
}

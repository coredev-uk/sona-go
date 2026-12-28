package settings

import (
	"context"

	"github.com/egoist/mygo/style"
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

// outputState remembers whether the window lost the keyboard focus, to
// refetch the list when it comes back.
type outputState struct {
	blurred bool
}

// outputs is the list of output devices, followed (store.Use: read it in a
// binding).
func (s *settings) outputs() store.Result[[]services.OutputDevice] {
	return store.Use(s.env.Queries, keyOutputs, func(context.Context) ([]services.OutputDevice, error) {
		return s.outputDevices()
	})
}

// outputRow is the Output select: system default, then each device; the
// list is refetched when the select is used and when the window
// gets the keyboard focus back (a device plugged in meanwhile).
func (s *settings) outputRow(st func() config.Settings) {
	title := i18n.T("Output")
	r := ui.NewMemoFunc(s.outputs, nil)
	chosen := func() string { return st().Audio.OutputDevice }
	// missing is whether the output Sona was set to is not in the list.
	missing := func() bool {
		if chosen() == "" {
			return false
		}
		for _, d := range r.Get().Data {
			if d.Name == chosen() {
				return false
			}
		}
		return true
	}
	desc := func() string {
		if missing() {
			return i18n.T("The output Sona was set to isn't connected; it plays to the system default until it's back.")
		}
		return i18n.T("Where Sona plays. Switching moves the music that's playing without a pause.")
	}
	items := func() []kit.SelectItem {
		list := r.Get().Data
		def := i18n.T("System default")
		for _, d := range list {
			if d.Default {
				def = i18n.T("System default · {fallbackName}", "fallbackName", d.Description)
				break
			}
		}
		items := []kit.SelectItem{kit.SelectOption(systemDefault, def)}
		for _, d := range list {
			items = append(items, kit.SelectOption(d.Name, d.Description))
		}
		if missing() {
			items = append(items, kit.SelectItem{Value: chosen(), Label: i18n.T("{chosen} · not connected", "chosen", chosen()), Disabled: true})
		}
		return items
	}
	value := func() string {
		if v := chosen(); v != "" {
			return v
		}
		return systemDefault
	}
	if win := s.env.Window; win != nil {
		os := stateOf[outputState](s, "output")
		ui.Watch(win.Focused, func(focused, _ bool) {
			if !focused {
				os.blurred = true
			} else if os.blurred {
				os.blurred = false
				s.env.Queries.Invalidate(keyOutputs)
			}
		})
	}
	var sel ui.Element
	s.row(rowOpts{ID: "output", Title: title, Desc: desc, Labels: true}, func() ui.Element {
		v := bound(value)
		list := items
		sel = kit.Select(v, list, kit.SelectOpts{Small: true, A11yLabel: title})
		sel.Style(style.Width(func() float32 { return selectWidthFor(list(), v.Get()) }))
		sel.OnFocus(func(in bool) {
			if in {
				s.env.Queries.Invalidate(keyOutputs)
			}
		})
		return sel.OnChange(func() {
			dev := v.Peek()
			if dev == value() {
				return
			}
			if dev == systemDefault {
				dev = ""
			}
			s.save(func(x *config.Settings) { x.Audio.OutputDevice = dev })
		})
	})
}

// soundCheckRow is the Sound Check switch.
func (s *settings) soundCheckRow(st func() config.Settings, caps services.Capabilities) {
	title := i18n.T("Sound Check")
	if !caps.Playback.SoundCheck {
		s.unavailableRow("sound-check", title, "")
		return
	}
	s.switchRow(rowOpts{
		ID:    "sound-check",
		Title: title,
		Desc:  i18n.T("Plays every song at about the same loudness, using the loudness Apple measured for it. Uploaded songs use their own Sound Check tag, if iTunes or Music wrote one."),
	}, func() bool { return st().Audio.SoundCheck }, false, func(on bool) {
		s.save(func(x *config.Settings) { x.Audio.SoundCheck = on })
	})
}

// spatialAudioRow is the Spatial Audio choice: Off, Automatic (the mix for the
// output in use), Headphones (always Apple's binaural headphone mix) or
// Speakers (always its stereo fold-down).
func (s *settings) spatialAudioRow(st func() config.Settings, caps services.Capabilities) {
	title := i18n.T("Spatial Audio")
	if !caps.Playback.Spatial {
		s.unavailableRow("spatial-audio", title, "")
		return
	}
	mode := func() config.SpatialMode { return st().Audio.SpatialMode() }
	items := func() []kit.SelectItem {
		items := []kit.SelectItem{
			kit.SelectOption(string(config.SpatialOff), i18n.T("Off")),
			kit.SelectOption(string(config.SpatialAutomatic), i18n.T("Automatic")),
			kit.SelectOption(string(config.SpatialHeadphones), i18n.T("Headphones")),
			kit.SelectOption(string(config.SpatialSpeakers), i18n.T("Speakers")),
		}
		switch {
		case caps.Playback.SpatialAtmos:
			items = append(items, kit.SelectOption(string(config.SpatialAtmos), i18n.T("Dolby Atmos (system spatializer)")))
		case mode() == config.SpatialAtmos: // a setting from another computer: kept, and said
			items = append(items, kit.SelectItem{Value: string(config.SpatialAtmos), Label: i18n.T("Dolby Atmos (not available here)"), Disabled: true})
		}
		return items
	}
	note := func() string {
		switch mode() {
		case config.SpatialAutomatic:
			return s.spatialOutputNote(st(), caps)
		case config.SpatialHeadphones:
			return i18n.T("Always the headphone mix.")
		case config.SpatialSpeakers:
			return i18n.T("Always the speaker mix.")
		case config.SpatialAtmos:
			if caps.Playback.SpatialAtmos {
				return i18n.T("Rendered by macOS, as in Music. No crossfade or equaliser.")
			}
			return i18n.T("Not available here; plays as Automatic.")
		}
		return ""
	}
	o := rowOpts{ID: "spatial-audio", Title: title, Desc: i18n.T("Plays Apple's mix of songs made in Dolby Atmos, where Apple offers one.")}
	o.Notes = func() {
		ui.Show(func() bool { return note() != "" }, func() { descText(note, nil) })
	}
	s.selectRow(o, func() string { return string(mode()) }, items, false, func(v string) {
		s.save(func(x *config.Settings) { x.Audio.SetSpatialMode(config.SpatialMode(v)) })
	})
}

// spatialOutputNote says which mix Automatic plays to the output in use:
// the chosen output, or the system default's, as the platform classified it
// (headphones, speakers, or not at all); until the outputs are listed it says
// what Automatic does in general.
func (s *settings) spatialOutputNote(st config.Settings, caps services.Capabilities) string {
	if !caps.Playback.OutputDevice {
		return i18n.T("Can't tell the output here, so it uses the speaker mix.")
	}
	r := s.outputs()
	if r.Data == nil {
		return i18n.T("Headphones get Apple's headphone mix, speakers its speaker mix.")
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
		return i18n.T("Headphones now, so the headphone mix.")
	case "speakers":
		return i18n.T("Speakers now, so the speaker mix.")
	}
	return i18n.T("Can't tell this output, so the speaker mix.")
}

// equalizerRow is the way to the equaliser: a link where its page exists,
// otherwise just the state.
func (s *settings) equalizerRow(st func() config.Settings, caps services.Capabilities) {
	title := i18n.T("Equaliser")
	if !caps.Playback.Equalizer {
		s.unavailableRow("equalizer", title, "")
		return
	}
	desc := func() string {
		if st().Audio.Equalizer.Enabled {
			return i18n.T("Ten bands, presets and a preamp, heard as you move them. On now.")
		}
		return i18n.T("Ten bands, presets and a preamp, heard as you move them. Off now.")
	}
	s.row(rowOpts{ID: "equalizer", Title: title, Desc: desc}, func() ui.Element {
		if !s.hasRoute("/equalizer") {
			return ui.Element{}
		}
		return kit.Button(i18n.T("Open equaliser"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Role(ui.RoleLink).OnClick(func() {
			s.env.Nav.Push("/equalizer")
		})
	})
}

// audioRows are Output, Sound Check and Equaliser, each where the
// platform's playback supports it.
func (s *settings) audioRows(st func() config.Settings, caps services.Capabilities) {
	if caps.Playback.OutputDevice {
		s.outputRow(st)
	} else {
		s.unavailableRow("output", i18n.T("Output"), "")
	}
	s.soundCheckRow(st, caps)
	s.spatialAudioRow(st, caps)
	s.equalizerRow(st, caps)
}

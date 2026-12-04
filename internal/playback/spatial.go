package playback

import "strings"

// SpatialMode is what the Spatial Audio setting asks of the engine.
type SpatialMode string

// The SpatialMode values.
const (
	// SpatialOff plays every song's stereo stream.
	SpatialOff SpatialMode = "off"
	// SpatialAutomatic plays a song's Spatial Audio mix for the output in
	// use: the binaural headphone mix on headphones, Apple's stereo
	// fold-down of the Atmos mix on speakers and on an output of unknown
	// kind.
	SpatialAutomatic SpatialMode = "automatic"
	// SpatialHeadphones always plays the binaural headphone mix.
	SpatialHeadphones SpatialMode = "headphones"
	// SpatialSpeakers always plays Apple's stereo fold-down.
	SpatialSpeakers SpatialMode = "speakers"
	// SpatialAtmos plays the Dolby Atmos E-AC-3 rendition itself, for the
	// system to render (macOS's spatializer: Capabilities.SpatialAtmos).
	// Where the system can't, it is SpatialAutomatic.
	SpatialAtmos SpatialMode = "atmos"
)

// OutputKind is what a sound output is, as the operating system says. The
// zero value is unknown.
type OutputKind int

// The OutputKind values.
const (
	// OutputUnknown: the system doesn't say, or says something that is
	// neither (a USB DAC, a virtual device, a line out).
	OutputUnknown OutputKind = iota
	OutputSpeakers
	OutputHeadphones
)

func (k OutputKind) String() string {
	switch k {
	case OutputSpeakers:
		return "speakers"
	case OutputHeadphones:
		return "headphones"
	}
	return "unknown"
}

// SpatialMix is which mix of a Spatial Audio song plays.
type SpatialMix int

// The SpatialMix values.
const (
	// MixStereo: the song's ordinary stereo stream.
	MixStereo SpatialMix = iota
	// MixBinaural: Apple's HRTF render of the Atmos mix, for headphones.
	MixBinaural
	// MixDownmix: Apple's own stereo fold-down of the Atmos mix, for
	// speakers.
	MixDownmix
	// MixAtmos: the Atmos mix as Apple's E-AC-3 stream, which the system
	// decodes and spatializes (head tracking, room, LFE) itself.
	MixAtmos
)

func (m SpatialMix) String() string {
	switch m {
	case MixBinaural:
		return "binaural"
	case MixDownmix:
		return "downmix"
	case MixAtmos:
		return "atmos"
	}
	return "stereo"
}

// Mix is the mix the setting plays on an output of kind out. Only
// SpatialAutomatic looks at the output (SpatialAtmos asks the system to
// render the Atmos stream, wherever it plays), and an unknown one gets the
// fold-down: it sounds right on every output, where the binaural render is
// thin and phasey on speakers.
func (m SpatialMode) Mix(out OutputKind) SpatialMix {
	switch m {
	case SpatialHeadphones:
		return MixBinaural
	case SpatialSpeakers:
		return MixDownmix
	case SpatialAtmos:
		return MixAtmos
	case SpatialAutomatic:
		if out == OutputHeadphones {
			return MixBinaural
		}
		return MixDownmix
	}
	return MixStereo
}

// OutputKindFromCoreAudio classifies a Core Audio output device from its
// transport type (kAudioDevicePropertyTransportType) and its output data
// source (kAudioDevicePropertyDataSource, 0 for a device with none), both
// four-character codes as numbers.
//
//   - Built-in: the data source says which, 'ispk' (the internal speakers)
//     or 'hdpn' (the headphone jack); any other (a line out) is unknown.
//   - Bluetooth and Bluetooth LE: headphones. Core Audio doesn't say
//     headphones from loudspeaker, and nearly all Bluetooth audio is
//     headphones or earbuds (AirPods and Beats among them), so a
//     Bluetooth speaker reads as headphones: Speakers in the setting
//     overrides it.
//   - HDMI, DisplayPort and AirPlay: speakers (a display, a TV or a
//     receiver).
//   - Anything else (USB, aggregate, virtual, Thunderbolt, PCI): unknown.
func OutputKindFromCoreAudio(transport, source uint32) OutputKind {
	switch transport {
	case fourCC("bltn"):
		switch source {
		case fourCC("ispk"):
			return OutputSpeakers
		case fourCC("hdpn"):
			return OutputHeadphones
		}
	case fourCC("blue"), fourCC("blea"):
		return OutputHeadphones
	case fourCC("hdmi"), fourCC("dprt"), fourCC("airp"):
		return OutputSpeakers
	}
	return OutputUnknown
}

func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

// EndpointFormFactor is a WASAPI endpoint's PKEY_AudioEndpoint_FormFactor
// (mmdeviceapi.h's EndpointFormFactor), or -1 when the endpoint has none.
type EndpointFormFactor int

// The values of Windows' EndpointFormFactor that OutputKindFromEndpoint
// tells apart.
const (
	EndpointSpeakers                  EndpointFormFactor = 1
	EndpointHeadphones                EndpointFormFactor = 3
	EndpointHeadset                   EndpointFormFactor = 5
	EndpointDigitalAudioDisplayDevice EndpointFormFactor = 9
)

// OutputKindFromEndpoint classifies a WASAPI render endpoint from its form
// factor: Headphones and Headset are headphones (Bluetooth ones report
// these too); Speakers and a digital audio display (HDMI, DisplayPort) are
// speakers; line level, S/PDIF, passthrough, a handset, a remote device
// and an unknown form factor are unknown.
func OutputKindFromEndpoint(f EndpointFormFactor) OutputKind {
	switch f {
	case EndpointHeadphones, EndpointHeadset:
		return OutputHeadphones
	case EndpointSpeakers, EndpointDigitalAudioDisplayDevice:
		return OutputSpeakers
	}
	return OutputUnknown
}

// OutputKindFromPipeWire classifies a PipeWire sink from its node
// properties: formFactor is device.form-factor (device.form_factor in
// PulseAudio's spelling) and icon is device.icon-name, "" for one that has
// none. The form factor wins where it says what the device is: headphone,
// headset and hands-free are headphones; speaker, tv, hifi, car and
// portable are speakers. The others ("internal" is a laptop's speakers or
// its jack, "computer", "handset", "webcam", "microphone") fall to the icon
// name, whose "headphones" or "headset" and "speaker" say the same of the
// device; without either the kind is unknown.
func OutputKindFromPipeWire(formFactor, icon string) OutputKind {
	switch strings.ToLower(strings.TrimSpace(formFactor)) {
	case "headphone", "headphones", "headset", "hands-free":
		return OutputHeadphones
	case "speaker", "speakers", "tv", "hifi", "car", "portable":
		return OutputSpeakers
	}
	icon = strings.ToLower(icon)
	switch {
	case strings.Contains(icon, "headphone"), strings.Contains(icon, "headset"):
		return OutputHeadphones
	case strings.Contains(icon, "speaker"):
		return OutputSpeakers
	}
	return OutputUnknown
}

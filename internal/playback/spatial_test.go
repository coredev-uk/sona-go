package playback

import "testing"

// The mix each setting plays on each kind of output. Only Automatic looks at
// the output, and an output of unknown kind gets the stereo fold-down, which
// sounds right on any output, not the binaural render, which is thin on
// speakers.
func TestSpatialModeMix(t *testing.T) {
	for _, tc := range []struct {
		mode SpatialMode
		out  OutputKind
		want SpatialMix
	}{
		{SpatialOff, OutputUnknown, MixStereo},
		{SpatialOff, OutputSpeakers, MixStereo},
		{SpatialOff, OutputHeadphones, MixStereo},
		{SpatialAutomatic, OutputUnknown, MixDownmix},
		{SpatialAutomatic, OutputSpeakers, MixDownmix},
		{SpatialAutomatic, OutputHeadphones, MixBinaural},
		{SpatialHeadphones, OutputUnknown, MixBinaural},
		{SpatialHeadphones, OutputSpeakers, MixBinaural},
		{SpatialHeadphones, OutputHeadphones, MixBinaural},
		{SpatialSpeakers, OutputUnknown, MixDownmix},
		{SpatialSpeakers, OutputSpeakers, MixDownmix},
		{SpatialSpeakers, OutputHeadphones, MixDownmix},
		{SpatialAtmos, OutputUnknown, MixAtmos},
		{SpatialAtmos, OutputSpeakers, MixAtmos},
		{SpatialAtmos, OutputHeadphones, MixAtmos},
		{"", OutputHeadphones, MixStereo}, // a setting nobody knows plays nothing special
		{"bogus", OutputSpeakers, MixStereo},
	} {
		if got := tc.mode.Mix(tc.out); got != tc.want {
			t.Errorf("%q on %v: %v, want %v", tc.mode, tc.out, got, tc.want)
		}
	}
}

// Core Audio's codes, as Core Audio reports them (kAudioDeviceTransportType*
// and kIOAudioOutputPortSubType*).
func TestOutputKindFromCoreAudio(t *testing.T) {
	for _, tc := range []struct {
		name      string
		transport string
		source    string // "" when the device has none
		want      OutputKind
	}{
		{"a Mac's own speakers", "bltn", "ispk", OutputSpeakers},
		{"the headphone jack", "bltn", "hdpn", OutputHeadphones},
		{"a built-in line out", "bltn", "line", OutputUnknown},
		{"a built-in output with no data source", "bltn", "", OutputUnknown},
		{"AirPods (Bluetooth)", "blue", "", OutputHeadphones},
		{"Bluetooth LE earbuds", "blea", "", OutputHeadphones},
		{"a display over HDMI", "hdmi", "", OutputSpeakers},
		{"a display over DisplayPort", "dprt", "", OutputSpeakers},
		{"an AirPlay speaker", "airp", "", OutputSpeakers},
		{"a USB DAC", "usb ", "", OutputUnknown},
		{"an aggregate device", "grup", "", OutputUnknown},
		{"a virtual device", "virt", "", OutputUnknown},
	} {
		var src uint32
		if tc.source != "" {
			src = fourCC(tc.source)
		}
		if got := OutputKindFromCoreAudio(fourCC(tc.transport), src); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	// A data source only says what a built-in device plays to.
	if got := OutputKindFromCoreAudio(fourCC("usb "), fourCC("ispk")); got != OutputUnknown {
		t.Errorf("a USB device with a speaker data source: %v", got)
	}
	// The codes are the four characters, big-endian, as in CoreAudioTypes.h.
	if fourCC("bltn") != 0x626c746e || fourCC("hdpn") != 0x6864706e {
		t.Errorf("four-character codes: %#x %#x", fourCC("bltn"), fourCC("hdpn"))
	}
}

// Windows' EndpointFormFactor (mmdeviceapi.h): 0 RemoteNetworkDevice, 1
// Speakers, 2 LineLevel, 3 Headphones, 4 Microphone, 5 Headset, 6 Handset,
// 7 UnknownDigitalPassthrough, 8 SPDIF, 9 DigitalAudioDisplayDevice, 10
// UnknownFormFactor; -1 an endpoint with no form factor at all.
func TestOutputKindFromEndpoint(t *testing.T) {
	want := map[EndpointFormFactor]OutputKind{
		-1: OutputUnknown, 0: OutputUnknown, 1: OutputSpeakers, 2: OutputUnknown,
		3: OutputHeadphones, 4: OutputUnknown, 5: OutputHeadphones, 6: OutputUnknown,
		7: OutputUnknown, 8: OutputUnknown, 9: OutputSpeakers, 10: OutputUnknown, 99: OutputUnknown,
	}
	for f, k := range want {
		if got := OutputKindFromEndpoint(f); got != k {
			t.Errorf("form factor %d: %v, want %v", f, got, k)
		}
	}
}

// PipeWire's (and PulseAudio's) device.form-factor and device.icon-name.
func TestOutputKindFromPipeWire(t *testing.T) {
	for _, tc := range []struct {
		form, icon string
		want       OutputKind
	}{
		{"headphone", "", OutputHeadphones},
		{"headset", "audio-headset-bluetooth", OutputHeadphones},
		{"hands-free", "", OutputHeadphones},
		{"Headphone", "", OutputHeadphones},
		{"speaker", "", OutputSpeakers},
		{"tv", "video-display", OutputSpeakers},
		{"hifi", "", OutputSpeakers},
		{"portable", "audio-speakers", OutputSpeakers},
		// The form factor wins where it says what the device is.
		{"speaker", "audio-headphones", OutputSpeakers},
		// "internal" is a laptop's speakers or its jack: the icon, if it says.
		{"internal", "audio-card-analog-pci", OutputUnknown},
		{"internal", "audio-headphones-analog", OutputHeadphones},
		{"computer", "audio-speakers", OutputSpeakers},
		{"", "audio-headset", OutputHeadphones},
		{"", "", OutputUnknown},
		{"webcam", "camera-web", OutputUnknown},
	} {
		if got := OutputKindFromPipeWire(tc.form, tc.icon); got != tc.want {
			t.Errorf("form %q icon %q: %v, want %v", tc.form, tc.icon, got, tc.want)
		}
	}
}

func TestOutputKindAndMixNames(t *testing.T) {
	if OutputUnknown.String() != "unknown" || OutputSpeakers.String() != "speakers" || OutputHeadphones.String() != "headphones" {
		t.Error("output kind names")
	}
	if MixStereo.String() != "stereo" || MixBinaural.String() != "binaural" || MixDownmix.String() != "downmix" || MixAtmos.String() != "atmos" {
		t.Error("mix names")
	}
	var zero OutputKind
	if zero != OutputUnknown {
		t.Error("the zero OutputKind is not unknown")
	}
}

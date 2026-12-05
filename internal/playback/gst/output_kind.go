//go:build linux || (cgo && (darwin || windows))

package gst

import (
	"errors"

	"github.com/coredev-uk/sona-go/internal/playback"
)

var errNoOutput = errors.New("gst: no audio output to classify")

// OutputKind is what the output Sona plays to is, as the system says:
// headphones, speakers or unknown (playback.OutputUnknown, with a nil error,
// for an output the system doesn't classify). device is the chosen output
// (Options.Device: a PipeWire node.name, a Core Audio UID, a WASAPI endpoint
// ID); "" follows the system default, and so does a device that is not there,
// as playback does. It reads device metadata (AudioSinks) and touches no
// audio. The error is a listing that failed or no output at all; callers
// keep what they knew.
func OutputKind(device string) (playback.OutputKind, error) {
	devs, err := AudioSinks()
	if err != nil {
		return playback.OutputUnknown, err
	}
	return outputKindOf(devs, device)
}

// outputKindOf picks the output playback uses out of devs: device if it is
// listed, else the system default.
func outputKindOf(devs []Device, device string) (playback.OutputKind, error) {
	var def *Device
	for i := range devs {
		if device != "" && devs[i].Name == device {
			return devs[i].Kind, nil
		}
		if devs[i].Default && def == nil {
			def = &devs[i]
		}
	}
	if def == nil {
		return playback.OutputUnknown, errNoOutput
	}
	return def.Kind, nil
}

//go:build linux || (cgo && (darwin || windows))

package gst

// IsSystemSink reports whether sink (Options.Sink) is the platform's own
// output, which Surround's renderer is part of, and not a null or file sink
// that a test or a tool chose to keep the sound out of the room.
func IsSystemSink(sink string) bool {
	for _, s := range Sinks {
		if s == sink {
			return true
		}
	}
	return false
}

// SurroundStream describes a stream Surround plays: Apple's Dolby Atmos
// E-AC-3 (the dec3 box body as its configuration, the bed's rate and
// channels).
type SurroundStream struct {
	Config   []byte // EC3SpecificBox body (fmp4.Init.AudioConfig); may be empty
	Rate     int
	Channels int
}

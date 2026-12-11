//go:build !((linux && cgo) || darwin || (windows && (amd64 || arm64)))

package media

import "errors"

// Supported is whether this build plays motion artwork: not here. Linux plays
// it through GStreamer, linked with cgo, and macOS and Windows through the
// system's video framework; a build without cgo on Linux (the type-checks, a
// cross-compile with CGO_ENABLED=0) and the systems with neither report
// Capabilities().MotionArtwork = false and covers show their stills.
const Supported = false

// Codec is "": nothing plays motion artwork here.
func Codec() string { return "" }

// openPlayer has no decoder on this platform.
func openPlayer(string) (Motion, error) { return nil, errors.ErrUnsupported }

// MainThreadOpen is whether OpenMotionFile makes its player on the main thread
// (a system's video player, which MyGo's signals belong to) and not off it (a
// clip, which blocks as it decodes its first frame).
const MainThreadOpen = false

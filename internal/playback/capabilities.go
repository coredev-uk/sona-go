package playback

import (
	"errors"
	"fmt"
)

// KindCDM names the Widevine CDM host + GStreamer engine
// (internal/playback/native) in Capabilities.Kind.
const KindCDM = "cdm"

// Capabilities is what an engine supports beyond playing, for the
// UI's capability list.
type Capabilities struct {
	Kind       string // KindCDM, or "" for no engine (Unsupported)
	Volume     bool   // SetVolume changes the level
	Equalizer  bool   // the engine applies an equalizer.Curve
	SoundCheck bool   // the engine applies tracks' Sound Check gain
	Spatial    bool   // the engine can play a song's Spatial Audio rendition
	// SpatialAtmos: it can play a song's Dolby Atmos E-AC-3 rendition for
	// the system's own spatial renderer (macOS only for now).
	SpatialAtmos bool
	Crossfade    bool // the engine crossfades into an armed Next
	OutputDevice bool // the engine plays to a chosen OutputDevice
	// PrivateListening: Sona itself sends every play report for this
	// engine, so private listening can withhold them.
	PrivateListening bool
	// Video: the engine plays music videos (VideoID items) and shows
	// their pictures on its video.Surface.
	Video bool
}

// ErrUnsupported reports that this platform or build has no playback
// engine. It wraps errors.ErrUnsupported.
var ErrUnsupported = fmt.Errorf("playback is not available on this platform yet: %w", errors.ErrUnsupported)

// ErrNoCDM reports that the engine has no Widevine CDM ready to load: Sona
// is still downloading it, or the download failed (internal/playback/cdm
// says why). Nothing can play until it is ready; the player keeps the item
// and waits for the user to try again.
var ErrNoCDM = errors.New("playback: no Widevine CDM is ready")

// OutputDevice is an audio output an engine can play to.
type OutputDevice struct {
	Name        string // the engine's target id (PipeWire node.name, Core Audio device UID)
	Description string // human-readable name
	Default     bool   // the system's default output
	// Kind is what the system says the output is; OutputUnknown when it
	// doesn't say.
	Kind OutputKind
}

// Diagnosis is an engine's check of its playback stack, shown in
// Diagnostics. Fields an engine doesn't have stay empty.
type Diagnosis struct {
	HostRunning bool // a playback host process is running
	HostPID     int

	CDMPath       string
	CDMVersion    string
	CDMInterface  int // Chromium CDM interface version in use
	HostInterface int // host interface version the CDM asked for

	GStreamer string // version
	Decoder   string // AAC decoder element
	Sink      string // audio sink element

	// Sandbox is how the host is confined: SandboxLinux (namespaces,
	// Landlock, seccomp), SandboxSeatbelt (macOS sandbox-exec),
	// SandboxAppContainer (Windows AppContainer in a job object) or
	// SandboxNone (unconfined: macOS and Windows); "" when no host reported.
	Sandbox   string
	Sandboxed bool // every layer of Sandbox is in place
	// SandboxGaps are the layers that are missing, or why the host runs
	// unconfined; empty when Sandboxed or no host reported. The host's log
	// line has the system's own reasons.
	SandboxGaps []SandboxGap
	// Blocked: the sandbox could not be set up, so the CDM was not loaded.
	Blocked bool

	// Realtime is the scheduling the running host's audio threads got:
	// RealtimeGranted, RealtimeRaised, RealtimeDenied, RealtimeUnavailable
	// or RealtimeUnsupported; "" while no host has started its output.
	Realtime         string
	RealtimeVia      string // who answered: "RTKit", "portal" or "MMCSS" (Windows)
	RealtimePriority int    // the SCHED_RR priority (granted), nice level (raised), or Windows base priority (granted by MMCSS)
	// RealtimeRefusal is why realtime was refused (RealtimeRaised or
	// RealtimeDenied); "" otherwise. The log has the backend's own error.
	RealtimeRefusal RealtimeRefusal
}

// Diagnosis.Sandbox values.
const (
	SandboxLinux        = "linux"
	SandboxSeatbelt     = "seatbelt"
	SandboxAppContainer = "appcontainer"
	SandboxNone         = "none"
)

// Diagnosis.Realtime values.
const (
	RealtimeGranted     = "granted"     // realtime scheduling (SCHED_RR; on Windows, MMCSS's priority range)
	RealtimeRaised      = "raised"      // realtime refused; a raised nice level instead
	RealtimeDenied      = "denied"      // both refused (on Windows, the render thread runs below MMCSS's range)
	RealtimeUnavailable = "unavailable" // neither RTKit nor the Realtime portal answered
	RealtimeUnsupported = "unsupported" // not asked for or measured on this platform (macOS)
)

// SandboxGap is a missing layer of the host's sandbox, or why it runs
// unconfined.
type SandboxGap string

// The SandboxGap values: Linux layers, then macOS ones, then Windows ones.
const (
	SandboxGapNamespaces     SandboxGap = "namespaces"      // no network or mount namespace: unprivileged user namespaces are blocked
	SandboxGapFilesystem     SandboxGap = "filesystem"      // no private filesystem view
	SandboxGapSockets        SandboxGap = "sockets"         // the host can connect() to Unix sockets by path, such as the session bus: no private filesystem view and Landlock below ABI 9
	SandboxGapLandlock       SandboxGap = "landlock"        // no Landlock domain
	SandboxGapSeccomp        SandboxGap = "seccomp"         // the seccomp filter isn't installed
	SandboxGapNetwork        SandboxGap = "network"         // the host could open network sockets
	SandboxGapKeychain       SandboxGap = "keychain"        // the host could read the keychain folder (macOS)
	SandboxGapTurnedOff      SandboxGap = "turned_off"      // the developer turned the macOS sandbox off (SONA_SEATBELT=0)
	SandboxGapNoSeatbelt     SandboxGap = "no_seatbelt"     // sandbox-exec is missing or didn't start (macOS)
	SandboxGapRefused        SandboxGap = "refused"         // sandbox-exec refused Sona's profile (macOS)
	SandboxGapNoAppContainer SandboxGap = "no_appcontainer" // the AppContainer profile, its folder grants or its process couldn't be set up (Windows)
	SandboxGapUserFiles      SandboxGap = "user_files"      // the host could list Sona's or the user's app data folders (Windows)
	SandboxGapDriveRoot      SandboxGap = "drive_root"      // Sona runs from a drive's root, whose access list it never changes, so it has no AppContainer (Windows)
)

// RealtimeRefusal is why the host's audio threads didn't get realtime
// scheduling.
type RealtimeRefusal string

// The RealtimeRefusal values.
const (
	RealtimeNoPriority RealtimeRefusal = "no_priority" // RTKit or the portal allows no realtime priority
	RealtimeCPULimit   RealtimeRefusal = "cpu_limit"   // the host's realtime CPU time couldn't be limited, as RTKit requires
	RealtimeRefused    RealtimeRefusal = "refused"     // RTKit or the portal said no; on Windows, MMCSS refused the host's own registration
)

package services

import "time"

// EventReelSound carries ReelSoundState whenever it changes.
const EventReelSound = "reelsound:state"

// The reel's sound timing (ReelSoundService).
const (
	// ReelSoundLate is how long after a page asks for its song (Play) the
	// preview may still start. A preview that isn't ready by then leaves its
	// page silent: it never starts late over the next page. Announce the
	// next page's song a page ahead (Play's next) so it is ready on time.
	ReelSoundLate = 2 * time.Second
	// ReelSoundFadeIn is how long a preview takes to rise to the volume
	// from silence as it starts; ReelSoundFadeOut how long it takes to fall
	// silent when its page ends, the reel is muted or closed.
	ReelSoundFadeIn  = time.Second
	ReelSoundFadeOut = 400 * time.Millisecond
	// ReelPage is how long a reel page stands, its transition included:
	// the stretch of a preview each page hears, which picks where it starts.
	ReelPage = 9 * time.Second
)

// ReelSoundState is the highlight reel's sound, for its mute control.
type ReelSoundState struct {
	// Available: this build and platform can play the reel's previews (a
	// playback host is there). When false every other field is zero but
	// Muted, Start and Play fail with CodeUnsupported (Stop does nothing and
	// SetMuted only saves the mute), and the reel hides its mute control.
	Available bool `json:"available"`
	// Open: a reel is open (a successful Start not yet matched by a Stop).
	Open bool `json:"open"`
	// Muted is the saved mute (config.Replay.ReelMuted): the reel plays
	// nothing and leaves the user's music alone.
	Muted bool `json:"muted"`
	// Playing is the catalog song ID whose preview is heard now, "" while
	// the reel is silent: muted, a page without a song or whose song has no
	// preview, a preview that wasn't ready in time (ReelSoundLate) or has
	// played out, the user's own music playing (Yielded).
	Playing string `json:"playing"`
	// Yielded: the user's own playback started while this reel was open
	// (the player bar, a media key, MPRIS). The reel is silent while it
	// plays, never pauses it again, and sounds from the next page that asks
	// once it is paused.
	Yielded bool `json:"yielded"`
	// Error is why the last preview that should have sounded did not play
	// (the playback host failed, the network); "" once one sounds. A song
	// without a preview is not an error: its page is just silent.
	Error ErrorCode `json:"error,omitempty"`
}

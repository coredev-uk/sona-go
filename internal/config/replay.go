package config

// Replay is what the Replay pages remember. Every value is valid, so there is
// nothing to normalise.
type Replay struct {
	// ReelMuted keeps the highlight reel silent: no song previews play
	// under its pages, and opening it leaves the user's own music alone
	// (services.ReelSoundService). The reel's mute control sets it, and it
	// holds for the next reel. Off by default: the reel sounds.
	ReelMuted bool `json:"reelMuted"`
}

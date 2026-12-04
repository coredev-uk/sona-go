package config

// MotionArtwork is the motion setting (Settings → Appearance): the motion
// covers and what shares their power rule. The UI plays motion covers only
// while Enabled, reduce effects is off, the system does not ask for reduced
// motion and the machine is on mains power (or KeepOnBattery is on); there is
// nothing to normalise.
type MotionArtwork struct {
	// Enabled plays Apple's looping motion covers in album and playlist
	// headers and on the now-playing view. On by default.
	Enabled bool `json:"enabled"`
	// KeepOnBattery turns the battery pause off: motion artwork and the
	// ambient motion of the washes (Full-Screen Lyrics' drift, the beat) run
	// on battery power as they do on mains. Off by default, which is the
	// pause; Reduce effects and the system's reduced motion still stop
	// motion.
	KeepOnBattery bool `json:"keepOnBattery"`
}

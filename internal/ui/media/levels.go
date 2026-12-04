package media

import (
	"time"

	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// LevelSource is the band loudness of the item playing, for the now-playing
// bars: *levels.Holder is one. At returns the loudness of item id (a playback
// ID) at position pos of its timeline, and false when there is none (another
// item, a position the engine has not measured or measured too long ago, an
// engine that cannot measure). It is read while painting, up to 60 times a
// second, so it must neither wait nor allocate.
type LevelSource interface {
	At(id string, pos time.Duration) (levels.Levels, bool)
}

var _ LevelSource = (*levels.Holder)(nil)

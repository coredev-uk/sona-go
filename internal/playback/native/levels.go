//go:build linux || (cgo && (darwin || windows))

package native

import (
	"log/slog"

	"github.com/coredev-uk/sona-go/internal/playback/cdmhost"
	"github.com/coredev-uk/sona-go/internal/playback/equalizer"
	"github.com/coredev-uk/sona-go/internal/playback/levels"
)

// The now-playing bars show how loud the bass, mids and highs of what is
// heard are. With Options.Levels set the host measures the audio it plays
// (cdmhost.Options.OnLevels) and sends, per 20 ms, three bytes and nothing
// else of it; the engine hands each batch to the Holder, which the UI reads
// as it paints. The engine tells the Holder which item each track generation
// is (Name, where it hands the host a track), so the levels are the item's
// and not whatever else is playing, and clears it when playback stops. The
// levels never pass through the coordinator, the services or the event bus:
// at fifty windows a second they would rebuild the view.

// hostOptions are the options of a host started with the CDM at lib, the
// equaliser curve eq and the output device dev.
func (e *Engine) hostOptions(lib string, log *slog.Logger, eq equalizer.Curve, dev string) cdmhost.Options {
	o := cdmhost.Options{CDMPath: lib, Clear: e.preview, Sink: e.sink, Logger: log, Device: dev, Equalizer: eq, OnVideoFrame: e.showFrame}
	if e.levels != nil {
		o.OnLevels = func(b levels.Batch) { e.levels.Put(b) }
	}
	return o
}

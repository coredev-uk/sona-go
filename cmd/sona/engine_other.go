//go:build !linux && !(cgo && (darwin || windows))

package main

import (
	"context"
	"log/slog"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/cdm"
	"github.com/coredev-uk/sona-go/internal/playback/levels"
	"github.com/coredev-uk/sona-go/internal/playback/video"
)

// Windows and macOS built without cgo (which go-sqlite3 needs there anyway):
// no playback engine.

// childMain does nothing: there is no CDM host child here.
func childMain() {}

// newEngine is the engine for a platform without one: every play fails
// with playback.ErrUnsupported, previews and videos too. It needs no CDM,
// so nothing is downloaded.
func newEngine(*applemusic.Client, config.Settings, *slog.Logger, *cdm.Manager, func() string, *video.Surface, *levels.Holder) playback.Engine {
	return playback.NewUnsupported()
}

// newReelEngine is nil: with no playback host the Replay highlight reel is
// silent, says so (services.ReelSoundState.Available) and hides its mute.
func newReelEngine(*applemusic.Client, *slog.Logger, *cdm.Manager, func() string) func() playback.Engine {
	return nil
}

// cdmLoadCheck is nil: there is no playback host here to load a CDM, so a
// download is only checked statically (its signatures and binary format).
func cdmLoadCheck(*slog.Logger) func(ctx context.Context, lib string) error { return nil }

// prepareAudio does nothing: there is no audio stack to prepare here.
func prepareAudio(context.Context, *slog.Logger) {}

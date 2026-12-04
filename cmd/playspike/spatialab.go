//go:build linux || (cgo && (darwin || windows))

package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/native"
)

// spatialModes are the values of -spatial-mode.
var spatialModes = []playback.SpatialMode{
	playback.SpatialOff, playback.SpatialAutomatic, playback.SpatialHeadphones, playback.SpatialSpeakers, playback.SpatialAtmos,
}

// parseSpatialMode checks a -spatial-mode value.
func parseSpatialMode(s string) (playback.SpatialMode, error) {
	for _, m := range spatialModes {
		if string(m) == s {
			return m, nil
		}
	}
	names := make([]string, len(spatialModes))
	for i, m := range spatialModes {
		names[i] = string(m)
	}
	return "", fmt.Errorf("-spatial-mode %q: want one of %s", s, strings.Join(names, ", "))
}

// runSpatialAB plays one song through the engine under a Spatial Audio mode,
// for listening: the same song run once per mode is an A/B. It plays from the
// start, jumps to seek, pauses and resumes there (the system renderer's clock
// must come back on the same sample) and plays on for listen, printing the
// state every 2 s. It plays to the output the platform gives it (-device
// chooses one; the Atmos path accepts no -sink but the platform's); decrypted
// audio goes only to that output, as in Sona.
func runSpatialAB(log *slog.Logger, envFile, songID string, mode playback.SpatialMode, seek, listen time.Duration, lib string, quality applemusic.Quality) error {
	ctx, cancel := context.WithTimeout(context.Background(), listen+5*time.Minute)
	defer cancel()
	api, sf, err := signIn(ctx, envFile)
	if err != nil {
		return err
	}
	eng := native.New(native.Options{Client: api, CDM: native.CDMPath(lib), Logger: log, IdleTimeout: -1, Quality: quality, Storefront: func() string { return sf.ID }, Sink: outputSink})
	defer func() { _ = eng.Close() }()
	eng.SetSpatial(mode)
	if err := eng.SetOutputDevice(ctx, outputDevice); err != nil {
		return err
	}
	caps := eng.Capabilities()
	step("setting", "mode", mode, "systemAtmos", caps.SpatialAtmos, "quality", quality)

	status := func(what string) playback.Status {
		s := eng.Status()
		p := s.Position
		if s.State == playback.StatePlaying {
			p += time.Since(s.UpdatedAt)
		}
		step(what, "item", s.ItemID, "state", s.State, "spatial", s.Spatial, "miss", s.SpatialMiss, "position", p.Round(100*time.Millisecond), "err", s.Err)
		return s
	}
	watch := func(what string, d time.Duration) error {
		for end := time.Now().Add(d); time.Now().Before(end); {
			time.Sleep(2 * time.Second)
			if s := status(what); s.State != playback.StatePlaying {
				return fmt.Errorf("%s: state %s (%s)", what, s.State, s.Err)
			}
		}
		return nil
	}

	t0 := time.Now()
	if err := eng.Play(ctx, songID, 0); err != nil {
		return fmt.Errorf("play %s: %w", songID, err)
	}
	st := status("playing")
	step("first audio", "latency", time.Since(t0).Round(time.Millisecond), "spatial", st.Spatial, "duration", st.Duration.Round(time.Second))
	if mode != playback.SpatialOff && !st.Spatial {
		step("note", "this song plays in stereo", st.SpatialMiss)
	}
	if err := watch("from the start", 6*time.Second); err != nil {
		return err
	}
	if seek > 0 && seek < st.Duration-listen {
		if err := eng.Seek(ctx, seek); err != nil {
			return fmt.Errorf("seek: %w", err)
		}
		step("seek", "to", seek)
		if err := watch("after the seek", 4*time.Second); err != nil {
			return err
		}
	}
	if err := eng.Pause(ctx); err != nil {
		return err
	}
	status("paused")
	time.Sleep(2 * time.Second)
	if err := eng.Resume(ctx); err != nil {
		return err
	}
	if err := watch("resumed", listen); err != nil {
		return err
	}
	step("done", "song", songID, "mode", mode)
	return eng.Stop(ctx)
}

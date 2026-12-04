//go:build linux || (cgo && (darwin || windows))

package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/playback/fmp4"
	"github.com/coredev-uk/sona-go/internal/playback/hls"
	"github.com/coredev-uk/sona-go/internal/playback/soundcheck"
)

// runSpatialLoudness prints the loudness Apple measured for every rendition
// of a song's enhancedHls master (the 'tlou' of each init segment, which is
// not encrypted: nothing is licensed or decoded), the Sound Check gain each
// gets, and how far each is from the stereo rendition: whether the binaural
// and downmix renders are measured as quieter than the stereo stream, and
// whether Sound Check levels them.
func runSpatialLoudness(envFile, songID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	api, sf, err := signIn(ctx, envFile)
	if err != nil {
		return err
	}
	song, err := applemusic.AMPResource[enhancedSong](ctx, api, sf.ID, "songs", songID, applemusic.AMPQuery{Extend: []string{"extendedAssetUrls"}})
	if err != nil {
		return fmt.Errorf("catalog song %s: %w", songID, err)
	}
	a := song.Attributes
	step("song", "id", song.ID, "name", fmt.Sprintf("%q", a.Name), "artist", fmt.Sprintf("%q", a.ArtistName), "audioTraits", a.AudioTraits)
	master := a.ExtendedAssetURLs.EnhancedHLS
	if master == "" {
		return fmt.Errorf("song %s has no extendedAssetUrls.enhancedHls", songID)
	}
	body, err := get(ctx, master)
	if err != nil {
		return fmt.Errorf("enhancedHls master: %w", err)
	}
	variants, err := hls.ParseMaster(body)
	if err != nil {
		return err
	}
	const stereo = "audio-stereo-256"
	var ref *fmp4.Loudness
	seen := map[string]bool{}
	type row struct {
		name  string
		codec string
		kbps  int
		l     fmp4.Loudness
	}
	var rows []row
	for _, v := range variants {
		if seen[v.Audio] {
			continue
		}
		seen[v.Audio] = true
		u, err := hls.Resolve(master, v.URI)
		if err != nil {
			return err
		}
		pl, err := fetchPlaylist(ctx, u)
		if err != nil || len(pl.Segments) == 0 || pl.Segments[0].Map == nil {
			step("rendition", "name", v.Audio, "skipped", fmt.Sprint(err))
			continue
		}
		m := pl.Segments[0].Map
		mu, err := hls.Resolve(u, m.URI)
		if err != nil {
			return err
		}
		init, err := getRange(ctx, mu, m.Range)
		if err != nil {
			step("rendition", "name", v.Audio, "init segment", err)
			continue
		}
		l, ok := fmp4.LoudnessOf(init)
		if !ok {
			step("rendition", "name", v.Audio, "codecs", v.Codecs, "loudness", "none in the init segment")
			continue
		}
		rows = append(rows, row{v.Audio, v.Codecs, v.Bandwidth / 1000, l})
		if v.Audio == stereo {
			ref = &rows[len(rows)-1].l
		}
	}
	for _, r := range rows {
		gain := 20 * math.Log10(soundcheck.FromLoudness(r.l))
		vs := "(no stereo rendition to compare)"
		if ref != nil {
			vs = fmt.Sprintf("%+.2f LU vs %s", r.l.Track-ref.Track, stereo)
		}
		peak := "no peak"
		if r.l.HasPeak {
			peak = fmt.Sprintf("%.2f dBTP", r.l.TruePeak)
		}
		step("rendition", "name", r.name, "codecs", r.codec, "kbps", r.kbps, "tlou", fmt.Sprintf("%.2f LUFS", r.l.Track), "peak", peak, "soundCheckGain", fmt.Sprintf("%+.2f dB", gain), "vs", vs)
	}
	return nil
}

func fetchPlaylist(ctx context.Context, u string) (*hls.Playlist, error) {
	body, err := get(ctx, u)
	if err != nil {
		return nil, err
	}
	return hls.Parse(body)
}

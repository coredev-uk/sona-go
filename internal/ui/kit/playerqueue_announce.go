package kit

import (
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// TrackAnnouncer is the track announcer (v0.2.0's TrackAnnouncer): it tells
// screen readers, politely and once, that a new track plays. The player bar
// and the mini player each hold one, as only the window that is shown is read.
// The zero value is ready. Main thread only; Watch keeps it current.
type TrackAnnouncer struct {
	// seen is the ID of the last track announced.
	seen string
	// failedID and failedErr are the track and Go's error code of the last
	// failure announced: empty while nothing fails.
	failedID  string
	failedErr string
}

// Watch announces what the playback state says, now and as it changes, for as
// long as the component calling it lasts (Announce, then AnnounceFailure).
// state reads the followed playback state (Playback.State).
func (a *TrackAnnouncer) Watch(state func() services.PlaybackState) {
	ui.WatchFunc(state, func(s, _ services.PlaybackState) {
		a.Announce(s)
		a.AnnounceFailure(s)
	}, nil)
}

// AnnouncedTrack is the track a track change should announce, or nil. seen is
// the ID of the last track announced. Only a different track that is playing
// counts: not while it loads, because what the snapshot says about the track
// (that it plays as a preview) is only sure once the engine has reported on
// it. The track restored paused at launch stays quiet until it plays, and
// play/pause, seeking and repeats of the same track stay quiet.
func AnnouncedTrack(seen string, s services.PlaybackState) *services.QueueItem {
	cur := s.Current
	if cur == nil || cur.ID == seen || s.State != store.StatePlaying {
		return nil
	}
	return cur
}

// Announce says that a new track plays: track changes only, never play/pause
// or seeking, and it says when the song plays as its 30-second preview. Call
// it with the playback state as it changes (Watch does), in a handler or
// where the window's context is current.
func (a *TrackAnnouncer) Announce(s services.PlaybackState) {
	c := ui.Current()
	t := AnnouncedTrack(a.seen, s)
	if t == nil {
		return
	}
	a.seen = t.ID
	c.Announce(TrackAnnouncement(t.Name, t.Artist, s.Preview))
}

// TrackAnnouncement is what is said when a song starts.
func TrackAnnouncement(name, artist string, preview bool) string {
	switch {
	case preview && artist != "":
		// translators: Said by screen readers when a song starts. A preview is Apple Music's 30-second clip of the song, not the full song.
		return i18n.T("Now playing a preview: {name} by {artist}", "name", name, "artist", artist)
	case preview:
		// translators: Said by screen readers when a song starts. A preview is Apple Music's 30-second clip of the song, not the full song.
		return i18n.T("Now playing a preview: {name}", "name", name)
	case artist != "":
		return i18n.T("Now playing: {name} by {artist}", "name", name, "artist", artist)
	}
	return i18n.T("Now playing: {name}", "name", name)
}

// FailureLine is what is said when the playing item failed to play.
func FailureLine(cur *services.QueueItem) string {
	if cur.Video {
		return i18n.T("Couldn't play this video.")
	}
	return i18n.T("Couldn't play this song. Press play to try again.")
}

// AnnounceFailure tells screen readers, politely and once, that the playing
// item failed (the line under the title is a status, but a screen reader
// reads a status only when it changes). Call it as Announce is called, after
// it.
func (a *TrackAnnouncer) AnnounceFailure(s services.PlaybackState) {
	c := ui.Current()
	if s.Current == nil || s.State != store.StateError || s.Error == "" || s.AuthRequired || s.NoCDM {
		a.failedID, a.failedErr = "", ""
		return
	}
	if a.failedID == s.Current.ID && a.failedErr == string(s.Error) {
		return
	}
	a.failedID, a.failedErr = s.Current.ID, string(s.Error)
	c.Announce(FailureLine(s.Current))
}

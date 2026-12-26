package kit

import (
	"context"
	"sync"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// PlaybackService is what Transport asks of PlaybackService
// (*services.PlaybackService).
type PlaybackService interface {
	Toggle(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, positionMs int64) error
	SetVolume(ctx context.Context, volume float64) error
}

// Transport is the playback command set the bar, the video view and the mini
// player share: play or pause, previous, next, seek and volume. Each command
// shows its result in the mirror at once (until Go's next snapshot) and runs
// the service off the main thread; a failure goes to Fail with what the
// command was doing, in the app's words. What Fail does (a toast, a notice)
// and which commands apply (the guards) stay with the caller.
type Transport struct {
	Svc  PlaybackService
	Play *store.Playback
	// Fail is called off the main thread with a failed command's title; nil
	// toasts it (ToastFailure).
	Fail func(what string, err error)
}

// run starts fn off the main thread.
func (t Transport) run(what string, fn func(ctx context.Context) error) {
	go func() {
		t.finish(what, fn(context.Background()))
	}()
}

// The commands each say what they were doing (the failure's title) as a
// literal, so the catalogue's extraction finds it.

// Toggle plays or pauses.
func (t Transport) Toggle() {
	t.run(i18n.T("Couldn't play or pause"), t.Svc.Toggle)
}

// Next skips to the next song.
func (t Transport) Next() {
	t.dropSeek()
	t.run(i18n.T("Couldn't skip"), t.Svc.Next)
}

// Prev goes back.
func (t Transport) Prev() {
	t.dropSeek()
	t.run(i18n.T("Couldn't go back"), t.Svc.Prev)
}

// SeekTo seeks to a position in what plays; now stamps the mirror's position.
// Seeks asked for while one is on its way collapse into the newest.
func (t Transport) SeekTo(pos time.Duration, now time.Time) {
	ms := pos.Milliseconds()
	at := now.UnixMilli()
	t.Play.Patch(func(s *services.PlaybackState) { s.PositionMs, s.At = ms, at })
	what, svc := i18n.T("Couldn't seek"), t.Svc
	t.senders().seek.Put(func() { t.finish(what, svc.Seek(context.Background(), ms)) })
}

// dropSeek drops a seek still waiting for the one before it: it was for the
// song being left, and would land in the next one.
func (t Transport) dropSeek() { t.senders().seek.Put(func() {}) }

// SeekBy seeks by delta from the live position, within the song. Nothing that
// plays, no length, or refuse reporting true (called once there is something
// to seek in; a guard that says why it refuses) leaves it alone.
func (t Transport) SeekBy(delta time.Duration, now time.Time, refuse func() bool) {
	s := t.Play.State()
	if s.Current == nil || (refuse != nil && refuse()) || s.DurationMs <= 0 {
		return
	}
	t.SeekTo(min(max(t.Play.Position()+delta, 0), time.Duration(s.DurationMs)*time.Millisecond), now)
}

// SetVolume sets the volume (clamped to 0…1) and shows it at once.
func (t Transport) SetVolume(v float64) {
	v = min(max(v, 0), 1)
	t.Play.Patch(func(s *services.PlaybackState) { s.Volume = v })
	what, svc := i18n.T("Couldn't change the volume"), t.Svc
	t.senders().volume.Put(func() { t.finish(what, svc.SetVolume(context.Background(), v)) })
}

// senders are the in-order senders of one mirror's seeks and volume changes.
type senders struct{ seek, volume store.Latest[func()] }

// allSenders holds the senders of each mirror: the bar, the video view and
// the mini player share a Playback, so their changes share a queue.
// Goroutines of their own would reach the service out of order, and the last
// write would not always be the final position or volume.
var allSenders sync.Map // *store.Playback → *senders

func (t Transport) senders() *senders {
	if q, ok := allSenders.Load(t.Play); ok {
		return q.(*senders)
	}
	call := func(f func()) { f() }
	q, _ := allSenders.LoadOrStore(t.Play, &senders{seek: store.Latest[func()]{Send: call}, volume: store.Latest[func()]{Send: call}})
	return q.(*senders)
}

// finish reports a failed command.
func (t Transport) finish(what string, err error) {
	if err == nil {
		return
	}
	if t.Fail == nil {
		ToastFailure(what, err)
		return
	}
	t.Fail(what, err)
}

// ToggleMute mutes, or returns to the volume before.
func (t Transport) ToggleMute() {
	if v := t.Play.State().Volume; v > 0 {
		t.Play.SetUnmuted(v)
		t.SetVolume(0)
		return
	}
	t.SetVolume(t.Play.Unmuted())
}

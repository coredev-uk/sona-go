package library

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
)

// now is the clock a release is compared with: the item players', which the
// kit's tiles read too.
func (l *library) now() time.Time {
	if l.env.Players != nil && l.env.Players.Now != nil {
		return l.env.Players.Now()
	}
	return time.Now()
}

// releaseClock has the tiles of albums that are not out yet made again when
// one comes out. A tile reads the clock as it is made (its "Out 19 Nov" badge
// and, once the album is out, its Play disc), so left alone it would say the
// same after the release as before: nothing syncs at that moment, and the
// albums are not read again. The clock is followed by the tiles' list; a
// timer for the soonest release ahead bumps it.
type releaseClock struct {
	l      *library
	c      *ui.Context
	tick   *ui.Signal[int]
	armed  time.Time // the release the timer is set for; zero for none
	cancel func()
}

// newReleaseClock is made with the tiles that follow it (in a component's
// body or a branch): its timer goes with them.
func (l *library) newReleaseClock() *releaseClock {
	rc := &releaseClock{l: l, c: ui.Current(), tick: ui.NewSignal(0)}
	ui.OnCleanup(func() {
		if rc.cancel != nil {
			rc.cancel()
		}
	})
	return rc
}

// now is the moment a tile of a is made at. It is followed, and it sets the
// timer when a's release is ahead.
func (rc *releaseClock) now(a *services.Album) time.Time {
	rc.tick.Get()
	now := rc.l.now()
	if a.Prerelease && a.ReleaseAt != 0 {
		if at := time.UnixMilli(a.ReleaseAt); at.After(now) {
			rc.arm(at, now)
		}
	}
	return now
}

// arm sets the timer for the release at, unless one is set for a release
// that comes first. It goes off a millisecond after, as a release is out
// from its moment on.
func (rc *releaseClock) arm(at, now time.Time) {
	if !rc.armed.IsZero() && !at.Before(rc.armed) {
		return
	}
	if rc.cancel != nil {
		rc.cancel()
	}
	rc.armed = at
	rc.cancel = rc.c.After(at.Sub(now)+time.Millisecond, func() {
		rc.armed, rc.cancel = time.Time{}, nil
		rc.tick.Set(rc.tick.Peek() + 1)
	})
}

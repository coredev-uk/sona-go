package kit

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// recordingSvc records the commands a Transport sends, in order.
type recordingSvc struct {
	mu   sync.Mutex
	got  []string
	done chan struct{}
	err  error
}

func newRecordingSvc() *recordingSvc { return &recordingSvc{done: make(chan struct{}, 4096)} }

func (r *recordingSvc) record(s string) error {
	r.mu.Lock()
	r.got = append(r.got, s)
	r.mu.Unlock()
	r.done <- struct{}{}
	return r.err
}

func (r *recordingSvc) Toggle(context.Context) error { return r.record("toggle") }
func (r *recordingSvc) Next(context.Context) error   { return r.record("next") }
func (r *recordingSvc) Prev(context.Context) error   { return r.record("prev") }
func (r *recordingSvc) Seek(_ context.Context, ms int64) error {
	return r.record("seek " + time.Duration(ms*int64(time.Millisecond)).String())
}

func (r *recordingSvc) SetVolume(_ context.Context, v float64) error {
	return r.record("volume " + time.Duration(v*float64(time.Second)).String())
}

func (r *recordingSvc) wait(t *testing.T, n int) []string {
	t.Helper()
	for range n {
		select {
		case <-r.done:
		case <-time.After(5 * time.Second):
			t.Fatal("the service was not called")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	got := slices.Clone(r.got)
	slices.Sort(got) // the commands run on goroutines: no order
	return got
}

// volumeCommand is what the service records for SetVolume(v).
func volumeCommand(v float64) string {
	return "volume " + time.Duration(v*float64(time.Second)).String()
}

func (r *recordingSvc) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.got)
}

// waitLast waits until the service has recorded want as its latest command.
func (r *recordingSvc) waitLast(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		last := ""
		if n := len(r.got); n > 0 {
			last = r.got[n-1]
		}
		r.mu.Unlock()
		if last == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the service's last command is not %q: %v", want, r.got)
}

func transportOver(svc PlaybackService, fail func(string, error)) (Transport, *store.Playback) {
	play := store.NewPlayback(store.NewBus(nil), nil)
	s := store.EmptyState()
	s.State, s.Current, s.DurationMs, s.Volume = store.StatePlaying, &services.QueueItem{ID: "i.1"}, 200_000, 0.6
	play.Seed(s, services.QueueState{Index: -1})
	return Transport{Svc: svc, Play: play, Fail: fail}, play
}

func TestTransportShowsSeekAndVolumeAtOnceAndClamps(t *testing.T) {
	svc := newRecordingSvc()
	tr, play := transportOver(svc, nil)
	now := time.UnixMilli(5_000)

	tr.SeekTo(90*time.Second, now)
	if s := play.State(); s.PositionMs != 90_000 || s.At != 5_000 {
		t.Errorf("the mirror shows position %d at %d, want 90000 at 5000", s.PositionMs, s.At)
	}
	tr.SetVolume(1.7)
	if v := play.State().Volume; v != 1 {
		t.Errorf("volume %v, want it clamped to 1", v)
	}
	if got := svc.wait(t, 2); !slices.Equal(got, []string{"seek 1m30s", "volume 1s"}) {
		t.Errorf("service got %v", got)
	}
}

func TestTransportSeekByStaysWithinTheSongAndAsksTheGuard(t *testing.T) {
	svc := newRecordingSvc()
	tr, play := transportOver(svc, nil)
	now := time.UnixMilli(0)
	play.Patch(func(s *services.PlaybackState) { s.State = store.StatePaused; s.PositionMs = 195_000 })

	tr.SeekBy(30*time.Second, now, nil)
	svc.wait(t, 1) // seeks that queue up collapse into the newest
	tr.SeekBy(-300*time.Second, now, nil)
	refused := 0
	tr.SeekBy(10*time.Second, now, func() bool { refused++; return true })
	play.Patch(func(s *services.PlaybackState) { s.DurationMs = 0 })
	tr.SeekBy(10*time.Second, now, nil) // no length: nothing to seek in

	if got := svc.wait(t, 1); !slices.Equal(got, []string{"seek 0s", "seek 3m20s"}) {
		t.Errorf("service got %v, want a seek to the end and one to the start", got)
	}
	if refused != 1 {
		t.Errorf("the guard was asked %d times, want 1", refused)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if len(svc.got) != 2 {
		t.Errorf("service got %v, want only the two seeks", svc.got)
	}
}

// A held arrow key seeks many times: the song ends up where the last one said.
func TestTransportSeeksReachTheServiceInOrderNewestLast(t *testing.T) {
	svc := newRecordingSvc()
	tr, _ := transportOver(svc, nil)
	for i := 1; i <= 200; i++ {
		tr.SeekTo(time.Duration(i)*time.Second, time.UnixMilli(0))
	}
	svc.waitLast(t, "seek 3m20s")
	svc.mu.Lock()
	defer svc.mu.Unlock()
	prev := time.Duration(-1)
	for _, g := range svc.got {
		d, err := time.ParseDuration(strings.TrimPrefix(g, "seek "))
		if err != nil || d <= prev {
			t.Fatalf("seeks reached the service out of order: %v", svc.got)
		}
		prev = d
	}
}

// slowSeeks is a service whose seeks wait for release.
type slowSeeks struct {
	*recordingSvc
	started, release chan struct{}
}

func (s *slowSeeks) Seek(ctx context.Context, ms int64) error {
	s.started <- struct{}{}
	<-s.release
	return s.recordingSvc.Seek(ctx, ms)
}

// A seek still waiting as the song is skipped was for that song: it never
// reaches the next one.
func TestTransportSkippingDropsAWaitingSeek(t *testing.T) {
	for name, skip := range map[string]func(Transport){"next": Transport.Next, "prev": Transport.Prev} {
		t.Run(name, func(t *testing.T) {
			svc := &slowSeeks{newRecordingSvc(), make(chan struct{}, 8), make(chan struct{})}
			tr, _ := transportOver(svc, nil)
			tr.SeekTo(10*time.Second, time.UnixMilli(0))
			<-svc.started
			tr.SeekTo(20*time.Second, time.UnixMilli(0)) // waits for the first
			skip(tr)
			svc.wait(t, 1) // the skip does not wait for the seek
			close(svc.release)
			svc.wait(t, 1)
			// A seek of the new song goes out next, with nothing before it.
			tr.SeekTo(5*time.Second, time.UnixMilli(0))
			if got, want := svc.wait(t, 1), []string{name, "seek 10s", "seek 5s"}; !slices.Equal(got, want) {
				t.Errorf("service got %v, want %v", got, want)
			}
		})
	}
}

func TestTransportMuteRemembersTheVolumeBefore(t *testing.T) {
	svc := newRecordingSvc()
	tr, play := transportOver(svc, nil)
	tr.ToggleMute()
	if v := play.State().Volume; v != 0 {
		t.Fatalf("muted volume %v", v)
	}
	tr.ToggleMute()
	if v := play.State().Volume; v != 0.6 {
		t.Errorf("unmuted volume %v, want the 0.6 before the mute", v)
	}
	// Volume changes that queue up collapse into the newest, which goes out last.
	svc.waitLast(t, "volume 600ms")
}

func TestTransportVolumeReachesTheServiceInOrderNewestLast(t *testing.T) {
	svc := newRecordingSvc()
	tr, play := transportOver(svc, nil)
	for i := 1; i <= 200; i++ {
		tr.SetVolume(float64(i) / 200)
	}
	if v := play.State().Volume; v != 1 {
		t.Fatalf("mirror volume %v, want 1", v)
	}
	svc.waitLast(t, "volume 1s")
	svc.mu.Lock()
	defer svc.mu.Unlock()
	prev := time.Duration(-1)
	for _, g := range svc.got {
		d, err := time.ParseDuration(strings.TrimPrefix(g, "volume "))
		if err != nil || d <= prev {
			t.Fatalf("volumes reached the service out of order: %v", svc.got)
		}
		prev = d
	}
}

func TestTransportFailureGoesToFailWithTheCommandsTitle(t *testing.T) {
	svc := newRecordingSvc()
	svc.err = errors.New("boom")
	failed := make(chan string, 4)
	tr, _ := transportOver(svc, func(what string, err error) {
		if err != svc.err {
			t.Errorf("failure carried %v", err)
		}
		failed <- what
	})
	tr.Toggle()
	tr.Next()
	tr.Prev()
	var got []string
	for range 3 {
		select {
		case w := <-failed:
			got = append(got, w)
		case <-time.After(5 * time.Second):
			t.Fatalf("only %v failed", got)
		}
	}
	slices.Sort(got)
	if want := []string{"Couldn't go back", "Couldn't play or pause", "Couldn't skip"}; !slices.Equal(got, want) {
		t.Errorf("failure titles %v, want %v", got, want)
	}
}

package kit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/privatemode"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// toasted runs fn, which raises toasts off the main thread, and returns the
// texts the Toaster shows.
func toasted(t *testing.T, fn func(), want ...string) *ui.Tester {
	t.Helper()
	tt := controlsTester(t, 600, 300, func() { Toaster() })
	CloseToast("")
	fn()
	// The toast is raised by a goroutine after its service call: poll until it
	// shows.
	for deadline := time.Now().Add(hangGuard); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		tt.Frame()
		ok := true
		for _, w := range want {
			ok = ok && tt.HasText(w)
		}
		if ok {
			return tt
		}
		tt.Advance(50 * time.Millisecond)
	}
	t.Fatalf("no toast with %q: %q", want, tt.Texts())
	return tt
}

func TestSetPrivateWritesTheAnswerAndToastsAFailure(t *testing.T) {
	// The answer is written from the call's goroutine and woken through the
	// Poster, which runs here, as the app's runs it on the main thread.
	mt := newMainThread()
	cl := store.NewClient(mt.post)
	setPrivate(cl, func(on bool) (services.PrivateState, error) {
		return services.PrivateState{On: on, Source: "setting", Saved: on}, nil
	}, true)
	mt.run(t, 1) // the wake-up: the answer is in the mirror by then
	if s, ok := store.Peek[services.PrivateState](cl, store.KeyPrivate); !ok || !s.On {
		t.Fatalf("the answer was not written to the mirror: %+v %v", s, ok)
	}
	for _, c := range []struct {
		on    bool
		title string
	}{{true, "Couldn't turn on private listening"}, {false, "Couldn't turn off private listening"}} {
		toasted(t, func() {
			setPrivate(cl, func(bool) (services.PrivateState, error) {
				return services.PrivateState{}, privatemode.ErrForced
			}, c.on)
		}, c.title)
	}
}

func TestRetryCDMToastsAFailure(t *testing.T) {
	toasted(t, func() { RetryCDMWith(func() error { return errors.New("x") }, nil) }, "Couldn't start the Widevine download")
}

type fakeReminders struct {
	mu   sync.Mutex
	sets []string
	fail error
}

func (f *fakeReminders) Set(_ context.Context, id, msg string) (services.Reminder, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets = append(f.sets, id+"|"+msg)
	return services.Reminder{}, f.fail
}

func (f *fakeReminders) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets = append(f.sets, "remove "+id)
	return f.fail
}

func TestSetReminderSendsTheNotificationWordsAndToasts(t *testing.T) {
	album := services.Album{CatalogID: "1700", Name: "Out Soon", Artist: "An Artist"}
	f := &fakeReminders{}
	toasted(t, func() { setReminder(f, album, true) }, "You'll be reminded when “Out Soon” is out")
	f.mu.Lock()
	if len(f.sets) != 1 || f.sets[0] != "1700|Out now · An Artist" {
		t.Errorf("Set got %v", f.sets)
	}
	f.mu.Unlock()
	toasted(t, func() { setReminder(f, album, false) }, "You won't be reminded about “Out Soon”")
	f.fail = errors.New("db")
	toasted(t, func() { setReminder(f, album, true) }, "Couldn't set the reminder")
	toasted(t, func() { setReminder(f, album, false) }, "Couldn't remove the reminder")
}

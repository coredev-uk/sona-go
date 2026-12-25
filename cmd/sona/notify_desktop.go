//go:build darwin || windows

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/egoist/mygo"

	"github.com/coredev-uk/sona-go/internal/desktop/notify"
	"github.com/coredev-uk/sona-go/internal/services"
)

// note is one notification as MyGo shows it: a title, a text, silence or the
// system sound, a click, and the buttons, which only macOS shows. It has no
// artwork.
type note struct {
	ID, Title, Body string
	Silent          bool
	OnClick         func()
	Buttons         []mygo.NotificationAction
	OnButton        func(id string)
}

// notificationCenter is MyGo's notifications (UNUserNotificationCenter on
// macOS, notification-area balloons on Windows), and a fake in the tests.
type notificationCenter interface {
	// Show shows n, replacing the notification of the same ID, and returns
	// what removes it. On macOS it waits for the user's answer to the
	// system's first "allow notifications?" question, and fails with
	// mygo.ErrNotificationsDenied when it is no.
	Show(ctx context.Context, n note) (remove func(), err error)
	// OnWillQuit calls fn as the app quits, while MyGo can still remove
	// notifications.
	OnWillQuit(fn func()) (off func())
}

type mygoCenter struct{}

func (mygoCenter) Show(ctx context.Context, n note) (func(), error) {
	m := mygo.NewNotification(mygo.NotificationOptions{ID: n.ID, Title: n.Title, Body: n.Body, Silent: n.Silent, Actions: n.Buttons})
	m.OnClick(n.OnClick)
	m.OnAction(n.OnButton)
	if err := m.ShowContext(ctx); err != nil {
		return nil, err
	}
	return m.Close, nil
}

func (mygoCenter) OnWillQuit(fn func()) func() {
	return mygo.App.OnWillQuit(func(*mygo.QuitEvent) { fn() })
}

// desktopNotifier shows Sona's notifications through MyGo's Notification:
// on macOS UNUserNotificationCenter, which needs the app bundle (Sona.app);
// on Windows a notification-area balloon, which Windows 10 and later show as
// a toast. Of a notify.Notification the Summary, the Body, the Urgency and
// the click (reported as notify.DefaultAction) arrive, and on macOS the other
// Actions, as buttons (Platform.NotificationButtons): Windows' balloons have
// none. Neither carries Sona's artwork, which Platform.PlainNotifications
// tells Settings.
//
// One Notifier is one notification the system replaces in place: it shows
// under one identifier, so each Show replaces the one before, and every
// Notifier has its own (each release reminder keeps its own).
type desktopNotifier struct {
	center   notificationCenter
	id       string
	onAction func(key string)

	mu      sync.Mutex
	remove  func() // removes the last Show's; nil when none is shown
	closed  bool
	offQuit func() // the quit hook of a track notification; nil without one
}

// newNotifier is services.Platform.Notifications on macOS and Windows. On
// macOS the first notification asks the user whether to allow them; until
// they answer, Show waits (or ends with its ctx).
func newNotifier(c notificationCenter, onAction func(key string)) (*desktopNotifier, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, fmt.Errorf("notify: identifier: %w", err)
	}
	return &desktopNotifier{center: c, id: "dev.coredev.Sona.notification." + hex.EncodeToString(b[:]), onAction: onAction}, nil
}

// openNotifier is newNotifier over MyGo's notifications, where there are
// any (on macOS, only from Sona.app).
func openNotifier(_ context.Context, onAction func(key string)) (services.Notifier, error) {
	if !mygo.NotificationsSupported() {
		return nil, fmt.Errorf("notifications aren't available here: %w", errors.ErrUnsupported)
	}
	return newNotifier(mygoCenter{}, onAction)
}

// Show replaces the notification on screen with msg. A track notification
// (low urgency) is silent and goes when Sona quits, as the Linux one is
// dismissed; a reminder the user asked for (normal urgency) plays the
// system's sound and stays. It fails with services.ErrNotificationsDenied
// when the system lets Sona show none.
func (n *desktopNotifier) Show(ctx context.Context, msg notify.Notification) error {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return os.ErrClosed
	}
	if msg.Urgency == notify.UrgencyLow && n.offQuit == nil {
		// MyGo can't remove a notification once its loop has stopped, which
		// is when the services close their notifier: do it as the app quits.
		n.offQuit = n.center.OnWillQuit(func() { _ = n.Dismiss(context.Background()) })
	}
	n.mu.Unlock()

	var buttons []mygo.NotificationAction
	for _, a := range msg.Actions {
		if a.Key != notify.DefaultAction { // the click
			buttons = append(buttons, mygo.NotificationAction{ID: a.Key, Title: a.Label})
		}
	}
	remove, err := n.center.Show(ctx, note{
		ID: n.id, Title: msg.Summary, Body: msg.Body,
		Silent:   msg.Urgency == notify.UrgencyLow,
		OnClick:  func() { n.report(notify.DefaultAction) },
		Buttons:  buttons,
		OnButton: n.report,
	})
	if err != nil {
		if errors.Is(err, mygo.ErrNotificationsDenied) {
			return fmt.Errorf("%w: %w", services.ErrNotificationsDenied, err)
		}
		return err
	}
	n.mu.Lock()
	n.remove = remove
	n.mu.Unlock()
	return nil
}

// report tells of the click on a notification or of one of its buttons, by
// its action's key (on the main thread), until Close.
func (n *desktopNotifier) report(key string) {
	n.mu.Lock()
	closed := n.closed
	n.mu.Unlock()
	if !closed {
		n.onAction(key)
	}
}

// Dismiss removes the notification from the screen (and, on macOS, from
// Notification Center).
func (n *desktopNotifier) Dismiss(context.Context) error {
	n.mu.Lock()
	remove := n.remove
	n.remove = nil
	n.mu.Unlock()
	if remove != nil {
		remove()
	}
	return nil
}

// Close stops reporting clicks and buttons.
func (n *desktopNotifier) Close() {
	n.mu.Lock()
	n.closed = true
	off := n.offQuit
	n.offQuit = nil
	n.mu.Unlock()
	if off != nil {
		off()
	}
}

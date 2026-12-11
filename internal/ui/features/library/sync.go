package library

import (
	"context"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/account"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// syncStore is v0.2.0's useSync: library sync progress from sync:progress
// and sync:done, for the sidebar indicator and the empty states. Events
// arrive on the main thread; a SyncStatus answer is applied on it too, and
// dropped when an event arrived since it was asked for.
type syncStore struct {
	mu      sync.Mutex
	running bool
	// current is the domain being synced and how far it is.
	current *services.SyncProgress
	last    *services.SyncDone
	// events counts the sync:progress and sync:done events that arrived.
	events int
	// ver is what the views follow: every change bumps it (main thread).
	ver store.Version
}

func (s *syncStore) progress(p services.SyncProgress) {
	s.mu.Lock()
	s.running, s.current = true, &p
	s.events++
	s.mu.Unlock()
	s.ver.Bump() // outside the lock: what follows reads the state
}

func (s *syncStore) done(d services.SyncDone) {
	s.mu.Lock()
	s.running, s.current, s.last = false, nil, &d
	s.events++
	s.mu.Unlock()
	s.ver.Bump()
}

// count is how many events have arrived: what a request notes before it
// asks Go for the status.
func (s *syncStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.events
}

// snapshot applies a SyncStatus answer requested when events was at: once
// any event has arrived since, the events carry the newer state and the
// answer is dropped. running true keeps the current domain, false clears it.
func (s *syncStore) snapshot(running bool, at int) {
	s.mu.Lock()
	if s.events != at || s.running == running {
		s.mu.Unlock()
		return
	}
	s.running = running
	if !running {
		s.current = nil
	}
	s.mu.Unlock()
	s.ver.Bump()
}

// state is a copy of what the views read. Followed.
func (s *syncStore) state() (running bool, current *services.SyncProgress, last *services.SyncDone, events int) {
	s.ver.Track()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running, s.current, s.last, s.events
}

// syncStatus is the useSyncStatus query: every answer also brings the sync
// store up to date (unless a sync event overtook it), so the indicator
// follows Go at start-up and whenever the status is refetched.
func (l *library) syncStatus() store.Result[services.SyncStatus] {
	return store.Use(l.env.Queries, keySync, func(ctx context.Context) (services.SyncStatus, error) {
		at := l.sync.count()
		st, err := l.lib.SyncStatus(ctx)
		if err == nil {
			l.env.Post(func() { l.sync.snapshot(st.Running, at) })
		}
		return st, err
	})
}

// authStatus is the account query the library's states read.
func (l *library) authStatus() store.Result[services.AuthStatus] {
	return store.UseAuth(l.env.Queries, l.env.Core)
}

// syncNow starts a library sync (the indicator's Sync now).
func (l *library) syncNow() {
	l.run(i18n.T("Couldn't start a library sync"), func(context.Context) error { return l.lib.Sync() }, nil)
}

// syncingText is the line for a domain being synced: one message per
// domain, so the noun is never spliced into the sentence.
func syncingText(domain string) string {
	switch domain {
	case "artists":
		return i18n.T("Syncing artists")
	case "albums":
		return i18n.T("Syncing albums")
	case "songs":
		return i18n.T("Syncing songs")
	case "playlists":
		return i18n.T("Syncing playlists")
	case "playlist-tracks":
		return i18n.T("Syncing playlist songs")
	case "ratings":
		return i18n.T("Syncing loves")
	case "music-videos":
		return i18n.T("Syncing music videos")
	}
	return i18n.T("Syncing {domain}", "domain", domain)
}

// syncPhase is what the sidebar's sync line shows, for the announcements.
type syncPhase int

const (
	syncIdle syncPhase = iota
	syncRunning
	syncFailed
)

// announceSync is the library's slot in the sidebar, which makes nothing: it
// reads out a change of the sync's phase (it starts, it ends, it fails). The
// count moving inside a domain is not read out, which is why the line is a
// labelled group and not a status: MyGo reads a status whole every time its
// text changes (the count, the domain, "Synced 2 minutes ago"). The first
// phase is only recorded.
func (l *library) announceSync() {
	c := ui.Current()
	type phase struct {
		kind    syncPhase
		success int64
	}
	seen := false
	ui.Watch(func() phase {
		v := l.syncNowView()
		switch {
		case !v.account:
			return phase{}
		case v.running:
			return phase{kind: syncRunning}
		case v.failed:
			return phase{kind: syncFailed}
		}
		return phase{success: v.lastSuccess}
	}, func(now, prev phase) {
		changed := seen && now.kind != prev.kind
		seen = true
		if !changed {
			return
		}
		text := ""
		switch {
		case now.kind == syncRunning:
			text = i18n.T("Syncing your library")
		case now.kind == syncFailed:
			text = i18n.T("Library sync failed")
		case now.success > 0:
			text = i18n.T("Synced {synced}", "synced", i18n.RelativeTime(time.UnixMilli(now.success), time.Now()))
		}
		if text != "" {
			c.Announce(text)
		}
	})
}

// syncView is what the library sync is doing now, for the notification
// centre's bell, its row and its foot line.
type syncView struct {
	// account: there is an account to sync; nothing shows without one.
	account     bool
	running     bool
	failed      bool
	current     *services.SyncProgress
	last        *services.SyncDone
	lastSuccess int64
}

func (l *library) syncNowView() syncView {
	auth := l.authStatus()
	status := l.syncStatus()
	if !auth.HasData || !account.HasAccount(auth.Data.State) {
		return syncView{}
	}
	v := syncView{account: true}
	v.running, v.current, v.last, _ = l.sync.state()
	v.failed = v.last != nil && !v.last.OK && v.last.ErrorCode != services.CodeCancelled
	v.lastSuccess = status.Data.LastSuccess
	if v.last != nil && v.last.OK {
		v.lastSuccess = v.last.FinishedAt
	}
	return v
}

// syncLine is a running sync's words: the domain, how far ("812 of 2,040")
// and the fraction done (0 until the first count arrives).
func syncLine(current *services.SyncProgress) (text, count string, done float64) {
	text = i18n.T("Syncing your library")
	if current != nil {
		text = syncingText(current.Domain)
		if current.Total > 0 {
			count = i18n.T("{done} of {total}", "done", i18n.FormatNumber(float64(current.Done)), "total", i18n.FormatNumber(float64(current.Total)))
			done = min(1, float64(current.Done)/float64(current.Total))
		}
	}
	return text, count, done
}

// syncActivity is the library sync's part of the notification centre: a
// running sync is the bell's bar and a row with its domain, count and bar; a
// failed one is the bell's danger dot and a row with Try again; the panel's
// foot says when the library last synced, with Sync now. Nothing here moves
// on its own: the count and the bars move only when Go reports some.
func (l *library) syncActivity() *module.Activity {
	return &module.Activity{Status: l.syncState, Build: l.syncRow, Foot: l.syncFoot}
}

// syncState is the Activity's Status.
func (l *library) syncState() module.ActivityStatus {
	v := l.syncNowView()
	if !v.account {
		return module.ActivityStatus{}
	}
	st := module.ActivityStatus{Shown: v.running || v.failed, Busy: v.running, Alert: v.failed}
	if v.running {
		text, count, done := syncLine(v.current)
		st.Progress, st.Label = done, text
		if count != "" {
			// translators: The notification bell's name while the library syncs: "Syncing songs, 812 of 2,040".
			st.Label = i18n.T("{what}, {count}", "what", text, "count", count)
		}
	}
	return st
}

// syncRow is the Activity's row: the running sync, or the failed one. Made
// once while the status says there is one; the row follows the sync.
func (l *library) syncRow() {
	kit.ActivityRow("library:sync", func() kit.ActivitySpec {
		v := l.syncNowView()
		switch {
		case v.running:
			text, count, done := syncLine(v.current)
			return kit.ActivitySpec{
				Icon: "refresh-cw", Title: text, Count: count, Progress: &done, ProgressLabel: i18n.T("Library sync"),
			}
		case v.failed:
			return kit.ActivitySpec{
				Icon: "circle-alert", Alert: true, Title: i18n.T("Library sync failed"), Detail: i18n.ErrorText(v.last.ErrorCode),
				Action: i18n.T("Try again"), OnAction: l.syncNow,
			}
		}
		return kit.ActivitySpec{}
	})
}

// syncFoot is the panel's foot line while no sync runs or failed: when the
// library last synced, after a --positive dot, and Sync now.
func (l *library) syncFoot() {
	idle := func() bool {
		v := l.syncNowView()
		return v.account && !v.running && !v.failed
	}
	ui.Show(idle, func() {
		theme.Hairline().Style(style.Margin(8, 0, 0, 0))
		synced := func() int64 { return l.syncNowView().lastSuccess }
		ui.Row().Key("library:sync-foot").Style(style.Width(style.Fill), style.Padding(8, 4, 0, 8), style.Gap(8), style.Align(style.Center)).
			Role(ui.RoleGroup).Label(i18n.T("Library sync")).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				ui.Show(func() bool { return synced() > 0 }, func() {
					ui.Box().Key("ok").Style(style.Width(6), style.Height(6), style.Radius(3), style.NoShrink(true), style.Background(theme.C("positive")))
				})
				theme.Text(func() string {
					if at := synced(); at > 0 {
						return i18n.T("Synced {synced}", "synced", i18n.RelativeTime(time.UnixMilli(at), time.Now()))
					}
					return i18n.T("Library not synced yet")
				}, "meta").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			kit.Button(i18n.T("Sync now"), kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeSM}).Key("sync-now").OnClick(l.syncNow)
		})
	})
}

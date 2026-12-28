// Package player is the player bar: the playing song's cover, title and
// artist, the transport, the seek bar and the volume, across the bottom of
// the window, and the shortcuts for what the bar does. The queue, lyrics,
// Now Playing and the video view are other features.
//
// Every command goes through services.PlaybackService, off the main
// thread, and its failure comes back as a toast worded by i18n.ErrorText.
// The bar draws what store.Playback mirrors; it keeps no playback state of
// its own besides the seek bar's drag.
package player

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// transport is what the bar asks of the playback service
// (*services.PlaybackService).
type transport interface {
	Toggle(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, positionMs int64) error
	SetVolume(ctx context.Context, volume float64) error
	SetShuffle(on bool)
	SetRepeat(mode string) error
	SetAutoPlay(on bool) error
	SetSleep(mode string, minutes int) error
	Jump(ctx context.Context, index int) error
	Remove(ctx context.Context, index int) error
	Move(from, to int) error
	MoveNext(from int) error
	MoveToEnd(from int) error
	Clear()
	kit.QueueService
}

// player is the feature's state.
type player struct {
	env *module.Env
	svc transport
	// tr is the playback commands the bar, the keys and the lyrics share.
	tr kit.Transport
	// volume reports whether Sona sets the playback volume here
	// (PlatformService capabilities).
	volume func() bool
	now    func() time.Time
	// volWheel turns the scrolling over the mute button and the slider into
	// volume changes (kit.VolumeWheel).
	volWheel kit.VolumeWheel
	// station reads a station's page (RadioService.Station): the bar and
	// Now Playing take a live station's programme from its schedule.
	station func(ctx context.Context, id string) (services.StationDetail, error)

	// seek is the bar's seek bar and its drag, stageSeek Full-Screen Lyrics'
	// scrubber (bar.go, seekPad): each its own, so the drags are not mixed.
	// Both are made where their view is.
	seek      *seekPad
	stageSeek *seekPad
	// curM is the playing item, which wakes its readers only when the item
	// itself changes (not for each snapshot of the position).
	curM *ui.Memo[*services.QueueItem]
	// qv is the queue as the panels show it (queue_ui.go).
	qv *ui.Memo[queueView]

	// ui is the panels' state (view.go); np is Now Playing's (nowplaying_state.go).
	ui *view
	np nowPlayingState
	// queue is the queue panel's own state (queue_*.go).
	queue queueUI
	// sleepUI is the sleep timer's state (sleep_*.go).
	sleep sleepUI
	// coverBtn, lyricsBtn and videoBtn are the bar's controls that open Now
	// Playing, its lyrics and the video view: the focus returns to them on close.
	coverBtn, lyricsBtn, videoBtn ui.Element
	// menus are the playing item's action menus (playing_menu.go): the
	// bar's song, Now Playing's cover, title and "More" button, and
	// the queue's Now playing row.
	menus struct{ bar, np, queue *kit.ActionMenus }
	// announce is the track announcer (kit.TrackAnnouncer).
	announce kit.TrackAnnouncer

	// failed are the command failures waiting to be shown (toasts): the bar
	// shows them as they arrive.
	failed *ui.Signal[[]failure]
}

// failure is a command that failed: what it was, and Go's error code.
type failure struct {
	what string
	code services.ErrorCode
}

// New is the player bar's module.
func New(env *module.Env) module.Module {
	pb := services.Service[services.PlaybackService](env.Core)
	plat := services.Service[services.PlatformService](env.Core)
	p := newPlayer(env, pb, func() bool { return plat.Capabilities().Playback.Volume })
	p.np.queueView = p.upNext
	p.np.rating = func(cur *services.QueueItem) { p.ratingButtons(cur, false) }
	return module.Module{
		ID:        "player",
		Shortcuts: append(p.shortcuts(), p.nowPlayingShortcuts()...),
		Actions:   p.actions(),
		Slots: module.Slots{
			Bottom: p.bar, Aside: p.queueAside, Overlay: p.overlaySlot(),
			Layer: p.roomLayer, LayerOpen: p.roomOpen,
		},
		Init: p.init,
	}
}

func newPlayer(env *module.Env, svc transport, volume func() bool) *player {
	p := &player{env: env, svc: svc, volume: volume, now: time.Now, ui: newView(), failed: ui.NewSignalFunc[[]failure](nil, nil)}
	p.queue.lists = [2]*queueList{newQueueList(), newQueueList()}
	p.qv = ui.NewMemoFunc(p.computeQueueView, sameQueueView)
	p.curM = ui.NewMemoFunc(func() *services.QueueItem { return env.Play.State().Current }, sameItem)
	p.tr = kit.Transport{Svc: svc, Play: env.Play, Fail: p.fail}
	p.station = func(ctx context.Context, id string) (services.StationDetail, error) {
		if env.Core == nil {
			return services.StationDetail{}, errors.ErrUnsupported
		}
		return services.Service[services.RadioService](env.Core).Station(ctx, id)
	}
	return p
}

// run starts a command off the main thread; its failure is shown as a toast
// titled what.
func (p *player) run(what func() string, fn func(ctx context.Context) error) {
	title := what()
	go func() {
		if err := fn(context.Background()); err != nil {
			p.fail(title, err)
		}
	}()
}

// fail queues a failure for the bar to show, on the main thread.
func (p *player) fail(what string, err error) {
	f := failure{what: what, code: services.CodeOf(err)}
	p.env.Post(func() {
		p.failed.Set(append(slices.Clone(p.failed.Peek()), f))
	})
}

// toasts shows the failures as they arrive: the command in the title, the
// code's words below. Call it once, in the bar.
func (p *player) toasts() {
	c := ui.Current()
	ui.WatchFunc(p.failed.Get, func(failed, _ []failure) {
		if len(failed) == 0 {
			return
		}
		p.failed.Set(nil)
		for _, f := range failed {
			c.AddToast(ui.Toast{ID: f.what, Title: f.what, Description: i18n.ErrorText(f.code), Type: "error"})
		}
	}, nil)
}

// seekBy seeks by delta from the live position, unless the song cannot seek
// (a live station), which is said.
func (p *player) seekBy(delta time.Duration) {
	p.tr.SeekBy(delta, p.now(), func() bool { return p.refuse(ctlSeek) })
}

func (p *player) toggleShuffle() {
	s := p.env.Play.State()
	if s.Current == nil || p.refuse(ctlShuffle) {
		return
	}
	on := !s.Shuffle
	p.env.Play.Patch(func(s *services.PlaybackState) { s.Shuffle = on })
	p.run(func() string { return i18n.T("Couldn't change shuffle") }, func(context.Context) error {
		p.svc.SetShuffle(on)
		return nil
	})
}

// nextRepeat is off → all → one → off.
func nextRepeat(mode string) string {
	switch mode {
	case "off":
		return "all"
	case "all":
		return "one"
	}
	return "off"
}

func (p *player) cycleRepeat() {
	s := p.env.Play.State()
	if s.Current == nil || p.refuse(ctlRepeat) {
		return
	}
	mode := nextRepeat(s.Repeat)
	if s.Repeat == "all" {
		// all→one changes the name but not the checked state, which is all
		// VoiceOver hears of a toggle: say it.
		ui.Current().Announce(i18n.T("Repeat one"))
	}
	p.env.Play.Patch(func(s *services.PlaybackState) { s.Repeat = mode })
	p.run(func() string { return i18n.T("Couldn't change repeat") }, func(context.Context) error { return p.svc.SetRepeat(mode) })
}

// init subscribes (v0.2.0's index.ts eventHandlers): a new track on
// playback:state invalidates the library's "recent" queries, and a new music
// video opens the video view.
func (p *player) init() {
	var last string
	var lastUID uint64
	store.On(p.env.Bus, services.EventPlaybackState, func(s services.PlaybackState) {
		id := ""
		if s.Current != nil {
			id = s.Current.ID
		}
		if id != "" && id != last {
			p.env.Queries.Invalidate(store.KeyLibraryRecent)
		}
		last = id
		if s.Current == nil {
			lastUID = 0
			return
		}
		// A music video that starts (the queue reaching one) shows its picture;
		// one that is paused, failed or restored does not (v0.2.0's index.ts).
		starting := s.State == store.StateLoading || s.State == store.StatePlaying
		if s.Current.Video && s.Current.UID != lastUID && starting && p.env.Video != nil {
			p.env.Video.Open()
		}
		lastUID = s.Current.UID
	})
}

// upNext is the Now Playing view's Up next pane: the list, then its foot,
// the summary (leave closes the view as a station link is followed) and the
// queue's tools.
func (p *player) upNext(leave func()) {
	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
		p.queueList(true)
		paneRule()
		ui.Row().Style(style.Width(style.Fill), style.Height(paneFootH), style.NoShrink(true), style.Gap(8), style.Padding(0, 0, 0, paneInset), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { p.queueSummary(leave) })
			p.queueTools()
		})
	})
}

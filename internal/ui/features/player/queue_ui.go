package player

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// queueDropID is the queue's id as a drag origin (DragOrigin.List) and as a
// drop target.
const queueDropID = "queue"

// queueUI is the queue panel's own state (QueuePanel.tsx's hooks): the move
// waiting to be announced, the row menu and the roving focus. The panel beside
// the page and Now Playing's Up next pane each have a list state of their
// own; only one is on screen at a time, so the rest is shared. Main thread
// only.
type queueUI struct {
	// toggle is the bar's Queue button: the bar keeps it (Ref), and Escape
	// in the panel returns the focus here.
	toggle ui.Element
	// focusIn says whether the focus is inside the panel beside the page (nil
	// while it is not built).
	focusIn func() bool
	// over says a drag that the panel would take is over it (the aside's
	// own drop target; Now Playing's list is its own).
	over func() bool
	// lists are the panel beside the page (0) and the one in Now Playing (1).
	lists [2]*queueList
	// focus is the row with the list's Tab stop, by its entry's uid.
	focus *focusTarget
	// moved is a move asked of Go, until it shows in the queue.
	moved *pendingMove
	// menu is the row menu, of the entry menuUID.
	menu    kit.Menu
	menuUID uint64
}

// pendingMove is a move asked of Go, until it shows in the queue: it is
// then announced with the song's new place, and a song with the focus is
// brought into view (it may now be far down the list).
type pendingMove struct {
	uid  uint64
	name string
	// from is the queue index the song moved from.
	from int
	// focus: the focus is on the song (or its menu): it stays on the song.
	focus bool
	// until is when a move that never shows is forgotten.
	until time.Time
}

// queueLine is one line of the queue list as the list keys it: a row by its
// entry's uid (and whether it is the playing one, and its group, which make
// it a different row), a heading or the note by its kind.
type queueLine struct {
	kind  lineKind
	uid   uint64
	cur   bool
	group int8 // for a row: 0 the playing song, 1 Next, 2 the station's or AutoPlay's part
}

// queueKey is what identifies a line among the list's.
type queueKey struct {
	kind lineKind
	uid  uint64
}

func (l queueLine) key() queueKey { return queueKey{l.kind, l.uid} }

// queueView is the queue as the panels show it, worked out once per change of
// the queue and of what it reads.
type queueView struct {
	key     partsKey
	parts   queueParts
	start   int
	items   []services.QueueItem
	index   int // the playing entry (-1 none)
	geom    queueGeom
	lines   []queueLine
	byUID   map[uint64]int
	station *services.QueueStation
	// order says in what order the entries stand (their uids hashed): a move
	// that changes nothing else shows in it.
	order uint64
}

// sameQueueView says two views show the same queue.
func sameQueueView(a, b queueView) bool { return a.key == b.key && a.order == b.order }

// computeQueueView is the queue view of the mirror's snapshots (followed).
func (p *player) computeQueueView() queueView {
	s, q := p.env.Play.State(), p.env.Play.Queue()
	parts, start := partsOf(s, q)
	v := queueView{key: partsKeyOf(s, q), parts: parts, start: start, items: q.Items, index: s.Index, station: q.Station}
	v.geom = queueGeom{lines: parts.lines, rowAt: parts.rowAt, head: parts.head, start: start, userEnd: parts.userEnd, n: len(q.Items), first: min(s.Index+1, len(q.Items))}
	v.byUID = make(map[uint64]int, len(q.Items))
	v.order = 14695981039346656037
	for i, it := range q.Items {
		v.byUID[it.UID] = i
		v.order = (v.order ^ it.UID) * 1099511628211
	}
	v.lines = make([]queueLine, len(parts.lines))
	for i, l := range parts.lines {
		ql := queueLine{kind: l.kind, cur: l.cur}
		if l.kind == lineRow {
			ql.uid = q.Items[l.qi].UID
			ql.group = int8(v.geom.groupOf(l.qi))
		}
		v.lines[i] = ql
	}
	return v
}

// queueNow is the queue view, followed; it wakes its readers when the queue,
// the playing entry or what the panels show of them changes, not for each
// snapshot of the position.
func (p *player) queueNow() queueView { return p.qv.Get() }

// restricted reports whether the account restricts explicit content: such
// songs are dimmed, as Go skips them (v0.2.0's useWithheld). Followed.
func (p *player) restricted() bool {
	return store.UseAuth(p.env.Queries, p.env.Core).Data.Restricted
}

// indexOfUID is where the entry uid is in items, -1 when it is not.
func indexOfUID(items []services.QueueItem, uid uint64) int {
	return slices.IndexFunc(items, func(it services.QueueItem) bool { return it.UID == uid })
}

// jumpTo plays the queue entry at qi.
func (p *player) jumpTo(qi int) {
	p.run(func() string { return i18n.T("Couldn't play that song") }, func(ctx context.Context) error { return p.svc.Jump(ctx, qi) })
}

// removeAt takes the queue entry at qi out of the queue.
func (p *player) removeAt(qi int) {
	p.run(func() string { return i18n.T("Couldn't remove it") }, func(ctx context.Context) error { return p.svc.Remove(ctx, qi) })
}

// askMove asks Go for a move of the entry it (now at from): the panel
// announces it once it shows, and forgets it if it fails. A failure is a
// "Couldn't move it" toast.
func (p *player) askMove(it services.QueueItem, from int, focus bool, ask func() error) {
	p.queue.moved = &pendingMove{uid: it.UID, name: it.Name, from: from, focus: focus, until: p.now().Add(5 * time.Second)}
	p.run(func() string { return i18n.T("Couldn't move it") }, func(context.Context) error {
		err := ask()
		if err != nil {
			p.env.Post(func() { p.queue.moved = nil })
		}
		return err
	})
}

// settleMoves follows the pending move as the queue changes: when the song
// has landed it is announced ("Song: moved to position 2 of 5") and a song
// with the focus is brought back into view. Call it once per list, where it
// is made.
func (p *player) settleMoves(st *queueList) {
	c := ui.Current()
	ui.WatchFunc(p.qv.Get, func(v, _ queueView) {
		m := p.queue.moved
		if m == nil {
			return
		}
		at := indexOfUID(v.items, m.uid)
		switch {
		case at >= 0 && at != m.from:
			p.queue.moved = nil
			c.Announce(i18n.T("{movedName}: moved to position {movedPosition} of {movedOf}",
				"movedName", m.name, "movedPosition", at-v.geom.start, "movedOf", v.geom.userEnd-v.geom.start-1))
			if m.focus {
				p.focusRow(st, v.items, at)
			}
		case p.now().After(m.until):
			p.queue.moved = nil
		}
	}, sameQueueView)
}

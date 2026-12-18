package player

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// queueList is one list's own state.
type queueList struct {
	// slot is the gap a drop would land in (before queue[slot]) while a drag
	// is over the list, slotOn whether one is, and dropY where the drop line
	// is, from the list's top.
	slot   *ui.Signal[int]
	slotOn *ui.Signal[bool]
	dropY  *ui.Signal[float32]
	// want is the entry (by uid) asked to take the focus; 0 none. The row
	// takes it as it is made.
	want *ui.Signal[uint64]
	// root is the list's box (the drop line is placed from its top), rows the
	// rows built (by uid), which say where the lines are.
	root ui.Element
	rows map[uint64]ui.Element
	// scroll is where the panel's scroll is; scrollTo scrolls it as little as
	// shows line i; visible says which lines it shows (nil before the list
	// is made).
	scroll   *ui.ScrollState
	scrollTo func(i int)
	visible  func() (first, last int)
	// focusedUID is the entry whose row had the focus last, focusedGroup its
	// group then.
	focusedUID   uint64
	focusedGroup int8
}

func newQueueList() *queueList {
	return &queueList{
		slot: ui.NewSignal(0), slotOn: ui.NewSignal(false), dropY: ui.NewSignal(float32(0)),
		want: ui.NewSignal(uint64(0)), rows: map[uint64]ui.Element{}, scroll: ui.NewScrollState(),
	}
}

// focusRow asks for the focus to go to queue row qi: scrolled into view
// when it is not built, and taken by the row when it is made.
func (p *player) focusRow(st *queueList, items []services.QueueItem, qi int) {
	if qi < 0 || qi >= len(items) {
		return
	}
	uid := items[qi].UID
	p.queue.focus = &focusTarget{uid: uid, qi: qi}
	st.want.Set(0)
	st.want.Set(uid)
	if line := p.lineOfUID(uid); line >= 0 && st.scrollTo != nil {
		st.scrollTo(line)
	}
}

// lineOfUID is the line of the queue row of entry uid, -1 for none.
func (p *player) lineOfUID(uid uint64) int {
	v := p.qv.Peek()
	for i, l := range v.lines {
		if l.kind == lineRow && l.uid == uid {
			return i
		}
	}
	return -1
}

// contentTop is where the list's lines start, in window DIPs (negative when
// scrolled): from a row built and where it is laid out. ok is false with no
// row built.
func (st *queueList) contentTop(v queueView) (top float32, ok bool) {
	for uid, el := range st.rows {
		qi, found := v.byUID[uid]
		if !found || qi < v.start || el.Bounds().H <= 0 {
			continue
		}
		return el.Bounds().Y - v.geom.top(v.geom.lineOf(qi)), true
	}
	return 0, false
}

// queueAccepts is what the queue takes: its own rows, and songs, music
// videos, albums and playlists from anywhere.
func queueAccepts(p *kit.DragPayload) bool {
	if p.Origin != nil && p.Origin.List == queueDropID {
		return true
	}
	for _, it := range p.Items {
		switch it.Kind {
		case kit.KindSong, kit.KindMusicVideo, kit.KindAlbum, kit.KindPlaylist:
			return true
		}
	}
	return false
}

// queueTarget is the queue's drop target: a drop on it moves a row to the
// gap under the pointer, or adds what was dragged there (after the user's
// songs when the queue is empty).
func (p *player) queueTarget(st *queueList) kit.DropTarget {
	// slotOf is the gap under a pointer at window y; ok is false with no
	// lines to drop between.
	slotOf := func(y float32) (slot int, ok bool) {
		v := p.qv.Peek()
		if v.geom.n == 0 {
			return 0, false
		}
		top, ok := st.contentTop(v)
		if !ok {
			return 0, false
		}
		return v.geom.slotAt(y - top), true
	}
	return kit.DropTarget{
		Accepts: queueAccepts,
		Describe: func(pl *kit.DragPayload) string {
			if pl.Origin != nil && pl.Origin.List == queueDropID {
				return i18n.T("Move here")
			}
			return i18n.T("Add to the queue")
		},
		Hover: func(pl *kit.DragPayload, at *kit.DragPoint) {
			slot, on := 0, false
			if at != nil {
				slot, on = slotOf(at.Y)
			}
			// A row that does not move (its own gaps) shows no line.
			if on && pl != nil && pl.Origin != nil && pl.Origin.List == queueDropID && (slot == pl.Origin.Index || slot == pl.Origin.Index+1) {
				on = false
			}
			if on {
				v := p.qv.Peek()
				if top, ok := st.contentTop(v); ok {
					st.dropY.Set(top + v.geom.slotTop(slot) - 1 - st.root.Bounds().Y)
				}
			}
			st.slot.Set(slot)
			st.slotOn.Set(on)
		},
		Drop: func(pl *kit.DragPayload, at kit.DragPoint) {
			slot, on := slotOf(at.Y)
			st.slotOn.Set(false)
			if pl.Origin != nil && pl.Origin.List == queueDropID {
				items := p.env.Play.Queue().Items
				from := pl.Origin.Index
				if from < 0 || from >= len(items) {
					return
				}
				to := from
				if on {
					to = kit.DropIndex(from, slot)
				}
				if to != from {
					p.askMove(items[from], from, false, func() error { return p.svc.Move(from, to) })
				}
				return
			}
			if on {
				p.env.Queue.QueueItems(pl.Items, kit.QueueAt(slot))
				return
			}
			p.env.Queue.QueueItems(pl.Items, kit.QueueLast)
		},
	}
}

// queueList is the queue's lists: the current song, then what plays next,
// the user's songs first and then, under their own heading, what the
// station or AutoPlay adds (AutoPlay songs set back: they keep their place,
// and playing one jumps there). The lists are one Tab stop: the arrows,
// Home and End move between songs, Alt+Up and Alt+Down or a drag reorder the
// user's songs, Delete removes, Enter or a double click jumps. Songs, albums
// and playlists dragged from a page drop into the gap under the pointer (or
// after the user's songs). Shown beside the page (queueAside) and as Now
// Playing's Up next (inView, which builds its own drop target and leaves the
// summary to the view).
//
// The groups are lists of their own in one scroll: only the rows showing, and
// a few beyond, are made (a page's scroll makes at most 4,096 rows of a list).
func (p *player) queueList(inView bool) {
	st := p.queue.lists[0]
	if inView {
		st = p.queue.lists[1]
	}
	px := float32(8)
	if inView {
		px = 4
	}
	st.rows = map[uint64]ui.Element{}
	root := ui.Column().Key("queue-list").Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0))
	st.root = root
	over := p.queue.over
	if inView {
		over = kit.DropOn(root, queueDropID, p.queueTarget(st))
	}
	empty := func() bool { return len(p.queueNow().items) == 0 }
	root.Children(func() {
		ui.Show(empty, func() { p.queueEmpty(inView, over) }, func() { p.queueBody(st, inView, px) })
		// A row that does not move (its own gaps) shows no line.
		ui.Show(func() bool { return over != nil && over() && st.slotOn.Get() }, func() {
			ui.Box().Key("drop-line").Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Top(func() float32 { return st.dropY.Get() }), style.Height(2), style.Radius(1), style.Background(theme.C("ink"))).IgnoreInput(true)
		})
	})
	p.settleMoves(st)
	p.rowMenu(st)
}

// queueEmpty is the list with nothing in it: a dashed box that says how to
// start a queue, and "Drop to start a queue" while a drag is over it.
func (p *player) queueEmpty(inView bool, over func() bool) {
	tk := theme.Current()
	mx := float32(16)
	if inView {
		mx = 0
	}
	hot := func() bool { return over != nil && over() }
	box := ui.Column().Key("empty").Style(style.Margin(8, mx, 0, mx), style.Padding(20, 16), style.Radius(tk.Radius["lg"]), style.BorderWidth(1), style.BorderStyle(style.Dashed),
		style.BorderColor(func() style.Color {
			if hot() {
				return theme.C("ink").Alpha(0.4)
			}
			return theme.C("control-line")
		}),
		style.Background(func() style.Color {
			if hot() {
				return theme.C("hover")
			}
			return style.Transparent
		}))
	box.Children(func() {
		label(func() string {
			if hot() {
				return i18n.T("Drop to start a queue")
			}
			return i18n.T("The queue is empty")
		}, "ui").Style(style.FontWeight(500), style.TextColor(theme.C("ink")))
		ui.Text(i18n.T("Play an album, playlist or station, choose Play next or Play last on any song, or drag songs here.")).
			Style(theme.Type("sub"), style.TextColor(theme.C("ink-muted")), style.Margin(4, 0, 0, 0))
	})
}

// queueBody is the groups of the queue, in one scroll: the playing song, Next
// and the station's or AutoPlay's part, each a list of its own.
func (p *player) queueBody(st *queueList, inView bool, px float32) {
	shape := ui.NewMemo(p.queueShapeNow)
	var scroller ui.Element
	ui.ScrollView().Ref(&scroller).TrackScroll(st.scroll).Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.MinWidth(0), kit.BarRoom(0, st.scroll)).Children(func() {
		body := ui.Column().Key("groups").Style(style.Width(style.Fill), style.Padding(0, px, 12))
		body.FocusGroup(ui.Vertical)
		body.Children(func() {
			for group := int8(0); group < 3; group++ {
				p.queueGroup(st, shape, inView, group)
			}
			ui.Show(func() bool { return shape.Get().note }, p.queueNote)
		})
		// Home and End go to the first and the last row, built or not.
		body.OnShortcut(0, ui.KeyHome, func() {
			if v := p.qv.Peek(); v.start < len(v.items) {
				p.focusRow(st, v.items, v.start)
			}
		})
		body.OnShortcut(0, ui.KeyEnd, func() {
			if v := p.qv.Peek(); v.start < len(v.items) {
				p.focusRow(st, v.items, len(v.items)-1)
			}
		})
	})
	// The lines' places are the geometry's, from the top of the scroll.
	st.scrollTo = func(i int) {
		g := p.qv.Peek().geom
		if i < 0 || i >= len(g.lines) {
			return
		}
		top, bottom, y, h := g.top(i), g.top(i)+g.height(i), st.scroll.Y(), scroller.Bounds().H
		switch {
		case top < y:
			st.scroll.ScrollTo(0, top)
		case bottom > y+h:
			st.scroll.ScrollTo(0, bottom-h)
		}
	}
	st.visible = func() (first, last int) {
		g := p.qv.Peek().geom
		if len(g.lines) == 0 {
			return 0, 0
		}
		y := st.scroll.Y()
		return g.lineAt(y), g.lineAt(y+scroller.Bounds().H) + 1
	}
	ui.OnCleanup(func() { st.scrollTo, st.visible = nil, nil })
	p.handOverFocus(st)
}

// handOverFocus hands the focus on when the row that had it leaves the list
// (removed, played) to the row that takes its place; one that moved to the
// other list (an AutoPlay song that plays now) keeps it.
func (p *player) handOverFocus(st *queueList) {
	ui.WatchFunc(p.qv.Get, func(v, _ queueView) {
		uid, group := st.focusedUID, st.focusedGroup
		if uid == 0 {
			return
		}
		// Check once the rows of this change are made (the list makes and drops
		// its rows as it lays out, in the frame after).
		frames := 0
		ui.OnFrame(func(ui.Frame) bool {
			if frames++; frames < 3 {
				return true
			}
			if !st.root.Valid() || st.root.FocusWithin() || st.focusedUID != uid {
				return false
			}
			v := p.qv.Peek()
			at, ok := v.byUID[uid]
			switch {
			case !ok || at < v.start:
				if qi := focusedRow(v.items, v.start, p.queue.focus); qi >= 0 {
					p.focusRow(st, v.items, qi)
				}
			case int8(v.geom.groupOf(at)) != group:
				// The row moved between the two lists (an AutoPlay song that plays
				// now): it is made under another parent, a new element, so it takes
				// the focus again.
				p.focusRow(st, v.items, at)
			}
			return false
		})
	}, sameQueueView)
}

// queueShape is which parts of the queue the panel shows: the heading of each
// group, the note, and how many rows each group holds.
type queueShape struct {
	now, next, head, note bool
	rows                  [3]int
}

func (p *player) queueShapeNow() queueShape {
	var sh queueShape
	for _, l := range p.queueNow().lines {
		switch l.kind {
		case lineNow:
			sh.now = true
		case lineNext:
			sh.next = true
		case lineHead:
			sh.head = true
		case lineNote:
			sh.note = true
		case lineRow:
			sh.rows[l.group]++
		}
	}
	return sh
}

// queueGroup is one group of the queue: its heading and, under it, its rows
// as a list of their own (each says its place in it, and a screen reader
// reads the groups apart). The rows are made only while they show in the
// panel's scroll; their heights are fixed, so the lists are as tall as
// their rows and the lines' places are the geometry's (queueGeom).
func (p *player) queueGroup(st *queueList, shape *ui.Memo[queueShape], inView bool, group int8) {
	var (
		name    func() string
		rowH    float32
		heading func()
		hasHead func() bool
	)
	station := func() *services.QueueStation { return p.queueNow().station }
	autoPlay := func() bool { s := station(); return s != nil && s.AutoPlay }
	switch group {
	case 0:
		name, rowH = func() string { return i18n.T("Now Playing") }, queueNowH
		hasHead = func() bool { return shape.Get().now }
		heading = func() { p.queueHead("head-now", queueNowHeadH, name, nil, nil) }
	case 1:
		name, rowH = func() string {
			return i18n.TC("the queue's heading over the songs that play after the one playing", "Next")
		}, queueRowH
		hasHead = func() bool { return shape.Get().next }
		heading = func() {
			var detail func()
			if !inView {
				// The pane's own foot says it on Now Playing.
				detail = func() {
					ui.Row().Key("detail").Style(style.MinWidth(0)).Children(func() { p.queueSummary(nil) })
				}
			}
			p.queueHead("head-next", queueHeadH, name, nil, detail)
		}
	default:
		name, rowH = func() string {
			if s := station(); s != nil && !s.AutoPlay {
				return i18n.T("Then {stationName}", "stationName", s.Name)
			}
			return i18n.T("AutoPlay")
		}, queueRowH
		hasHead = func() bool { return shape.Get().head }
		heading = func() {
			p.queueHead("head", queueHeadH, name, autoPlay, func() {
				label(func() string {
					if autoPlay() {
						// translators: Under the AutoPlay heading in the queue. Apple: ASE.Web.Music.UpNext.Autoplay.Description
						return i18n.T("Similar music will keep playing")
					}
					return i18n.T("The station continues after your songs")
				}, "meta").Style(style.TextColor(theme.C("ink-muted")))
			})
		}
	}
	rows := ui.NewMemoFunc(func() []queueLine {
		var out []queueLine
		for _, l := range p.queueNow().lines {
			if l.kind == lineRow && l.group == group {
				out = append(out, l)
			}
		}
		return out
	}, slices.Equal)
	ui.Show(hasHead, heading)
	ui.Show(func() bool { return shape.Get().rows[group] > 0 }, func() {
		ui.List(rows, queueLine.key, func(l queueLine, r ui.ListRow) {
			p.queueRow(st, l, r, func() int { return len(rows.Get()) }, inView)
		}).RowHeight(rowH).Overscan(8).MadeWhileShown(func(queueLine) bool { return true }).Label(name).
			Style(style.Width(style.Fill))
	})
}

// queueHead is the heading of a group of the queue: its name, and under it a
// line of detail where there is one. h is the line's height; infinity, when
// it is not nil, says whether the heading has the infinity mark.
func (p *player) queueHead(key string, h float32, title func() string, infinity func() bool, detail func()) {
	ui.Column().Key(key).Style(style.Width(style.Fill), style.Height(h), style.NoShrink(true), style.Justify(style.End), style.Padding(0, 8, 8)).Children(func() {
		ui.Row().Key("title").Style(style.Gap(6), style.Align(style.Center)).Role(ui.RoleHeading).Level(3).Label(title).Children(func() {
			if infinity != nil {
				ui.Show(infinity, func() {
					ui.Icon(theme.Icon("infinity")).Key("infinity").Style(style.FontSize(16), style.TextColor(theme.C("ink")), style.NoShrink(true))
				})
			}
			label(title, "ui").Style(style.FontWeight(600), style.TextColor(theme.C("ink")))
		})
		if detail != nil {
			detail()
		}
	})
}

// queueNote is the line under the songs while AutoPlay is still on its way.
func (p *player) queueNote() {
	ui.Row().Key("note").Style(style.Width(style.Fill), style.Height(queueNoteH), style.NoShrink(true), style.Align(style.End), style.Gap(6), style.Padding(0, 8, 6)).Children(func() {
		ui.Icon(theme.Icon("infinity")).Key("infinity").Style(style.FontSize(14), style.TextColor(theme.C("ink-muted")), style.NoShrink(true))
		label(i18n.T("Then AutoPlay continues with similar music"), "meta").Style(style.TextColor(theme.C("ink-muted")))
	})
}

// playingOrLoading says the song plays or is about to (the equaliser moves).
func (p *player) playingOrLoading() bool {
	s := p.state().State
	return s == store.StatePlaying || s == store.StateLoading
}

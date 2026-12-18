package playlist

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The editor's geometry (PlaylistEditor.tsx), in DIPs: the rows are the
// track list's, so long playlists virtualise exactly like it.
const (
	editorRow = kit.TrackRowHeight
	// editorOverscan is how many rows beyond the ones showing are built.
	editorOverscan = 12
	// editorHandleW and editorRemoveW are the drag handle's and the
	// remove cross's columns.
	editorHandleW = 24
	editorNumberW = 32
	editorTimeW   = 56
	editorRemoveW = 32
)

// editor is the state of the edit mode's list of songs: a roving focus (one
// Tab stop, the focused row), the drop slot of a drag in progress, the row
// dragged and the list in its page.
type editor struct {
	nav kit.GridNav
	// slot is the gap (0…n) a drag hovers; -1 when none.
	slot *ui.Signal[int]
	// from is the row a drag started on (-1: none).
	from *ui.Signal[int]
	// list is the rows' list, once made; items the songs it lists.
	list  ui.Element
	items func() []editorItem
	// positions are the songs' places by key, followed.
	positions *ui.Memo[map[string]int]
}

// focusRow moves the focus to the row at place to once the edit just made
// shows, which the poster brings.
func (ed *editor) focusRow(post func(func()), to int) {
	post(func() { ed.nav.Want(to) })
}

func newEditor() *editor {
	return &editor{slot: ui.NewSignal(-1), from: ui.NewSignal(-1)}
}

// scrollTo scrolls the pane as little as shows row i, so it gets built.
func (ed *editor) scrollTo(p *kit.Pane, i int) {
	pane := p.Bounds()
	// The list's offset in its pane's content, as last laid out.
	top := ed.list.Bounds().Y - pane.Y + p.Pos.Y() + float32(i)*editorRow
	bottom := top + editorRow
	switch {
	case top < p.Pos.Y():
		p.Pos.ScrollTo(p.Pos.X(), max(0, top))
	case pane.H > 0 && bottom > p.Pos.Y()+pane.H:
		p.Pos.ScrollTo(p.Pos.X(), bottom-pane.H)
	}
}

// slotAt is the gap a pointer at y (in the list's box) is nearest.
func slotAt(y float32, n int) int {
	return max(0, min(n, int(math.Round(float64(y/editorRow)))))
}

// editorItem is a row of the editor: a song, keyed by its ID and, for a song
// listed again, its place among its copies.
type editorItem struct {
	key  string
	song services.Song
}

// editorItems are the songs as the editor's list keys them.
func editorItems(tracks []services.Song) []editorItem {
	items := make([]editorItem, len(tracks))
	seen := map[string]int{}
	for i, s := range tracks {
		key := s.ID
		seen[s.ID]++
		if n := seen[s.ID]; s.ID == "" {
			key = "row@" + strconv.Itoa(i)
		} else if n > 1 {
			key += "#" + strconv.Itoa(n)
		}
		items[i] = editorItem{key: key, song: s}
	}
	return items
}

// editorList is PlaylistEditor: a playlist's tracks in edit mode. Drag a row
// by its handle (or press Alt+↑/↓ on a focused row) to move it; the cross
// (or Delete) removes it. Every change is optimistic and goes through
// moveTrack and removeTracks. pane is the page's scroll container: the list
// is as tall as its rows and makes only those that show.
func (p *playlists) editorList(pg *page, pane *kit.Pane) {
	c := ui.Current()
	ed := pg.editor
	id := pg.id
	name := pg.d.Peek().Playlist.Name
	listID := "playlist-editor:" + id
	win := c.Size()

	items := ui.NewMemoFunc(func() []editorItem {
		tracks := pg.d.Get().Tracks
		ed.nav.Count, ed.nav.Columns = len(tracks), 1
		if n := len(tracks); n > 0 && ed.nav.Focus() >= n {
			ed.nav.SetFocus(n - 1)
		}
		return editorItems(tracks)
	}, nil)
	ed.items = items.Peek
	ed.positions = ui.NewMemoFunc(func() map[string]int {
		list := items.Get()
		at := make(map[string]int, len(list))
		for i, it := range list {
			at[it.key] = i
		}
		return at
	}, nil)
	ed.nav.Ends = true
	ui.Watch(func() float32 { return win.Get().Height }, func(h, _ float32) {
		ed.nav.Page = max(1, int(h/editorRow)-2)
	})
	ed.nav.ScrollTo = func(i int) {
		if pane != nil && ed.list.Valid() {
			ed.scrollTo(pane, i)
		}
	}

	move := func(from, to int) {
		tracks := pg.d.Peek().Tracks
		n := len(tracks)
		// from may be older than the list: a drag that began before a refresh
		// shrank it.
		if from < 0 || from >= n || to < 0 || to >= n || from == to {
			return
		}
		p.moveTrack(id, from, to, tracks[from])
		c.Announce(i18n.T("Moved {songName} to position {position} of {count}", "songName", tracks[from].Name, "position", to+1, "count", n))
	}
	remove := func(i int) {
		tracks := pg.d.Peek().Tracks
		if i < 0 || i >= len(tracks) {
			return
		}
		p.removeTracks(id, []int{i}, []services.Song{tracks[i]})
		c.Announce(i18n.T("Removed {songName}", "songName", tracks[i].Name))
	}
	count := func() int { return len(items.Peek()) }

	ui.Column().Key("editor").Style(style.Width(style.Fill)).Role(ui.RoleTable).
		Label(i18n.T("Edit the songs in {name}", "name", name)).
		Description(i18n.T("Drag the handle, or press Alt+↑ and Alt+↓ on a song, to change the order. Delete removes the focused song.")).
		Children(func() {
			p.editorHeader()
			list := ui.List(items, func(it editorItem) string { return it.key }, func(it editorItem, r ui.ListRow) {
				p.editorRow(pg, it, r, listID, move, remove)
			}).RowHeight(editorRow).MadeWhileShown(func(editorItem) bool { return true }).Overscan(editorOverscan).
				Role(ui.RoleNone).Style(style.Width(style.Fill))
			ed.list = list.Element
			// Reordering is the shared drag: the handle starts it, the list is
			// its drop target and only a change of drop slot matters.
			kit.DropOn(list.Element, listID, kit.DropTarget{
				Accepts:  func(dp *kit.DragPayload) bool { return dp.Origin != nil && dp.Origin.List == listID },
				Describe: func(*kit.DragPayload) string { return i18n.T("Move here") },
				Hover: func(_ *kit.DragPayload, at *kit.DragPoint) {
					if at == nil {
						ed.slot.Set(-1)
						return
					}
					ed.slot.Set(slotAt(at.LocalY, count()))
				},
				Drop: func(dp *kit.DragPayload, at kit.DragPoint) {
					n := count()
					from := dp.Origin.Index
					to := kit.DropIndex(from, slotAt(at.LocalY, n))
					move(from, to)
					ed.nav.SetFocus(max(0, min(to, n-1)))
					ed.slot.Set(-1)
				},
			})
			// The drop slot: a 2 DIP line between rows, not at the song's
			// own position.
			list.Children(func() {
				dragging := func() bool {
					return kit.DragActive(func(dp *kit.DragPayload) bool { return dp.Origin != nil && dp.Origin.List == listID })
				}
				ui.Show(func() bool {
					slot, from := ed.slot.Get(), ed.from.Get()
					return dragging() && slot >= 0 && slot != from && slot != from+1
				}, func() {
					ui.Box().Key("slot").Style(style.Position(style.Absolute), style.Left(4), style.Right(4), style.Height(2), style.Radius(1), style.Background(theme.C("ink")),
						style.Top(func() float32 { return float32(ed.slot.Get())*editorRow - 1 })).IgnoreInput(true).Role(ui.RoleNone)
				})
			})
		})
}

// editorHeader is the column heads of the editor, the cells of a row's own
// widths.
func (p *playlists) editorHeader() {
	row := ui.Row().Key("header").Style(style.Width(style.Fill), style.Height(32), style.Padding(0, 4, 0, 4), style.Gap(12), style.Align(style.Center)).Role(ui.RoleRow)
	row.Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, theme.C("line"), 0)
	})
	label := func(e ui.Element) ui.Element {
		return e.Style(theme.Type("meta"), style.TextColor(theme.C("ink-faint")), style.SingleLine(true))
	}
	row.Children(func() {
		ui.Box().Key("h-grab").Style(style.Width(editorHandleW), style.NoShrink(true)).Role(ui.RoleColumnHeader).Label(i18n.T("Reorder"))
		ui.Row().Key("h-num").Style(style.Width(editorNumberW), style.NoShrink(true), style.Justify(style.End)).Role(ui.RoleColumnHeader).Children(func() { label(ui.Text("#")) })
		ui.Row().Key("h-title").Style(style.Grow(2), style.Basis(0), style.MinWidth(0)).Role(ui.RoleColumnHeader).Children(func() { label(ui.Text(i18n.T("Title"))) })
		ui.Row().Key("h-album").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Role(ui.RoleColumnHeader).Children(func() { label(ui.Text(i18n.T("Album"))) })
		ui.Row().Key("h-dur").Style(style.Width(editorTimeW), style.NoShrink(true), style.Justify(style.End)).Role(ui.RoleColumnHeader).Children(func() {
			ui.Icon(theme.Icon("clock-3")).Style(style.FontSize(14), style.TextColor(theme.C("ink-faint"))).Label(i18n.T("Duration"))
		})
		ui.Box().Key("h-remove").Style(style.Width(editorRemoveW), style.NoShrink(true)).Role(ui.RoleColumnHeader).Label(i18n.T("Remove"))
	})
}

// editorRow is one editable row: drag handle, position, 32 DIP art with the
// name and artist, album, duration ("—" when unknown) and the remove cross. at
// is the row's place, which follows as rows move above it.
func (p *playlists) editorRow(pg *page, it editorItem, lr ui.ListRow, listID string, move func(from, to int), remove func(i int)) {
	ed := pg.editor
	song := it.song
	at := func() int { return ed.positions.Get()[it.key] }
	lr.Element().Style(style.Height(editorRow), style.NoShrink(true)).Role(ui.RoleNone)
	playlist := pg.d.Peek().Playlist.Name
	tk := theme.Current()
	ink, muted, faint := theme.C("ink"), theme.C("ink-muted"), theme.C("ink-faint")
	dragged := func() bool {
		return ed.from.Get() == at() && kit.DragActive(func(dp *kit.DragPayload) bool { return dp.Origin != nil && dp.Origin.List == listID })
	}
	row := ui.Row().Style(style.Width(style.Fill), style.Height(editorRow), style.NoShrink(true), style.Align(style.Center), style.Gap(12), style.Padding(0, 4, 0, 4),
		style.Radius(tk.Radius["md"]), style.Hover(style.Background(theme.C("hover"))), style.Focused(style.Background(theme.C("hover"))),
		style.Dynamic(func() style.Attr {
			if dragged() {
				return style.Of(style.Background(theme.C("active")), style.Opacity(0.6))
			}
			return style.Attr{}
		})).Role(ui.RoleRow).Label(song.Name)
	row.Children(func() {
		// The handle starts the drag; it is no Tab stop (the row is).
		kit.DragItem(kit.DragOpts{
			Key:   "grab:" + it.key,
			Scope: ed,
			Art:   p.env.Art,
			Row:   true,
			Payload: func() *kit.DragPayload {
				i := at()
				ed.nav.SetFocus(i)
				ed.from.Set(i)
				return &kit.DragPayload{Origin: &kit.DragOrigin{List: listID, Index: i}, Label: song.Name, Art: song.Art.Small}
			},
			Outer: func(w ui.Element) {
				w.Style(style.Width(editorHandleW), style.Height(32), style.NoShrink(true)).Role(ui.RoleCell)
			},
			Source: func(s ui.Element) {
				s.Role(ui.RoleButton).Label(i18n.T("Drag {songName} to reorder", "songName", song.Name)).
					Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(tk.Radius["sm"]), style.Cursor(style.CursorGrab),
						style.TextColor(faint), style.Hover(style.TextColor(ink)))
			},
		}, func(_, _ ui.Element) {
			theme.Glyph("grip-vertical", 16, theme.GlyphOpts{Color: faint, Inherit: true})
		})

		ui.Row().Key("num").Style(style.Width(editorNumberW), style.NoShrink(true), style.Justify(style.End)).Role(ui.RoleCell).Children(func() {
			theme.FiguresOf(func() string { return strconv.Itoa(at() + 1) }, "sub").Style(style.TextColor(faint), style.SingleLine(true))
		})

		ui.Row().Key("title").Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.Align(style.Center), style.Gap(12)).Role(ui.RoleCell).Children(func() {
			kit.Artwork(p.env.Art, song.Art.Small, tk.Metric["track-art"], kit.ArtOpts{})
			ui.Column().Style(style.MinWidth(0), style.Grow(1), style.Justify(style.Center)).Children(func() {
				ui.Text(song.Name).Style(theme.Type("ui"), style.TextColor(ink), style.SingleLine(true))
				ui.Text(song.Artist).Style(theme.Type("sub"), style.TextColor(muted), style.SingleLine(true))
			})
		})

		ui.Row().Key("album").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Role(ui.RoleCell).Children(func() {
			ui.Text(song.Album).Style(theme.Type("sub"), style.TextColor(muted), style.SingleLine(true))
		})

		dur := "—"
		if song.DurationMs > 0 {
			dur = i18n.FormatDuration(time.Duration(song.DurationMs) * time.Millisecond)
		}
		ui.Row().Key("dur").Style(style.Width(editorTimeW), style.NoShrink(true), style.Justify(style.End)).Role(ui.RoleCell).Children(func() {
			theme.Tabular(dur, tk.Type["sub"].Size).Style(theme.Type("sub"), style.TextColor(faint), style.SingleLine(true))
		})

		ui.Row().Key("remove-cell").Style(style.Width(editorRemoveW), style.NoShrink(true), style.Justify(style.End)).Role(ui.RoleCell).Children(func() {
			ui.Row().Key("remove").Style(style.Width(28), style.Height(28), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
				style.Radius(tk.Radius["md"]), style.Cursor(style.CursorPointer), style.TextColor(faint),
				style.Hover(style.Background(theme.C("active")), style.TextColor(ink))).Role(ui.RoleButton).
				Label(i18n.T("Remove {songName} from {playlist}", "songName", song.Name, "playlist", playlist)).
				Children(func() { theme.Glyph("x", 16, theme.GlyphOpts{Color: faint, Inherit: true}) }).
				OnClick(func() { remove(at()) })
		})
	})

	ed.nav.Claim(row, at)
	row.OnClick(func() {
		i := at()
		ed.nav.SetFocus(i)
		if !row.Focused() {
			ed.nav.Want(i)
		}
	})
	row.OnShortcut(ui.Alt, ui.KeyUp, func() {
		i := at()
		move(i, i-1)
		ed.focusRow(p.env.Post, max(i-1, 0))
	})
	row.OnShortcut(ui.Alt, ui.KeyDown, func() {
		i := at()
		move(i, i+1)
		ed.focusRow(p.env.Post, min(i+1, ed.nav.Count-1))
	})
	del := func() {
		i := at()
		n := len(ed.items())
		remove(i)
		ed.focusRow(p.env.Post, min(i, n-2))
	}
	row.OnShortcut(0, ui.KeyDelete, del)
	row.OnShortcut(0, ui.KeyBackspace, del)
	ed.nav.Keys(row, at, nil)
}

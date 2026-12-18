package search

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// pageSkeleton is how many placeholder rows or tiles stand for a page that
// is loading.
const pageSkeleton = 6

// groupView is the "see all" page's state.
type groupView struct {
	pageView
	songs kit.TrackListState
	grid  kit.ItemGridState
	menus *kit.ActionMenus
	// listMenus is the song list's own menu: its selection is its scope.
	listMenus *kit.ActionMenus
}

// groupTitle is the page's title: the group's name.
func (s *search) groupTitle(r *ui.Route) string { return groupTitle(r.Param("group")) }

// groupData is the pages of a group loaded so far, in order: each is asked for
// at the offset the one before named.
type groupData struct {
	items []services.Item
	// failed is the first page that has no data (an error, or loading), at
	// failedAt; loaded how many pages have.
	failed   store.Result[services.SearchGroupPage]
	failedAt int
	loaded   int
	more     bool
	loading  bool
}

// groupPage is v0.2.0's GroupPage: "see all" for one result group, every
// page Apple has, loaded as it scrolls.
func (s *search) groupPage(r *ui.Route) {
	group := r.Param("group")
	v := &s.pages.group
	*v = groupView{pageView: pageView{Pos: v.Pos}}
	q := ui.NewMemo(func() string { return cleanTerm(r.Query("q")) })
	s.framePage(&v.pageView, func() string { return group + "\x00" + q.Get() }, nil, nil, func(pane *kit.Pane) {
		s.groupHeader(group, q)
		// Another term starts at one page.
		ui.DynamicOn(q.Get, func(q string) { s.groupBody(pane, group, q) })
	})
}

// groupBody is the pages of group for the term q: more as the list's end
// comes within a screen (v0.2.0's fetchNextPage on the IntersectionObserver).
func (s *search) groupBody(pane *kit.Pane, group, q string) {
	v := &s.pages.group
	want := ui.NewSignal(1)
	data := ui.NewMemoFunc(func() groupData {
		var d groupData
		offset := 0
		for range want.Get() {
			res := s.groupPageAt(q, group, offset)
			if !res.HasData {
				d.failed, d.failedAt = res, offset
				d.loading = res.Err == nil
				break
			}
			d.loaded++
			d.items = append(d.items, res.Data.Items...)
			d.more = res.Data.Next > 0
			offset = res.Data.Next
			if !d.more {
				break
			}
		}
		return d
	}, nil)
	kind := func() string {
		d := data.Get()
		switch {
		case d.failed.Err != nil && len(d.items) == 0:
			return "failed"
		case d.loaded > 0 && len(d.items) == 0 && !d.more:
			return "empty"
		case group == "song":
			return "songs"
		}
		return "grid"
	}
	// The end of the list: when the rows made reach it, ask for the next page.
	onRange := func(_, end int) {
		d := data.Peek()
		if d.more && d.failed.Err == nil && !d.loading && d.loaded == want.Peek() && end >= len(d.items)-1 {
			want.Set(want.Peek() + 1)
		}
	}
	pending := func() int {
		if data.Get().loading {
			return pageSkeleton
		}
		return 0
	}
	title := groupTitle(group)
	label := i18n.T("{title} matching {q}", "title", title, "q", q)
	ui.DynamicOn(kind, func(kind string) {
		switch kind {
		case "failed":
			kit.QueryError(s.env.Queries, groupLoadError(group), func() store.Result[services.SearchGroupPage] { return data.Get().failed }, keyGroup(q, group, data.Peek().failedAt))
			return
		case "empty":
			kit.EmptyState(groupEmpty(group, q), i18n.T("Apple Music has nothing more of this kind for the search."), kit.EmptyOpts{})
			return
		}
		ctx := s.env.ItemsCtx(s.itemMenus(&v.menus, nil))
		ctx.OnOpen = s.opened(q, scopeCatalog)
		if kind == "songs" {
			songs := ui.NewMemoFunc(func() []services.Song {
				var out []services.Song
				for _, it := range data.Get().items {
					if it.Song != nil {
						out = append(out, *it.Song)
					}
				}
				return out
			}, nil)
			from := func(i int) services.Item {
				n := 0
				for _, it := range data.Peek().items {
					if it.Song != nil {
						if n == i {
							return it
						}
						n++
					}
				}
				return services.Item{}
			}
			s.songList(&v.pageView, &v.songs, &v.listMenus, pane, ctx, songs.Get, pending, func() bool { return true }, label, func(i int) {
				ctx.OnOpen(from(i))
				s.env.Queue.PlaySongs(songs.Peek(), i, searchFrom)
			}, onRange)
		} else {
			kit.ItemGrid(&v.grid, func() int { return len(data.Get().items) + pending() }, func(i int) *services.Item {
				if items := data.Get().items; i < len(items) {
					return &items[i]
				}
				return nil
			}, ctx, kit.ItemGridOpts{Label: label, Pane: pane, OnRange: onRange})
		}
		ui.Show(func() bool { return data.Get().failed.Err != nil }, func() {
			ui.Box().Style(style.Height(24))
			ui.DynamicOn(func() int { return data.Get().failedAt }, func(at int) {
				kit.QueryFailed(s.env.Queries, i18n.T("Couldn't load more"), func() error { return data.Get().failed.Err }, keyGroup(q, group, at))
			})
		})
	})
}

// groupHeader is the page's title and the line under it, "Apple Music
// results for “q”", with the term linking back to the search.
func (s *search) groupHeader(group string, q *ui.Memo[string]) {
	ui.Column().Key("header").Style(style.Width(style.Fill), style.Margin(0, 0, 24, 0)).Children(func() {
		theme.Text(groupTitle(group), "display").Style(style.TextColor(theme.C("ink")), style.SingleLine(true)).Role(ui.RoleHeading).Level(1)
		ui.Row().Key("subline").Style(style.Align(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
			ui.DynamicOn(q.Get, func(q string) {
				msg := i18n.T("Apple Music results for <0>“{q}”</0>", "q", q)
				before, link, after, _ := i18n.SplitLink(msg)
				theme.Text(before, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
				if link != "" { // a translation that lost its tags has no link
					ui.ButtonBase().Key("q").Role(ui.RoleLink).Style(style.Radius(2)).Children(func() {
						theme.Text(link, "secondary").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.Underline(true))
					}).OnClick(func() {
						s.env.Nav.Push(searchLocation(q, scopeCatalog))
					})
				}
				if after != "" {
					theme.Text(after, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
				}
			})
		})
	})
}

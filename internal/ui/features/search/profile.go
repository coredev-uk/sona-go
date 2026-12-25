package search

import (
	"reflect"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// profileView is the profile page's state.
type profileView struct {
	pageView
	grid  kit.ItemGridState
	menus *kit.ActionMenus
}

// profilePage is v0.2.0's ProfilePage: an Apple Music listener (found
// through search): who they are and their public playlists.
func (s *search) profilePage(r *ui.Route) {
	id := r.Param("id")
	v := &s.pages.profile
	*v = profileView{pageView: pageView{Pos: v.Pos}}
	res := ui.NewMemoFunc(func() store.Result[services.ProfileDetail] { return s.profile(id) }, nil)
	detail := ui.NewMemoFunc(func() services.ProfileDetail { return res.Get().Data }, func(a, b services.ProfileDetail) bool { return reflect.DeepEqual(a, b) })
	s.framePage(&v.pageView, func() string { return id }, nil, nil, func(pane *kit.Pane) {
		ui.DynamicOn(func() string {
			switch r := res.Get(); {
			case r.Err != nil:
				return "failed"
			case !r.HasData:
				return "loading"
			}
			return "body"
		}, func(state string) {
			switch state {
			case "failed":
				kit.QueryError(s.env.Queries, i18n.T("Couldn't load this profile"), res.Get, keyProfile(id))
			case "loading":
				ui.Row().Key("loading").Style(style.Align(style.Center), style.Gap(24)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
					ui.Box().Style(style.Width(128), style.Height(128), style.NoShrink(true), style.Radius(64), style.Background(theme.C("hover")))
					ui.Column().Style(style.Gap(8)).Children(func() {
						kit.Skeleton(224, 32)
						kit.Skeleton(112, 16)
					})
				})
			default:
				ui.Dynamic(func() { s.profileBody(pane, detail.Get()) })
			}
		})
	})
}

// profileBody is the loaded profile: the header, then the playlists.
func (s *search) profileBody(pane *kit.Pane, d services.ProfileDetail) {
	v := &s.pages.profile
	p := d.Profile
	name := p.Name
	ui.Row().Key("header").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(24), style.Margin(0, 0, 40, 0)).Children(func() {
		kit.PersonAvatar(s.env.Art, name, p.Art.Large, 128).Style(style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				theme.Text(name, "display").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleHeading).Level(1)
				if p.Verified {
					ui.Icon(theme.Icon("badge-check")).Style(style.FontSize(24), style.TextColor(theme.C("ink-muted")), style.NoShrink(true)).
						Role(ui.RoleImage).Label(i18n.T("Verified"))
				}
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(6), style.Margin(4, 0, 0, 0)).Children(func() {
				theme.Text("@"+p.Handle, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
				if p.Private {
					theme.Text("·", "secondary").Style(style.TextColor(theme.C("ink-muted"))).Role(ui.RoleNone)
					ui.Icon(theme.Icon("lock")).Style(style.FontSize(14), style.TextColor(theme.C("ink-muted"))).Role(ui.RoleNone)
					theme.Text(i18n.T("Private profile"), "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
				}
			})
		})
	})

	if len(d.Playlists) == 0 {
		text := i18n.T("{name} hasn't shared any playlists on their profile.", "name", name)
		if p.Private {
			text = i18n.T("{name} keeps their profile private, so only followers see what they share.", "name", name)
		}
		kit.EmptyState(i18n.T("No public playlists"), text, kit.EmptyOpts{})
		return
	}
	items := make([]services.Item, len(d.Playlists))
	for i := range d.Playlists {
		pl := d.Playlists[i]
		items[i] = services.Item{Kind: services.ItemPlaylist, ID: pl.ID, Name: pl.Name, Subtitle: pl.Curator, Art: pl.Art, Playlist: &pl}
	}
	kit.Shelf(kit.ShelfOpts{Title: i18n.T("Public Playlists"), First: true}, func() {
		ctx := s.env.ItemsCtx(s.itemMenus(&v.menus, nil))
		kit.ItemGrid(&v.grid, func() int { return len(items) }, func(i int) *services.Item { return &items[i] }, ctx,
			kit.ItemGridOpts{Label: i18n.T("Playlists shared by {name}", "name", name), Pane: pane})
	})
}

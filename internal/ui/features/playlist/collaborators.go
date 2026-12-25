package playlist

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// stackFaces is how many faces the header's stack shows before the count
// says the rest.
const stackFaces = 4

// personName is what a profile is called: its name, else @handle.
func personName(pr services.SocialProfile) string {
	if pr.Name != "" {
		return pr.Name
	}
	return "@" + pr.Handle
}

// collaboratorsLabel is the byline's words: "Owner & n others" ("You & n
// others" for the owner, "You" alone).
func collaboratorsLabel(c services.PlaylistCollaboration) string {
	others := max(0, len(c.Collaborators)-1)
	lead := ""
	for _, pr := range c.Collaborators {
		if pr.ID == c.OwnerID {
			lead = pr.Name
			if lead == "" {
				lead = pr.Handle
			}
			break
		}
	}
	if lead == "" && len(c.Collaborators) > 0 {
		lead = c.Collaborators[0].Name
		if lead == "" {
			lead = c.Collaborators[0].Handle
		}
	}
	switch {
	case c.Viewer == services.RoleOwner && others > 0:
		return i18n.T("{others, plural, one {You & # other} other {You & # others}}", "others", others)
	case c.Viewer == services.RoleOwner:
		return i18n.T("You")
	case others > 0:
		return i18n.T("{others, plural, one {{lead} & # other} other {{lead} & # others}}", "others", others, "lead", lead)
	}
	return lead
}

// roleLine is what the signed-in user is to the playlist ("" for a
// listener).
func roleLine(v services.CollaborationRole) string {
	switch v {
	case services.RoleOwner:
		return i18n.T("You started this playlist.")
	case services.RoleCollaborator:
		return i18n.T("You're a collaborator.")
	}
	return ""
}

// collaboratorsByline is a collaborative playlist's byline (Collaborators.tsx):
// the collaborators' faces and "Owner & n others", a button that opens the
// full list. It is made again when the words or the faces change.
func (p *playlists) collaboratorsByline(pg *page) {
	tk := theme.Current()
	collab := pg.collab.Peek().c
	label := collaboratorsLabel(collab)
	// A button that opens a dialog; named by the words alone (the faces'
	// initials stay out of the name) and described once, by the tooltip.
	btn := ui.ButtonBase().Key("collaborators").HasPopup(ui.PopupDialog).Label(label).Group().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Margin(0, 0, 0, -4), s.Padding(2, 4), s.Radius(tk.Radius["md"]), s.MinWidth(0)).Tooltip(i18n.T("View playlist collaborators"))
	btn.Children(func() {
		faces := ui.Row().Key("faces").Style(s.NoShrink(true)).Role(ui.RoleNone)
		faces.Children(func() {
			for i, pr := range collab.Collaborators[:min(stackFaces, len(collab.Collaborators))] {
				ring := ui.Box().Key(pr.ID).Style(s.Width(28), s.Height(28), s.Radius(14), s.NoShrink(true), s.Background(theme.C("ground")), s.Padding(2))
				if i > 0 {
					ring.Style(s.MarginStart(-6))
				}
				ring.Children(func() {
					kit.PersonAvatar(p.env.Art, personName(pr), pr.Art.Small, 24)
				})
			}
		})
		ui.Text(label).Style(s.FontSize(tk.Type["heading"].Size), s.FontWeight(500), s.TextColor(theme.C("ink")), s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
			s.GroupHover(s.Underline(true)))
	})
	btn.OnClick(func() { pg.collabOpen.Set(true) })
}

// collaboratorsDialog lists everyone who works on the playlist; it is made
// once with the page and its content as it opens.
func (p *playlists) collaboratorsDialog(pg *page) {
	kit.DialogFunc(pg.collabOpen, func() kit.DialogOpts {
		collab := pg.collab.Peek().c
		// translators: {0} is the number of collaborators.
		desc := i18n.T("{0, plural, one {# person can add songs to this playlist.} other {# people can add songs to this playlist.}}", "0", len(collab.Collaborators))
		if role := roleLine(collab.Viewer); role != "" {
			desc += " " + role
		}
		return kit.DialogOpts{Title: i18n.T("Collaborators"), Description: desc, MaxWidth: 420, Padding: 20, Gap: 20}
	}, func() {
		collab := pg.collab.Peek().c
		p.peopleList(pg, "people", i18n.T("Collaborators"), collab.Collaborators, collab.OwnerID)
		if len(collab.Former) > 0 {
			ui.Column().Key("former").Style(s.Gap(8)).Role(ui.RoleGroup).Children(func() {
				ui.Text(i18n.T("Former Collaborators")).Style(theme.Type("sub"), s.FontWeight(600), s.TextColor(theme.C("ink-muted")), s.SingleLine(true)).Role(ui.RoleHeading).Level(3)
				p.peopleList(pg, "former-people", i18n.T("Former Collaborators"), collab.Former, "")
			})
		}
	})
}

// peopleList is one scrollable list of people: round picture, name or
// @handle with the @handle under it, an "Owner" tag on the owner, each a link
// to the person's profile where Sona has the page.
func (p *playlists) peopleList(pg *page, key, label string, people []services.SocialProfile, ownerID string) {
	tk := theme.Current()
	win := ui.Current().Size()
	linked := p.env.Routed("/profile/x")
	bars := ui.NewScrollState()
	ui.ScrollView().Key(key).TrackScroll(bars).Style(s.MaxHeight(func() float32 { return min(win.Get().Height*0.6, 420) }), s.Margin(0, -8), kit.BarRoom(0, bars)).Children(func() {
		ui.Column().Role(ui.RoleList).Label(label).Children(func() {
			for _, pr := range people {
				// A person is a list item; a link to their profile is its
				// only child, named by everything the row shows.
				item := ui.Column().Key(pr.ID).Style(s.Width(s.Fill)).Role(ui.RoleListItem)
				item.Children(func() {
					var row ui.Element
					if linked {
						row = ui.ButtonBase().Key("link").Role(ui.RoleLink).Label(personLabel(pr, pr.ID == ownerID)).Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.C("hover"))))
						row.OnClick(func() {
							pg.collabOpen.Set(false)
							p.env.Nav.Push("/profile/" + pr.ID)
						})
					} else {
						row = ui.Row().Key("row")
					}
					row.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(6, 8), s.Radius(tk.Radius["md"]), s.Width(s.Fill))
					row.Children(func() {
						kit.PersonAvatar(p.env.Art, personName(pr), pr.Art.Small, 40)
						ui.Column().Key("names").Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
							ui.Text(personName(pr)).Style(theme.Type("ui"), s.TextColor(theme.C("ink")), s.SingleLine(true))
							if pr.Name != "" && pr.Handle != "" {
								ui.Text("@"+pr.Handle).Style(theme.Type("sub"), s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
							}
						})
						if pr.ID == ownerID {
							ui.Text(i18n.T("Owner")).Style(theme.Type("meta"), s.TextColor(theme.C("ink-faint")), s.SingleLine(true), s.NoShrink(true))
						}
					})
				})
			}
		})
	})
}

// personLabel is a person's name as a link reads it: the name, the @handle
// under it and the Owner tag, all the row shows.
func personLabel(pr services.SocialProfile, owner bool) string {
	parts := []string{personName(pr)}
	if pr.Name != "" && pr.Handle != "" {
		parts = append(parts, "@"+pr.Handle)
	}
	if owner {
		parts = append(parts, i18n.T("Owner"))
	}
	return strings.Join(parts, " ")
}

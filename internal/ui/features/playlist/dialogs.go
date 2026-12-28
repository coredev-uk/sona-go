package playlist

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// dialogKind is which playlist dialog is open (dialogs.ts's PlaylistDialog).
type dialogKind int

const (
	// dialogAdd picks a playlist to add items to; label names what is added.
	dialogAdd dialogKind = iota
	// dialogCreate makes a playlist holding items, in folder folderID ("" is
	// the top level).
	dialogCreate
	// dialogDetails edits the name, description and visibility of library
	// playlist id.
	dialogDetails
	// dialogFolder makes a folder, or renames folder.
	dialogFolder
	// dialogMove moves library playlist id (named name) from folder folderID
	// to another.
	dialogMove
	// dialogCover picks the cover of library playlist id (named name).
	dialogCover
)

// slot is the dialog component that shows kind k: the new-playlist form and
// the details form are one.
func (k dialogKind) slot() int {
	switch k {
	case dialogAdd:
		return slotAdd
	case dialogCreate, dialogDetails:
		return slotPlaylist
	case dialogFolder:
		return slotFolder
	case dialogMove:
		return slotMove
	}
	return slotCover
}

// The dialog components the host makes, one each.
const (
	slotAdd = iota
	slotPlaylist
	slotFolder
	slotMove
	slotCover
	slots
)

// dialogState is the dialog to show and what it was opened with.
type dialogState struct {
	kind  dialogKind
	items []services.PlaylistItem
	label string
	// folderID is the folder a new playlist is created in ("" the top
	// level); for dialogMove, the playlist's current folder.
	folderID    string
	id, name    string
	description string
	isPublic    bool
	// folder is the folder being renamed (nil: a new one).
	folder *services.PlaylistFolder
}

// dialogs is the playlist dialogs: one at a time, the form of the open one
// reset each time one is shown (PlaylistDialogs.tsx). Made by newDialogs;
// the host (dialogHost) makes the dialogs. Main thread only, like every view.
type dialogs struct {
	// ctx is the window's context, taken as the host is made.
	ctx *ui.Context
	// s is what the open dialog was opened with, read as its content is made.
	s dialogState
	// opens say which dialog shows: each dialog component has its own.
	opens [slots]*ui.Signal[bool]
	// gen counts the dialogs shown: a callback that comes back after its
	// dialog went (a create that took a while) knows by it, and a dialog
	// shown again while open makes its content anew.
	gen *ui.Signal[int]

	// The forms: the name, description and visibility of a playlist, or the
	// name of a folder; busy while a request is out.
	name, description *ui.Signal[string]
	public            *ui.Signal[bool]
	busy              *ui.Signal[bool]
	// query filters the add picker's playlists.
	query *ui.Signal[string]

	// The cover picker: the option chosen and not yet confirmed ("" none),
	// what a failed upload says, and whether the first stop took the focus.
	coverPick, coverErr *ui.Signal[string]
	focused             bool
	// nav is the keyboard navigation of a picker's options.
	nav kit.GridNav

	// seen is the tree nodes was built from: the pickers rebuild only when
	// the query hands them another.
	seen  services.PlaylistTree
	nodes []*treeNode
}

func newDialogs() dialogs {
	d := dialogs{
		gen:  ui.NewSignal(0),
		name: ui.NewSignal(""), description: ui.NewSignal(""),
		public: ui.NewSignal(false), busy: ui.NewSignal(false),
		query:     ui.NewSignal(""),
		coverPick: ui.NewSignal(""), coverErr: ui.NewSignal(""),
		nav: kit.GridNav{Count: 1, Columns: 1, Ends: true},
	}
	for i := range d.opens {
		d.opens[i] = ui.NewSignal(false)
	}
	return d
}

// show opens dialog s, replacing the one that is open.
func (d *dialogs) show(s dialogState) {
	d.s = s
	d.nav = kit.GridNav{Count: 1, Columns: 1, Ends: true}
	d.focused = false
	d.query.Set("")
	d.busy.Set(false)
	d.coverPick.Set("")
	d.coverErr.Set("")
	d.name.Set("")
	d.description.Set("")
	d.public.Set(false)
	switch s.kind {
	case dialogDetails:
		d.name.Set(s.name)
		d.description.Set(s.description)
		d.public.Set(s.isPublic)
	case dialogFolder:
		if s.folder != nil {
			d.name.Set(s.folder.Name)
		}
	}
	d.gen.Update(func(n int) int { return n + 1 })
	for i, open := range d.opens {
		open.Set(i == s.kind.slot())
	}
}

// isOpen reports whether a dialog shows.
func (d *dialogs) isOpen() bool {
	for _, open := range d.opens {
		if open.Get() {
			return true
		}
	}
	return false
}

// closeAll closes the open dialog.
func (d *dialogs) closeAll() {
	for _, open := range d.opens {
		open.Set(false)
	}
}

// closeGen closes the open dialog, if dialog gen is still the one shown (a
// request that finishes after the user moved on leaves the next one alone).
func (d *dialogs) closeGen(gen int) {
	if d.isOpen() && d.gen.Get() == gen {
		d.closeAll()
	}
}

// release ends dialog gen's request: its form is usable again.
func (d *dialogs) release(gen int) {
	if d.gen.Get() == gen {
		d.busy.Set(false)
	}
}

// treeNodes is the folder tree of t, as the pickers list it (no playlists
// left out: v0.2.0 passed no hidden set), built again only when the query
// gave another tree.
func (d *dialogs) treeNodes(t services.PlaylistTree) []*treeNode {
	if d.nodes == nil || !sameTree(d.seen, t) {
		d.seen, d.nodes = t, buildTree(t, nil)
	}
	return d.nodes
}

// sameTree reports whether a and b are the same data (the query hands out
// one slice until it fetches again).
func sameTree(a, b services.PlaylistTree) bool {
	if len(a.Folders) != len(b.Folders) || len(a.Playlists) != len(b.Playlists) {
		return false
	}
	if len(a.Folders) > 0 && &a.Folders[0] != &b.Folders[0] {
		return false
	}
	return len(a.Playlists) == 0 || &a.Playlists[0] == &b.Playlists[0]
}

// Maximum lengths of the fields (v0.2.0's maxLength).
const (
	maxNameRunes        = 200
	maxDescriptionRunes = 1000
)

func limitRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// limited keeps the field's text within n runes as it is typed or pasted.
func limited(field *ui.Signal[string], n int) {
	ui.Watch(field.Get, func(v, _ string) {
		if cut := limitRunes(v, n); cut != v {
			field.Set(cut)
		}
	})
}

// dialogHost makes the dialogs (the Layer slot: they are overlays, take no
// room in the layout, and make their content while open).
func (p *playlists) dialogHost() {
	p.dialogs.ctx = ui.Current()
	p.addDialog()
	p.playlistDialog()
	p.folderDialog()
	p.moveDialog()
	p.coverDialog()
}

// dialog makes the dialog component of slot: opts says how it looks as it
// opens, and content makes what it holds, made anew when the dialog is shown
// again while open.
func (p *playlists) dialog(slot int, opts func() kit.DialogOpts, content func()) {
	d := &p.dialogs
	kit.DialogFunc(d.opens[slot], opts, func() {
		ui.DynamicOn(d.gen.Get, func(int) { content() })
	})
}

// dialogHeader is a dialog's title (16 semibold) and the muted line under
// it (v0.2.0's gap-1 DialogHeader with text-heading and text-sub); oneLine
// keeps a long description (a playlist's name) to one line. A dialog that
// says its line elsewhere passes none.
func dialogHeader(title, description string, oneLine bool) {
	ui.Column().Key("header").Style(style.Gap(4), style.Width(style.Fill), style.MinWidth(0)).Children(func() {
		theme.Text(title, "heading").Key("title").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(2)
		if description == "" {
			return
		}
		d := theme.Text(description, "secondary").Key("description").Style(style.TextColor(theme.C("ink-muted")))
		if oneLine {
			d.Style(style.SingleLine(true))
		}
	})
}

// formOpts shapes a playlist dialog of fields: padded, headed by title and
// description.
func formOpts(maxW float32, title, description string) kit.DialogOpts {
	return kit.DialogOpts{Title: title, Description: description, HideHeader: true, MaxWidth: maxW, Padding: 24, Gap: 20}
}

// pickerOpts shapes a playlist dialog of a list: no padding of its own.
func pickerOpts(maxW float32, title, description string) kit.DialogOpts {
	return kit.DialogOpts{Title: title, Description: description, HideHeader: true, Bare: true, MaxWidth: maxW}
}

// pickerHead is a picker's header: its description (a name) on one line,
// inset 20.
func pickerHead(title, description string) {
	ui.Column().Key("head").Style(style.Width(style.Fill), style.Padding(20, 20, 12, 20)).Children(func() {
		dialogHeader(title, description, true)
	})
}

// dialogField is a labelled control: the label 14 medium, 6 above it; a
// click on the label focuses the control (v0.2.0's <label>).
func dialogField(key, label string, control func() ui.Element) {
	ui.Column().Key(key).Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
		l := ui.Row().Key("label")
		l.Children(func() {
			theme.Text(label, "label").Style(style.TextColor(theme.C("ink")))
		})
		field := control()
		l.OnClick(func() { field.Focus() })
	})
}

// listMaxHeight is how tall a picker's list may be in a dialog of at most
// maxH (min(maxH, 85% of the window)), less its header and field: a reader
// of the window's height.
func listMaxHeight(maxH, chrome float32) func() float32 {
	win := ui.Current().Size()
	return func() float32 { return max(min(maxH, win.Get().Height*0.85)-chrome, 96) }
}

// option is one row of a picker: an icon or a cover, a title, a line under
// it, and the check of the current choice.
type option struct {
	key, title, meta string
	// icon is a Lucide name for a row with no cover (art is used when it is
	// empty).
	icon, art string
	current   bool
	// focus gives the row the focus when it is made.
	focus bool
	pick  func()
}

// optionRow builds picker row i: 44 high, hover and keyboard focus tint it,
// and Up, Down, Home and End move among the rows (d.nav).
func (p *playlists) optionRow(i int, o option) {
	d := &p.dialogs
	tk := theme.Current()
	at := func() int { return i }
	hover := theme.C("hover")
	s := ui.ButtonBase().Key(o.key).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Width(style.Fill), style.Height(44),
		style.Padding(0, 8), style.Gap(12), style.Radius(tk.Radius["md"]), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(hover)), style.FocusVisible(style.Background(hover))).Label(o.title)
	// The row is one piece for assistive technology: the line under the
	// title and the check of the current choice ride in its description.
	switch {
	case o.meta != "" && o.current:
		s.Description(o.meta + " · " + i18n.T("Current"))
	case o.current:
		s.Description(i18n.T("Current"))
	case o.meta != "":
		s.Description(o.meta)
	}
	if o.focus {
		s.AutoFocus()
	}
	s.Children(func() {
		if o.icon != "" {
			ui.Box().Key("icon").Style(style.Width(32), style.Height(32), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
				style.Radius(tk.Radius["sm"]), style.Background(hover)).Children(func() {
				theme.Glyph(o.icon, 16, theme.GlyphOpts{Color: theme.C("ink-muted")})
			})
		} else {
			kit.Artwork(p.env.Art, o.art, 32, kit.ArtOpts{Edge: true}).Key("art").Style(style.NoShrink(true))
		}
		ui.Column().Key("text").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			theme.Text(o.title, "body").Key("title").Style(style.TextColor(theme.C("ink")), style.SingleLine(true))
			if o.meta != "" {
				theme.Text(o.meta, "meta").Key("meta").Style(style.TextColor(theme.C("ink-faint")), style.SingleLine(true))
			}
		})
		if o.current {
			// Inside the row, which is one piece for assistive technology:
			// the description above says it; the label finds the mark.
			ui.Icon(theme.Icon("check")).Key("current").Style(style.FontSize(16), style.TextColor(theme.C("ink-muted")), style.NoShrink(true)).Label(i18n.T("Current"))
		}
	})
	d.nav.Claim(s, at)
	s.OnClick(o.pick)
	d.nav.Keys(s, at, nil)
}

// groupHeading is the small muted heading over a group of options: a
// folder's path with its icon, or a section's name.
func groupHeading(key, text string, folder bool) {
	ui.Row().Key(key).Style(style.Padding(16, 8, 4, 8), style.Gap(6), style.Align(style.Center)).Children(func() {
		if folder {
			ui.Icon(theme.Icon("folder-closed")).Key("icon").Style(style.FontSize(12), style.TextColor(theme.C("ink-faint")))
		}
		theme.Text(text, "meta").Key("text").Style(style.TextColor(theme.C("ink-faint"))).Role(ui.RoleHeading).Level(3)
	})
}

// addList is what the add picker lists now.
type addList struct {
	recents []services.TreePlaylist
	groups  []targetGroup
	pending bool
	query   string
	// empty says why nothing is listed ("" when something is).
	empty string
}

// addDialog is the "Add to playlist" picker: a search field, a "New playlist"
// row, Apple's recent targets (when not filtering), then the playlists the
// user can edit, grouped by folder (PlaylistDialogs.tsx's AddToPlaylist).
func (p *playlists) addDialog() {
	d := &p.dialogs
	p.dialog(slotAdd, func() kit.DialogOpts {
		return pickerOpts(448, i18n.T("Add to Playlist"), d.s.label)
	}, p.addContent)
}

func (p *playlists) addContent() {
	d := &p.dialogs
	s := d.s
	const chrome = 120 // the header and the search field
	tree := ui.NewMemoFunc(func() store.Result[services.PlaylistTree] { return p.tree() }, nil)
	recent := ui.NewMemoFunc(func() store.Result[[]string] { return p.recentTargets() }, nil)
	list := ui.NewMemoFunc(func() addList {
		t, r := tree.Get(), recent.Get()
		var nodes []*treeNode
		if t.HasData {
			nodes = d.treeNodes(t.Data)
		}
		q := d.query.Get()
		recents, groups := addTargets(nodes, r.Data, q)
		d.nav.Count = 1 + len(recents)
		for _, g := range groups {
			d.nav.Count += len(g.Items)
		}
		l := addList{recents: recents, groups: groups, pending: !t.HasData && t.Err == nil, query: q}
		if len(recents) == 0 && len(groups) == 0 {
			switch q := strings.TrimSpace(q); {
			case q != "":
				l.empty = i18n.T("No playlist you can edit is called “{trimmed}”.", "trimmed", q)
			case l.pending:
				l.empty = i18n.T("Loading your playlists…")
			default:
				l.empty = i18n.T("You have no playlists you can edit yet.")
			}
		}
		return l
	}, nil)

	pickerHead(i18n.T("Add to Playlist"), s.label)
	ui.Box().Key("find").Style(style.Width(style.Fill), style.Padding(0, 20, 12, 20)).Children(func() {
		find := kit.SearchField(d.query, kit.SearchFieldOpts{Placeholder: i18n.T("Find a playlist")})
		find.AutoFocus()
		find.OnShortcut(0, ui.KeyDown, func() { d.nav.Want(0) })
	})

	add := func(tp services.TreePlaylist) func() {
		return func() {
			d.closeAll()
			p.addToPlaylistNow(tp.Playlist.ID, tp.Playlist.Name, s.items, s.label)
		}
	}
	row := func(prefix string, i int, tp services.TreePlaylist) {
		p.optionRow(i, option{
			key: prefix + tp.Playlist.ID, title: tp.Playlist.Name, art: tp.Playlist.Art.Small,
			meta: i18n.SongCount(tp.Playlist.TrackCount), pick: add(tp),
		})
	}
	ui.ScrollView().Key("list").Style(style.Width(style.Fill), style.MaxHeight(listMaxHeight(640, chrome))).Children(func() {
		ui.Column().Key("options").Style(style.Width(style.Fill), style.Padding(0, 12, 12, 12)).Role(ui.RoleGroup).Children(func() {
			ui.Dynamic(func() {
				l := list.Get()
				i := 0
				p.optionRow(i, option{
					key: "new", title: i18n.T("New playlist"), icon: "plus",
					pick: func() {
						d.show(dialogState{kind: dialogCreate, items: s.items, label: s.label})
					},
				})
				i++
				if len(l.recents) > 0 {
					groupHeading("recent", i18n.T("Recent"), false)
					for _, tp := range l.recents {
						row("recent:", i, tp)
						i++
					}
				}
				for _, g := range l.groups {
					title, folder := g.Path, g.Path != ""
					if !folder {
						title = i18n.T("Playlists")
					}
					groupHeading("group:"+g.Path, title, folder)
					for _, tp := range g.Items {
						row("in:", i, tp)
						i++
					}
				}
			})
			// A status, read as the filter or the load changes what it says;
			// the note turning up is announced here, as a status is not read
			// when it first appears. The focus stays in the field.
			ui.Show(func() bool { return list.Get().empty != "" }, func() {
				theme.Text(func() string { return list.Get().empty }, "secondary").Key("empty").
					Style(style.TextColor(theme.C("ink-muted")), style.Padding(16, 8, 0, 8)).Role(ui.RoleStatus)
				kit.AnnounceMounted(list.Peek().empty)
			})
		})
	})
}

// playlistDialog is the form of a new playlist (dialogCreate) and of a
// library playlist's details (dialogDetails): name, description, and
// whether it shows on the user's profile (PlaylistDialogs.tsx's
// PlaylistForm).
func (p *playlists) playlistDialog() {
	p.dialog(slotPlaylist, func() kit.DialogOpts {
		title, description := p.playlistWords()
		return formOpts(448, title, description)
	}, p.playlistContent)
}

// playlistWords are the title and the line under it of the open playlist
// form.
func (p *playlists) playlistWords() (title, description string) {
	s := p.dialogs.s
	title, description = i18n.T("New Playlist"), i18n.T("Add Songs From Any Album, Playlist or Search Result.")
	switch {
	case s.kind == dialogDetails:
		title, description = i18n.T("Edit Playlist"), i18n.T("Changes Appear in Apple Music on All Your Devices.")
	case len(s.items) > 0:
		description = i18n.T("With {withLabel}.", "withLabel", s.label)
	}
	return title, description
}

func (p *playlists) playlistContent() {
	d := &p.dialogs
	editing := d.s.kind == dialogDetails
	title, description := p.playlistWords()
	dialogHeader(title, description, false)
	limited(d.name, maxNameRunes)
	limited(d.description, maxDescriptionRunes)
	label := func() string {
		busy := d.busy.Get()
		switch {
		case editing && busy:
			return i18n.T("Saving…")
		case editing:
			return i18n.T("Save")
		case busy:
			return i18n.T("Creating…")
		}
		return i18n.T("Create playlist")
	}
	blocked := func() bool { return strings.TrimSpace(d.name.Get()) == "" || d.busy.Get() }
	submit := func() {
		if !blocked() {
			p.submitPlaylist()
		}
	}
	dialogField("name", i18n.T("Name"), func() ui.Element {
		name := kit.Input(d.name, kit.InputOpts{A11yLabel: i18n.T("Name")})
		name.AutoFocus()
		name.OnSubmit(submit)
		name.Style(style.Width(style.Fill))
		return name.Element
	})
	dialogField("description", i18n.T("Description"), func() ui.Element {
		return kit.TextArea(d.description, kit.TextAreaOpts{
			Placeholder: i18n.T("Optional"), A11yLabel: i18n.T("Description"), Rows: 3,
		}).Element
	})
	ui.Row().Key("public").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(16)).Children(func() {
		text := ui.Column().Key("text").Style(style.Grow(1), style.MinWidth(0))
		text.Children(func() {
			theme.Text(i18n.T("Show on my profile"), "label").Key("title").Style(style.TextColor(theme.C("ink")))
			theme.Text(i18n.T("People who follow you can find and play it."), "meta").Key("hint").Style(style.TextColor(theme.C("ink-faint")))
		})
		text.OnClick(func() { d.public.Update(func(on bool) bool { return !on }) })
		kit.Switch(d.public, kit.SwitchOpts{A11yLabel: i18n.T("Show on my profile")}).Style(style.NoShrink(true))
	})
	kit.DialogFooter(d.opens[slotPlaylist], false, func() {
		kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost}).Key("cancel").OnClick(d.closeAll)
		kit.Button(label, kit.ButtonOpts{Disabled: blocked}).Key("submit").OnClick(submit)
	})
}

// submitPlaylist saves the details or creates the playlist the open form
// describes, off the main thread.
func (p *playlists) submitPlaylist() {
	d := &p.dialogs
	s, gen := d.s, d.gen.Get()
	in := services.PlaylistInput{Name: d.name.Get(), Description: d.description.Get(), IsPublic: d.public.Get()}
	d.busy.Set(true)
	if s.kind == dialogDetails {
		p.run(i18n.T("Couldn't save the playlist"),
			func(ctx context.Context) error { return p.api.Update(ctx, s.id, in) },
			func(ok bool) {
				d.release(gen)
				if ok {
					p.env.Queries.Invalidate(keyDetail(s.id))
					d.closeGen(gen)
				}
			})
		return
	}
	go func() {
		created, err := p.api.Create(context.Background(), in, s.items, s.folderID)
		p.env.Post(func() {
			if err != nil {
				kit.ToastFailure(i18n.T("Couldn't create the playlist"), err)
				d.release(gen)
				return
			}
			d.closeGen(gen)
			if len(s.items) == 0 {
				p.openPlaylist(created.ID)
				return
			}
			kit.ShowToast(kit.ToastSpec{
				Title:    i18n.T("Added {label} to “{pname}”", "label", s.label, "pname", created.Name),
				Action:   i18n.T("Open"),
				OnAction: func() { p.openPlaylist(created.ID) },
			})
		})
	}()
}

// folderDialog is the form of a new folder, or of renaming one
// (PlaylistDialogs.tsx's FolderForm).
func (p *playlists) folderDialog() {
	d := &p.dialogs
	p.dialog(slotFolder, func() kit.DialogOpts {
		title, _ := folderWords(d.s.folder != nil)
		return formOpts(384, title, i18n.T("Folders group playlists in the sidebar on all your devices."))
	}, p.folderContent)
}

// folderWords are the title and the submit button of the folder form.
func folderWords(renaming bool) (title, submit string) {
	if renaming {
		return i18n.T("Rename Folder"), i18n.T("Rename")
	}
	return i18n.T("New Folder"), i18n.T("Create folder")
}

func (p *playlists) folderContent() {
	d := &p.dialogs
	title, submitLabel := folderWords(d.s.folder != nil)
	dialogHeader(title, i18n.T("Folders group playlists in the sidebar on all your devices."), false)
	limited(d.name, maxNameRunes)
	blocked := func() bool { return strings.TrimSpace(d.name.Get()) == "" || d.busy.Get() }
	submit := func() {
		if !blocked() {
			p.submitFolder()
		}
	}
	dialogField("name", i18n.T("Name"), func() ui.Element {
		name := kit.Input(d.name, kit.InputOpts{A11yLabel: i18n.T("Name")})
		name.AutoFocus()
		name.OnSubmit(submit)
		name.Style(style.Width(style.Fill))
		return name.Element
	})
	kit.DialogFooter(d.opens[slotFolder], false, func() {
		kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Ghost}).Key("cancel").OnClick(d.closeAll)
		kit.Button(submitLabel, kit.ButtonOpts{Disabled: blocked}).Key("submit").OnClick(submit)
	})
}

// submitFolder creates or renames the folder the open form describes, off the
// main thread.
func (p *playlists) submitFolder() {
	d := &p.dialogs
	s, gen, name := d.s, d.gen.Get(), d.name.Get()
	d.busy.Set(true)
	what, call := i18n.T("Couldn't create the folder"), func(ctx context.Context) error {
		_, err := p.api.CreateFolder(ctx, name)
		return err
	}
	if s.folder != nil {
		id := s.folder.ID
		what, call = i18n.T("Couldn't rename the folder"), func(ctx context.Context) error {
			return p.api.RenameFolder(ctx, id, name)
		}
	}
	p.run(what, call, func(ok bool) {
		d.release(gen)
		if ok {
			d.closeGen(gen)
		}
	})
}

// moveDialog lists "Top level" and every folder by path, the current one
// checked (PlaylistDialogs.tsx's MoveToFolder).
func (p *playlists) moveDialog() {
	d := &p.dialogs
	p.dialog(slotMove, func() kit.DialogOpts {
		return pickerOpts(384, i18n.T("Move to Folder"), d.s.name)
	}, p.moveContent)
}

func (p *playlists) moveContent() {
	d := &p.dialogs
	s := d.s
	const chrome = 76 // the header
	tree := ui.NewMemoFunc(func() store.Result[services.PlaylistTree] { return p.tree() }, nil)
	type folders struct {
		paths   []folderPath
		settled bool
	}
	list := ui.NewMemoFunc(func() folders {
		t := tree.Get()
		var f folders
		if t.HasData {
			f.paths = folderPaths(d.treeNodes(t.Data), "")
		}
		f.settled = t.HasData || t.Err != nil
		d.nav.Count = 1 + len(f.paths)
		return f
	}, nil)
	move := func(folderID, folder string) {
		d.closeAll()
		if folderID != s.folderID {
			p.moveTo(s.id, s.name, folderID, folder)
		}
	}
	pickerHead(i18n.T("Move to Folder"), s.name)
	ui.ScrollView().Key("list").Style(style.Width(style.Fill), style.MaxHeight(listMaxHeight(560, chrome))).Children(func() {
		ui.Column().Key("options").Style(style.Width(style.Fill), style.Padding(0, 12, 12, 12)).Role(ui.RoleGroup).Children(func() {
			ui.Dynamic(func() {
				l := list.Get()
				p.optionRow(0, option{
					key: "top", title: i18n.T("Top level"), icon: "list-music", current: s.folderID == "", focus: true,
					pick: func() { move("", "") },
				})
				for i, f := range l.paths {
					p.optionRow(i+1, option{
						key: "folder:" + f.Folder.ID, title: f.Path, icon: "folder-closed", current: f.Folder.ID == s.folderID,
						pick: func() { move(f.Folder.ID, f.Folder.Name) },
					})
				}
				if len(l.paths) == 0 && l.settled {
					theme.Text(i18n.T("You have no folders yet. Create one from the sidebar’s Playlists menu."), "secondary").Key("empty").
						Style(style.TextColor(theme.C("ink-muted")), style.Padding(12, 8, 0, 8))
				}
			})
		})
	})
}

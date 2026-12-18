package search

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

const (
	// hintStale is how long suggestions stay fresh.
	hintStale = 5 * time.Minute
	// maxRecent is how many recent entries the empty field lists.
	maxRecent = 6
	// maxLibraryHints is how many library matches the field suggests.
	maxLibraryHints = 6
	// fieldMaxWidth is the field's widest (max-w-[520px]).
	fieldMaxWidth = 520
)

// keyHints is the catalog suggestions of a partial term (v0.2.0's
// keys.catalogSearchHints).
func keyHints(term string) store.Key { return store.Key{"catalog", "search-hints", term} }

type optionKind uint8

const (
	optTerm   optionKind = iota // a completion of what is typed
	optItem                     // a top result that opens directly
	optRecent                   // a remembered term or opened item
)

// option is one row of the suggestion list.
type option struct {
	kind    optionKind
	key     string
	term    string // optTerm: the term searched
	display string // optTerm: the completion as shown
	item    services.Item
	entry   services.RecentSearch
}

// hintData is what the suggestions list: completions then items.
type hintData struct {
	terms []services.SearchTerm
	items []services.Item
}

// popRow is one row of the suggestion list as shown: a group heading or an
// option (index is its place among the options, which the keys move over).
type popRow struct {
	heading    bool
	id         string // heading: its key
	icon, text string // heading
	o          option
	index      int
}

// listData is what the open field lists: its options and the rows they make.
type listData struct {
	opts []option
	rows []popRow
}

// field is the top bar's search field (v0.2.0's SearchField.tsx): suggestions
// as you type (completions and top results that open directly), recent
// searches when empty, Enter to search. The search.focus shortcut focuses it
// from anywhere; Up and Down move through the list, Escape closes it, and
// Down with the list closed moves into the results.
//
// Its state is signals made once with the feature, so a draft, the active row
// and the focus survive the shell making the top bar again (a theme change).
type field struct {
	s *search

	// text is the draft; it belongs to the location and scope it was typed
	// at (at): any navigation hands the field back to the route's query.
	text *ui.Signal[string]
	at   string

	open   *ui.Signal[bool]
	active *ui.Signal[int] // the option the keys or the pointer are on; -1: the field
	// focus is FocusBind's field: 1 wants the input focused, 0 not (Escape
	// and picking a result blur it).
	focus *ui.Signal[int]
	// toResults counts the times Down was pressed with the field's list
	// closed on /search: the page moves the focus into its first result.
	toResults *ui.Signal[int]
	// in is the text input of the top bar built last.
	in *ui.TextInputElement

	// last are the suggestions of the last answer, kept while the next load
	// (v0.2.0's placeholderData: (prev) => prev).
	last      hintData
	lastScope string

	// reveal scrolls the active row into view, once, after the keys moved it.
	reveal bool
}

func newField(s *search) *field {
	return &field{
		s: s, text: ui.NewSignal(""), open: ui.NewSignal(false), active: ui.NewSignal(-1),
		focus: ui.NewSignal(0), toResults: ui.NewSignal(0),
	}
}

// focusAndSelect is the search.focus shortcut: focus the field and select
// its text (field.ts's focusSearchField). The selection is made even when
// the field has the focus already, so typing replaces the query.
func (f *field) focusAndSelect() {
	if f.in == nil {
		f.focus.Set(1)
		return
	}
	f.in.Focus()
	f.in.SetTextSelection(0, utf8.RuneCountInString(f.text.Peek()))
}

func (f *field) close() {
	f.open.Set(false)
	f.active.Set(-1)
}

// scope is the scope the route names (followed).
func (f *field) scope() string {
	_, scope := searchParams(f.s.env.Nav.Location())
	return scope
}

// place is where the field's draft belongs.
type place struct{ path, q, scope string }

// build is the TopBarSearch slot.
func (f *field) build() {
	c := ui.Current()
	env := f.s.env

	// A draft belongs to its location: any navigation hands the field back to
	// the route's query.
	ui.Watch(func() place {
		q, scope := searchParams(env.Nav.Location())
		return place{env.Nav.Path(), q, scope}
	}, func(p place, _ place) {
		if at := p.path + "\n" + p.q + "\n" + p.scope; at != f.at {
			f.at = at
			f.text.Set(p.q)
			f.active.Set(-1)
		}
	})

	typed := ui.NewMemo(func() string { return strings.TrimSpace(f.text.Get()) })
	rest := kit.NewDebounce(typed.Get, nil)
	hints := ui.NewMemoFunc(func() hintData { return f.hints(rest.Text(), f.scope(), f.open.Get()) }, nil)
	list := ui.NewMemoFunc(func() listData {
		typed, scope, h := typed.Get(), f.scope(), hints.Get()
		opts := f.options(typed, scope, h, f.s.recent().Data)
		return listData{opts: opts, rows: popRows(opts, typed, scope, len(h.terms) > 0)}
	}, nil)
	shown := ui.NewMemo(func() bool { return f.open.Get() && len(list.Get().opts) > 0 })

	var in *ui.TextInputElement
	box := ui.Row().Role(ui.RoleSearch).Key("search")
	box.Children(func() {
		theme.Glyph("search", 16, theme.GlyphOpts{Color: theme.C("ink-faint")}).Style(style.NoShrink(true))
		t := theme.Current().Type["body"]
		in = ui.TextInputBase(f.text).Placeholder(func() string { return fieldPlaceholder(f.scope()) }).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyTab {
					f.close() // Tab closes the list and the focus moves on
				}
				return false
			}).
			OnChange(func() {
				f.open.Set(true)
				f.active.Set(-1)
			}).
			OnSubmit(func() {
				scope, opts := f.scope(), list.Peek().opts
				if i := f.active.Peek(); i >= 0 && i < len(opts) {
					f.pick(opts[i], scope)
				} else {
					f.search(f.text.Peek(), scope)
				}
			})
		in.Key("input")
		in.Role(ui.RoleComboBox)
		in.Label(i18n.T("Search"))
		in.FocusRing(false)
		in.FocusBind(f.focus, 1)
		in.Expanded(shown)
		in.Style(style.Grow(1), style.MinWidth(0), style.FontSize(t.Size), style.FixedLineHeight(t.LineHeight),
			style.PlaceholderColor(theme.C("ink-faint")), style.TextColor(theme.C("ink")))
		in.OnFocus(func(on bool) {
			if on {
				f.open.Set(true)
			} else {
				f.close() // blur out of the form closes the list
			}
		})
		in.OnClick(func() { f.open.Set(true) })
		in.OnShortcut(0, ui.KeyDown, func() {
			if !shown.Peek() && env.Nav.Path() == searchPath {
				f.toResults.Update(func(n int) int { return n + 1 }) // the list is closed: Down moves into the results
				return
			}
			f.move(1, len(list.Peek().opts))
		})
		in.OnShortcut(0, ui.KeyUp, func() { f.move(-1, len(list.Peek().opts)) })
		in.OnShortcut(0, ui.KeyEscape, func() {
			if shown.Peek() {
				f.close()
			} else {
				f.focus.Set(0)
			}
		})
		f.in = in
		f.trailing(in)
	})
	box.OnClick(func() { in.Focus() })
	raised, hover, controlLine := theme.C("raised"), theme.C("hover"), theme.C("control-line")
	box.Style(style.Width(style.Fill), style.MaxWidth(fieldMaxWidth), style.Height(32), style.Padding(0, 6, 0, 12), style.Gap(8), style.Align(style.Center),
		style.Cursor(style.CursorText), style.Radius(theme.Current().Radius["md"]), style.BorderWidth(1),
		style.Background(func() style.Color {
			if in.Focused() {
				return raised
			}
			return hover
		}),
		style.BorderColor(func() style.Color {
			if in.Focused() {
				return controlLine
			}
			return style.Transparent
		}),
		theme.FadeStyle("feedback"))

	ui.Show(shown.Get, func() { f.popup(c, box, in, list, typed) })
}

// move moves the active row by delta over count options and opens the list.
func (f *field) move(delta, count int) {
	f.open.Set(true)
	f.reveal = true
	f.active.Set(moveActive(f.active.Peek(), delta, count))
}

// fieldPlaceholder says where the field searches.
func fieldPlaceholder(scope string) string {
	if scope == scopeLibrary {
		return i18n.T("Search in library")
	}
	return i18n.T("Search in Apple Music")
}

// trailing is the field's right edge: the Clear button while it holds
// text, else the search.focus chord's hint.
func (f *field) trailing(in *ui.TextInputElement) {
	ui.Show(func() bool { return f.text.Get() != "" }, func() {
		ui.ButtonBase().Key("clear").Style(style.NoShrink(true), style.Width(24), style.Height(24), style.Radius(theme.Current().Radius["sm"]),
			style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
			style.Hover(style.Background(theme.C("active")))).
			KeepFocus().Label(i18n.T("Clear search")).
			Children(func() {
				ink := theme.C("ink-faint")
				theme.Glyph("x", 14, theme.GlyphOpts{Color: ink})
			}).
			OnClick(func() {
				f.text.Set("")
				f.active.Set(-1)
				in.Focus()
			})
	}, func() {
		// The first key search.focus answers to now; none (the user unbound it)
		// hints at nothing.
		ui.Dynamic(func() {
			keys := f.s.env.KeysOf("search.focus")
			if len(keys) == 0 {
				return
			}
			// The chord is for the eye only: it takes no pointer and no focus.
			ui.Row().Key("chord").Style(style.NoShrink(true), style.Gap(2), style.Align(style.Center), style.Margin(0, 2, 0, 0)).Role(ui.RoleNone).IgnoreInput(true).Children(func() {
				for i, part := range kit.ChordParts(keys[0]) {
					ui.Row().Key("cap:"+string(rune('0'+i))).Style(style.Height(20), style.MinWidth(20), style.Padding(0, 4, 0, 4), style.Align(style.Center), style.Justify(style.Center),
						style.Radius(theme.Current().Radius["sm"]), style.BorderWidth(1), style.BorderColor(theme.C("control-line"))).Role(ui.RoleNone).
						Children(func() {
							theme.Text(part, "meta").Style(style.FontWeight(500), style.TextColor(theme.C("ink-muted"))).Role(ui.RoleNone)
						})
				}
			})
		})
	})
}

// hints are the suggestions for term (v0.2.0's useHints): the catalog's
// completions and top results, or the library's matches (up to six, artists,
// albums, playlists, songs), cached five minutes, the previous answer kept
// while the next loads, no retry. enabled is whether the list is open. It
// reads the store: call it in a memo.
func (f *field) hints(term, scope string, enabled bool) hintData {
	if scope != f.lastScope {
		f.last, f.lastScope = hintData{}, scope
	}
	if !enabled || term == "" {
		return f.last
	}
	api, queries := f.s.api, f.s.env.Queries
	if scope == scopeLibrary {
		r := store.Use(queries, store.LibrarySearch(term, 3), func(ctx context.Context) (services.LibrarySearch, error) {
			return api.Library(ctx, term, 3)
		}, store.Options{Stale: hintStale})
		if r.HasData {
			artists, albums, playlists, songs := libraryCards(r.Data)
			var items []services.Item
			for _, l := range [][]services.Item{artists, albums, playlists, songs} {
				items = append(items, l...)
			}
			f.last = hintData{items: items[:min(len(items), maxLibraryHints)]}
		}
		return f.last
	}
	r := store.Use(queries, keyHints(term), func(ctx context.Context) (services.SearchHints, error) {
		return api.Hints(ctx, term)
	}, store.Options{Stale: hintStale})
	if r.HasData {
		f.last = hintData{terms: r.Data.Terms, items: r.Data.Items}
	}
	return f.last
}

// options are the list's rows: completions then items for typed text, else
// the recent entries (terms of this scope, and opened items), up to six.
func (f *field) options(typed, scope string, h hintData, recent []services.RecentSearch) []option {
	var out []option
	if typed != "" {
		for _, t := range h.terms {
			out = append(out, option{kind: optTerm, key: "t:" + t.Term, term: t.Term, display: t.Display})
		}
		for _, it := range h.items {
			out = append(out, option{kind: optItem, key: "i:" + it.Kind + ":" + it.ID, item: it})
		}
		return out
	}
	for _, r := range recent {
		if !recentVisible(r, scope) {
			continue
		}
		out = append(out, option{kind: optRecent, key: "r:" + r.Key, entry: r})
		if len(out) == maxRecent {
			break
		}
	}
	return out
}

// popRows are the rows of the list as shown: the options with the heading of
// each run before its first row.
func popRows(opts []option, typed, scope string, hasTerms bool) []popRow {
	title := i18n.T("Recently Searched")
	if typed != "" {
		title = i18n.T("Suggestions")
	}
	firstItem := -1
	for i, o := range opts {
		if o.kind == optItem {
			firstItem = i
			break
		}
	}
	var rows []popRow
	if typed == "" && len(opts) > 0 {
		rows = append(rows, popRow{heading: true, id: "recent", icon: "clock", text: title})
	}
	for i, o := range opts {
		if i == 0 && o.kind == optTerm {
			rows = append(rows, popRow{heading: true, id: "terms", icon: "search", text: title})
		}
		if i == firstItem {
			label, icon := i18n.T("Results"), "star"
			switch {
			case scope == scopeLibrary:
				label, icon = i18n.T("In Your Library"), "folder-closed"
			case hasTerms:
				label = i18n.T("Top Results")
			}
			rows = append(rows, popRow{heading: true, id: "items", icon: icon, text: label})
		}
		rows = append(rows, popRow{o: o, index: i})
	}
	return rows
}

// search runs a search for q in scope (v0.2.0's search): the term is
// remembered (best effort, none when blank) and /search?q= opens, replacing
// the history entry when already on /search without a query.
func (f *field) search(q, scope string) {
	f.close()
	t := cleanTerm(q)
	f.s.rememberTerm(t, scope)
	f.text.Set(t)
	nav := f.s.env.Nav
	if routeQ, _ := searchParams(nav.Location()); nav.Path() == searchPath && routeQ == "" {
		nav.Replace(searchLocation(t, scope))
		return
	}
	nav.Push(searchLocation(t, scope))
}

// visit opens a page, when it is ported (the router has it).
func (f *field) visit(path string) {
	env := f.s.env
	if path != "" && env.Routed(path) {
		env.Nav.Push(path)
	}
}

// openItem opens a top result: the field loses the focus, the item is
// remembered, and its page opens, a song's too. A song with no page here
// plays, and anything else without a page opens as it does elsewhere.
func (f *field) openItem(it services.Item) {
	f.close()
	f.focus.Set(0)
	f.s.rememberItem(it, itemSource(it))
	switch p := itemPath(it); {
	case it.Kind == services.ItemSong && (!f.opensPage(it)):
		f.s.playSong(it)
	case p != "":
		f.visit(p)
	default:
		kit.OpenWithoutPage(it, f.s.env.ItemsCtx(nil))
	}
}

// pick chooses a row (v0.2.0's pick). Shift+Enter is Enter: nothing on the
// row hints at a second action, so there is none.
func (f *field) pick(o option, scope string) {
	switch o.kind {
	case optTerm:
		f.search(o.term, scope)
	case optItem:
		f.openItem(o.item)
	default:
		r := o.entry
		if r.Kind == services.RecentTerm {
			f.search(r.Term, cleanScope(r.Scope))
			return
		}
		f.close()
		f.focus.Set(0)
		it := recentItem(r)
		f.s.rememberItem(it, r.Source)
		if path := recentPath(r); path != "" {
			f.visit(path)
		} else {
			kit.OpenWithoutPage(it, f.s.env.ItemsCtx(nil)) // a station with no page plays
		}
	}
}

// popup draws the suggestion list below the field (the field keeps the
// focus, so the active row carries it for assistive technology). It is made
// while the list shows.
func (f *field) popup(c *ui.Context, box ui.Element, in *ui.TextInputElement, list *ui.Memo[listData], typed *ui.Memo[string]) {
	title := func() string {
		if typed.Get() != "" {
			return i18n.T("Suggestions")
		}
		return i18n.T("Recently Searched")
	}
	rows := map[int]ui.Element{}
	ui.Watch(f.active.Get, func(i, _ int) {
		row, ok := rows[i]
		if !ok || i < 0 {
			in.ActiveDescendant(ui.Element{})
			return
		}
		in.ActiveDescendant(row)
		if f.reveal {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
		f.reveal = false
	})
	ui.OnCleanup(func() { in.ActiveDescendant(ui.Element{}) })
	ui.AttachTo(box, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 1, MatchWidth: true}, func(panel ui.Element) {
		sh := theme.Current().Shadow["float"]
		panel.Key("suggestions")
		panel.Style(style.Padding(6), style.Radius(theme.Current().Radius["lg"]), style.Background(theme.C("raised")), style.BorderWidth(1), style.BorderColor(theme.C("line")),
			style.Shadow(style.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color}))
		panel.KeepFocus()
		panel.Children(func() {
			bars := ui.NewScrollState()
			ui.ScrollView().Key("list").TrackScroll(bars).Role(ui.RoleListBox).Label(title).
				Style(style.Width(style.Fill), style.MaxHeight(func() float32 { return min(c.Size().Get().Height*0.7, 520) - 14 }), kit.BarRoom(0, bars)).
				Children(func() {
					ui.For(func() []popRow { return list.Get().rows }, func(r popRow) string {
						if r.heading {
							return "label:" + r.id
						}
						return "opt:" + r.o.key
					}, func(r popRow) {
						if r.heading {
							f.groupLabel(r.id, r.icon, r.text)
							return
						}
						row := f.row(r.o, r.index, typed)
						rows[r.index] = row
						ui.OnCleanup(func() {
							if rows[r.index] == row {
								delete(rows, r.index)
							}
						})
					})
				})
		})
	})
}

// groupLabel is the heading of a run of rows: its icon and its name, muted,
// with room above to part it from the run before.
func (f *field) groupLabel(id, icon, text string) {
	ui.Row().Key("label:"+id).Style(style.Align(style.Center), style.Gap(6), style.Padding(10, 8, 4)).AccessHidden(true).Children(func() {
		theme.Glyph(icon, 14, theme.GlyphOpts{Color: theme.C("ink-faint")}).Style(style.NoShrink(true))
		theme.Text(text, "meta").Style(style.FontWeight(600), style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
	})
}

// kindIcon is the Lucide icon of a result's kind.
func kindIcon(it services.Item) string {
	switch it.Kind {
	case services.ItemSong:
		return "eighth-notes"
	case services.ItemAlbum:
		return "disc-3"
	case services.ItemArtist, services.ItemCurator, services.ItemProfile:
		return "user"
	case services.ItemPlaylist:
		return "list-music"
	case services.ItemStation:
		return "radio"
	case services.ItemMusicVideo:
		return "clapperboard"
	}
	return "star"
}

// row draws one option: min 36 tall, radius 6, the active one on the active
// tone (with the ring the palette's rows carry).
func (f *field) row(o option, index int, typed *ui.Memo[string]) ui.Element {
	active := func() bool { return f.active.Get() == index }
	var label, detail string
	switch {
	case o.kind == optTerm:
		label = o.display
	case o.kind == optRecent && o.entry.Kind == services.RecentTerm:
		label = o.entry.Term
	case o.kind == optRecent:
		it := recentItem(o.entry)
		label, detail = it.Name, itemMeta(it)
	default:
		label, detail = accessibleName(o.item), itemMeta(o.item)
	}
	tk := theme.Current()
	row := ui.Row().Key("opt:" + o.key).Role(ui.RoleOption).Label(label).Checked(active)
	if detail != "" {
		row.Description(detail)
	}
	activeBg, ring := theme.C("active"), theme.C("ring")
	row.Style(style.MinHeight(36), style.Width(style.Fill), style.Padding(4, 8), style.Gap(12), style.Align(style.Center), style.Radius(tk.Radius["md"]), style.Cursor(style.CursorPointer),
		style.BorderWidth(2),
		style.Background(func() style.Color {
			if active() {
				return activeBg
			}
			return style.Transparent
		}),
		style.BorderColor(func() style.Color {
			if active() {
				return ring
			}
			return style.Transparent
		}))
	row.OnPointerMove(func(_, _ float32) {
		if f.active.Peek() != index {
			f.active.Set(index) // the pointer moving over a row makes it active
		}
	})
	row.OnClick(func() { f.pick(o, f.scope()) })
	row.Children(func() {
		switch {
		case o.kind == optTerm:
			f.icon("search")
			f.termText(o.display, typed)
		case o.kind == optRecent && o.entry.Kind == services.RecentTerm:
			f.icon("clock")
			theme.Text(o.entry.Term, "body").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
		default:
			it := o.item
			if o.kind == optRecent {
				it = recentItem(o.entry)
			}
			kit.Artwork(f.s.env.Art, it.Art.Small, 32, kit.ArtOpts{Round: kit.ItemRound(it)})
			ui.Column().Key("txt").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Row().Key("title").Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
					theme.Text(it.Name, "body").Style(style.TextColor(theme.C("ink")), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					if it.IsUpload() {
						kit.UploadedBadge()
					}
				})
				theme.Text(itemMeta(it), "secondary").Style(style.TextColor(theme.C("ink-muted")), style.SingleLine(true))
			})
			enter := "chevron-right"
			if o.kind != optTerm {
				enter = f.enterGlyph(it)
			}
			f.kindMark(kindIcon(it), enter, active)
		}
		if o.kind == optTerm || (o.kind == optRecent && o.entry.Kind == services.RecentTerm) {
			f.kindMark("", "chevron-right", active)
		}
	})
	return row
}

// kindMark is the row's trailing glyph: its kind's icon, faint, and on the
// active row the glyph that says what Enter does: the chevron where it
// opens a page, the play triangle where it plays, the arrow out where it
// leaves Sona (see enterGlyph).
// An empty icon with the row not active builds nothing.
func (f *field) kindMark(icon, enter string, active func() bool) {
	ui.Show(active, func() {
		theme.Glyph(enter, 16, theme.GlyphOpts{Color: theme.C("ink-muted")}).Style(style.NoShrink(true), style.Margin(0, 4, 0, 0))
	}, func() {
		if icon != "" {
			theme.Glyph(icon, 14, theme.GlyphOpts{Color: theme.C("ink-faint")}).Style(style.NoShrink(true), style.Margin(0, 4, 0, 0))
		}
	})
}

// enterGlyph is the glyph that says what Enter does on a result: the play
// triangle where it plays (a song with no page, a station with no page), the
// arrow out where it leaves Sona for the browser, the chevron where it opens
// a page.
func (f *field) enterGlyph(it services.Item) string {
	ctx := f.s.env.ItemsCtx(nil)
	switch {
	case !f.opensPage(it), kit.PlaysWhenOpened(it, ctx.Players):
		return "play"
	case itemPath(it) == "" && it.URL != "" && ctx.OpenURL != nil:
		return "arrow-up-right"
	}
	return "chevron-right"
}

// opensPage reports whether choosing a top result opens its page; a song
// without one (a library upload) plays instead.
func (f *field) opensPage(it services.Item) bool {
	p := itemPath(it)
	return it.Kind != services.ItemSong || (p != "" && f.s.env.Routed(p))
}

func (f *field) icon(name string) {
	theme.Glyph(name, 16, theme.GlyphOpts{Color: theme.C("ink-faint")}).Style(style.NoShrink(true))
}

// termText is a completion with what was typed muted and the rest of it
// bold (splitMatch); it follows the text typed.
func (f *field) termText(display string, typed *ui.Memo[string]) {
	muted, strong := style.Of(style.TextColor(theme.C("ink-muted"))), style.Of(style.FontWeight(600), style.TextColor(theme.C("ink")))
	ui.Spans(func() []ui.Span {
		before, match, after := splitMatch(display, typed.Get())
		var out []ui.Span
		if before+match != "" {
			out = append(out, ui.Span{Text: before + match, Style: muted})
		}
		if after != "" {
			out = append(out, ui.Span{Text: after, Style: strong})
		}
		return out
	}).Style(theme.Type("body"), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Overflow(style.Clip), style.TextColor(theme.C("ink")))
}

package settings

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/config"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/module"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The section's geometry (Shortcuts.tsx): the groups run in two columns
// where the section is at least 46rem wide.
const (
	twoColumnsWidth = 736 // @min-[46rem]
	columnGap       = 40  // gap-x-10
	recorderWidth   = 112 // min-w-28
	shortcutGap     = 24  // gap-6 between a row's name and its keys
	shortcutHeight  = 32  // min-h-8, h-8
	shortcutRowPad  = 6   // py-1.5
	groupPadBottom  = 32  // pb-8
	groupHeading    = 30  // the h3 and its mb-2, for the columns' balance
	shortcutRowFull = 45  // a row and its line, likewise
)

// shortcutsState is the section's own state: the filter.
type shortcutsState struct {
	filter *ui.Signal[string]
}

// recorder is one row's own state (ShortcutRow's useState): whether its
// keys are being recorded, why a key was refused, and a chord waiting for
// the user to settle a conflict.
type recorder struct {
	recording *ui.Signal[bool]
	refused   *ui.Signal[string]
	// refusals counts the refusals, so the same refusal twice is a new
	// announcement.
	refusals *ui.Signal[int]
	pending  *ui.Signal[*pendingChord]
}

// pendingChord is a chord waiting for the user to settle a conflict.
type pendingChord struct {
	chord string
	with  []module.Shortcut
}

func (r *recorder) stop() {
	r.recording.Set(false)
	r.refused.Set("")
}

// recorderOf is a row's recorder, its signals made on first use.
func (s *settings) recorderOf(id string) *recorder {
	r := stateOf[recorder](s, "recorder:"+id)
	if r.recording == nil {
		r.recording, r.refused, r.refusals, r.pending = ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0), ui.NewSignal[*pendingChord](nil)
	}
	return r
}

// shortcutView is what the section works from: the registered shortcuts, the
// user's changes and what they make of the keys. It is made again as the
// settings or the registry change.
type shortcutView struct {
	all        []module.Shortcut
	overrides  config.Shortcuts
	bind       bindings
	conflicted map[string]bool
}

// shortcutsSection is Settings → Shortcuts: every registered shortcut by
// group with its keys. Click a binding and press the new keys; a key
// another shortcut uses in an overlapping scope asks first and moves it
// here. Changes save to Go's settings (shortcuts) and apply at once.
func (s *settings) shortcutsSection() {
	ui.Show(func() bool { r := s.cfg(); return !r.HasData && r.Err != nil }, func() {
		kit.QueryFailed(s.env.Queries, i18n.T("Couldn't read Sona's settings"), func() error { return s.cfg().Err }, store.KeySettings)
	})
	ui.Show(func() bool { r := s.cfg(); return !r.HasData && r.Err == nil }, func() { s.loading(8) })
	ui.Show(func() bool { return s.cfg().HasData }, s.shortcutsBody)
}

func (s *settings) shortcutsBody() {
	ss := stateOf[shortcutsState](s, "shortcuts")
	if ss.filter == nil {
		ss.filter = ui.NewSignal("")
	}
	view := ui.NewMemoFunc(func() *shortcutView {
		all := shortcutsOf(s.shortcuts())
		overrides := s.cfg().Data.Shortcuts
		bind := resolveBindings(all, overrides)
		return &shortcutView{all: all, overrides: overrides, bind: bind, conflicted: conflictingIds(all, bind)}
	}, nil)
	query := func() string { return strings.TrimSpace(ss.filter.Get()) }
	shown := ui.NewMemoFunc(func() []module.Shortcut {
		v := view.Get()
		return filterShortcuts(v.all, v.bind, query())
	}, nil)
	groups := ui.NewMemoFunc(func() []shortcutGroup { return groupShortcuts(shown.Get()) }, nil)
	ui.Column().Key("shortcuts").Style(style.Width(style.Fill), style.Gap(24)).Children(func() {
		s.shortcutTools(ss, func() bool { return len(view.Get().overrides) == 0 })
		s.shortcutColumns(groups, view)
		s.shortcutStatus(func() bool { return len(shown.Get()) == 0 }, query)
	})
}

// shortcutsOf are the registered shortcuts of Env.Shortcuts, with their
// default keys.
func shortcutsOf(list []module.BoundShortcut) []module.Shortcut {
	out := make([]module.Shortcut, len(list))
	for i, b := range list {
		out[i] = b.Shortcut
	}
	return out
}

// shortcutLabel is what a shortcut does, in words.
func shortcutLabel(sh module.Shortcut) string {
	if sh.Label != nil {
		return sh.Label()
	}
	return sh.ID
}

// filterShortcuts are the shortcuts whose action or keys hold query (any
// case): the keys as spoken, "Ctrl+Left Arrow".
func filterShortcuts(all []module.Shortcut, b bindings, query string) []module.Shortcut {
	f := strings.ToLower(query)
	if f == "" {
		return all
	}
	var out []module.Shortcut
	for _, sh := range all {
		if strings.Contains(strings.ToLower(shortcutLabel(sh)), f) ||
			slices.ContainsFunc(b[sh.ID], func(c string) bool { return strings.Contains(strings.ToLower(kit.ChordText(c)), f) }) {
			out = append(out, sh)
		}
	}
	return out
}

// shortcutTools is the filter and Reset all. Reset all stays a button the
// keyboard can reach when there is nothing to reset (a Reason, so that after
// a reset it keeps the focus instead of dropping it): dimmed, and a click does
// nothing.
func (s *settings) shortcutTools(ss *shortcutsState, nothingToReset func() bool) {
	ui.Row().Key("tools").Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Key("filter").Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			kit.SearchField(ss.filter, kit.SearchFieldOpts{
				Placeholder: i18n.T("Filter by action or key"), A11yLabel: i18n.T("Filter shortcuts"),
			})
		})
		// With nothing to reset it keeps the focus and says so.
		reason := func() string {
			if nothingToReset() {
				return i18n.T("No shortcut has been changed.")
			}
			return ""
		}
		kit.Button(i18n.T("Reset all"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM, Reason: reason}).Key("reset-all").OnClick(func() {
			if nothingToReset() {
				return
			}
			kit.Confirm(kit.ConfirmOptions{
				Title:        i18n.T("Reset Every Shortcut?"),
				Body:         i18n.T("All shortcuts go back to their default keys."),
				ConfirmLabel: i18n.T("Reset all"),
			}, func(ok bool) {
				if ok {
					s.save(func(st *config.Settings) { st.Shortcuts = config.Shortcuts{} })
				}
			})
		})
	})
}

// shortcutGroup is the shortcuts of one group, in registration order.
type shortcutGroup struct {
	group module.ShortcutGroup
	list  []module.Shortcut
}

// groupShortcuts splits shown by group, in the order the groups are listed;
// a group with nothing in it is left out.
func groupShortcuts(shown []module.Shortcut) []shortcutGroup {
	var out []shortcutGroup
	for _, g := range module.ShortcutGroups {
		var list []module.Shortcut
		for _, sh := range shown {
			if sh.Group == g {
				list = append(list, sh)
			}
		}
		if len(list) > 0 {
			out = append(out, shortcutGroup{g, list})
		}
	}
	return out
}

// columnLayout is how the groups run: in one column, or in two with the first
// holding the first k groups.
type columnLayout struct {
	wide bool
	k    int
}

// shortcutColumns lays the groups out: one column, or where the section is
// wide enough two, the groups running on from the first to the second with
// the break where the columns come out nearest in height (CSS columns
// with break-inside: avoid).
func (s *settings) shortcutColumns(groups *ui.Memo[[]shortcutGroup], view *ui.Memo[*shortcutView]) {
	wrap := ui.Column().Key("columns").Style(style.Width(style.Fill))
	width := wrap.Size()
	layout := ui.NewMemo(func() columnLayout {
		gs := groups.Get()
		if width.Get().Width < twoColumnsWidth || len(gs) <= 1 {
			return columnLayout{}
		}
		return columnLayout{wide: true, k: splitColumns(gs)}
	})
	names := ui.NewMemoFunc(func() []module.ShortcutGroup {
		var out []module.ShortcutGroup
		for _, g := range groups.Get() {
			out = append(out, g.group)
		}
		return out
	}, slices.Equal)
	// part is the groups of one column: those from..to of the groups now.
	part := func(from func(n int) (int, int)) func() []module.ShortcutGroup {
		return func() []module.ShortcutGroup {
			n := names.Get()
			lo, hi := from(len(n))
			return n[min(lo, len(n)):min(hi, len(n))]
		}
	}
	list := func(parts func() []module.ShortcutGroup) {
		ui.For(parts, func(g module.ShortcutGroup) module.ShortcutGroup { return g }, func(g module.ShortcutGroup) { s.shortcutGroup(g, groups, view) })
	}
	wrap.Children(func() {
		ui.DynamicOn(layout.Get, func(l columnLayout) {
			if !l.wide {
				list(part(func(n int) (int, int) { return 0, n }))
				return
			}
			ui.Row().Key("two").Style(style.Width(style.Fill), style.Gap(columnGap), style.Align(style.Start)).Children(func() {
				ui.Column().Key(0).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					list(part(func(int) (int, int) { return 0, l.k }))
				})
				ui.Column().Key(1).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					list(part(func(n int) (int, int) { return l.k, n }))
				})
			})
		})
	})
}

// splitColumns is how many of the groups the first of two columns holds:
// the split whose taller column is the shorter, the height of a group being
// its heading and its rows.
func splitColumns(groups []shortcutGroup) int {
	height := func(g shortcutGroup) float32 {
		return groupHeading + groupPadBottom + shortcutRowFull*float32(len(g.list))
	}
	var total float32
	for _, g := range groups {
		total += height(g)
	}
	best, tallest := len(groups), total
	var first float32
	for k := 1; k < len(groups); k++ {
		first += height(groups[k-1])
		if m := max(first, total-first); m < tallest {
			best, tallest = k, m
		}
	}
	return best
}

// shortcutGroup is a group: its heading (an h3 under the section's h2) over
// its rows.
func (s *settings) shortcutGroup(g module.ShortcutGroup, groups *ui.Memo[[]shortcutGroup], view *ui.Memo[*shortcutView]) {
	title := module.GroupTitle(g)
	ids := ui.NewMemoFunc(func() []string {
		for _, gg := range groups.Get() {
			if gg.group == g {
				out := make([]string, len(gg.list))
				for i, sh := range gg.list {
					out[i] = sh.ID
				}
				return out
			}
		}
		return nil
	}, slices.Equal)
	ui.Column().Key("group:"+string(g)).Style(style.Width(style.Fill), style.Padding(0, 0, groupPadBottom, 0)).Role(ui.RoleGroup).Label(title).Children(func() {
		theme.Text(title, "heading").Style(style.TextColor(theme.C("ink")), style.Margin(0, 0, 8, 0)).Role(ui.RoleHeading).Level(3)
		ui.For(ids, func(id string) string { return id }, func(id string) {
			i := slices.IndexFunc(view.Peek().all, func(sh module.Shortcut) bool { return sh.ID == id })
			if i >= 0 {
				s.shortcutRow(view.Peek().all[i], view)
			}
		})
	})
}

// shortcutRow is ShortcutRow: the action, its keys as a recorder button,
// the reset button, and under them the live note and a conflict to settle.
func (s *settings) shortcutRow(sh module.Shortcut, view *ui.Memo[*shortcutView]) {
	id := "shortcut-" + sh.ID
	s.seen[id] = true
	rec := s.recorderOf(sh.ID)
	label := shortcutLabel(sh)
	chords := func() []string { return view.Get().bind[sh.ID] }
	conflicted := func() bool { return view.Get().conflicted[sh.ID] }

	// others are the shortcuts that share a key with this one.
	others := func() []module.Shortcut {
		v := view.Get()
		var others []module.Shortcut
		if v.conflicted[sh.ID] {
			for _, ch := range v.bind[sh.ID] {
				for _, o := range conflictsFor(v.all, v.bind, sh.ID, ch) {
					if !slices.ContainsFunc(others, func(x module.Shortcut) bool { return x.ID == o.ID }) {
						others = append(others, o)
					}
				}
			}
		}
		return others
	}
	// note is the live region's text: what to do while recording, or why the
	// keys are marked.
	note := func() (msg string, danger bool) {
		switch {
		case rec.recording.Get() && rec.refused.Get() != "":
			return rec.refused.Get(), false
		case rec.recording.Get():
			return i18n.T("Press the new keys. Esc cancels, Backspace removes the shortcut."), false
		}
		if o := others(); len(o) > 0 {
			return i18n.T("Also used by {otherNames}. Only the first one runs.", "otherNames", quoted(o)), true
		}
		return "", false
	}

	ui.Column().Key(id).Style(style.Width(style.Fill)).Children(func() {
		s.line()
		in := ui.Column().Key("in").Style(style.Width(style.Fill), style.Margin(0, -rowWashInset), style.Padding(shortcutRowPad, rowWashInset), style.Radius(theme.Current().Radius["md"]))
		s.wash(in, id)
		in.Children(func() {
			var recorderButton ui.Element
			ui.Row().Key("top").Style(style.Width(style.Fill), style.MinHeight(shortcutHeight), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(shortcutGap)).Children(func() {
				theme.Text(label, "body").Style(style.TextColor(theme.C("ink")), style.Shrink(1), style.MinWidth(0))
				ui.Row().Key("controls").Style(style.NoShrink(true), style.Align(style.Center), style.Gap(6)).Children(func() {
					recorderButton = s.recorderButton(sh, rec, view, label, chords, conflicted, note)
					s.resetButton(sh, rec, view, label, func() { recorderButton.Focus() })
				})
			})
			s.shortcutNote(rec, note)
			s.shortcutChoice(sh, rec, func() { recorderButton.Focus() })
			s.land(id, in, recorderButton, nil)
		})
	})
}

// quoted is the labels of shortcuts in quotes, as “Next”, “Previous”.
func quoted(list []module.Shortcut) string {
	names := make([]string, len(list))
	for i, o := range list {
		names[i] = "“" + shortcutLabel(o) + "”"
	}
	return strings.Join(names, ", ")
}

// chordsName is a shortcut's chords as the keycaps read, "Ctrl B or Ctrl F",
// so the recorder's name contains its visible text (2.5.3) for speech input.
func chordsName(chords []string) string {
	items := make([]string, len(chords))
	for i, ch := range chords {
		items[i] = strings.Join(kit.ChordParts(ch), " ")
	}
	return i18n.ListOr(items)
}

// recorderButton is the button showing the shortcut's keys. Click it (or
// press Enter or Space) and press the new keys: the keys go to it and to no
// shortcut. Esc cancels, Backspace and Delete remove the keys, Tab and
// Shift+Tab are refused (they move the focus), a modifier alone is
// ignored, and losing the focus stops the recording.
func (s *settings) recorderButton(sh module.Shortcut, rec *recorder, view *ui.Memo[*shortcutView], label string,
	chords func() []string, conflicted func() bool, note func() (string, bool),
) ui.Element {
	keys := func() string {
		switch {
		case rec.recording.Get():
			return i18n.T("Press keys…")
		case len(chords()) > 0:
			return chordsName(chords())
		}
		return i18n.T("not set")
	}
	border, ink, raised, danger := theme.C("control-line"), theme.C("ink"), theme.C("raised"), theme.C("danger")
	b := ui.ButtonBase().Key("recorder").Label(func() string { return label + " " + keys() }).Role(ui.RoleToggleButton).Checked(rec.recording).Style(
		style.Cursor(style.CursorPointer),
		style.Height(shortcutHeight), style.MinWidth(recorderWidth), style.PaddingX(8), style.Gap(6), style.Align(style.Center), style.Justify(style.End),
		style.Radius(theme.Current().Radius["md"]), style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			switch {
			case rec.recording.Get():
				return style.Of(style.BorderColor(ink), style.Background(raised))
			case conflicted():
				return style.Of(style.BorderColor(danger.Alpha(0.5)), style.Background(style.Transparent), style.Hover(style.BorderColor(border), style.Background(raised)))
			}
			return style.Of(style.BorderColor(border.Alpha(0.4)), style.Background(style.Transparent), style.Hover(style.BorderColor(border), style.Background(raised)))
		}), theme.FadeStyle("feedback"))
	b.Description(func() string {
		if msg, _ := note(); rec.recording.Get() || conflicted() {
			return msg
		}
		return ""
	})
	b.OnClick(func() {
		rec.pending.Set(nil)
		rec.recording.Set(!rec.recording.Peek())
		rec.refused.Set("")
	})
	// The focus leaving (a click elsewhere, another window) stops the recording.
	b.OnFocus(func(in bool) {
		if !in && rec.recording.Peek() {
			rec.stop()
		}
	})
	// While recording every key goes here and to no shortcut: the key comes
	// to the recorder before the window's shortcuts.
	b.OnKey(func(ev ui.KeyEvent) bool {
		if !rec.recording.Peek() {
			return false
		}
		chord, ok := spell(ev.Mods, ev.Key)
		slash := ev.Key == ui.KeyUnknown && ev.Code == ui.CodeSlash && ev.Mods == ui.Shift
		if !ok && !slash {
			return false
		}
		if ev.Repeat {
			return true
		}
		if !ok {
			// A "?" that has no Key (GTK, AppKit): the shell's dispatcher saw
			// it first, and lets it go.
			chord = "?"
			kit.TakeShiftSlash()
		}
		s.recorded(rec, sh, view.Peek(), chord)
		return true
	})
	b.Children(func() {
		ui.Dynamic(func() {
			switch {
			case rec.recording.Get():
				theme.Text(i18n.T("Press keys…"), "secondary").Style(style.TextColor(theme.C("ink-muted")))
			case len(chords()) > 0:
				kit.Keycaps(chords()...)
			default:
				theme.Text(i18n.T("Not set"), "secondary").Style(style.TextColor(theme.C("ink-faint")))
			}
		})
	})
	return b
}

// recorded is what a chord pressed while recording does.
func (s *settings) recorded(rec *recorder, sh module.Shortcut, v *shortcutView, chord string) {
	switch {
	case chord == "Escape":
		rec.stop()
	case chord == "Backspace" || chord == "Delete":
		rec.stop()
		s.bindShortcut(sh.ID, nil, false)
	case routerChord(chord, ui.Cmd):
		// The router takes these before any shortcut: it would go back or
		// forward whatever they were bound to.
		rec.refused.Set(i18n.T("{key} is Sona's own key for going back and forward. Choose another key.", "key", kit.ChordText(chord)))
		rec.refusals.Set(rec.refusals.Peek() + 1)
	case chord == "Tab" || chord == "Shift+Tab":
		// They move the focus: not shortcuts.
		rec.refused.Set(i18n.T("{key} moves between controls. Choose another key.", "key", kit.ChordText(chord)))
		rec.refusals.Set(rec.refusals.Peek() + 1)
	default:
		rec.stop()
		if clash := conflictsFor(v.all, v.bind, sh.ID, chord); len(clash) > 0 {
			rec.pending.Set(&pendingChord{chord: chord, with: clash})
		} else {
			s.bindShortcut(sh.ID, []string{chord}, false)
		}
	}
}

// bindShortcut binds id to chords and saves (rebind): with steal, the
// shortcuts on those chords lose them.
func (s *settings) bindShortcut(id string, chords []string, steal bool) {
	all := shortcutsOf(s.shortcuts())
	s.save(func(st *config.Settings) { st.Shortcuts = rebind(all, st.Shortcuts, id, chords, steal) })
}

// resetButton is the row's reset to the default keys. It is there while the
// keys are changed; the space stays, as the button is invisible, not gone.
// focusRecorder puts the focus back on the recorder once the keys are back
// to the default: this button goes with them.
func (s *settings) resetButton(sh module.Shortcut, rec *recorder, view *ui.Memo[*shortcutView], label string, focusRecorder func()) {
	name := i18n.T("Reset {label} to no key", "label", label)
	if defaults := defaultChords(sh); len(defaults) > 0 {
		words := make([]string, len(defaults))
		for i, ch := range defaults {
			words[i] = kit.ChordText(ch)
		}
		name = i18n.T("Reset {label} to {defaults}", "label", label, "defaults", i18n.ListOr(words))
	}
	overridden := func() bool { _, ok := view.Get().overrides[sh.ID]; return ok }
	ui.Show(overridden, func() {
		kit.IconButton("rotate-ccw", name, kit.ButtonOpts{
			Variant: kit.Ghost, Size: kit.SizeSM, Muted: true, Tip: i18n.T("Reset to default"),
		}).Key("reset").OnClick(func() {
			s.bindShortcut(sh.ID, defaultChords(sh), false)
			s.env.Post(func() {
				ui.Flush()
				focusRecorder()
			})
		})
	}, func() {
		ui.Box().Key("reset").Style(style.Width(shortcutHeight), style.Height(shortcutHeight), style.NoShrink(true))
	})
}

// shortcutNote is the live region under a row: what to do while recording
// or why the keys are marked. A change is announced; a refusal is announced
// again if it comes again.
func (s *settings) shortcutNote(rec *recorder, note func() (string, bool)) {
	c := ui.Current()
	msg := func() string { m, _ := note(); return m }
	ui.Column().Key("note").Style(style.Width(style.Fill)).Children(func() {
		ui.Show(func() bool { return msg() != "" }, func() {
			theme.Text(msg, "secondary").Style(style.Margin(6, 0, 0, 0), style.Dynamic(func() style.Attr {
				if _, danger := note(); danger {
					return style.TextColor(theme.C("danger"))
				}
				return style.TextColor(theme.C("ink-muted"))
			}))
		})
	})
	seen := false
	ui.Watch(func() string { return strconv.Itoa(rec.refusals.Get()) + ":" + msg() }, func(string, string) {
		if m := ui.Untrack(msg); seen && m != "" {
			c.Announce(m)
		}
		seen = true
	})
}

// shortcutChoice is the alert a conflicting chord asks with: the chord is
// used by other shortcuts; Cancel, or Use it here, which moves the key
// here. Escape cancels; either returns the focus to the recorder.
func (s *settings) shortcutChoice(sh module.Shortcut, rec *recorder, focusRecorder func()) {
	ui.DynamicOn(rec.pending.Get, func(p *pendingChord) {
		if p == nil {
			return
		}
		sentence := i18n.T("<0/> is used by {pendingNames}.", "pendingNames", quoted(p.with))
		spoken := strings.Replace(sentence, "<0/>", kit.ChordText(p.chord), 1)
		settle := func(steal bool) {
			if steal {
				s.bindShortcut(sh.ID, []string{p.chord}, true)
			}
			rec.pending.Set(nil)
			// The choice's buttons go with it.
			s.env.Post(func() {
				ui.Flush()
				focusRecorder()
			})
		}
		kit.AnnounceMounted(spoken)
		ui.Row().Key("choice").Style(style.Width(style.Fill), style.Margin(8, 0, 0, 0), style.Padding(8, 12), style.Gap(16), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Radius(theme.Current().Radius["md"]), style.Background(theme.C("hover"))).
			Role(ui.RoleStatus).Label(spoken).OnShortcut(0, ui.KeyEscape, func() { settle(false) }).Children(func() {
			before, after, _ := strings.Cut(sentence, "<0/>")
			ui.Row().Key("sentence").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Wrap(true), style.Align(style.Center), style.Gap(4)).Children(func() {
				if before = strings.TrimSpace(before); before != "" {
					theme.Text(before, "secondary").Style(style.TextColor(theme.C("ink")))
				}
				kit.Keycaps(p.chord)
				theme.Text(strings.TrimSpace(after), "secondary").Style(style.TextColor(theme.C("ink")))
			})
			ui.Row().Key("buttons").Style(style.NoShrink(true), style.Gap(8)).Children(func() {
				kit.Button(i18n.T("Cancel"), kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).OnClick(func() { settle(false) })
				kit.Button(i18n.T("Use it here"), kit.ButtonOpts{Size: kit.SizeSM}).AutoFocus().OnClick(func() { settle(true) })
			})
		})
	})
}

// shortcutStatus is the line under the groups when the filter finds
// nothing: a status, read as it changes (the section opening on a filter
// that finds nothing says it as it builds).
func (s *settings) shortcutStatus(none func() bool, query func() string) {
	msg := func() string {
		if none() {
			return i18n.T("No shortcut matches “{query}”.", "query", query())
		}
		return ""
	}
	// The status reads what changes; the section says what it opens on.
	if m := ui.Untrack(msg); m != "" {
		kit.AnnounceMounted(m)
	}
	ui.Column().Key("status").Style(style.Width(style.Fill), style.Align(style.Center)).Role(ui.RoleStatus).Children(func() {
		ui.Show(func() bool { return msg() != "" }, func() {
			theme.Text(msg, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Padding(24, 0))
		})
	})
}

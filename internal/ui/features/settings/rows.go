package settings

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/keepfocus"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// What a row is made of (SettingRow.tsx): the 1 DIP line above it, the title
// and what it does on the left, the control on the right (under the text
// when stacked), and the wash Find a setting puts on the row it lands on.
const (
	rowPadY       = 16
	rowWashInset  = 12  // the wash reaches this far past the text column
	rowGap        = 40  // between the text and the control
	rowTextWidth  = 440 // max-w-[60ch] at 13 DIP
	selectWidth   = 176 // SELECT_WIDTH: min-w-44 (a select grows with a long value)
	foundDuration = 2 * time.Second
	landDuration  = 3 * time.Second
)

// rowOpts describe one setting row.
type rowOpts struct {
	// ID is the row's find ID (SettingEntry.ID, v0.2.0's data-setting): the
	// row Find a setting lands on.
	ID    string
	Title string
	// Desc says what the setting does, under the title: a string, or a
	// function giving one, which the row follows. A static empty string
	// has no line.
	Desc any
	// Ink is the part of Desc set in ink instead of muted (SettingRow's
	// <b> in the window size row's figures): a string or a function.
	Ink any
	// Notes builds more of the text column under Desc (a live note, a
	// link); it is built inside the column, once: what changes in it is
	// bound.
	Notes func()
	// Focus is where Find lands when the control is made later (in a Show):
	// the control keeps its element in it with .Ref. The element the
	// control func returns wins while there is one.
	Focus *ui.Element
	// Stacked puts the control under the text, full width (wide inputs).
	Stacked bool
	// Labels makes Title the label of a control that shows no name of its
	// own (a switch, a select): it names the control and a click on it goes
	// to the control, as HTML's <label for> does. A control that shows its
	// own words (a button, "Connect Last.fm") keeps that name (2.5.3), and a
	// click on the title only focuses it.
	Labels bool
}

// strOf is a text given as a string or a function of one, as a function; nil
// for none (nil, or a static empty string).
func strOf(v any) func() string {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if x == "" {
			return nil
		}
		return func() string { return x }
	case func() string:
		return x
	}
	panic("settings: a text is a string or a func() string")
}

// row is a SettingRow: control builds the control (inside the row, once)
// and returns the element a find lands the focus on, usually its first
// control; the zero Element for none. Name the control with Title (Label in
// Name) and it is described by Desc: row passes Desc to the returned
// element's accessible description.
func (s *settings) row(o rowOpts, control func() ui.Element) {
	s.seen[o.ID] = true
	desc, ink := strOf(o.Desc), strOf(o.Ink)
	radius := style.Radius(theme.Current().Radius["md"])
	ui.Column().Key("row:" + o.ID).Style(style.Width(style.Fill)).Children(func() {
		s.line()
		var in ui.Element
		if o.Stacked {
			in = ui.Column().Key("in").Style(style.Width(style.Fill), style.Margin(0, -rowWashInset), style.Padding(rowPadY, rowWashInset), style.Gap(12), radius)
		} else {
			in = ui.Row().Key("in").Style(style.Width(style.Fill), style.Margin(0, -rowWashInset), style.Padding(rowPadY, rowWashInset), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(rowGap), radius)
		}
		s.wash(in, o.ID)
		var first ui.Element
		in.Children(func() {
			var title ui.Element
			ui.Column().Key("text").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(rowTextWidth)).Children(func() {
				title = theme.Text(o.Title, "label").Style(style.TextColor(theme.C("ink")))
				if desc != nil {
					descText(desc, ink)
				}
				if o.Notes != nil {
					o.Notes()
				}
			})
			if o.Stacked {
				ui.Column().Key("control").Style(style.Width(style.Fill)).Children(func() { first = control() })
			} else {
				ui.Row().Key("control").Style(style.NoShrink(true), style.Align(style.Center), style.Gap(8)).Children(func() { first = control() })
			}
			if !isNone(first) && desc != nil {
				first.Description(desc)
			}
			if !isNone(first) && o.Labels {
				first.LabelledBy(title)
			} else {
				title.OnClick(func() {
					target := first
					if isNone(target) && o.Focus != nil {
						target = *o.Focus
					}
					if !isNone(target) {
						target.Focus()
					}
				})
			}
		})
		s.land(o.ID, in, first, o.Focus)
	})
}

// descText is a row's description: muted, with ink (when it appears in desc)
// in ink. Both follow what they read.
func descText(desc, ink func() string) {
	if ink == nil {
		theme.Text(desc, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0))
		return
	}
	hi := theme.C("ink")
	ui.Spans(func() []ui.Span {
		d, i := desc(), ink()
		before, after, found := strings.Cut(d, i)
		if i == "" || !found {
			return []ui.Span{{Text: d}}
		}
		return []ui.Span{{Text: before}, {Text: i, Style: style.Of(style.TextColor(hi))}, {Text: after}}
	}).Key("desc").Style(theme.Type("secondary"), style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0))
}

// unavailableRow is an UnavailableRow: a setting this platform can't back
// keeps its place and title and says why there is no control. Find can land
// on it (it takes the focus, but is not a Tab stop). An empty reason says
// the platform doesn't have it yet.
func (s *settings) unavailableRow(id, title, reason string) {
	s.seen[id] = true
	if reason == "" {
		reason = i18n.T("Not available on {platform} yet.", "platform", s.platformName())
	}
	ui.Column().Key("row:" + id).Style(style.Width(style.Fill)).Children(func() {
		s.line()
		in := ui.Column().Key("in").Style(style.Width(style.Fill), style.Margin(0, -rowWashInset), style.Padding(rowPadY, rowWashInset), style.Radius(theme.Current().Radius["md"])).Role(ui.RoleGroup).Label(title).Description(reason)
		s.wash(in, id)
		in.Children(func() {
			theme.Text(title, "label").Style(style.TextColor(theme.C("ink-muted")))
			ui.Row().Key("why").Style(style.Gap(6), style.Align(style.Start), style.Margin(2, 0, 0, 0), style.MaxWidth(rowTextWidth)).Children(func() {
				ui.Icon(theme.Icon("circle-slash")).Style(style.FontSize(14), style.TextColor(theme.C("ink-muted")), style.Margin(2, 0, 0, 0), style.NoShrink(true))
				theme.Text(reason, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Shrink(1), style.MinWidth(0))
			})
		})
		s.land(id, in, ui.Element{}, nil)
	})
}

// line is the 1 DIP line above a row, except the first of a section under
// its masthead rule (s.ruled), which that rule stands in for.
func (s *settings) line() {
	if s.ruled {
		s.ruled = false
		return
	}
	ui.Box().Key("line").Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(theme.C("line")))
}

// marginWidth and marginGap are the left margin a group's heading sits in
// where the section's column is wide. marginRoom is the narrowest column
// that keeps it: the margin and its gap, then rows wide enough for a title
// beside two buttons (Add-ons folder's 290 DIP and rowGap leave its text
// 190 DIP). Narrower, a row's text would be squeezed to a letter a line.
const (
	marginWidth = 176
	marginGap   = 32
	marginRoom  = marginWidth + marginGap + 520
)

// marginal sets a group's head beside its body in a left margin column
// (the head's first line level with the first row's title, topPad below the
// body's top), or above it where the section's column is narrow. s.wide is
// the page's layout, which makes its content again as it changes.
func (s *settings) marginal(topPad float32, head, body func()) {
	if !s.wide {
		ui.Column().Key("stacked").Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			ui.Column().Key("head").Style(style.Width(style.Fill)).Children(head)
			ui.Column().Key("rows").Style(style.Width(style.Fill)).Children(body)
		})
		return
	}
	ui.Row().Key("margined").Style(style.Width(style.Fill), style.Gap(marginGap), style.Align(style.Start)).Children(func() {
		ui.Column().Key("head").Style(style.Width(marginWidth), style.NoShrink(true), style.Padding(topPad, 0, 0, 0)).Children(head)
		ui.Column().Key("rows").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(body)
	})
}

// bare is a block of rows with no heading of its own (Language, Widevine):
// wide, it keeps to the rows' column so every row of the section shares one
// left edge.
func (s *settings) bare(rows func()) {
	if !s.wide {
		ui.Column().Key("bare").Style(style.Width(style.Fill)).Children(rows)
		return
	}
	ui.Row().Key("bare").Style(style.Width(style.Fill), style.Gap(marginGap)).Children(func() {
		ui.Box().Key("margin").Style(style.Width(marginWidth), style.NoShrink(true))
		ui.Column().Key("rows").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(rows)
	})
}

// group is a SettingsGroup: a section within a page section: a heading (an
// h3 under the section's h2), optionally a line about the whole group, then
// its rows. Wide, the heading and its line are the group's left margin.
func (s *settings) group(id, title, desc string, rows func()) {
	s.groupHelped(id, title, desc, "", "", rows)
}

// groupHelped is group with a help button beside the heading: a ghost info
// icon, a Tab stop named helpName whose tooltip is help, also read as its
// description. It holds text that is neither state nor needed to use the
// rows, so it stays off the page until asked for.
func (s *settings) groupHelped(id, title, desc, helpName, help string, rows func()) {
	ui.Column().Key("group:" + id).Style(style.Width(style.Fill)).Role(ui.RoleGroup).Label(title).Children(func() {
		s.marginal(rowPadY+1, func() {
			if help == "" {
				theme.Text(title, "heading").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(3)
			} else {
				ui.Row().Key("title").Style(style.Align(style.Center), style.Gap(4)).Children(func() {
					theme.Text(title, "heading").Style(style.TextColor(theme.C("ink"))).Role(ui.RoleHeading).Level(3)
					kit.IconButton("info", helpName, kit.ButtonOpts{Variant: kit.Ghost, Size: kit.SizeXS, Muted: true, Tip: help}).Key("help")
				})
			}
			if desc != "" {
				d := theme.Text(desc, "secondary").Style(style.TextColor(theme.C("ink-muted")), style.Margin(4, 0, 0, 0))
				if !s.wide {
					d.Style(style.MaxWidth(rowTextWidth + 40))
				}
			}
		}, rows)
	})
}

// stack is SettingsSections: a section's groups (and any untitled block
// before them) at one spacing.
func (s *settings) stack(build func()) {
	ui.Column().Key("stack").Style(style.Width(style.Fill), style.Gap(32)).Children(build)
}

// loading is SettingsLoading: a section still loading, in its rows' shape:
// flat bars at the real text sizes, announced busy.
func (s *settings) loading(rows int) {
	ui.Column().Key("loading").Style(style.Width(style.Fill)).Role(ui.RoleStatus).Label(i18n.T("Loading")).Children(func() {
		s.marginal(rowPadY+1, func() {
			kit.Bar(112, 16)
		}, func() {
			for i := range rows {
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					s.line()
					ui.Row().Style(style.Width(style.Fill), style.Padding(rowPadY, 0), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(rowGap)).Children(func() {
						ui.Column().Style(style.Gap(8)).Children(func() {
							kit.Bar(160, 14)
							kit.Bar(float32(220+(i*53)%140), 12)
						})
						ui.Box().Style(style.Width(selectWidth), style.Height(32), style.Radius(theme.Current().Radius["md"]), style.Background(theme.C("hover")))
					})
				})
			}
		})
	})
}

// platformName is the platform's name as people know it (platform.ts), from
// Capabilities.OS. Followed (it reads the capabilities).
func (s *settings) platformName() string {
	switch os := s.caps().Data.OS; os {
	case "darwin":
		return i18n.T("macOS")
	case "windows":
		return i18n.T("Windows")
	case "linux":
		return i18n.T("Linux")
	default:
		return os
	}
}

// landing is a pending Find a setting landing (find.ts focusSetting): the
// row's ID, how long the page waits for the row to be made, and the wash.
type landing struct {
	id    string
	until time.Time // wait for the row until
}

// found is the row washed after a landing.
type found struct {
	id    string
	until time.Time
}

// rowRef is a row that is made: what a landing scrolls to and focuses.
type rowRef struct {
	row, control ui.Element
	later        *ui.Element
}

// focusSetting moves the focus to a setting's control (the row when it has
// none), scrolls it into view and washes the row for a moment (find.ts
// focusSetting). The row may not be made yet (the section is changing, or
// loading its data), so the request waits for it for up to three seconds;
// a later request replaces an earlier one.
func (s *settings) focusSetting(id string) {
	if s.giveUp != nil {
		s.giveUp()
		s.giveUp = nil
	}
	s.pending = &landing{id: id, until: s.now().Add(landDuration)}
	if ref := s.rows[id]; ref != nil {
		s.arrive(ref, id)
		return
	}
	if s.win != nil {
		s.giveUp = s.win.After(landDuration, func() {
			if p := s.pending; p != nil && p.id == id {
				s.pending = nil
			}
		})
	}
}

// land is called by a row as it is made: it is entered in the rows Find can
// land on, and if Find asked for it, the landing happens.
func (s *settings) land(id string, row, control ui.Element, later *ui.Element) {
	ref := &rowRef{row: row, control: control, later: later}
	s.rows[id] = ref
	ui.OnCleanup(func() {
		if s.rows[id] == ref {
			delete(s.rows, id)
		}
	})
	if p := s.pending; p != nil && p.id == id {
		s.arrive(ref, id)
	}
}

// arrive lands on a row: it scrolls the row in, focuses its control (or the
// row) and starts the wash. It runs once the row is in the tree.
func (s *settings) arrive(ref *rowRef, id string) {
	s.pending = nil
	if s.giveUp != nil {
		s.giveUp()
		s.giveUp = nil
	}
	s.env.Post(func() {
		ui.Flush()
		ref.row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		control := ref.control
		if isNone(control) && ref.later != nil {
			control = *ref.later
		}
		if !isNone(control) {
			control.Focus()
		} else {
			ref.row.TabStop(false).Focus()
		}
		s.found = found{id: id, until: s.now().Add(foundDuration)}
		s.foundID.Set(id)
		if s.win != nil {
			s.win.After(foundDuration, func() {
				if s.found.id == id {
					s.foundID.Set("")
				}
			})
		}
	})
}

// wash colours a row while it is the one Find landed on: the hover colour,
// eased in and out over 150 ms (data-found).
func (s *settings) wash(row ui.Element, id string) {
	hover := theme.C("hover")
	row.Style(style.Background(func() style.Color {
		if s.foundID.Get() == id {
			return hover
		}
		return style.Transparent
	}))
	if !theme.ReducedMotion() {
		row.Style(ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseInOut}}))
	}
}

// isNone reports whether e is the zero Element: no control to focus.
func isNone(e ui.Element) bool { return e == (ui.Element{}) }

// bound is the state of a control that shows a setting and that the user
// changes: a signal that follows get, and the control writes.
func bound[T comparable](get func() T) *ui.Signal[T] {
	v := ui.NewSignal(ui.Untrack(get))
	ui.Watch(get, func(n, _ T) { v.Set(n) })
	return v
}

// switchRow is a row with a switch: the control most settings are. The
// switch is named by the title; set gets the new value on a click. on and
// disabled (a bool or a function of one) follow what they read.
func (s *settings) switchRow(o rowOpts, on func() bool, disabled any, set func(bool)) {
	o.Labels = true
	s.row(o, func() ui.Element {
		v := bound(on)
		// Named for keepfocus: a change may make the window's content again
		// (Reduce effects), and the switch takes the focus back.
		return keepfocus.Mark(kit.Switch(v, kit.SwitchOpts{A11yLabel: o.Title, Disabled: disabled}).OnChange(func() { set(v.Peek()) }), "settings.row."+o.ID)
	})
}

// selectRow is a row with a select (SELECT_WIDTH: 176 DIP at least, 288 at
// most, growing with a long value instead of cutting it). items is a
// []kit.SelectItem or a function of one; value follows the setting. set gets
// the chosen value.
func (s *settings) selectRow(o rowOpts, value func() string, items any, disabled any, set func(string)) {
	o.Labels = true
	list := itemsOf(items)
	s.row(o, func() ui.Element {
		v := bound(value)
		sel := kit.Select(v, list, kit.SelectOpts{Small: true, A11yLabel: o.Title, Disabled: disabled})
		sel.Style(style.Width(func() float32 { return selectWidthFor(list(), v.Get()) }))
		return keepfocus.Mark(sel.OnChange(func() {
			if n := v.Peek(); n != value() {
				set(n)
			}
		}), "settings.row."+o.ID)
	})
}

// itemsOf is a select's items as a function.
func itemsOf(items any) func() []kit.SelectItem {
	switch x := items.(type) {
	case []kit.SelectItem:
		return func() []kit.SelectItem { return x }
	case func() []kit.SelectItem:
		return x
	}
	panic("settings: a select's items are a []kit.SelectItem or a function of one")
}

// selectWidthFor is the width of a select showing the chosen item: 176 to
// 288 DIP, by the length of its label.
func selectWidthFor(items []kit.SelectItem, value string) float32 {
	n := 0
	for _, it := range items {
		if it.Value == value {
			n = utf8.RuneCountInString(it.Label)
		}
	}
	return min(max(float32(n)*7.5+56, selectWidth), 288)
}

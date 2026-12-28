package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// ActivitySpec is one live row of the notification centre, as a module's
// Activity builds it: work under way (a sync, a download) or a state that
// needs the person (an update to install, a download that failed).
type ActivitySpec struct {
	// Icon is the Lucide glyph at 16, in --ink-muted (--danger with Alert).
	Icon string
	// Alert: something failed. The glyph is --danger; the words say what.
	Alert bool
	// Title is the line in --ink at body size; Count sits at its end in
	// --ink-muted tabular figures ("812 of 2,040").
	Title string
	Count string
	// Detail is under the title in --ink-muted, up to two lines.
	Detail string
	// Progress draws a 3px bar under the words, 0 to 1 (below 0 while
	// unknown); nil draws none. ProgressLabel names it.
	Progress      *float64
	ProgressLabel string
	// Action is the row's button (a small ink button) and Secondary a
	// quieter one after it; each shows only with its func.
	Action      string
	OnAction    func()
	Secondary   string
	OnSecondary func()
}

// ActivityRow draws the row spec gives: a --hover block at the md radius, the
// glyph at the leading edge in a 20px column, the words beside it and the
// buttons under them. The block is a labelled group, not a status: its count
// changes as the work moves and is not read out each time (the module
// announces the changes of phase that matter). The row is made once, as the
// module's Activity.Build runs: spec reads the signals and stores that move
// (it only reads), and each part follows what it shows.
func ActivityRow(key string, spec func() ActivitySpec) {
	sp := ui.NewMemoFunc(spec, nil)
	tk := theme.Current()
	muted, danger, ink := theme.C("ink-muted"), theme.C("danger"), theme.C("ink")
	has := func(f func(ActivitySpec) bool) func() bool { return func() bool { return f(sp.Get()) } }
	ui.Row().Key(key).Style(style.Width(style.Fill), style.Padding(10, 12), style.Gap(10), style.Radius(tk.Radius["md"]), style.Background(theme.C("hover")), style.Align(style.Start)).Role(ui.RoleGroup).Label(func() string { return sp.Get().Title }).Children(func() {
		ui.Box().Key("glyph").Style(style.Width(20), style.Height(20), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(func() *ui.SVG { return theme.Icon(sp.Get().Icon) }).Key("icon").Style(style.FontSize(16), style.TextColor(func() style.Color {
				if sp.Get().Alert {
					return danger
				}
				return muted
			}))
		})
		ui.Column().Key("words").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Key("head").Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				theme.Text(func() string { return sp.Get().Title }, "body").Style(style.FontWeight(500), style.TextColor(ink), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxLines(2))
				ui.Show(has(func(a ActivitySpec) bool { return a.Count != "" }), func() {
					theme.FiguresOf(func() string { return sp.Get().Count }, "meta").Style(style.TextColor(muted), style.Shrink(0), style.SingleLine(true))
				})
			})
			ui.Show(has(func(a ActivitySpec) bool { return a.Detail != "" }), func() {
				theme.Text(func() string { return sp.Get().Detail }, "sub").Style(style.TextColor(muted), style.Width(style.Fill), style.MaxLines(2))
			})
			ui.Show(has(func(a ActivitySpec) bool { return a.Progress != nil }), func() {
				ProgressBar(func() float64 {
					if p := sp.Get().Progress; p != nil {
						return *p
					}
					return -1
				}, ProgressOpts{
					A11yLabel: func() string { return sp.Get().ProgressLabel },
					ValueText: func() string { return sp.Get().Count },
					Height:    3,
				}).Key("progress").Style(style.Width(style.Fill), style.Margin(6, 0, 2, 0))
			})
			primary := has(func(a ActivitySpec) bool { return a.Action != "" && a.OnAction != nil })
			secondary := has(func(a ActivitySpec) bool { return a.Secondary != "" && a.OnSecondary != nil })
			ui.Show(func() bool { return primary() || secondary() }, func() {
				ui.Row().Key("acts").Style(style.Gap(8), style.Margin(8, 0, 0, 0)).Children(func() {
					ui.Show(primary, func() {
						Button(func() string { return sp.Get().Action }, ButtonOpts{Size: SizeSM}).Key("action").OnClick(func() {
							if f := sp.Get().OnAction; f != nil {
								f()
							}
						})
					})
					ui.Show(secondary, func() {
						Button(func() string { return sp.Get().Secondary }, ButtonOpts{Variant: Ghost, Size: SizeSM}).Key("secondary").OnClick(func() {
							if f := sp.Get().OnSecondary; f != nil {
								f()
							}
						})
					})
				})
			})
		})
	})
}

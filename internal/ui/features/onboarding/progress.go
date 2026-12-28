package onboarding

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The rail's metrics: 36px items 2px apart, 16px above and below.
const (
	railWidth = 192
	railPad   = 16
	railItem  = 36
	railGap   = 2
)

// railHeight is the rail's height: what a card needs under its head to hold it.
func railHeight() float32 {
	n := float32(len(setupSteps))
	return 2*railPad + n*railItem + (n-1)*railGap
}

// stripHeight is the strip's height: a segment's 4 above, 4 for its bar, 6
// gap, the name's 16 line and 2 under.
const stripHeight = 32

// stepRail is where the setup is on the wide card: one row per step down the
// card's leading side on the surface tone, each with its number, or a check
// once the step is behind, and its name; the current step has an ink bar and
// the heavier weight. It is the strip's keyboard contract turned to a column:
// one Tab stop, ↑/↓ (and ←/→) moving between the rows, Home and End to the
// ends, Enter or Space going to the step, and the same named list of one
// button per step, the current one the current step. It is made for the step
// it is on (the layer makes it again as the step changes).
func (o *onboarding) stepRail(step string) {
	at := stepIndex(step)
	ui.Column().Key("rail").Style(style.Width(railWidth), style.NoShrink(true), style.Padding(railPad, 8), style.Gap(railGap), style.Background(theme.C("surface"))).
		FocusGroup(ui.Horizontal | ui.Vertical).Role(ui.RoleList).Label(i18n.T("Setup steps")).Children(func() {
		for i, s := range setupSteps {
			ui.Column().Key("item:" + s).Style(style.Width(style.Fill)).Role(ui.RoleListItem).Children(func() {
				o.railButton(s, i, at, step).OnClick(func() { o.goToStep(s) })
			})
		}
	})
}

// railButton is one row of the rail, the button to the step s (the i-th; at is
// the current step's index).
func (o *onboarding) railButton(s string, i, at int, step string) ui.Element {
	name := stepName(s)
	current := s == step
	b := ui.ButtonBase().Key("step:"+s).Group().Style(style.Direction(style.Horizontal), style.Width(style.Fill), style.Height(railItem), style.Padding(0, 12, 0, 16), style.Gap(10), style.Justify(style.Start), style.Align(style.Center), style.Radius(theme.Current().Radius["md"]), style.Cursor(style.CursorPointer)).Label(name)
	if current {
		b.Current(ui.CurrentStep)
	} else {
		b.Style(style.Hover(style.Background(theme.C("hover"))))
	}
	fg, weight := theme.C("ink-muted"), 400
	if current {
		fg, weight = theme.C("ink"), 600
	}
	return b.Children(func() {
		if current {
			ui.Box().Key("bar").Style(style.Position(style.Absolute), style.Left(0), style.Top(10), style.Width(3), style.Height(railItem-20), style.Radius(2), style.Background(theme.C("ink")))
		}
		ui.Row().Key("marker").Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if i < at {
				ui.Icon(theme.Icon("check")).Key("done").Style(style.FontSize(14), style.TextColor(theme.C("ink-muted")))
				return
			}
			num := theme.C("ink-faint")
			if current {
				num = theme.C("ink")
			}
			theme.Figures(strconv.Itoa(i+1), "meta").Style(style.FontWeight(weight), style.TextColor(num))
		})
		name := theme.Text(name, "ui").Style(style.FontWeight(weight), style.TextColor(fg), style.SingleLine(true), style.MinWidth(0))
		if !current {
			name.Style(style.GroupHover(style.TextColor(theme.C("ink"))))
		}
	})
}

// stepStrip is where the setup is on the narrow card, as a strip of one segment per step,
// filled up to the current one, each named under it; every segment is a
// button to its step (back, or ahead: each step can be skipped). One Tab
// stop, with ←/→ (swapped right to left), Home and End moving the focus
// between the segments, Enter or Space going there (StepProgress.tsx; MyGo's
// focus group is the one stop and the arrow keys; the Tab stop is the
// segment that had the focus last, else the first: MyGo's group only enters
// on a checked element, which a button must not claim to be). It is a list
// named "Setup steps" of one item per step (the nav and ol of v0.2.0), and
// the current step's button is the current step (aria-current="step").
func (o *onboarding) stepStrip(step string) {
	at := stepIndex(step)
	ui.Row().Key("strip").Style(style.Width(style.Fill), style.Height(stripHeight), style.NoShrink(true), style.Gap(4), style.Align(style.Stretch)).
		FocusGroup(ui.Horizontal).Role(ui.RoleList).Label(i18n.T("Setup steps")).Children(func() {
		for i, s := range setupSteps {
			ui.Column().Key("item:"+s).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Align(style.Stretch)).Role(ui.RoleListItem).Children(func() {
				o.stepButton(s, i, at, step).OnClick(func() { o.goToStep(s) })
			})
		}
	})
}

// stepButton is one segment of the strip: the bar and the step's name, the
// button to the step s (the i-th; at is the current step's index). The
// current one is told as the current step.
func (o *onboarding) stepButton(s string, i, at int, step string) ui.Element {
	name := stepName(s)
	b := ui.ButtonBase().Key("step:"+s).Group().Style(style.Direction(style.Vertical), style.Grow(1), style.Gap(6), style.Padding(4, 0, 2, 0), style.Align(style.Stretch), style.Radius(theme.Current().Radius["sm"]), style.Cursor(style.CursorPointer)).Label(name)
	if s == step {
		b.Current(ui.CurrentStep)
	}
	fg, weight := theme.C("ink-muted"), 400
	if s == step {
		fg, weight = theme.C("ink"), 500
	}
	return b.Children(func() {
		bar := ui.Box().Key("bar").Style(style.Height(4), style.Width(style.Fill), style.NoShrink(true), style.Radius(2))
		if i <= at {
			bar.Style(style.Background(theme.C("ink")))
		} else {
			bar.Style(style.Background(theme.C("ink").Alpha(0.15)), style.GroupHover(style.Background(theme.C("ink").Alpha(0.35))))
		}
		label := theme.Text(name, "meta").Key("name").Style(style.FontWeight(weight), style.TextColor(fg), style.SingleLine(true), style.MinWidth(0))
		if s != step {
			// The name takes the ink as the pointer comes over the segment.
			label.Style(style.GroupHover(style.TextColor(theme.C("ink"))))
		}
	})
}

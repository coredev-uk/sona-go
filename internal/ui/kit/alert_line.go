package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// AlertLine is a sentence with a danger icon, an alert read as it appears.
// msg is a string, or a function, signal or memo giving one.
func AlertLine(msg any) {
	row := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Role(ui.RoleAlert)
	setLabel(row, msg)
	row.Children(func() {
		ui.Icon(theme.Icon("circle-alert")).Key("i").Style(s.FontSize(16), s.TextColor(theme.C("danger")), s.Margin(2, 0, 0, 0), s.NoShrink(true))
		textOf(msg, "secondary").Style(s.TextColor(theme.C("ink")), s.Shrink(1), s.MinWidth(0))
	})
}

// InfoLine is a notice that sets an expectation: an info icon and one
// sentence on a quiet wash (not an alert: nothing has gone wrong). It sits
// at the top of a dialog or a form, where it is seen before the controls it
// is about. The sentence is a status, which it returns; MyGo reads a status
// only when its words change, so the caller makes it heard: as the
// description of the dialog or group it heads, or with AnnounceMounted when
// it turns up as news. msg is a string, or a function, signal or memo giving
// one.
func InfoLine(msg any) ui.Element {
	var said ui.Element
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start), s.Padding(10, 12), s.Radius(theme.Current().Radius["md"]), s.Background(theme.C("hover"))).Children(func() {
		ui.Icon(theme.Icon("info")).Key("i").Style(s.FontSize(16), s.TextColor(theme.C("ink")), s.Margin(2, 0, 0, 0), s.NoShrink(true))
		said = textOf(msg, "secondary").Key("said").Style(s.TextColor(theme.C("ink")), s.Shrink(1), s.MinWidth(0)).Role(ui.RoleStatus)
	})
	return said
}

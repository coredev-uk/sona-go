package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// OpensInBrowser is true for an item that leaves Sona when it is chosen: it
// has no Sona page, does not play when opened (a station with no page) and
// has a web page to open. Every surface that shows such an item draws the
// same cue, WebCue, and names its opener WebCueLabel.
func OpensInBrowser(it services.Item, p *ItemPlayers) bool {
	return ItemLink(it) == "" && it.URL != "" && !PlaysWhenOpened(it, p)
}

// WebCueLabel is the accessible name of the opener of an item that opens in
// the browser: its name, then what choosing it does.
func WebCueLabel(name string) string {
	return name + " " + i18n.T("Opens in your browser")
}

// WebCue is the arrow out at the end of a title row (16 DIPs), named "Opens
// in your browser": the one cue for an item that leaves Sona, on tiles, cards,
// rows and link tiles alike.
func WebCue() ui.Element {
	return ui.Row().Key("out").Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.TextColor(theme.C("ink-muted"))).Role(ui.RoleImage).Label(i18n.T("Opens in your browser")).
		Children(func() { ui.Icon(theme.Icon("arrow-up-right")).Style(s.FontSize(16)) })
}

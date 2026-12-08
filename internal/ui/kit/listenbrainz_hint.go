package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// listenBrainzTokenPage is where a ListenBrainz user token is copied from.
const listenBrainzTokenPage = "https://listenbrainz.org/settings/"

// ListenBrainzTokenHint is "Copy it from your ListenBrainz settings ↗. Sona
// checks it …" under the token field: the translation marks the link as
// <0>text<1/></0>, and it opens listenBrainzTokenPage through openURL
// (Env.OpenURL).
func ListenBrainzTokenHint(openURL func(string) error) {
	msg := i18n.T("Copy it from <0>your ListenBrainz settings<1/></0>. Sona checks it with ListenBrainz and keeps it in your keyring.")
	before, link, after, ok := i18n.SplitLink(msg)
	muted := s.TextColor(theme.C("ink-muted"))
	if !ok {
		theme.Text(msg, "meta").Style(muted)
		return
	}
	ui.Row().Key("hint").Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center)).Children(func() {
		theme.Text(before, "meta").Key("a").Style(muted)
		Button(link, ButtonOpts{Variant: Link, Size: SizeXS, Icon: "external-link"}).Key("link").OnClick(func() {
			_ = openURL(listenBrainzTokenPage)
		})
		theme.Text(after, "meta").Key("b").Style(muted)
	})
}

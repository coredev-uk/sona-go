package player

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// summaryFor is the line on what follows the current song ("9 songs after
// this one"), "" for an empty queue.
func summaryFor(parts queueParts, start int, q services.QueueState) string {
	autoRows := parts.auto > 0 && q.Station != nil && q.Station.AutoPlay
	switch {
	case len(q.Items) == 0:
		return ""
	case start < len(q.Items) && q.Items[start].Live && parts.mine == 0:
		return i18n.T("Live radio")
	case parts.mine > 0 && autoRows:
		return i18n.T("{mine, plural, one {# song after this one, then AutoPlay} other {# songs after this one, then AutoPlay}}", "mine", parts.mine)
	case parts.mine > 0:
		return i18n.T("{mine, plural, one {# song after this one} other {# songs after this one}}", "mine", parts.mine)
	case autoRows:
		// translators: Queue summary when only AutoPlay's songs follow. Apple's ASE.Web.Music.UpNext.Heading.AutoplayActive ('autoplay is on') is lower case, for a subline, so it is not mapped.
		return i18n.T("AutoPlay is on")
	case parts.auto > 0:
		return i18n.T("Nothing queued after this song")
	}
	return i18n.T("Nothing after this song")
}

// summaryKey is what the summary line shows: a station's link, or a text.
type summaryKey struct {
	station         bool
	stationID, name string
	text            string
}

// summaryOf is the summary of the queue now (followed).
func (p *player) summaryOf() summaryKey {
	q := p.env.Play.Queue()
	if st := q.Station; st != nil && !st.AutoPlay {
		return summaryKey{station: true, stationID: st.ID, name: st.Name}
	}
	parts, start := partsOf(p.env.Play.State(), q)
	return summaryKey{text: summaryFor(parts, start, q)}
}

// queueSummary is one line on what follows the current song, or the station
// it plays from, as a link (leave, when given, runs as it is followed: Now
// Playing closes).
func (p *player) queueSummary(leave func()) {
	key := ui.NewMemo(p.summaryOf)
	ui.DynamicOn(key.Get, func(k summaryKey) {
		if k.station {
			p.playingFrom(k, leave)
			return
		}
		if k.text == "" {
			return
		}
		// Proportional figures: tabular ones widen the comma in this sentence.
		ui.Text(k.text).Key("summary").Style(theme.Type("meta"), style.TextColor(theme.C("ink-muted")), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
	})
}

// playingFrom is "Playing from <station>": the station's name links to its
// page when that page is ported, and is then a Tab stop.
func (p *player) playingFrom(k summaryKey, leave func()) {
	whole := i18n.T("Playing from <0>{playingFrom}</0>", "playingFrom", k.name)
	before, station, after, ok := i18n.SplitLink(whole)
	muted := theme.C("ink-muted")
	text := func(key, s string, col style.Color) ui.Element {
		return ui.Text(s).Key(key).Style(theme.Type("meta"), style.TextColor(col), style.SingleLine(true), style.NoShrink(true))
	}
	if !ok {
		ui.Text(whole).Key("summary").Style(theme.Type("meta"), style.TextColor(muted), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
		return
	}
	path := "/station/" + k.stationID
	ui.Row().Key("summary").Style(style.MinWidth(0), style.Shrink(1)).Children(func() {
		if before != "" {
			text("before", before, muted)
		}
		if p.env.Routed(path) {
			// A link outside a page has no URL for the browser: the click
			// opens the page. It is a Tab stop, as the bar's links are.
			name := ui.Link(station, "").Key("station").Style(theme.Type("meta"), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.TextColor(theme.C("ink")), style.Cursor(style.CursorPointer), style.Underline(true), style.DecorationColor(theme.C("ink").Alpha(0.4)),
				style.Hover(style.DecorationColor(theme.C("ink"))))
			name.OnClick(func() {
				if leave != nil {
					leave()
				}
				p.env.Nav.Push(path)
			})
		} else {
			text("station", station, theme.C("ink")).Style(style.Shrink(1), style.MinWidth(0))
		}
		if after != "" {
			text("after", after, muted)
		}
	})
}

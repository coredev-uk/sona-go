package miniplayer

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/lyricsync"
	"github.com/coredev-uk/sona-go/internal/ui/store"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// The kinds of third line.
const (
	thirdQuiet  = iota // the album, or what needs the user or what plays
	thirdNotice        // a failed command's message
	thirdSung          // the line being sung
)

// thirdLine is what the third line shows, and when it next changes by itself.
type thirdLine struct {
	kind int
	// text is the message, or the fallback line: the album and the like.
	text string
	// lead, lang and lit are the line sung (thirdSung): the lead vocal in the
	// lyrics' language, and how many of its words have begun.
	lead lyricsync.Text
	lang string
	lit  int
	// next is how many milliseconds until the sung line, a rest or a word
	// changes (lyricsync.Never for not again): the timer's.
	next int64
}

func sameThird(a, b thirdLine) bool {
	return a.kind == b.kind && a.text == b.text && a.lang == b.lang && a.lit == b.lit && a.next == b.next &&
		a.lead.Text == b.lead.Text && slices.Equal(a.lead.Words, b.lead.Words)
}

// sungLine makes the line being sung for the third line (v0.2.0's SungLine):
// up to two lines of text marked with the lyrics glyph, its words lit whole
// in amber as they are sung (no fill: a glance needs no frames). Between
// lines, in a break and for songs without synced lyrics the third line shows
// its fallback (the album) instead. A timer sets the tick at the next line
// or word; nothing polls.
func (m *mini) sungLine(t thirdLine) {
	ty := theme.Current().Type["sub"]
	ui.Row().Key("sung").Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Start), s.MinWidth(0)).Children(func() {
		ui.Icon(theme.Icon("mic-vocal")).Key("mic").Style(s.FontSize(12), s.TextColor(theme.C("ink-faint")), s.Margin(3, 0, 0, 0), s.NoShrink(true))
		ink, amber := theme.C("ink"), theme.C("amber-ink")
		spans := make([]ui.Span, 0, len(t.lead.Words)+1)
		if len(t.lead.Words) == 0 {
			spans = append(spans, ui.Span{Text: t.lead.Text})
		}
		for i, w := range t.lead.Words {
			col := ink
			if i < t.lit {
				col = amber
			}
			spans = append(spans, ui.Span{Text: w.Text, Style: s.TextColor(col)})
		}
		ui.Spans(spans).Key("line").Lang(t.lang).Style(s.FontSize(ty.Size), s.FixedLineHeight(ty.LineHeight), s.FontWeight(s.Weight(int(ty.Weight))), s.TextColor(ink), s.MaxLines(2), s.MinWidth(0), s.Shrink(1), s.Grow(1))
	})
}

// thirdNow is the third line now: a failed command's message, else the line
// being sung, else what needs the user or what plays (the album, Live
// radio…). It is a memo's function: it follows the playback, the lyrics, the
// notice and the tick the timer sets.
func (m *mini) thirdNow() thirdLine {
	s := m.env.Play.State()
	cur := s.Current
	// A music video's picture shows in the main window's video view, not here.
	line := ""
	if cur != nil {
		line = cur.Album
		if cur.Video {
			line = i18n.T("Music video")
		}
	}
	switch {
	case s.AuthRequired:
		// translators: Line under the title of the small player when playback stopped because Apple Music needs a new sign-in.
		line = i18n.T("Sign in again in Sona to keep playing")
	case s.NoCDM:
		// translators: Line under the title of the small player while the Widevine decryption module (needed to play Apple Music) downloads.
		line = i18n.T("Waiting for Widevine: see Settings → Playback in Sona")
	case s.State == store.StateError && s.Error != "" && cur != nil && cur.Video:
		line = i18n.T("Couldn't play this video.")
	case s.State == store.StateError && s.Error != "":
		line = i18n.T("Couldn't play this song. Press play to try again.")
	case cur != nil && cur.Live:
		line = i18n.T("Live radio")
	}
	if msg := m.notice.Get(); msg != "" {
		return thirdLine{kind: thirdNotice, text: msg, next: lyricsync.Never}
	}
	if cur != nil && !cur.Live && !s.AuthRequired && !s.NoCDM && s.State != store.StateError {
		t := m.lineSung(cur)
		t.text = line
		return t
	}
	return thirdLine{kind: thirdQuiet, text: line, next: lyricsync.Never}
}

// lineSung is the lead of the line sung now, in the lyrics' language, with
// how many of its words have begun (all of them for a line without word
// timing): a thirdSung line, or a thirdQuiet one when there is none to show
// (no lyrics, unsynced ones, a rest between lines). Its next is when that
// changes.
func (m *mini) lineSung(cur *services.QueueItem) thirdLine {
	none := thirdLine{kind: thirdQuiet, next: lyricsync.Never}
	songID := lyricsync.SongID(cur)
	if songID == "" {
		return none
	}
	m.tick.Get() // the timer's wake-up, and a changed offset's
	r := store.UseLyrics(m.env.Queries, store.LyricsOf(m.lyr, m.env.Core), songID)
	if !r.HasData || !lyricsync.IsSynced(&r.Data) || len(r.Data.Lines) == 0 {
		return none
	}
	l := &r.Data
	spans := m.spans.Of(l.Lines)
	posMs := m.env.Play.Position().Milliseconds()
	off := lyricsync.Session().Get(songID)
	clock := lyricsync.LyricsClock(posMs, off)
	sung := lyricsync.SungLine(spans, clock)
	next := lyricsync.Never // until the line, a rest or a word changes
	if sung.Next != lyricsync.Never {
		next = sung.Next - clock
	}

	out := none
	if sung.Active >= 0 {
		shown := lyricsync.Shown(&l.Lines[sung.Active], lyricsync.Prefs{})
		if shown.Lead.Text != "" || len(shown.Lead.Words) > 0 {
			out.kind, out.lead, out.lang = thirdSung, shown.Lead, l.Language
		}
		// Words light whole at their begin, on the word clock.
		var wordNext int64
		out.lit, wordNext = litWords(shown.Lead.Words, lyricsync.WordClock(posMs, off))
		next = min(next, wordNext)
	}
	out.next = next
	return out
}

// litWords is how many of a line's words have begun at word-clock time t (the
// mini player lights each whole at its begin), and how long until the next
// one does (lyricsync.Never when all have).
func litWords(words []services.LyricWord, t int64) (lit int, next int64) {
	next = lyricsync.Never
	for _, w := range words {
		if w.BeginMs > t {
			return lit, w.BeginMs - t
		}
		lit++
	}
	return lit, next
}

package replay

import (
	"strings"

	"github.com/coredev-uk/sona-go/internal/services"
)

// The reel's pages are a short story about the listener's year, told in
// the second person: each page is one or two paragraphs of running text
// with the names and figures emphasised and small pictures and glyphs set
// inline in the sentence, beside a large picture or a list where the page
// has one (docs/design.md, "Highlight Reel"). This file is the model the
// pages are expressed in; reel_copy.go writes them (reelPages), reel.go and
// reel_slides.go lay them out and draw them, reel_layers.go moves the
// layered artwork between them.
//
// Sentences and i18n. Every sentence is one whole message per variant,
// through i18n.T, with plurals in ICU form: never fragments glued together,
// so a translator can reorder it. What the sentence names or counts is a
// placeholder whose value is a token: says.name, says.figure and
// says.token return the token's text wrapped in private-use markers (U+E100
// plus the token's index, then U+E0FF), which survive i18n.T unchanged
// wherever the translation puts them; says.sentence takes the formatted
// message back and keeps the tokens, so the renderer finds each one in the
// translated text, draws its words in the emphasis tier and its pictures or
// glyph inline before them, and the read-out (sentence.Plain) drops the
// markers and keeps the words. A figure the sentence counts goes in as a
// nested placeholder inside the plural, so the plural still chooses by the
// number and the token still marks it. Worked example (the top artist):
//
//	b := &says{}
//	art := b.name(a.Name, reelPic{Src: artOf(a, false), Round: true})
//	others := b.token(token{Text: i18n.FormatNumber(float64(n)), Emph: emInk, Figure: true, Pics: next3})
//	s := b.sentence(i18n.T("{n, plural, one {{artist} came out on top of the {count} artist you played.} other {{artist} came out on top of the {count} artists you played.}}",
//		"n", n, "artist", art, "count", others))
//
// gives "The Lantern Choir came out on top of the 402 artists you played."
// with the artist's round picture before its name, three small pictures
// before "402", both emphasised; a translation may put {count} first.
// Variants are separate messages, chosen in Go by what the data says (a
// clause whose fact is missing is a variant without it, never an empty
// slot).

// pageKind identifies a page, in the deck's order.
type pageKind int

const (
	pageWelcome    pageKind = iota // "Your Replay 2026" over the collage; Get started
	pageYear                       // the minutes, the day's share, who led, the soundtrack
	pageArtist                     // the top artist
	pageMonths                     // month by month
	pageGuess                      // "Which of these did you play most?": three songs to pick from
	pageSong                       // the top song, opening with the answer to the guess
	pageAlbum                      // the top album
	pageMilestones                 // the milestones and the longest run of days
	pageThree                      // the year in three, and what to do next
)

// reelInput is what the pages are told from: the year's reel, and its
// Replay page's summary (the charts for the next artists and the top
// covers, every milestone reached), nil while it has not loaded or when it
// failed: a page then says what the reel alone knows. Guess is the ID of
// the song the visitor picked on the guess page ("" while they have not,
// or when they moved on without one); the deck tells the pages again when
// it changes, so the song page's first sentence answers it.
type reelInput struct {
	Reel    services.ReplayReel
	Summary *services.ReplaySummary
	Guess   string
}

// emphasis is a run's ink: the connecting words in the muted tier, names
// and figures in ink at the stage weight, and on a page about one item its
// own emphasised figure in that cover's accent (reelPage.Accent; ink where
// the accent does not read on the stage). Never amber.
type emphasis uint8

const (
	emMuted emphasis = iota
	emInk
	emAccent
)

// reelPic is an inline or large picture: its art URL (artOf), round for an
// artist. Pictures are decoration: the name beside them is the words.
type reelPic struct {
	Src   string
	Round bool
}

// token is what a sentence's placeholder becomes: Text in Emph (emInk or
// emAccent), in tabular figures when Figure, after Glyph (a theme.Icon name
// drawn inline at about the cap height: "clock", "timer", "calendar",
// "play", "trophy") and Pics (inline pictures at about the cap height times
// 1.6; up to three, for "the 401 other artists"), which stand before the
// words in the reading direction.
type token struct {
	Text   string
	Emph   emphasis
	Figure bool
	Glyph  string
	Pics   []reelPic
}

// sentence is one formatted sentence: Text is i18n.T's output with the
// tokens' markers in it (says), Tokens the tokens by index.
type sentence struct {
	Text   string
	Tokens []token
}

// The markers a token's text is wrapped in: markOpen+i opens token i,
// markClose closes it. Private-use characters, which no message has.
const (
	markOpen  = 0xE100
	markClose = 0xE0FF
	maxTokens = 0xFF
)

// says collects one sentence's tokens: call its methods for the
// placeholders' values, then sentence with i18n.T's result. One says per
// sentence.
type says struct{ toks []token }

// token adds t and returns its text marked, as a placeholder's value.
func (b *says) token(t token) string {
	i := len(b.toks)
	if i >= maxTokens {
		panic("replay: too many tokens in one sentence")
	}
	b.toks = append(b.toks, t)
	return string(rune(markOpen+i)) + t.Text + string(rune(markClose))
}

// name is a name in ink, after its pictures.
func (b *says) name(text string, pics ...reelPic) string {
	return b.token(token{Text: text, Emph: emInk, Pics: pics})
}

// figure is a figure in ink, in tabular figures, after its glyph ("" for
// none).
func (b *says) figure(text, glyph string) string {
	return b.token(token{Text: text, Emph: emInk, Figure: true, Glyph: glyph})
}

// sentence is the formatted message with the tokens added so far.
func (b *says) sentence(text string) sentence {
	return sentence{Text: text, Tokens: b.toks}
}

// Plain is the sentence as read out: the words, the markers gone and the
// pictures and glyphs silent.
func (s sentence) Plain() string {
	return strings.Map(func(r rune) rune {
		if r == markClose || r >= markOpen && r < markOpen+maxTokens {
			return -1
		}
		return r
	}, s.Text)
}

// textRun is a piece of a sentence: words in the muted tier (tok -1), or
// token tok's text.
type textRun struct {
	text string
	tok  int
}

// runs splits the sentence into its muted words and its tokens, in the
// order of the text. A marker without its close runs to the end.
func (s sentence) runs() []textRun {
	var out []textRun
	rest := s.Text
	for rest != "" {
		i := strings.IndexFunc(rest, func(r rune) bool { return r >= markOpen && r < markOpen+maxTokens })
		if i < 0 {
			out = append(out, textRun{text: rest, tok: -1})
			break
		}
		if i > 0 {
			out = append(out, textRun{text: rest[:i], tok: -1})
		}
		r := []rune(rest[i:])[0]
		rest = rest[i+len(string(r)):]
		end := strings.IndexRune(rest, markClose)
		text := rest
		if end >= 0 {
			text, rest = rest[:end], rest[end+len(string(rune(markClose))):]
		} else {
			rest = ""
		}
		out = append(out, textRun{text: text, tok: int(r - markOpen)})
	}
	return out
}

// paragraph is sentences set as one block of running text, joined by a
// space. Count, on the year's first paragraph, makes its minutes count up
// once: At(v) is the same paragraph with v minutes, for each step of the
// count, To the final value (At(To) is Sentences).
type paragraph struct {
	Sentences []sentence
	Count     *recount
}

// recount is a paragraph whose figure counts up (paragraph.Count).
type recount struct {
	To int
	At func(v int) []sentence
}

// Plain is the paragraph as read out.
func (p paragraph) Plain() string {
	parts := make([]string, 0, len(p.Sentences))
	for _, s := range p.Sentences {
		if t := s.Plain(); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

// pagePicture is a page's large picture: the still, and the looping motion
// artwork where the item has one (services.Album.Motion; "" for none).
type pagePicture struct {
	Pic    reelPic
	Motion string
}

// monthCell is one month of the months page, in calendar order (1–12):
// its number one artist (nil when Apple has none), and Led when the month
// is one the page's sentence is about (the run's months, or the months of
// the artist who led most of the year): those stand out.
type monthCell struct {
	Month  int
	Artist *services.Item
	Led    bool
}

// ladder is one kind of milestone reached (services.ReplayMilestoneMinutes,
// …Songs, …Artists): the values reached, lowest first. Only reached ones
// (never InProgress); Reached dates are not read.
type ladder struct {
	Kind   string
	Values []int
}

// threeCard is one of the year's three: what it is ("Top artist", "Top
// song", "Top album"), and the item, whose Subtitle is its artist.
type threeCard struct {
	Label string
	Item  services.Item
}

// reelPage is one page of the reel: what reelPages says and shows on it.
// Lead is set at the lead size, Body (optional) under it at the body size;
// both start on the stage's one anchor line. Picture is the large picture
// at the end of the line (nil for none); Accent the "#rrggbb" of the cover
// whose accent the page's emAccent tokens take ("" for none: ink); Item the
// artist, song or album the strip offers to play (the months page's is its
// leading artist; nil on the other pages); Wash the
// cover the stage is washed in (nil: the Replay playlist's). Collage, Months,
// Ladders and Three are the welcome's covers, the months, the milestones and
// the last page's three, on their pages only. Choices are the guess page's
// songs (the year's top three from the summary's song chart, in an order
// shuffled from their IDs, not their ranks); the page is left out when the
// chart has fewer than three. Its Lead is the question. Song is the catalog
// ID of the song whose 30-second preview will play behind the page ("" for a
// silent page: the guess is always silent, a preview would give it away);
// no song is heard on two pages but the welcome's, which runs on into the
// year's.
type reelPage struct {
	Kind    pageKind
	Lead    paragraph
	Body    paragraph
	Picture *pagePicture
	Accent  string
	Item    *services.Item
	Wash    *services.Item
	Collage []reelPic
	Months  []monthCell
	Ladders []ladder
	Three   []threeCard
	Choices []services.Item
	Song    string
}

// Say is the page's words in reading order, as assistive technology reads
// them as the page arrives: the lead, then the body.
func (p reelPage) Say() []string {
	var out []string
	for _, para := range []paragraph{p.Lead, p.Body} {
		for _, s := range para.Sentences {
			if t := s.Plain(); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

package kit

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// BadgeVariant is a Badge's look (shared/ui/badge.tsx).
type BadgeVariant int

// The badge variants.
const (
	BadgeDefault BadgeVariant = iota // ink fill
	BadgeSecondary
	BadgeDestructive
	BadgeOutline
	BadgeGhost
	BadgeLink
)

// BadgeOpts are the options of Badge.
type BadgeOpts struct {
	Variant BadgeVariant
	// Icon is a Lucide name shown before the label (12px).
	Icon string
	// Interactive makes the badge the anchor of badge.tsx's asChild: it
	// takes the focus, shows a hover state and takes OnClick.
	Interactive bool
}

// Badge is a pill label: 20px high, 12px medium text; label is a string, or
// a function, signal or memo giving one. With Interactive it is a focusable,
// clickable element (a tag that links somewhere).
func Badge(label any, o BadgeOpts) ui.Element {
	var e ui.Element
	if o.Interactive {
		e = ui.ButtonBase()
	} else {
		e = ui.Row().Style(s.NoShrink(true), s.Align(s.Center))
	}
	bg, border, fg := s.Transparent, s.Transparent, theme.C("foreground")
	var hoverBg, hoverFg s.Color
	switch o.Variant {
	case BadgeSecondary:
		bg, fg = theme.C("secondary"), theme.C("secondary-foreground")
		hoverBg, hoverFg = bg.Alpha(0.9), fg
	case BadgeDestructive:
		bg, fg = theme.C("badge-destructive"), theme.C("white")
		hoverBg, hoverFg = bg.Alpha(0.9), fg
	case BadgeOutline:
		border = theme.C("border")
		hoverBg, hoverFg = theme.C("accent"), theme.C("accent-foreground")
	case BadgeGhost:
		hoverBg, hoverFg = theme.C("accent"), theme.C("accent-foreground")
	case BadgeLink:
		fg = theme.C("primary")
		hoverBg, hoverFg = bg, fg
	default:
		bg, fg = theme.C("primary"), theme.C("primary-foreground")
		hoverBg, hoverFg = bg.Alpha(0.9), fg
	}
	e.Style(s.Height(20), s.PaddingX(8), s.Gap(4), s.Radius(controlsRadius("full")), s.Background(bg), s.TextColor(fg),
		s.BorderWidth(1), s.BorderColor(border), s.Justify(s.Center))
	if o.Interactive {
		e.Style(s.Hover(s.Background(hoverBg), s.TextColor(hoverFg)), s.Align(s.Center))
		e.Group()
		theme.Fade(e, "feedback")
	}
	e.Children(func() {
		if o.Icon != "" {
			theme.Glyph(o.Icon, 12, theme.GlyphOpts{Color: fg, Inherit: true})
		}
		t := textOf(label, "meta").Style(s.FontWeight(500), s.SingleLine(true))
		if o.Interactive && o.Variant == BadgeLink {
			t.Style(s.GroupHover(s.Underline(true)))
		}
	})
	return e
}

// ExplicitMark is the small "E" beside explicit titles in rows and cards: a
// 14px square (Badges.tsx), an image named "Explicit" with that tooltip.
func ExplicitMark() ui.Element {
	e := ui.Row().Style(s.Width(14), s.Height(14), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(3), s.Background(theme.C("ink-faint").Alpha(0.25))).
		Role(ui.RoleImage).Label(i18n.T("Explicit"))
	e.Children(func() {
		ui.Text(i18n.TC("explicit content mark", "E")).Style(s.FontSize(9), s.FixedLineHeight(9), s.FontWeight(600), s.TextColor(theme.C("ink-muted")), s.NoWrap(true))
	})
	return Tooltip(e, i18n.T("Explicit"))
}

// UploadedBadge reads "Uploaded" beside a song the user uploaded (one with no
// catalogue copy), where its row sits among catalogue songs: a quiet outline
// pill with the upload glyph, so it never competes with the title. Give it a
// key where its row builds other children without one.
func UploadedBadge() ui.Element {
	return Badge(i18n.TC("a song the user uploaded, as a badge", "Uploaded"), BadgeOpts{Variant: BadgeOutline, Icon: "upload"})
}

// UploadedLabel is a row's accessible name with the upload badge's meaning
// after it ("Demo, uploaded"), so assistive technology hears what the badge
// shows.
func UploadedLabel(label string) string {
	return i18n.T("{label}, uploaded", "label", label)
}

// Tag is a small bordered label, 20px high (Badges.tsx). text and title are
// strings, or functions, signals or memos giving one. title is its tooltip,
// and what assistive technology reads as its description.
func Tag(text, title any) ui.Element {
	return tagBox(title, func() {
		t := plainText(text).Style(s.FontSize(11), s.FixedLineHeight(11), s.FontWeight(500), s.TextColor(theme.C("ink-muted")), s.SingleLine(true))
		// The text is what assistive technology reads; the box around it
		// is no element to it, so the description sits here.
		setDescription(t, title)
	})
}

// tagBox is Tag's bordered 20px box around its content, with the tooltip.
func tagBox(title any, content func()) ui.Element {
	e := ui.Row().Style(s.Height(20), s.Padding(0, 6, 0, 6), s.NoShrink(true), s.Align(s.Center), s.Radius(4), s.BorderWidth(1), s.BorderColor(theme.C("control-line")))
	e.Children(content)
	return Tooltip(e, title)
}

// The marks' heights in their tags, which stay 20px high: the Dolby Atmos
// wordmark and the double-D sit at the words' size; Apple Digital Master,
// two lines of type beside its symbol, takes all but a pixel of air above
// and below its ink.
const (
	atmosMarkHeight   = 10
	doubleDMarkHeight = 10
	admMarkHeight     = 16
)

// markTag is a tag holding a mark instead of words: an image named name
// (a logo has no text to read), h px high, in the tag's muted ink, so every
// theme and both modes colour it as they colour the other tags.
func markTag(mark *ui.SVG, h float32, name string, title any) ui.Element {
	return tagBox(title, func() {
		m := ui.Icon(mark).Style(s.FontSize(h), s.TextColor(theme.C("ink-muted"))).Role(ui.RoleImage).Label(name)
		setDescription(m, title)
	})
}

// AtmosTag is the Dolby Atmos wordmark in a tag, for a release mastered in
// Atmos.
func AtmosTag(title any) ui.Element {
	return markTag(theme.DolbyAtmos(), atmosMarkHeight, i18n.T("Dolby Atmos"), title)
}

// AppleDigitalMasterTag is Apple's Apple Digital Master badge in a tag, for
// a release Apple lists as an Apple Digital Master.
func AppleDigitalMasterTag(title any) ui.Element {
	return markTag(theme.AppleDigitalMaster(), admMarkHeight, i18n.T("Apple Digital Master"), title)
}

// PreviewMark reads "Preview" beside a song that plays as Apple Music's
// 30-second preview rather than the full track.
func PreviewMark() ui.Element {
	return Tag(i18n.TC("a song playing as its 30-second preview", "Preview"), i18n.T("Apple Music's 30-second preview, not the full song"))
}

// SpatialMark is Dolby's double-D beside a song that plays as its Spatial
// Audio rendition (Apple's mix of its Dolby Atmos master, binaural, downmixed
// or as Atmos), not the stereo stream: the symbol alone, an image named
// "Dolby Atmos", as the bar has little room.
func SpatialMark() ui.Element {
	return markTag(theme.DolbyDoubleD(), doubleDMarkHeight, i18n.T("Dolby Atmos"), i18n.T("Playing in Spatial Audio, from this song's Dolby Atmos mix"))
}

// SpatialMissNote says why a song that has a Spatial Audio mix plays in
// stereo although Spatial Audio is on, for the code of
// PlaybackState.SpatialMiss; "" for no code (nothing to say).
func SpatialMissNote(code string) string {
	switch code {
	case playback.SpatialNoMix:
		return i18n.T("Stereo · Apple has no Spatial Audio mix of this song for Sona")
	case playback.SpatialAppleOnly:
		return i18n.T("Stereo · Apple keeps this song's Spatial Audio mix for its own apps")
	case playback.SpatialUnavailable:
		return i18n.T("Stereo · This song's Spatial Audio mix couldn't be loaded")
	}
	return ""
}

// SDMark reads "SD" beside a music video playing in standard definition, the
// only quality Apple licenses a software-protected player.
func SDMark() ui.Element {
	return Tag(i18n.TC("standard-definition video, as a short badge", "SD"), i18n.T("Standard definition: Apple allows HD only on players with hardware protection"))
}

// TraitLabels are Apple's audio labels for a release, most specific first.
// Labels only: Sona streams AAC.
func TraitLabels(t services.Traits) []string {
	var out []string
	switch {
	case t.Atmos:
		out = append(out, i18n.T("Dolby Atmos"))
	case t.Spatial:
		out = append(out, i18n.T("Spatial Audio"))
	}
	switch {
	case t.HiResLossless:
		out = append(out, i18n.T("Hi-Res Lossless"))
	case t.Lossless:
		out = append(out, i18n.T("Lossless"))
	}
	if t.AppleDigitalMaster {
		out = append(out, i18n.T("Apple Digital Master"))
	}
	return out
}

// BadgesOpts are the options of Badges.
type BadgesOpts struct {
	Explicit bool
	Traits   services.Traits
	// Extra are further labels after Apple's audio ones (a video's "4K", "HDR").
	Extra []string
}

// Badges is the badge line of a collection or song header: Explicit, then
// Apple's audio labels (each with a tooltip saying they describe the
// release as Apple offers it, not what Sona plays), then Extra. It builds
// nothing and returns the zero Element when there is nothing to show.
func Badges(o BadgesOpts) ui.Element {
	audio := TraitLabels(o.Traits)
	if !o.Explicit && len(audio) == 0 && len(o.Extra) == 0 {
		return ui.Element{}
	}
	row := ui.Row().Style(s.Wrap(true), s.Gap(6), s.Align(s.Center))
	row.Children(func() {
		if o.Explicit {
			Tag(i18n.T("Explicit"), "")
		}
		for _, label := range audio {
			// The tip sits on the label's own tag, so it doesn't name it again
			// (assistive technology reads it after the label, as its description).
			tip := i18n.T("Apple's label for this release. Sona plays it as AAC.")
			switch {
			case o.Traits.Atmos && label == audio[0]:
				// Mastered in Dolby Atmos: the wordmark, not the words. A song
				// that is only Spatial keeps its words, as that is Apple's mix,
				// not Dolby's mastering.
				AtmosTag(tip)
			case o.Traits.AppleDigitalMaster && label == audio[len(audio)-1]:
				AppleDigitalMasterTag(tip)
			default:
				Tag(label, tip)
			}
		}
		for _, l := range o.Extra {
			Tag(l, "")
		}
	})
	return row
}

// Separator is a 1px --border line: horizontal across its parent, or
// vertical along it. It is decorative: no role, hidden from assistive
// technology (shared/ui/separator.tsx).
func Separator(vertical bool) ui.Element {
	e := ui.Box().Style(s.NoShrink(true), s.Background(theme.C("border"))).Role(ui.RoleNone)
	if vertical {
		return e.Style(s.Width(1), s.Height(s.Fill))
	}
	return e.Style(s.Height(1), s.Width(s.Fill))
}

// Skeleton is a rounded --accent block that pulses between full and half
// opacity every 2 s (animate-pulse), still when motion is reduced. A zero
// width fills the parent.
func Skeleton(w, h float32) ui.Element {
	e := ui.Box().Style(s.Height(h), s.NoShrink(true)).Role(ui.RoleNone)
	if w > 0 {
		e.Style(s.Width(w))
	} else {
		e.Style(s.Width(s.Fill))
	}
	fill := theme.C("accent")
	radius := controlsRadius("md")
	return e.Draw(func(p *ui.Painter, r ui.Rect) {
		a := float32(1)
		if !theme.ReducedMotion() {
			AmbientFrames(p)
			phase := float64(p.Now().UnixMilli()%2000) / 2000
			a = float32(0.75 + 0.25*math.Cos(2*math.Pi*phase))
		}
		p.Fill(r, fill.Alpha(a), radius)
	})
}

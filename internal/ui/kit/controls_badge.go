package kit

import (
	"math"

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
	// takes the focus, shows a hover state and reports Clicked.
	Interactive bool
}

// Badge is a pill label: 20px high, 12px medium text. With Interactive it is
// a focusable, clickable element (a tag that links somewhere).
func Badge(c *ui.Context, label string, o BadgeOpts) ui.Element {
	var e ui.Element
	if o.Interactive {
		e = ui.ButtonBase(c)
	} else {
		e = ui.Row(c).Shrink(0).AlignItems(ui.Center)
	}
	hovered := o.Interactive && e.Hovered()
	bg, border, fg := ui.Transparent, ui.Transparent, theme.C("foreground")
	switch o.Variant {
	case BadgeSecondary:
		bg, fg = theme.C("secondary"), theme.C("secondary-foreground")
		if hovered {
			bg = bg.Alpha(0.9)
		}
	case BadgeDestructive:
		bg, fg = theme.C("badge-destructive"), theme.C("white")
		if hovered {
			bg = bg.Alpha(0.9)
		}
	case BadgeOutline:
		border = theme.C("border")
		if hovered {
			bg, fg = theme.C("accent"), theme.C("accent-foreground")
		}
	case BadgeGhost:
		if hovered {
			bg, fg = theme.C("accent"), theme.C("accent-foreground")
		}
	case BadgeLink:
		fg = theme.C("primary")
	default:
		bg, fg = theme.C("primary"), theme.C("primary-foreground")
		if hovered {
			bg = bg.Alpha(0.9)
		}
	}
	e.Height(20).PaddingX(8).Gap(4).Radius(controlsRadius("full")).Background(bg).TextColor(fg).Border(1, border).Justify(ui.Center)
	if o.Interactive {
		theme.Fade(e, "feedback")
	}
	e.Children(func() {
		if o.Icon != "" {
			theme.Glyph(c, o.Icon, 12, theme.GlyphOpts{Color: fg, Inherit: true})
		}
		t := theme.Text(c, label, "meta").FontWeight(500).SingleLine()
		if o.Variant == BadgeLink && hovered {
			t.Underline()
		}
	})
	return e
}

// ExplicitMark is the small "E" beside explicit titles in rows and cards: a
// 14px square (Badges.tsx), an image named "Explicit" with that tooltip.
func ExplicitMark(c *ui.Context) ui.Element {
	e := ui.Row(c).Size(14, 14).Shrink(0).Center().Radius(3).Background(theme.C("ink-faint").Alpha(0.25)).
		Role(ui.RoleImage).Label(i18n.T("Explicit"))
	e.Children(func() {
		ui.Text(c, i18n.TC("explicit content mark", "E")).FontSize(9).FixedLineHeight(9).FontWeight(600).
			TextColor(theme.C("ink-muted")).NoWrap()
	})
	return controlsTooltip(c, e, i18n.T("Explicit"), false)
}

// UploadedBadge reads "Uploaded" beside a song the user uploaded (one with no
// catalogue copy), where its row sits among catalogue songs: a quiet outline
// pill with the upload glyph, so it never competes with the title. Give it a
// key where its row builds other children without one.
func UploadedBadge(c *ui.Context) ui.Element {
	return Badge(c, i18n.TC("a song the user uploaded, as a badge", "Uploaded"), BadgeOpts{Variant: BadgeOutline, Icon: "upload"})
}

// UploadedLabel is a row's accessible name with the upload badge's meaning
// after it ("Demo, uploaded"), so assistive technology hears what the badge
// shows.
func UploadedLabel(label string) string {
	return i18n.T("{label}, uploaded", "label", label)
}

// Tag is a small bordered label, 20px high (Badges.tsx). title is its
// tooltip, and what assistive technology reads as its description.
func Tag(c *ui.Context, text, title string) ui.Element {
	return tagBox(c, title, func() {
		t := ui.Text(c, text).FontSize(11).FixedLineHeight(11).FontWeight(500).TextColor(theme.C("ink-muted")).SingleLine()
		if title != "" {
			// The text is what assistive technology reads; the box around it
			// is no element to it, so the description sits here.
			t.Description(title)
		}
	})
}

// tagBox is Tag's bordered 20px box around its content, with the tooltip.
func tagBox(c *ui.Context, title string, content func()) ui.Element {
	e := ui.Row(c).Height(20).PaddingX(6).Shrink(0).AlignItems(ui.Center).Radius(4).Border(1, theme.C("control-line"))
	e.Children(content)
	return controlsTooltip(c, e, title, false)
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
func markTag(c *ui.Context, mark *ui.SVG, h float32, name, title string) ui.Element {
	return tagBox(c, title, func() {
		m := ui.Icon(c, mark).FontSize(h).TextColor(theme.C("ink-muted")).Role(ui.RoleImage).Label(name)
		if title != "" {
			m.Description(title)
		}
	})
}

// AtmosTag is the Dolby Atmos wordmark in a tag, for a release mastered in
// Atmos.
func AtmosTag(c *ui.Context, title string) ui.Element {
	return markTag(c, theme.DolbyAtmos(), atmosMarkHeight, i18n.T("Dolby Atmos"), title)
}

// AppleDigitalMasterTag is Apple's Apple Digital Master badge in a tag, for
// a release Apple lists as an Apple Digital Master.
func AppleDigitalMasterTag(c *ui.Context, title string) ui.Element {
	return markTag(c, theme.AppleDigitalMaster(), admMarkHeight, i18n.T("Apple Digital Master"), title)
}

// PreviewMark reads "Preview" beside a song that plays as Apple Music's
// 30-second preview rather than the full track.
func PreviewMark(c *ui.Context) ui.Element {
	return Tag(c, i18n.TC("a song playing as its 30-second preview", "Preview"), i18n.T("Apple Music's 30-second preview, not the full song"))
}

// SpatialMark is Dolby's double-D beside a song that plays as its Spatial
// Audio rendition (Apple's mix of its Dolby Atmos master, binaural, downmixed
// or as Atmos), not the stereo stream: the symbol alone, an image named
// "Dolby Atmos", as the bar has little room.
func SpatialMark(c *ui.Context) ui.Element {
	return markTag(c, theme.DolbyDoubleD(), doubleDMarkHeight, i18n.T("Dolby Atmos"), i18n.T("Playing in Spatial Audio, from this song's Dolby Atmos mix"))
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
func SDMark(c *ui.Context) ui.Element {
	return Tag(c, i18n.TC("standard-definition video, as a short badge", "SD"), i18n.T("Standard definition: Apple allows HD only on players with hardware protection"))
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
func Badges(c *ui.Context, o BadgesOpts) ui.Element {
	audio := TraitLabels(o.Traits)
	if !o.Explicit && len(audio) == 0 && len(o.Extra) == 0 {
		return ui.Element{}
	}
	row := ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center)
	row.Children(func() {
		if o.Explicit {
			Tag(c.Key("explicit"), i18n.T("Explicit"), "")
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
				AtmosTag(c.Key("trait-"+label), tip)
			case o.Traits.AppleDigitalMaster && label == audio[len(audio)-1]:
				AppleDigitalMasterTag(c.Key("trait-"+label), tip)
			default:
				Tag(c.Key("trait-"+label), label, tip)
			}
		}
		for _, l := range o.Extra {
			Tag(c.Key("extra-"+l), l, "")
		}
	})
	return row
}

// Separator is a 1px --border line: horizontal across its parent, or
// vertical along it. It is decorative: no role, hidden from assistive
// technology (shared/ui/separator.tsx).
func Separator(c *ui.Context, vertical bool) ui.Element {
	e := ui.Box(c).Shrink(0).Role(ui.RoleNone).Background(theme.C("border"))
	if vertical {
		return e.Width(1).FillHeight()
	}
	return e.Height(1).FillWidth()
}

// Skeleton is a rounded --accent block that pulses between full and half
// opacity every 2 s (animate-pulse), still when motion is reduced. A zero
// width fills the parent.
func Skeleton(c *ui.Context, w, h float32) ui.Element {
	e := ui.Box(c).Height(h).Shrink(0).Role(ui.RoleNone)
	if w > 0 {
		e.Width(w)
	} else {
		e.FillWidth()
	}
	fill, still := theme.C("accent"), theme.ReducedMotion()
	radius := controlsRadius("md")
	return e.Draw(func(p *ui.Painter, r ui.Rect) {
		a := float32(1)
		if !still {
			AmbientFrames(p)
			phase := float64(p.Now().UnixMilli()%2000) / 2000
			a = float32(0.75 + 0.25*math.Cos(2*math.Pi*phase))
		}
		p.Fill(r, fill.Alpha(a), radius)
	})
}

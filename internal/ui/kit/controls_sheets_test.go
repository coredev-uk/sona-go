package kit

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

func TestGoldenButtons(t *testing.T) {
	controlsSheet(t, "buttons", 560, 360, func() {
		row := func(key string, f func()) {
			ui.Row().Key(key).Style(style.Gap(10), style.Align(style.Center)).Children(f)
		}
		variants := []struct {
			n string
			v ButtonVariant
		}{{"Default", Default}, {"Secondary", Secondary}, {"Outline", Outline}, {"Ghost", Ghost}, {"Destructive", Destructive}, {"Link", Link}}
		row("variants", func() {
			for _, v := range variants {
				Button(v.n, ButtonOpts{Variant: v.v})
			}
		})
		row("sizes", func() {
			Button("XS", ButtonOpts{Size: SizeXS, Variant: Outline})
			Button("Small", ButtonOpts{Size: SizeSM, Variant: Outline})
			Button("Default", ButtonOpts{Variant: Outline})
			Button("Large", ButtonOpts{Size: SizeLG, Variant: Outline})
			Button("Disabled", ButtonOpts{Variant: Outline, Disabled: true})
		})
		row("icons", func() {
			for _, s := range []ButtonSize{SizeXS, SizeSM, SizeMD, SizeLG} {
				IconButton("ellipsis", "More", ButtonOpts{Variant: Outline, Size: s})
			}
			Button("Add", ButtonOpts{Variant: Outline, Size: SizeSM, Icon: "plus"})
			IconButton("play", "Play", ButtonOpts{Variant: Play, Size: SizeLG, Filled: true})
			IconButton("play", "Play", ButtonOpts{Variant: Play, Filled: true})
			IconButton("play", "Play", ButtonOpts{Variant: Play, Size: SizeLG, Filled: true, Disabled: true})
			PlayButton("Play", 48)
		})
		row("play", func() { PlayButtons(PlayButtonsOpts{Label: "OK Computer", Shuffle: true}) })
		row("rating", func() {
			for i, o := range []RatingOpts{
				{Name: "OK Computer"},
				{Name: "OK Computer", Rating: func() int { return 1 }},
				{Name: "OK Computer", Rating: func() int { return -1 }, Compact: true},
				{Name: "OK Computer", Rating: func() int { return 1 }, HideSuggestLess: true},
			} {
				ui.Row().Key(i).Style(style.Gap(2)).Children(func() { RatingButtons(o, nil) })
			}
		})
		row("library", func() {
			for i, o := range []LibraryOpts{
				{Name: "OK Computer"},
				{Name: "OK Computer", InLibrary: true},
				{Name: "Mix", InLibrary: true, Playlist: true},
				{Name: "OK Computer", AddLabel: "Pre-add"},
			} {
				ui.Row().Key(i).Children(func() { LibraryButton(o, nil) })
			}
		})
	}, nil)
}

func TestGoldenBadges(t *testing.T) {
	controlsSheet(t, "badges", 560, 320, func() {
		ui.Row().Key("badges").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			for _, v := range []BadgeVariant{BadgeDefault, BadgeSecondary, BadgeDestructive, BadgeOutline, BadgeGhost, BadgeLink} {
				Badge([]string{"Default", "Secondary", "Destructive", "Outline", "Ghost", "Link"}[v], BadgeOpts{Variant: v})
			}
			Badge("Interactive", BadgeOpts{Variant: BadgeOutline, Icon: "plus", Interactive: true})
		})
		ui.Row().Key("marks").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("Explicit title")
			ExplicitMark()
			PreviewMark()
			SDMark()
		})
		Badges(BadgesOpts{Explicit: true, Traits: services.Traits{Atmos: true, Lossless: true, AppleDigitalMaster: true}, Extra: []string{"4K", "HDR"}})
		Separator(false)
		ui.Row().Key("sep").Style(style.Height(24), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text("One")
			Separator(true)
			ui.Text("Two")
		})
		Skeleton(240, 16)
		Skeleton(0, 16)
	}, nil)
}

// controlsFields is the state the field sheets show.
type controlsFields struct {
	text, empty, invalid, query, pass *ui.Signal[string]
	combo, choice, tall               *ui.Signal[string]
	on, off, small                    *ui.Signal[bool]
	vol, range0                       *ui.Signal[float64]
	seg                               *ui.Signal[string]
	tab, tabLine                      *ui.Signal[int]
}

func newControlsFields() *controlsFields {
	return &controlsFields{
		text: ui.NewSignal("Radiohead"), empty: ui.NewSignal(""), invalid: ui.NewSignal("not an email"), query: ui.NewSignal("okc"), pass: ui.NewSignal(""),
		combo: ui.NewSignal("Fr"), choice: ui.NewSignal("Pro"), tall: ui.NewSignal("Blue"),
		on: ui.NewSignal(true), off: ui.NewSignal(false), small: ui.NewSignal(true),
		vol: ui.NewSignal(40.0), range0: ui.NewSignal(70.0), seg: ui.NewSignal("grid"),
		tab: ui.NewSignal(0), tabLine: ui.NewSignal(0),
	}
}

func (f *controlsFields) view() {
	plans := []SelectItem{
		SelectLabel("Plans"), SelectOption("Free", "Free"), SelectOption("Pro", "Pro"), SelectSeparator(),
		SelectLabel("Teams"), SelectOption("Team", "Team"),
		{Value: "Ent", Label: "Enterprise", Disabled: true},
	}
	ui.Column().Key("a").Style(style.Gap(10), style.Width(360)).Children(func() {
		Input(f.text, InputOpts{A11yLabel: "Name"})
		Input(f.empty, InputOpts{Placeholder: "Placeholder", A11yLabel: "Empty"})
		Input(f.invalid, InputOpts{Invalid: true, A11yLabel: "Email"})
		Input(f.pass, InputOpts{Disabled: true, Placeholder: "Disabled", A11yLabel: "Off"})
		SearchField(f.query, SearchFieldOpts{})
		Combobox(f.combo, []string{"France", "Frankfurt", "Freetown", "Germany"}, ComboboxOpts{A11yLabel: "Country"})
		ui.Row().Key("sel").Style(style.Gap(10)).Children(func() {
			Select(f.choice, plans, SelectOpts{A11yLabel: "Plan"})
			Select(f.tall, plans, SelectOpts{A11yLabel: "Colour", Small: true, Placeholder: "Pick one"})
		})
		ui.Row().Key("sw").Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			Switch(f.on, SwitchOpts{A11yLabel: "On"})
			Switch(f.off, SwitchOpts{A11yLabel: "Off"})
			Switch(f.small, SwitchOpts{A11yLabel: "Small on", Small: true})
			Switch(f.off, SwitchOpts{A11yLabel: "Small off", Small: true})
			Switch(f.on, SwitchOpts{A11yLabel: "Disabled", Disabled: true})
		})
		Slider(f.vol, 0, 100, SliderOpts{A11yLabel: "Volume", ValueText: "40%"})
		Slider(f.range0, 0, 100, SliderOpts{A11yLabel: "Seek", Range: theme.C("amber")})
		Slider(f.vol, 0, 100, SliderOpts{A11yLabel: "Off", Disabled: true})
		ProgressBar(0.45, ProgressOpts{A11yLabel: "Download"})
		ProgressBar(-1, ProgressOpts{A11yLabel: "Starting"})
		Segmented(f.seg, []SegmentOption[string]{{"list", "List"}, {"grid", "Grid"}, {"table", "Table"}}, "View")
		Tabs(f.tab, []string{"General", "Playback", "Advanced"}, TabsOpts{A11yLabel: "Settings"})
		Tabs(f.tabLine, []string{"Songs", "Albums", "Artists"}, TabsOpts{Line: true, A11yLabel: "Library"})
	})
}

func TestGoldenFields(t *testing.T) {
	f := newControlsFields()
	controlsSheet(t, "fields", 420, 780, f.view, nil)
}

func TestGoldenStates(t *testing.T) {
	notes := "Radiohead's third album, recorded in an Oxfordshire mansion and released in 1997, turned a band known for guitars towards drum machines, mellotrons and a colder, wider sound.\n\nIt was ranked among the greatest albums of its decade by critics and listeners alike, and has outlived most of the records it was compared with at the time.\nThird line of the second paragraph."
	artists := []services.Artist{{ID: "1", Name: "Daft Punk"}, {ID: "2", Name: "Pharrell Williams"}, {ID: "3", Name: "Nile Rodgers"}}
	controlsSheet(t, "states", 760, 1180, func() {
		PageHeader("Albums", "128 albums, 42 hours", func() {
			Button("Sort", ButtonOpts{Variant: Outline, Size: SizeSM})
		})
		ui.Column().Key("empty").Style(style.Gap(16)).Children(func() {
			EmptyState("No albums yet", "Add music from Apple Music and it appears here.", EmptyOpts{Action: &EmptyAction{Label: "Browse", Run: func() {}}})
			EmptyState("No albums yet", "Add music from Apple Music and it appears here.", EmptyOpts{Frame: FrameCovers})
			ErrorBlock("Couldn't load this album", &net.DNSError{Err: "no such host"}, ErrorBlockOpts{OnRetry: func() {}})
		})
		ui.Row().Key("misc").Style(style.Gap(24)).Children(func() {
			Notes(notes, 3)
			ui.Text("").Key("by").Style(style.Width(0))
			ui.Row().Key("al").Children(func() {
				ArtistLinks(artists, "Daft Punk, Pharrell Williams & Nile Rodgers", style.Color{}, ArtistLinksOpts{Open: func(string) {}})
			})
		})
		DetailSkeleton(false)
	}, nil)
}

func TestGoldenOpen(t *testing.T) {
	f := newControlsFields()
	long := make([]SelectItem, 0, 40)
	for i := 1; i <= 40; i++ {
		v := fmt.Sprintf("Language %d", i)
		long = append(long, SelectOption(v, v))
	}
	lang := ui.NewSignal("Language 3")
	view := func() {
		ui.Row().Key("row").Style(style.Gap(16)).Children(func() {
			Select(f.choice, []SelectItem{
				SelectLabel("Plans"), SelectOption("Free", "Free"), SelectOption("Pro", "Pro"), SelectSeparator(),
				SelectLabel("Teams"), SelectOption("Team", "Team"),
				{Value: "Ent", Label: "Enterprise", Disabled: true},
			}, SelectOpts{A11yLabel: "Plan"})
			Select(lang, long, SelectOpts{A11yLabel: "Language"})
		})
		Combobox(f.combo, []string{"France", "Frankfurt", "Freetown", "Germany"}, ComboboxOpts{A11yLabel: "Country", Width: 220})
		Button("", ButtonOpts{Icon: "ellipsis", Variant: Outline, A11yLabel: "More actions"})
	}
	controlsSheet(t, "open", 560, 420, view, func(tt *ui.Tester) {
		if err := tt.Click("Plan"); err != nil {
			t.Fatal(err)
		}
	})
	controlsSheet(t, "open-list", 560, 420, view, func(tt *ui.Tester) {
		if err := tt.Click("Language"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyDown)
		tt.Key(0, ui.KeyDown)
	})
	controlsSheet(t, "open-combo", 560, 420, view, func(tt *ui.Tester) {
		if err := tt.Click("Country"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("fr")
	})
	controlsSheet(t, "tooltip", 560, 200, view, func(tt *ui.Tester) {
		r, ok := tt.Find("More actions")
		if !ok {
			t.Fatal("no More actions button")
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Advance(time.Second)
	})
}

func TestGoldenCollectionHeader(t *testing.T) {
	l := newArtLoader(&fakeArt{}, nil, 1)
	t.Cleanup(l.Close)
	artists := []services.Artist{{ID: "1", Name: "Radiohead"}}
	header := func() {
		CollectionHeader(CollectionHeaderOpts{
			Title:  "OK Computer",
			Loader: l,
			Byline: func() { ArtistLinks(artists, "Radiohead", style.Color{}, ArtistLinksOpts{Open: func(string) {}}) },
			Meta:   "Album · 1997 · 12 songs, 53 min",
			Badges: func() { Badges(BadgesOpts{Explicit: true, Traits: services.Traits{Lossless: true}}) },
			Description: "Radiohead's third album, recorded in an Oxfordshire mansion and released in 1997, turned a band known for guitars " +
				"towards drum machines, mellotrons and a colder, wider sound, and it was ranked among the greatest albums of its decade.",
			Actions: func() {
				PlayButtons(PlayButtonsOpts{Label: "OK Computer", Shuffle: true})
				LibraryButton(LibraryOpts{Name: "OK Computer", InLibrary: true}, nil)
				RatingButtons(RatingOpts{Name: "OK Computer", Rating: func() int { return 1 }}, nil)
			},
		})
	}
	controlsSheet(t, "header", 900, 330, header, nil)
	controlsSheet(t, "header-wide", 1132, 330, header, nil)
}

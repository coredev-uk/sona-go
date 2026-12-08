package main

// The kit-controls sections of the gallery. The build tag stays until
// cmd/uigallery (PR 0.3) is on main; the lead removes it at the rebase.

import (
	"errors"
	"net"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/kit"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
)

// controlsState is what the sections of this file edit, kept across visits.
var controlsState = struct {
	text, empty, invalid, query, pass *ui.Signal[string]
	combo, plan, lang, empty2         *ui.Signal[string]
	on, off, small                    *ui.Signal[bool]
	vol, seek, gain                   *ui.Signal[float64]
	view                              *ui.Signal[string]
	tab, tabLine, tabSide             *ui.Signal[int]
	progress                          *ui.Signal[float64]
	rating                            *ui.Signal[int]
	inLibrary, pending                *ui.Signal[bool]
	retrying                          *ui.Signal[bool]
	noteText                          string
}{
	text: ui.NewSignal("Radiohead"), empty: ui.NewSignal(""), invalid: ui.NewSignal("not an email"), query: ui.NewSignal(""), pass: ui.NewSignal(""),
	combo: ui.NewSignal("France"), plan: ui.NewSignal("pro"), lang: ui.NewSignal("Language 3"), empty2: ui.NewSignal(""),
	on: ui.NewSignal(true), off: ui.NewSignal(false), small: ui.NewSignal(true),
	vol: ui.NewSignal(40.0), seek: ui.NewSignal(70.0), gain: ui.NewSignal(0.0),
	view: ui.NewSignal("grid"),
	tab:  ui.NewSignal(0), tabLine: ui.NewSignal(0), tabSide: ui.NewSignal(0),
	progress: ui.NewSignal(0.45), rating: ui.NewSignal(0),
	inLibrary: ui.NewSignal(false), pending: ui.NewSignal(false), retrying: ui.NewSignal(false),
	noteText: "Radiohead's third album, recorded in an Oxfordshire mansion and released in 1997, turned a band known for guitars towards drum machines, mellotrons and a colder, wider sound.\n\nIt was ranked among the greatest albums of its decade by critics and listeners alike, and has outlived most of the records it was compared with at the time.\nA third line in the second paragraph.",
}

func controlsHeading(s string) {
	theme.Text(s, "heading").Style(style.TextColor(theme.C("ink")), style.Margin(20, 0, 4))
}

func controlsNote(s string) {
	theme.Text(s, "secondary").Style(style.TextColor(theme.C("ink-muted")))
}

func controlsRow(key string, fn func()) {
	ui.Row().Key(key).Style(style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(fn)
}

func init() {
	register(section{name: "Controls / Badges and marks", build: func(g *gallery) {
		controlsNote("kit.Badge (six variants), ExplicitMark, Tag, PreviewMark, SDMark, Badges, Separator and Skeleton.")
		controlsHeading("Badge")
		controlsRow("badges", func() {
			for i, name := range []string{"Default", "Secondary", "Destructive", "Outline", "Ghost", "Link"} {
				kit.Badge(name, kit.BadgeOpts{Variant: kit.BadgeVariant(i)}).Key(i)
			}
			kit.Badge("Interactive", kit.BadgeOpts{Variant: kit.BadgeOutline, Icon: "plus", Interactive: true}).Key("i")
		})
		controlsHeading("Marks")
		controlsRow("marks", func() {
			ui.Text("A song title")
			kit.ExplicitMark()
			kit.PreviewMark()
			kit.SDMark()
		})
		kit.Badges(kit.BadgesOpts{Explicit: true, Traits: services.Traits{Atmos: true, Lossless: true, AppleDigitalMaster: true}, Extra: []string{"4K", "HDR"}})
		controlsHeading("Separator and Skeleton")
		kit.Separator(false)
		ui.Row().Style(style.Height(24), style.Gap(12), style.Align(style.Center), style.Margin(8, 0)).Children(func() {
			ui.Text("One")
			kit.Separator(true)
			ui.Text("Two")
		})
		kit.Skeleton(240, 16)
		kit.Skeleton(0, 16)
	}})

	register(section{name: "Controls / Input and SearchField", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.Input is 36 high with a control-line border that turns ring-coloured on focus; SearchField adds the glass, Clear and Escape.")
		ui.Column().Style(style.Gap(10), style.Width(360)).Children(func() {
			kit.Input(s.text, kit.InputOpts{A11yLabel: "Name"})
			kit.Input(s.empty, kit.InputOpts{A11yLabel: "Placeholder", Placeholder: "Placeholder"})
			kit.Input(s.invalid, kit.InputOpts{A11yLabel: "Invalid", Invalid: true})
			kit.Input(s.pass, kit.InputOpts{A11yLabel: "Password", Password: true, Placeholder: "Password"})
			kit.Input(s.empty2, kit.InputOpts{A11yLabel: "Disabled", Disabled: true, Placeholder: "Disabled"})
			kit.SearchField(s.query, kit.SearchFieldOpts{Placeholder: "Search your library"})
		})
	}})

	register(section{name: "Controls / Combobox", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.Combobox: type to filter, Down shows all, Enter or a click chooses, Escape closes.")
		kit.Combobox(s.combo, []string{"France", "Frankfurt", "Freetown", "Germany", "Spain", "Sweden"}, kit.ComboboxOpts{A11yLabel: "Country", Width: 260})
	}})

	register(section{name: "Controls / Switch", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.Switch: default and small, ink when on, the thumb slides over 140 ms (not under reduced motion).")
		controlsRow("switches", func() {
			kit.Switch(s.on, kit.SwitchOpts{A11yLabel: "On"})
			kit.Switch(s.off, kit.SwitchOpts{A11yLabel: "Off"})
			kit.Switch(s.small, kit.SwitchOpts{A11yLabel: "Small", Small: true})
			kit.Switch(s.on, kit.SwitchOpts{A11yLabel: "Disabled", Disabled: true})
		})
	}})

	register(section{name: "Controls / Select", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.Select: groups with labels and separators, a check on the chosen row, a long list scrolls.")
		plans := []kit.SelectItem{
			kit.SelectLabel("Plans"), kit.SelectOption("free", "Free"), kit.SelectOption("pro", "Pro"), kit.SelectSeparator(),
			kit.SelectLabel("Teams"), kit.SelectOption("team", "Team"),
			{Value: "ent", Label: "Enterprise", Disabled: true},
		}
		var long []kit.SelectItem
		for i := 1; i <= 40; i++ {
			v := "Language " + string(rune('0'+i/10)) + string(rune('0'+i%10))
			long = append(long, kit.SelectOption(v, v))
		}
		controlsRow("selects", func() {
			kit.Select(s.plan, plans, kit.SelectOpts{A11yLabel: "Plan"})
			kit.Select(s.plan, plans, kit.SelectOpts{A11yLabel: "Plan, small", Small: true})
			kit.Select(s.lang, long, kit.SelectOpts{A11yLabel: "Language"})
			kit.Select(s.empty2, plans, kit.SelectOpts{A11yLabel: "Placeholder", Placeholder: "Pick one"})
		})
	}})

	register(section{name: "Controls / Segmented and Tabs", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.Segmented (two to four exclusive choices) and kit.Tabs (default, line and vertical).")
		kit.Segmented(s.view, []kit.SegmentOption[string]{{Value: "list", Label: "List"}, {Value: "grid", Label: "Grid"}, {Value: "table", Label: "Table"}}, "View")
		controlsHeading("Tabs")
		labels := []string{"General", "Playback", "Advanced"}
		kit.Tabs(s.tab, labels, kit.TabsOpts{A11yLabel: "Settings"})
		kit.Tabs(s.tabLine, labels, kit.TabsOpts{Line: true, A11yLabel: "Settings, line"})
		ui.Row().Key("side").Style(style.Gap(16)).Children(func() {
			kit.Tabs(s.tabSide, labels, kit.TabsOpts{Line: true, Vertical: true, A11yLabel: "Settings, vertical"})
			// The panel is made anew with the tab it belongs to.
			ui.Dynamic(func() {
				label := labels[s.tabSide.Get()]
				kit.TabPanel(label)
				ui.Text("The page of " + label)
			})
		})
	}})

	register(section{name: "Controls / Slider and ProgressBar", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.Slider: 4px track, 12px ink thumb always drawn, a ring while keyboard-focused. kit.ProgressBar: a download's bar.")
		ui.Column().Style(style.Gap(14), style.Width(360)).Children(func() {
			kit.Slider(s.vol, 0, 100, kit.SliderOpts{A11yLabel: "Volume", ValueText: "volume"})
			kit.Slider(s.seek, 0, 100, kit.SliderOpts{A11yLabel: "Seek", Range: theme.C("amber")})
			kit.Slider(s.vol, 0, 100, kit.SliderOpts{A11yLabel: "Disabled", Disabled: true})
			kit.Slider(s.gain, -12, 12, kit.SliderOpts{A11yLabel: "Stepped", Step: 1})
			kit.ProgressBar(s.progress, kit.ProgressOpts{A11yLabel: "Download"})
			kit.ProgressBar(-1.0, kit.ProgressOpts{A11yLabel: "Starting", Height: 6})
		})
		ui.Slider(s.progress, 0, 1).Key("p").Label("Progress").Style(style.Width(200), style.Margin(8, 0))
	}})

	register(section{name: "Controls / Tooltip", build: func(g *gallery) {
		controlsNote("kit.Tooltip: an ink bubble with an arrow after the pointer rests (or the keyboard focus arrives); Escape hides it first.")
		controlsRow("tips", func() {
			kit.IconButton("ellipsis", "More actions", kit.ButtonOpts{Variant: kit.Outline}).Key("1")
			kit.Tooltip(kit.Button("Hover me", kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM}).Key("2"), "A tip says what the button does")
		})
	}})

	register(section{name: "Controls / Rating, Library and Play buttons", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.RatingButtons, LibraryButton, PlayButtons and PlayButton report what was asked for; the caller owns the state.")
		controlsRow("rating", func() {
			kit.RatingButtons(kit.RatingOpts{Name: "OK Computer", Rating: s.rating.Get, Pending: s.pending}, func(a kit.RatingAction) {
				switch a {
				case kit.RateFavorite:
					s.rating.Set(1)
				case kit.RateUnfavorite, kit.RateUndoSuggestLess:
					s.rating.Set(0)
				case kit.RateSuggestLess:
					s.rating.Set(-1)
				}
			})
		})
		controlsRow("library", func() {
			kit.LibraryButton(kit.LibraryOpts{Name: "OK Computer", InLibrary: s.inLibrary, Pending: s.pending}, func(a kit.LibraryAction) {
				switch a {
				case kit.LibraryAdd:
					s.inLibrary.Set(true)
				case kit.LibraryRemove:
					s.inLibrary.Set(false)
				}
			})
		})
		controlsRow("play", func() {
			ui.Row().Key("on").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				kit.PlayButtons(kit.PlayButtonsOpts{Label: "OK Computer", Shuffle: true})
			})
			ui.Row().Key("dis").Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				kit.PlayButtons(kit.PlayButtonsOpts{Label: "OK Computer", Shuffle: true, Disabled: true})
			})
			kit.PlayButton("Play OK Computer", 48)
		})
		ui.Checkbox(s.pending, "Pending").Style(style.Margin(8, 0))
	}})

	register(section{name: "Controls / Empty and error states", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.EmptyState (box and covers), ErrorBlock, DetailSkeleton and DetailError.")
		ui.Column().Style(style.Gap(16)).Children(func() {
			kit.EmptyState("No albums yet", "Add music from Apple Music and it appears here.", kit.EmptyOpts{Action: &kit.EmptyAction{Label: "Browse", Run: func() {}}})
			kit.EmptyState("No albums yet", "Add music from Apple Music and it appears here.", kit.EmptyOpts{Frame: kit.FrameCovers})
			kit.ErrorBlock("Couldn't load this album", error(&net.DNSError{Err: "no such host"}), kit.ErrorBlockOpts{
				OnRetry: func() { s.retrying.Update(func(r bool) bool { return !r }) }, Retrying: s.retrying,
			})
			kit.DetailError(kit.NounAlbum, errors.New("boom"), kit.DetailErrorOpts{Retry: func() {}})
			kit.DetailSkeleton(false)
		})
	}})

	register(section{name: "Controls / Headers", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.PageHeader and kit.CollectionHeader (cover, title, byline, meta, badges, description, actions).")
		kit.PageHeader("Albums", "128 albums, 42 hours", func() {
			kit.Button("Sort", kit.ButtonOpts{Variant: kit.Outline, Size: kit.SizeSM})
		})
		artists := []services.Artist{{ID: "1", Name: "Radiohead"}}
		kit.CollectionHeader(kit.CollectionHeaderOpts{
			Title: "OK Computer", Art: "/art/k1", Loader: g.art,
			Byline: func() {
				kit.ArtistLinks(artists, "Radiohead", style.Color{}, kit.ArtistLinksOpts{Open: func(string) {}})
			},
			Meta:   "Album · 1997 · 12 songs, 53 min",
			Badges: func() { kit.Badges(kit.BadgesOpts{Explicit: true, Traits: services.Traits{Lossless: true}}) },
			Description: "Radiohead's third album, recorded in an Oxfordshire mansion and released in 1997, turned a band known for guitars " +
				"towards drum machines, mellotrons and a colder, wider sound.",
			Actions: func() {
				kit.PlayButtons(kit.PlayButtonsOpts{Label: "OK Computer", Shuffle: true})
				kit.LibraryButton(kit.LibraryOpts{Name: "OK Computer", InLibrary: s.inLibrary}, func(a kit.LibraryAction) { s.inLibrary.Set(a == kit.LibraryAdd) })
				kit.RatingButtons(kit.RatingOpts{Name: "OK Computer", Rating: s.rating.Get}, func(a kit.RatingAction) {
					switch a {
					case kit.RateFavorite:
						s.rating.Set(1)
					case kit.RateUnfavorite, kit.RateUndoSuggestLess:
						s.rating.Set(0)
					case kit.RateSuggestLess:
						s.rating.Set(-1)
					}
				})
			},
		})
	}})

	register(section{name: "Controls / Notes and ArtistLinks", build: func(g *gallery) {
		s := &controlsState
		controlsNote("kit.Notes clamps to four lines and offers Read more only when the text runs longer; kit.ArtistLinks is a link for one artist and a menu button for several.")
		kit.Notes(s.noteText, 0)
		controlsHeading("ArtistLinks")
		all := []services.Artist{{ID: "1", Name: "Daft Punk"}, {ID: "2", Name: "Pharrell Williams"}, {ID: "3", Name: "Nile Rodgers"}}
		open := kit.ArtistLinksOpts{Open: func(string) {}}
		kit.ArtistLinks(all, "Daft Punk, Pharrell Williams & Nile Rodgers", style.Color{}, open)
		kit.ArtistLinks(all[:2], "Daft Punk & Pharrell Williams", style.Color{}, open)
		kit.ArtistLinks(all[:1], "Daft Punk", style.Color{}, open)
		kit.ArtistLinks[[]services.Artist](nil, "Various Artists", style.Color{}, open)
	}})
}

package kit

import (
	"errors"
	"fmt"
	"image/color"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/auth"
	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/theme"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

// controlsTester runs view, in light, in a window w×h under 20 DIPs of
// padding, as the button tests do.
func controlsTester(t *testing.T, w, h int, view func()) *ui.Tester {
	t.Helper()
	theme.SetMode(theme.ModeLight)
	// The theme's switches are process-wide: start from a known state.
	theme.SetReducedMotion(false)
	theme.SetReduceEffects(false)
	t.Cleanup(func() {
		theme.SetMode(theme.ModeSystem)
		theme.SetReducedMotion(false)
	})
	return ui.NewTester(func() {
		theme.Apply()
		ui.Column().Style(style.Padding(20), style.Gap(12), style.Align(style.Start)).Children(func() { view() })
	}, float32(w), float32(h))
}

// countChanges counts the times sig changes after the view is made.
func countChanges[T comparable](sig *ui.Signal[T], n *int) {
	first := true
	ui.Watch(sig.Get, func(T, T) {
		if first {
			first = false
			return
		}
		*n++
	})
}

func controlsClick(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("click %q: %v", name, err)
	}
}

func controlsFind(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no element %q among %q", name, tt.Texts())
	}
	return r
}

// --- Button, tooltip -------------------------------------------------------

func TestButtonVariantsAndSizes(t *testing.T) {
	for _, tc := range []struct {
		size ButtonSize
		want float32
	}{{SizeXS, 24}, {SizeSM, 32}, {SizeMD, 36}, {SizeLG, 40}} {
		for _, v := range []ButtonVariant{Default, Ghost, Outline, Play, Destructive, Secondary, Link} {
			tt := controlsTester(t, 200, 100, func() {
				IconButton("plus", "Go", ButtonOpts{Variant: v, Size: tc.size})
			})
			if r := controlsFind(t, tt, "Go"); r.W != tc.want || r.H != tc.want {
				t.Errorf("variant %d, size %d: icon button %v×%v, want %v square", v, tc.size, r.W, r.H, tc.want)
			}
		}
	}
}

func TestSecondaryAndLinkFaces(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts ButtonOpts
		want string
	}{
		{"secondary is the secondary token", ButtonOpts{Variant: Secondary}, "secondary"},
		{"link has no face", ButtonOpts{Variant: Link}, "ground"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, tt := newButtonApp(t, "Label", tc.opts)
			tt.Advance(time.Second)
			if got, want := face(tt, "Label"), rgb(theme.C(tc.want)); got != want {
				t.Errorf("face %v, want %s %v", got, tc.want, want)
			}
		})
	}
}

func TestDisabledPlayDiscIsHoverToned(t *testing.T) {
	_, tt := newButtonApp(t, "", ButtonOpts{Variant: Play, Icon: "play", Filled: true, Disabled: true, A11yLabel: "Play"})
	tt.Advance(time.Second)
	tt.Frame()
	r := controlsFind(t, tt, "Play")
	got := tt.Image().RGBAAt(int(r.X)+4, int(r.Y+r.H/2))
	if want := rgb(theme.C("hover")); got != want {
		t.Errorf("disabled disc is %v, want --hover %v (and fully opaque)", got, want)
	}
}

func TestTooltipShowsOnHoverAndFocusAndEscapeHidesIt(t *testing.T) {
	clicks := 0
	tt := controlsTester(t, 300, 200, func() {
		Button("", ButtonOpts{Icon: "ellipsis", Variant: Outline, A11yLabel: "More actions", Tip: "Open the menu"}).OnClick(func() {
			clicks++
		})
		Button("Elsewhere", ButtonOpts{Variant: Outline})
	})
	if tt.HasText("Open the menu") {
		t.Fatal("the tip shows before anything points at it")
	}
	r := controlsFind(t, tt, "More actions")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	if !tt.HasText("Open the menu") {
		t.Fatalf("no tip after resting the pointer on the button: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("Open the menu") {
		t.Error("Escape did not hide the tip")
	}
	// The keyboard focus brings it at once.
	tt.MoveTo(ui.Point{X: 250, Y: 190})
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyTab)
	tt.Advance(50 * time.Millisecond)
	if !tt.Focused("More actions") {
		t.Fatal("Tab did not focus the button")
	}
	if !tt.HasText("Open the menu") {
		t.Error("the keyboard focus did not show the tip")
	}
}

func TestTooltipWithoutTextBuildsNoTip(t *testing.T) {
	tt := controlsTester(t, 200, 100, func() {
		Tooltip(ui.Box().Style(style.Width(30), style.Height(30)).Focusable().Label("Thing"), "")
	})
	r := controlsFind(t, tt, "Thing")
	tt.MoveTo(ui.Point{X: r.X + 5, Y: r.Y + 5})
	tt.Advance(time.Second)
	for _, text := range tt.Texts() {
		if text != "Thing" {
			t.Errorf("an empty tip showed %q", text)
		}
	}
}

// --- Badge, marks, separator, skeleton --------------------------------------

func TestBadgeInteractive(t *testing.T) {
	n := 0
	tt := controlsTester(t, 300, 100, func() {
		Badge("Static", BadgeOpts{})
		Badge("Jazz", BadgeOpts{Variant: BadgeOutline, Interactive: true}).OnClick(func() {
			n++
		})
	})
	controlsClick(t, tt, "Jazz")
	if n != 1 {
		t.Errorf("clicked %d times", n)
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Jazz") {
		t.Error("an interactive badge does not take the focus")
	}
	if r := controlsFind(t, tt, "Static"); r.H > 20 {
		t.Errorf("badge is %v high", r.H)
	}
}

func TestExplicitMarkIsAnImageNamedExplicit(t *testing.T) {
	tt := controlsTester(t, 200, 100, func() { ExplicitMark() })
	r := controlsFind(t, tt, "Explicit")
	if r.W != 14 || r.H != 14 {
		t.Errorf("explicit mark is %v×%v, want 14×14", r.W, r.H)
	}
}

func TestTagsShowTheirTitleAsTooltip(t *testing.T) {
	tt := controlsTester(t, 400, 100, func() {
		ui.Row().Style(style.Gap(6)).Children(func() {
			PreviewMark()
			SDMark()
		})
	})
	for _, text := range []string{"Preview", "SD"} {
		controlsFind(t, tt, text)
	}
	r := controlsFind(t, tt, "Preview")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	if !tt.HasText("Apple Music's 30-second preview, not the full song") {
		t.Errorf("the Preview tooltip is missing: %q", tt.Texts())
	}
}

func TestBadgesBuildNothingWithoutLabels(t *testing.T) {
	var shown bool
	tt := controlsTester(t, 400, 100, func() {
		shown = Badges(BadgesOpts{}).Valid()
	})
	_ = tt
	if shown {
		t.Error("Badges built an element with nothing to show")
	}
	tt = controlsTester(t, 500, 100, func() {
		Badges(BadgesOpts{Explicit: true, Traits: services.Traits{Atmos: true, Spatial: true, HiResLossless: true, Lossless: true, AppleDigitalMaster: true}, Extra: []string{"4K"}})
	})
	for _, want := range []string{"Explicit", "Hi-Res Lossless", "4K"} {
		controlsFind(t, tt, want)
	}
	for _, text := range tt.Texts() {
		if text == "Spatial Audio" || text == "Lossless" {
			t.Errorf("Badges shows %q beside the more specific label", text)
		}
	}
}

// A release mastered in Atmos shows the Dolby Atmos logo, and an Apple
// Digital Master Apple's badge, each an image named for it, not the words;
// one that is only Spatial keeps its words.
func TestBadgesShowTheirMarks(t *testing.T) {
	read := func(traits services.Traits) (images, texts []string) {
		tt := controlsTester(t, 500, 100, func() { Badges(BadgesOpts{Traits: traits}) })
		tree := access.Read(t, tt)
		for _, name := range []string{"Dolby Atmos", "Apple Digital Master", "Spatial Audio"} {
			if _, ok := tree.Find(ui.RoleImage, name); ok {
				images = append(images, name)
			}
			if _, ok := tree.Find(ui.RoleText, name); ok {
				texts = append(texts, name)
			}
		}
		return images, texts
	}
	images, texts := read(services.Traits{Atmos: true, Spatial: true, Lossless: true, AppleDigitalMaster: true})
	if !slices.Equal(images, []string{"Dolby Atmos", "Apple Digital Master"}) {
		t.Errorf("an Atmos Apple Digital Master shows the images %q, want both logos", images)
	}
	if len(texts) > 0 {
		t.Errorf("the words %q show beside the logos", texts)
	}
	images, texts = read(services.Traits{Spatial: true})
	if len(images) > 0 {
		t.Errorf("a release that is only Spatial shows %q", images)
	}
	if !slices.Contains(texts, "Spatial Audio") {
		t.Errorf("a Spatial release lost its words: %q", texts)
	}
}

func TestTraitLabelsOrder(t *testing.T) {
	got := TraitLabels(services.Traits{Spatial: true, Lossless: true, AppleDigitalMaster: true})
	if strings.Join(got, "|") != "Spatial Audio|Lossless|Apple Digital Master" {
		t.Errorf("labels %q", got)
	}
}

func TestSeparatorIsAHairline(t *testing.T) {
	tt := controlsTester(t, 200, 100, func() {
		ui.Column().Style(style.Width(100)).Children(func() { Separator(false) })
	})
	img := tt.Image()
	if got, want := img.RGBAAt(60, 20), rgb(theme.C("border")); got != want {
		t.Errorf("separator pixel %v, want --border %v", got, want)
	}
}

func TestSkeletonPulsesUnlessMotionIsReduced(t *testing.T) {
	var win *ui.Context
	tt := controlsTester(t, 200, 100, func() { win = ui.Current(); Skeleton(100, 20) })
	if theme.ReducedMotion() {
		t.Fatal("motion is reduced before the test (a desktop preference or another test's switch)")
	}
	px := func() [4]uint8 { p := tt.Image().RGBAAt(60, 30); return [4]uint8{p.R, p.G, p.B, p.A} }
	// The pulse's phase is the tester's clock modulo 2 s: the two samples,
	// half a period apart, are equal when the start puts them where the
	// cosine is 0. Begin on a whole period so every run samples the same two
	// phases, the extremes.
	const period = 2 * time.Second
	tt.Advance(period - time.Duration(win.Now().UnixNano())%period)
	full := px()
	tt.Advance(period / 2)
	mid := px()
	tt.Advance(period / 2)
	if mid == full {
		t.Error("the skeleton does not pulse")
	}
	theme.SetReducedMotion(true)
	tt.Frame()
	a := px()
	tt.Advance(time.Second)
	if b := px(); a != b || tt.FrameRequested() {
		t.Errorf("a skeleton still moves under reduced motion: %v then %v (pending %v)", a, b, tt.FrameRequested())
	}
}

// --- Input, SearchField, Combobox -------------------------------------------

func TestInputTypesAndReportsChange(t *testing.T) {
	v := ui.NewSignal("")
	changed := 0
	tt := controlsTester(t, 300, 100, func() {
		Input(v, InputOpts{A11yLabel: "Name", Placeholder: "Your name"}).OnChange(func() { changed++ })
	})
	controlsClick(t, tt, "Name")
	tt.Type("Thom")
	if v.Peek() != "Thom" || changed == 0 {
		t.Errorf("value %q, changed %d", v.Peek(), changed)
	}
	if r := controlsFind(t, tt, "Name"); r.H != 36 {
		t.Errorf("input is %v high, want 36", r.H)
	}
}

func TestInputBorderFollowsFocusAndInvalid(t *testing.T) {
	v := ui.NewSignal("")
	invalid := ui.NewSignal(false)
	tt := controlsTester(t, 300, 100, func() {
		Input(v, InputOpts{A11yLabel: "Name", Invalid: invalid})
	})
	tt.Advance(time.Second)
	r := controlsFind(t, tt, "Name")
	edge := func() [3]uint8 {
		tt.Frame()
		tt.Advance(time.Second)
		p := tt.Image().RGBAAt(int(r.X)+40, int(r.Y)) // the top border
		return [3]uint8{p.R, p.G, p.B}
	}
	rest := edge()
	if want := rgb(theme.C("input")); rest != [3]uint8{want.R, want.G, want.B} {
		t.Errorf("resting border %v, want --input %v", rest, want)
	}
	controlsClick(t, tt, "Name")
	focused := edge()
	if want := rgb(theme.C("ring")); focused == rest {
		t.Errorf("the focused border is still %v (ring is %v)", focused, want)
	}
	invalid.Set(true)
	danger := edge()
	if want := rgb(theme.C("destructive")); danger != [3]uint8{want.R, want.G, want.B} {
		t.Errorf("invalid border %v, want destructive %v", danger, want)
	}
}

func TestDisabledInputTakesNothing(t *testing.T) {
	v := ui.NewSignal("x")
	tt := controlsTester(t, 300, 100, func() {
		Input(v, InputOpts{A11yLabel: "Name", Disabled: true})
	})
	_ = tt.Click("Name")
	tt.Key(0, ui.KeyTab)
	tt.Type("abc")
	if v.Peek() != "x" || tt.Focused("Name") {
		t.Errorf("a disabled input took %q (focused %v)", v.Peek(), tt.Focused("Name"))
	}
}

func TestSearchFieldTypesClearsAndSubmits(t *testing.T) {
	q := ui.NewSignal("")
	changed, submitted := 0, 0
	tt := controlsTester(t, 320, 100, func() {
		in := SearchField(q, SearchFieldOpts{Placeholder: "Search your library"})
		in.OnChange(func() { changed++ })
		in.OnSubmit(func() {
			submitted++
		})
	})
	if _, ok := tt.Find("Search your library"); !ok {
		t.Error("no placeholder")
	}
	if _, ok := tt.Find("Clear search"); ok {
		t.Error("a Clear button on an empty field")
	}
	controlsClick(t, tt, "Search your library")
	tt.Type("kid")
	if q.Peek() != "kid" || changed == 0 {
		t.Fatalf("query %q, changed %d", q.Peek(), changed)
	}
	tt.Key(0, ui.KeyEnter)
	if submitted == 0 {
		t.Error("Enter was not reported as Submitted")
	}
	controlsClick(t, tt, "Clear search")
	if q.Peek() != "" {
		t.Errorf("Clear left %q", q.Peek())
	}
	if !tt.Focused("Search your library") {
		t.Error("the focus did not return to the field after Clear")
	}
	tt.Type("a")
	tt.Key(0, ui.KeyEscape)
	if q.Peek() != "" {
		t.Errorf("Escape left %q", q.Peek())
	}
}

func TestComboboxFiltersAndChooses(t *testing.T) {
	choice := ui.NewSignal("France")
	changed := 0
	opts := []string{"France", "Frankfurt", "Freetown", "Germany", "Spain"}
	tt := controlsTester(t, 360, 300, func() {
		countChanges(choice, &changed)
		Combobox(choice, opts, ComboboxOpts{A11yLabel: "Place", Width: 240})
	})
	controlsClick(t, tt, "Place")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("ge")
	if !tt.HasText("Germany") || tt.HasText("Spain") {
		t.Errorf("typing did not filter: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if choice.Peek() != "Germany" || changed == 0 {
		t.Errorf("Enter chose %q (changed %d), want Germany", choice.Peek(), changed)
	}
	// Down shows every option; Down again and Enter choose the second.
	tt.Key(0, ui.KeyDown)
	if !tt.HasText("Spain") {
		t.Errorf("Down did not show all: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if choice.Peek() == "Germany" {
		t.Errorf("an arrow and Enter chose nothing: %q", choice.Peek())
	}
	// Escape closes, and what was typed goes back to the choice on blur.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("zzz")
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("Spain") {
		t.Error("Escape left the options open")
	}
	before := choice.Peek()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if choice.Peek() != before {
		t.Errorf("blur changed the choice to %q", choice.Peek())
	}
}

// A long list stays inside the window: MyGo caps the popup to the room under
// the field, and the options scroll within it.
func TestComboboxLongListScrollsWithinTheWindow(t *testing.T) {
	var opts []string
	for i := 1; i <= 60; i++ {
		opts = append(opts, fmt.Sprintf("Place %d", i))
	}
	choice := ui.NewSignal("Place 1")
	tt := controlsTester(t, 300, 260, func() {
		Combobox(choice, opts, ComboboxOpts{A11yLabel: "Place", Width: 240})
	})
	controlsClick(t, tt, "Place")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.HasText("Place 3") {
		t.Fatalf("no options: %q", tt.Texts())
	}
	if r := controlsFind(t, tt, "Place 60"); r.Y < 260 {
		t.Errorf("the last option is at %v inside a window 260 high: the list is not capped", r.Y)
	}
	for range len(opts) - 1 {
		tt.Key(0, ui.KeyDown)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if r := controlsFind(t, tt, "Place 60"); r.H == 0 || r.Y+r.H > 260 {
		t.Errorf("Down to the last option did not scroll it into view: at %v", r)
	}
}

// --- Switch ----------------------------------------------------------------

func TestSwitchTogglesByClickAndSpace(t *testing.T) {
	on := ui.NewSignal(false)
	changed := 0
	tt := controlsTester(t, 200, 100, func() {
		Switch(on, SwitchOpts{A11yLabel: "Crossfade"}).OnChange(func() { changed++ })
	})
	r := controlsFind(t, tt, "Crossfade")
	if r.W != 32 || r.H < 18 || r.H > 19 {
		t.Errorf("switch is %v×%v, want 32×18.4", r.W, r.H)
	}
	controlsClick(t, tt, "Crossfade")
	if !on.Peek() || changed != 1 {
		t.Fatalf("click: on.Peek() %v, changed %d", on.Peek(), changed)
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeySpace)
	if on.Peek() {
		t.Error("Space did not turn it off")
	}
}

func TestSwitchColoursAndThumb(t *testing.T) {
	on := ui.NewSignal(true)
	tt := controlsTester(t, 200, 100, func() {
		Switch(on, SwitchOpts{A11yLabel: "A"})
	})
	tt.Advance(time.Second)
	r := controlsFind(t, tt, "A")
	at := func(dx float32) [3]uint8 {
		p := tt.Image().RGBAAt(int(r.X+dx), int(r.Y+r.H/2))
		return [3]uint8{p.R, p.G, p.B}
	}
	ink, ground := rgb(theme.C("primary")), rgb(theme.C("background"))
	if got := at(5); got != [3]uint8{ink.R, ink.G, ink.B} {
		t.Errorf("checked track %v, want ink %v", got, ink)
	}
	if got := at(r.W - 9); got != [3]uint8{ground.R, ground.G, ground.B} {
		t.Errorf("checked thumb (at the end) %v, want ground %v", got, ground)
	}
	on.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	off := rgb(theme.C("input"))
	if got := at(r.W - 5); got != [3]uint8{off.R, off.G, off.B} {
		t.Errorf("unchecked track %v, want control-line %v", got, off)
	}
	if got := at(9); got != [3]uint8{ground.R, ground.G, ground.B} {
		t.Errorf("unchecked thumb (at the start) %v, want ground %v", got, ground)
	}
}

func TestSwitchSlidesUnlessMotionIsReduced(t *testing.T) {
	on := ui.NewSignal(false)
	tt := controlsTester(t, 200, 100, func() {
		Switch(on, SwitchOpts{A11yLabel: "A"})
	})
	r := controlsFind(t, tt, "A")
	thumbAt := func() int {
		tt.Frame()
		row := int(r.Y + r.H/2)
		for x := int(r.X) + 2; x < int(r.X+r.W)-1; x++ {
			if p := tt.Image().RGBAAt(x, row); p.R > 230 && p.G > 230 && p.B > 230 {
				return x
			}
		}
		return -1
	}
	rest := thumbAt()
	on.Set(true)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	mid := thumbAt()
	tt.Advance(time.Second)
	end := thumbAt()
	if rest >= mid || mid >= end {
		t.Errorf("the thumb did not slide: %d, %d, %d", rest, mid, end)
	}
	// The shell makes its content again as motion is reduced: a switch made
	// then moves at once.
	theme.SetReducedMotion(true)
	on = ui.NewSignal(true)
	tt = ui.NewTester(func() {
		theme.Apply()
		ui.Column().Style(style.Padding(20), style.Gap(12), style.Align(style.Start)).Children(func() {
			Switch(on, SwitchOpts{A11yLabel: "A"})
		})
	}, 200, 100)
	if got := thumbAt(); got != end {
		t.Errorf("reduced motion: a checked switch has its thumb at %d, want %d", got, end)
	}
	on.Set(false)
	tt.Frame()
	if got := thumbAt(); got != rest {
		t.Errorf("reduced motion: the thumb is at %d at once, want %d", got, rest)
	}
}

func TestDisabledSwitchIsInert(t *testing.T) {
	on := ui.NewSignal(false)
	tt := controlsTester(t, 200, 100, func() {
		Switch(on, SwitchOpts{A11yLabel: "A", Disabled: true})
	})
	_ = tt.Click("A")
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeySpace)
	if on.Peek() || tt.Focused("A") {
		t.Errorf("a disabled switch changed (%v) or took the focus", on.Peek())
	}
}

// --- Select ----------------------------------------------------------------

func controlsPlanItems() []SelectItem {
	return []SelectItem{
		SelectLabel("Plans"), SelectOption("free", "Free"), SelectOption("pro", "Pro"), SelectSeparator(),
		SelectLabel("Teams"),
		{Value: "ent", Label: "Enterprise", Disabled: true},
		SelectOption("team", "Team"),
	}
}

func TestSelectOpensChoosesAndReturnsTheFocus(t *testing.T) {
	v := ui.NewSignal("free")
	changed := 0
	tt := controlsTester(t, 360, 360, func() {
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Plan"}).OnChange(func() { changed++ })
	})
	if !tt.HasText("Free") || tt.HasText("Pro") {
		t.Fatalf("closed select shows %q", tt.Texts())
	}
	controlsClick(t, tt, "Plan")
	for _, want := range []string{"Plans", "Teams", "Pro", "Team"} {
		if !tt.HasText(want) {
			t.Errorf("open list lacks %q: %q", want, tt.Texts())
		}
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if v.Peek() != "pro" || changed == 0 {
		t.Fatalf("choice %q, changed %d", v.Peek(), changed)
	}
	if tt.HasText("Teams") {
		t.Error("the list stays open after a choice")
	}
	if !tt.Focused("Plan") {
		t.Error("the focus did not return to the trigger")
	}
	// Escape closes without choosing.
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("Teams") {
		t.Fatalf("Enter on the trigger did not open it: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEscape)
	if v.Peek() != "pro" || tt.HasText("Teams") || !tt.Focused("Plan") {
		t.Errorf("Escape: choice %q, open %v, focus %v", v.Peek(), tt.HasText("Teams"), tt.Focused("Plan"))
	}
	// A click on a row chooses it.
	controlsClick(t, tt, "Plan")
	controlsClick(t, tt, "Team")
	if v.Peek() != "team" {
		t.Errorf("a click chose %q", v.Peek())
	}
}

func TestSelectArrowsSkipDisabledOptions(t *testing.T) {
	v := ui.NewSignal("pro")
	tt := controlsTester(t, 360, 360, func() {
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Plan"})
	})
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter) // open, on Pro
	tt.Key(0, ui.KeyDown)  // Enterprise is disabled: Team is next
	tt.Key(0, ui.KeyEnter)
	if v.Peek() != "team" {
		t.Errorf("Down from Pro chose %q, want team", v.Peek())
	}
}

func TestSelectKeepsTheKeyboardInTheOpenList(t *testing.T) {
	v := ui.NewSignal("free")
	tt := controlsTester(t, 360, 360, func() {
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Plan"})
		Button("After", ButtonOpts{})
	})
	controlsClick(t, tt, "Plan")
	tt.Key(0, ui.KeyTab)
	if tt.Focused("After") || !tt.HasText("Teams") {
		t.Error("Tab left the open list")
	}
}

func TestSelectDisabledOptionCannotBeChosen(t *testing.T) {
	v := ui.NewSignal("free")
	tt := controlsTester(t, 360, 360, func() {
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Plan"})
	})
	controlsClick(t, tt, "Plan")
	_ = tt.Click("Enterprise")
	if v.Peek() == "ent" {
		t.Error("a disabled option was chosen")
	}
}

func TestSelectShowsAPlaceholderAndSizes(t *testing.T) {
	v := ui.NewSignal("")
	tt := controlsTester(t, 360, 200, func() {
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Plan", Placeholder: "Pick one"})
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Small", Small: true})
	})
	if !tt.HasText("Pick one") {
		t.Errorf("no placeholder: %q", tt.Texts())
	}
	if a, b := controlsFind(t, tt, "Plan"), controlsFind(t, tt, "Small"); a.H != 36 || b.H != 32 {
		t.Errorf("heights %v and %v, want 36 and 32", a.H, b.H)
	}
}

func TestSelectLongListScrollsWithinTheWindow(t *testing.T) {
	var items []SelectItem
	for i := 1; i <= 60; i++ {
		items = append(items, SelectOption(fmt.Sprint(i), fmt.Sprintf("Language %d", i)))
	}
	v := ui.NewSignal("1")
	tt := controlsTester(t, 300, 260, func() {
		Select(v, items, SelectOpts{A11yLabel: "Language"})
	})
	controlsClick(t, tt, "Language")
	if !tt.HasText("Language 3") {
		t.Fatalf("no options: %q", tt.Texts())
	}
	if r := controlsFind(t, tt, "Language 60"); r.Y < 260 {
		t.Errorf("the last option is at %v inside a window 260 high: the list is not capped", r.Y)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	tt.Advance(time.Second)
	if r := controlsFind(t, tt, "Language 60"); r.Y+r.H > 260 {
		t.Errorf("End did not scroll the last option into view: at %v", r)
	}
}

// The popup is shadcn's item-aligned one: the chosen option sits over the
// trigger, so that the list reaches above it and below.
func TestSelectPopupSeatsTheChosenOptionOverTheTrigger(t *testing.T) {
	var items []SelectItem
	for i := 1; i <= 7; i++ {
		items = append(items, SelectOption(fmt.Sprint(i), fmt.Sprintf("Language %d", i)))
	}
	v := ui.NewSignal("4")
	tt := controlsTester(t, 300, 500, func() {
		ui.Box().Key("above").Style(style.Height(180))
		Select(v, items, SelectOpts{A11yLabel: "Language"})
	})
	trigger := controlsFind(t, tt, "Language")
	controlsClick(t, tt, "Language")
	for range 4 {
		tt.Frame()
	}
	chosen := controlsFind(t, tt, "Language 4")
	if got, want := chosen.Y+chosen.H/2, trigger.Y+trigger.H/2; got < want-1 || got > want+1 {
		t.Errorf("the chosen option's middle is at %v, the trigger's at %v", got, want)
	}
	if first := controlsFind(t, tt, "Language 1"); first.Y >= trigger.Y {
		t.Errorf("the first option at %v is not above the trigger at %v", first.Y, trigger.Y)
	}
}

// A trigger near the window's top has no room above it for the options before
// the chosen one: the window's edge moves the popup back in, whole.
func TestSelectPopupStaysInTheWindowAtTheTop(t *testing.T) {
	var items []SelectItem
	for i := 1; i <= 7; i++ {
		items = append(items, SelectOption(fmt.Sprint(i), fmt.Sprintf("Language %d", i)))
	}
	v := ui.NewSignal("6")
	tt := controlsTester(t, 300, 500, func() {
		Select(v, items, SelectOpts{A11yLabel: "Language"})
	})
	controlsClick(t, tt, "Language")
	for range 6 {
		tt.Frame()
	}
	// An element outside the window reads as an empty rectangle.
	if first := controlsFind(t, tt, "Language 1"); first.H == 0 || first.Y < 0 {
		t.Errorf("the first option is outside the window: %v", first)
	}
}

// --- Segmented -------------------------------------------------------------

func controlsSegments() []SegmentOption[string] {
	return []SegmentOption[string]{{"list", "List"}, {"grid", "Grid"}, {"table", "Table"}}
}

func TestSegmentedChoosesAndReportsEveryClick(t *testing.T) {
	v := ui.NewSignal("list")
	changed := 0
	tt := controlsTester(t, 360, 100, func() {
		Segmented(v, controlsSegments(), "View", func(string) { changed++ })
	})
	if r := controlsFind(t, tt, "View"); r.H != 32 {
		t.Errorf("control is %v high, want 32", r.H)
	}
	controlsClick(t, tt, "Grid")
	if v.Peek() != "grid" || changed == 0 {
		t.Fatalf("click: %q, changed %d", v.Peek(), changed)
	}
	changed = 0
	controlsClick(t, tt, "Grid")
	if v.Peek() != "grid" || changed == 0 {
		t.Errorf("clicking the chosen segment reported nothing (changed %d)", changed)
	}
}

func TestSegmentedSegmentsAreToggleButtonsWithTheirOwnTabStop(t *testing.T) {
	v := ui.NewSignal("list")
	tt := controlsTester(t, 360, 100, func() { Segmented(v, controlsSegments(), "View") })
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("List") {
		t.Fatal("Tab did not reach the first segment")
	}
	tt.Key(0, ui.KeyRight)
	if v.Peek() != "list" || tt.Focused("Grid") {
		t.Errorf("an arrow moved the choice (%q) or the focus: v0.2.0's segments were plain buttons", v.Peek())
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeySpace)
	if v.Peek() != "grid" {
		t.Errorf("Space on the second segment chose %q", v.Peek())
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	if v.Peek() != "table" {
		t.Errorf("Enter on the third segment chose %q, want table", v.Peek())
	}
}

func TestSegmentedRaisesTheChosen(t *testing.T) {
	v := ui.NewSignal("grid")
	tt := controlsTester(t, 360, 100, func() { Segmented(v, controlsSegments(), "View") })
	tt.Advance(time.Second)
	on, off := controlsFind(t, tt, "Grid"), controlsFind(t, tt, "List")
	img := tt.Image()
	px := func(r ui.Rect) [3]uint8 { p := img.RGBAAt(int(r.X)+3, int(r.Y+r.H/2)); return [3]uint8{p.R, p.G, p.B} }
	if got, want := px(on), ([3]uint8{255, 255, 255}); got != want {
		t.Errorf("chosen segment face %v, want raised %v", got, want)
	}
	hover := rgb(theme.C("hover"))
	if got := px(off); got != [3]uint8{hover.R, hover.G, hover.B} {
		t.Errorf("others sit on the --hover track: %v, want %v", got, hover)
	}
}

// --- Slider ----------------------------------------------------------------

func TestSliderKeysDragAndLabel(t *testing.T) {
	v := ui.NewSignal(50.0)
	changed := 0
	tt := controlsTester(t, 300, 100, func() {
		Slider(v, 0, 100, SliderOpts{A11yLabel: "Volume", ValueText: "50%", Width: 200}).OnChange(func() { changed++ })
	})
	r := controlsFind(t, tt, "Volume")
	if r.H != 16 {
		t.Errorf("slider is %v high, want 16", r.H)
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Volume") {
		t.Fatal("Tab did not focus the slider")
	}
	tt.Key(0, ui.KeyRight)
	if v.Peek() != 51 || changed == 0 {
		t.Errorf("Right: %v, changed %d", v.Peek(), changed)
	}
	tt.Key(0, ui.KeyPageUp)
	if v.Peek() != 61 {
		t.Errorf("Page Up: %v, want a tenth of the range more", v.Peek())
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnd)
	if v.Peek() != 100 {
		t.Errorf("End: %v", v.Peek())
	}
	// Pressing the track sets the value from the pointer.
	tt.ClickAt(ui.Point{X: r.X + 6 + (r.W-12)*0.25, Y: r.Y + r.H/2})
	if v.Peek() < 24 || v.Peek() > 26 {
		t.Errorf("a press at a quarter set %v", v.Peek())
	}
}

func TestDisabledSliderIgnoresPointerAndKeys(t *testing.T) {
	v := ui.NewSignal(30.0)
	tt := controlsTester(t, 300, 100, func() {
		Slider(v, 0, 100, SliderOpts{A11yLabel: "Volume", Disabled: true, Width: 200})
	})
	r := controlsFind(t, tt, "Volume")
	tt.ClickAt(ui.Point{X: r.X + r.W - 4, Y: r.Y + r.H/2})
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyRight)
	if v.Peek() != 30 {
		t.Errorf("a disabled slider moved to %v", v.Peek())
	}
}

func TestSliderThumbAndRange(t *testing.T) {
	v := ui.NewSignal(50.0)
	tt := controlsTester(t, 300, 100, func() {
		Slider(v, 0, 100, SliderOpts{A11yLabel: "Volume", Width: 200, Range: theme.C("amber")})
	})
	r := controlsFind(t, tt, "Volume")
	img := tt.Image()
	mid := int(r.Y + r.H/2)
	ink := rgb(theme.C("ink"))
	if got := img.RGBAAt(int(r.X+6+(r.W-12)*0.5), mid); got != ink {
		t.Errorf("thumb at the value is %v, want ink %v", got, ink)
	}
	amber := rgb(theme.C("amber"))
	if got := img.RGBAAt(int(r.X+6+(r.W-12)*0.25), mid); got != amber {
		t.Errorf("range before the thumb is %v, want %v", got, amber)
	}
	if got := img.RGBAAt(int(r.X+6+(r.W-12)*0.8), mid); got == amber || got == ink {
		t.Errorf("track after the thumb is %v: it should be the faint track", got)
	}
}

func TestVerticalSlider(t *testing.T) {
	v := ui.NewSignal(0.0)
	tt := controlsTester(t, 100, 300, func() {
		Slider(v, -12, 12, SliderOpts{A11yLabel: "Gain", Vertical: true, Step: 1})
	})
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyUp)
	if v.Peek() != 1 {
		t.Errorf("Up on a vertical stepped slider: %v, want 1", v.Peek())
	}
	if r := controlsFind(t, tt, "Gain"); r.H < 176 {
		t.Errorf("vertical slider is %v high, want at least 176", r.H)
	}
}

// --- Tabs ------------------------------------------------------------------

func TestTabsArrowsHomeEndAndPanel(t *testing.T) {
	sel := ui.NewSignal(0)
	changed := 0
	labels := []string{"General", "Playback", "Advanced"}
	tt := controlsTester(t, 400, 200, func() {
		Tabs(sel, labels, TabsOpts{A11yLabel: "Settings"}).OnChange(func() { changed++ })
		ui.Dynamic(func() {
			TabPanel(labels[sel.Get()])
			ui.Text("Page " + labels[sel.Get()])
		})
	})
	controlsClick(t, tt, "Playback")
	if sel.Peek() != 1 || changed == 0 {
		t.Fatalf("click: %d, changed %d", sel.Peek(), changed)
	}
	if !tt.HasText("Page Playback") {
		t.Error("the panel did not follow")
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyRight)
	if sel.Peek() != 2 || !tt.Focused("Advanced") {
		t.Errorf("Right: tab %d, focus on Advanced %v", sel.Peek(), tt.Focused("Advanced"))
	}
	tt.Key(0, ui.KeyHome)
	if sel.Peek() != 0 || !tt.Focused("General") {
		t.Errorf("Home: tab %d", sel.Peek())
	}
	tt.Key(0, ui.KeyEnd)
	if sel.Peek() != 2 {
		t.Errorf("End: tab %d", sel.Peek())
	}
	if r := controlsFind(t, tt, "Settings"); r.H != 36 {
		t.Errorf("tab list is %v high, want 36", r.H)
	}
}

func TestTabsVerticalAndLine(t *testing.T) {
	sel := ui.NewSignal(0)
	tt := controlsTester(t, 300, 300, func() {
		Tabs(sel, []string{"One", "Two", "Three"}, TabsOpts{Vertical: true, Line: true, A11yLabel: "Pages"})
	})
	one, two := controlsFind(t, tt, "One"), controlsFind(t, tt, "Two")
	if two.Y <= one.Y || two.X != one.X {
		t.Errorf("vertical tabs are not stacked: %v then %v", one, two)
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyDown)
	if sel.Peek() != 1 {
		t.Errorf("Down: %d", sel.Peek())
	}
}

// --- ProgressBar -----------------------------------------------------------

func TestProgressBarValueAndIndeterminate(t *testing.T) {
	tt := controlsTester(t, 300, 100, func() {
		ui.Column().Style(style.Width(200), style.Gap(10)).Children(func() {
			ProgressBar(0.5, ProgressOpts{A11yLabel: "Download", ValueText: "50%, 3 MB of 6 MB"})
			ProgressBar(-1, ProgressOpts{A11yLabel: "Starting"})
		})
	})
	tt.Advance(time.Second)
	a := controlsFind(t, tt, "Download")
	img := tt.Image()
	muted, track := rgb(theme.C("ink-muted")), img.RGBAAt(int(a.X+a.W-4), int(a.Y+a.H/2))
	if got := img.RGBAAt(int(a.X+a.W/4), int(a.Y+a.H/2)); got != muted {
		t.Errorf("fill %v, want ink-muted %v", got, muted)
	}
	if track == muted {
		t.Errorf("the empty half is filled")
	}
	if a.H != 4 {
		t.Errorf("bar is %v high, want 4", a.H)
	}
	b := controlsFind(t, tt, "Starting")
	if got := img.RGBAAt(int(b.X+b.W/4), int(b.Y+b.H/2)); got == muted {
		t.Error("an indeterminate bar is filled")
	}
	if tt.FrameRequested() {
		t.Error("the bars keep asking for frames")
	}
}

// --- RatingButtons, LibraryButton, PlayButtons ------------------------------

func TestRatingButtons(t *testing.T) {
	rating, pending, compact := ui.NewSignal(0), ui.NewSignal(false), false
	got := RateNone
	tt := controlsTester(t, 300, 100, func() {
		RatingButtons(RatingOpts{Name: "OK Computer", Rating: rating.Get, Pending: pending, Compact: compact}, func(a RatingAction) { got = a })
	})
	r := controlsFind(t, tt, "Favourite OK Computer")
	if r.W != 32 {
		t.Errorf("button is %v wide, want 32", r.W)
	}
	controlsClick(t, tt, "Favourite OK Computer")
	if got != RateFavorite {
		t.Errorf("click asked for %q", got)
	}
	controlsClick(t, tt, "Suggest less like OK Computer")
	if got != RateSuggestLess {
		t.Errorf("click asked for %q", got)
	}
	rating.Set(1)
	tt.Frame()
	controlsClick(t, tt, "Undo favourite for OK Computer")
	if got != RateUnfavorite {
		t.Errorf("click on a favourite asked for %q", got)
	}
	rating.Set(-1)
	tt.Frame()
	controlsClick(t, tt, "Undo suggest less for OK Computer")
	if got != RateUndoSuggestLess {
		t.Errorf("click on a suggested-less item asked for %q", got)
	}
	pending.Set(true)
	tt.Frame()
	got = RateNone
	_ = tt.Click("Favourite OK Computer")
	if got != RateNone {
		t.Errorf("a pending button reported %q", got)
	}
}

// Compact buttons are 24 wide.
func TestRatingButtonsCompact(t *testing.T) {
	tt := controlsTester(t, 300, 100, func() {
		RatingButtons(RatingOpts{Name: "OK Computer", Compact: true}, nil)
	})
	if r := controlsFind(t, tt, "Favourite OK Computer"); r.W != 24 {
		t.Errorf("compact button is %v wide, want 24", r.W)
	}
}

func TestRatingButtonsHideSuggestLess(t *testing.T) {
	tt := controlsTester(t, 300, 100, func() {
		RatingButtons(RatingOpts{Name: "X", HideSuggestLess: true}, nil)
	})
	if _, ok := tt.Find("Suggest less like X"); ok {
		t.Error("Suggest Less shows although hidden")
	}
	controlsFind(t, tt, "Favourite X")
}

func TestRatingButtonsPressedState(t *testing.T) {
	tt := controlsTester(t, 300, 100, func() {
		ui.Row().Children(func() { RatingButtons(RatingOpts{Name: "X", Rating: func() int { return 1 }}, nil) })
	})
	tt.Advance(time.Second)
	// The star is filled ink when it is a favourite.
	r := controlsFind(t, tt, "Undo favourite for X")
	img := tt.Image()
	ink := rgb(theme.C("ink"))
	if got := img.RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2)); got != ink {
		t.Errorf("favourite star centre %v, want filled ink %v", got, ink)
	}
}

func TestLibraryButton(t *testing.T) {
	in, pending := ui.NewSignal(false), ui.NewSignal(false)
	got := LibraryNone
	var playlist bool
	build := func() {
		LibraryButton(LibraryOpts{Name: "OK Computer", InLibrary: in, Pending: pending, Playlist: playlist}, func(a LibraryAction) { got = a })
	}
	tt := controlsTester(t, 400, 100, build)
	controlsClick(t, tt, "Add")
	if got != LibraryAdd {
		t.Errorf("Add asked for %v", got)
	}
	pending.Set(true)
	tt.Frame()
	got = LibraryNone
	_ = tt.Click("Add")
	if got != LibraryNone {
		t.Error("a pending Add reported a click")
	}
	pending.Set(false)
	in.Set(true)
	tt.Frame()
	controlsClick(t, tt, "In library. Delete “OK Computer” from your library")
	if got != LibraryRemove {
		t.Errorf("In library asked for %v", got)
	}
	// A playlist keeps a plain label: a library button of its own.
	playlist = true
	tt = controlsTester(t, 400, 100, build)
	got = LibraryNone
	_ = tt.Click("In library")
	if got != LibraryNone {
		t.Error("the playlist's label took a click")
	}
	if _, ok := tt.Find("In library. Delete “OK Computer” from your library"); ok {
		t.Error("a playlist offers deletion")
	}
}

func TestLibraryButtonAddLabel(t *testing.T) {
	tt := controlsTester(t, 400, 100, func() {
		LibraryButton(LibraryOpts{Name: "X", AddLabel: "Pre-add"}, nil)
	})
	controlsFind(t, tt, "Pre-add")
}

func TestPlayButtons(t *testing.T) {
	var play, shuffle bool
	offer, disabled := true, ui.NewSignal(false)
	build := func(opts PlayButtonsOpts) func() {
		return func() {
			opts.Shuffle, opts.Disabled = offer, disabled
			opts.OnPlay, opts.OnShuffle = func() { play = true }, func() { shuffle = true }
			ui.Row().Style(style.Gap(8)).Children(func() { PlayButtons(opts) })
		}
	}
	tt := controlsTester(t, 400, 100, build(PlayButtonsOpts{Label: "OK Computer"}))
	r := controlsFind(t, tt, "Play OK Computer")
	if r.W != 40 || r.H != 40 {
		t.Errorf("disc is %v×%v, want 40", r.W, r.H)
	}
	controlsClick(t, tt, "Play OK Computer")
	if !play || shuffle {
		t.Errorf("play %v, shuffle %v", play, shuffle)
	}
	play = false
	controlsClick(t, tt, "Shuffle")
	if play || !shuffle {
		t.Errorf("play %v, shuffle %v", play, shuffle)
	}
	offer = false
	tt = controlsTester(t, 400, 100, build(PlayButtonsOpts{PlayLabel: "Play your songs"}))
	if _, ok := tt.Find("Shuffle"); ok {
		t.Error("Shuffle shows for a single song")
	}
	controlsFind(t, tt, "Play your songs")
	disabled.Set(true)
	tt.Frame()
	play = false
	_ = tt.Click("Play your songs")
	if play {
		t.Error("a disabled disc was clicked")
	}
}

func TestPlayButtonIsAnAmberDisc(t *testing.T) {
	n := 0
	tt := controlsTester(t, 200, 120, func() {
		PlayButton("Play Abbey Road", 48).OnClick(func() {
			n++
		})
	})
	r := controlsFind(t, tt, "Play Abbey Road")
	if r.W != 48 || r.H != 48 {
		t.Errorf("disc is %v", r)
	}
	tt.Advance(time.Second)
	if got, want := tt.Image().RGBAAt(int(r.X)+6, int(r.Y)+24), rgb(theme.C("amber")); got != want {
		t.Errorf("disc %v, want amber %v", got, want)
	}
	controlsClick(t, tt, "Play Abbey Road")
	if n != 1 {
		t.Errorf("clicked %d times", n)
	}
}

// --- EmptyState, ErrorBlock, DetailStates ----------------------------------

func TestEmptyStateActionRuns(t *testing.T) {
	ran := 0
	tt := controlsTester(t, 500, 300, func() {
		EmptyState("No albums yet", "Add music and it appears here.", EmptyOpts{Action: &EmptyAction{Label: "Browse", Run: func() { ran++ }}})
	})
	controlsFind(t, tt, "No albums yet")
	controlsFind(t, tt, "Add music and it appears here.")
	controlsClick(t, tt, "Browse")
	if ran != 1 {
		t.Errorf("action ran %d times", ran)
	}
	// A heading, for the page's outline.
	if r := controlsFind(t, tt, "Browse"); r.H > 32 {
		t.Errorf("action is %v high, want the small size", r.H)
	}
}

func TestEmptyStateCoversDrawsOneRowOfSlots(t *testing.T) {
	tt := controlsTester(t, 760, 400, func() {
		ui.Column().Style(style.Width(720)).Children(func() {
			EmptyState("No albums yet", "Add music.", EmptyOpts{Frame: FrameCovers})
		})
	})
	tt.Advance(time.Second)
	img := tt.Image()
	// 720 wide: (720+24)/(160+24) = 4 slots, each 162 wide, 24 apart, and
	// their dashed top edges are the only thing on the row.
	ground := rgb(theme.C("ground"))
	inked := func(x0, x1 int) bool {
		for y := 20; y <= 21; y++ {
			for x := x0; x < x1; x++ {
				if img.RGBAAt(x, y) != ground {
					return true
				}
			}
		}
		return false
	}
	for k := 0; k < 4; k++ {
		if x := 20 + k*186; !inked(x+2, x+160) {
			t.Errorf("slot %d has no dashed edge", k)
		}
		if x := 20 + k*186 + 164; k < 3 && inked(x, x+20) {
			t.Errorf("something is drawn between slots %d and %d", k, k+1)
		}
	}
}

func TestErrorBlockWordsGoFailureAndRetries(t *testing.T) {
	retries, retrying := 0, ui.NewSignal(false)
	tt := controlsTester(t, 600, 200, func() {
		ErrorBlock("Couldn't load this album", &net.DNSError{Err: "no such host"}, ErrorBlockOpts{OnRetry: func() { retries++ }, Retrying: retrying})
	})
	controlsFind(t, tt, "Couldn't load this album")
	if !tt.HasText("Sona couldn't reach the network. Check your connection and try again.") {
		t.Errorf("no reason: %q", tt.Texts())
	}
	if strings.Contains(strings.Join(tt.Texts(), " "), "no such host") {
		t.Error("Go's own error text reached the screen")
	}
	if a, ok := tt.AccessByRole(ui.RoleAlert, "Couldn't load this album"); !ok || a.Role != ui.RoleAlert {
		t.Errorf("the failure is not an alert: %+v", a)
	}
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("announcements %q: the failure is an alert, read by MyGo, not announced as well", got)
	}
	controlsClick(t, tt, "Try again")
	if retries != 1 {
		t.Errorf("retried %d times", retries)
	}
	retrying.Set(true)
	tt.Frame()
	controlsFind(t, tt, "Retrying…")
	_ = tt.Click("Retrying…")
	if retries != 1 {
		t.Error("the retrying button took a click")
	}
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("the failure was announced again: %q", got)
	}
}

func TestErrorBlockWithoutRetryHasNoButton(t *testing.T) {
	tt := controlsTester(t, 600, 200, func() {
		ErrorBlock("Couldn't load this", errors.New("boom"), ErrorBlockOpts{})
	})
	if _, ok := tt.Find("Try again"); ok {
		t.Error("a Try again button without OnRetry")
	}
}

func TestDetailSkeletonIsABusyStatus(t *testing.T) {
	tt := controlsTester(t, 900, 700, func() {
		ui.Column().Style(style.Width(800)).Children(func() { DetailSkeleton(true) })
	})
	controlsFind(t, tt, "Loading")
}

func TestDetailErrorByCode(t *testing.T) {
	failure := ui.NewSignalFunc[error](nil, nil)
	back, signIn, retry := 0, 0, 0
	tt := controlsTester(t, 700, 400, func() {
		ui.Dynamic(func() {
			DetailError(NounArtist, failure.Get(), DetailErrorOpts{
				Retry: func() { retry++ }, Back: EmptyAction{Label: "Back to Artists", Run: func() { back++ }}, SignIn: func() { signIn++ },
			})
		})
	})
	failure.Set(fmt.Errorf("artist: %w", applemusic.ErrNotFound))
	tt.Frame()
	controlsFind(t, tt, "This artist isn't available")
	controlsClick(t, tt, "Back to Artists")
	if back != 1 {
		t.Errorf("back ran %d times", back)
	}
	failure.Set(auth.ErrNotSignedIn)
	tt.Frame()
	controlsFind(t, tt, "Sign in to see this")
	controlsFind(t, tt, "Apple Music needs a signed-in account to show this artist.")
	controlsClick(t, tt, "Sign in")
	if signIn != 1 {
		t.Errorf("sign in ran %d times", signIn)
	}
	failure.Set(&net.DNSError{Err: "x"})
	tt.Frame()
	controlsFind(t, tt, "Couldn't load this artist")
	controlsClick(t, tt, "Try again")
	if retry != 1 {
		t.Errorf("retry ran %d times", retry)
	}
}

func TestDetailErrorNouns(t *testing.T) {
	for noun, want := range map[DetailNoun]string{
		NounAlbum: "album", NounArtist: "artist", NounPlaylist: "playlist", NounSong: "song", NounMusicVideo: "music video",
	} {
		tt := controlsTester(t, 700, 300, func() {
			DetailError(noun, applemusic.ErrNotFound, DetailErrorOpts{Back: EmptyAction{Label: "Back"}})
		})
		controlsFind(t, tt, "This "+want+" isn't available")
	}
}

// --- PageHeader, CollectionHeader, Notes, ArtistLinks ------------------------

func TestPageHeader(t *testing.T) {
	n := 0
	tt := controlsTester(t, 700, 200, func() {
		PageHeader("Albums", "128 albums", func() {
			Button("Sort", ButtonOpts{Variant: Outline, Size: SizeSM}).OnClick(func() {
				n++
			})
		})
	})
	controlsFind(t, tt, "Albums")
	controlsFind(t, tt, "128 albums")
	controlsClick(t, tt, "Sort")
	if n != 1 {
		t.Error("the page's action did not run")
	}
	title, sort := controlsFind(t, tt, "Albums"), controlsFind(t, tt, "Sort")
	if sort.X < title.X+title.W {
		t.Errorf("actions at %v are not at the end of the row (title %v)", sort, title)
	}
}

func TestCollectionHeaderBuildsItsParts(t *testing.T) {
	l := newArtLoader(&fakeArt{}, nil, 1)
	t.Cleanup(l.Close)
	var built []string
	tt := controlsTester(t, 1100, 400, func() {
		CollectionHeader(CollectionHeaderOpts{
			Title: "OK Computer", Loader: l,
			Byline:      func() { built = append(built, "byline"); ui.Text("Radiohead") },
			Meta:        "Album · 1997",
			Badges:      func() { Badges(BadgesOpts{Explicit: true}) },
			Description: "A long description.",
			Status:      func() { ui.Text("Out in 3 days") },
			Actions:     func() { PlayButtons(PlayButtonsOpts{Label: "OK Computer"}) },
			Wash:        &BackdropOpts{Color: "#ff0000", Tone: ToneGround},
		})
	})
	for _, want := range []string{"OK Computer", "Radiohead", "Album · 1997", "Explicit", "A long description.", "Out in 3 days", "Play OK Computer"} {
		controlsFind(t, tt, want)
	}
	if len(built) < 1 {
		t.Errorf("built %q", built)
	}
	// 1100 wide: the 200px cover; narrow windows get the smaller one.
	title, play := controlsFind(t, tt, "OK Computer"), controlsFind(t, tt, "Play OK Computer")
	if title.X < 20+200+28-1 {
		t.Errorf("title at %v: the cover is not 200 wide", title.X)
	}
	_ = play
	tt.Resize(900, 400)
	tt.Frame()
	if title := controlsFind(t, tt, "OK Computer"); title.X > 20+136+28+1 {
		t.Errorf("narrow title at %v: the cover is not 136 wide", title.X)
	}
}

func TestNotesClampsAndExpands(t *testing.T) {
	long := strings.Repeat("A sentence that goes on and on about nothing in particular. ", 12) + "\n\nSecond paragraph."
	short := "Just one line."
	text := ui.NewSignal(long)
	tt := controlsTester(t, 700, 600, func() { Notes(text, 0) })
	tt.Advance(100 * time.Millisecond)
	more, ok := tt.Find("Read more")
	if !ok {
		t.Fatalf("no Read more for long text: %q", tt.Texts())
	}
	if tt.HasText("Second paragraph.") {
		t.Error("the clamp shows the second paragraph")
	}
	_ = more
	controlsClick(t, tt, "Read more")
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("Second paragraph.") || !tt.HasText("Show less") {
		t.Errorf("not expanded: %q", tt.Texts())
	}
	controlsClick(t, tt, "Show less")
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("Second paragraph.") || !tt.HasText("Read more") {
		t.Errorf("not collapsed: %q", tt.Texts())
	}
	text.Set(short)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("Read more") {
		t.Error("Read more shows for text that fits")
	}
}

func TestNotesParagraphs(t *testing.T) {
	got := notesParagraphs("one\nstill one\n\ntwo\n\n\nthree")
	want := []string{"one\nstill one", "two", "three"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("paragraphs %q, want %q", got, want)
	}
}

// --- Focus rings, more keys ------------------------------------------------

// controlsRingAround reports whether anything but the ground is drawn within off
// DIPs above the top edge of r, in the middle.
func controlsRingAround(tt *ui.Tester, r ui.Rect, off int) bool {
	tt.Frame()
	for d := 1; d <= off; d++ {
		if tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y)-d) != rgb(theme.C("ground")) {
			return true
		}
	}
	return false
}

func TestFocusRingShowsForTheKeyboardOnly(t *testing.T) {
	for name, build := range map[string]func(){
		"button": func() {
			Button("Target", ButtonOpts{Variant: Outline, A11yLabel: "Target"})
		},
		"switch": func() {
			on := ui.NewSignal(false)
			Switch(on, SwitchOpts{A11yLabel: "Target"})
		},
		"tab": func() {
			sel := ui.NewSignal(0)
			Tabs(sel, []string{"Target", "Other"}, TabsOpts{Line: true, A11yLabel: "Tabs"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			newTester := func() *ui.Tester {
				return controlsTester(t, 300, 100, func() {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.C("ground")), style.Padding(20)).Children(func() { build() })
				})
			}
			off := 2
			if name == "tab" {
				off = 12 // the label sits inside the tab's padding
			}
			tt := newTester()
			r := controlsFind(t, tt, "Target")
			controlsClick(t, tt, "Target")
			tt.MoveTo(ui.Point{X: 250, Y: 90})
			tt.Advance(time.Second)
			if controlsRingAround(tt, r, off) {
				t.Error("a ring after a mouse click")
			}
			tt = newTester()
			tt.Key(0, ui.KeyTab)
			for i := 0; i < 3 && !tt.Focused("Target"); i++ {
				tt.Key(0, ui.KeyTab)
			}
			tt.Advance(time.Second)
			if !tt.Focused("Target") {
				t.Fatal("Tab never reached the control")
			}
			if !controlsRingAround(tt, r, off) {
				t.Error("no ring while the keyboard has the focus")
			}
		})
	}
}

func TestSliderThumbRingShowsOnKeyboardFocus(t *testing.T) {
	v := ui.NewSignal(50.0)
	tt := controlsTester(t, 300, 100, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.C("ground")), style.Padding(20)).Children(func() {
			Slider(v, 0, 100, SliderOpts{A11yLabel: "Volume", Width: 200})
		})
	})
	r := controlsFind(t, tt, "Volume")
	// One row above the thumb's top edge: inside the 4px ring, off the track.
	x, y := int(r.X+6+(r.W-12)*0.5), int(r.Y+r.H/2)-7
	probe := func() color.RGBA { tt.Frame(); return tt.Image().RGBAAt(x, y) }
	if got, want := probe(), rgb(theme.C("ground")); got != want {
		t.Fatalf("a ring before the keyboard came: %v", got)
	}
	tt.Key(0, ui.KeyTab)
	want := rgb(theme.C("ring").Over(theme.C("ground")))
	got := probe()
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	if d(got.R, want.R) > 3 || d(got.G, want.G) > 3 || d(got.B, want.B) > 3 {
		t.Errorf("ring pixel %v, want the ring colour over the ground %v", got, want)
	}
}

func TestSelectOpensWithSpaceAndArrow(t *testing.T) {
	v := ui.NewSignal("free")
	tt := controlsTester(t, 360, 360, func() {
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Plan"})
	})
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Plan") {
		t.Fatal("Tab did not focus the trigger")
	}
	tt.Key(0, ui.KeySpace)
	if !tt.HasText("Teams") {
		t.Errorf("Space did not open the list: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyDown)
	if !tt.HasText("Teams") {
		t.Errorf("Down did not open the list: %q", tt.Texts())
	}
}

func TestPlayButtonsTooltipIsPlay(t *testing.T) {
	tt := controlsTester(t, 400, 100, func() {
		ui.Row().Children(func() { PlayButtons(PlayButtonsOpts{Label: "OK Computer"}) })
	})
	r := controlsFind(t, tt, "Play OK Computer")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	found := false
	for _, s := range tt.Texts() {
		found = found || s == "Play"
	}
	if !found {
		t.Errorf("no \"Play\" tooltip: %q", tt.Texts())
	}
}

func TestLabelledButtonHeights(t *testing.T) {
	for _, tc := range []struct {
		size ButtonSize
		want float32
	}{{SizeXS, 24}, {SizeSM, 32}, {SizeMD, 36}, {SizeLG, 40}} {
		tt := controlsTester(t, 300, 100, func() {
			Button("Label", ButtonOpts{Variant: Outline, Size: tc.size, A11yLabel: "Box"})
		})
		if r := controlsFind(t, tt, "Box"); r.H != tc.want || r.W < 40 {
			t.Errorf("size %d: labelled button %v, want %v high", tc.size, r, tc.want)
		}
	}
}

func TestScrollAreaTakesTheKeyboard(t *testing.T) {
	tt := controlsTester(t, 300, 200, func() {
		ui.ScrollView().Focusable().Style(style.Width(240), style.Height(100)).Label("List").Children(func() {
			for i := 0; i < 40; i++ {
				ui.Textf("Row %d", i).Key(i).Style(style.Height(24), style.Width(200))
			}
		})
	})
	first := controlsFind(t, tt, "Row 0")
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("List") {
		t.Fatal("Tab did not focus the scroll area")
	}
	tt.Key(0, ui.KeyPageDown)
	tt.Advance(time.Second)
	// A row scrolled out of the viewport is laid out with no box.
	if r, ok := tt.Find("Row 0"); ok && r.W != 0 && r.Y >= first.Y {
		t.Errorf("Page Down did not scroll: Row 0 still at %v", r)
	}
}

// --- Review fixes -----------------------------------------------------------

func TestComboboxChevronIsNoTabStopAndOpensTheList(t *testing.T) {
	choice := ui.NewSignal("France")
	tt := controlsTester(t, 360, 300, func() {
		Combobox(choice, []string{"France", "Spain"}, ComboboxOpts{A11yLabel: "Place", Width: 240})
		Button("After", ButtonOpts{})
	})
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Place") {
		t.Fatal("Tab did not focus the field")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("After") {
		t.Error("the chevron took a Tab stop")
	}
	r := controlsFind(t, tt, "Place")
	tt.ClickAt(ui.Point{X: r.X + r.W - 14, Y: r.Y + r.H/2})
	if !tt.HasText("Spain") {
		t.Errorf("a click on the chevron did not open the list: %q", tt.Texts())
	}
}

func TestSelectHighlightDrawsAnInsetRing(t *testing.T) {
	v := ui.NewSignal("free")
	tt := controlsTester(t, 360, 360, func() {
		Select(v, controlsPlanItems(), SelectOpts{A11yLabel: "Plan"})
	})
	controlsClick(t, tt, "Plan")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	r := controlsFind(t, tt, "Pro")
	ring := rgb(theme.C("ring").Over(theme.C("accent")))
	img := tt.Image()
	// The row's left edge, a little above its middle: the 2px ring's inner side.
	row := controlsFind(t, tt, "Pro")
	_ = r
	found := false
	for x := int(row.X) - 12; x < int(row.X); x++ {
		p := img.RGBAAt(x, int(row.Y+row.H/2))
		if p == ring || p != rgb(theme.C("popover")) && p != rgb(theme.C("accent")) && p != rgb(theme.C("border")) {
			found = true
		}
	}
	if !found {
		t.Error("no ring on the highlighted option")
	}
}

func TestEmptyStateWithoutAnActionRunsBuildsNoButton(t *testing.T) {
	tt := controlsTester(t, 500, 300, func() {
		EmptyState("Nothing", "Text.", EmptyOpts{Action: &EmptyAction{Label: "Go"}})
	})
	if _, ok := tt.Find("Go"); ok {
		t.Error("a button that does nothing")
	}
	tt = controlsTester(t, 700, 300, func() {
		DetailError(NounSong, errors.New("x"), DetailErrorOpts{})
		DetailError(NounSong, applemusic.ErrNotFound, DetailErrorOpts{})
		DetailError(NounSong, auth.ErrNotSignedIn, DetailErrorOpts{})
	})
	if _, ok := tt.Find("Sign in"); ok {
		t.Error("a Sign in button without SignIn")
	}
}

func TestSearchFieldIsThirtyTwoHighAndClearIsNamedClearSearch(t *testing.T) {
	q := ui.NewSignal("x")
	tt := controlsTester(t, 320, 100, func() {
		SearchField(q, SearchFieldOpts{Placeholder: "Find"})
	})
	controlsFind(t, tt, "Clear search")
	if r := controlsFind(t, tt, "Find"); r.H > 32 {
		t.Errorf("field is %v high", r.H)
	}
}

func TestSolidPlayGlyphHasNoStroke(t *testing.T) {
	tt := controlsTester(t, 120, 120, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.C("ground")), style.Padding(20)).Children(func() {
			ui.Icon(theme.IconFilled("play")).Style(style.FontSize(48), style.TextColor(theme.C("ink")))
		})
	})
	img := tt.Image()
	// The triangle spans 5..20 of 24 units: its left edge at 48/24*5 = 10 DIPs
	// in. A 2-unit (4 DIP) stroke would put ink 4 DIPs to its left.
	if p := img.RGBAAt(20+10-3, 20+24); p != rgb(theme.C("ground")) {
		t.Errorf("ink %v beyond the solid triangle's edge: the glyph is stroked", p)
	}
}

func TestCollectionHeaderBleedsToBothEdges(t *testing.T) {
	l := newArtLoader(&fakeArt{}, nil, 1)
	t.Cleanup(l.Close)
	tt := controlsTester(t, 1132, 330, func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 32)).Children(func() {
			CollectionHeader(CollectionHeaderOpts{
				Title: "T", Loader: l,
				Wash: &BackdropOpts{Color: "#ff0000", Tone: ToneGround},
			})
		})
	})
	// The tester pads the page by 20: the header's wash covers the page's
	// 32px gutters on both sides, to the outer padding's edge. A red wash
	// under the ground scrim leaves a pink-ish ground (green well under it).
	img := tt.Image()
	for _, x := range []int{22, 1109} {
		if p := img.RGBAAt(x, 100); p.G > 235 {
			t.Errorf("the wash does not reach x=%d: %v", x, p)
		}
	}
	for _, x := range []int{17, 1114} {
		if p := img.RGBAAt(x, 100); p.G < 240 {
			t.Errorf("the wash goes past the content edge at x=%d: %v", x, p)
		}
	}
}

// The wash sits behind the header: its title is visible over it and its
// buttons take clicks (an Absolute backdrop child was drawn above and
// swallowed both).
func TestCollectionHeaderWashLetsClicksThrough(t *testing.T) {
	l := newArtLoader(&fakeArt{}, nil, 1)
	t.Cleanup(l.Close)
	clicks := 0
	tt := controlsTester(t, 1132, 330, func() {
		CollectionHeader(CollectionHeaderOpts{
			Title: "T", Loader: l,
			Wash: &BackdropOpts{Color: "#ff0000", Tone: ToneGround},
			Actions: func() {
				Button("Go", ButtonOpts{}).OnClick(func() {
					clicks++
				})
			},
		})
	})
	if err := tt.Click("Go"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Errorf("the button under the wash was clicked %d times", clicks)
	}
}

func TestLibraryButtonLeadAndDoneLabel(t *testing.T) {
	in := ui.NewSignal(false)
	build := func(lead bool) func() {
		return func() {
			LibraryButton(LibraryOpts{Name: "X", AddLabel: "Pre-add", DoneLabel: "Pre-added", InLibrary: in, Lead: lead}, nil)
		}
	}
	tt := controlsTester(t, 400, 100, build(true))
	tt.Advance(time.Second)
	if got, want := face(tt, "Pre-add"), rgb(theme.C("ink")); got != want {
		t.Errorf("a lead Add is %v, want the primary ink fill %v", got, want)
	}
	tt = controlsTester(t, 400, 100, build(false))
	tt.Advance(time.Second)
	if got, want := face(tt, "Pre-add"), rgb(theme.C("ground")); got != want {
		t.Errorf("an Add that isn't the lead is %v, want an outline %v", got, want)
	}
	// Once in the library the button says what was done, by its own name.
	in.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	controlsFind(t, tt, "Pre-added. Delete “X” from your library")
	if !tt.HasText("Pre-added") || tt.HasText("In library") {
		t.Errorf("done label: %q", tt.Texts())
	}
	if got, want := face(tt, "Pre-added"), rgb(theme.C("ground")); got != want {
		t.Errorf("a done button is %v, want an outline %v", got, want)
	}
}

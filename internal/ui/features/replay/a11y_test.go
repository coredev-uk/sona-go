package replay

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

// tabTo presses Tab until the focus is in the list named list, and returns the
// node focused.
func tabTo(t *testing.T, r *rig, list string) access.Node {
	t.Helper()
	r.tt.SetFocused(true)
	for range 80 {
		r.tt.Key(0, ui.KeyTab)
		tr := access.Read(t, r.tt.Tester)
		if tr.Focus == nil {
			continue
		}
		for _, a := range tr.Ancestors(*tr.Focus) {
			if a.Role == ui.RoleList && a.Label == list {
				return *tr.Focus
			}
		}
	}
	t.Fatalf("Tab never reached the list %q", list)
	return access.Node{}
}

func TestA11yPageHasNoNestedControlsAndEverySectionIsNamed(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Artists", "Milestones")
	access.NoNestedControls(t, r.tt.Tester)
	tr := access.Read(t, r.tt.Tester)
	if h, ok := tr.Find(ui.RoleHeading, "Replay"); !ok || h.Level != 1 {
		t.Errorf("no h1:\n%s", tr.Dump())
	}
	for _, title := range []string{"Top Artists", "Top Songs", "Top Albums", "Top Playlists", "Top Stations", "Top Genres", "By Month", "Remember Last Year?", "Milestones"} {
		if h, ok := tr.Find(ui.RoleHeading, title); !ok || h.Level != 2 {
			t.Errorf("no h2 %q", title)
		}
		if _, ok := tr.Find(ui.RoleGroup, title); !ok {
			t.Errorf("no group %q", title)
		}
		if _, ok := tr.Find(ui.RoleList, title); !ok {
			t.Errorf("no list %q", title)
		}
	}
	for _, label := range []string{"Period", "Month"} {
		if _, ok := tr.Find(ui.RoleTabList, label); !ok {
			t.Errorf("no tab list %q:\n%s", label, tr.Dump())
		}
	}
}

// A row reads as its name, with the place, the artist, the movement and the
// value as its description: "up 3 places", "new" and the rest are spoken, the
// glyphs are not.
func TestA11yRowsAreNamedLinksDescribedByPlaceMovementAndValue(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Artists", "Top Genres")
	tr := access.Read(t, r.tt.Tester)
	artists, _ := tr.Find(ui.RoleList, "Top Artists")
	var descs []string
	for _, it := range tr.Children(artists) {
		for _, n := range tr.Children(it) {
			if n.Role == ui.RoleLink {
				descs = append(descs, n.Description)
			}
		}
	}
	want := []string{
		"Number 1 · down 2 places · 4,120 minutes",
		"Number 2 · same place · 4,023 minutes",
		"Number 3 · new · 3,926 minutes",
		"Number 4 · 3,829 minutes", // nothing to compare with
		"Number 5 · up 3 places · 3,732 minutes",
	}
	if len(descs) < len(want) || !slices.Equal(descs[:len(want)], want) {
		t.Errorf("descriptions %q, want to start %q", descs, want)
	}
	songs, _ := tr.Find(ui.RoleList, "Top Songs")
	first := tr.Children(tr.Children(songs)[0])
	var link access.Node
	for _, n := range first {
		if n.Role == ui.RoleLink {
			link = n
		}
	}
	if !strings.HasPrefix(link.Description, "Number 1 · The Lantern Choir · down 2 places · 212 plays") {
		t.Errorf("a song row: %+v", link)
	}
	genres, _ := tr.Find(ui.RoleList, "Top Genres")
	if g := tr.Children(genres); len(g) != 5 || g[3].Description != "Number 4 · new · 4,800 minutes" {
		t.Errorf("genre rows: %v", g)
	}
}

// The movement's glyphs ("3", "–", "NEW") are drawn, not read: a genre's item
// has its description and no text of its own.
func TestA11yGenreItemsExposeNoMovementGlyphs(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Genres")
	tr := access.Read(t, r.tt.Tester)
	genres, _ := tr.Find(ui.RoleList, "Top Genres")
	for _, it := range tr.Children(genres) {
		for _, n := range tr.Children(it) {
			switch strings.TrimSpace(n.Label + n.Value) {
			case "–", "NEW", "1", "2", "3", "4", "5":
				t.Errorf("genre %q exposes %+v", it.Label, n)
			}
		}
	}
}

// One Tab stop for each list; the arrows move inside it, and Tab leaves it.
func TestA11yEachChartIsOneTabStop(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Artists", "Milestones")
	var labels []string
	for _, s := range access.TabWalk(t, r.tt.Tester, 60) {
		labels = append(labels, s.Node.Label)
	}
	access.InOrder(t, labels, "2025", "Whole Year", "Replay Your Top Songs of 2025", "Play Replay Your Top Songs of 2025", "Shuffle")
	rowsOfArtists := 0
	for _, l := range labels {
		if l == "The Lantern Choir" || l == "Mira Oyelaran" {
			rowsOfArtists++
		}
	}
	if rowsOfArtists > 3 { // the first chart's roving stop, then By Month's and the comparison's
		t.Errorf("the artist rows are %d Tab stops: %q", rowsOfArtists, labels)
	}
	if len(labels) > 25 {
		t.Errorf("%d Tab stops: %q", len(labels), labels)
	}
}

func TestA11yArrowsMoveWithinAChartAndEnterOpensSpacePlays(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Artists", "Milestones")
	first := tabTo(t, r, "Top Artists")
	if !strings.HasPrefix(first.Description, "Number 1 ·") {
		t.Fatalf("the list's stop is not its first row: %+v", first)
	}
	r.tt.Key(0, ui.KeyDown)
	r.tt.Drain()
	tr := access.Read(t, r.tt.Tester)
	if tr.Focus == nil || !strings.HasPrefix(tr.Focus.Description, "Number 2 ·") {
		t.Fatalf("Down did not move to the second row: %+v", tr.Focus)
	}
	r.tt.Key(0, ui.KeyEnd)
	tr = access.Read(t, r.tt.Tester)
	if tr.Focus == nil || !strings.HasPrefix(tr.Focus.Description, "Number 10 ·") {
		t.Fatalf("End did not reach the last row shown (ten places show, 12 are held): %+v", tr.Focus)
	}
	r.tt.Key(0, ui.KeyHome)
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Drain()
	if got := r.router.Location(); got != "/artist/ar1" {
		t.Errorf("Enter on the first artist opened %q", got)
	}
}

func TestA11ySpacePlaysASongAndEnterOpensItsPage(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Songs", "Milestones")
	tabTo(t, r, "Top Songs")
	r.tt.Key(0, ui.KeySpace)
	r.tt.Drain()
	if got := r.rec.all(); !slices.Equal(got, []string{"song:so1"}) {
		t.Errorf("Space played %q", got)
	}
	if got := r.router.Location(); got != "/replay?period=year-2025" {
		t.Errorf("Space moved the page to %q", got)
	}
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Drain()
	if got := r.router.Location(); got != "/song/so1" {
		t.Errorf("Enter opened %q", got)
	}
}

func TestA11yAnArtistHasNoPlayControlAndASongRowHasPlayAndMore(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Songs", "Milestones")
	tr := access.Read(t, r.tt.Tester)
	songs, _ := tr.Find(ui.RoleList, "Top Songs")
	var kinds []string
	for _, n := range tr.Children(tr.Children(songs)[0]) {
		kinds = append(kinds, n.Label)
	}
	if !slices.ContainsFunc(kinds, func(s string) bool { return strings.HasPrefix(s, "Play ") }) {
		t.Errorf("a song row has no play button: %q", kinds)
	}
	if !slices.ContainsFunc(kinds, func(s string) bool { return strings.HasPrefix(s, "More") }) {
		t.Errorf("a song row has no more button: %q", kinds)
	}
	artists, _ := tr.Find(ui.RoleList, "Top Artists")
	for _, n := range tr.Children(tr.Children(artists)[0]) {
		if strings.HasPrefix(n.Label, "Play ") {
			t.Errorf("an artist row has a play control: %v", n)
		}
	}
}

func TestA11yThePlaylistBandPlaysAndShuffles(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 900)
	r.until("the band", "Replay Your Top Songs of 2025", "100 songs")
	r.click("Play Replay Your Top Songs of 2025")
	if got := r.rec.all(); !slices.Equal(got, []string{"playlist:pl.rp-1"}) {
		t.Errorf("Play played %q", got)
	}
	r.click("Shuffle")
	r.tt.Until("the playlist's songs", func() bool { return len(r.shuffled) > 0 })
	if got := <-r.shuffled; got != "pl.rp-1" {
		t.Errorf("Shuffle read the songs of %q", got)
	}
	r.click("Replay Your Top Songs of 2025")
	if got := r.router.Location(); got != "/playlist/pl.rp-1" {
		t.Errorf("the name opened %q", got)
	}
}

func TestA11yAPeriodTabIsChosenAndTheSwitcherIsOneStop(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1000)
	r.until("the page", "Top Artists")
	tr := access.Read(t, r.tt.Tester)
	if tab, ok := tr.Find(ui.RoleTab, "2025"); !ok || !tab.Has(access.Checked) {
		t.Errorf("2025 is not the chosen tab: %+v", tab)
	}
	if tab, ok := tr.Find(ui.RoleTab, "2024"); !ok || tab.Has(access.Checked) {
		t.Errorf("2024 is chosen: %+v", tab)
	}
	r.tt.SetFocused(true)
	r.tt.Key(0, ui.KeyTab)
	if !r.tt.Focused("2025") {
		t.Fatalf("Tab did not stop on the chosen year: %v", access.Read(t, r.tt.Tester).Focus)
	}
	r.tt.Key(0, ui.KeyRight)
	r.tt.Drain()
	if got := r.router.Location(); got != "/replay?period=year-2024" {
		t.Errorf("Right chose %q", got)
	}
}

// Top Songs is two columns on a wide window, and the arrows still follow the
// ranks: Down from the foot of the left column goes to the head of the right.
func TestA11yTheSongColumnsReadInRankOrder(t *testing.T) {
	r := newRig(t, "/replay?period=year-2025", 1132, 1600)
	r.until("the page", "Top Songs", "Milestones")
	tr := access.Read(t, r.tt.Tester)
	songs, _ := tr.Find(ui.RoleList, "Top Songs")
	var order []string
	for _, it := range tr.Children(songs) {
		for _, n := range tr.Children(it) {
			if n.Role == ui.RoleLink {
				order = append(order, strings.SplitN(n.Description, " · ", 2)[0])
			}
		}
	}
	if len(order) != 10 || order[4] != "Number 5" || order[5] != "Number 6" {
		t.Errorf("the list's order: %q", order)
	}
	tabTo(t, r, "Top Songs")
	for range 5 {
		r.tt.Key(0, ui.KeyDown)
	}
	r.tt.Drain()
	tr = access.Read(t, r.tt.Tester)
	if tr.Focus == nil || !strings.HasPrefix(tr.Focus.Description, "Number 6 ·") {
		t.Errorf("five Downs from the first song: %+v", tr.Focus)
	}
}

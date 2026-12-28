package playlist

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
	"github.com/coredev-uk/sona-go/internal/ui/uitest/access"
)

func TestPageShowsHeaderMetaAndByline(t *testing.T) {
	d := libraryDetail("p.1", "Road Trip", threeSongs()...)
	d.Playlist.Description = "Songs for the drive."
	d.Curator = services.PlaylistCurator{ID: "ac.1", Kind: "apple-curator", Name: "Apple Music Indie"}
	r := newPageRig(t, "p.1", d)
	r.shows("Road Trip", "Songs for the drive.", "Playlist", "3 songs", "10 min", "Apple Music Indie", "Songs in Road Trip", "Song A", "Artist B", "Album C")
	// The byline is a link to the curator's page.
	r.click("Apple Music Indie")
	if got := r.router.Path(); got != "/curator/ac.1" {
		t.Errorf("the byline went to %q", got)
	}
}

func TestPageBylineLinksProfilesAndFallsBackToText(t *testing.T) {
	d := libraryDetail("p.1", "Road Trip", threeSongs()...)
	d.Curator = services.PlaylistCurator{ID: "sp.9", Kind: "profile", Name: "Robin"}
	r := newPageRig(t, "p.1", d)
	r.shows("Robin")
	r.click("Robin")
	if got := r.router.Path(); got != "/profile/sp.9" {
		t.Errorf("the profile byline went to %q", got)
	}

	// A page Sona does not have is plain text.
	r = newPageRig(t, "p.1", d)
	r.linked = false
	r.shows("Robin")
	r.click("Robin")
	if got := r.router.Path(); got != "/playlist/p.1" {
		t.Errorf("an unlinked byline went to %q", got)
	}

	// With no curator record the playlist's own curator name shows.
	d.Curator = services.PlaylistCurator{}
	d.Playlist.Curator = "Fallback Curator"
	r = newPageRig(t, "p.1", d)
	r.shows("Fallback Curator")
}

// The ledger strip: the kind of playlist, then the songs, the running time
// and, when Apple gives one, the date it changed.
func TestPageLedgerKinds(t *testing.T) {
	p := &playlists{}
	d := libraryDetail("p.1", "Mix", threeSongs()...)
	join := func(cells []ledgerCell) string {
		var texts []string
		for _, c := range cells {
			texts = append(texts, c.text)
		}
		return strings.Join(texts, " | ")
	}
	for _, c := range []struct {
		name string
		mod  func(*services.PlaylistDetail)
		want string
	}{
		{"plain", func(*services.PlaylistDetail) {}, "Playlist | 3 songs | 10 min"},
		{"mix", func(d *services.PlaylistDetail) { d.Kind = "personal-mix" }, "Made for you | 3 songs | 10 min"},
		{"chart", func(d *services.PlaylistDetail) { d.IsChart = true }, "Chart | 3 songs | 10 min"},
		{"empty", func(d *services.PlaylistDetail) { d.Tracks, d.DurationMs = nil, 0 }, "Playlist"},
	} {
		dd := d
		c.mod(&dd)
		if got := join(p.ledger(dd, nil)); got != c.want {
			t.Errorf("%s: ledger %q, want %q", c.name, got, c.want)
		}
	}

	collab := &services.PlaylistCollaboration{Collaborative: true, Viewer: services.RoleCollaborator}
	if got := join(p.ledger(d, collab, ledgerCell{text: "Updated yesterday", detail: "Monday"})); got != "Collaborative playlist | You're a collaborator | 3 songs | 10 min | Updated yesterday" {
		t.Errorf("collaborative ledger %q", got)
	}
}

// "Updated …" is in calendar words, with the exact date and time for a
// tooltip and a description; it is a tab stop, so the keyboard reaches the
// tooltip, and it changes at midnight on a page left open.
func TestPageUpdatedReadsInCalendarWordsWithTheExactDate(t *testing.T) {
	now := time.Date(2026, 11, 10, 23, 58, 0, 0, time.Local) // Tuesday
	clock := now
	for _, c := range []struct {
		name string
		mod  time.Time
		want string
	}{
		{"today", now.Add(-3 * time.Hour), "Updated 3 hr. ago"},
		{"yesterday", time.Date(2026, 11, 9, 21, 30, 0, 0, time.Local), "Updated yesterday"},
		{"this week", time.Date(2026, 11, 6, 9, 0, 0, 0, time.Local), "Updated on Friday"},
		{"last spring", time.Date(2026, 4, 2, 9, 0, 0, 0, time.Local), "Updated in April"},
		{"years ago", time.Date(2023, 4, 2, 9, 0, 0, 0, time.Local), "Updated in 2023"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := libraryDetail("p.1", "Road Trip", threeSongs()...)
			d.Playlist.LastModified = c.mod.UnixMilli()
			r := newPageRigWith(t, "p.1", func(*fakeAPI) {}, d)
			r.p.now = func() time.Time { return clock }
			r.tt.Frame()
			r.shows("Playlist", "3 songs", "10 min", c.want)
			exact := i18n.FormatDateTime(c.mod)
			tr := access.Read(t, r.tt.Tester)
			n, ok := tr.Find(ui.RoleText, c.want)
			if !ok || n.Description != exact {
				t.Errorf("the note %q is described %q, want %q:\n%s", c.want, n.Description, exact, tr.Dump())
			}
		})
	}

	// The keyboard stops at it, after the actions, on its way to the finder.
	d := libraryDetail("p.1", "Road Trip", threeSongs()...)
	d.Playlist.LastModified = now.Add(-time.Hour).UnixMilli()
	r := newPageRig(t, "p.1", d)
	r.p.now = func() time.Time { return clock }
	r.tt.Frame()
	r.shows("Updated 1 hr. ago")
	stops := stopLabels(access.TabWalk(t, r.tt.Tester, 60))
	if !inOrder(stops, []string{"Play Road Trip", "Updated 1 hr. ago", "Find in playlist"}) {
		t.Errorf("Tab walk %q lacks the note between Play and the finder", stops)
	}

	// Left open across midnight, the page relabels itself: a playlist changed
	// yesterday reads "on Monday" once the day turns, with no frame asked for
	// by the test (HasText does not draw), so only the page's own wake at
	// midnight can change it.
	d = libraryDetail("p.1", "Road Trip", threeSongs()...)
	d.Playlist.LastModified = time.Date(2026, 11, 9, 21, 30, 0, 0, time.Local).UnixMilli()
	r = newPageRig(t, "p.1", d)
	r.p.now = func() time.Time { return clock }
	r.tt.Frame()
	r.shows("Updated yesterday")
	clock = now.Add(5 * time.Minute)
	r.tt.Advance(5 * time.Minute)
	if !r.tt.HasText("Updated on Monday") {
		t.Errorf("after midnight the page reads %q", r.tt.Texts())
	}
}

func TestPageLoadingShowsTheSkeletonAndFailureOffersRetry(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.tt.Frame()
	if !r.tt.HasText("Loading") {
		t.Errorf("no loading skeleton: %q", r.tt.Texts())
	}
	r.shows("Road Trip")
	if r.tt.HasText("Loading") {
		t.Error("the skeleton stayed")
	}

	r = newPageRigWith(t, "p.1", func(api *fakeAPI) { api.failReads = true }, libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.shows("Couldn't load this playlist", "Try again")
	r.api.mu.Lock()
	r.api.failReads = false
	r.api.mu.Unlock()
	r.click("Try again")
	r.shows("Road Trip", "Song A")
	if r.tt.HasText("Couldn't load this playlist") {
		t.Error("the error stayed after a retry that worked")
	}
}

func TestPageNotFoundLinksBackToThePlaylists(t *testing.T) {
	r := newPageRig(t, "p.missing")
	r.shows("This playlist isn't available", "Go to Playlists")
	r.click("Go to Playlists")
	if got := r.router.Path(); got != "/library/playlists" {
		t.Errorf("the back link went to %q", got)
	}

	// Without a Playlists page there is no link to it.
	r = newPageRig(t, "p.missing")
	r.linked = false
	r.shows("This playlist isn't available")
	if r.tt.HasText("Go to Playlists") {
		t.Error("a link to a page that does not exist")
	}
}

func TestPagePlayAndShufflePlayThePlaylist(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.shows("Song A")
	r.click("Play Road Trip")
	r.tt.Until("the play", func() bool { return len(r.play.played()) == 1 })
	if got := r.play.played()[0]; got != "[a b c] start=0 from=playlist:p.1" {
		t.Errorf("play: %q", got)
	}

	r.click("Shuffle")
	r.tt.Until("the shuffle", func() bool { return len(r.play.played()) == 2 })
	got := r.play.played()[1]
	if !strings.HasPrefix(got, "[a b c] start=") || !strings.HasSuffix(got, " from=playlist:p.1") {
		t.Errorf("shuffle: %q", got)
	}
	if !r.play.shuffled() {
		t.Error("shuffle did not switch shuffle on")
	}
}

func TestPageRowActivationPlaysFromThatRow(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.shows("Song B")
	r.click("Song B")
	r.tt.Key(0, ui.KeyEnter)
	r.tt.Until("the play", func() bool { return len(r.play.played()) == 1 })
	if got := r.play.played()[0]; got != "[a b c] start=1 from=playlist:p.1" {
		t.Errorf("row play: %q", got)
	}
}

func TestPagePlayIsDisabledWithNothingPlayable(t *testing.T) {
	songs := threeSongs()
	for i := range songs {
		songs[i].Playable = false
	}
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", songs...))
	r.shows("Song A")
	_ = r.tt.Click("Play Road Trip")
	r.tt.Frame()
	if n := len(r.play.played()); n != 0 {
		t.Errorf("a disabled Play played %d times", n)
	}
}

func TestPageHeaderOfAnEditablePlaylistHasEditRatingsAndMenu(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.shows("Edit", "Suggest less like Road Trip", "More for Road Trip")
	// Its rows carry the playlist as their container.
	r.api.mu.Lock()
	r.api.suggestions["p.1"] = nil
	r.api.mu.Unlock()
	// The rating asks the service once the state has loaded.
	r.tt.Until("the favourite", func() bool {
		_ = r.tt.Click("Favourite Road Trip")
		return slices.Contains(r.states.asked(), "Favorite p.1")
	})
}

func TestPageCatalogPlaylistHasLibraryButtonAndNoEdit(t *testing.T) {
	d := catalogDetail("pl.1", "Apple's Mix", threeSongs()...)
	r := newPageRig(t, "pl.1", d)
	r.shows("Apple's Mix", "Add", "Song A")
	if _, ok := r.tt.Find("Edit"); ok {
		t.Error("a playlist nobody can edit offers Edit")
	}
	if n := len(r.calls("Suggestions")); n != 0 {
		t.Errorf("suggestions asked for a catalogue playlist: %v", r.calls("Suggestions"))
	}
	r.tt.Until("the add", func() bool {
		_ = r.tt.Click("Add")
		return slices.Contains(r.states.asked(), "Add playlists pl.1")
	})
}

func TestPageEmptyStates(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip"))
	r.shows("This playlist is empty", "Add songs with “Add to playlist” in any song, album or playlist menu, or pick from the suggestions below.")

	r = newPageRig(t, "pl.1", catalogDetail("pl.1", "Apple's Mix"))
	r.shows("This playlist is empty", "Songs added to it in Apple Music on any device appear here after the next sync.")
}

func TestPageEditModeSwapsPlayForDoneAndReturnsFocus(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.shows("Songs in Road Trip")
	r.click("Edit")
	r.shows("Done", "Name and description", "Edit the songs in Road Trip")
	for _, gone := range []string{"Play Road Trip", "Shuffle", "Songs in Road Trip", "Suggested Songs"} {
		if r.tt.HasText(gone) {
			t.Errorf("edit mode still shows %q", gone)
		}
	}
	if !r.tt.Focused("Done") {
		t.Error("the focus did not move to Done")
	}

	r.click("Name and description")
	if !r.p.dialogs.isOpen() || r.p.dialogs.s.kind != dialogDetails || r.p.dialogs.s.id != "p.1" || r.p.dialogs.s.name != "Road Trip" {
		t.Errorf("details dialog: open=%v %+v", r.p.dialogs.isOpen(), r.p.dialogs.s)
	}
	r.p.dialogs.closeAll()
	r.tt.Frame()

	r.click("Done")
	r.shows("Shuffle", "Songs in Road Trip")
	if r.tt.HasText("Done") {
		t.Error("Done stayed")
	}
	if !r.tt.Focused("Edit") {
		t.Error("the focus did not move back to Edit")
	}
}

func TestPageEditModeWithNoSongsSaysNothingIsLeft(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip"))
	r.shows("This playlist is empty")
	r.click("Edit")
	r.shows("Nothing left to arrange", "Add songs with “Add to playlist” in any song, album or playlist menu.")
}

// openSuggestions opens the collapsed shelf.
func (r *pageRig) openSuggestions() {
	r.t.Helper()
	r.shows("Suggested Songs", "Show suggestions")
	r.click("Show suggestions")
	r.shows("Hide suggestions")
}

func suggestionPair() []services.Song {
	return []services.Song{
		pgSong("s1", "Sugg One", "Singer", "Album S"),
		pgSong("s2", "Sugg Two", "Singer", "Album S"),
	}
}

// The shelf is closed when the page opens and asks Apple for nothing until
// it is opened; closing it again hides the list.
func TestPageSuggestionsStartCollapsedAndFetchWhenOpened(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.api.suggestions["p.1"] = suggestionPair()
	r.shows("Song A", "Suggested Songs", "Show suggestions")
	for range 10 {
		r.tt.Drain()
	}
	if n := len(r.calls("Suggestions")); n != 0 {
		t.Fatalf("a closed shelf asked Apple: %v", r.calls("Suggestions"))
	}
	if r.tt.HasText("Sugg One") {
		t.Error("a closed shelf lists songs")
	}
	r.openSuggestions()
	r.shows("Sugg One", "Sugg Two", "Refresh")
	if n := len(r.calls("Suggestions")); n != 1 {
		t.Errorf("opening asked %d times", n)
	}
	r.click("Hide suggestions")
	r.shows("Show suggestions")
	if r.tt.HasText("Sugg One") {
		t.Error("a closed shelf still lists songs")
	}
}

// A song added from the shelf leaves it at once, before Apple answers; the
// adds are serialised; the focus moves to the next row.
func TestPageSuggestionsAddRemovesTheRowAndSerialises(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.api.suggestions["p.1"] = suggestionPair()
	r.openSuggestions()
	r.shows("Sugg One", "Singer", "3:20", "Add Sugg One to Road Trip", "Play Sugg One")

	// Art plays that song.
	r.click("Play Sugg Two")
	r.tt.Until("the song", func() bool { return len(r.play.played()) == 1 })
	if got := r.play.played()[0]; got != "[s2] start=0 from=:p.1" {
		t.Errorf("suggestion played %q", got)
	}

	r.api.gate = make(chan struct{})
	r.click("Add Sugg One to Road Trip")
	r.tt.Until("the row gone", func() bool { return !r.tt.HasText("Sugg One") })
	r.tt.Until("the focus on the next row", func() bool { return r.tt.Focused("Play Sugg Two") })
	r.click("Add Sugg Two to Road Trip")
	r.did("Add p.1 [song:s1]")
	for range 20 {
		r.tt.Drain()
	}
	if r.api.did("Add p.1 [song:s2]") {
		t.Error("the second add ran before the first answered")
	}
	close(r.api.gate)
	r.did("Add p.1 [song:s2]")
	r.tt.Until("the edits done", func() bool { return !r.p.edits.editing("p.1") })
	if r.tt.HasText("Sugg One") || r.tt.HasText("Sugg Two") {
		t.Error("an added song is back in the list")
	}
}

// Adding the last song leaves the empty state, with Refresh holding the focus.
func TestPageSuggestionsEmptyStateAfterTheLastAdd(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.api.suggestions["p.1"] = []services.Song{pgSong("s1", "Sugg One", "Singer", "Album S")}
	r.openSuggestions()
	r.shows("Add Sugg One to Road Trip")
	r.click("Add Sugg One to Road Trip")
	r.shows("No suggestions right now", "Refresh for another set.")
	r.tt.Until("Refresh has the focus", func() bool { return r.tt.Focused("Refresh") })
	r.tt.Until("the edits done", func() bool { return !r.p.edits.editing("p.1") })
}

// A failed add puts the row back in its place and says so.
func TestPageSuggestionFailureRestoresTheRowAndToasts(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.api.suggestions["p.1"] = suggestionPair()
	r.openSuggestions()
	r.shows("Add Sugg One to Road Trip")
	r.api.err = errOffline
	r.click("Add Sugg One to Road Trip")
	r.shows("Couldn't add “Sugg One” to “Road Trip”", "Add Sugg One to Road Trip", "Add Sugg Two to Road Trip")
	if got := r.order("Sugg One", "Sugg Two"); !slices.Equal(got, []string{"Sugg One", "Sugg Two"}) {
		t.Errorf("the row did not come back in its place: %q", got)
	}
}

// Refresh draws another set, leaves out the songs of the one it replaces and
// the songs added since, and keeps the focus on the button.
func TestPageSuggestionsRefreshReplacesTheList(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.api.suggestSets["p.1"] = [][]services.Song{
		suggestionPair(),
		{pgSong("s2", "Sugg Two", "Singer", "Album S"), pgSong("s3", "Sugg Three", "Singer", "Album S"), pgSong("a", "Song A", "Artist A", "Album A")},
	}
	r.openSuggestions()
	r.shows("Sugg One", "Sugg Two")
	r.tt.Announcements()
	r.click("Refresh")
	r.shows("Sugg Three")
	if r.tt.HasText("Sugg One") || r.tt.HasText("Sugg Two") {
		t.Errorf("the old set stayed, or a shown song came back: %q", r.tt.Texts())
	}
	if r.tt.HasText("Add Song A to Road Trip") {
		t.Error("a song already in the playlist is suggested")
	}
	if !r.tt.Focused("Refresh") {
		t.Error("the focus left Refresh")
	}
	if got := r.tt.Announcements(); !slices.Contains(got, "Suggestions refreshed") {
		t.Errorf("announcements %q", got)
	}
	if n := len(r.calls("Suggestions")); n != 2 {
		t.Errorf("Refresh asked %d times in all, want 2", n)
	}
}

// A Refresh that fails says so and keeps the set it had.
func TestPageSuggestionsRefreshFailureKeepsTheList(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.api.suggestions["p.1"] = suggestionPair()
	r.openSuggestions()
	r.shows("Sugg One")
	r.api.mu.Lock()
	r.api.failReads = true
	r.api.err = errOffline
	r.api.mu.Unlock()
	r.click("Refresh")
	r.shows("Couldn't refresh the suggestions", "Sugg One", "Sugg Two")
}

func TestPageSuggestionsHiddenWhileEditingAndEmptyWhenNoneCame(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.shows("Song A")
	r.openSuggestions()
	r.did("Suggestions p.1")
	r.shows("No suggestions right now")

	r = newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.api.suggestions["p.1"] = []services.Song{pgSong("s1", "Sugg One", "Singer", "Album S")}
	r.shows("Suggested Songs")
	r.click("Edit")
	r.shows("Done")
	if r.tt.HasText("Suggested Songs") {
		t.Error("the suggestions show while editing")
	}
}

func TestPageCollaborativePlaylistShowsTheStackDialogAndAddedBy(t *testing.T) {
	songs := threeSongs()
	for i := range songs {
		songs[i].CatalogID = "c" + songs[i].ID
	}
	d := catalogDetail("pl.u-9", "Shared mix", songs...)
	d.Kind = "user-shared"
	r := newPageRig(t, "pl.u-9", d)
	r.api.collab["pl.u-9"] = services.PlaylistCollaboration{
		Collaborative: true,
		OwnerID:       "sp.1",
		Collaborators: []services.SocialProfile{
			{ID: "sp.1", Name: "Ada", Handle: "ada"},
			{ID: "sp.2", Name: "Bo", Handle: "bo"},
			{ID: "sp.3", Name: "Cy", Handle: "cy"},
		},
		Former:  []services.SocialProfile{{ID: "sp.4", Name: "Dee", Handle: "dee"}},
		Viewer:  services.RoleListener,
		AddedBy: []services.TrackAddedBy{{SongID: "cb", ProfileID: "sp.2"}},
	}
	r.shows("Collaborative playlist", "3 songs", "10 min", "Ada & 2 others", "Added By", "Song B")
	if !r.tt.HasText("Bo") {
		t.Errorf("no adder in the Added by column: %q", r.tt.Texts())
	}

	r.click("Ada & 2 others")
	r.shows("Collaborators", "3 people can add songs to this playlist.", "Former Collaborators", "Dee", "@ada", "Owner")
	// A person opens their profile and the dialog goes.
	r.click("Cy")
	if got := r.router.Path(); got != "/profile/sp.3" {
		t.Errorf("a person went to %q", got)
	}
	if r.tt.HasText("Former Collaborators") {
		t.Error("the dialog stayed open after navigating")
	}
}

func TestPageOnlySharedPlaylistsAskForCollaboration(t *testing.T) {
	r := newPageRig(t, "p.1", libraryDetail("p.1", "Road Trip", threeSongs()...))
	r.shows("Song A")
	for range 10 {
		r.tt.Drain()
	}
	if got := r.calls("Collaboration"); len(got) != 0 {
		t.Errorf("a library playlist asked for collaboration: %v", got)
	}
}

func TestCollaboratorsLabelAndRole(t *testing.T) {
	people := []services.SocialProfile{{ID: "sp.1", Name: "Ada", Handle: "ada"}, {ID: "sp.2", Handle: "bo"}, {ID: "sp.3", Name: "Cy"}}
	owner := services.PlaylistCollaboration{OwnerID: "sp.1", Collaborators: people, Viewer: services.RoleOwner}
	for _, c := range []struct {
		name string
		c    services.PlaylistCollaboration
		want string
	}{
		{"owner with others", owner, "You & 2 others"},
		{"owner with one other", services.PlaylistCollaboration{OwnerID: "sp.1", Collaborators: people[:2], Viewer: services.RoleOwner}, "You & 1 other"},
		{"owner alone", services.PlaylistCollaboration{OwnerID: "sp.1", Collaborators: people[:1], Viewer: services.RoleOwner}, "You"},
		{"listener", services.PlaylistCollaboration{OwnerID: "sp.1", Collaborators: people, Viewer: services.RoleListener}, "Ada & 2 others"},
		{"handle leads", services.PlaylistCollaboration{OwnerID: "sp.2", Collaborators: people, Viewer: services.RoleCollaborator}, "bo & 2 others"},
		{"no owner named", services.PlaylistCollaboration{Collaborators: people[:2], Viewer: services.RoleListener}, "Ada & 1 other"},
		{"alone", services.PlaylistCollaboration{OwnerID: "sp.1", Collaborators: people[:1], Viewer: services.RoleListener}, "Ada"},
	} {
		if got := collaboratorsLabel(c.c); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := roleLine(services.RoleOwner); got != "You started this playlist." {
		t.Errorf("owner line %q", got)
	}
	if got := roleLine(services.RoleCollaborator); got != "You're a collaborator." {
		t.Errorf("collaborator line %q", got)
	}
	if got := roleLine(services.RoleListener); got != "" {
		t.Errorf("listener line %q", got)
	}
}

func shelfDetail() services.PlaylistDetail {
	d := catalogDetail("pl.1", "Apple's Mix", threeSongs()...)
	d.Curator = services.PlaylistCurator{ID: "ac.1", Kind: "apple-curator", Name: "Cur"}
	d.FeaturedArtists = []services.Artist{{ID: "ar.1", Source: services.SourceCatalog, Name: "Zed"}}
	d.MoreByCurator = []services.Playlist{{ID: "pl.2", Source: services.SourceCatalog, Name: "Other mix", Curator: "Cur"}}
	return d
}

func TestPageShelvesLinkToArtistsAndPlaylists(t *testing.T) {
	r := newPageRig(t, "pl.1", shelfDetail())
	r.shows("Featured Artists", "Zed", "More from Cur", "Other mix")
	r.click("Zed")
	if got := r.router.Path(); got != "/artist/ar.1" {
		t.Errorf("an artist tile went to %q", got)
	}

	r = newPageRig(t, "pl.1", shelfDetail())
	r.shows("Other mix")
	r.click("Other mix")
	if got := r.router.Path(); got != "/playlist/pl.2" {
		t.Errorf("a playlist tile went to %q", got)
	}

	// No page, no link.
	r = newPageRig(t, "pl.1", shelfDetail())
	r.linked = false
	r.shows("Zed", "Other mix")
	r.click("Zed")
	r.click("Other mix")
	if got := r.router.Path(); got != "/playlist/pl.1" {
		t.Errorf("unlinked tiles went to %q", got)
	}
}

func TestPageMoreLikeThisWithNoCurator(t *testing.T) {
	d := shelfDetail()
	d.Curator = services.PlaylistCurator{}
	d.Playlist.Curator = ""
	r := newPageRig(t, "pl.1", d)
	r.shows("More Like This", "Other mix")
	if r.tt.HasText("More from") {
		t.Error("a curator-less shelf names a curator")
	}
}

func TestHeadArtIsOneOfThreeClasses(t *testing.T) {
	for _, tc := range []struct{ width, want float32 }{
		{600, headCoverNarrow},
		{959, headCoverNarrow},
		{960, headCover},
		{1599, headCover},
		{1600, headCoverLarge},
		{1920, headCoverLarge},
	} {
		if got := headArt(tc.width); got != tc.want {
			t.Errorf("headArt(%v) = %v, want %v", tc.width, got, tc.want)
		}
	}
}

// The dated cell is a calendar date once it is two days old, "today" or
// "yesterday" before, "Created" for what the user made and "Added" for what
// they added or joined; an update on its day (one cell) or before it is left
// out, a personal mix has no such cell, and what Apple does not give is left
// out. Each carries the exact date and time.
func TestStampCellsWordCreatedAddedAndUpdated(t *testing.T) {
	now := time.Date(2026, 11, 10, 15, 0, 0, 0, time.Local)
	at := func(y int, m time.Month, d, h int) *time.Time {
		v := time.Date(y, m, d, h, 0, 0, 0, time.Local)
		return &v
	}
	texts := func(cells []ledgerCell) string {
		var out []string
		for _, c := range cells {
			if c.detail == "" {
				t.Errorf("cell %q has no exact date", c.text)
			}
			out = append(out, c.text)
		}
		return strings.Join(out, " | ")
	}
	for _, c := range []struct {
		name           string
		dated, updated *time.Time
		kind           stampKind
		want           string
	}{
		{"created long ago, updated recently", at(2024, 3, 3, 9), at(2026, 11, 9, 21), stampCreated, "Created March 3, 2024 | Updated yesterday"},
		{"same day today", at(2026, 11, 10, 9), at(2026, 11, 10, 12), stampCreated, "Created today"},
		{"same day long ago", at(2024, 3, 3, 9), at(2024, 3, 3, 18), stampCreated, "Created March 3, 2024"},
		{"created yesterday", at(2026, 11, 9, 9), at(2026, 11, 10, 12), stampCreated, "Created yesterday | Updated 3 hr. ago"},
		{"no creation date", nil, at(2026, 11, 9, 21), stampCreated, "Updated yesterday"},
		{"no update date", at(2024, 3, 3, 9), nil, stampCreated, "Created March 3, 2024"},
		{"neither", nil, nil, stampCreated, ""},
		{"added long ago", at(2024, 9, 8, 9), at(2026, 11, 9, 21), stampAdded, "Added September 8, 2024 | Updated yesterday"},
		{"added today", at(2026, 11, 10, 9), nil, stampAdded, "Added today"},
		{"added yesterday", at(2026, 11, 9, 9), nil, stampAdded, "Added yesterday"},
		{"added the day it was updated", at(2024, 9, 8, 9), at(2024, 9, 8, 18), stampAdded, "Added September 8, 2024"},
		{"updated before it was added", at(2024, 9, 8, 9), at(2023, 5, 1, 9), stampAdded, "Added September 8, 2024"},
		{"created, updated before", at(2024, 9, 8, 9), at(2023, 5, 1, 9), stampCreated, "Created September 8, 2024"},
		{"updated an hour earlier the same day", at(2026, 11, 10, 14), at(2026, 11, 10, 13), stampAdded, "Added today"},
		{"updated the next day", at(2026, 11, 9, 23), at(2026, 11, 10, 1), stampAdded, "Added yesterday | Updated 14 hr. ago"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := texts(stampCells(c.dated, c.kind, c.updated, now)); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// What the date means follows who made the playlist: the user's editable
// playlists and the collaborative ones they host are "Created"; those added
// from Apple Music or a curator and joined collaborative ones are "Added";
// Apple's personal mixes have no such cell.
func TestStampKindOfFollowsWhoMadeThePlaylist(t *testing.T) {
	collab := func(role services.CollaborationRole) *services.PlaylistCollaboration {
		return &services.PlaylistCollaboration{Collaborative: true, Viewer: role}
	}
	for _, c := range []struct {
		name   string
		pl     services.Playlist
		collab *services.PlaylistCollaboration
		want   stampKind
	}{
		{"own", services.Playlist{CanEdit: true}, nil, stampCreated},
		{"added from Apple Music", services.Playlist{CatalogID: "pl.f4d"}, nil, stampAdded},
		{"read-only library playlist", services.Playlist{}, nil, stampAdded},
		{"hosted collaborative", services.Playlist{CatalogID: "pl.u-1", CanEdit: true}, collab(services.RoleOwner), stampCreated},
		{"hosted, editing not reported", services.Playlist{CatalogID: "pl.u-1"}, collab(services.RoleOwner), stampCreated},
		{"joined as collaborator", services.Playlist{CatalogID: "pl.u-1"}, collab(services.RoleCollaborator), stampAdded},
		{"joined, shown editable", services.Playlist{CatalogID: "pl.u-1", CanEdit: true}, collab(services.RoleCollaborator), stampAdded},
		{"joined as listener", services.Playlist{CatalogID: "pl.u-1"}, collab(services.RoleListener), stampAdded},
		{"personal mix", services.Playlist{CatalogID: "pl.pm-1"}, nil, stampNone},
		{"editable personal mix", services.Playlist{CatalogID: "pl.pm-1", CanEdit: true}, nil, stampNone},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := stampKindOf(c.pl, c.collab); got != c.want {
				t.Errorf("stampKindOf = %v, want %v", got, c.want)
			}
		})
	}
}

// The header words the dates by who made the playlist, end to end: a joined
// collaborative playlist reads "Added …" (and no "Updated" from before it was
// joined), an own one "Created …", a personal mix only "Updated …".
func TestPageLedgerDatesByWhoMadeThePlaylist(t *testing.T) {
	now := time.Date(2026, 11, 10, 14, 30, 0, 0, time.Local)
	ms := func(y int, m time.Month, d int) int64 { return time.Date(y, m, d, 9, 0, 0, 0, time.Local).UnixMilli() }
	for _, c := range []struct {
		name   string
		mod    func(*services.PlaylistDetail)
		collab *services.PlaylistCollaboration
		shows  []string
		hides  []string
	}{
		{"own", func(d *services.PlaylistDetail) {
			d.Playlist.DateAdded, d.Playlist.LastModified = ms(2024, 9, 8), ms(2026, 11, 9)
		}, nil, []string{"Created September 8, 2024", "Updated yesterday"}, []string{"Added"}},
		{
			"joined collaborative, updated before joining", func(d *services.PlaylistDetail) {
				d.Playlist.CatalogID, d.Playlist.CanEdit, d.Kind = "pl.u-9", false, "library"
				d.Playlist.DateAdded, d.Playlist.LastModified = ms(2024, 9, 8), ms(2023, 5, 1)
			}, &services.PlaylistCollaboration{Collaborative: true, Viewer: services.RoleCollaborator},
			[]string{"Collaborative playlist", "Added September 8, 2024"},
			[]string{"Created", "Updated"},
		},
		{
			"hosted collaborative", func(d *services.PlaylistDetail) {
				d.Playlist.CatalogID = "pl.u-9"
				d.Playlist.DateAdded, d.Playlist.LastModified = ms(2024, 9, 8), ms(2026, 11, 9)
			}, &services.PlaylistCollaboration{Collaborative: true, Viewer: services.RoleOwner},
			[]string{"Created September 8, 2024", "Updated yesterday"},
			[]string{"Added"},
		},
		{"added from Apple Music", func(d *services.PlaylistDetail) {
			d.Playlist.CatalogID, d.Playlist.CanEdit = "pl.f4d", false
			d.Playlist.DateAdded, d.Playlist.LastModified = ms(2026, 11, 9), ms(2026, 11, 10)
		}, nil, []string{"Added yesterday", "Updated"}, []string{"Created"}},
		{"personal mix", func(d *services.PlaylistDetail) {
			d.Playlist.CatalogID, d.Playlist.CanEdit, d.Kind = "pl.pm-1", false, "personal-mix"
			d.Playlist.DateAdded, d.Playlist.LastModified = ms(2024, 9, 8), ms(2026, 11, 9)
		}, nil, []string{"Made for you", "Updated yesterday"}, []string{"Created", "Added"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := libraryDetail("p.1", "Road Trip", threeSongs()...)
			c.mod(&d)
			r := newPageRigWith(t, "p.1", func(api *fakeAPI) {
				if c.collab != nil {
					api.collab["p.1"] = *c.collab
				}
			}, d)
			r.p.now = func() time.Time { return now }
			r.shows(append([]string{"Road Trip"}, c.shows...)...)
			for _, h := range c.hides {
				for _, text := range r.tt.Texts() {
					if strings.HasPrefix(text, h) {
						t.Errorf("the header shows %q, which should not read %q", text, h)
					}
				}
			}
		})
	}
}

// A song of an Apple playlist with several artists offers them in a chooser
// that opens each one's page, as the library's and the album's rows do.
func TestCatalogueTrackWithSeveralArtistsOpensAChooser(t *testing.T) {
	two := pgSong("a", "Song A", "Mia & Di Lemma", "Album A")
	two.Source, two.LibraryID, two.ArtistID = services.SourceCatalog, "", "ar.1"
	two.Artists = []services.Artist{{ID: "ar.1", Source: services.SourceCatalog, Name: "Mia"}, {ID: "ar.2", Source: services.SourceCatalog, Name: "Di Lemma"}}
	d := catalogDetail("pl.1", "Drum & Bass", two, pgSong("b", "Song B", "Artist B", "Album B"))
	r := newPageRig(t, "pl.1", d)
	r.shows("Mia & Di Lemma")
	tr := access.Read(t, r.tt.Tester)
	if _, ok := tr.Find(ui.RoleMenuButton, "Mia & Di Lemma"); !ok {
		t.Fatalf("no artist chooser for a two-artist song:\n%s", tr.Dump())
	}
	r.click("Mia & Di Lemma")
	if p := r.router.Path(); p != "/playlist/pl.1" {
		t.Fatalf("opening the chooser went to %q", p)
	}
	r.shows("Di Lemma")
	r.click("Di Lemma")
	r.tt.Until("the second artist's page", func() bool { return r.router.Path() == "/artist/ar.2" })
}
